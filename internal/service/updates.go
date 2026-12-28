package service

import (
	"fmt"
	"strings"
	"time"

	"brickgate/internal/agent"
)

const unchecked = 3 * 24 * time.Hour // without a check that worked, somebody is told

// warnUpdates tells what waits to be installed; what is about security comes before everything else.
func (s *Service) warnUpdates(l *Load, now time.Time, warn func(page, format string, args ...any)) {
	st, err := s.Agent.Updates()
	if err != nil {
		return // measureAgent told
	}
	const page = "/management/updates"
	security, others := 0, 0
	for _, p := range st.Packages {
		if p.Name == "brickgate" {
			warn(page, "BrickGate has a new version: %s", p.To)
			continue
		}
		if p.Security {
			security++
		} else {
			others++
		}
	}
	if security > 0 {
		l.Warnings = append([]Warning{{Message: fmt.Sprintf("security updates of the system to install: %d", security), Page: page, Urgent: true}}, l.Warnings...)
	}
	if others > 0 {
		warn(page, "other updates of the system to install: %d", others)
	}
	if len(st.Restart) > 0 && (st.Job == nil || !st.Job.Running) {
		warn(page, "restart the machine: programs still run the version from before an update")
	}
	switch failed := st.Job != nil && st.Job.Check && st.Job.Code != 0; {
	case st.Checked.IsZero() && failed:
		warn(page, "no updates of the system could be looked for: the repositories do not answer")
	case !st.Checked.IsZero() && now.Sub(st.Checked) > unchecked:
		warn(page, "no updates of the system were looked for in %d days: the repositories do not answer", int(now.Sub(st.Checked).Hours()/24))
	}
}

// StartUpdate looks for updates, or installs them, and writes down who asked.
func (s *Service) StartUpdate(want agent.Update, record func(action, result string)) (agent.UpdateStatus, error) {
	if s.Agent == nil {
		return agent.UpdateStatus{}, ErrNoAgent
	}
	st, err := s.Agent.StartUpdate(want)
	if err != nil {
		return st, err
	}
	switch {
	case want.Check:
		record("updates", "looked for")
	case want.All:
		record("updates", "installs all")
	default:
		record("updates", "installs "+strings.Join(want.Names, " "))
	}
	return st, nil
}
