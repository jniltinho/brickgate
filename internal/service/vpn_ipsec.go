package service

import "go-astaro/internal/model"

// SetSiteKey stores the preshared key of an IPsec connection; nothing gives it back.
func (s *Service) SetSiteKey(id model.ID, key string) (name string, err error) {
	if name, err = s.site(id); err == nil {
		err = s.Agent.SetSiteKey(id, key)
	}
	return name, err
}
