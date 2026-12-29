package server

import (
	"encoding/json"
	"net/netip"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"brickgate/internal/agent"
	"brickgate/internal/fwlog"
	"brickgate/internal/model"
	"brickgate/internal/service"
)

func TestMonitor(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := console(t)
		d := &double{}
		c.s.Agent, c.s.Now = d, time.Now
		if err := c.s.Start(); err != nil {
			t.Fatal(err)
		}
		c.signIn("ana", password, 200)
		go c.s.Monitor(t.Context())
		status := func() (l service.Load) {
			if err := json.Unmarshal(c.want(200, "GET", "/api/status", "").Body.Bytes(), &l); err != nil {
				t.Fatal(err)
			}
			return
		}
		chart := func(period string) (x service.Chart) {
			if err := json.Unmarshal(c.want(200, "GET", "/api/charts/"+period, "").Body.Bytes(), &x); err != nil {
				t.Fatal(err)
			}
			return
		}
		d.traffic = agent.Traffic{Allowed: 1000, Blocked: 50}
		time.Sleep(6 * time.Second) // what was before the first measure is not of now
		d.traffic = agent.Traffic{Allowed: 1300, Blocked: 90}
		time.Sleep(5 * time.Second)
		if l := status(); l.Blocked != 40 || l.Allowed != 300 || l.Features[0].State != "active" || l.Memory[1] == 0 || len(l.Links) != 1 {
			t.Errorf("%+v", l)
		}
		d.traffic = agent.Traffic{Allowed: 10, Blocked: 5, Adrift: true, Idle: []string{"kea-dhcp4-server"}} // the agent started again
		time.Sleep(2 * time.Minute)
		if l := status(); l.Blocked != 45 || l.Allowed != 310 {
			t.Errorf("after a restart of the agent: %d and %d", l.Allowed, l.Blocked)
		} else if !slices.ContainsFunc(l.Warnings, func(w service.Warning) bool { return strings.Contains(w.Message, "not synchronised") }) {
			t.Errorf("rules depend on a clock that is not right: %+v", l.Warnings)
		}
		if l := status(); !slices.ContainsFunc(l.Warnings, func(w service.Warning) bool {
			return w.Message == "the DHCP server is not running" && w.Page == "/services/dhcp"
		}) {
			t.Errorf("nobody says that Kea ended: %+v", l.Warnings)
		}
		if x := chart("hour"); len(x.Points) < 2 || x.Step != 60000 || x.Points[0].Blocked <= 0 {
			t.Errorf("%+v", x)
		}
		if x := chart("week"); len(x.Points) != 1 {
			t.Errorf("%+v", x)
		}
		c.want(404, "GET", "/api/charts/year", "")

		// a tunnel of WireGuard
		add := func(body string) string {
			var o struct{ ID string }
			if err := json.Unmarshal(c.want(200, "POST", "/api/objects", body).Body.Bytes(), &o); err != nil {
				t.Fatal(err)
			}
			return o.ID
		}
		here, far := add(`{"kind":"network","name":"Here","data":{"ipv4":"10.78.0.0/24"}}`), add(`{"kind":"network","name":"Far","data":{"ipv4":"10.77.0.0/24"}}`)
		gateway := add(`{"kind":"host","name":"Gateway","data":{"ipv4":"198.51.100.7"}}`)
		id := add(`{"kind":"wireguard_site","name":"Works","data":{"enabled":true,"gateway":"` + gateway + `","gateway_port":51821,"local":["` + here + `"],"remote":["` + far + `"]}}`)
		for state, message := range map[string]string{"missing": "the tunnel Works waits for its key", "down": "the tunnel Works is down"} {
			d.sites = []agent.SiteStatus{{ID: model.ID(id), State: state}}
			time.Sleep(10 * time.Second)
			if l := status(); !slices.ContainsFunc(l.Warnings, func(w service.Warning) bool {
				return w.Message == message && w.Page == "/site-to-site/wireguard"
			}) {
				t.Errorf("%s: %+v", state, l.Warnings)
			}
		}

		// without the agent it is said, and the history has a gap
		d.err = agent.ErrAbsent
		time.Sleep(10 * time.Second)
		if l := status(); l.Features[0].State != "failed" || len(l.Warnings) == 0 || l.Warnings[0].Message != agent.ErrAbsent.Error() || l.Blocked != 45 {
			t.Errorf("%+v", l)
		}
	})
}

func TestLogRoutes(t *testing.T) {
	c := console(t)
	c.s.Machine.LogDir = filepath.Join(t.TempDir(), "log")
	c.want(401, "GET", "/api/log", "")
	c.signIn("ana", password, 200)
	if out := c.want(200, "GET", "/api/log", "").Body.String(); !strings.Contains(out, `"entries":[]`) {
		t.Error(out)
	}
	w := &fwlog.Writer{Dir: c.s.Machine.LogDir, Group: -1, Days: 30, Size: 1 << 20}
	now := time.Now().UnixMilli()
	w.Add(fwlog.Entry{At: now, Action: "drop", Rule: "default", Source: "192.0.2.7", Target: "10.0.0.2", TargetPort: 22})
	var page fwlog.Page
	_ = json.Unmarshal(c.want(200, "GET", "/api/log/live", "").Body.Bytes(), &page)
	w.Add(fwlog.Entry{At: now, Action: "allow", Rule: "r1", Source: "10.0.0.2", Target: "192.0.2.7", TargetPort: 443})
	if out := c.want(200, "GET", "/api/log/live?after="+page.Next, "").Body.String(); strings.Contains(out, "default") || !strings.Contains(out, "r1") {
		t.Error(out)
	}
	for query, want := range map[string]int{"": 2, "address=192.0.2.0/24": 2, "address=10.0.0.3": 0, "port=22": 1, "action=allow": 1, "rule=r1": 1, "text=-443": 1, "to=5": 0} {
		if n := strings.Count(c.want(200, "GET", "/api/log?"+query, "").Body.String(), `"rule"`); n != want {
			t.Errorf("%s: %d", query, n)
		}
	}
	for _, query := range []string{"port=x", "address=x", "from=x", "before=../x:1"} {
		c.want(400, "GET", "/api/log?"+query, "")
	}
}

// A name without an address is told on the definition, on the rules that use it, also through a group, and on the dashboard.
func TestNameWarnings(t *testing.T) {
	d := model.NewDocument()
	d.Objects = append(d.Objects,
		model.Object{ID: "site", Kind: "dns_host", Name: "Site", Data: &model.DNSHost{Hostname: "www.example.com"}},
		model.Object{ID: "g", Kind: "network_group", Name: "Group", Data: &model.NetworkGroup{Members: []model.ID{"site"}}},
		model.Object{ID: "r1", Kind: "rule", Data: &model.Rule{Sources: []model.ID{model.Any}, Services: []model.ID{model.Any}, Destinations: []model.ID{"g"}, Action: "drop", Enabled: true}})
	x := &double{names: map[string]agent.Name{"www.example.com": {Problem: "no answer"}}}
	s := &service.Service{Now: time.Now, Agent: x}
	list := s.Warnings(d)
	if len(list) != 2 || list[0].Object != "site" || list[1].Object != "r1" {
		t.Errorf("%+v", list)
	}
	x.names["www.example.com"] = agent.Name{Problem: "no answer", Addresses: []netip.Addr{netip.MustParseAddr("192.0.2.1")}}
	if list = s.Warnings(d); len(list) != 1 || list[0].Object != "site" {
		t.Errorf("%+v", list)
	}
}
