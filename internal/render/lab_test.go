//go:build integration

package render

import (
	"fmt"
	"net/netip"
	"strings"
	"testing"

	"go-astaro/internal/model"
	"go-astaro/internal/netlab"
)

const (
	fwLAN4, fwLAN6 = "10.0.0.1", "fd00:1::1"
	fwWAN4, fwWAN6 = "203.0.113.1", "2001:db8:1::1"
	web4, web6     = "203.0.113.10", "2001:db8:1::10" // additional addresses of the firewall
)

type lab struct {
	*testing.T
	doc *model.Document
	n   int
}

// newLab is the firewall of netlab with nothing allowed; the console is open to the LAN only.
func newLab(t *testing.T) *lab {
	netlab.New(t)
	l := &lab{T: t, doc: model.NewDocument()}
	static := func(a string, g string) model.Addressing {
		x := model.Addressing{Mode: model.ModeStatic, Address: netip.MustParsePrefix(a)}
		if g != "" {
			x.Gateway = netip.MustParseAddr(g)
		}
		return x
	}
	l.add("lan", "interface", &model.Interface{Device: "lan0", Enabled: true, IPv4: static(fwLAN4+"/24", ""), IPv6: static(fwLAN6+"/64", "")})
	l.add("wan", "interface", &model.Interface{Device: "wan0", Enabled: true, IPv4: static(fwWAN4+"/24", netlab.WAN4), IPv6: static(fwWAN6+"/64", netlab.WAN6),
		Additional: []model.ExtraAddress{{ID: "web4", Name: "web4", Address: netip.MustParsePrefix(web4 + "/24")}, {ID: "web6", Name: "web6", Address: netip.MustParsePrefix(web6 + "/64")}}})
	l.host("lanhost", netlab.LAN4, netlab.LAN6)
	l.host("wanhost", netlab.WAN4, netlab.WAN6)
	l.add("p80", "service", &model.Service{Protocol: "tcp", Destination: model.Ports{From: 80, To: 80}})
	l.add("p81", "service", &model.Service{Protocol: "tcp", Destination: model.Ports{From: 81, To: 81}})
	l.settings("console").(*model.Console).Networks = []model.ID{"lan:network"}
	l.sh("ip addr add " + web4 + "/24 dev wan0; ip addr add " + web6 + "/64 dev wan0 nodad; ip route add default via " + netlab.WAN4 + "; ip -6 route add default via " + netlab.WAN6)
	for _, port := range []string{"80", "81"} {
		netlab.Listen(t, netlab.LAN, port)
		netlab.Listen(t, netlab.WAN, port)
	}
	for _, port := range []string{"80", "4444"} {
		netlab.Listen(t, netlab.FW, port)
	}
	return l
}

func (l *lab) sh(script string) {
	l.Helper()
	if out, failed := netlab.Run(netlab.FW, "", "sh", "-ec", script); failed {
		l.Fatal(out)
	}
}

func (l *lab) add(id model.ID, kind model.Kind, data any) {
	name := string(id)
	switch data.(type) {
	case *model.Rule, *model.NAT, *model.Masquerading:
		l.n++
		id, name = model.ID(fmt.Sprintf("x%d", l.n)), ""
	}
	l.doc.Objects = append(l.doc.Objects, model.Object{ID: id, Kind: kind, Name: name, Data: data})
}

func (l *lab) host(id model.ID, v4, v6 string) {
	h := &model.Host{}
	if v4 != "" {
		h.IPv4 = netip.MustParseAddr(v4)
	}
	if v6 != "" {
		h.IPv6 = netip.MustParseAddr(v6)
	}
	l.add(id, "host", h)
}

func (l *lab) settings(id model.ID) any { return l.doc.Index()[id].Data }

func (l *lab) rule(action string, from, service, to model.ID) *model.Rule {
	r := &model.Rule{Sources: []model.ID{from}, Services: []model.ID{service}, Destinations: []model.ID{to}, Action: action, Enabled: true}
	l.add("", "rule", r)
	return r
}

func (l *lab) nat(n model.NAT) *model.NAT {
	n.Enabled = true
	l.add("", "nat", &n)
	return &n
}

// clear removes the rules and translations.
func (l *lab) clear() {
	var keep []model.Object
	for _, o := range l.doc.Objects {
		if o.Kind != "rule" && o.Kind != "nat" && o.Kind != "masquerading" {
			keep = append(keep, o)
		}
	}
	l.doc.Objects = keep
}

func (l *lab) load() {
	l.Helper()
	if err := l.doc.Validate(); err != nil {
		l.Fatal(err)
	}
	text := Ruleset(l.doc, Facts{Counter: 7}, false)
	if out, failed := netlab.Run(netlab.FW, text, "nft", "-f", "-"); failed {
		l.Fatalf("%s\n%s", out, text)
	}
}

// see checks who answers a connection and which address it saw; "" is nobody.
func (l *lab) see(what, ns, addr, port, want string) {
	l.Helper()
	if got := netlab.Dial(l.T, ns, "", addr, port); got != want {
		out, _ := netlab.Run(netlab.FW, "", "nft", "list", "table", "inet", Table)
		l.Errorf("%s: %s to %s port %s: got %q, want %q\n%s", what, ns, addr, port, got, want, out)
	}
}

func TestLabRules(t *testing.T) {
	l := newLab(t)
	const lan, wan = netlab.LAN, netlab.WAN
	both := []struct{ lan, wan, fwLAN, fwWAN string }{{netlab.LAN4, netlab.WAN4, fwLAN4, fwWAN4}, {netlab.LAN6, netlab.WAN6, fwLAN6, fwWAN6}}

	l.load()
	for _, a := range both {
		l.see("no rule", lan, a.wan, "80", "")
		l.see("no rule", wan, a.lan, "80", "")
		l.see("no rule, to the firewall", lan, a.fwLAN, "80", "")
		l.see("console from its network", lan, a.fwLAN, "4444", "fw "+a.lan)
		l.see("console from outside", wan, a.fwWAN, "4444", "")
	}

	l.rule("allow", "lan:network", model.AnyService, model.Any)
	l.load()
	for _, a := range both {
		l.see("allow to Any", lan, a.wan, "80", "wan "+a.lan)
		l.see("the other way", wan, a.lan, "80", "")
		l.see("Any does not open the firewall", lan, a.fwLAN, "80", "")
	}
	l.clear()
	l.rule("allow", "lan:network", "p80", "wan:address")
	l.load()
	for _, a := range both {
		l.see("address of the firewall named", lan, a.fwWAN, "80", "fw "+a.lan)
		l.see("another address of the firewall", lan, a.fwLAN, "80", "")
	}
	l.clear()
	l.rule("allow", "lanhost", "p80", model.Internet)
	l.rule("allow", "wanhost", "p80", model.Internet) // the wrong way: nothing enters through wan0 to leave there
	l.load()
	for _, a := range both {
		l.see("Internet", lan, a.wan, "80", "wan "+a.lan)
		l.see("another port", lan, a.wan, "81", "")
		l.see("not the Internet", wan, a.lan, "80", "")
	}

	// combinations: exactly the eight
	l.clear()
	l.rule("allow", "lanhost", "p80", "wanhost").Services = []model.ID{"p80", "p81"}
	l.load()
	for _, a := range both {
		l.see("first service", lan, a.wan, "80", "wan "+a.lan)
		l.see("second service", lan, a.wan, "81", "wan "+a.lan)
	}

	// order, and what a drop covers
	l.clear()
	l.rule("drop", "lanhost", model.AnyService, model.Any)
	l.rule("allow", "lanhost", "p80", "wanhost")
	l.rule("allow", "lanhost", "p80", "lan:address")
	l.load()
	for _, a := range both {
		l.see("drop first", lan, a.wan, "80", "")
		l.see("drop to Any protects the firewall", lan, a.fwLAN, "80", "")
		l.see("the console is before every rule", lan, a.fwLAN, "4444", "fw "+a.lan)
	}
	l.clear()
	l.rule("allow", "lanhost", "p80", "wanhost")
	l.rule("drop", "lanhost", model.AnyService, model.Any)
	l.load()
	l.see("allow first", lan, netlab.WAN4, "80", "wan "+netlab.LAN4)

	l.clear()
	l.rule("reject", "lanhost", "p80", "wanhost").Log = true
	l.load()
	for _, a := range both {
		if !netlab.Refused(t, lan, a.wan, "80") {
			t.Errorf("reject: %s got no refusal", a.wan)
		}
		if netlab.Refused(t, lan, a.wan, "81") {
			t.Errorf("default: %s is not silent", a.wan)
		}
	}

	// only IPv4 is allowed
	l.clear()
	l.host("wanhost4", netlab.WAN4, "")
	l.rule("allow", model.Any, model.AnyService, "wanhost4")
	l.load()
	l.see("IPv4", lan, netlab.WAN4, "80", "wan "+netlab.LAN4)
	l.see("IPv6 without a rule", lan, netlab.WAN6, "80", "")

	// bound to an interface
	l.clear()
	l.add("bound", "host", &model.Host{IPv4: netip.MustParseAddr(netlab.LAN4), IPv6: netip.MustParseAddr(netlab.LAN6), Interface: "wan"})
	l.rule("allow", "bound", "p80", "wanhost")
	l.load()
	l.see("enters through another interface", lan, netlab.WAN4, "80", "")

	// a long list, with what touches and overlaps, becomes a set
	l.clear()
	g := &model.NetworkGroup{Members: []model.ID{"wanhost", "wan:network"}}
	for i := range 20 {
		id := model.ID(fmt.Sprintf("h%d", i))
		l.host(id, fmt.Sprintf("192.0.2.%d", i*2), fmt.Sprintf("2001:db8:9::%d", i*2))
		g.Members = append(g.Members, id)
	}
	l.add("many", "network_group", g)
	l.rule("allow", "lanhost", "p80", "many")
	l.rule("allow", "lanhost", "p81", "many")
	l.load()
	for _, a := range both {
		l.see("group", lan, a.wan, "81", "wan "+a.lan)
	}

}

func TestLabPackets(t *testing.T) {
	l := newLab(t)
	const lan, wan, fw = netlab.LAN, netlab.WAN, netlab.FW
	both := []struct{ lan, wan, fwLAN, fwWAN string }{{netlab.LAN4, netlab.WAN4, fwLAN4, fwWAN4}, {netlab.LAN6, netlab.WAN6, fwLAN6, fwWAN6}}

	l.rule("allow", "lanhost", "p80", "wanhost")
	l.load()
	icmp, advanced := l.settings("icmp").(*model.ICMP), l.settings("advanced").(*model.Advanced)
	ping := func(what, ns, addr string, want bool) {
		t.Helper()
		if got := netlab.Pings(ns, addr); got != want {
			t.Errorf("%s: ping from %s to %s: %v", what, ns, addr, got)
		}
	}
	for _, a := range both {
		ping("answered by default", wan, a.fwWAN, true)
		ping("not forwarded by default", lan, a.wan, false)
	}
	icmp.AnswerPing, icmp.ForwardPing = false, true
	l.load()
	for _, a := range both {
		ping("hidden", wan, a.fwWAN, false)
		ping("forwarded from inside", lan, a.wan, true)
		ping("not from outside", wan, a.lan, false)
		l.see("connections still work", lan, a.wan, "80", "wan "+a.lan)
	}

	// a packet with a LAN source that enters through the WAN
	if out, failed := netlab.Run(wan, "", "sh", "-ec", "ip addr add 10.0.0.77/32 dev lo; ip -6 addr add fd00:1::77/128 dev lo"); failed {
		t.Fatal(out)
	}
	drops := func() bool {
		out, _ := netlab.Run(fw, "", "nft", "list", "chain", "inet", Table, "c_raw")
		return !strings.Contains(out, "packets 0 ")
	}
	for _, on := range []bool{true, false} {
		advanced.AntiSpoofing = on
		l.load()
		if !on {
			continue
		}
		l.sh("nft insert rule inet " + Table + " c_raw fib saddr . iif oif 0 counter")
		netlab.Run(wan, "", "ping", "-c1", "-W1", "-I", "10.0.0.77", fwWAN4)
		if !drops() {
			t.Error("a spoofed packet did not meet the anti-spoofing rule")
		}
	}

	// the VPN port opens by itself, after the rules of the user
	l.clear()
	vpn := l.settings("vpn").(*model.VPN)
	vpn.Enabled, vpn.Protocol, vpn.Port, vpn.PublicHost = true, "tcp", 80, "vpn.example"
	l.load()
	l.see("VPN port", wan, fwWAN4, "80", "fw "+netlab.WAN4)
	l.rule("drop", "wanhost", model.AnyService, model.Any)
	l.load()
	l.see("VPN port for a blocked host", wan, fwWAN4, "80", "")
	l.clear()

	l.settings("system").(*model.System).IPv6 = false
	l.load()
	l.see("IPv6 off", lan, fwLAN6, "4444", "")
	l.see("IPv4 stays", lan, fwLAN4, "4444", "fw "+netlab.LAN4)
}

func TestLabNAT(t *testing.T) {
	l := newLab(t)
	const lan, wan = netlab.LAN, netlab.WAN
	both := []struct{ lan, wan, fwLAN, fwWAN, web string }{
		{netlab.LAN4, netlab.WAN4, fwLAN4, fwWAN4, web4}, {netlab.LAN6, netlab.WAN6, fwLAN6, fwWAN6, web6}}
	// both additional addresses in one definition: a rule for the two families
	l.add("web", "network_group", &model.NetworkGroup{Members: []model.ID{"wan:address:web4", "wan:address:web6"}})

	l.rule("allow", "lan:network", model.AnyService, model.Any)
	masq := &model.Masquerading{Network: "lan:network", Interface: "wan", IPv4: true, Enabled: true}
	l.add("", "masquerading", masq)
	l.load()
	l.see("masquerading", lan, netlab.WAN4, "80", "wan "+fwWAN4)
	l.see("IPv6 is not masqueraded unless chosen", lan, netlab.WAN6, "80", "wan "+netlab.LAN6)
	masq.IPv6, masq.Address = true, "wan:address:web4"
	l.load()
	l.see("chosen address", lan, netlab.WAN4, "80", "wan "+web4)
	l.see("the other family has its primary", lan, netlab.WAN6, "80", "wan "+fwWAN6)

	// an exception before what it excepts
	l.nat(model.NAT{Type: "none", Source: "lanhost", Service: "p80", Destination: model.Internet})
	l.nat(model.NAT{Type: "snat", Source: "lanhost", Service: model.AnyService, Destination: "wanhost", NewSource: "wan:address"})
	l.load()
	for _, a := range both {
		l.see("exception", lan, a.wan, "80", "wan "+a.lan)
		l.see("source rule", lan, a.wan, "81", "wan "+a.fwWAN)
	}

	// a published server, with and without its automatic rule
	l.clear()
	pub := l.nat(model.NAT{Type: "dnat", Source: model.Any, Service: "p80", Destination: "web", NewDestination: "lanhost", NewService: "p81"})
	l.load()
	for _, a := range both {
		l.see("no automatic rule", wan, a.web, "80", "")
	}
	pub.AutoRule, pub.Log = true, true
	l.load()
	for _, a := range both {
		l.see("published", wan, a.web, "80", "lan "+a.wan)
		l.see("another port", wan, a.web, "81", "")
		l.see("without the translation", wan, a.lan, "81", "")
	}
	// the rule of the user sees the translated destination
	pub.AutoRule = false
	l.rule("allow", model.Any, "p81", "lanhost")
	l.load()
	for _, a := range both {
		l.see("rule with the internal address", wan, a.web, "80", "lan "+a.wan)
	}

	// hairpin
	l.clear()
	full := l.nat(model.NAT{Type: "full", Source: "lan:network", Service: "p80", Destination: "web", NewDestination: "lanhost", NewSource: "lan:address", AutoRule: true})
	l.load()
	for _, a := range both {
		l.see("hairpin", lan, a.web, "80", "lan "+a.fwLAN)
	}
	// overlapping: only the first counts, with its own automatic rule
	full.Source = model.Any
	first := &model.NAT{Type: "dnat", Source: model.Any, Service: "p80", Destination: "web", NewDestination: "lanhost", Enabled: true}
	l.add("", "nat", first)
	if err := l.doc.Move(model.ID(fmt.Sprintf("x%d", l.n)), 0); err != nil {
		t.Fatal(err)
	}
	l.load()
	for _, a := range both {
		l.see("the first has no automatic rule", wan, a.web, "80", "")
	}
	first.AutoRule = true
	l.load()
	for _, a := range both {
		l.see("the source stays", wan, a.web, "80", "lan "+a.wan)
	}

	// 1:1, both directions: 10.0.0.2 <-> 198.51.100.2
	l.clear()
	pair := func(id model.ID, v4, v6 string) {
		l.add(id, "network", &model.Network{IPv4: netip.MustParsePrefix(v4), IPv6: netip.MustParsePrefix(v6)})
	}
	pair("inside", "10.0.0.0/28", "fd00:1::/64")
	pair("outside", "198.51.100.0/28", "2001:db8:2::/64")
	if out, failed := netlab.Run(wan, "", "sh", "-ec", "ip route add 198.51.100.0/28 via "+fwWAN4+"; ip -6 route add 2001:db8:2::/64 via "+fwWAN6); failed {
		t.Fatal(out)
	}
	l.nat(model.NAT{Type: "map_source", Source: "inside", Service: model.AnyService, Destination: "wanhost", MapTo: "outside", AutoRule: true})
	l.nat(model.NAT{Type: "map_destination", Source: "wanhost", Service: model.AnyService, Destination: "outside", MapTo: "inside", AutoRule: true})
	l.load()
	l.see("1:1 source", lan, netlab.WAN4, "80", "wan 198.51.100.2")
	l.see("1:1 source", lan, netlab.WAN6, "80", "wan 2001:db8:2::2")
	l.see("1:1 destination", wan, "198.51.100.2", "80", "lan "+netlab.WAN4)
	l.see("1:1 destination", wan, "2001:db8:2::2", "80", "lan "+netlab.WAN6)

	// every service to a host: the console stays
	l.clear()
	l.settings("console").(*model.Console).Networks = []model.ID{"lan:network", "wanhost"}
	l.nat(model.NAT{Type: "dnat", Source: model.Any, Service: model.AnyService, Destination: "wan:address", NewDestination: "lanhost", AutoRule: true})
	l.load()
	for _, a := range both {
		l.see("everything translated", wan, a.fwWAN, "80", "lan "+a.wan)
		l.see("but the console", wan, a.fwWAN, "4444", "fw "+a.wan)
	}
}
