package server

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"brickgate/internal/model"
	"brickgate/internal/service"
	"brickgate/internal/store"
)

// token makes one for ana (account 1) or aldo (2) and gives its identifier and secret.
func (c *client) token(body string) (id uint, secret string) {
	c.t.Helper()
	var made struct {
		ID     uint
		Secret string
	}
	if err := json.Unmarshal(c.want(200, "POST", "/api/tokens", body).Body.Bytes(), &made); err != nil || !strings.HasPrefix(made.Secret, "ga_") || len(made.Secret) != 55 {
		c.t.Fatalf("%+v %v", made, err)
	}
	return made.ID, made.Secret
}

// with is a program: no cookie, no other header.
func (c *client) with(secret string) *client {
	return &client{t: c.t, h: c.h, s: c.s, now: c.now, from: c.from, header: map[string]string{"X-Requested-With": "", "Authorization": "Bearer " + secret}}
}

const host = `{"kind":"host","name":"Made by a program","data":{"ipv4":"198.51.100.1"}}`

func TestTokens(t *testing.T) {
	c := console(t)
	c.signIn("ana", password, 200)
	_, reads := c.token(`{"name":"watch","account_id":1,"enabled":true}`)
	id, changes := c.token(`{"name":"backup job","account_id":1,"change":true,"enabled":true}`)

	r, w := c.with(reads), c.with(changes)
	r.want(200, "GET", "/api/config", "")
	r.want(403, "POST", "/api/objects", host)
	w.want(200, "POST", "/api/objects", host)
	if list, err := c.s.Store.Revisions(0, 1); err != nil || list[0].Author != "ana (token backup job)" {
		t.Errorf("the changelog names the token: %+v %v", list, err)
	}

	// the secret is nowhere, and the list has the last use
	out := c.want(200, "GET", "/api/tokens", "").Body.String()
	x, _ := c.s.Store.Token(id)
	events, _ := c.s.Store.Events(100)
	log, _ := json.Marshal(events)
	if strings.Contains(out+string(log), changes) || strings.Contains(out, x.Hash) || x.Hash == changes || x.UsedAt == 0 || x.UsedFrom != c.from {
		t.Errorf("%s %+v", out, x)
	}
	for _, body := range []string{`{"name":"","account_id":1}`, `{"name":"a","account_id":9}`, `{"name":"a","account_id":2,"change":true,"enabled":true}`, `{"name":"a","account_id":1,"networks":["192.0.2.1/24"]}`,
		`{"name":"a","account_id":1,"until":"28/12/2026"}`, `{"name":"watch","account_id":1}`} {
		c.want(422, "POST", "/api/tokens", body)
	}
	c.want(404, "PUT", "/api/tokens/99", `{"name":"a","account_id":1}`)

	edit := func(rest string) {
		t.Helper()
		c.want(200, "PUT", fmt.Sprintf("/api/tokens/%d", id), `{"name":"backup job","account_id":1`+rest+`}`)
	}
	edit(`,"enabled":false`)
	w.want(401, "GET", "/api/config", "")
	edit(`,"enabled":true,"networks":["203.0.113.0/24","192.0.2.9"]`)
	w.want(200, "GET", "/api/config", "")
	w.want(403, "POST", "/api/objects", host) // it only reads now
	w.from = "192.0.2.10"
	other := w.want(401, "GET", "/api/config", "").Body.String()
	w.from = "192.0.2.9"
	edit(`,"enabled":true,"until":"` + c.now.UTC().AddDate(0, 0, 2).Format(time.DateOnly) + `"`)
	w.want(200, "GET", "/api/config", "")
	c.now = c.now.AddDate(0, 0, 4)
	if ended := w.want(401, "GET", "/api/config", "").Body.String(); ended != other || other != c.with("ga_wrong").want(401, "GET", "/api/config", "").Body.String() {
		t.Error("the answers tell a token that exists from one that does not")
	}

	// guesses are refused after a while, and a good token goes on
	last := 0
	for range 6 {
		last = c.with("ga_wrong").do("GET", "/api/config", "").Code
	}
	if last != 429 {
		t.Errorf("the last guess: %d", last)
	}
	r.want(200, "GET", "/api/config", "")

	// the account decides at each request
	c.signIn("ana", password, 200)
	a := `{"username":"ana","role":"auditor","enabled":true}`
	c.want(200, "POST", "/api/accounts", `{"username":"root2","role":"admin","enabled":true,"password":"`+password+`"}`)
	edit(`,"enabled":true,"change":true`)
	w.want(200, "GET", "/api/config", "")
	c.want(200, "PUT", "/api/accounts/1", a)
	w.want(403, "POST", "/api/objects", host)
	c.signIn("root2", password, 200)
	edit(`,"enabled":false,"change":true`) // off, although its account may do less than it now
	c.want(422, "PUT", fmt.Sprintf("/api/tokens/%d", id), `{"name":"backup job","account_id":1,"change":true,"enabled":true}`)
	edit(`,"enabled":true`)
	c.signIn("root2", password, 200)
	c.want(200, "PUT", "/api/accounts/1", `{"username":"ana","role":"none","vpn":true,"enabled":true}`)
	c.now = c.now.Add(11 * time.Minute)
	w.want(401, "GET", "/api/config", "")
	c.want(204, "DELETE", "/api/accounts/1", "")
	if list, err := c.s.Store.Tokens(); err != nil || len(list) != 0 {
		t.Errorf("the tokens go with their account: %+v %v", list, err)
	}
}

// What no token may, on every route, and through the configuration.
func TestTokenLimits(t *testing.T) {
	c := console(t)
	c.signIn("ana", password, 200)
	_, secret := c.token(`{"name":"all","account_id":1,"change":true,"enabled":true}`)
	w := c.with(secret)
	forbidden := []string{"/api/wireguard/devices", "/second-factor", "/api/accounts", "/api/tokens", "/api/capture", "/api/updates/", "/api/backups", "/api/restore", "/api/import", "/api/certificate", "/file", "/key", "/password", "/api/ips/code"}
	for _, r := range (&api{c.s}).routes() {
		if r.access == open {
			continue
		}
		code := w.do(r.method, regexp.MustCompile(`:\w+`).ReplaceAllString(r.path, "999"), "").Code
		want := strings.HasPrefix(r.path, "/api/revisions/:number/") && r.path != "/api/revisions/:number/restore" || // there is none of its own
			r.path == "/api/session" && r.method == "DELETE" || slices.ContainsFunc(forbidden, func(p string) bool { return strings.Contains(r.path, p) })
		if (code == 403) != want || code == 401 {
			t.Errorf("%s %s with a token: %d", r.method, r.path, code)
		}
	}

	shell := func() model.Object {
		d, _, err := c.s.Store.Current()
		if err != nil {
			t.Fatal(err)
		}
		return *d.Index()["shell"]
	}
	_, first, _ := c.s.Store.Current()
	o := shell()
	o.Data.(*model.Shell).Off = !o.Data.(*model.Shell).Off
	body, _ := json.Marshal(o)
	w.want(403, "PUT", "/api/objects/shell", string(body))
	c.want(200, "PUT", "/api/objects/shell", string(body))
	back := fmt.Sprintf("/api/revisions/%d/restore", first.Number)
	w.want(403, "POST", back, "")
	c.want(200, "POST", back, "")
	w.want(200, "POST", "/api/objects", host)
	w.want(200, "POST", back, "") // the same shell

	// a tunnel that trusts a certificate, a request that waited while the token ended, and the change of a person
	add := func(body string) string {
		t.Helper()
		var made struct{ ID string }
		if err := json.Unmarshal(w.want(200, "POST", "/api/objects", body).Body.Bytes(), &made); err != nil {
			t.Fatal(err)
		}
		return made.ID
	}
	card := add(`{"kind":"interface","name":"Card","data":{"device":"eth9","enabled":true,"ipv4":{"mode":"static","address":"198.51.100.1/24"}}}`)
	far := add(`{"kind":"network","name":"Far","data":{"ipv4":"10.77.0.0/24"}}`)
	tunnel := `{"kind":"ipsec_connection","name":"T","data":{"auth":"certificate","ike":"ikev2","policy":"strong","interface":"` + card + `","local":["` + card + `:network"],"remote":["` + far + `"]}}`
	if out := w.want(403, "POST", "/api/objects", tunnel).Body.String(); !strings.Contains(out, "certificate of a tunnel") {
		t.Error(out)
	}
	tunnel = `{"kind":"wireguard_site","name":"W","data":{"key":"xTIBA5rboUvnH4htodjb6e697QjLERt1NAB4mZqp8Dg=","address":"` + card + `:address","port":51821,"local":["` + card + `:network"],"remote":["` + far + `"]}}`
	if out := w.want(403, "POST", "/api/objects", tunnel).Body.String(); !strings.Contains(out, "key of a tunnel") {
		t.Error(out)
	}
	r, _ := c.s.Store.Revisions(0, 1)
	for _, do := range []string{"confirm", "undo"} {
		w.want(403, "POST", fmt.Sprintf("/api/revisions/%d/%s", first.Number, do), "")
		if w.do("POST", fmt.Sprintf("/api/revisions/%d/%s", r[0].Number, do), "").Code == 403 {
			t.Error("its own change: ", do)
		}
	}
	x, _ := c.s.Store.Tokens()
	x[0].Enabled = false
	if err := c.s.Store.SaveToken(&x[0]); err != nil {
		t.Fatal(err)
	}
	if err := c.s.TokenChanges(x[0].ID, c.from); err != service.ErrToken {
		t.Errorf("a token that ended while its request waited: %v", err)
	}

	// a cookie beside the header gives nothing, and another scheme neither
	both := c.with("ga_wrong")
	both.cookie = c.cookie
	both.want(401, "GET", "/api/config", "")
	both.header["Authorization"] = "Basic YTpi"
	both.want(401, "GET", "/api/config", "")
	if e, err := c.s.Store.Events(500); err != nil || !slices.ContainsFunc(e, func(e store.Event) bool {
		return e.Action == "POST /api/accounts" && e.Username == "ana" && strings.Contains(e.Result, "token all")
	}) {
		t.Errorf("the refusal is in the log with the name of the token: %v", err)
	}
}
