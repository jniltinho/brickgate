//go:build lab

package lab

import (
	"os"
	"os/exec"
	"slices"
	"sync"
	"testing"

	"brickgate/internal/model"
)

// TestGuide follows the guide of WireGuard between two offices with a browser, in the consoles of two firewalls that know
// nothing of each other: frontend/browser/guide.js.
func TestGuide(t *testing.T) {
	gate := newLab(t, 4446, "gate", "lan", "wan", "branch")
	branch := newLab(t, 4448, "gate", "lan", "wan", "branch")
	branch.password = gate.password
	alone := func(lan4, lan6, wan4, wan6 string) *model.Document {
		d := office(lan4, lan6, wan4, wan6, "192.0.2.0/24", "fd00:2::/64", "192.0.2.1")
		d.Objects = slices.DeleteFunc(d.Objects, func(o model.Object) bool { return o.ID == "far" || o.ID == "peer" })
		return d
	}
	var wait sync.WaitGroup
	wait.Go(func() {
		gate.host("lan", lan4, lan6, "10.0.0.1", "fd00:1::1")
		gate.run("lan", "ip route replace 10.9.0.0/24 via 10.0.0.1 dev eth1")
	})
	wait.Go(func() {
		gate.host("wan", wan4, wan6, gate4, gate6)
		gate.behindBranch()
		gate.run("wan", `systemctl reset-failed lab-branch 2>/dev/null || true
systemd-run -q --unit lab-branch ip netns exec pc python3 /tmp/web.py branch`)
	})
	wait.Go(func() {
		gate.purge("gate")
		d := alone("10.0.0.1/24", "fd00:1::1/64", gate4+"/24", gate6+"/64")
		d.Objects = append(d.Objects, model.Object{ID: "out", Kind: "rule", Data: allow("lan:network", "svc:http", model.Any)})
		gate.install("gate", d)
	})
	wait.Go(func() {
		branch.purge("branch")
		branch.install("branch", alone("10.9.0.1/24", "fd00:9::1/64", "203.0.113.9/24", "2001:db8:1::9/64"))
	})
	wait.Wait()
	gate.signIn() // both consoles answer
	branch.signIn()
	c := exec.Command("npx", "playwright", "test")
	c.Dir = "../../frontend"
	c.Env = append(os.Environ(), "PART=guide", "RESULTS=browser-results/guide", "CONSOLE=https://127.0.0.1:4446", "BRANCH=https://127.0.0.1:4448", "PASSWORD="+gate.password, "SSH="+gate.ssh)
	out, err := c.CombinedOutput()
	t.Logf("%s", out)
	if err != nil {
		t.Error(err)
	}
}
