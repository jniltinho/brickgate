package server

import (
	"crypto/tls"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"brickgate/internal/agent"
	"brickgate/internal/backup"
	"brickgate/internal/config"
	"brickgate/internal/model"
	"brickgate/internal/service"
	"brickgate/internal/store"
)

// pemPair makes a certificate and its key.
func pemPair(t *testing.T, name string) store.Certificate {
	t.Helper()
	dir := t.TempDir()
	if _, err := TLSConfig(config.Config{DataDir: dir, TLSHosts: name}); err != nil {
		t.Fatal(err)
	}
	read := func(f string) string {
		b, err := os.ReadFile(filepath.Join(dir, f))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	return store.Certificate{Chain: read("console-cert.pem"), Key: read("console-key.pem")}
}

func text(t *testing.T, x any) string {
	t.Helper()
	b, err := json.Marshal(x)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestCertificate(t *testing.T) {
	c := console(t)
	own, err := TLSConfig(config.Config{DataDir: t.TempDir(), TLSHosts: "own.example"})
	if err != nil {
		t.Fatal(err)
	}
	ServeCertificate(own, c.s, false)
	serves := func(name string) {
		t.Helper()
		if x, err := own.GetCertificate(&tls.ClientHelloInfo{}); err != nil || x.Leaf.VerifyHostname(name) != nil {
			t.Errorf("not the certificate of %s: %v", name, err)
		}
	}
	serves("own.example")
	c.signIn("ana", password, 200)
	a, b := pemPair(t, "a.example"), pemPair(t, "b.example")
	c.want(204, "PUT", "/api/certificate", text(t, a))
	serves("a.example")
	body := c.want(200, "GET", "/api/certificate", "").Body.String()
	if !strings.Contains(body, `"uploaded"`) || !strings.Contains(body, "a.example") || strings.Contains(body, "KEY") {
		t.Error(body)
	}
	c.want(422, "PUT", "/api/certificate", text(t, store.Certificate{Chain: b.Chain, Key: a.Key}))
	c.want(422, "PUT", "/api/certificate", `{}`)
	serves("a.example")
	c.want(204, "DELETE", "/api/certificate", "")
	serves("own.example")

	c.s.Machine.CertificateFile = true
	c.want(409, "PUT", "/api/certificate", text(t, a))
}

type plan struct {
	Plan     service.Restoring
	Revision store.Revision
}

func TestBackup(t *testing.T) {
	c := console(t) // revision 1
	d := &double{vpn: agent.VPNStatus{Authority: "one"}}
	c.s.Agent = d
	if err := c.s.Start(); err != nil {
		t.Fatal(err)
	}
	c.signIn("ana", password, 200)
	c.want(200, "POST", "/api/objects", `{"kind":"host","name":"kept","data":{"ipv4":"198.51.100.1"}}`)
	c.want(200, "POST", "/api/objects", `{"kind":"interface","name":"LAN","data":{"device":"eth7","enabled":true,"ipv4":{"mode":"static","address":"10.0.0.1/24"}}}`)
	c.want(200, "POST", "/api/objects", `{"kind":"rule","data":{"sources":["net:any"],"services":["svc:https"],"destinations":["net:any"],"action":"allow","enabled":true}}`)
	c.want(200, "POST", "/api/objects", `{"kind":"rule","data":{"sources":["net:any"],"services":["svc:ssh"],"destinations":["net:any"],"action":"allow","limit":10,"enabled":true}}`)
	c.want(200, "POST", "/api/accounts", `{"username":"bia","role":"none","enabled":true,"vpn":true,"password":"her password"}`)
	c.want(200, "POST", "/api/accounts/3/vpn-file", "")
	first := pemPair(t, "first.example")
	c.want(204, "PUT", "/api/certificate", text(t, first))

	c.want(200, "POST", "/api/backups", `{"comment":"before"}`)
	list := c.want(200, "GET", "/api/backups", "").Body.String()
	if !strings.Contains(list, `"comment":"before"`) || !strings.Contains(list, `"author":"ana"`) || strings.Contains(list, "ontent") {
		t.Error(list)
	}
	c.want(422, "POST", "/api/backups/1/file", `{"passphrase":"short"}`)
	const phrase = "a long passphrase"
	file := c.want(200, "POST", "/api/backups/1/file", `{"passphrase":"`+phrase+`"}`).Body.Bytes()
	content, err := backup.Open(file, phrase)
	if err != nil || content.VPN != nil || content.Certificate.Key == "" {
		t.Fatalf("a copy of the console never has the keys of the VPN: %v, %v", content.VPN, err)
	}
	restore := func(code int, pass, more string) plan {
		t.Helper()
		body := c.want(code, "POST", "/api/restore", fmt.Sprintf(`{"file":%q,"passphrase":%q%s}`, base64.StdEncoding.EncodeToString(file), pass, more)).Body.Bytes()
		var p plan
		if code == 200 {
			if err := json.Unmarshal(body, &p); err != nil {
				t.Fatal(err)
			}
		}
		return p
	}

	// the firewall goes on: another host, password and certificate
	c.want(200, "POST", "/api/objects", `{"kind":"host","name":"later","data":{"ipv4":"198.51.100.2"}}`)
	c.want(200, "PUT", "/api/accounts/1", `{"username":"ana","role":"admin","enabled":true,"password":"another password"}`)
	c.signIn("ana", "another password", 200)
	second := pemPair(t, "second.example")
	c.want(204, "PUT", "/api/certificate", text(t, second))

	restore(422, "a wrong passphrase", "")
	p := restore(200, phrase, "").Plan
	if !slices.Equal(p.Missing, []string{"eth7"}) || p.NewFiles || p.SameCert || len(p.Changes) != 1 || p.Changes[0].Op != "delete" || !slices.Equal(p.Accounts, []string{"ana"}) {
		t.Errorf("%+v", p)
	}
	restore(422, phrase, `,"apply":true`) // no card chosen
	const cards = `,"cards":{"eth7":"eth0"},"apply":true`

	check := func(what string, later bool, pass, wrong string, cert store.Certificate) {
		t.Helper()
		doc, _, _ := c.s.Store.Current()
		if got := strings.Contains(text(t, doc), `"later"`); got != later {
			t.Errorf("%s: the host is there: %v", what, got)
		}
		if got, _ := c.s.Store.Certificate(); got.Chain != cert.Chain {
			t.Errorf("%s: another certificate", what)
		}
		c.signIn("ana", wrong, 401)
		c.signIn("ana", pass, 200)
	}
	// not confirmed: everything returns, and the browser signs in again both times
	r := restore(200, phrase, cards).Revision
	if r.State != store.Pending {
		t.Fatalf("%+v", r)
	}
	c.want(401, "GET", "/api/config", "")
	check("waiting", false, password, "another password", content.Certificate)
	c.want(409, "POST", "/api/accounts", `{"username":"new","role":"admin","enabled":true,"password":"some password"}`)
	c.want(409, "PUT", "/api/certificate", text(t, second))
	d.st = agent.Status{Revision: 4} // the time ended
	c.want(200, "GET", "/api/config", "")
	c.want(401, "GET", "/api/config", "")
	check("undone", true, "another password", password, second)

	// confirmed, on a machine with another authority
	d.vpn.Authority = "two"
	r = restore(200, phrase, cards).Revision
	if a, _ := c.s.Store.Account(3); a.VPNSerial != "" || a.VPNSlot == nil || *a.VPNSlot != 0 {
		t.Errorf("the file of another authority: %+v", a)
	}
	check("restored", false, password, "another password", content.Certificate)
	if err := c.s.Confirm(r.Number, time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	c.want(200, "POST", "/api/accounts", `{"username":"new","role":"admin","enabled":true,"password":"some password"}`)
	doc, _, _ := c.s.Store.Current()
	limits := map[model.ID]uint16{}
	for _, o := range doc.Objects {
		if x, ok := o.Data.(*model.Interface); ok && x.Device != "eth0" {
			t.Errorf("the card was not replaced: %+v", x)
		}
		if x, ok := o.Data.(*model.Rule); ok {
			limits[x.Services[0]] = x.Limit
		}
	}
	if !maps.Equal(limits, map[model.ID]uint16{"svc:https": 0, "svc:ssh": 10}) {
		t.Errorf("the limits of the rules: %v", limits)
	}
	if len(d.list.List) != 1 || d.list.List[0].Serial != "" {
		t.Errorf("the agent has the accounts of the backup: %+v", d.list)
	}
}

// A firewall moves to the other database, and back, with a backup.
func TestMariaDBMove(t *testing.T) {
	dsn := os.Getenv("BRICKGATE_TEST_MARIADB")
	if dsn == "" {
		t.Skip("BRICKGATE_TEST_MARIADB is not set")
	}
	// a database of its own: the tests of the store use the other one
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("CREATE OR REPLACE DATABASE move"); err != nil {
		t.Fatal(err)
	}
	sqlite := func() config.Config { return config.Config{DBDriver: "sqlite", DataDir: t.TempDir()} }
	from := consoleOn(t, sqlite())
	from.signIn("ana", password, 200)
	from.want(200, "POST", "/api/objects", `{"kind":"host","name":"Año ✓ 東京","comment":"kept","data":{"ipv4":"198.51.100.1","ipv6":"2001:db8::1"}}`)
	from.want(200, "POST", "/api/accounts", `{"username":"bia","role":"none","enabled":true,"vpn":true,"password":"her password"}`)
	cert := pemPair(t, "moved.example")
	from.want(204, "PUT", "/api/certificate", text(t, cert))
	const phrase = "a long passphrase"
	for _, cfg := range []config.Config{{DBDriver: "mariadb", DBDSN: dsn[:strings.LastIndex(dsn, "/")] + "/move"}, sqlite()} {
		from.want(200, "POST", "/api/backups", `{"comment":"move"}`)
		file := from.want(200, "POST", "/api/backups/1/file", `{"passphrase":"`+phrase+`"}`).Body.Bytes()
		want, _, err := from.s.Store.Current()
		if err != nil {
			t.Fatal(err)
		}
		accounts, _ := from.s.Store.Accounts()
		to := consoleOn(t, cfg)
		to.signIn("ana", password, 200)
		to.want(200, "POST", "/api/objects", `{"kind":"host","name":"gone","data":{"ipv4":"198.51.100.9"}}`)
		to.want(200, "POST", "/api/restore", fmt.Sprintf(`{"file":%q,"passphrase":%q,"apply":true}`, base64.StdEncoding.EncodeToString(file), phrase))
		to.signIn("ana", password, 200)
		got, _, err := to.s.Store.Current()
		if err != nil || configured(t, got) != configured(t, want) {
			t.Errorf("%s: %v\n%s\nwant\n%s", cfg.DBDriver, err, configured(t, got), configured(t, want))
		}
		if now, _ := to.s.Store.Accounts(); text(t, store.Fulls(now)) != text(t, store.Fulls(accounts)) {
			t.Errorf("%s: %s, want %s", cfg.DBDriver, text(t, store.Fulls(now)), text(t, store.Fulls(accounts)))
		}
		if c, _ := to.s.Store.Certificate(); c.Key == "" || c.Chain != cert.Chain {
			t.Errorf("%s: another certificate", cfg.DBDriver)
		}
		from = to
	}
}

// configured is a document without the versions of its objects, which belong to each database.
func configured(t *testing.T, d *model.Document) string {
	d = d.Clone()
	for i := range d.Objects {
		d.Objects[i].Version = 0
	}
	return text(t, d)
}

func TestDailyBackup(t *testing.T) {
	c := console(t)
	if _, err := c.s.CreateBackup("ana", "by hand", false); err != nil {
		t.Fatal(err)
	}
	for range 15 {
		if _, err := c.s.CreateBackup("brickgate", "", true); err != nil {
			t.Fatal(err)
		}
	}
	list, err := c.s.Store.Backups()
	if err != nil || len(list) != 15 || list[14].Comment != "by hand" || list[13].ID != 3 {
		t.Errorf("14 automatic ones and the manual one: %+v, %v", list, err)
	}
}
