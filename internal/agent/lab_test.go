//go:build integration

package agent

import (
	"io"
	"net"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"brickgate/internal/model"
	"brickgate/internal/netlab"
)

// The agent on a real kernel: what an undone change let in ends with it, and nothing else does.
func TestLabAgent(t *testing.T) {
	netlab.New(t)
	sys := Linux{Prefix: netlab.Networkd(t)}
	dir := t.TempDir()
	a, err := New(sys, dir, 1500*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	base := networks(t)
	allow := func(d *model.Document, id, service model.ID) *model.Document {
		d = d.Clone()
		d.Objects = append(d.Objects, model.Object{ID: id, Kind: "rule", Data: &model.Rule{
			Sources: []model.ID{"lan:network"}, Services: []model.ID{service}, Destinations: []model.ID{model.Any}, Action: "allow", Enabled: true}})
		return d
	}
	apply := func(revision uint64, d *model.Document, waiting bool) {
		t.Helper()
		if st, err := a.Apply(revision, d); err != nil || st.Waiting != waiting {
			t.Fatalf("revision %d: %+v, %v", revision, st, err)
		}
	}
	// open makes a connection that stays, and returns whether it still carries data
	open := func(server net.Listener, addr string) func() bool {
		t.Helper()
		near := netlab.Conn(t, netlab.LAN, func() (net.Conn, error) { return net.DialTimeout("tcp", addr, 2*time.Second) })
		far, err := server.Accept()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { far.Close() })
		return func() bool {
			_ = far.SetReadDeadline(time.Now().Add(400 * time.Millisecond))
			_, _ = near.Write([]byte("x"))
			_, err := io.ReadFull(far, make([]byte, 1))
			return err == nil
		}
	}
	web, other := netlab.Listener(t, netlab.WAN, ":80"), netlab.Listener(t, netlab.WAN, ":81")

	first := allow(base, "r1", "svc:http")
	apply(1, first, false)
	old := open(web, netlab.WAN4+":80")

	// a risky change that also opens another port
	risky := allow(first, "r2", "p81")
	risky.Index()["admins"].Data.(*model.Network).IPv4 = netip.MustParsePrefix("10.0.0.0/25")
	for _, addr := range []string{netlab.WAN4, netlab.WAN6} {
		apply(2, risky, true)
		new := open(other, net.JoinHostPort(addr, "81"))
		if !new() || !old() {
			t.Fatal("both connections work while the change waits")
		}
		time.Sleep(1700 * time.Millisecond)
		if st := a.Status(); st.Revision != 1 || st.Waiting {
			t.Fatalf("not confirmed: %+v", st)
		}
		if new() {
			t.Error("a connection outlived the change that let it in")
		}
		if !old() {
			t.Error("an older connection ended with the undone change")
		}
	}
	if netlab.Reaches(t, netlab.LAN, netlab.WAN4, "81") {
		t.Error("the undone rule still opens its port")
	}

	apply(3, risky, true)
	if _, err := a.Confirm(3); err != nil {
		t.Fatal(err)
	}
	kept := open(other, netlab.WAN4+":81")
	time.Sleep(1700 * time.Millisecond)
	if st := a.Status(); st.Revision != 3 || !kept() {
		t.Errorf("confirmed: %+v", st)
	}

	// the ruleset does not need the agent, and a new agent finds it
	b, err := New(sys, dir, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if st := b.Status(); st.Revision != 3 || !kept() || !old() {
		t.Errorf("after a restart: %+v", st)
	}
}

// networks is a firewall with the two interfaces of the lab.
func networks(t *testing.T) *model.Document {
	static := func(a string) model.Addressing {
		return model.Addressing{Mode: model.ModeStatic, Address: netip.MustParsePrefix(a)}
	}
	base := document(t, "10.0.0.0/24")
	base.Objects = append(base.Objects,
		model.Object{ID: "lan", Kind: "interface", Name: "LAN", Data: &model.Interface{Device: "lan0", Enabled: true, IPv4: static("10.0.0.1/24"), IPv6: static("fd00:1::1/64")}},
		model.Object{ID: "wan", Kind: "interface", Name: "WAN", Data: &model.Interface{Device: "wan0", Enabled: true, IPv4: static("203.0.113.1/24"), IPv6: static("2001:db8:1::1/64")}},
		model.Object{ID: "p81", Kind: "service", Name: "81", Data: &model.Service{Protocol: "tcp", Destination: model.Ports{From: 81, To: 81}}})
	return base
}

func TestLabNetwork(t *testing.T) {
	netlab.New(t)
	sys := Linux{Prefix: netlab.Networkd(t)}
	a, err := New(sys, t.TempDir(), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	sh := func(ns, script string) string {
		t.Helper()
		out, failed := netlab.Run(ns, "", "sh", "-ec", script)
		if failed {
			t.Fatalf("%s: %s", script, out)
		}
		return strings.TrimSpace(out)
	}
	revision := uint64(0)
	apply := func(d *model.Document) {
		t.Helper()
		revision++
		st, err := a.Apply(revision, d)
		if err != nil {
			t.Fatalf("revision %d: %v", revision, err)
		}
		if st.Waiting != (revision > 1) {
			t.Fatalf("revision %d: %+v", revision, st)
		}
	}
	keep := func() {
		t.Helper()
		if _, err := a.Confirm(revision); err != nil {
			t.Fatal(err)
		}
	}
	link := func(name string) Link {
		t.Helper()
		links, err := sys.Links()
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range links {
			if l.Name == name {
				return l
			}
		}
		return Link{}
	}
	get := func(d *model.Document, id model.ID) *model.Interface { return d.Index()[id].Data.(*model.Interface) }
	eventually := func(what string, ok func() bool) {
		t.Helper()
		for start := time.Now(); !ok(); time.Sleep(200 * time.Millisecond) {
			if time.Since(start) > 15*time.Second {
				t.Fatalf("it never happened: %s", what)
			}
			if err := a.Refresh(); err != nil {
				t.Fatal(err)
			}
		}
	}

	base := networks(t)
	base.Index()["icmp"].Data.(*model.ICMP).AnswerPing = true
	sh(netlab.FW, "ip -6 address flush dev lan0 scope link")
	apply(base)
	if sh(netlab.FW, "ip -6 -o address show dev lan0 scope link") == "" {
		t.Error("lan0 stays without a link-local address: it forwards no IPv6")
	}

	// a VLAN, with what a rule does not allow being sent all the time
	sh(netlab.LAN, `for tag in 10 20; do ip link add link eth0 name v$tag type vlan id $tag; ip addr add 10.0.$tag.2/24 dev v$tag; ip link set v$tag up; done`)
	netlab.Listen(t, netlab.WAN, "80")
	stop, passed := make(chan struct{}), make(chan bool)
	go func() {
		got := false
		for {
			select {
			case <-stop:
				passed <- got
				return
			default:
				out, failed := netlab.Run(netlab.LAN, "", "ping", "-n", "-c1", "-W1", netlab.WAN4)
				got = got || !failed && out != ""
			}
		}
	}()
	vlan := base.Clone()
	vlan.Objects = append(vlan.Objects, model.Object{ID: "v", Kind: "interface", Name: "V", Data: &model.Interface{Device: "lan0", VLAN: 10, Enabled: true,
		IPv4: model.Addressing{Mode: model.ModeStatic, Address: netip.MustParsePrefix("10.0.10.1/24")}}})
	apply(vlan)
	keep()
	if l := link("lan0.10"); l.Tag != 10 || l.Card != "lan0" || !l.Up {
		t.Errorf("%+v", l)
	}
	eventually("ping over the VLAN", func() bool { return netlab.Pings(netlab.LAN, "10.0.10.1") })

	// another tag, taken back
	other := vlan.Clone()
	get(other, "v").VLAN = 20
	get(other, "v").IPv4.Address = netip.MustParsePrefix("10.0.20.1/24")
	apply(other)
	if link("lan0.20").Tag != 20 || link("lan0.10").Name != "" {
		t.Error("the device has the old tag")
	}
	eventually("ping over the new tag", func() bool { return netlab.Pings(netlab.LAN, "10.0.20.1") })
	if _, err := a.Undo(revision); err != nil {
		t.Fatal(err)
	}
	if link("lan0.10").Tag != 10 || link("lan0.20").Name != "" {
		t.Error("the undo did not bring the old tag back")
	}
	eventually("ping over the old tag", func() bool { return netlab.Pings(netlab.LAN, "10.0.10.1") })

	// the VLAN on another card, and then none
	other = vlan.Clone()
	get(other, "v").Device = "wan0"
	apply(other)
	keep()
	if link("wan0.10").Card != "wan0" || link("lan0.10").Name != "" {
		t.Error("the device did not move to the other card")
	}

	// routes
	routes := base.Clone()
	routes.Objects = append(routes.Objects,
		model.Object{ID: "behind", Kind: "network", Name: "Behind", Data: &model.Network{IPv4: netip.MustParsePrefix("10.20.0.0/16")}},
		model.Object{ID: "bad", Kind: "network", Name: "Bad", Data: &model.Network{IPv4: netip.MustParsePrefix("10.30.0.0/16")}},
		model.Object{ID: "router", Kind: "host", Name: "Router", Data: &model.Host{IPv4: netip.MustParseAddr(netlab.LAN4)}},
		model.Object{ID: "t1", Kind: "route", Data: &model.Route{Type: "gateway", Network: "behind", Gateway: "router", Enabled: true}},
		model.Object{ID: "t2", Kind: "route", Data: &model.Route{Type: "blackhole", Network: "bad", Enabled: true}})
	apply(routes)
	keep()
	if link("wan0.10").Name != "" || !link("wan0").Up {
		t.Error("a deleted VLAN takes its device with it, and not the card")
	}
	eventually("both routes", func() bool {
		out := sh(netlab.FW, "ip route")
		return strings.Contains(out, "10.20.0.0/16 via 10.0.0.2 dev lan0") && strings.Contains(out, "blackhole 10.30.0.0/16")
	})
	close(stop)
	if <-passed {
		t.Error("something crossed the firewall while its network changed")
	}

	// a card that nothing uses any more is off
	without := base.Clone()
	without.Objects = slices.DeleteFunc(without.Objects, func(o model.Object) bool { return o.ID == "wan" })
	apply(without)
	if link("wan0").Up {
		t.Error("the unused card is still on")
	}
	if _, err := a.Undo(revision); err != nil {
		t.Fatal(err)
	}

	// DHCP: what the other side gives reaches the rules, and its name servers do not reach the firewall
	sh(netlab.WAN, "ip addr add 198.51.100.1/24 dev eth0")
	netlab.Start(t, netlab.WAN, "dnsmasq", "--no-daemon", "--port=0", "--conf-file=/dev/null", "--dhcp-leasefile=/tmp/leases", "--dhcp-range=198.51.100.50,198.51.100.59,1h")
	dynamic := base.Clone()
	get(dynamic, "wan").IPv4 = model.Addressing{Mode: model.ModeDHCP, DefaultRoute: true}
	dynamic.Objects = append(dynamic.Objects, model.Object{ID: "m", Kind: "masquerading", Data: &model.Masquerading{Network: "lan:network", Interface: "wan", IPv4: true, Enabled: true}},
		model.Object{ID: "r", Kind: "rule", Data: &model.Rule{Sources: []model.ID{"lan:network"}, Services: []model.ID{"svc:http"}, Destinations: []model.ID{"wan:network"}, Action: "allow", Enabled: true}})
	apply(dynamic)
	keep()
	eventually("a connection to the network that DHCP gave", func() bool {
		return netlab.Reaches(t, netlab.LAN, "198.51.100.1", "80") && strings.HasPrefix(netlab.Dial(t, netlab.LAN, "", "198.51.100.1", "80"), "wan 198.51.100.5")
	})
	if l := link("wan0"); len(l.Gateways) != 1 || l.Gateways[0].String() != "198.51.100.1" {
		t.Errorf("the gateway that was received: %+v", l)
	}

	// a card that is added is listed and left off
	sh(netlab.FW, "ip link add new0 type veth peer name new1")
	if err := a.Refresh(); err != nil {
		t.Fatal(err)
	}
	if l := link("new0"); l.MAC == "" || l.Up || len(l.Addresses) != 0 {
		t.Errorf("a new card: %+v", l)
	}

	// a cable that is pulled does not take the address
	sh(netlab.LAN, "ip link set eth0 down")
	if l := link("lan0"); !l.Up || l.Carrier {
		t.Errorf("without a cable: %+v", l)
	}
	eventually("the address stays without a cable", func() bool {
		return slices.Contains(link("lan0").Addresses, netip.MustParsePrefix("10.0.0.1/24"))
	})
	sh(netlab.LAN, "ip link set eth0 up")
}

func TestLabIPv6(t *testing.T) {
	netlab.New(t)
	sys := Linux{Prefix: netlab.Networkd(t)}
	a, err := New(sys, t.TempDir(), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	d := networks(t)
	lan := d.Index()["lan"].Data.(*model.Interface)
	lan.Advertise, lan.AdvertiseDNS = true, []netip.Addr{netip.MustParseAddr("fd00:1::53")}
	d.Index()["icmp"].Data.(*model.ICMP).AnswerPing = true
	d.Objects = append(d.Objects, model.Object{ID: "r", Kind: "rule", Data: &model.Rule{Sources: []model.ID{"lan:network"}, Services: []model.ID{"svc:http"}, Destinations: []model.ID{model.Any}, Action: "allow", Enabled: true}})
	// a client without addresses, which listens
	client := func(script string) string {
		out, _ := netlab.Run(netlab.LAN, "", "sh", "-c", script)
		return out
	}
	client(`ip -6 addr flush dev eth0; ip -6 route flush default; echo 0 >/proc/sys/net/ipv6/conf/eth0/addr_gen_mode; echo 1 >/proc/sys/net/ipv6/conf/eth0/accept_ra; ip link set eth0 down; ip link set eth0 up; ip route replace default via 10.0.0.1`)
	netlab.Listen(t, netlab.WAN, "80")
	if _, err := a.Apply(1, d); err != nil {
		t.Fatal(err)
	}
	wait := func(what string, ok func() bool) {
		t.Helper()
		for start := time.Now(); !ok(); time.Sleep(200 * time.Millisecond) {
			if time.Since(start) > 15*time.Second {
				t.Fatalf("it never happened: %s\n%s", what, client("ip -6 addr; ip -6 route"))
			}
		}
	}
	routed := func() bool { return strings.Contains(client("ip -6 route show default"), "via fe80:") }
	wait("the client configures itself", func() bool { return routed() && strings.Contains(client("ip -6 addr show dev eth0"), "fd00:1::") })
	wait("the client reaches the other side", func() bool { return netlab.Reaches(t, netlab.LAN, netlab.WAN6, "80") })

	// a host of the LAN that says it is a router
	before, _ := netlab.Run(netlab.FW, "", "ip", "-6", "route")
	client("ip addr add fd00:bad::1/64 dev eth0 nodad")
	netlab.Start(t, netlab.LAN, "dnsmasq", "--no-daemon", "--port=0", "--conf-file=/dev/null", "--enable-ra", "--dhcp-range=fd00:bad::,ra-only", "--ra-param=eth0,4,1800")
	time.Sleep(5 * time.Second) // it speaks at the start and then every 4 seconds
	after, _ := netlab.Run(netlab.FW, "", "ip", "-6", "route")
	addresses, _ := netlab.Run(netlab.FW, "", "ip", "-6", "addr")
	if before != after || strings.Contains(addresses, "fd00:bad") {
		t.Errorf("a rogue advertisement changed the firewall:\n%s\n%s", before, after)
	}

	// off: nothing crosses, and nothing is advertised
	off := d.Clone()
	off.Index()["system"].Data.(*model.System).IPv6 = false
	off.Index()["lan"].Data.(*model.Interface).Advertise = false
	if _, err := a.Apply(2, off); err != nil {
		t.Fatal(err)
	}
	if netlab.Pings(netlab.LAN, "fd00:1::1") || netlab.Reaches(t, netlab.LAN, netlab.WAN6, "80") {
		t.Error("IPv6 is off and still answers")
	}
	if !netlab.Reaches(t, netlab.LAN, netlab.WAN4, "80") {
		t.Error("IPv4 does not depend on it")
	}
}
