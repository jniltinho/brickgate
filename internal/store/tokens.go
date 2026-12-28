package store

import (
	"errors"

	"gorm.io/gorm"
)

// Token lets a program use the API as an account. Only the hash of its secret is stored, and no backup has it.
type Token struct {
	ID        uint   `gorm:"primaryKey" json:"id"`
	Name      string `gorm:"size:40;uniqueIndex" json:"name"`
	Hash      string `gorm:"size:64;uniqueIndex" json:"-"`
	AccountID uint   `gorm:"index" json:"account_id"`
	Change    bool   `json:"change"`                    // or it only reads
	Networks  string `gorm:"size:1000" json:"networks"` // from where, separated by spaces; empty: wherever the console is reached from
	Until     string `gorm:"size:10" json:"until"`      // the last day, in the time zone of the firewall; empty: without end
	Enabled   bool   `json:"enabled"`
	UsedAt    int64  `json:"used_at"` // milliseconds since 1970; 0: never
	UsedFrom  string `gorm:"size:100" json:"used_from"`
}

// Tokens lists them by name.
func (s *Store) Tokens() ([]Token, error) {
	list := []Token{}
	return list, s.db.Order("name").Find(&list).Error
}

// Token finds a token by its identifier; nil when there is none.
func (s *Store) Token(id uint) (*Token, error) { return token(s.db.Where("id = ?", id)) }

// TokenByHash finds a token by the hash of its secret; nil when there is none.
func (s *Store) TokenByHash(hash string) (*Token, error) { return token(s.db.Where("hash = ?", hash)) }

func token(q *gorm.DB) (*Token, error) {
	var x []Token
	if err := q.Limit(1).Find(&x).Error; err != nil || len(x) == 0 {
		return nil, err
	}
	return &x[0], nil
}

// SaveToken creates a token, or changes what it may do. The secret and the last use stay.
func (s *Store) SaveToken(x *Token) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := notHeld(tx); err != nil {
			return err
		}
		var n int64
		if err := tx.Model(&Account{}).Where("id = ?", x.AccountID).Count(&n).Error; err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		if x.ID == 0 {
			return tx.Create(x).Error
		}
		if old, err := token(tx.Where("id = ?", x.ID)); err != nil {
			return err
		} else if old == nil {
			return ErrNotFound
		}
		return tx.Model(x).Select("Name", "AccountID", "Change", "Networks", "Until", "Enabled").Updates(x).Error
	})
}

// TouchToken records the last use.
func (s *Store) TouchToken(id uint, at int64, from string) error {
	return s.db.Model(&Token{}).Where("id = ?", id).Updates(map[string]any{"used_at": at, "used_from": from}).Error
}

// DeleteToken removes a token.
func (s *Store) DeleteToken(id uint) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := notHeld(tx); err != nil {
			return err
		}
		res := tx.Delete(&Token{}, id)
		if res.Error == nil && res.RowsAffected == 0 {
			return ErrNotFound
		}
		return res.Error
	})
}

// dropTokens leaves the accounts without tokens; the map, by the hash, brings them back if a restore is undone.
func dropTokens(tx *gorm.DB) (map[string]Token, error) {
	var list []Token
	if err := tx.Find(&list).Error; err != nil {
		return nil, err
	}
	old := map[string]Token{}
	for _, x := range list {
		old[x.Hash] = x
	}
	return old, tx.Session(&gorm.Session{AllowGlobalUpdate: true}).Delete(&Token{}).Error
}

func returnTokens(tx *gorm.DB, old map[string]Token) (err error) {
	for hash, x := range old {
		x.Hash = hash
		err = errors.Join(err, tx.Create(&x).Error)
	}
	return err
}
