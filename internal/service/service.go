// Package service holds the rules of the console: who may do what, and how a change is made.
package service

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"brickgate/internal/fetch"
	"brickgate/internal/model"
	"brickgate/internal/render"
	"brickgate/internal/store"
	"brickgate/internal/throttle"
)

const (
	// MinPassword is the shortest password accepted.
	MinPassword = 10
)

var (
	// ErrSignIn is the one answer for an unknown user, a wrong password and a disabled user.
	ErrSignIn = errors.New("wrong user name or password")
	// ErrThrottled refuses sign-ins after too many failures.
	ErrThrottled = errors.New("too many failed sign-ins: wait ten minutes")
	// ErrNoSession is a missing, ended or idle session.
	ErrNoSession = errors.New("sign in first")

	usernamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,31}$`)

	// compared when the account does not exist, so that both failures take the same time
	noHash, _ = bcrypt.GenerateFromPassword([]byte("brickgate"), bcrypt.DefaultCost)
)

// Service is used by the web console and the command line.
type Service struct {
	Store   *store.Store
	Idle    time.Duration // a session without activity for this long ends
	Now     func() time.Time
	Machine Machine
	monitor monitor
	Agent   Agent // nil: the configuration is stored and nothing applies it

	UsageAddress string // of ntopng, when it is another one than the usual
	usage        usage
	Fetcher      fetch.Client // the zero value, except in a test
	lists        listFetch
	IPSAddress   string // of the community rules, when it is another one than the usual
	ips          intrusion

	changing sync.Mutex // one change at a time, from its writing to the answer of the agent

	remoteLog remoteLog
	logTLS    *tls.Config // of a test, whose public authority is its own

	alerts  alerts
	mailTLS *tls.Config // of a test, whose mail server has a certificate of its own

	failures throttle.Throttle
	factors  factors
	setUp    atomic.Bool // see SettingUp
}

// New builds the service.
func New(st *store.Store, idle time.Duration) *Service {
	return &Service{Store: st, Idle: idle, Now: time.Now, usage: usage{wake: make(chan struct{}, 1)}}
}

// Record writes the access log; losing a line does not stop the request.
func (s *Service) Record(username, source, action, result string) {
	s.guessing(result)
	if err := s.Store.AddEvent(event(s.Now(), username, source, action, result)); err != nil {
		slog.Error("access log", "err", err)
	}
}

func event(at time.Time, username, source, action, result string) store.Event {
	cut := func(t string, n int) string { return strings.ToValidUTF8(t[:min(len(t), n)], "") }
	return store.Event{At: at.UnixMilli(), Username: cut(username, 32), Source: source, Action: cut(action, 200), Result: cut(result, 200)}
}

func hashToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// SignIn checks the credentials and opens a session. The code is that of the second factor, for who has one.
func (s *Service) SignIn(username, password, code, source string) (token string, a *store.Account, err error) {
	username = strings.ToLower(strings.TrimSpace(username))
	if !usernamePattern.MatchString(username) {
		username = "?" // no account has this name, and what was sent may be of any size
	}
	if ok, report := s.failures.Try(username, source, s.Now()); !ok {
		if report {
			s.Record(username, source, "sign-in", "refused: too many failures")
		}
		return "", nil, ErrThrottled
	}
	a, err = s.Store.AccountByName(username)
	if err != nil {
		return "", nil, err
	}
	hash := noHash
	if a != nil {
		hash = []byte(a.PasswordHash)
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(password)) != nil || a == nil || !a.Enabled || a.Role == store.NoRole {
		s.Record(username, source, "sign-in", "refused")
		return "", nil, ErrSignIn
	}
	result := "accepted"
	if a.SecondFactor {
		if code == "" {
			s.failures.Passed(username, source) // no guess: the page asks for the code now
			return "", nil, ErrCodeNeeded
		}
		recovery, err := s.useCode(a, code)
		if err != nil {
			if errors.Is(err, ErrCode) {
				s.Record(username, source, "sign-in", "refused: wrong code of the second factor")
			}
			return "", nil, err
		}
		if recovery {
			result = "accepted, with a recovery code"
		}
	}
	s.failures.Passed(username, source)
	token = rand.Text()
	now := s.Now()
	if err := s.Store.AddSession(store.Session{TokenHash: hashToken(token), AccountID: a.ID, ActiveAt: now.UnixMilli()}, now.Add(-s.Idle).UnixMilli()); err != nil {
		return "", nil, err
	}
	s.Record(username, source, "sign-in", result)
	return token, a, nil
}

// Session gives the account of a token. An automatic refresh of a page is not activity.
func (s *Service) Session(token string, activity bool) (*store.Account, error) {
	if token == "" {
		return nil, ErrNoSession
	}
	x, err := s.Store.Session(hashToken(token))
	if err != nil {
		return nil, err
	}
	now := s.Now()
	if x == nil || now.Sub(time.UnixMilli(x.ActiveAt)) >= s.Idle {
		return nil, ErrNoSession
	}
	a, err := s.Store.Account(x.AccountID)
	if err != nil {
		return nil, err
	}
	if a == nil || !a.Enabled {
		return nil, ErrNoSession
	}
	if activity && now.Sub(time.UnixMilli(x.ActiveAt)) > time.Minute { // at most one write a minute
		if err := s.Store.TouchSession(x.TokenHash, now.UnixMilli()); err != nil {
			slog.Error("the activity of a session was not recorded", "err", err) // a full disk still lets the user look
		}
	}
	return a, nil
}

// SignOut ends a session.
func (s *Service) SignOut(token string) error { return s.Store.DeleteSession(hashToken(token)) }

// AccountInput is the form of an account; an empty password keeps the current one.
type AccountInput struct {
	Username string `json:"username"`
	FullName string `json:"full_name"`
	Role     string `json:"role"`
	Enabled  bool   `json:"enabled"`
	VPN      bool   `json:"vpn"`
	Password string `json:"password"`
}

// CheckAccount refuses a new account that SaveAccount would not take.
func (s *Service) CheckAccount(in AccountInput) error { return checkAccount(in, true) }

func checkAccount(in AccountInput, isNew bool) error {
	var issues model.Issues
	check := func(ok bool, field, message string) {
		if !ok {
			issues = append(issues, model.Issue{Field: field, Message: message})
		}
	}
	check(usernamePattern.MatchString(in.Username), "username", "2 to 32 lower-case letters, digits, dot, dash or underscore")
	check(in.Role == store.Admin || in.Role == store.Auditor || in.Role == store.NoRole, "role", "the role is admin, auditor or none")
	check(in.Role != store.NoRole || in.VPN, "vpn", "the account has access to nothing: give it a role or the VPN")
	check(len(in.FullName) <= 100, "full_name", "longer than 100 bytes")
	if in.Password != "" || isNew {
		check(len(in.Password) >= MinPassword, "password", "at least 10 characters are needed")
		check(len(in.Password) <= 72, "password", "longer than 72 bytes")
	}
	if issues != nil {
		return issues
	}
	return nil
}

// SaveAccount creates (id 0) or edits an account. A new password or role, or disabling it, ends its sessions.
func (s *Service) SaveAccount(id uint, in AccountInput, source string) (*store.Account, error) {
	in.Username, in.FullName = strings.ToLower(strings.TrimSpace(in.Username)), strings.TrimSpace(in.FullName)
	if err := checkAccount(in, id == 0); err != nil {
		return nil, err
	}
	a := &store.Account{}
	if id != 0 {
		var err error
		if a, err = s.Store.Account(id); err != nil {
			return nil, err
		}
		if a == nil {
			return nil, store.ErrNotFound
		}
	}
	d, _, err := s.Store.Current()
	if err != nil {
		return nil, err
	}
	if id != 0 && a.VPN && (!in.VPN || !in.Enabled) {
		if err := s.ownAccess(d, a, source); err != nil {
			return nil, err
		}
		if err := unused(d, id); err != nil && !in.VPN {
			return nil, err
		}
	}
	end := a.Role != in.Role || !in.Enabled || in.Password != ""
	a.Username, a.FullName, a.Role, a.Enabled = in.Username, in.FullName, in.Role, in.Enabled
	a.VPN = in.VPN
	if in.Password != "" {
		h, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
		if err != nil {
			return nil, err
		}
		a.PasswordHash = string(h)
	}
	err = s.Store.SaveAccount(a, end, render.Slots(d.Index()["vpn"].Data.(*model.VPN).Pool))
	if errors.Is(err, store.ErrPoolFull) {
		return nil, model.Issues{{Field: "vpn", Message: err.Error()}}
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return nil, model.Issues{{Field: "username", Message: "the name is already in use"}}
	}
	if err != nil {
		return nil, err
	}
	s.tellAgent()
	return a, nil
}
