package service

import "go-astaro/internal/agent"

// Shell tells what the SSH server does and who can use it; nothing without an agent.
func (s *Service) Shell() (agent.ShellStatus, error) {
	if s.Agent == nil {
		return agent.ShellStatus{Users: []agent.ShellUser{}}, nil
	}
	return s.Agent.Shell()
}

// SetShellPassword gives a user of the machine another password. It is kept nowhere here.
func (s *Service) SetShellPassword(user, password string) error {
	if s.Agent == nil {
		return ErrNoAgent
	}
	return s.Agent.SetShellPassword(user, password)
}
