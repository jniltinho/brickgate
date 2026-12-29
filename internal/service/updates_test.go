package service

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"brickgate/internal/agent"
)

type updated struct {
	Agent
	st agent.UpdateStatus
}

func (u updated) Updates() (agent.UpdateStatus, error) { return u.st, nil }

func TestUpdateWarnings(t *testing.T) {
	now := time.Now()
	look := func(st agent.UpdateStatus) (out []string, l Load) {
		l.Warnings = []Warning{{Message: "first"}}
		(&Service{Agent: updated{st: st}}).warnUpdates(&l, now, func(page, format string, args ...any) *Warning {
			l.Warnings = append(l.Warnings, Warning{Message: fmt.Sprintf(format, args...), Page: page})
			return &l.Warnings[len(l.Warnings)-1]
		})
		for _, w := range l.Warnings {
			out = append(out, w.Message)
		}
		return
	}
	got, l := look(agent.UpdateStatus{Checked: now, Packages: []agent.Package{{Security: true}, {}, {}, {Name: "brickgate", To: "9.1"}}, Restart: []string{"kernel"}})
	if len(got) != 5 || !slices.Contains(got, "BrickGate has a new version: 9.1") || got[0] != "security updates of the system to install: 1" || !l.Warnings[0].Urgent || got[3] != "other updates of the system to install: 2" {
		t.Error(got)
	}
	if got, _ = look(agent.UpdateStatus{Checked: now.Add(-100 * time.Hour)}); len(got) != 2 || got[1] != "no updates of the system were looked for in 4 days: the repositories do not answer" {
		t.Error(got)
	}
	if got, _ = look(agent.UpdateStatus{Job: &agent.UpdateJob{Check: true, Code: 100}}); len(got) != 2 {
		t.Error(got)
	}
	if got, _ = look(agent.UpdateStatus{Checked: now}); len(got) != 1 {
		t.Error(got)
	}
}
