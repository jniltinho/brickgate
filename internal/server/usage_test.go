package server

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"brickgate/internal/agent"
	"brickgate/internal/config"
)

// Without anybody measured: what is refused, and what reaches the access log.
func TestUsage(t *testing.T) {
	dir := t.TempDir()
	c := consoleOn(t, config.Config{DBDriver: "sqlite", DataDir: dir})
	c.s.Agent = &double{usage: agent.UsageStatus{State: agent.UsageActive, Version: "7.0", Token: "a-secret-token"}}
	c.signIn("ana", password, 200)
	var inside struct{ ID string }
	_ = json.Unmarshal(c.want(200, "POST", "/api/objects", `{"kind":"interface","name":"Internal","data":{"device":"lan0","enabled":true,"ipv4":{"mode":"static","address":"10.10.0.1/24"}}}`).Body.Bytes(), &inside)

	ntopng := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Token a-secret-token" {
			t.Error("without the token")
		}
		names := map[string]string{"ntopng/interfaces": "interfaces", "host/data": "host", "flow/active": "flows", "host/alert/list": "alerts-host", "flow/alert/list": "alerts-flow"}
		b, _ := os.ReadFile("../ntopng/testdata/" + names[strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/lua/rest/v2/get/"), ".lua")] + ".json")
		_, _ = w.Write(b)
	}))
	defer ntopng.Close()
	c.s.UsageAddress = ntopng.Listener.Addr().String()
	d, _, err := c.s.Store.Current()
	if err != nil {
		t.Fatal(err)
	}
	c.want(200, "PUT", "/api/objects/usage", fmt.Sprintf(`{"kind":"usage","name":"Network usage","version":%d,"data":{"enabled":true,"interfaces":["%s"],"keep_days":30}}`, d.Index()["usage"].Version, inside.ID))

	of := "/api/usage/" + inside.ID
	c.want(503, "GET", of+"/flows", "") // not read yet
	go c.s.FollowUsage(t.Context())
	for range 100 {
		if c.do("GET", of+"/flows", "").Code == 200 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	for path, code := range map[string]int{
		"/api/usage": 200, of + "/now": 200, of + "/flows?application=TLS&direction=out": 200,
		"/api/usage/elsewhere/now": 404, "/api/usage/..%2F..%2Fadmin/now": 404, of + "/admin": 404, of + "/hosts/x": 400, of + "/hosts/fe80::1%25eth0": 400,
		of + "/flows?host=x": 400, of + "/flows?direction=x": 400, of + "/flows?application=" + strings.Repeat("x", 101): 400,
		of + "/history": 400, of + "/history?from=2026-01-01&to=2026-03-01": 400, of + "/history?from=2026-01-01&to=2026-01-02&host=x": 400,
	} {
		if r := c.do("GET", path, ""); r.Code != code || strings.Contains(r.Body.String(), "secret") {
			t.Errorf("%s: %d %s", path, r.Code, r.Body)
		}
	}
	looks := func() int {
		t.Helper()
		e, err := c.s.Store.Events(100)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, x := range e {
			if strings.HasPrefix(x.Action, "look at the network usage of 10.10.0.10") && x.Username == "ana" && x.Source == c.from {
				n++
			}
		}
		return n
	}
	if looks() != 0 {
		t.Error("nobody looked at one host")
	}
	one := c.want(200, "GET", of+"/hosts/10.10.0.10", "").Body.String()
	if !strings.Contains(one, `"active":true`) || !strings.Contains(one, "Possible SQL Inj") || !strings.Contains(one, `"with":"203.0.113.2"`) {
		t.Error(one)
	}
	c.header = map[string]string{"X-Background": "1"} // the page refreshes
	c.want(200, "GET", of+"/hosts/10.10.0.10", "")
	c.want(200, "GET", of+"/flows?host=10.10.0.10", "")
	c.want(200, "GET", of+"/history?from=2026-01-01&to=2026-01-02&host=10.10.0.10", "")
	c.header = nil
	if n := looks(); n != 1 {
		t.Errorf("one look in ten minutes: %d", n)
	}
	c.now = c.now.Add(11 * time.Minute)
	c.want(200, "GET", of+"/flows?host=10.10.0.10", "")
	if n := looks(); n != 2 {
		t.Errorf("and another one after them: %d", n)
	}
	c.want(204, "DELETE", "/api/usage/hosts/10.10.0.10", "")
	if e, _ := c.s.Store.Events(1); e[0].Action != "delete the network usage of 10.10.0.10" {
		t.Errorf("%+v", e)
	}
	c.want(400, "DELETE", "/api/usage/hosts/x", "")

	// without the line in the log, no answer
	db, err := sql.Open("sqlite", filepath.Join(dir, "brickgate.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("DROP TABLE events"); err != nil {
		t.Fatal(err)
	}
	if r := c.do("GET", of+"/hosts/10.10.0.77", ""); r.Code < 500 || strings.Contains(r.Body.String(), "active") {
		t.Error(r.Code, r.Body)
	}
}
