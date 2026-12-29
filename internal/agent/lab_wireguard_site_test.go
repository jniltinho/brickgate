//go:build integration

package agent

import (
	"net/netip"
	"os"
	"strings"
	"testing"
	"time"

	"brickgate/internal/model"
	"brickgate/internal/netlab"
	"brickgate/internal/render"
)

// Two firewalls joined by WireGuard over the Internet side: this one waits, and the host outside connects.
func TestLabWireGuardSite(t *testing.T) {
	// the test must not load a module into the kernel of whoever runs it
	if _, err := os.Stat("/sys/module/wireguard"); err != nil {
		t.Skip("the module wireguard is not loaded: modprobe wireguard, on a machine for tests")
	}
	netlab.New(t)
	a, err := New(Linux{Prefix: netlab.Networkd(t)}, t.TempDir(), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	sh := func(ns, script string) string {
		t.Helper()
		out, failed := netlab.Run(ns, "", "sh", "-ec", script)
		if failed {
			t.Fatalf("%s: %s", script, out)
		}
		return out
	}
	net := func(id model.ID, v4, v6 string) model.Object {
		return model.Object{ID: id, Kind: "network", Name: string(id), Data: &model.Network{IPv4: netip.MustParsePrefix(v4), IPv6: netip.MustParsePrefix(v6)}}
	}
	put := func(d *model.Document, x model.WireGuardSite) {
		t.Helper()
		o := model.Object{ID: "w1", Kind: "wireguard_site", Name: "Plant", Data: &x}
		if err := d.Put(o); err != nil {
			t.Fatal(err)
		}
	}
	revision := uint64(0)
	apply := func(d *model.Document) {
		t.Helper()
		revision++
		st, err := a.Apply(revision, d.Clone())
		if err == nil && st.Waiting {
			_, err = a.Confirm(revision)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	d := networks(t)
	d.Objects = append(d.Objects, net("plant", "10.9.0.0/24", "fd00:9:9::/64"),
		model.Object{ID: "m1", Kind: "masquerading", Data: &model.Masquerading{Network: "lan:network", Interface: "wan", IPv4: true, IPv6: true, Enabled: true}},
		model.Object{ID: "r1", Kind: "rule", Data: &model.Rule{Sources: []model.ID{"lan:network"}, Services: []model.ID{model.AnyService}, Destinations: []model.ID{model.Any}, Action: "allow", Enabled: true}})
	here := model.WireGuardSite{Local: []model.ID{"lan:network"}, Remote: []model.ID{"plant"}, Address: "wan:address", Port: 51821, AutoRule: true, Enabled: true}
	put(d, here)
	apply(d)

	// the other end; its console was given a name for this firewall
	other := document(t, "10.0.0.0/24")
	other.Objects = append(other.Objects, net("here", "10.9.0.0/24", "fd00:9:9::/64"), net("office", "10.0.0.0/24", "fd00:1::/64"),
		model.Object{ID: "gw", Kind: "dns_host", Name: "Gateway", Data: &model.DNSHost{Hostname: "fw.example.com"}})
	there := model.WireGuardSite{Local: []model.ID{"here"}, Remote: []model.ID{"office"}, Gateway: "gw", GatewayPort: 51821, Enabled: true}
	put(other, there)
	name := newNames(t.TempDir())
	b := newWGSites(Linux{Prefix: []string{"nsenter", "--net=/run/netns/" + netlab.WAN}}, t.TempDir(), name)
	names := func(v string) { name.known["fw.example.com"] = Name{Addresses: []netip.Addr{netip.MustParseAddr(v)}} }
	names("203.0.113.1")
	b.use(other, render.Facts{})
	t.Cleanup(func() { b.use(nil, render.Facts{}) })
	routes := `ip route replace 10.0.0.0/24 dev ga-w1 src 10.9.0.1; ip -6 route replace fd00:1::/64 dev ga-w1 src fd00:9:9::1`
	sh(netlab.WAN, `ip addr add 10.9.0.1/24 dev lo; ip addr add fd00:9:9::1/64 dev lo nodad
		nft 'table inet clear { chain c { type filter hook prerouting priority -500; iifname "eth0" ip daddr 10.9.0.0/24 counter; iifname "eth0" ip6 daddr fd00:9:9::/64 counter; }; }'`)
	inClear := func(when string) {
		t.Helper()
		if out := sh(netlab.WAN, "nft list table inet clear"); strings.Count(out, "packets 0 ") != 2 {
			t.Errorf("%s, in clear:\n%s", when, out)
		}
	}
	reach := func(what string, want bool) {
		t.Helper()
		for _, x := range [][2]string{{netlab.LAN, "10.9.0.1"}, {netlab.LAN, "fd00:9:9::1"}, {netlab.WAN, netlab.LAN4}, {netlab.WAN, netlab.LAN6}} {
			if got := netlab.Pings(x[0], x[1]); got != want {
				t.Errorf("%s: %s to %s: %v", what, x[0], x[1], got)
			}
		}
	}
	up := func(what string) {
		t.Helper()
		start := time.Now()
		for ; ; time.Sleep(200 * time.Millisecond) {
			a.wgSites.again()
			b.again()
			if a.wgSites.status()[0].State == "up" && b.status()[0].State == "up" && netlab.Pings(netlab.LAN, "10.9.0.1") {
				t.Log(what, "after", time.Since(start).Round(100*time.Millisecond), a.wgSites.status()[0].Peer)
				return
			}
			if time.Since(start) > 45*time.Second {
				t.Fatalf("%s: %+v, %+v\n%s", what, a.wgSites.status(), b.status(), sh(netlab.WAN, "wg show; ip route"))
			}
		}
	}
	x, y := a.wgSites.status()[0], b.status()[0]
	if x.State != "missing" || y.State != "missing" || x.PublicKey == "" || y.PublicKey == "" {
		t.Fatalf("%+v %+v", x, y)
	}
	reach("no key yet", false)
	inClear("no key yet")

	// one has the key of the other, which is not enough
	there.Key = x.PublicKey
	put(other, there)
	b.use(other, render.Facts{})
	sh(netlab.WAN, routes)
	here.Key = testKey(9)
	put(d, here)
	apply(d)
	time.Sleep(3 * time.Second)
	if st := a.wgSites.status()[0]; st.State != "down" || !strings.Contains(st.Problem, "nothing was heard") {
		t.Errorf("another key: %+v", st)
	}
	reach("another key", false)
	inClear("another key")

	here.Key = y.PublicKey
	put(d, here)
	apply(d)
	up("first time")
	reach("up", true)
	inClear("up")
	if out := sh(netlab.LAN, "ping -n -c1 -W2 -M do -s 1372 10.9.0.1"); !strings.Contains(out, "1 received") {
		t.Error("a packet of the full size does not pass", out)
	}
	if _, failed := netlab.Run(netlab.WAN, "", "sh", "-c", "ip addr add 10.77.0.1/32 dev lo; ping -n -c2 -W1 -I 10.77.0.1 "+netlab.LAN4); !failed {
		t.Error("a source outside of the remote networks was answered")
	}
	if out := sh(netlab.FW, "nft list ruleset"); !strings.Contains(out, "ip daddr 203.0.113.1 udp dport 51821 accept") || strings.Count(out, "dport 51821") != 2 {
		t.Error("the port is not open on its address alone", out)
	}

	// a change of the network reads the files again: the key and the session stay
	extra := d.Clone()
	extra.Objects = append(extra.Objects, net("spare", "10.88.0.0/24", "fd00:88::/64"),
		model.Object{ID: "rt", Kind: "route", Data: &model.Route{Type: "blackhole", Network: "spare", Enabled: true}})
	apply(extra)
	reach("right after a reload of the network", true)
	apply(d)

	// the branch gets another address: it is known by its key
	sh(netlab.WAN, `ip addr add 203.0.113.9/24 dev eth0; ip addr del 203.0.113.2/24 dev eth0; ip route replace default via 203.0.113.1`)
	sh(netlab.WAN, routes)
	up("with another address")
	if p := a.wgSites.status()[0].Peer; !strings.HasPrefix(p, "203.0.113.9:") {
		t.Errorf("heard from %s", p)
	}
	// the firewall is found under the new address of its name
	names("2001:db8:1::1")
	b.again()
	if out := sh(netlab.WAN, "wg show ga-w1 endpoints"); !strings.Contains(out, "[2001:db8:1::1]:51821") {
		t.Error("the new address of the name is not used", out)
	}
	names("203.0.113.1")
	b.again()

	// the other firewall goes away, and comes back
	b.use(nil, render.Facts{})
	reach("the other end is gone", false)
	inClear("the other end is gone")
	b.use(other, render.Facts{})
	sh(netlab.WAN, routes)
	up("again")
	// this one starts again: a device is made, and networkd gives it the routes
	if err := a.wgSites.restart("w1"); err != nil {
		t.Fatal(err)
	}
	up("after a restart of the tunnel")
	reach("after a restart", true)

	// without the automatic rule only the rules decide
	here.AutoRule = false
	put(d, here)
	apply(d)
	up("without the automatic rule")
	if !netlab.Pings(netlab.LAN, "10.9.0.1") || netlab.Pings(netlab.WAN, netlab.LAN4) {
		t.Error("the rules do not decide")
	}
	inClear("at the end")

	// turned off under an open connection that only the automatic rule let in: it ends, and does not go on in clear
	here.AutoRule = true
	put(d, here)
	d.Index()["r1"].Data.(*model.Rule).Enabled = false
	apply(d)
	up("with the automatic rule alone")
	sh(netlab.FW, "ip route replace default via 203.0.113.9") // so that there is a way in clear
	open := make(chan string, 1)
	go func() {
		out, _ := netlab.Run(netlab.LAN, "", "ping", "-n", "-i", "0.02", "-w", "8", "10.9.0.1")
		open <- out
	}()
	time.Sleep(time.Second)
	here.Enabled = false
	put(d, here)
	apply(d)
	if out := <-open; !strings.Contains(out, "bytes from") {
		t.Error("the connection was never open", out)
	}
	if out := sh(netlab.FW, "ip route get 10.9.0.1"); !strings.Contains(out, "dev wan0") {
		t.Error("there is no way in clear, so this shows nothing", out)
	}
	inClear("turned off")

	// with a rule that lets everything out, a transfer that the kernel took for a new connection would leave in clear
	d.Index()["r1"].Data.(*model.Rule).Enabled = true
	here.Enabled = true
	put(d, here)
	apply(d)
	up("with a rule for everything")
	sh(netlab.WAN, `nft 'table inet transfer { chain c { type filter hook prerouting priority -500; iifname "eth0" ip daddr 10.9.0.0/24 tcp dport 7070 counter; }; }'`)
	netlab.Start(t, netlab.WAN, "python3", "-c", "import socket\ns = socket.create_server(('10.9.0.1', 7070)); c = s.accept()[0]\nwhile c.recv(65536): pass")
	time.Sleep(500 * time.Millisecond)
	netlab.Start(t, netlab.LAN, "python3", "-c", "import socket, time\nc = socket.create_connection(('10.9.0.1', 7070))\nwhile True: c.send(b'x' * 1000); time.sleep(.02)")
	time.Sleep(500 * time.Millisecond)
	if out := sh(netlab.FW, "conntrack -L -p tcp --dport 7070 2>/dev/null"); !strings.Contains(out, "ESTABLISHED") {
		t.Error("the transfer is not open", out)
	}
	here.Enabled = false
	put(d, here)
	apply(d)
	time.Sleep(3 * time.Second)
	if out := sh(netlab.WAN, "nft list table inet transfer"); !strings.Contains(out, "packets 0 ") {
		t.Error("the open transfer goes on in clear", out)
	}
	if out := sh(netlab.FW, "nft list table inet brickgate_ended"); !strings.Contains(out, "10.9.0.0/24") || !strings.Contains(out, "fd00:9:9::/64") || strings.Count(out, "packets 0 ") != 3 {
		t.Error("it was not the guard that stopped it", out)
	}

	d = d.Clone()
	if err := d.Delete("w1", d.Index()["w1"].Version); err != nil {
		t.Fatal(err)
	}
	apply(d)
	if out := sh(netlab.FW, "ip -br link; nft list ruleset"); strings.Contains(out, "ga-w1") || strings.Contains(out, "51821") {
		t.Error("the tunnel is still there")
	}
}
