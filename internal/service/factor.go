package service

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"brickgate/internal/model"
	"brickgate/internal/store"
)

var (
	// ErrCodeNeeded answers a right password of an account with a second factor.
	ErrCodeNeeded = errors.New("the code of the second factor is needed")
	// ErrCode refuses a code: wrong, old or used before.
	ErrCode = errors.New("this code is not valid, or was used before")
	// ErrFactorOn refuses to set up what is there.
	ErrFactorOn = errors.New("the second factor is already on")
	// ErrFactorOff refuses to remove what is not there.
	ErrFactorOff = errors.New("this account has no second factor")
	// ErrFactorStart asks to begin again, after a restart of the server or too long a time.
	ErrFactorStart = errors.New("the set-up of the second factor has ended: start again")
)

const (
	codeTime      = 30 // seconds, as every application has it
	recoveryCodes = 10
	setUpTime     = 15 * time.Minute
)

type factors struct {
	mu      sync.Mutex
	started map[uint]start

	number   uint64 // of the configuration that demanded is of
	known    bool
	demanded bool
}

type start struct {
	secret string
	at     time.Time
}

// totp is RFC 6238 with HMAC-SHA-1 and six digits.
func totp(secret []byte, step int64) string {
	m := hmac.New(sha1.New, secret)
	_ = binary.Write(m, binary.BigEndian, step)
	h := m.Sum(nil)
	at := h[len(h)-1] & 15
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(h[at:])&0x7fffffff)%1_000_000)
}

// stepOf finds the time of a code, a step before and after now included; 0 when it is of no time.
func stepOf(secret, code string, now time.Time) int64 {
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil || len(key) == 0 {
		return 0
	}
	for d := int64(-1); d <= 1; d++ {
		if step := now.Unix()/codeTime + d; hmac.Equal([]byte(totp(key, step)), []byte(code)) {
			return step
		}
	}
	return 0
}

func plainCode(code string) string {
	return strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(code))
}

// useCode accepts a code of the application or a recovery code, each only once.
func (s *Service) useCode(a *store.Account, code string) (recovery bool, err error) {
	code = plainCode(code)
	if step := stepOf(a.Secret, code, s.Now()); step > 0 {
		if ok, err := s.Store.UseStep(a, step); err != nil || ok {
			return false, err
		}
		return false, ErrCode
	}
	all := strings.Fields(a.Recovery)
	if i := slices.Index(all, hashToken(code)); i >= 0 {
		if ok, err := s.Store.UseRecovery(a, strings.Join(slices.Delete(all, i, i+1), " ")); err != nil || ok {
			return true, err
		}
	}
	return false, ErrCode
}

// StartFactor gives a new secret; nothing changes for the account until FinishFactor has a code of it.
func (s *Service) StartFactor(a *store.Account) (secret, uri string, err error) {
	if a.SecondFactor {
		return "", "", ErrFactorOn
	}
	key := make([]byte, 20)
	_, _ = rand.Read(key) // it never fails
	secret = base32.StdEncoding.EncodeToString(key)
	s.factors.mu.Lock()
	defer s.factors.mu.Unlock()
	if s.factors.started == nil {
		s.factors.started = map[uint]start{}
	}
	s.factors.started[a.ID] = start{secret, s.Now()}
	name := "BrickGate"
	if d, _, err := s.Store.Current(); err == nil {
		if h := d.Index()["system"].Data.(*model.System).Hostname; h != "" {
			name = h
		}
	}
	return secret, "otpauth://totp/" + url.PathEscape(name+":"+a.Username) + "?" + url.Values{"secret": {secret}, "issuer": {name}}.Encode(), nil
}

// FinishFactor turns the second factor on with a first code, and gives the recovery codes.
func (s *Service) FinishFactor(a *store.Account, code, source string) ([]string, error) {
	if a.SecondFactor {
		return nil, ErrFactorOn
	}
	s.factors.mu.Lock()
	x, ok := s.factors.started[a.ID]
	s.factors.mu.Unlock()
	if !ok || s.Now().Sub(x.at) > setUpTime {
		return nil, ErrFactorStart
	}
	step := stepOf(x.secret, plainCode(code), s.Now())
	if step == 0 {
		return nil, model.Issues{{Field: "code", Message: "this code is not valid: look at the clock of the telephone and of the firewall"}}
	}
	var codes, hashes []string
	for range recoveryCodes {
		c := rand.Text()[:16]
		codes, hashes = append(codes, c[:4]+"-"+c[4:8]+"-"+c[8:12]+"-"+c[12:]), append(hashes, hashToken(c))
	}
	if err := s.Store.SetFactor(a.ID, x.secret, step, strings.Join(hashes, " ")); err != nil {
		return nil, err
	}
	s.factors.mu.Lock()
	delete(s.factors.started, a.ID)
	s.factors.mu.Unlock()
	s.Record(a.Username, source, "second factor", "turned on")
	return codes, nil
}

// EndFactor turns off one's own second factor, with a code: a browser left open is not enough.
func (s *Service) EndFactor(a *store.Account, code, source string) error {
	if !a.SecondFactor {
		return ErrFactorOff
	}
	if ok, _ := s.failures.Try(a.Username, source, s.Now()); !ok {
		return ErrThrottled
	}
	if _, err := s.useCode(a, code); err != nil {
		if errors.Is(err, ErrCode) {
			s.Record(a.Username, source, "second factor", "refused: a wrong code to turn it off")
			return model.Issues{{Field: "code", Message: err.Error()}}
		}
		return err
	}
	s.failures.Passed(a.Username, source)
	return s.RemoveFactor(a, a.Username, source)
}

// RemoveFactor turns off the second factor of an account, for who lost it.
func (s *Service) RemoveFactor(a *store.Account, by, source string) error {
	if !a.SecondFactor {
		return ErrFactorOff
	}
	if err := s.Store.SetFactor(a.ID, "", 0, ""); err != nil {
		return err
	}
	s.Record(by, source, "second factor of "+a.Username, "turned off")
	return nil
}

// MustSetUp tells whether an account may do nothing before it has a second factor.
func (s *Service) MustSetUp(a *store.Account) (bool, error) {
	if a.SecondFactor {
		return false, nil
	}
	n, err := s.Store.Number() // asked at every request: the whole configuration is read only when it is another one
	if err != nil {
		return false, err
	}
	s.factors.mu.Lock()
	defer s.factors.mu.Unlock()
	if !s.factors.known || s.factors.number != n {
		d, r, err := s.Store.Current()
		if err != nil {
			return false, err
		}
		s.factors.demanded, s.factors.number, s.factors.known = d.Index()["console"].Data.(*model.Console).SecondFactor, r.Number, true
	}
	return s.factors.demanded, nil
}
