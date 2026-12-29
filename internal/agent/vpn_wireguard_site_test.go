package agent

import (
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"brickgate/internal/model"
)

func TestWireGuardSite(t *testing.T) {
	// what an agent that was killed left behind
	m, dir := &machine{links: []Link{{Name: "ga-w9"}}, tunnels: map[string]string{"ga-w9": "old"}}, t.TempDir()
	a := start(t, m, dir)
	defer a.Close()
	d := document(t, "192.0.2.0/24")
	d.Objects = append(d.Objects,
		model.Object{ID: "here", Kind: "network", Name: "Here", Data: &model.Network{IPv4: netip.MustParsePrefix("10.1.0.0/24")}},
		model.Object{ID: "there", Kind: "network", Name: "There", Data: &model.Network{IPv4: netip.MustParsePrefix("10.2.0.0/24")}},
		model.Object{ID: "gw", Kind: "dns_host", Name: "Gateway", Data: &model.DNSHost{Hostname: "fw.example.com"}})
	x := &model.WireGuardSite{Local: []model.ID{"here"}, Remote: []model.ID{"there"}, Gateway: "gw", GatewayPort: 51821, Enabled: true}
	if err := d.Put(model.Object{ID: "w1", Kind: "wireguard_site", Name: "Plant", Data: x}); err != nil {
		t.Fatal(err)
	}
	revision := uint64(0)
	apply := func() error {
		revision++
		st, err := a.Apply(revision, d.Clone())
		if err == nil && st.Waiting {
			_, err = a.Confirm(revision)
		}
		return err
	}
	state := func(want string) SiteStatus {
		t.Helper()
		st := a.wgSites.status()
		if len(st) != 1 || st[0].State != want {
			t.Fatalf("not %s: %+v", want, st)
		}
		return st[0]
	}
	if err := apply(); err != nil {
		t.Fatal(err)
	}
	st := state("missing")
	private, err := os.ReadFile(filepath.Join(dir, "sites", "w1", siteKey))
	if err != nil || !model.WireGuardKey(st.PublicKey) || len(m.tunnels) != 0 {
		t.Fatalf("%v %+v %v", err, st, m.tunnels)
	}

	x.Key = st.PublicKey
	if err := apply(); err == nil || !strings.Contains(err.Error(), "key of this firewall") {
		t.Errorf("the own key was accepted: %v", err)
	}
	x.Key = testKey(7)
	if err := apply(); err != nil {
		t.Fatal(err)
	}
	other := d.Clone()
	other.Index()["w1"].Data.(*model.WireGuardSite).Key = testKey(8)
	if st, err := a.Apply(99, other); err != nil || !st.Waiting { // who comes through the tunnel may be out now
		t.Errorf("another key asks for no confirmation: %+v %v", st, err)
	}
	if _, err := a.Undo(99); err != nil || !strings.Contains(m.tunnels["ga-w1"], testKey(7)) {
		t.Error("the undo does not bring the key back", err)
	}
	other = d.Clone()
	other.Index()[x.Gateway].Data.(*model.DNSHost).Hostname = "elsewhere.example.com"
	if st, err := a.Apply(99, other); err != nil || !st.Waiting {
		t.Errorf("another address of the gateway asks for no confirmation: %+v %v", st, err)
	}
	if _, err := a.Undo(99); err != nil {
		t.Error(err)
	}
	conf := func() string { return m.tunnels["ga-w1"] }
	if st := state("down"); st.Problem != "the name of the gateway has no address" || strings.Contains(conf(), "Endpoint") {
		t.Errorf("%+v", st)
	}
	name := func(addresses ...string) {
		var list []netip.Addr
		for _, s := range addresses {
			list = append(list, netip.MustParseAddr(s))
		}
		a.names.mu.Lock()
		a.names.known["fw.example.com"] = Name{Addresses: list}
		a.names.mu.Unlock()
		a.wgSites.again()
	}
	name("203.0.113.5", "2001:db8::5")
	for _, w := range []string{"Endpoint = 203.0.113.5:51821", "PublicKey = " + testKey(7), "AllowedIPs = 10.2.0.0/24", "PersistentKeepalive", string(private)} {
		if !strings.Contains(conf(), w) {
			t.Errorf("no %q", w)
		}
	}
	if strings.Contains(conf(), "ListenPort") {
		t.Error("an end that only connects opens a port")
	}
	if st := state("down"); !strings.Contains(st.Problem, "nothing was heard") {
		t.Errorf("%+v", st)
	}

	// one that is up is left alone; one that stays down tries the next address, and then the first again
	n := m.sets
	h := a.wgSites.have["w1"]
	m.peers = map[string]Peer{testKey(7): {Source: "203.0.113.5:51821", Heard: time.Now()}}
	h.set = time.Time{}
	a.wgSites.again()
	if state("up"); m.sets != n {
		t.Error("a tunnel that is up was set again")
	}
	m.peers = map[string]Peer{testKey(7): {Heard: time.Now().Add(-4 * time.Minute)}}
	state("down")
	for _, w := range []string{"[2001:db8::5]:51821", "203.0.113.5:51821"} {
		h.set = time.Time{}
		if a.wgSites.again(); !strings.Contains(conf(), "Endpoint = "+w) {
			t.Errorf("not %s", w)
		}
	}
	h.last = time.Time{}
	m.peers = map[string]Peer{testKey(7): {Heard: time.Now().Add(time.Hour)}} // the clock was set back
	state("up")
	h.seen = h.seen.Add(-alive)
	state("down")
	name("203.0.113.9")
	if !strings.Contains(conf(), "Endpoint = 203.0.113.9:") {
		t.Error("the new address of the name is not used")
	}
	name("10.2.0.7")
	if st := state("down"); conf() != "" || !strings.Contains(st.Problem, "remote networks") {
		t.Errorf("a gateway inside its tunnel: %+v", st) // without a device the kernel cannot go on with the old address
	}
	if name("203.0.113.9"); !strings.Contains(conf(), "Endpoint = 203.0.113.9:") {
		t.Error("the tunnel does not come back with an address that is right")
	}

	// a device that is gone comes back, also after a failure
	delete(m.tunnels, "ga-w1")
	m.links = nil
	m.fail = "tunnel"
	a.wgSites.again()
	m.fail = ""
	if a.wgSites.again(); conf() == "" {
		t.Error("the device was not made again")
	}
	n = m.sets
	if err := a.wgSites.restart("w1"); err != nil || m.sets != n+1 || a.wgSites.restart("w2") != ErrNoSite {
		t.Error("not started again", err)
	}

	// the key is where it belongs, and nowhere else
	if keys, err := ReadKeys(dir); err != nil || string(keys["sites/w1/"+siteKey]) != string(private) {
		t.Error("not in the complete backup", err)
	}
	b, err := os.ReadFile(a.file())
	if err != nil || strings.Contains(string(b)+fmt.Sprintf("%+v", a.wgSites.status()), string(private)) {
		t.Error("the private key is shown", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sites", "w1", siteKey), []byte("secret\nPostUp = x"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.wgSites.again()
	if st := state("down"); st.Problem != errDamaged.Error() || len(m.tunnels) != 0 {
		t.Errorf("%+v %v", st, m.tunnels)
	}
	m.ended = nil
	if err := d.Delete("w1", d.Index()["w1"].Version); err != nil {
		t.Fatal(err)
	}
	if err := apply(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "sites", "w1")); err == nil {
		t.Error("the key of a deleted connection stays")
	}
	if !slices.Contains(m.ended, netip.MustParsePrefix("10.2.0.0/24")) {
		t.Errorf("open connections go on in clear: %v", m.ended)
	}
}
