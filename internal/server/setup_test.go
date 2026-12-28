package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/pelletier/go-toml/v2"

	"brickgate/internal/agent"
	"brickgate/internal/config"
	"brickgate/internal/model"
	"brickgate/internal/service"
	"brickgate/internal/store"
)

// cards is a double of the agent with an internal card and one outside.
type cards struct {
	double
	mu      sync.Mutex
	outside string
}

func (d *cards) Links() ([]agent.Link, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	link := func(name, address string) agent.Link {
		l := agent.Link{Name: name, MAC: "02:00:00:00:00:01", Up: true, Carrier: true, Addresses: []netip.Prefix{}}
		if address != "" {
			l.Addresses = append(l.Addresses, netip.MustParsePrefix(address))
		}
		return l
	}
	return []agent.Link{link("in0", "192.168.100.1/24"), link("out0", d.outside)}, nil
}

func (d *cards) get(address string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.outside = address
}

// newMachine is one that shows a setup code at its screen, which is given too.
func newMachine(t *testing.T) (*client, *cards, string) {
	t.Helper()
	st, err := store.Open(config.Config{DBDriver: "sqlite", DataDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	c := &client{t: t, s: service.New(st, 30*time.Minute), now: time.Now(), from: "192.168.100.50"}
	c.s.Now = func() time.Time { return c.now }
	d := &cards{}
	c.s.Agent = d
	doc := model.NewDocument()
	if err := st.StartSetup(""); err != nil {
		t.Fatal(err)
	}
	edit, err := service.Provisional("lo", "192.168.100.1/24", true)
	if err != nil {
		t.Fatal(err)
	}
	if err := edit(doc); err != nil {
		t.Fatal(err)
	}
	doc.Index()[service.InternalID].Data.(*model.Interface).Device = "in0"
	if _, err := c.s.Change("setup", "", func(to *model.Document) error { *to = *doc.Clone(); return nil }); err != nil {
		t.Fatal(err)
	}
	code, err := c.s.NewSetupCode()
	if err != nil {
		t.Fatal(err)
	}
	c.h = New(c.s)
	return c, d, code
}

func (c *client) openSetup(code string, want int) {
	c.t.Helper()
	w := c.want(want, "POST", "/api/setup/session", `{"code":"`+code+`"}`)
	if want == 204 {
		c.cookie = strings.Split(w.Header().Get("Set-Cookie"), ";")[0]
		c.header = map[string]string{"Cookie": c.cookie}
	}
}

// confirmAt sends the confirmation over a connection of that moment.
func (c *client) confirmAt(at time.Time, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("POST", "https://fw.example/api/setup/confirm", strings.NewReader(body))
	r = r.WithContext(context.WithValue(r.Context(), acceptedKey{}, at))
	r.RemoteAddr = c.from + ":5000"
	r.Header.Set("X-Requested-With", "brickgate")
	r.Header.Set("Cookie", c.cookie)
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, r)
	return w
}

func answers(change ...string) string {
	x := map[string]any{"user": "ana", "password": password, "hostname": "firewall", "time_zone": "UTC", "external": "out0", "external_address": "dhcp", "gateway": "",
		"name_servers": "", "dhcp": "192.168.100.100-192.168.100.199", "dns": true, "rules": "web"}
	for i := 0; i < len(change); i += 2 {
		x[change[i]] = change[i+1]
	}
	b, _ := json.Marshal(x)
	return string(b)
}

func TestSetupCode(t *testing.T) {
	c, _, code := newMachine(t)
	// nothing but the setup answers, and that says why
	for _, path := range []string{"/api/session", "/api/config", "/api/openapi.yaml"} {
		if w := c.want(401, "GET", path, ""); !strings.Contains(w.Body.String(), `"need":"setup"`) {
			t.Error(path, w.Body)
		}
	}
	c.want(401, "POST", "/api/session", `{"username":"ana","password":"x"}`)
	for _, x := range [][2]string{{"GET", ""}, {"POST", "/check"}, {"POST", "/apply"}, {"POST", "/confirm"}} {
		c.want(401, x[0], "/api/setup"+x[1], "{}")
	}
	// somebody else on the cable guesses; the code still opens it from the right computer
	c.from = "192.168.100.66"
	for range 5 {
		c.openSetup("AAAA-AAAA", 401)
	}
	c.openSetup(code, 429)
	c.from = "192.168.100.50"
	var opened sync.Map
	var wait sync.WaitGroup
	for i := range 8 {
		wait.Go(func() {
			if tok, err := c.s.OpenSetup(strings.ToLower(code), "192.168.100."+string(rune('1'+i))); err == nil {
				opened.Store(tok, true)
			}
		})
	}
	wait.Wait()
	n := 0
	opened.Range(func(tok, _ any) bool {
		n++
		c.header = map[string]string{"Cookie": setupCookie + "=" + tok.(string)}
		return true
	})
	if n != 1 {
		t.Fatalf("one code opened %d sessions", n)
	}
	c.want(200, "GET", "/api/setup", "")
	c.openSetup(code, 401)

	next, err := c.s.NewSetupCode() // at the screen
	if err != nil {
		t.Fatal(err)
	}
	c.want(401, "GET", "/api/setup", "")
	c.now = c.now.Add(time.Hour + time.Second)
	c.openSetup(next, 401)
	c.from = "203.0.113.9"
	c.want(403, "GET", "/api/setup", "")
}

func TestSetupAnswers(t *testing.T) {
	c, _, code := newMachine(t)
	c.openSetup(code, 204)
	var st service.SetupState
	if err := json.Unmarshal(c.want(200, "GET", "/api/setup", "").Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if st.Internal != "in0" || st.Pool != "192.168.100.100-192.168.100.199" || len(st.Cards) != 1 || st.Cards[0].Name != "out0" || st.Waiting != nil {
		t.Errorf("%+v", st)
	}
	c.want(204, "POST", "/api/setup/check", answers())
	for field, body := range map[string]string{
		"user":             answers("user", "A b"),
		"password":         answers("password", "short"),
		"hostname":         answers("hostname", "a b"),
		"time_zone":        answers("time_zone", "Mars/Base"),
		"external":         answers("external", "in0"),
		"external_address": answers("external_address", "192.168.100.77/25"),
		"gateway":          answers("external_address", "203.0.113.2/24", "gateway", "203.0.112.1"),
		"name_servers":     answers("name_servers", "x"),
		"dhcp":             answers("dhcp", "192.168.100.1-192.168.100.99"),
		"rules":            answers("external", ""),
	} {
		if w := c.do("POST", "/api/setup/check", body); w.Code != 422 || !strings.Contains(w.Body.String(), `"field":"`+field+`"`) {
			t.Errorf("%s: %d %s", field, w.Code, w.Body)
		}
	}
	c.want(400, "POST", "/api/setup/apply", answers("address", "10.0.0.1/8")) // chosen at the screen
	c.want(422, "POST", "/api/setup/apply", answers("password", "short"))
}

func TestSetupApplied(t *testing.T) {
	c, d, code := newMachine(t)
	c.openSetup(code, 204)
	apply := func() string {
		t.Helper()
		var out struct{ Revision json.Number }
		w := c.want(200, "POST", "/api/setup/apply", answers())
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(w.Body.String(), password) {
			t.Error("the password is in the answer")
		}
		return `{"revision":` + out.Revision.String()
	}
	later := func() time.Time { return time.Now().Add(time.Minute) }
	refused := func(w *httptest.ResponseRecorder, status int, text string) {
		t.Helper()
		if w.Code != status || !strings.Contains(w.Body.String(), text) {
			t.Errorf("%d %s", w.Code, w.Body)
		}
	}
	// the network outside is the one inside: undone, with the reason, and the wizard goes on
	body := apply()
	refused(c.confirmAt(later(), body+"}"), 409, `"need":"lease"`)
	d.get("192.168.100.130/24")
	refused(c.confirmAt(later(), body+"}"), 422, "192.168.100.130/24")
	if w := c.want(200, "GET", "/api/setup", ""); !strings.Contains(w.Body.String(), "192.168.100.130/24") || !strings.Contains(w.Body.String(), `"waiting":null`) {
		t.Error(w.Body)
	}
	d.get("")
	// a new code undoes what the session before left waiting, and that one can no longer apply
	apply()
	x, err := c.s.Store.Setup()
	if err != nil {
		t.Fatal(err)
	}
	if code, err = c.s.NewSetupCode(); err != nil {
		t.Fatal(err)
	}
	if _, _, w, err := c.s.Current(); w != nil || err != nil {
		t.Error("the change of the session before waits:", err)
	}
	var in service.Answers
	if err := json.Unmarshal([]byte(answers()), &in); err != nil {
		t.Fatal(err)
	}
	if _, err := c.s.ApplyWizard(x.Session, in, password, ""); !errors.Is(err, service.ErrNoSession) {
		t.Error(err)
	}
	c.openSetup(code, 204)
	// nobody confirms
	apply()
	d.mu.Lock()
	d.st = agent.Status{Revision: 1}
	d.mu.Unlock()
	c.want(200, "GET", "/api/setup", "")
	if a, _ := c.s.Store.Accounts(); len(a) != 0 {
		t.Error("an administrator without a confirmation")
	}
	body = apply()
	d.get("203.0.113.7/24")
	refused(c.confirmAt(time.Now().Add(-time.Hour), body+"}"), 421, "older")
	if w := c.confirmAt(later(), body+"}"); w.Code != 204 {
		t.Fatal(w.Code, w.Body)
	}
	// for good
	c.want(404, "GET", "/api/setup", "")
	c.want(404, "POST", "/api/setup/session", `{"code":"`+code+`"}`)
	c.header = nil
	c.signIn("ana", password, 200)
	c.want(200, "GET", "/api/config", "")
	list, _ := c.s.Store.Accounts()
	if len(list) != 1 || list[0].Role != store.Admin {
		t.Errorf("%+v", list)
	}
}

// The web server is killed after the agent confirmed, and before the administrator exists.
func TestSetupKilled(t *testing.T) {
	c, d, code := newMachine(t)
	c.openSetup(code, 204)
	c.want(200, "POST", "/api/setup/apply", answers("external", "", "rules", ""))
	d.mu.Lock()
	d.st.Waiting = false
	d.mu.Unlock()
	next := &client{t: t, s: service.New(c.s.Store, 30*time.Minute), now: time.Now(), from: c.from}
	next.s.Agent = d
	if err := next.s.Start(); err != nil {
		t.Fatal(err)
	}
	next.h = New(next.s)
	next.signIn("ana", password, 200)
	next.want(404, "GET", "/api/setup", "")
}

// The same answers make the same configuration from a file and from the browser, also over a provisional one.
func TestSetupSame(t *testing.T) {
	c, _, code := newMachine(t)
	c.openSetup(code, 204)
	c.want(200, "POST", "/api/setup/apply", answers("name_servers", "192.0.2.53"))
	got, _, err := c.s.Store.Current()
	if err != nil {
		t.Fatal(err)
	}
	var in service.Answers
	if err := toml.Unmarshal([]byte(`
allow = "192.168.100.0/24"
internal = "lo"
address = "192.168.100.1/24"
external = "none"
external_address = "dhcp"
name_servers = "192.0.2.53"
dhcp = "192.168.100.100-192.168.100.199"
dns = true
rules = "web"
hostname = "firewall"
time_zone = "UTC"
`), &in); err != nil {
		t.Fatal(err)
	}
	in.External = "" // the cards of this computer are others
	in.Rules = ""
	edit, err := in.Configuration(nil)
	if err != nil {
		t.Fatal(err)
	}
	want := model.NewDocument()
	if err := edit(want); err != nil {
		t.Fatal(err)
	}
	for _, o := range want.Objects {
		if o.ID == "vpn" || o.ID == "wireguard" { // their IPv6 networks are drawn at random
			continue
		}
		if o.ID == service.InternalID {
			o.Data.(*model.Interface).Device = "in0"
		}
		a, _ := json.Marshal(o.Data)
		b, _ := json.Marshal(got.Index()[o.ID].Data)
		if string(a) != string(b) {
			t.Errorf("%s: %s, %s", o.ID, a, b)
		}
	}
	if len(got.Objects) != len(want.Objects)+3 { // the card outside, its rule and its translation
		t.Errorf("%d and %d objects", len(got.Objects), len(want.Objects))
	}
}
