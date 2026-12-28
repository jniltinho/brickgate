package server

import (
	"slices"
	"strings"
	"testing"
	"time"

	"brickgate/internal/agent"
)

func TestUpdates(t *testing.T) {
	c := console(t)
	d := &double{updates: agent.UpdateStatus{Ready: true, Packages: []agent.Package{{Name: "bash"}}, Job: &agent.UpdateJob{ID: 7, Started: time.Now()}}, file: "Setting up bash"}
	c.s.Agent = d
	c.signIn("ana", password, 200)
	c.want(400, "POST", "/api/updates/install", `{"packages":["bash"],"options":"-o x"}`)
	if d.update != nil {
		t.Fatal("a refused request reached the agent")
	}
	c.want(200, "POST", "/api/updates/install", `{"packages":["bash"]}`)
	if d.update.All || d.update.Check || !slices.Equal(d.update.Names, []string{"bash"}) {
		t.Errorf("%+v", d.update)
	}
	c.want(200, "POST", "/api/updates/check", "")
	if !d.update.Check {
		t.Errorf("%+v", d.update)
	}
	if log := c.want(200, "GET", "/api/events", "").Body.String(); !strings.Contains(log, "installs bash") || !strings.Contains(log, "looked for") {
		t.Error(log)
	}
	for query, want := range map[string]string{"": `"text":"Setting up bash","next":15`, "?id=7&after=11": `"text":"bash","next":15`, "?id=6&after=11": `"text":"Setting up bash"`, "?id=7&after=-1": `"next":15`} {
		if got := c.want(200, "GET", "/api/updates/output"+query, "").Body.String(); !strings.Contains(got, want) {
			t.Errorf("%s: %s", query, got)
		}
	}
	d.err = agent.ErrUpdating
	c.want(409, "POST", "/api/updates/install", `{"all":true}`)
	d.err = nil

	c.signIn("aldo", password, 200)
	c.want(200, "GET", "/api/updates", "")
	d.update = nil
	c.want(403, "POST", "/api/updates/check", "")
	c.want(403, "POST", "/api/updates/install", `{"all":true}`)
	if d.update != nil {
		t.Error("an auditor started an update")
	}
}
