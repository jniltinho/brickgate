package store

import "gorm.io/gorm"

// MailAccount is the password for a mail server. It is only for the server and the user that it was typed for: a change
// of the configuration never sends it to another one.
type MailAccount struct {
	ID       uint   `gorm:"primaryKey" json:"-"`
	Server   string `gorm:"size:255" json:"server,omitempty"`
	Username string `gorm:"size:200" json:"username,omitempty"`
	Password string `gorm:"size:400" json:"password,omitempty"`
}

// Mail is a message that waits for the mail server.
type Mail struct {
	ID      uint  `gorm:"primaryKey"`
	At      int64 // milliseconds since 1970
	Subject string
	Body    string `gorm:"type:text"`
}

// AlertState is what was told already, as JSON; it is one row.
type AlertState struct {
	ID    uint   `gorm:"primaryKey"`
	State string `gorm:"type:longtext"`
}

// MailAccount is empty without a password.
func (s *Store) MailAccount() (MailAccount, error) { return mailAccount(s.db) }

func mailAccount(tx *gorm.DB) (MailAccount, error) {
	var m []MailAccount
	if err := tx.Find(&m).Error; err != nil || len(m) == 0 {
		return MailAccount{}, err
	}
	return m[0], nil
}

// PutMailAccount replaces it; one without a password leaves none.
func (s *Store) PutMailAccount(m MailAccount) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := notHeld(tx); err != nil {
			return err
		}
		return putMailAccount(tx, m)
	})
}

func putMailAccount(tx *gorm.DB, m MailAccount) error {
	if m.Password == "" {
		return tx.Where("id = 1").Delete(&MailAccount{}).Error
	}
	m.ID = 1
	return tx.Save(&m).Error
}

// Alerts is the state that SaveAlerts kept.
func (s *Store) Alerts() (string, error) {
	var a []AlertState
	if err := s.db.Find(&a).Error; err != nil || len(a) == 0 {
		return "", err
	}
	return a[0].State, nil
}

// SaveAlerts keeps the state and, in the same transaction, the message about it, if there is one: a stop in between
// neither loses nor repeats it.
func (s *Store) SaveAlerts(state string, m *Mail) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if m != nil {
			if err := tx.Create(m).Error; err != nil {
				return err
			}
		}
		return tx.Save(&AlertState{1, state}).Error
	})
}

// Mails are those that wait, the oldest first.
func (s *Store) Mails() ([]Mail, error) {
	var out []Mail
	return out, s.db.Order("id").Find(&out).Error
}

// DeleteMail removes one that was delivered, or that is too old.
func (s *Store) DeleteMail(id uint) error { return s.db.Delete(&Mail{}, id).Error }
