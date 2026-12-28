package store

import (
	"crypto/sha256"
	"encoding/hex"

	"gorm.io/gorm"

	"brickgate/internal/model"
)

// Setup is the first setup of a machine, from its start at the screen until its confirmation: one row, or none. Only
// root makes it, so without it no request of the network can begin one.
type Setup struct {
	ID       uint8  `gorm:"primaryKey;autoIncrement:false"`
	Code     string `gorm:"size:64"` // hash; empty when it was used
	CodeEnds int64  // milliseconds since 1970
	Session  string `gorm:"size:64"` // hash
	Other    string `gorm:"size:64"` // address of another DHCP server on the internal card
	Problem  string `gorm:"size:250"`
	// Revision has the final configuration and waits; its administrator is made when it is confirmed. 0: there is only the
	// provisional one
	Revision     uint64
	Username     string `gorm:"size:32"`
	PasswordHash string `gorm:"size:100"`
}

// Opened tells whether the hash of a token is that of the session.
func (x *Setup) Opened(token string) bool {
	sum := sha256.Sum256([]byte(token))
	return x.Session != "" && x.Session == hex.EncodeToString(sum[:])
}

// Setup is the one that has not ended, or nil.
func (s *Store) Setup() (*Setup, error) {
	var x []Setup
	if err := s.db.Find(&x).Error; err != nil || len(x) == 0 {
		return nil, err
	}
	return &x[0], nil
}

// StartSetup begins it, or begins it again: a code or a session of before opens nothing.
func (s *Store) StartSetup(other string) error { return s.db.Save(&Setup{ID: 1, Other: other}).Error }

// SetCode replaces the code and ends the session.
func (s *Store) SetCode(hash string, ends int64) error {
	return s.db.Model(&Setup{}).Where("id = 1").Updates(map[string]any{"code": hash, "code_ends": ends, "session": ""}).Error
}

// TakeCode opens the session for a code: of two requests with the same one only the first gets true.
func (s *Store) TakeCode(hash string, now int64, session string) (bool, error) {
	res := s.db.Model(&Setup{}).Where("code = ? AND code_ends > ?", hash, now).Updates(map[string]any{"code": "", "session": session})
	return res.RowsAffected == 1, res.Error
}

// SetProblem tells why the last configuration was not kept.
func (s *Store) SetProblem(text string) error {
	return s.db.Model(&Setup{}).Where("id = 1").Update("problem", text).Error
}

// DropSetup forgets one that was begun and is not gone on with.
func (s *Store) DropSetup() error { return s.db.Where("id = 1").Delete(&Setup{}).Error }

// ChangeSetup writes the final configuration as a pending revision, with the administrator that its confirmation makes,
// while the session is still the one that asked: a new code may have ended it meanwhile.
func (s *Store) ChangeSetup(session, author, source string, edit func(*model.Document) error, username, passwordHash string) (Revision, error) {
	return s.change(author, source, edit, func(tx *gorm.DB, number uint64) error {
		return found(tx.Model(&Setup{}).Where("id = 1 AND session = ?", session).Updates(map[string]any{"revision": number, "username": username, "password_hash": passwordHash, "problem": ""}))
	})
}

// releaseSetup ends the setup with its administrator, in the transaction that makes the revision final: there is no
// moment with the one and without the other. An undone revision leaves the provisional configuration.
func releaseSetup(tx *gorm.DB, number uint64, state string) error {
	var x []Setup
	if err := tx.Find(&x).Error; err != nil || len(x) == 0 {
		return err
	}
	if x[0].Revision == number {
		if state == Undone {
			return tx.Model(&Setup{}).Where("id = 1").Updates(map[string]any{"revision": 0, "username": "", "password_hash": ""}).Error
		}
		if err := tx.Create(&Account{Username: x[0].Username, PasswordHash: x[0].PasswordHash, Role: Admin, Enabled: true}).Error; err != nil {
			return err
		}
	}
	var n int64 // a backup that was restored in place of the setup brought its own
	if err := tx.Model(&Account{}).Count(&n).Error; err != nil || n == 0 {
		return err
	}
	return tx.Where("id = 1").Delete(&Setup{}).Error
}
