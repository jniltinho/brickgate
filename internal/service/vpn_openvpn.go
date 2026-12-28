package service

import (
	"go-astaro/internal/agent"
	"go-astaro/internal/model"
)

// IssueFile makes the client file of an account; the one before stops working.
func (s *Service) IssueFile(id uint) (name, text string, err error) {
	a, err := s.vpnAccount(id)
	if err != nil {
		return "", "", err
	}
	f, err := s.Agent.IssueClientFile(model.Account(id))
	if err != nil {
		return "", "", err
	}
	if err := s.Store.SetCertificate(id, f.Serial, f.Expires.UnixMilli()); err != nil {
		return "", "", err
	}
	s.tellAgent()
	return a.Username, f.Text, nil
}

// RevokeFile leaves an account without a valid client file.
func (s *Service) RevokeFile(id uint) error {
	if _, err := s.vpnAccount(id); err != nil {
		return err
	}
	if err := s.Store.SetCertificate(id, "", 0); err != nil {
		return err
	}
	s.tellAgent()
	return nil
}

// VPNStatus tells who is connected.
func (s *Service) VPNStatus() (agent.VPNStatus, error) {
	if s.Agent == nil {
		return agent.VPNStatus{Connections: []agent.Connection{}}, nil
	}
	st, err := s.Agent.VPN(0)
	st.Events = nil // they are in the access log
	return st, err
}

// EndConnection closes a connection and tells whose it was.
func (s *Service) EndConnection(id uint64) (string, error) {
	st, err := s.VPNStatus()
	if err != nil {
		return "", err
	}
	for _, c := range st.Connections {
		if c.ID == id {
			return c.Username, s.Agent.EndConnection(id)
		}
	}
	return "", agent.ErrNoConnection
}
