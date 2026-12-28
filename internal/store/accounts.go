package store

import (
	"errors"

	"gorm.io/gorm"
)

// Roles of an account.
const (
	Admin   = "admin"
	Auditor = "auditor"
	NoRole  = "none" // only the VPN
)

// Account is a person who uses the console, the VPN or both. Accounts are not part of the configuration: undoing a change of the
// firewall must not bring an old password back.
type Account struct {
	ID           uint   `gorm:"primaryKey" json:"id"`
	Username     string `gorm:"size:32;uniqueIndex" json:"username"`
	FullName     string `gorm:"size:100" json:"full_name"`
	Role         string `gorm:"size:10" json:"role"`
	Enabled      bool   `json:"enabled"`
	PasswordHash string `gorm:"size:72" json:"-"`

	SecondFactor bool   `json:"second_factor"`
	Secret       string `gorm:"size:32" json:"-"`  // of the codes, in base 32: it has to be readable to be compared
	SecretStep   int64  `json:"-"`                 // time of the last code that was accepted
	Recovery     string `gorm:"size:700" json:"-"` // hashes of the codes that are left

	VPN bool `json:"vpn"`
	// VPNSlot is the place of the account in the address pools; none without access to the VPN.
	VPNSlot *uint32 `gorm:"uniqueIndex" json:"-"`
	// VPNSerial is the one valid certificate.
	VPNSerial  string `gorm:"size:50" json:"-"`
	VPNExpires int64  `json:"vpn_expires"` // milliseconds since 1970; 0 without a certificate
}

// VPNState counts the changes of the accounts, so that the agent refuses an older list.
type VPNState struct {
	ID      uint `gorm:"primaryKey"`
	Version uint64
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

// ErrPoolFull refuses an account for which the VPN has no address left.
var ErrPoolFull = errors.New("the address pool of the VPN is full: choose a larger one or take the access from another account")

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

// SaveAccount creates or replaces an account. endSessions signs it out everywhere. An account that gets access to the
// VPN takes the first free of the given places.
func (s *Store) SaveAccount(a *Account, endSessions bool, slots uint32) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := grown(tx); err != nil { // first: it is the lock that keeps two changes from taking one place
			return err
		}
		if a.ID != 0 { // a certificate or a second factor may have come or gone since the account was read
			var now Account
			if err := tx.Take(&now, a.ID).Error; errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrNotFound
			} else if err != nil {
				return err
			}
			a.VPNSlot, a.VPNSerial, a.VPNExpires = now.VPNSlot, now.VPNSerial, now.VPNExpires
			a.SecondFactor, a.Secret, a.SecretStep, a.Recovery = now.SecondFactor, now.Secret, now.SecretStep, now.Recovery
		}
		switch {
		case !a.VPN:
			a.VPNSlot, a.VPNSerial, a.VPNExpires = nil, "", 0
			if err := tx.Where("account_id = ?", a.ID).Delete(&Device{}).Error; err != nil {
				return err
			}
		case a.VPNSlot == nil:
			var taken []uint32
			if err := tx.Model(&Account{}).Where("vpn_slot IS NOT NULL").Order("vpn_slot").Pluck("vpn_slot", &taken).Error; err != nil {
				return err
			}
			free := freeSlot(taken)
			if free >= slots {
				return ErrPoolFull
			}
			a.VPNSlot = &free
		}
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
		if err := errors.Join(tx.Where("account_id = ?", id).Delete(&Session{}).Error, tx.Where("account_id = ?", id).Delete(&Token{}).Error, tx.Where("account_id = ?", id).Delete(&Device{}).Error); err != nil {
			return err
		}
		if err := grown(tx); err != nil {
			return err
		}
		res := tx.Delete(&Account{}, id)
		if res.Error == nil && res.RowsAffected == 0 {
			return ErrNotFound
		}
		return errors.Join(res.Error, keepAdmin(tx))
	})
}

// SetCertificate makes a certificate the only valid one of an account; an empty serial leaves none.
func (s *Store) SetCertificate(id uint, serial string, expires int64) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := grown(tx); err != nil {
			return err
		}
		res := tx.Model(&Account{}).Where("id = ? AND vpn = ?", id, true).Updates(map[string]any{"vpn_serial": serial, "vpn_expires": expires})
		if res.Error == nil && res.RowsAffected == 0 {
			return ErrNotFound
		}
		return res.Error
	})
}

// grown counts a change of the accounts; none is made while a restore waits, whose undo would lose it.
func grown(tx *gorm.DB) error {
	if err := notHeld(tx); err != nil {
		return err
	}
	res := tx.Model(&VPNState{}).Where("id = 1").Update("version", gorm.Expr("version + 1"))
	if res.Error == nil && res.RowsAffected == 0 {
		return tx.Create(&VPNState{ID: 1, Version: 1}).Error
	}
	return res.Error
}

// VPNAccounts lists the accounts with access to the VPN and the version of the list.
func (s *Store) VPNAccounts() (version uint64, list []Account, err error) {
	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&VPNState{}).Select("COALESCE(MAX(version), 0)").Scan(&version).Error; err != nil {
			return err
		}
		return tx.Where("vpn = ?", true).Order("id").Find(&list).Error
	})
	return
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

const keepEvents = 100_000

// AddEvent writes a line of the access log, and removes the oldest over the limit.
func (s *Store) AddEvent(e Event) error {
	if err := s.db.Create(&e).Error; err != nil || e.ID <= keepEvents {
		return err
	}
	return s.db.Where("id <= ?", e.ID-keepEvents).Delete(&Event{}).Error
}

// Events lists the access log, newest first.
func (s *Store) Events(limit int) ([]Event, error) {
	var e []Event
	return e, s.db.Order("id DESC").Limit(limit).Find(&e).Error
}
