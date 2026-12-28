package store

import "gorm.io/gorm"

// SetFactor turns the second factor of an account on, or off with an empty secret.
func (s *Store) SetFactor(id uint, secret string, step int64, recovery string) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := notHeld(tx); err != nil {
			return err
		}
		return found(tx.Model(&Account{}).Where("id = ?", id).Updates(map[string]any{"second_factor": secret != "", "secret": secret, "secret_step": step, "recovery": recovery}))
	})
}

// UseStep takes a code: of two requests with the same one only the first gets true.
func (s *Store) UseStep(a *Account, step int64) (bool, error) {
	res := s.db.Model(&Account{}).Where("id = ? AND secret = ? AND secret_step < ?", a.ID, a.Secret, step).Update("secret_step", step)
	return res.RowsAffected == 1, res.Error
}

// UseRecovery takes a recovery code, by leaving the others.
func (s *Store) UseRecovery(a *Account, others string) (bool, error) {
	res := s.db.Model(&Account{}).Where("id = ? AND secret = ? AND recovery = ?", a.ID, a.Secret, a.Recovery).Update("recovery", others)
	return res.RowsAffected == 1, res.Error
}

func found(res *gorm.DB) error {
	if res.Error == nil && res.RowsAffected == 0 {
		return ErrNotFound
	}
	return res.Error
}

// Number is that of the configuration in use or waiting.
func (s *Store) Number() (n uint64, err error) {
	return n, s.db.Model(&Revision{}).Where("state <> ?", Undone).Select("COALESCE(MAX(number), 0)").Scan(&n).Error
}
