package store

// Sample is what one minute was like.
type Sample struct {
	At      int64                `gorm:"primaryKey;autoIncrement:false"` // milliseconds, start of the minute
	Seconds float64              // that were measured: less than 60 around a start
	CPU     float64              // percent
	Memory  float64              // percent
	Allowed uint64               // packets
	Blocked uint64               // packets
	Clients int                  // of the VPN
	Traffic map[string][2]uint64 `gorm:"serializer:json;type:text"` // bytes received and sent, by device
}

// AddSample keeps a minute; a second part of the same one replaces the first. What is older than the limit goes.
func (s *Store) AddSample(x Sample, oldest int64) error {
	if err := s.db.Save(&x).Error; err != nil {
		return err
	}
	return s.db.Where("at < ?", oldest).Delete(&Sample{}).Error
}

// Samples are those from a time on, the oldest first.
func (s *Store) Samples(from int64) ([]Sample, error) {
	var out []Sample
	return out, s.db.Where("at >= ?", from).Order("at").Find(&out).Error
}
