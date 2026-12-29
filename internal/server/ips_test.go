package server

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"brickgate/internal/agent"
	"brickgate/internal/fetch"
	"brickgate/internal/service"
	"brickgate/internal/store"
)

const (
	rulesName = "snort3-community-rules/snort3-community.rules"
	rulesText = `alert tcp any any -> any 80 ( msg:"MALWARE-CNC one"; content:"one",fast_pattern,nocase; metadata:policy balanced-ips drop; classtype:trojan-activity; sid:1000001; rev:1; )
alert tcp any any -> any 80 ( msg:"SERVER-WEBAPP two"; content:"two",fast_pattern,nocase; classtype:attempted-user; sid:1000002; rev:3; )
`
)

func archive(t *testing.T, files ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	w := tar.NewWriter(z)
	for i := 0; i < len(files); i += 2 {
		if err := w.WriteHeader(&tar.Header{Name: files[i], Mode: 0o600, Size: int64(len(files[i+1]))}); err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(files[i+1]))
	}
	if err := errors.Join(w.Close(), z.Close()); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func intrusion(t *testing.T) (*client, *double) {
	c := console(t)
	d := &double{ips: agent.IPSStatus{State: agent.IPSActive, Version: "3.13.3.0"}}
	c.s.Agent, c.s.Machine.DataDir = d, t.TempDir()
	c.signIn("ana", password, 200)
	return c, d
}

func TestIPSFetch(t *testing.T) {
	c, d := intrusion(t)
	good := archive(t, "../../etc/passwd", "root", "snort3-community-rules/../x.rules", "alert", rulesName, rulesText)
	var body []byte
	other := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(good) }))
	defer other.Close()
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/moved" {
			http.Redirect(w, r, other.URL, http.StatusFound)
			return
		}
		_, _ = w.Write(body)
	}))
	defer s.Close()
	trusted := s.Client().Transport.(*http.Transport)
	hosts := []string{s.Listener.Addr().String()}
	fetcher := fetch.Client{Transport: trusted, Inside: true, Hosts: hosts}
	const path = "/api/ips/rules/fetch"

	c.s.IPSAddress = s.URL
	c.s.Fetcher = fetch.Client{Transport: trusted, Inside: true}
	c.want(502, "POST", path, "") // only snort.org and its storage
	c.s.Fetcher = fetch.Client{Transport: trusted, Hosts: hosts}
	if got := c.want(502, "POST", path, "").Body.String(); !strings.Contains(got, "private network") {
		t.Error(got)
	}
	c.s.Fetcher = fetch.Client{Inside: true, Hosts: hosts}
	if got := c.want(502, "POST", path, "").Body.String(); !strings.Contains(got, "certificate") {
		t.Error(got)
	}
	c.s.Fetcher, c.s.IPSAddress = fetcher, s.URL+"/moved"
	if got := c.want(502, "POST", path, "").Body.String(); !strings.Contains(got, "not fetched") {
		t.Error(got)
	}
	c.s.IPSAddress = s.URL
	for name, bad := range map[string][]byte{
		"an error page": []byte("<html>sorry</html>"), "no rules": archive(t, "../"+rulesName, rulesText), "cut": good[:len(good)/2],
		"too large": archive(t, "zeros", strings.Repeat("\x00", 81<<20), rulesName, rulesText),
	} {
		body = bad
		if got := c.want(502, "POST", path, "").Body.String(); name == "too large" && !strings.Contains(got, "too large") {
			t.Error(name, got)
		}
	}
	if d.ipsFile != nil {
		t.Fatal("something bad came to the agent")
	}
	if got := c.want(200, "GET", "/api/ips", "").Body.String(); !strings.Contains(got, `"fetch_problem":`) || strings.Contains(got, `"events"`) {
		t.Error(got)
	}

	body = good
	if got := c.want(200, "POST", path, "").Body.String(); strings.Contains(got, "fetch_problem") {
		t.Error(got)
	}
	if d.ipsFile == nil || d.ipsFile.Text != rulesText || d.ipsFile.Source != "community" {
		t.Fatalf("%+v", d.ipsFile)
	}
	var rules []service.IPSRule
	find := func(text string, want int) {
		t.Helper()
		if err := json.Unmarshal(c.want(200, "GET", "/api/ips/rules?search="+text, "").Body.Bytes(), &rules); err != nil || len(rules) != want {
			t.Errorf("%q: %+v %v", text, rules, err)
		}
	}
	find("", 0)
	find("1000002", 1)
	find("1000001,1000002,7", 2)
	find("malware", 1)

	// refused by the agent: those of before stay, also on the disk
	file := filepath.Join(c.s.Machine.DataDir, "ips-rules.json")
	before, _ := os.ReadFile(file)
	d.ipsErr = agent.Failure("half of the rules are missing")
	body = archive(t, rulesName, strings.SplitAfter(rulesText, "\n")[0])
	if code := c.do("POST", path, "").Code; code < 400 {
		t.Error("refused rules:", code)
	}
	if after, _ := os.ReadFile(file); !bytes.Equal(before, after) || len(before) == 0 {
		t.Error("the file changed")
	}
	find("1000002", 1)
	d.ips.State = agent.IPSOff
	c.want(409, "POST", path, "")
}

func TestIPSRoutes(t *testing.T) {
	c, d := intrusion(t)
	c.want(409, "POST", "/api/ips/rules/accept", "")
	d.ips.Held = &agent.IPSRules{Total: 1}
	c.want(200, "POST", "/api/ips/rules/accept", "")
	d.ips.State = agent.IPSGivenUp
	if got := c.want(200, "POST", "/api/ips/retry", "").Body.String(); !strings.Contains(got, `"starting"`) {
		t.Error(got)
	}
	c.want(400, "GET", "/api/ips/events?before=x", "")
	if got := strings.TrimSpace(c.want(200, "GET", "/api/ips/events", "").Body.String()); got != "[]" {
		t.Error(got)
	}
	object := func(want int, data, field string) {
		t.Helper()
		var o struct {
			Objects []struct {
				ID      string
				Version uint64
			}
		}
		_ = json.Unmarshal(c.want(200, "GET", "/api/config", "").Body.Bytes(), &o)
		version := uint64(0)
		for _, x := range o.Objects {
			if x.ID == "ips" {
				version = x.Version
			}
		}
		b, _ := json.Marshal(map[string]any{"id": "ips", "kind": "ips", "name": "Intrusion prevention", "version": version, "data": json.RawMessage(data)})
		if got := c.want(want, "PUT", "/api/objects/ips", string(b)).Body.String(); field != "" && !strings.Contains(got, `"field":"`+field+`"`) {
			t.Errorf("%s: %s", field, got)
		}
	}
	const groups = `"groups":{"os":"warn","servers":"warn","clients":"warn","protocols":"warn","malware":"block"}`
	object(200, `{"networks":[],"failure":"pass","keep_days":30,`+groups+`}`, "")
	object(422, `{"enabled":true,"networks":[],"failure":"pass","keep_days":30,`+groups+`}`, "networks")
	object(422, `{"networks":[],"failure":"open","keep_days":30,`+groups+`}`, "failure")
	object(422, `{"networks":[],"failure":"pass","keep_days":0,`+groups+`}`, "keep_days")
	object(422, `{"networks":[],"failure":"pass","keep_days":30,"groups":{"os":"warn"}}`, "groups")
	object(422, `{"networks":[],"failure":"pass","keep_days":30,"changed":[{"sid":0,"action":"off"}],`+groups+`}`, "changed")
}

// The loop stores the events once, and the dashboard tells each state.
func TestIPSFollow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c, d := intrusion(t)
		var skipped atomic.Int64
		c.s.Now = func() time.Time { return time.Now().Add(time.Duration(skipped.Load())) }
		if err := c.s.Start(); err != nil {
			t.Fatal(err)
		}
		c.signIn("ana", password, 200)
		first := time.Now()
		event := agent.IPSEvent{ID: 41, At: first, SID: 1000001, Message: "MALWARE-CNC one", Group: "malware", Protocol: "tcp",
			Source: netip.MustParseAddr("198.51.100.7"), SourcePort: 40000, Destination: netip.MustParseAddr("10.0.0.5"), DestinationPort: 80, Outcome: "blocked"}
		second := event
		second.ID = 42
		d.ips.Events, d.ips.Rules.Fetched = []agent.IPSEvent{event, second}, first
		go c.s.FollowIPS(t.Context())
		go c.s.Monitor(t.Context())
		time.Sleep(30 * time.Second)
		if list, err := c.s.IPSEvents(store.IPSQuery{}); err != nil || len(list) != 1 || list[0].Count != 2 {
			t.Errorf("%+v %v", list, err)
		}
		if d.seen != 42 {
			t.Error("the agent does not know that they are stored:", d.seen)
		}
		check := func(state, warning string) {
			t.Helper()
			time.Sleep(15 * time.Second)
			l := c.s.Load()
			if !slices.ContainsFunc(l.Features, func(f service.Feature) bool { return f.Name == "Intrusion prevention" && f.State == state }) {
				t.Errorf("not %s: %+v", state, l.Features)
			}
			told := slices.ContainsFunc(l.Warnings, func(w service.Warning) bool {
				return w.Page == "/protection/ips" && (warning == "" || strings.Contains(w.Message, warning))
			})
			if told != (warning != "") {
				t.Errorf("%q: %+v", warning, l.Warnings)
			}
		}
		check("active", "")
		d.ips = agent.IPSStatus{State: agent.IPSOff}
		check("off", "")
		d.ips.State = agent.IPSMissing
		check("failed", "not installed")
		d.ips = agent.IPSStatus{State: agent.IPSFailed, Problem: "it ended", Stopped: true}
		check("failed", "does not run: it ended")
		check("failed", "networks is stopped")
		d.ips = agent.IPSStatus{State: agent.IPSGivenUp, Problem: "it ended"}
		check("failed", "try again: it ended")
		d.ips = agent.IPSStatus{State: agent.IPSActive, Rules: agent.IPSRules{Fetched: first.Add(-8 * 24 * time.Hour)}}
		check("active", "8 days old")
		d.ips.Rules.Fetched, d.ips.Held = c.s.Now(), &agent.IPSRules{}
		check("active", "far fewer")
		skipped.Store(int64(32 * 24 * time.Hour)) // the retention is 30 days
		time.Sleep(10 * time.Second)
		if list, _ := c.s.IPSEvents(store.IPSQuery{}); len(list) != 0 {
			t.Errorf("%+v", list)
		}
	})
}
