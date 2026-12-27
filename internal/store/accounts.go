package store

import (
	"errors"

	"gorm.io/gorm"
)

// Roles of an account.
const (
	Admin   = "admin"
	Auditor = "auditor"
)

// Account is a person who uses the console. Accounts are not part of the configuration: undoing a change of the
// firewall must not bring an old password back.
type Account struct {
	ID           uint   `gorm:"primaryKey" json:"id"`
	Username     string `gorm:"size:32;uniqueIndex" json:"username"`
	FullName     string `gorm:"size:100" json:"full_name"`
	Role         string `gorm:"size:10" json:"role"`
	Enabled      bool   `json:"enabled"`
	PasswordHash string `gorm:"size:72" json:"-"`
}

// Session is a signed-in browser; only the hash of its token is stored.
type Session struct {
	TokenHash string `gorm:"primaryKey;size:64"`
	AccountID uint   `gorm:"index"`
	ActiveAt  int64  // milliseconds since 1970 of the last activity of the user
}

// Event is a line of the access log: sign-ins and refusals.
type Event struct {
	ID       uint   `gorm:"primaryKey" json:"id"`
	At       int64  `gorm:"index" json:"at"`
	Username string `gorm:"size:32" json:"username"`
	Source   string `gorm:"size:100" json:"source"`
	Action   string `gorm:"size:200" json:"action"`
	Result   string `gorm:"size:200" json:"result"`
}

// ErrLastAdmin refuses a change that would leave nobody able to administer.
var ErrLastAdmin = errors.New("this is the last enabled administrator")

// AccountByName finds an account; nil when there is none.
func (s *Store) AccountByName(name string) (*Account, error) {
	return first(s.db.Where("username = ?", name))
}

// Account finds an account; nil when there is none.
func (s *Store) Account(id uint) (*Account, error) { return first(s.db.Where("id = ?", id)) }

func first(q *gorm.DB) (*Account, error) {
	var a []Account
	if err := q.Limit(1).Find(&a).Error; err != nil || len(a) == 0 {
		return nil, err
	}
	return &a[0], nil
}

// Accounts lists the accounts by name.
func (s *Store) Accounts() ([]Account, error) {
	var a []Account
	return a, s.db.Order("username").Find(&a).Error
}

// SaveAccount creates or replaces an account. endSessions signs it out everywhere.
func (s *Store) SaveAccount(a *Account, endSessions bool) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(a).Error; err != nil {
			return err
		}
		if endSessions {
			if err := tx.Where("account_id = ?", a.ID).Delete(&Session{}).Error; err != nil {
				return err
			}
		}
		return keepAdmin(tx)
	})
}

// DeleteAccount removes an account and its sessions.
func (s *Store) DeleteAccount(id uint) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("account_id = ?", id).Delete(&Session{}).Error; err != nil {
			return err
		}
		res := tx.Delete(&Account{}, id)
		if res.Error == nil && res.RowsAffected == 0 {
			return ErrNotFound
		}
		return errors.Join(res.Error, keepAdmin(tx))
	})
}

func keepAdmin(tx *gorm.DB) error {
	var n int64
	if err := tx.Model(&Account{}).Where("role = ? AND enabled = ?", Admin, true).Count(&n).Error; err != nil {
		return err
	}
	if n == 0 {
		return ErrLastAdmin
	}
	return nil
}

// AddSession stores a session and forgets those idle since before the given time.
func (s *Store) AddSession(x Session, idleSince int64) error {
	if err := s.db.Where("active_at < ?", idleSince).Delete(&Session{}).Error; err != nil {
		return err
	}
	return s.db.Create(&x).Error
}

// Session finds a session; nil when there is none.
func (s *Store) Session(hash string) (*Session, error) {
	var x []Session
	if err := s.db.Where("token_hash = ?", hash).Limit(1).Find(&x).Error; err != nil || len(x) == 0 {
		return nil, err
	}
	return &x[0], nil
}

// TouchSession records activity of the user.
func (s *Store) TouchSession(hash string, at int64) error {
	return s.db.Model(&Session{}).Where("token_hash = ?", hash).Update("active_at", at).Error
}

// DeleteSession ends a session.
func (s *Store) DeleteSession(hash string) error {
	return s.db.Where("token_hash = ?", hash).Delete(&Session{}).Error
}

// AddEvent writes a line of the access log.
func (s *Store) AddEvent(e Event) error { return s.db.Create(&e).Error }

// Events lists the access log, newest first.
func (s *Store) Events(limit int) ([]Event, error) {
	var e []Event
	return e, s.db.Order("id DESC").Limit(limit).Find(&e).Error
}
