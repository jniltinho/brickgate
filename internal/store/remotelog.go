package store

// LogPlace is up to where the firewall log was sent, and to which server; it is one row, and is in no backup.
type LogPlace struct {
	ID     uint   `gorm:"primaryKey"`
	Target string `gorm:"size:300"`
	Place  string `gorm:"size:100"`
}

// LogPlace is empty when nothing is sent.
func (s *Store) LogPlace() (LogPlace, error) {
	var p []LogPlace
	if err := s.db.Find(&p).Error; err != nil || len(p) == 0 {
		return LogPlace{}, err
	}
	return p[0], nil
}

// PutLogPlace replaces it; one without a target leaves none.
func (s *Store) PutLogPlace(p LogPlace) error {
	if p.Target == "" {
		return s.db.Where("id = 1").Delete(&LogPlace{}).Error
	}
	p.ID = 1
	return s.db.Save(&p).Error
}
