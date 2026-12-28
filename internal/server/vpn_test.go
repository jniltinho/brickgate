package server

import (
	"encoding/json"
	"fmt"
	"go-astaro/internal/service"
	"net/netip"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go-astaro/internal/agent"
	"go-astaro/internal/model"
)

func TestVPNAccounts(t *testing.T) {
	c := console(t)
	d := &double{}
	c.s.Agent = d
	if err := c.s.Start(); err != nil {
		t.Fatal(err)
	}
	c.signIn("ana", password, 200)
	add := func(name string, code int) uint {
		t.Helper()
		w := c.want(code, "POST", "/api/accounts", fmt.Sprintf(`{"username":%q,"role":"none","enabled":true,"vpn":true,"password":%q}`, name, password))
		var a struct{ ID uint }
		_ = json.Unmarshal(w.Body.Bytes(), &a)
		return a.ID
	}
	bia, caio := add("bia", 200), add("caio", 200)
	if len(d.list.List) != 2 || d.list.List[0].Slot != 0 || d.list.List[1].Slot != 1 || d.list.List[1].Serial != "" {
		t.Fatalf("the agent got %+v", d.list)
	}
	// only the VPN: the console answers as to a wrong password
	mine := c.cookie
	wrong := c.signIn("ana", "wrong", 401)
	if got := c.signIn("bia", password, 401); got != wrong {
		t.Errorf("an account of the VPN is told apart: %s", got)
	}
	c.cookie = mine
	c.want(422, "POST", "/api/accounts", `{"username":"none","role":"none","enabled":true,"password":"`+password+`"}`)

	// the client file is delivered once, and changes the valid certificate
	path := fmt.Sprintf("/api/accounts/%d", bia)
	w := c.want(200, "POST", path+"/vpn-file", "")
	if !strings.Contains(w.Header().Get("Content-Disposition"), "bia.ovpn") || w.Header().Get("Cache-Control") != "no-store" || d.list.List[0].Serial != "77" {
		t.Errorf("file: %v, %+v", w.Header(), d.list.List[0])
	}
	if out := c.want(200, "GET", "/api/accounts", "").Body.String(); strings.Contains(out, `"77"`) || !strings.Contains(out, `"vpn_expires":1`) {
		t.Errorf("accounts: %s", out)
	}
	c.want(204, "DELETE", path+"/vpn-file", "")
	if d.list.List[0].Serial != "" {
		t.Error("the certificate was not revoked")
	}

	// a definition for rules; an account in use keeps its access
	if out := c.want(200, "GET", "/api/config", "").Body.String(); !strings.Contains(out, `"bia (VPN)"`) {
		t.Error("no definition of the account")
	}
	rule := `{"kind":"rule","data":{"sources":["account:%d"],"services":["svc:any"],"destinations":["net:any"],"action":"allow","enabled":true}}`
	c.want(200, "POST", "/api/objects", fmt.Sprintf(rule, bia))
	c.want(422, "POST", "/api/objects", fmt.Sprintf(rule, 99))
	c.want(422, "DELETE", path, "")
	c.want(422, "PUT", path, `{"username":"bia","role":"auditor","enabled":true}`)

	// connected with the own account
	c.from = "10.242.2.3" // of caio
	c.want(409, "PUT", fmt.Sprintf("/api/accounts/%d", caio), `{"username":"caio","role":"none","vpn":true,"enabled":false}`)
	c.want(409, "DELETE", fmt.Sprintf("/api/accounts/%d", caio), "")
	c.from = "192.0.2.9"
	c.want(204, "DELETE", fmt.Sprintf("/api/accounts/%d", caio), "")
	if again := add("davi", 200); again == caio || d.list.List[1].Slot != 1 {
		t.Errorf("the place that got free is used again: %+v", d.list.List)
	}

	// the settings of a new firewall have the version 0, and can be edited
	settings := `{"kind":"vpn","name":"VPN server","version":%d,"data":{"enabled":true,%s"public_host":"vpn.example","protocol":"udp","port":1194,"pool_ipv4":"10.242.2.0/24","pool_ipv6":"fd00:9::/64"}}`
	if _, err := c.s.Change("ana", "", func(d *model.Document) error {
		d.Objects = append(d.Objects, model.Object{ID: "lan", Kind: "interface", Name: "LAN", Data: &model.Interface{Device: "eth7", Enabled: true,
			IPv4: model.Addressing{Mode: model.ModeStatic, Address: netip.MustParsePrefix("10.0.0.1/24")}}})
		return d.Put(model.Object{ID: "far", Kind: "network", Name: "Far", Data: &model.Network{IPv4: netip.MustParsePrefix("10.77.0.0/24")}})
	}); err != nil {
		t.Fatal(err)
	}
	const one = `"address":"lan:address",`
	if out := c.want(422, "PUT", "/api/objects/vpn", fmt.Sprintf(settings, 0, "")).Body.String(); !strings.Contains(out, "choose the address") {
		t.Error(out)
	}
	c.want(200, "PUT", "/api/objects/vpn", fmt.Sprintf(settings, 0, one))
	c.want(409, "PUT", "/api/objects/vpn", fmt.Sprintf(settings, 0, one))
	site := `{"kind":"vpn_site","name":"Branch","data":{"enabled":true,"role":"server",%s"public_host":"vpn.example","protocol":"udp","port":1195,"local":["lan:network"],"remote":["far"]}}`
	c.want(422, "POST", "/api/objects", fmt.Sprintf(site, ""))
	c.want(200, "POST", "/api/objects", fmt.Sprintf(site, one))
	c.want(409, "PUT", "/api/objects/nothing", fmt.Sprintf(rule, bia))

	// a pool that ends
	pool := func(p string) error {
		_, err := c.s.Change("ana", "", func(d *model.Document) error {
			d.Index()["vpn"].Data.(*model.VPN).PoolIPv4 = netip.MustParsePrefix(p)
			return nil
		})
		return err
	}
	if err := pool("10.9.0.0/29"); err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		add(fmt.Sprintf("user%d", i), 200)
	}
	add("full", 422)
	if err := pool("10.9.0.0/30"); err == nil {
		t.Error("a pool smaller than its accounts")
	}

	d.vpn.Connections = []agent.Connection{{ID: 5, Username: "bia"}}
	c.want(204, "DELETE", "/api/vpn/connections/5", "")
	c.want(409, "DELETE", "/api/vpn/connections/6", "")
	if out := c.want(200, "GET", "/api/events", "").Body.String(); d.ended != 5 || !strings.Contains(out, "end the VPN connection of bia") {
		t.Errorf("ended %d: %s", d.ended, out)
	}
}

// What happened in the VPN is written once, and an agent that missed a change gets it.
func TestVPNWatch(t *testing.T) {
	c := console(t)
	d := &double{vpn: agent.VPNStatus{Events: []agent.VPNEvent{{ID: 9, At: time.Now(), Username: "bia", Action: "VPN connection", Result: "accepted"}}}}
	c.s.Agent = d
	synctest.Test(t, func(t *testing.T) {
		go c.s.Watch(t.Context())
		time.Sleep(10 * time.Second)
	})
	events, err := c.s.Store.Events(50)
	n := 0
	for _, e := range events {
		if e.Username == "bia" {
			n++
		}
	}
	if err != nil || n != 1 || d.list.Version == 0 {
		t.Errorf("%d events, %+v, %v", n, d.list, err)
	}
}

// Saving an account that was read before a revocation does not bring the certificate back.
func TestRevokedMeanwhile(t *testing.T) {
	c := console(t)
	a, err := c.s.SaveAccount(0, service.AccountInput{Username: "bia", Role: "none", VPN: true, Enabled: true, Password: "her password"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := c.s.Store.SetCertificate(a.ID, "77", 1); err != nil {
		t.Fatal(err)
	}
	read, err := c.s.Store.Account(a.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.s.Store.SetCertificate(a.ID, "", 0); err != nil {
		t.Fatal(err)
	}
	read.FullName = "Bia"
	if err := c.s.Store.SaveAccount(read, false, 10); err != nil {
		t.Fatal(err)
	}
	if now, _ := c.s.Store.Account(a.ID); now.VPNSerial != "" || now.VPNSlot == nil || now.FullName != "Bia" {
		t.Errorf("%+v", now)
	}
}
