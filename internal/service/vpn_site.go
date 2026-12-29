package service

import (
	"brickgate/internal/agent"
	"brickgate/internal/model"
	"brickgate/internal/store"
)

// Sites are the tunnels to other firewalls, with their state; none without an agent.
func (s *Service) Sites() ([]agent.SiteStatus, error) {
	if s.Agent == nil {
		return []agent.SiteStatus{}, nil
	}
	list, err := s.Agent.Sites()
	if list == nil {
		list = []agent.SiteStatus{}
	}
	return list, err
}

func (s *Service) site(id model.ID) (string, error) {
	d, _, _, err := s.Current()
	if err != nil {
		return "", err
	}
	o := d.Index()[id]
	if o == nil {
		return "", store.ErrNotFound
	}
	if _, ok := o.Data.(model.Tunnel); !ok {
		return "", store.ErrNotFound
	}
	if s.Agent == nil {
		return "", ErrNoAgent
	}
	return o.Name, nil
}

// IssueSite makes the file of the other end of a tunnel; the one before stops working.
func (s *Service) IssueSite(id model.ID) (name, text string, err error) {
	if name, err = s.site(id); err == nil {
		text, err = s.Agent.IssueSite(id)
	}
	return name, text, err
}

// InstallSite puts the file that the other end made in use.
func (s *Service) InstallSite(id model.ID, text string) (name string, err error) {
	if name, err = s.site(id); err == nil {
		err = s.Agent.InstallSite(id, text)
	}
	return name, err
}

// RestartSite ends a tunnel, which then starts again.
func (s *Service) RestartSite(id model.ID) (name string, err error) {
	if name, err = s.site(id); err == nil {
		err = s.Agent.RestartSite(id)
	}
	return name, err
}
