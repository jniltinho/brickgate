package server

import (
	"brickgate/internal/render"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"brickgate/internal/config"
	"brickgate/internal/model"
	"brickgate/internal/service"
	"brickgate/internal/store"
)

const password = "correct horse"

type client struct {
	t      *testing.T
	h      http.Handler
	s      *service.Service
	now    time.Time
	cookie string
	from   string
	header map[string]string
}

// console is a console after its setup, with the administrator "ana" and the auditor "aldo".
func console(t *testing.T) *client {
	t.Helper()
	return consoleOn(t, config.Config{DBDriver: "sqlite", DataDir: t.TempDir()})
}

func consoleOn(t *testing.T, cfg config.Config) *client {
	t.Helper()
	st, err := store.Open(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	c := &client{t: t, s: service.New(st, 30*time.Minute), now: time.Now(), from: "192.0.2.9"}
	c.s.Now = func() time.Time { return c.now }
	for _, in := range []service.AccountInput{{Username: "ana", Role: store.Admin}, {Username: "aldo", Role: store.Auditor}} {
		in.Enabled, in.Password = true, password
		if _, err := c.s.SaveAccount(0, in, ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.s.Change("setup", "", func(d *model.Document) error {
		for _, o := range d.Objects {
			if x, ok := o.Data.(*model.Console); ok {
				x.Networks, x.AllowAny = []model.ID{model.Any}, true
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	c.h = New(c.s)
	return c
}

func (c *client) do(method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "https://fw.example"+path, strings.NewReader(body))
	r.RemoteAddr = c.from + ":5000"
	r.Header.Set("X-Requested-With", "brickgate")
	for k, v := range c.header {
		if v == "" {
			r.Header.Del(k)
		} else {
			r.Header.Set(k, v)
		}
	}
	if c.cookie != "" {
		r.AddCookie(&http.Cookie{Name: cookieName, Value: c.cookie})
	}
	w := httptest.NewRecorder()
	c.h.ServeHTTP(w, r)
	return w
}

func (c *client) want(code int, method, path, body string) *httptest.ResponseRecorder {
	c.t.Helper()
	w := c.do(method, path, body)
	if w.Code != code {
		c.t.Fatalf("%s %s: %d, want %d: %s", method, path, w.Code, code, w.Body)
	}
	return w
}

func (c *client) signIn(name, pass string, code int) string {
	c.t.Helper()
	w := c.want(code, "POST", "/api/session", `{"username":"`+name+`","password":"`+pass+`"}`)
	if code == 200 {
		k := w.Result().Cookies()[0]
		if !k.HttpOnly || !k.Secure || k.SameSite != http.SameSiteStrictMode {
			c.t.Errorf("cookie: %+v", k)
		}
		c.cookie = k.Value
	}
	return w.Body.String()
}

func TestAllowedNetworks(t *testing.T) {
	c := console(t)
	if _, err := c.s.Change("ana", "", func(d *model.Document) error {
		x := d.Index()["console"].Data.(*model.Console)
		x.Networks, x.AllowAny = []model.ID{"office", "pool"}, false
		for _, o := range []model.Object{
			{ID: "office", Kind: "network", Name: "Office", Data: &model.Network{IPv4: netip.MustParsePrefix("192.0.2.0/24"), IPv6: netip.MustParsePrefix("2001:db8::/64")}},
			{ID: "pool", Kind: "range", Name: "Pool", Data: &model.Range{IPv4From: netip.MustParseAddr("198.51.100.5"), IPv4To: netip.MustParseAddr("198.51.100.9")}},
		} {
			if err := d.Put(o); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for from, code := range map[string]int{"192.0.2.255": 200, "[2001:db8::1]": 200, "198.51.100.9": 200, "127.0.0.1": 200, "[::ffff:192.0.2.1]": 200,
		"192.0.3.0": 403, "198.51.100.10": 403, "[2001:db8:0:1::1]": 403, "0.0.0.1": 403} {
		c.from = from
		if w := c.do("POST", "/api/session", `{"username":"ana","password":"`+password+`"}`); w.Code != code {
			t.Errorf("from %s: %d, want %d", from, w.Code, code)
		}
	}
}

// Who would shut themselves out is told before the change, whatever object does it.
func TestLeave(t *testing.T) {
	c := console(t)
	c.signIn("ana", password, 200)
	c.want(200, "POST", "/api/objects", `{"kind":"network","name":"Office","data":{"ipv4":"192.0.2.0/24"}}`)
	d, _, err := c.s.Store.Current()
	if err != nil {
		t.Fatal(err)
	}
	office, version := d.Objects[len(d.Objects)-1].ID, d.Index()["console"].Version
	c.want(200, "PUT", "/api/objects/console", `{"kind":"console","name":"Console access","version":`+fmt.Sprint(version)+`,"data":{"port":4444,"networks":["`+string(office)+`"]}}`)
	smaller := `{"kind":"network","name":"Office","version":` + fmt.Sprint(d.Index()[office].Version) + `,"data":{"ipv4":"192.0.2.0/29"}}`
	if body := c.want(428, "PUT", "/api/objects/"+string(office), smaller).Body.String(); !strings.Contains(body, "192.0.2.9 would no longer reach") {
		t.Error(body)
	}
	c.want(200, "GET", "/api/config", "")
	c.want(200, "PUT", "/api/objects/"+string(office)+"?leave=true", smaller)
	c.want(403, "GET", "/api/config", "")
}

func TestMoved(t *testing.T) {
	doc := func(device, address string) *model.Document {
		d := model.NewDocument()
		d.Objects = append(d.Objects, model.Object{ID: "lan", Kind: "interface", Name: "LAN", Data: &model.Interface{Device: device, Enabled: true,
			IPv4: model.Addressing{Mode: model.ModeStatic, Address: netip.MustParsePrefix(address)}}})
		return d
	}
	before := render.Links(doc("eth0", "192.0.2.1/24"))
	for _, x := range []struct{ here, device, address, want string }{
		{"192.0.2.1", "eth0", "192.0.2.5/24", "https://192.0.2.5:4444"},
		{"::ffff:192.0.2.1", "eth0", "192.0.2.5/24", "https://192.0.2.5:4444"},
		{"192.0.2.1", "eth1", "192.0.2.5/24", "goes away"},
		{"192.0.2.1", "eth1", "192.0.2.1/24", ""},
		{"127.0.0.1", "eth0", "192.0.2.5/24", ""},
	} {
		r := httptest.NewRequest("PUT", "/", nil)
		r = r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, &net.TCPAddr{IP: net.ParseIP(x.here), Port: 4444}))
		if err := moved(before, doc(x.device, x.address), r); (err == nil) != (x.want == "") || err != nil && !strings.Contains(err.Error(), x.want) {
			t.Errorf("%+v: %v", x, err)
		}
	}
}

func TestAccess(t *testing.T) {
	c := console(t)
	// the same answer for every failure
	wrong := c.signIn("ana", "wrong", 401)
	if other := c.signIn("nobody", "wrong", 401); other != wrong {
		t.Errorf("an unknown user is told apart: %s / %s", wrong, other)
	}
	if strings.Contains(c.signIn("ana", password, 200), "$2") {
		t.Error("the hash of the password left the server")
	}

	// an automatic refresh does not keep a session alive; the user does
	c.now = c.now.Add(20 * time.Minute)
	c.header = map[string]string{"X-Background": "1"}
	c.want(200, "GET", "/api/config", "")
	c.now = c.now.Add(11 * time.Minute)
	c.want(401, "GET", "/api/config", "")
	c.header = nil
	c.signIn("ana", password, 200)
	c.now = c.now.Add(20 * time.Minute)
	c.want(200, "GET", "/api/config", "")
	c.now = c.now.Add(20 * time.Minute)
	c.want(200, "GET", "/api/config", "")

	// forged requests
	object := `{"kind":"host","name":"H","data":{"ipv4":"198.51.100.1"}}`
	c.header = map[string]string{"Origin": "https://evil.example"}
	c.want(403, "POST", "/api/objects", object)
	c.header = map[string]string{"X-Requested-With": ""}
	c.want(403, "POST", "/api/objects", object)
	c.header = map[string]string{"Origin": "https://fw.example"}
	c.want(200, "POST", "/api/objects", object)
	c.header = nil

	// signing out ends the session itself, not only the cookie
	c.want(204, "DELETE", "/api/session", "")
	c.want(401, "GET", "/api/config", "")

	// five failures from one address close it for that account, not the account for other addresses
	for range 5 {
		c.signIn("ana", "wrong", 401)
	}
	c.signIn("ana", password, 429)
	c.from = "192.0.2.10"
	c.signIn("ana", password, 200)
	c.from = "192.0.2.9"
	c.now = c.now.Add(10*time.Minute + time.Second)
	c.signIn("ana", password, 200)
}

// Every route, as each role: nobody without a session, no change by an auditor.
func TestRoles(t *testing.T) {
	c := console(t)
	param := regexp.MustCompile(`:\w+`)
	for _, r := range (&api{c.s}).routes() {
		path := param.ReplaceAllString(r.path, "999")
		if r.access == setupCode || r.access == setupOnly {
			if code := c.do(r.method, path, "").Code; code != 404 {
				t.Errorf("%s %s on a machine that is set up: %d", r.method, r.path, code)
			}
			continue
		}
		c.cookie = ""
		if code := c.do(r.method, path, "").Code; (code == 401) != (r.access != open) {
			t.Errorf("%s %s without a session: %d", r.method, r.path, code)
		}
		if r.access == open {
			continue
		}
		c.signIn("aldo", password, 200)
		if code := c.do(r.method, path, "").Code; (code == 403) != (r.access == changer) {
			t.Errorf("%s %s as auditor: %d", r.method, r.path, code)
		}
		c.signIn("ana", password, 200)
		if code := c.do(r.method, path, "").Code; code == 401 || code == 403 || code >= 500 && !(r.path == "/api/metrics" && code == 503) { // nothing measures here
			t.Errorf("%s %s as administrator: %d", r.method, r.path, code)
		}
	}
	events, err := c.s.Store.Events(200)
	if err != nil || !slices.ContainsFunc(events, func(e store.Event) bool {
		return e.Username == "aldo" && strings.HasPrefix(e.Action, "POST /api/objects") && strings.HasPrefix(e.Result, "refused")
	}) {
		t.Errorf("the attempt of the auditor is recorded: %v", err)
	}
}

func TestDocumented(t *testing.T) {
	var documented, served []string
	path := ""
	for line := range strings.Lines(string(openapi)) {
		if m := regexp.MustCompile(`^  (/api/\S+):$`).FindStringSubmatch(strings.TrimRight(line, "\n")); m != nil {
			path = regexp.MustCompile(`\{(\w+)\}`).ReplaceAllString(m[1], ":$1")
		} else if m := regexp.MustCompile(`^    (get|post|put|delete):$`).FindStringSubmatch(strings.TrimRight(line, "\n")); m != nil {
			documented = append(documented, strings.ToUpper(m[1])+" "+path)
		}
	}
	for _, r := range (&api{}).routes() {
		if r.caller == unsaid {
			t.Errorf("%s %s does not say whether a token may call it", r.method, r.path)
		}
		served = append(served, r.method+" "+r.path)
	}
	slices.Sort(documented)
	slices.Sort(served)
	if !slices.Equal(documented, served) {
		t.Errorf("openapi.yaml and the routes differ:\n%v\n%v", documented, served)
	}
}

func TestObjects(t *testing.T) {
	c := console(t)
	c.signIn("ana", password, 200)
	field := func(w *httptest.ResponseRecorder) string {
		var p problem
		if err := json.Unmarshal(w.Body.Bytes(), &p); err != nil || len(p.Issues) == 0 {
			t.Fatalf("no issue in %s", w.Body)
		}
		return p.Issues[0].Field
	}
	if f := field(c.want(422, "POST", "/api/objects", `{"kind":"host","name":"H","data":{"ipv4":"1.2.3"}}`)); f != "ipv4" {
		t.Errorf("issue on %q", f)
	}
	if f := field(c.want(422, "POST", "/api/objects", `{"kind":"network","name":"N","data":{"ipv4":"192.0.2.10/24"}}`)); f != "ipv4" {
		t.Errorf("issue on %q", f)
	}
	var made struct {
		ID       string
		Revision store.Revision
	}
	if err := json.Unmarshal(c.want(200, "POST", "/api/objects", `{"kind":"host","name":"H","data":{"ipv4":"198.51.100.1"}}`).Body.Bytes(), &made); err != nil {
		t.Fatal(err)
	}
	if made.Revision.Author != "ana" || made.Revision.Source != "192.0.2.9" || made.Revision.State != store.Active {
		t.Errorf("revision: %+v", made.Revision)
	}
	edit := `{"kind":"host","name":"H2","version":2,"data":{"ipv4":"198.51.100.2"}}`
	c.want(200, "PUT", "/api/objects/"+made.ID, edit)
	c.want(409, "PUT", "/api/objects/"+made.ID, edit) // the second administrator
	c.want(409, "DELETE", "/api/objects/"+made.ID+"?version=2", "")
	c.want(200, "DELETE", "/api/objects/"+made.ID+"?version=3", "")
	c.want(409, "DELETE", "/api/objects/vpn?version=1", "")
	c.want(200, "POST", "/api/revisions/2/restore", "")
	if !strings.Contains(c.want(200, "GET", "/api/config", "").Body.String(), "198.51.100.1") {
		t.Error("the restored revision has the host")
	}
}

func TestPosition(t *testing.T) {
	c := console(t)
	c.signIn("ana", password, 200)
	rule := func(comment string) string {
		return `{"kind":"rule","comment":"` + comment + `","data":{"enabled":true,"action":"drop","sources":["net:any"],"services":["svc:any"],"destinations":["net:any"]}}`
	}
	order := func() (all []string) {
		var d struct {
			Objects []struct{ Kind, Comment string }
		}
		if err := json.Unmarshal(c.want(200, "GET", "/api/config", "").Body.Bytes(), &d); err != nil {
			t.Fatal(err)
		}
		for _, o := range d.Objects {
			if o.Kind == "rule" && strings.HasPrefix(o.Comment, "p-") {
				all = append(all, o.Comment)
			}
		}
		return all
	}
	c.want(200, "POST", "/api/objects", rule("p-last"))
	c.want(200, "POST", "/api/objects?position=0", rule("p-first"))
	c.want(200, "POST", "/api/objects?position=1", rule("p-second"))
	c.want(200, "POST", "/api/objects?position=999", rule("p-end"))
	c.want(400, "POST", "/api/objects?position=x", rule("p-none"))
	if got := order(); !slices.Equal(got, []string{"p-first", "p-second", "p-last", "p-end"}) {
		t.Errorf("order %v", got)
	}
}

func TestBatch(t *testing.T) {
	c := console(t)
	c.signIn("ana", password, 200)
	make := func(body string) string {
		var made struct{ ID string }
		if err := json.Unmarshal(c.want(200, "POST", "/api/objects", body).Body.Bytes(), &made); err != nil {
			t.Fatal(err)
		}
		return made.ID
	}
	host := make(`{"kind":"host","name":"H","data":{"ipv4":"198.51.100.1"}}`)
	other := make(`{"kind":"host","name":"Free","data":{"ipv4":"198.51.100.2"}}`)
	rule := make(`{"kind":"rule","data":{"sources":["` + host + `"],"services":["svc:any"],"destinations":["net:any"],"action":"allow","enabled":false}}`)
	get := func() (out struct {
		Objects []struct {
			ID      string
			Version uint64
			Data    struct{ Enabled bool }
		}
		Changed map[uint64]store.Origin
	}) {
		if err := json.Unmarshal(c.want(200, "GET", "/api/config", "").Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return
	}
	batch := func(code int, action string, ids ...string) string {
		t.Helper()
		list := []string{}
		for _, o := range get().Objects {
			if slices.Contains(ids, o.ID) {
				list = append(list, fmt.Sprintf(`{"id":%q,"version":%d}`, o.ID, o.Version))
			}
		}
		return c.want(code, "POST", "/api/objects/batch", `{"action":"`+action+`","objects":[`+strings.Join(list, ",")+`]}`).Body.String()
	}
	has := func(id string) bool {
		return slices.ContainsFunc(get().Objects, func(o struct {
			ID      string
			Version uint64
			Data    struct{ Enabled bool }
		}) bool {
			return o.ID == id
		})
	}
	if out := batch(422, "delete", host, other); !strings.Contains(out, "uses H") || !has(other) {
		t.Errorf("one in use keeps them all, and is named: %s", out)
	}
	batch(200, "enable", rule)
	for _, o := range get().Objects {
		by, known := get().Changed[o.Version]
		if o.ID == rule && (!o.Data.Enabled || by.Author != "ana" || by.Source != "192.0.2.9" || by.At == 0) {
			t.Errorf("after enable: %+v %+v", o, by)
		}
		if o.Version == 0 && known {
			t.Errorf("%s came with the system: %+v", o.ID, by)
		}
	}
	batch(409, "enable", host)     // it has no switch
	batch(409, "delete", "vpn")    // a setting
	batch(400, "duplicate", other) // unknown
	c.want(409, "POST", "/api/objects/batch", `{"action":"delete","objects":[{"id":"`+other+`","version":999}]}`)
	batch(200, "delete", host, rule, other) // the only user of the host goes with it
	if has(host) || has(rule) || has(other) {
		t.Error("they are still there")
	}
}

func TestAccounts(t *testing.T) {
	c := console(t)
	c.signIn("aldo", password, 200)
	auditor := c.cookie
	c.signIn("ana", password, 200)
	c.want(409, "PUT", "/api/accounts/1", `{"username":"ana","role":"auditor","enabled":true}`)
	c.want(409, "PUT", "/api/accounts/1", `{"username":"ana","role":"admin","enabled":false}`)
	c.want(409, "DELETE", "/api/accounts/1", "")
	c.want(200, "GET", "/api/session", "") // and nothing was changed by the refusals
	c.want(422, "POST", "/api/accounts", `{"username":"ana","role":"admin","enabled":true,"password":"long enough"}`)
	c.want(422, "POST", "/api/accounts", `{"username":"bia","role":"admin","enabled":true,"password":"short"}`)

	c.want(200, "PUT", "/api/accounts/2", `{"username":"aldo","role":"auditor","enabled":false}`)
	admin := c.cookie
	c.cookie = auditor
	c.want(401, "GET", "/api/config", "")
	c.signIn("aldo", password, 401)
	c.cookie = admin
	c.want(204, "DELETE", "/api/accounts/2", "")
	c.want(404, "DELETE", "/api/accounts/2", "")
}

func TestPeriods(t *testing.T) {
	c := console(t)
	c.signIn("ana", password, 200)
	version := map[string]uint64{}
	id := func(body string) string {
		var made struct {
			ID       string
			Revision store.Revision
		}
		if err := json.Unmarshal(c.want(200, "POST", "/api/objects", body).Body.Bytes(), &made); err != nil {
			t.Fatal(err)
		}
		version[made.ID] = made.Revision.Number
		return made.ID
	}
	c.want(422, "POST", "/api/objects", `{"kind":"time_period","name":"No day","data":{"type":"recurring","from":"08:00","to":"18:00"}}`)
	day := func(d int) string { return c.now.UTC().AddDate(0, 0, d).Format("2006-01-02T15:04") }
	single := func(name, from, to string) string {
		return id(`{"kind":"time_period","name":"` + name + `","data":{"type":"single","start":"` + from + `","end":"` + to + `"}}`)
	}
	over, now, soon := single("Over", day(-9), day(-8)), single("Now", day(-1), day(1)), single("Soon", day(3), day(4))
	rule := id(`{"kind":"rule","data":{"enabled":true,"action":"drop","sources":["net:any"],"services":["svc:any"],"destinations":["net:any"],"period":"` + over + `"}}`)
	var got struct {
		Periods  map[string]struct{ Holds bool }
		Warnings []struct{ Object, Field, Message string }
	}
	if err := json.Unmarshal(c.want(200, "GET", "/api/config", "").Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Periods) != 3 || got.Periods[over].Holds || !got.Periods[now].Holds || got.Periods[soon].Holds {
		t.Errorf("%+v", got.Periods)
	}
	if len(got.Warnings) != 1 || got.Warnings[0].Object != rule || got.Warnings[0].Field != "period" {
		t.Errorf("%+v", got.Warnings)
	}
	if w := c.want(422, "DELETE", fmt.Sprintf("/api/objects/%s?version=%d", over, version[over]), ""); !strings.Contains(w.Body.String(), "Rule") {
		t.Errorf("in use: %s", w.Body)
	}
}
