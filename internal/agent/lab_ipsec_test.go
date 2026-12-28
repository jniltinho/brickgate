//go:build integration

package agent

import (
	"crypto/x509"
	"errors"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go-astaro/internal/model"
	"go-astaro/internal/netlab"
	"go-astaro/internal/render"
)

const labKey = "a-key-of-the-lab-0123456789"

// gateways are two firewalls joined over the Internet side. The other one has two addresses, for two connections.
type gateways struct {
	t        *testing.T
	a        *Agent
	b        *ipsec
	here     *model.Document
	there    *model.Document
	revision uint64
}

func (g *gateways) sh(ns, script string) string {
	g.t.Helper()
	out, failed := netlab.Run(ns, "", "sh", "-ec", script)
	if failed {
		g.t.Fatalf("%s: %s", script, out)
	}
	return out
}

func newGateways(t *testing.T) *gateways {
	netlab.New(t)
	a, err := New(Linux{Prefix: netlab.Networkd(t)}, t.TempDir(), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	g := &gateways{t: t, a: a}
	net := func(id model.ID, v4, v6 string) model.Object {
		x := &model.Network{IPv4: netip.MustParsePrefix(v4)}
		if v6 != "" {
			x.IPv6 = netip.MustParsePrefix(v6)
		}
		return model.Object{ID: id, Kind: "network", Name: string(id), Data: x}
	}
	host := func(id model.ID, a string) model.Object {
		return model.Object{ID: id, Kind: "host", Name: string(id), Data: &model.Host{IPv4: netip.MustParseAddr(a)}}
	}
	g.here = networks(t)
	g.here.Objects = append(g.here.Objects, net("plant", "10.9.0.0/24", "fd00:9:9::/64"), net("shop", "10.8.0.0/24", ""), host("gw1", netlab.WAN4), host("gw2", "203.0.113.3"),
		model.Object{ID: "m1", Kind: "masquerading", Data: &model.Masquerading{Network: "lan:network", Interface: "wan", IPv4: true, IPv6: true, Enabled: true}},
		model.Object{ID: "r1", Kind: "rule", Data: &model.Rule{Sources: []model.ID{"lan:network"}, Services: []model.ID{model.AnyService}, Destinations: []model.ID{model.Any}, Action: "allow", Enabled: true}})
	g.there = document(t, "10.0.0.0/24")
	static := func(a string) model.Addressing {
		return model.Addressing{Mode: model.ModeStatic, Address: netip.MustParsePrefix(a)}
	}
	g.there.Objects = append(g.there.Objects, net("plant", "10.9.0.0/24", "fd00:9:9::/64"), net("shop", "10.8.0.0/24", ""), net("office", "10.0.0.0/24", "fd00:1::/64"), host("hq", "203.0.113.1"),
		model.Object{ID: "out1", Kind: "interface", Name: "Out 1", Data: &model.Interface{Device: "eth0", Enabled: true, IPv4: static(netlab.WAN4 + "/24")}},
		model.Object{ID: "out2", Kind: "interface", Name: "Out 2", Data: &model.Interface{Device: "eth9", Enabled: true, IPv4: static("203.0.113.3/24")}})
	g.b = newIPsec(Linux{Prefix: []string{"nsenter", "--net=/run/netns/" + netlab.WAN}}, t.TempDir())
	t.Cleanup(func() { g.b.use(nil, render.Facts{}) })
	g.sh(netlab.WAN, `ip addr add 203.0.113.3/24 dev eth0
		for n in 1 2; do ip link add ga-s$n type xfrm if_id 100$n; ip link set ga-s$n mtu 1400 up; done
		ip addr add 10.9.0.1/24 dev lo; ip addr add 10.8.0.1/24 dev lo; ip addr add fd00:9:9::1/64 dev lo nodad
		ip route add 10.0.0.0/24 dev ga-s1 src 10.9.0.1; ip -6 route add fd00:1::/64 dev ga-s1 src fd00:9:9::1
		ip rule add from 10.8.0.1 table 8 prio 10; ip route add 10.0.0.0/24 dev ga-s2 table 8
		nft 'table inet clear { chain c { type filter hook prerouting priority -500; iifname "eth0" ip daddr { 10.9.0.0/24, 10.8.0.0/24 } counter; iifname "eth0" ip6 daddr fd00:9:9::/64 counter; }; }'`)
	return g
}

func (g *gateways) put(d *model.Document, id model.ID, x model.IPsec) {
	g.t.Helper()
	x.Enabled = true
	o := model.Object{ID: id, Kind: "ipsec_connection", Name: string(id), Data: &x}
	if old := d.Index()[id]; old != nil {
		o.Version = old.Version
	}
	if err := d.Put(o); err != nil {
		g.t.Fatal(err)
	}
	if d == g.there {
		return // it is two firewalls in one
	}
	if err := d.Validate(); err != nil {
		g.t.Fatal(err)
	}
}

func (g *gateways) apply() {
	g.t.Helper()
	g.revision++
	st, err := g.a.Apply(g.revision, g.here.Clone())
	if err == nil && st.Waiting {
		_, err = g.a.Confirm(g.revision)
	}
	if err != nil {
		g.t.Fatal(err)
	}
	g.b.use(g.there.Clone(), render.Facts{})
}

func (g *gateways) until(what string, most time.Duration, ok func(here, there SiteStatus) bool) time.Duration {
	g.t.Helper()
	for start := time.Now(); ; time.Sleep(100 * time.Millisecond) {
		x, y := g.a.ipsec.status(), g.b.status()
		if len(x) > 0 && len(y) > 0 && ok(x[0], y[0]) {
			return time.Since(start)
		}
		if time.Since(start) > most {
			g.t.Fatalf("%s: %+v, %+v", what, x, y)
		}
	}
}

func up(x, y SiteStatus) bool { return x.State == "up" && y.State == "up" }

func (g *gateways) reach(what string, want bool) {
	g.t.Helper()
	for _, x := range [][2]string{{netlab.LAN, "10.9.0.1"}, {netlab.LAN, "fd00:9:9::1"}, {netlab.WAN, netlab.LAN4}, {netlab.WAN, netlab.LAN6}} {
		if got := netlab.Pings(x[0], x[1]); got != want {
			g.t.Errorf("%s: %s to %s: %v", what, x[0], x[1], got)
		}
	}
}

func (g *gateways) nothingInClear(when string) {
	g.t.Helper()
	if out := g.sh(netlab.WAN, "nft list table inet clear"); strings.Count(out, "packets 0 ") != 2 {
		g.t.Errorf("%s, in clear:\n%s", when, out)
	}
}

func connection(remote, gateway, iface model.ID, local ...model.ID) model.IPsec {
	return model.IPsec{Local: local, Remote: []model.ID{remote}, Gateway: gateway, Interface: iface, IKE: "ikev2", Policy: model.PolicyStrong, AutoRule: true}
}

func TestLabIPsec(t *testing.T) {
	g := newGateways(t)
	here, there := connection("plant", "gw1", "wan", "lan:network"), connection("office", "hq", "out1", "plant")
	there.Initiate = true
	g.put(g.here, "s1", here)
	g.put(g.there, "s1", there)
	g.apply()
	g.until("no key", time.Second, func(x, y SiteStatus) bool { return x.State == "missing" && y.State == "missing" })
	g.reach("no key", false)
	g.nothingInClear("no key")
	for _, err := range []error{g.a.ipsec.setKey("s1", labKey), g.b.setKey("s1", labKey)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	t.Log("up after", g.until("first time", 40*time.Second, up))
	g.reach("up", true)
	g.nothingInClear("up")
	if st := g.a.ipsec.status()[0]; st.Peer != netlab.WAN4 || st.Received == 0 || st.Sent == 0 || time.Since(st.Since) > time.Minute {
		t.Errorf("%+v", st)
	}
	if _, failed := netlab.Run(netlab.WAN, "", "sh", "-c", "ip addr add 10.77.0.1/32 dev lo; ping -n -c2 -W1 -I 10.77.0.1 "+netlab.LAN4); !failed {
		t.Error("a source outside of the remote networks was answered")
	}
	// a full transfer: segments that do not fit would hang it
	g.sh(netlab.WAN, `head -c 3000000 /dev/zero > /tmp/big; cd /tmp; (timeout 20 python3 -m http.server --bind 10.9.0.1 8099 >/dev/null 2>&1 &) ; sleep 1`)
	if n := g.sh(netlab.LAN, `python3 -c 'import urllib.request; print(len(urllib.request.urlopen("http://10.9.0.1:8099/big", timeout=10).read()))'`); strings.TrimSpace(n) != "3000000" {
		t.Errorf("transfer: %s", n)
	}

	// a second connection; a change of the first does not interrupt it
	second := connection("shop", "gw2", "wan", "lan:network")
	second.Initiate, second.LocalID = true, "hq-two"
	g.put(g.here, "s2", second)
	other := connection("office", "hq", "out2", "shop")
	d := g.there.Clone() // the same network by two ways is refused in one firewall: here the other end is two
	x := other
	x.RemoteID = "hq-two"
	x.Enabled, x.Slot = true, 2
	d.Objects = append(d.Objects, model.Object{ID: "s2", Kind: "ipsec_connection", Name: "s2", Data: &x})
	g.there = d
	g.apply()
	for _, err := range []error{g.a.ipsec.setKey("s2", labKey+"2"), g.b.setKey("s2", labKey+"2")} {
		if err != nil {
			t.Fatal(err)
		}
	}
	g.until("the second", 40*time.Second, func(SiteStatus, SiteStatus) bool {
		a := g.a.ipsec.status()
		return len(a) == 2 && a[1].State == "up"
	})
	since := g.a.ipsec.status()[1].Since
	ping := make(chan string, 1)
	go func() {
		out, _ := netlab.Run(netlab.LAN, "", "ping", "-n", "-q", "-i", "0.02", "-c", "250", "-W1", "10.8.0.1")
		ping <- out
	}()
	here.Policy = model.PolicyCompatible
	g.put(g.here, "s1", here)
	y := there
	y.Policy, y.Enabled, y.Slot = model.PolicyCompatible, true, 1
	g.there = g.there.Clone()
	g.there.Index()["s1"].Data = &y
	g.apply()
	if out := <-ping; !strings.Contains(out, " 0% packet loss") {
		t.Errorf("the other connection was interrupted: %s", out)
	}
	g.until("the first again", 40*time.Second, up)
	if now := g.a.ipsec.status()[1]; now.State != "up" || !now.Since.Equal(since) {
		t.Errorf("the second: %+v, since %v", now, since)
	}

	// the other end dies without a goodbye
	g.sh(netlab.WAN, `for p in $(pidof charon-systemd); do [ "$(readlink /proc/$p/ns/net)" = "$(readlink /proc/self/ns/net)" ] && kill -9 $p; done; true`)
	time.Sleep(time.Second)
	t.Log("back after", g.until("after a crash", 2*time.Minute, up))
	g.reach("after a crash", true)
	g.nothingInClear("after a crash")
	if err := g.a.ipsec.restart("s1"); err != nil {
		t.Fatal(err)
	}
	g.until("goes down", 10*time.Second, func(x, _ SiteStatus) bool { return x.State == "down" })
	g.until("restarted", 60*time.Second, up)

	// without the automatic rule only the rules decide
	here.AutoRule = false
	g.put(g.here, "s1", here)
	g.apply()
	g.until("no automatic rule", 60*time.Second, up)
	if !netlab.Pings(netlab.LAN, "10.9.0.1") || netlab.Pings(netlab.WAN, netlab.LAN4) {
		t.Error("the rules do not decide")
	}

	for _, id := range []model.ID{"s1", "s2"} {
		if err := g.here.Delete(id, g.here.Index()[id].Version); err != nil {
			t.Fatal(err)
		}
	}
	g.apply()
	if out := g.sh(netlab.FW, "ip -br link; nft list ruleset; ip xfrm state; ss -lun"); strings.Contains(out, "ga-s") || strings.Contains(out, "4500") || strings.Contains(out, "spi") {
		t.Errorf("something is left:\n%s", out)
	}
	g.nothingInClear("deleted")
}

// try changes both ends from a connection that works, and waits for a result.
func (g *gateways) try() func(what string, change func(here, there *model.IPsec), key string, want func(x, y SiteStatus) bool) {
	here, there := connection("plant", "gw1", "wan", "lan:network"), connection("office", "hq", "out1", "plant")
	there.Initiate = true
	return func(what string, change func(here, there *model.IPsec), key string, want func(x, y SiteStatus) bool) {
		t := g.t
		t.Helper()
		x, y := here, there
		change(&x, &y)
		g.put(g.here, "s1", x)
		g.put(g.there, "s1", y)
		g.apply()
		if err := g.a.ipsec.setKey("s1", labKey); err != nil {
			t.Fatal(err)
		}
		if err := g.b.setKey("s1", key); err != nil {
			t.Fatal(err)
		}
		g.b.mu.Lock() // the wait between two attempts is not what is tested
		for _, h := range g.b.have {
			h.next = time.Time{}
		}
		g.b.mu.Unlock()
		took := g.until(what, 60*time.Second, want)
		t.Logf("%s, %v: %+v, %+v", what, took.Round(100*time.Millisecond), g.a.ipsec.status(), g.b.status())
	}
}

// Each way in which two ends do not agree, and what the console says of it.
func TestLabIPsecFaults(t *testing.T) {
	g := newGateways(t)
	try := g.try()
	says := func(problem string) func(x, y SiteStatus) bool {
		return func(x, y SiteStatus) bool {
			return strings.Contains(x.Problem, problem) && strings.Contains(y.Problem, problem)
		}
	}
	try("another key", func(*model.IPsec, *model.IPsec) {}, labKey+"x", says("the authentication failed"))
	try("another cipher", func(x, _ *model.IPsec) { x.Policy = model.PolicyCompatible }, labKey, func(x, y SiteStatus) bool {
		return says("no cipher in common")(x, y) && strings.Contains(x.Offered, "AES_GCM_16_256")
	})
	try("other networks", func(_, y *model.IPsec) { y.Local = []model.ID{"shop"} }, labKey, func(x, y SiteStatus) bool {
		return says("same networks")(x, y)
	})
	try("IKEv1 with another key", func(x, y *model.IPsec) {
		x.IKE, y.IKE, x.Policy, y.Policy = "ikev1", "ikev1", model.PolicyCompatible, model.PolicyCompatible
	}, labKey+"x", func(x, y SiteStatus) bool {
		return strings.Contains(x.Problem, "the authentication failed") && y.State == "down"
	})
	g.reach("nothing agreed", false)
	g.nothingInClear("nothing agreed")
}

// The gateways that exist: old ones, without a fixed address, behind NAT, with their own parameters.
func TestLabIPsecKinds(t *testing.T) {
	g := newGateways(t)
	try := g.try()
	// the ports change on the way
	g.sh(netlab.WAN, `nft 'table ip way { chain c { type nat hook postrouting priority 100; oifname "eth0" udp sport 500 snat to 203.0.113.2:5500; oifname "eth0" udp sport 4500 snat to 203.0.113.2:5501; }; }'`)
	try("behind NAT", func(*model.IPsec, *model.IPsec) {}, labKey, up)
	g.reach("behind NAT", true)
	if out := g.sh(netlab.FW, "ip xfrm state"); !strings.Contains(out, "espinudp") {
		t.Errorf("not over UDP 4500:\n%s", out)
	}
	g.b.use(nil, render.Facts{})
	g.sh(netlab.WAN, "nft delete table ip way; conntrack -F 2>/dev/null; true")
	try("an identity", func(x, y *model.IPsec) { x.RemoteID, y.LocalID = "plant.example.com", "plant.example.com" }, labKey, up)
	try("no fixed address", func(x, y *model.IPsec) {
		x.Gateway, x.RemoteID, y.LocalID = "", "plant.example.com", "plant.example.com"
	}, labKey, up)
	old := func(policy string) func(x, y *model.IPsec) {
		return func(x, y *model.IPsec) { x.IKE, y.IKE, x.Policy, y.Policy = "ikev1", "ikev1", policy, policy }
	}
	try("IKEv1", old(model.PolicyCompatible), labKey, up)
	g.reach("IKEv1", true)
	try("IKEv1, legacy", old(model.PolicyLegacy), labKey, up)
	g.reach("legacy", true)
	try("both ends start", func(x, _ *model.IPsec) { x.Initiate = true }, labKey, up)
	time.Sleep(5 * time.Second)
	g.until("both ends start, later", time.Second, up)
	g.reach("both ends start", true)
	custom := model.Proposal{IKEEncryption: "chacha20poly1305", IKEIntegrity: "sha512", IKEGroup: "x25519", IKELifetime: 3600, ESPEncryption: "aes192", ESPIntegrity: "sha384", ESPLifetime: 1200}
	try("own parameters", func(x, y *model.IPsec) {
		x.Policy, y.Policy, x.Proposal, y.Proposal = "custom", "custom", custom, custom
	}, labKey, up)
	g.nothingInClear("at the end")
}

// Both ends prove who they are with certificates, and only the one that was registered is accepted.
func TestLabIPsecCertificates(t *testing.T) {
	for _, version := range []string{"ikev2", "ikev1"} {
		g := newGateways(t)
		here, there := connection("plant", "gw1", "wan", "lan:network"), connection("office", "hq", "out1", "plant")
		there.Initiate = true
		here.IKE, there.IKE, here.Auth, there.Auth = version, version, "certificate", "certificate"
		here.Policy, there.Policy = model.PolicyCompatible, model.PolicyCompatible
		g.put(g.here, "s1", here)
		g.put(g.there, "s1", there)
		g.apply()
		g.until("no certificate of the other end", 10*time.Second, func(x, y SiteStatus) bool {
			here.Certificate, there.Certificate = y.Certificate, x.Certificate
			return x.State == "missing" && y.State == "missing" && x.Certificate != "" && y.Certificate != ""
		})
		put := func() {
			g.there = g.there.Clone()
			g.put(g.here, "s1", here)
			g.put(g.there, "s1", there)
			g.apply()
		}
		put()
		t.Log(version, "up after", g.until("first time", 40*time.Second, up))
		g.reach("up", true)
		g.nothingInClear("up")

		// a user of the remote access VPN has a certificate of this firewall too
		ca, err := openAuthority(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		key, cert, _, err := ca.issue("account-1", clientYears, x509.ExtKeyUsageClientAuth)
		if err != nil {
			t.Fatal(err)
		}
		dir := filepath.Join(g.b.dir, "s1")
		if err := errors.Join(replace(filepath.Join(dir, "ipsec.key"), key, 0o600), replace(filepath.Join(dir, "ipsec.crt"), cert, 0o600)); err != nil {
			t.Fatal(err)
		}
		g.b.use(g.there.Clone(), render.Facts{})
		g.until("refused", 60*time.Second, func(x, y SiteStatus) bool { return x.State != "up" && y.State != "up" && x.Problem+y.Problem != "" })
		for range 30 {
			if x, y := g.a.ipsec.status()[0], g.b.status()[0]; x.State == "up" || y.State == "up" {
				t.Fatalf("%s: the certificate of a user was accepted: %+v %+v", version, x, y)
			}
			time.Sleep(100 * time.Millisecond)
		}
		x, y := g.a.ipsec.status()[0], g.b.status()[0]
		t.Logf("%s: %q, %q", version, x.Problem, y.Problem)
		g.reach("refused", false)
		g.nothingInClear("refused")
		g.b.use(nil, render.Facts{})
		g.a.Close()
	}
}
