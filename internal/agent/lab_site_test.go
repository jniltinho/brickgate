//go:build integration

package agent

import (
	"net/netip"
	"strings"
	"testing"
	"time"

	"go-astaro/internal/model"
	"go-astaro/internal/netlab"
	"go-astaro/internal/render"
)

// Two firewalls joined over the Internet side: this one has the server, and the host outside the client and a network.
func TestLabSite(t *testing.T) {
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
	d := networks(t)
	d.Objects = append(d.Objects, net("plant", "10.9.0.0/24", "fd00:9:9::/64"),
		model.Object{ID: "m1", Kind: "masquerading", Data: &model.Masquerading{Network: "lan:network", Interface: "wan", IPv4: true, IPv6: true, Enabled: true}},
		model.Object{ID: "r1", Kind: "rule", Data: &model.Rule{Sources: []model.ID{"lan:network"}, Services: []model.ID{model.AnyService}, Destinations: []model.ID{model.Any}, Action: "allow", Enabled: true}})
	put := func(d *model.Document, x model.Site) {
		t.Helper()
		if err := d.Put(model.Object{ID: "s1", Kind: "vpn_site", Name: "Plant", Data: &x}); err != nil {
			t.Fatal(err)
		}
	}
	server := model.Site{Role: model.SiteServer, Local: []model.ID{"lan:network"}, Remote: []model.ID{"plant"}, Enabled: true, Protocol: "udp", Port: 1195, PublicHost: "203.0.113.1", AutoRule: true}
	revision := uint64(0)
	apply := func(d *model.Document) {
		t.Helper()
		revision++
		st, err := a.Apply(revision, d)
		if err == nil && st.Waiting {
			_, err = a.Confirm(revision)
		}
		if err != nil {
			t.Fatal(err)
		}
	}

	// the other end
	other := document(t, "10.0.0.0/24")
	other.Objects = append(other.Objects, net("here", "10.9.0.0/24", "fd00:9:9::/64"), net("office", "10.0.0.0/24", "fd00:1::/64"))
	put(other, model.Site{Role: model.SiteClient, Local: []model.ID{"here"}, Remote: []model.ID{"office"}, Enabled: true})
	b := newSites(Linux{Prefix: []string{"nsenter", "--net=/run/netns/" + netlab.WAN}}, t.TempDir())
	b.use(other, render.Facts{})
	t.Cleanup(func() { b.use(nil, render.Facts{}) })
	sh(netlab.WAN, `ip tuntap add ga-o1 mode tun; ip link set ga-o1 up
		ip addr add 10.9.0.1/24 dev lo; ip addr add fd00:9:9::1/64 dev lo nodad
		ip route add 10.0.0.0/24 dev ga-o1 src 10.9.0.1; ip -6 route add fd00:1::/64 dev ga-o1 src fd00:9:9::1
		nft 'table inet clear { chain c { type filter hook prerouting priority -500; iifname "eth0" ip daddr 10.9.0.0/24 counter; iifname "eth0" ip6 daddr fd00:9:9::/64 counter; }; }'`)
	inClear := func(when string) {
		t.Helper()
		if out := sh(netlab.WAN, "nft list table inet clear"); strings.Count(out, "packets 0 ") != 2 {
			t.Errorf("%s, in clear:\n%s", when, out)
		}
	}
	up := func(what string) {
		t.Helper()
		for start := time.Now(); ; time.Sleep(100 * time.Millisecond) {
			x, y := a.sites.status(), b.status()
			if len(x) == 1 && x[0].State == "up" && y[0].State == "up" {
				if x[0].Peer != netlab.WAN4 {
					t.Errorf("%s: peer %q", what, x[0].Peer)
				}
				return
			}
			if time.Since(start) > 25*time.Second {
				t.Fatalf("%s: %+v, %+v", what, x, y)
			}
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

	put(d, server)
	apply(d)
	reach("no file yet", false)
	inClear("no file yet")
	file, err := a.sites.issue("s1")
	if err != nil {
		t.Fatal(err)
	}
	if err := b.install("s1", file); err != nil {
		t.Fatal(err)
	}
	up("first time")
	reach("up", true)
	inClear("up")

	// a source that is not behind the other end
	if _, failed := netlab.Run(netlab.WAN, "", "sh", "-c", "ip addr add 10.77.0.1/32 dev lo; ping -n -c2 -W1 -I 10.77.0.1 "+netlab.LAN4); !failed {
		t.Error("a source outside of the remote networks was answered")
	}
	// the other firewall goes away, and comes back
	b.use(nil, render.Facts{})
	reach("the other end is gone", false)
	inClear("the other end is gone")
	b.use(other, render.Facts{})
	up("again")
	start := time.Now() // this end only sees that the session is another one when the keys change
	for time.Since(start) < 5*time.Second && !netlab.Pings(netlab.LAN, "10.9.0.1") {
	}
	t.Log("traffic again after", time.Since(start))
	reach("again", true)

	// the old file is worth nothing after a new one
	if _, err = a.sites.issue("s1"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(8 * time.Second)
	if st := a.sites.status(); st[0].State == "up" {
		t.Error("the replaced file still connects")
	}
	// without the automatic rule only the rules decide, over TCP too
	d = d.Clone()
	server.AutoRule, server.Protocol = false, "tcp"
	d.Index()["s1"].Data = &model.Site{Role: server.Role, Slot: 1, Local: server.Local, Remote: server.Remote, Enabled: true, Protocol: "tcp", Port: 1195, PublicHost: server.PublicHost}
	apply(d)
	if file, err = a.sites.issue("s1"); err != nil {
		t.Fatal(err)
	}
	if err := b.install("s1", file); err != nil {
		t.Fatal(err)
	}
	up("over TCP")
	if !netlab.Pings(netlab.LAN, "10.9.0.1") || netlab.Pings(netlab.WAN, netlab.LAN4) {
		t.Error("the rules do not decide")
	}
	inClear("at the end")

	// deleted: no device, no port
	d = d.Clone()
	if err := d.Delete("s1", d.Index()["s1"].Version); err != nil {
		t.Fatal(err)
	}
	apply(d)
	if out := sh(netlab.FW, "ip -br link; nft list ruleset"); strings.Contains(out, "ga-o1") || strings.Contains(out, "1195") {
		t.Error("the tunnel is still there")
	}
}
