package server

import (
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"brickgate/internal/agent"
	"brickgate/internal/model"
	"brickgate/internal/store"
)

// double is an agent that does what the test says.
type double struct {
	traffic   agent.Traffic
	sites     []agent.SiteStatus
	file      string
	names     map[string]agent.Name
	st        agent.Status
	risky     bool
	err       error
	lost      bool // the answer of the next apply is lost, after it was done
	called    int
	vpn       agent.VPNStatus
	list      agent.Members
	ended     uint64
	wireguard agent.WireGuardStatus
	usage     agent.UsageStatus
	uplinks   agent.UplinksStatus
	lists     map[string]agent.List
	capture   *agent.Capture
	updates   agent.UpdateStatus
	update    *agent.Update
	ips       agent.IPSStatus
	ipsFile   *agent.IPSFile
	ipsErr    error // of new rules
	seen      uint64
}

func (d *double) IPS(seen uint64) (agent.IPSStatus, error) {
	d.seen = seen
	return d.ips, d.err
}
func (d *double) SetIPSRules(f agent.IPSFile) error {
	if d.ipsErr == nil {
		d.ipsFile = &f
	}
	return d.ipsErr
}
func (d *double) AcceptIPSRules() error {
	if d.ips.Held == nil {
		return agent.ErrNoHeld
	}
	d.ips.Held = nil
	return d.err
}
func (d *double) RetryIPS() error {
	d.ips.State = agent.IPSStarting
	return d.err
}

func (d *double) Updates() (agent.UpdateStatus, error) { return d.updates, d.err }
func (d *double) StartUpdate(u agent.Update) (agent.UpdateStatus, error) {
	d.update = &u
	return d.updates, d.err
}
func (d *double) UpdateOutput(after int64) (string, error) { return d.file[after:], d.err }

func (d *double) Captured() (agent.CaptureStatus, error) {
	if d.capture == nil {
		return agent.CaptureStatus{}, d.err
	}
	return agent.CaptureStatus{ID: 7, Capture: *d.capture, Started: time.UnixMilli(7), Running: true, Size: int64(len(d.file))}, d.err
}
func (d *double) StartCapture(c agent.Capture) (agent.CaptureStatus, error) {
	d.capture = &c
	return d.Captured()
}
func (d *double) StopCapture() (agent.CaptureStatus, error) { return d.Captured() }
func (d *double) CaptureFile(from, to int64) (io.ReadCloser, int64, error) {
	if to == 0 {
		to = int64(len(d.file))
	}
	return io.NopCloser(strings.NewReader(d.file[from:to])), to - from, d.err
}
func (d *double) Lists() (map[string]agent.List, error) { return d.lists, d.err }
func (d *double) SetList(url string, list []netip.Prefix) (agent.List, error) {
	if d.err != nil {
		return agent.List{}, d.err
	}
	x := agent.List{At: time.Now(), Count: len(list), Added: len(list)}
	d.lists = map[string]agent.List{url: x}
	return x, nil
}
func (d *double) Uplinks() (agent.UplinksStatus, error) { return d.uplinks, d.err }
func (d *double) Leases() ([]agent.Lease, error)        { return nil, d.err }
func (d *double) ForgetNames() error                    { return d.err }
func (d *double) SetMembers(m agent.Members) error {
	if d.err == nil {
		d.list, d.vpn.Version = m, m.Version
	}
	return d.err
}
func (d *double) VPN(seen uint64) (agent.VPNStatus, error) {
	st := d.vpn
	st.Events = nil
	for _, e := range d.vpn.Events {
		if e.ID > seen {
			st.Events = append(st.Events, e)
		}
	}
	return st, d.err
}
func (d *double) WireGuard() (agent.WireGuardStatus, error) { return d.wireguard, d.err }
func (d *double) EndConnection(id uint64) error             { d.ended = id; return d.err }
func (d *double) IssueClientFile(a model.ID) (*agent.ClientFile, error) {
	return &agent.ClientFile{Text: "file of " + string(a), Serial: "77", Expires: time.Now().AddDate(3, 0, 0)}, d.err
}

func (d *double) Status() (agent.Status, error) { return d.st, d.err }
func (d *double) Apply(revision uint64, _ *model.Document) (agent.Status, error) {
	d.called++
	if d.err != nil {
		return d.st, d.err
	}
	d.st = agent.Status{Revision: revision, Waiting: d.risky, Since: time.Now(), Remaining: 60}
	if d.lost {
		d.lost = false
		return agent.Status{}, agent.ErrLost
	}
	return d.st, nil
}
func (d *double) ApplyHeld(revision uint64, x *model.Document) (agent.Status, error) {
	was := d.risky
	d.risky = true
	defer func() { d.risky = was }()
	return d.Apply(revision, x)
}
func (d *double) Confirm(uint64) (agent.Status, error)       { d.st.Waiting = false; return d.st, d.err }
func (d *double) Traffic() (agent.Traffic, error)            { return d.traffic, d.err }
func (d *double) Names() (map[string]agent.Name, error)      { return d.names, d.err }
func (d *double) Sites() ([]agent.SiteStatus, error)         { return d.sites, d.err }
func (d *double) Usage() (agent.UsageStatus, error)          { return d.usage, d.err }
func (d *double) IssueSite(id model.ID) (string, error)      { return "file for " + string(id), d.err }
func (d *double) SetSiteKey(id model.ID, key string) error   { d.file = key; return d.err }
func (d *double) Shell() (agent.ShellStatus, error)          { return agent.ShellStatus{}, d.err }
func (d *double) SetShellPassword(string, string) error      { return d.err }
func (d *double) RestartSite(model.ID) error                 { return d.err }
func (d *double) InstallSite(id model.ID, text string) error { d.file = text; return d.err }
func (d *double) Links() ([]agent.Link, error)               { return []agent.Link{{Name: "eth0", Up: true}}, d.err }
func (d *double) Undo(uint64) (agent.Status, error) {
	d.st = agent.Status{Revision: 1}
	return d.st, d.err
}

func TestApply(t *testing.T) {
	c := console(t) // revision 1, before there is an agent
	d := &double{}
	c.s.Agent = d
	if err := c.s.Start(); err != nil || d.st.Revision != 1 {
		t.Fatalf("a new agent receives the configuration: %+v, %v", d.st, err)
	}
	c.signIn("ana", password, 200)
	state := func() string {
		t.Helper()
		var out struct {
			Revision store.Revision
			Waiting  *struct{ Remaining float64 }
		}
		if err := json.Unmarshal(c.want(200, "GET", "/api/config", "").Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if (out.Waiting != nil) != (out.Revision.State == store.Pending) {
			t.Errorf("revision %+v, waiting %+v", out.Revision, out.Waiting)
		}
		return out.Revision.State + " " + string(rune('0'+out.Revision.Number))
	}
	want := func(what, s string) {
		t.Helper()
		if got := state(); got != s {
			t.Errorf("%s: %s, want %s", what, got, s)
		}
	}
	host := func(name string) string {
		return `{"kind":"host","name":"` + name + `","data":{"ipv4":"198.51.100.1"}}`
	}

	c.want(200, "POST", "/api/objects", host("a"))
	want("a change", "active 2")

	if body := c.want(200, "GET", "/api/links", "").Body.String(); !strings.Contains(body, `"name":"eth0"`) {
		t.Error(body)
	}

	d.risky = true
	c.want(200, "POST", "/api/objects", host("b"))
	want("a risky change", "pending 3")
	if body := c.want(409, "POST", "/api/objects", host("c")).Body.String(); !strings.Contains(body, "a change of ana") || !strings.Contains(body, "60 seconds") {
		t.Errorf("who and how long: %s", body)
	}
	c.want(409, "POST", "/api/revisions/2/confirm", "")
	c.want(204, "POST", "/api/revisions/3/undo", "")
	want("undone", "active 2")

	c.want(200, "POST", "/api/objects", host("b"))
	d.st = agent.Status{Revision: 2} // the time ended while nobody looked
	want("not confirmed", "active 2")

	// a server that stops between the steps finds the answer at the agent
	d.risky, d.lost = false, true
	c.want(503, "POST", "/api/objects", host("b"))
	want("the answer was lost", "active 5")

	d.err = agent.Failure("nft: line 1\nnot good")
	if body := c.want(502, "POST", "/api/objects", host("e")).Body.String(); !strings.Contains(body, "could not be applied: nft: line 1 not good") {
		t.Error(body)
	}
	d.err = nil
	want("refused by the agent", "active 5")
	d.err = agent.ErrAbsent
	c.want(503, "POST", "/api/objects", host("e"))
	want("no agent: the configuration can still be read", "active 5")
	if err := c.s.Start(); !errors.Is(err, agent.ErrAbsent) {
		t.Error(err)
	}
}

// late is an agent that is not there from the beginning.
type late struct {
	*double
	there atomic.Bool
}

func (l *late) Status() (agent.Status, error) {
	if !l.there.Load() {
		return agent.Status{}, agent.ErrAbsent
	}
	return l.double.Status()
}

// At a boot the console may be ready before the agent, and that one may have lost its files.
func TestLateAgent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := console(t)
		d := &double{st: agent.Status{Revision: 1}}
		c.s.Agent = d
		c.signIn("ana", password, 200)
		c.want(200, "POST", "/api/objects", `{"kind":"host","name":"a","data":{"ipv4":"10.0.0.9"}}`)
		revision := d.st.Revision
		d.st = agent.Status{}
		l := &late{double: d}
		c.s.Agent = l
		joined := make(chan struct{})
		go func() { c.s.Join(t.Context()); close(joined) }()
		time.Sleep(1500 * time.Millisecond)
		l.there.Store(true)
		<-joined
		if d.st.Revision != revision {
			t.Errorf("the agent has %d, want %d", d.st.Revision, revision)
		}
	})
}

// A confirmation counts only over a connection made after the change.
func TestOldConnection(t *testing.T) {
	c := console(t)
	d := &double{st: agent.Status{Revision: 1}, risky: true}
	c.s.Agent = d
	c.signIn("ana", password, 200)
	srv := httptest.NewUnstartedServer(c.h)
	if err := NoteAccepted(srv.Config); err != nil {
		t.Fatal(err)
	}
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()
	for _, h2 := range []bool{false, true} {
		browser := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, ForceAttemptHTTP2: h2}}
		post := func(path, body string) int {
			t.Helper()
			r, _ := http.NewRequest("POST", srv.URL+path, strings.NewReader(body))
			r.Header.Set("X-Requested-With", "brickgate")
			r.AddCookie(&http.Cookie{Name: cookieName, Value: c.cookie})
			res, err := browser.Do(r)
			if err != nil {
				t.Fatal(err)
			}
			defer res.Body.Close()
			_, _ = io.Copy(io.Discard, res.Body)
			if (res.ProtoMajor == 2) != h2 {
				t.Fatalf("protocol %s", res.Proto)
			}
			return res.StatusCode
		}
		name, number := "a", "2"
		if h2 {
			name, number = "b", "3"
		}
		if code := post("/api/objects", `{"kind":"host","name":"`+name+`","data":{"ipv4":"198.51.100.1"}}`); code != 200 {
			t.Fatal(code)
		}
		if code := post("/api/revisions/"+number+"/confirm", ""); code != 421 {
			t.Errorf("HTTP/2 %v, over the connection of the change: %d", h2, code)
		}
		time.Sleep(50 * time.Millisecond) // the browser learns that it was closed
		if code := post("/api/revisions/"+number+"/confirm", ""); code != 204 {
			t.Errorf("HTTP/2 %v, over a new connection: %d", h2, code)
		}
	}
}

// The server stops between two steps of a change. What the agent has in use decides, after a start.
func TestStopped(t *testing.T) {
	c := console(t)
	d := &double{}
	c.s.Agent = d
	start := func() {
		t.Helper()
		if err := c.s.Start(); err != nil {
			t.Fatal(err)
		}
	}
	start()
	written := func(name string) uint64 { // the first step alone
		t.Helper()
		r, err := c.s.Store.Change("ana", "test", func(x *model.Document) error {
			return x.Put(model.Object{ID: model.ID(name), Kind: "host", Name: name, Data: &model.Host{IPv4: netip.MustParseAddr("198.51.100.1")}})
		})
		if err != nil {
			t.Fatal(err)
		}
		return r.Number
	}
	now := func(what string, number uint64, state string) {
		t.Helper()
		if _, r, _, err := c.s.Current(); err != nil || r.Number != number || r.State != state {
			t.Errorf("%s: %+v, %v", what, r, err)
		}
	}
	good := d.st.Revision
	written("a")
	start()
	now("the agent was not told", good, store.Active)

	n := written("b")
	d.st = agent.Status{Revision: n}
	start()
	now("in use, and not recorded", n, store.Active)

	n = written("c")
	d.st = agent.Status{Revision: n, Waiting: true, Since: time.Now(), Remaining: 40}
	start()
	now("still waiting", n, store.Pending)
	d.st.Waiting = false
	start()
	now("confirmed, and not recorded", n, store.Active)

	// an account saved and not sent
	c.signIn("ana", password, 200)
	c.s.Agent = nil
	c.want(200, "POST", "/api/accounts", `{"username":"remote","role":"none","enabled":true,"vpn":true,"password":"a long password"}`)
	c.s.Agent = d
	before := d.list.Version
	start()
	if len(d.list.List) != 1 || d.list.List[0].Username != "remote" || d.list.Version <= before {
		t.Errorf("%+v", d.list)
	}
}

func TestSiteFile(t *testing.T) {
	c := console(t)
	d := &double{}
	c.s.Agent = d
	c.signIn("ana", password, 200)
	add := func(kind, name, data string) string {
		var o struct{ ID string }
		w := c.want(200, "POST", "/api/objects", `{"kind":"`+kind+`","name":"`+name+`","data":`+data+`}`)
		if err := json.Unmarshal(w.Body.Bytes(), &o); err != nil {
			t.Fatal(err)
		}
		return o.ID
	}
	n := add("network", "Plant network", `{"ipv4":"10.77.0.0/24"}`)
	h := add("network", "Here", `{"ipv4":"10.78.0.0/24"}`)
	id := add("vpn_site", "Plant", `{"role":"server","local":["`+h+`"],"remote":["`+n+`"],"protocol":"udp","port":1195,"public_host":"fw.example.com"}`)
	if w := c.want(200, "POST", "/api/sites/"+id+"/file", ""); w.Body.String() != "file for "+id {
		t.Error(w.Body)
	}
	c.want(204, "PUT", "/api/sites/"+id+"/file", `{"text":"the key"}`)
	c.want(404, "POST", "/api/sites/"+h+"/file", "")
	if d.file != "the key" {
		t.Error(d.file)
	}
	events, err := c.s.Store.Events(50)
	if err != nil {
		t.Fatal(err)
	}
	if text := fmt.Sprint(events); !strings.Contains(text, "connection Plant") || strings.Contains(text, "the key") {
		t.Error(text)
	}
}
