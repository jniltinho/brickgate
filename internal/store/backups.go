package store

import (
	"encoding/json"
	"errors"

	"gorm.io/gorm"

	"brickgate/internal/model"
)

// Backup is a copy of the firewall as it was; Content is written by the package backup.
type Backup struct {
	ID      uint   `gorm:"primaryKey" json:"id"`
	At      int64  `json:"at"` // milliseconds since 1970
	Author  string `gorm:"size:100" json:"author"`
	Comment string `gorm:"size:200" json:"comment"`
	Version string `gorm:"size:50" json:"version"`
	Auto    bool   `gorm:"index" json:"auto"`
	Content []byte `gorm:"type:longblob" json:"-"`
}

// Certificate is one that the console serves instead of its own, in PEM.
type Certificate struct {
	ID    uint   `gorm:"primaryKey" json:"-"`
	Chain string `gorm:"type:longtext" json:"chain"`
	Key   string `gorm:"type:longtext" json:"key"`
}

// Held is what a restore replaced. It returns with the revision, unless that is confirmed.
type Held struct {
	Revision uint64 `gorm:"primaryKey;autoIncrement:false"`
	Before   []byte `gorm:"type:longblob"`
}

type before struct {
	Accounts    []Full
	Certificate Certificate
	Mail        MailAccount
	IPS         IPSAccount
	Tokens      map[string]Token // by the hash
	Devices     []Device
}

// Full is an account with what no answer of the API has.
type Full struct {
	Account
	PasswordHash string  `json:"password_hash"`
	VPNSlot      *uint32 `json:"vpn_slot"`
	VPNSerial    string  `json:"vpn_serial"`
	Secret       string  `json:"secret,omitempty"`
	Recovery     string  `json:"recovery,omitempty"`
}

// Fulls opens a list of accounts.
func Fulls(list []Account) []Full {
	out := []Full{}
	for _, a := range list {
		out = append(out, Full{a, a.PasswordHash, a.VPNSlot, a.VPNSerial, a.Secret, a.Recovery})
	}
	return out
}

// Accounts closes it again.
func Accounts(list []Full) []Account {
	out := []Account{}
	for _, f := range list {
		a := f.Account
		a.PasswordHash, a.VPNSlot, a.VPNSerial, a.Secret, a.Recovery = f.PasswordHash, f.VPNSlot, f.VPNSerial, f.Secret, f.Recovery
		out = append(out, a)
	}
	return out
}

// AddBackup stores a copy. Of the automatic ones only the newest are kept.
func (s *Store) AddBackup(b *Backup, keep int) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(b).Error; err != nil || !b.Auto {
			return err
		}
		var old []uint
		if err := tx.Model(&Backup{}).Where("auto = ?", true).Order("id DESC").Offset(keep).Limit(1000).Pluck("id", &old).Error; err != nil || len(old) == 0 {
			return err
		}
		return tx.Delete(&Backup{}, old).Error
	})
}

// Backups lists the copies, newest first, without their content.
func (s *Store) Backups() ([]Backup, error) {
	list := []Backup{}
	return list, s.db.Omit("content").Order("id DESC").Find(&list).Error
}

// Backup reads a copy.
func (s *Store) Backup(id uint) (*Backup, error) {
	var b []Backup
	if err := s.db.Where("id = ?", id).Find(&b).Error; err != nil {
		return nil, err
	}
	if len(b) == 0 {
		return nil, ErrNotFound
	}
	return &b[0], nil
}

// DeleteBackup removes a copy.
func (s *Store) DeleteBackup(id uint) error {
	res := s.db.Delete(&Backup{}, id)
	if res.Error == nil && res.RowsAffected == 0 {
		return ErrNotFound
	}
	return res.Error
}

// LastAuto is when the newest automatic copy was made, or 0.
func (s *Store) LastAuto() (at int64, err error) {
	return at, s.db.Model(&Backup{}).Where("auto = ?", true).Select("COALESCE(MAX(at), 0)").Scan(&at).Error
}

// Certificate is the uploaded or restored one; empty without one.
func (s *Store) Certificate() (Certificate, error) { return certificate(s.db) }

func certificate(tx *gorm.DB) (Certificate, error) {
	var c []Certificate
	if err := tx.Find(&c).Error; err != nil || len(c) == 0 {
		return Certificate{}, err
	}
	return c[0], nil
}

// PutCertificate replaces it; an empty one leaves none.
func (s *Store) PutCertificate(c Certificate) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := notHeld(tx); err != nil {
			return err
		}
		return putCertificate(tx, c)
	})
}

func putCertificate(tx *gorm.DB, c Certificate) error {
	if c.Chain == "" {
		return tx.Where("id = 1").Delete(&Certificate{}).Error
	}
	c.ID = 1
	return tx.Save(&c).Error
}

// notHeld refuses a change that the undo of a restore would lose.
func notHeld(tx *gorm.DB) error {
	var n int64
	if err := tx.Model(&Held{}).Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		return ErrPending
	}
	return nil
}

// RestoreBackup writes a configuration as a pending revision and, in the same transaction, replaces the accounts, the
// certificate, the mail account and the code for the rules of Snort, which return if the revision is undone. Everybody is signed out, and the tokens of the API, whose
// accounts are gone, return only with the undo.
func (s *Store) RestoreBackup(author, source string, d *model.Document, accounts []Account, devices []Device, c Certificate, m MailAccount, i IPSAccount) (Revision, error) {
	edit := func(to *model.Document) error { *to = *d.Clone(); return nil }
	return s.change(author, source, edit, func(tx *gorm.DB, number uint64) error {
		if err := grown(tx); err != nil {
			return err
		}
		var old before
		var list []Account
		if err := tx.Order("id").Find(&list).Error; err != nil {
			return err
		}
		old.Accounts = Fulls(list)
		var err error
		if old.Certificate, err = certificate(tx); err != nil {
			return err
		}
		if old.Mail, err = mailAccount(tx); err != nil {
			return err
		}
		if old.IPS, err = ipsAccount(tx); err != nil {
			return err
		}
		if old.Tokens, err = dropTokens(tx); err != nil {
			return err
		}
		if err := tx.Order("id").Find(&old.Devices).Error; err != nil {
			return err
		}
		b, err := json.Marshal(old)
		if err != nil {
			return err
		}
		if err := replaceAccess(tx, accounts, devices, c, m, i); err != nil {
			return err
		}
		if err := keepAdmin(tx); err != nil {
			return err
		}
		return tx.Create(&Held{number, b}).Error
	})
}

func replaceAccess(tx *gorm.DB, accounts []Account, devices []Device, c Certificate, m MailAccount, i IPSAccount) error {
	all := tx.Session(&gorm.Session{AllowGlobalUpdate: true})
	if err := errors.Join(all.Delete(&Session{}).Error, all.Delete(&Account{}).Error, all.Delete(&Device{}).Error); err != nil {
		return err
	}
	if len(accounts) > 0 {
		if err := tx.Create(&accounts).Error; err != nil {
			return err
		}
	}
	if len(devices) > 0 {
		if err := tx.Create(&devices).Error; err != nil {
			return err
		}
	}
	return errors.Join(putCertificate(tx, c), putMailAccount(tx, m), putIPSAccount(tx, i))
}

// release ends the time in which a restore can be undone, and undoes it if that is what happened.
func release(tx *gorm.DB, number uint64, state string) error {
	var h []Held
	if err := tx.Where("revision = ?", number).Find(&h).Error; err != nil || len(h) == 0 {
		return err
	}
	if err := tx.Where("revision = ?", number).Delete(&Held{}).Error; err != nil || state != Undone {
		return err
	}
	var old before
	if err := json.Unmarshal(h[0].Before, &old); err != nil {
		return err
	}
	return errors.Join(grown(tx), replaceAccess(tx, Accounts(old.Accounts), old.Devices, old.Certificate, old.Mail, old.IPS), returnTokens(tx, old.Tokens))
}
