package store

import (
	"errors"
	"time"

	"gorm.io/gorm"
)

// Device is one that connects with WireGuard for an account. Its private key was only in the file that it got.
type Device struct {
	ID        uint   `gorm:"primaryKey" json:"id"`
	AccountID uint   `gorm:"uniqueIndex:device_name" json:"account_id"`
	Name      string `gorm:"size:60;uniqueIndex:device_name" json:"name"`
	PublicKey string `gorm:"size:44;uniqueIndex" json:"public_key"`
	// Slot is its place in the address pool.
	Slot      uint32 `gorm:"uniqueIndex" json:"slot"`
	At        int64  `json:"at"`       // milliseconds since 1970: when its file was made
	HeardAt   int64  `json:"heard_at"` // the same; 0: never with this key
	HeardFrom string `gorm:"size:100" json:"heard_from"`
}

// ErrDevicesFull refuses a device for which WireGuard has no address left.
var ErrDevicesFull = errors.New("the address pool of WireGuard is full: choose a larger one or remove a device")

// Devices lists them.
func (s *Store) Devices() ([]Device, error) {
	list := []Device{}
	return list, s.db.Order("id").Find(&list).Error
}

// Device finds one.
func (s *Store) Device(id uint) (*Device, error) {
	var x []Device
	if err := s.db.Where("id = ?", id).Limit(1).Find(&x).Error; err != nil {
		return nil, err
	}
	if len(x) == 0 {
		return nil, ErrNotFound
	}
	return &x[0], nil
}

// AddDevice gives a device of an account with access to the VPN the first free of the given places.
func (s *Store) AddDevice(x *Device, slots uint32) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := grown(tx); err != nil { // first: it is the lock that keeps two changes from taking one place
			return err
		}
		var n int64
		if err := tx.Model(&Account{}).Where("id = ? AND vpn = ?", x.AccountID, true).Count(&n).Error; err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		var taken []uint32
		if err := tx.Model(&Device{}).Order("slot").Pluck("slot", &taken).Error; err != nil {
			return err
		}
		if x.Slot = freeSlot(taken); x.Slot >= slots {
			return ErrDevicesFull
		}
		x.At = time.Now().UnixMilli()
		return tx.Create(x).Error
	})
}

// freeSlot is the first place that is not in a sorted list.
func freeSlot(taken []uint32) (free uint32) {
	for _, n := range taken {
		if n != free {
			break
		}
		free++
	}
	return
}

// RenewDevice gives a device another key; the one before is forgotten.
func (s *Store) RenewDevice(id uint, key string) error {
	return s.changeDevice(func(tx *gorm.DB) *gorm.DB {
		return tx.Model(&Device{}).Where("id = ?", id).Updates(map[string]any{"public_key": key, "at": time.Now().UnixMilli(), "heard_at": 0, "heard_from": ""})
	})
}

// DeleteDevice removes a device.
func (s *Store) DeleteDevice(id uint) error {
	return s.changeDevice(func(tx *gorm.DB) *gorm.DB { return tx.Delete(&Device{}, id) })
}

func (s *Store) changeDevice(do func(*gorm.DB) *gorm.DB) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := grown(tx); err != nil {
			return err
		}
		res := do(tx)
		if res.Error == nil && res.RowsAffected == 0 {
			return ErrNotFound
		}
		return res.Error
	})
}

// HeardDevice notes when a key was last heard, and from where.
func (s *Store) HeardDevice(key string, at int64, from string) error {
	return s.db.Model(&Device{}).Where("public_key = ? AND heard_at < ?", key, at).Updates(map[string]any{"heard_at": at, "heard_from": from}).Error
}
