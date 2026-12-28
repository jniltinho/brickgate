package store

import "gorm.io/gorm"

// Usage is what one local host sent and received in one hour on one interface. Host "" are those that are not kept
// one by one, and Applications has "" for the same reason.
type Usage struct {
	Hour         int64                `gorm:"primaryKey;autoIncrement:false"` // milliseconds, its start
	Interface    string               `gorm:"primaryKey;size:64"`             // of the configuration
	Host         string               `gorm:"primaryKey;size:45"`
	Sent         uint64               // bytes
	Received     uint64               // bytes
	Applications map[string][2]uint64 `gorm:"serializer:json;type:text"` // the same
}

// SetUsage replaces an hour.
func (s *Store) SetUsage(hour int64, rows []Usage) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("hour = ?", hour).Delete(&Usage{}).Error; err != nil || len(rows) == 0 {
			return err
		}
		return tx.CreateInBatches(rows, 100).Error
	})
}

// EachUsage gives the rows from a time on and before another one, by hour, without holding them all. Empty: any.
func (s *Store) EachUsage(from, to int64, inter, host string, do func(Usage)) error {
	q := s.db.Model(&Usage{}).Where("hour >= ? AND hour < ?", from, to)
	if inter != "" {
		q = q.Where("interface = ?", inter)
	}
	if host != "" {
		q = q.Where("host = ?", host)
	}
	rows, err := q.Order("hour").Rows()
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var x Usage
		if err := s.db.ScanRows(rows, &x); err != nil {
			return err
		}
		do(x)
	}
	return rows.Err()
}

// TrimUsage deletes what is older, an hour at a time: a change of the configuration does not wait for all of it.
func (s *Store) TrimUsage(oldest int64) error {
	for {
		var x []Usage
		if err := s.db.Select("hour").Where("hour < ?", oldest).Order("hour").Limit(1).Find(&x).Error; err != nil || len(x) == 0 {
			return err
		}
		if err := s.db.Where("hour = ?", x[0].Hour).Delete(&Usage{}).Error; err != nil {
			return err
		}
	}
}

// ForgetUsage deletes a host, a day at a time for the same reason.
func (s *Store) ForgetUsage(host string) error {
	const day = 24 * 3600 * 1000
	for from := int64(0); ; {
		var x []Usage
		if err := s.db.Select("hour").Where("hour >= ?", from).Order("hour").Limit(1).Find(&x).Error; err != nil || len(x) == 0 {
			return err
		}
		from = x[0].Hour + day
		if err := s.db.Where("hour >= ? AND hour < ? AND host = ?", x[0].Hour, from, host).Delete(&Usage{}).Error; err != nil {
			return err
		}
	}
}
