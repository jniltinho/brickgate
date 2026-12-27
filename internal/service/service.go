// Package service holds the rules of the console: who may do what, and how a change is made.
package service

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"go-astaro/internal/model"
	"go-astaro/internal/store"
)

const (
	// MinPassword is the shortest password accepted.
	MinPassword = 10

	failWindow     = 10 * time.Minute
	failsByAccount = 5  // of one address for one account
	failsByAddress = 20 // of one address for any account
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
	noHash, _ = bcrypt.GenerateFromPassword([]byte("go-astaro"), bcrypt.DefaultCost)
)

// Service is used by the web console and the command line.
type Service struct {
	Store *store.Store
	Idle  time.Duration // a session without activity for this long ends
	Now   func() time.Time

	mu    sync.Mutex
	fails map[string][]time.Time
}

// New builds the service.
func New(st *store.Store, idle time.Duration) *Service {
	return &Service{Store: st, Idle: idle, Now: time.Now, fails: map[string][]time.Time{}}
}

func (s *Service) throttled(key string, limit int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	recent := s.fails[key][:0]
	for _, at := range s.fails[key] {
		if s.Now().Sub(at) < failWindow {
			recent = append(recent, at)
		}
	}
	if len(recent) == 0 {
		delete(s.fails, key)
		return false
	}
	s.fails[key] = recent
	return len(recent) >= limit
}

func (s *Service) failed(keys ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, k := range keys {
		s.fails[k] = append(s.fails[k], s.Now())
	}
}

// Record writes the access log; losing a line does not stop the request.
func (s *Service) Record(username, source, action, result string) {
	cut := func(t string, n int) string { return strings.ToValidUTF8(t[:min(len(t), n)], "") }
	if err := s.Store.AddEvent(store.Event{At: s.Now().UnixMilli(), Username: cut(username, 32), Source: source, Action: cut(action, 200), Result: cut(result, 200)}); err != nil {
		slog.Error("access log", "err", err)
	}
}

func hashToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// SignIn checks the credentials and opens a session.
func (s *Service) SignIn(username, password, source string) (token string, a *store.Account, err error) {
	username = strings.ToLower(strings.TrimSpace(username))
	byAccount, byAddress := username+" "+source, " "+source
	if s.throttled(byAccount, failsByAccount) || s.throttled(byAddress, failsByAddress) {
		s.Record(username, source, "sign-in", "refused: too many failures")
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
	if bcrypt.CompareHashAndPassword(hash, []byte(password)) != nil || a == nil || !a.Enabled {
		s.failed(byAccount, byAddress)
		s.Record(username, source, "sign-in", "refused")
		return "", nil, ErrSignIn
	}
	token = rand.Text()
	now := s.Now()
	if err := s.Store.AddSession(store.Session{TokenHash: hashToken(token), AccountID: a.ID, ActiveAt: now.UnixMilli()}, now.Add(-s.Idle).UnixMilli()); err != nil {
		return "", nil, err
	}
	s.Record(username, source, "sign-in", "accepted")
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
			return nil, err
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
	Password string `json:"password"`
}

// SaveAccount creates (id 0) or edits an account. A new password or role, or disabling it, ends its sessions.
func (s *Service) SaveAccount(id uint, in AccountInput) (*store.Account, error) {
	in.Username, in.FullName = strings.ToLower(strings.TrimSpace(in.Username)), strings.TrimSpace(in.FullName)
	var issues model.Issues
	check := func(ok bool, field, message string) {
		if !ok {
			issues = append(issues, model.Issue{Field: field, Message: message})
		}
	}
	check(usernamePattern.MatchString(in.Username), "username", "2 to 32 lower-case letters, digits, dot, dash or underscore")
	check(in.Role == store.Admin || in.Role == store.Auditor, "role", "the role is admin or auditor")
	check(len(in.FullName) <= 100, "full_name", "longer than 100 bytes")
	if in.Password != "" || id == 0 {
		check(len(in.Password) >= MinPassword, "password", "at least 10 characters are needed")
		check(len(in.Password) <= 72, "password", "longer than 72 bytes")
	}
	if issues != nil {
		return nil, issues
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
	end := a.Role != in.Role || !in.Enabled || in.Password != ""
	a.Username, a.FullName, a.Role, a.Enabled = in.Username, in.FullName, in.Role, in.Enabled
	if in.Password != "" {
		h, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
		if err != nil {
			return nil, err
		}
		a.PasswordHash = string(h)
	}
	err := s.Store.SaveAccount(a, end)
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return nil, model.Issues{{Field: "username", Message: "the name is already in use"}}
	}
	return a, err
}

// Change edits the configuration.
//
// shortcut: the revision is final at once because nothing applies it yet; the agent decides it from task 3.2 on.
func (s *Service) Change(author, source string, edit func(*model.Document) error) (store.Revision, error) {
	r, err := s.Store.Change(author, source, edit)
	return s.finish(r, err)
}

// Restore returns to an earlier revision.
func (s *Service) Restore(author, source string, number uint64) (store.Revision, error) {
	r, err := s.Store.Restore(author, source, number)
	return s.finish(r, err)
}

func (s *Service) finish(r store.Revision, err error) (store.Revision, error) {
	if err != nil || r.State != store.Pending {
		return r, err
	}
	r.State = store.Active
	return r, s.Store.Finish(r.Number, store.Active)
}
