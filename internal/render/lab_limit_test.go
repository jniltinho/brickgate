//go:build integration

package render

import (
	"net"
	"net/netip"
	"strings"
	"testing"
	"time"

	"brickgate/internal/model"
	"brickgate/internal/netlab"
)

// opens tries connections one after another from an address, and tells how many were accepted.
func (l *lab) opens(ns, from, addr, port string, tries int) (n int) {
	l.Helper()
	for range tries {
		if netlab.Dial(l.T, ns, from, addr, port) != "" {
			n++
		}
	}
	return
}

func (l *lab) want(what string, got, want int) {
	l.Helper()
	if got != want {
		out, _ := netlab.Run(netlab.FW, "", "nft", "list", "table", "inet", Table)
		l.Errorf("%s: %d connections accepted, want %d\n%s", what, got, want, out)
	}
}

// more gives both hosts a second address, and the one of the LAN another /64.
func (l *lab) more() {
	l.Helper()
	for ns, script := range map[string]string{
		netlab.LAN: "ip addr add 10.0.0.3/24 dev eth0; ip addr add fd00:1::3/64 dev eth0 nodad; ip addr add fd00:9::2/128 dev eth0 nodad",
		netlab.WAN: "ip addr add 203.0.113.3/24 dev eth0",
		netlab.FW:  "ip -6 route add fd00:9::/64 via " + netlab.LAN6,
	} {
		if out, failed := netlab.Run(ns, "", "sh", "-ec", script); failed {
			l.Fatal(out)
		}
	}
}

func TestLabLimitRules(t *testing.T) {
	l := newLab(t)
	l.more()
	const lan, a, b = netlab.LAN, netlab.LAN4, "10.0.0.3"
	l.add("others", "host", &model.Host{IPv4: netip.MustParseAddr(b)})

	x := l.rule("allow", "lan:network", "p80", "wanhost")
	x.Limit = 10
	l.rule("allow", "lan:network", "p8000", "wanhost").Limit = 2
	l.add("p8000", "service", &model.Service{Protocol: "tcp", Destination: model.Ports{From: 8000, To: 8000}})
	server := netlab.Listener(t, netlab.WAN, ":8000")
	l.load()
	open := netlab.Conn(t, lan, func() (net.Conn, error) { return net.DialTimeout("tcp", netlab.WAN4+":8000", 2*time.Second) })
	far, err := server.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer far.Close()
	l.want("over the limit", l.opens(lan, a, netlab.WAN4, "80", 15), 10)
	l.want("another source", l.opens(lan, b, netlab.WAN4, "80", 3), 3)
	if !netlab.Reaches(t, lan, netlab.WAN4, "8000") || netlab.Reaches(t, lan, netlab.WAN4, "8000") {
		t.Error("another rule has a count of its own")
	}
	_, _ = open.Write([]byte("x"))
	_ = far.SetReadDeadline(time.Now().Add(2 * time.Second))
	if n, err := far.Read(make([]byte, 1)); n != 1 {
		t.Errorf("the open connection goes on: %v", err)
	}

	x.Services = []model.ID{"p80", "p81"}
	l.load()
	l.want("two services share it", l.opens(lan, a, netlab.WAN4, "80", 6)+l.opens(lan, a, netlab.WAN4, "81", 6), 10)

	// a wider rule below does not help, one above does
	l.clear()
	l.rule("allow", "lan:network", "p80", "wanhost").Limit = 3
	l.rule("allow", "lan:network", model.AnyService, model.Any)
	l.load()
	l.want("a wider rule below", l.opens(lan, a, netlab.WAN4, "80", 5), 3)
	l.clear()
	l.rule("allow", "others", "p80", "wanhost")
	l.rule("allow", "lan:network", "p80", "wanhost").Limit = 3
	l.load()
	l.want("an exception above", l.opens(lan, b, netlab.WAN4, "80", 5), 5)
	l.want("the others", l.opens(lan, a, netlab.WAN4, "80", 5), 3)

	// the console does not count, and has no limit
	l.clear()
	l.rule("allow", model.Any, model.AnyService, "lan:address").Limit = 1
	l.load()
	l.want("the firewall itself", l.opens(lan, a, fwLAN4, "80", 3), 1)
	l.want("the console", l.opens(lan, a, fwLAN4, "4444", 5), 5)
}

func TestLabLimitSource(t *testing.T) {
	l := newLab(t)
	l.more()
	const lan = netlab.LAN
	l.rule("allow", model.Any, "p80", "wanhost").Limit = 10
	l.load()
	l.want("two addresses of a /64", l.opens(lan, netlab.LAN6, netlab.WAN6, "80", 8)+l.opens(lan, "fd00:1::3", netlab.WAN6, "80", 8), 10)
	l.want("another /64", l.opens(lan, "fd00:9::2", netlab.WAN6, "80", 3), 3)

	// packets of no connection use nothing of it
	l.settings("advanced").(*model.Advanced).BlockInvalid = false
	l.load()
	l.python(lan, `s = socket.socket(socket.AF_INET, socket.SOCK_RAW, 6)
for i in range(50): s.sendto(tcp("`+netlab.LAN4+`", "`+netlab.WAN4+`", 80, 4), ("`+netlab.WAN4+`", 0))`)
	if n := l.count("allowed"); n < 50 {
		t.Fatalf("only %d of the 50 invalid packets got to the rule", n)
	}
	l.want("after invalid packets", l.opens(lan, netlab.LAN4, netlab.WAN4, "80", 12), 10)

	// for the kernel a UDP flow without an answer is new with each packet
	l.clear()
	l.add("both9", "service", &model.Service{Protocol: "tcp_udp", Destination: model.Ports{From: 9, To: 9}})
	l.rule("allow", model.Any, "both9", "wanhost").Limit = 1
	l.load()
	l.python(lan, `s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
for i in range(30): s.sendto(b"x", ("`+netlab.WAN4+`", 9))`)
	if n := l.count("allowed"); n < 30 {
		t.Errorf("%d of 30 UDP packets passed", n)
	}

	// no place for another source: it is let through
	l.clear()
	l.rule("allow", model.Any, "p80", "wanhost").Limit = 1
	text := strings.ReplaceAll(Ruleset(l.doc, Facts{Counter: 7}, false), "size 65535", "size 1")
	if out, failed := netlab.Run(netlab.FW, text, "nft", "-f", "-"); failed {
		t.Fatal(out)
	}
	l.want("the first source", l.opens(lan, netlab.LAN4, netlab.WAN4, "80", 3), 1)
	l.want("a source without a place", l.opens(lan, "10.0.0.3", netlab.WAN4, "80", 3), 3)
}

// A minute of attempts without a pause, and beside it a source that waits.
func TestLabLimitMinute(t *testing.T) {
	l := newLab(t)
	l.more()
	l.rule("allow", "lan:network", "p80", "wanhost").Limit = 10
	l.load()
	l.want("before the pause", l.opens(netlab.LAN, "10.0.0.3", netlab.WAN4, "80", 11), 10)
	n := 0
	for end := time.Now().Add(59 * time.Second); time.Now().Before(end); {
		n += l.opens(netlab.LAN, netlab.LAN4, netlab.WAN4, "80", 1)
	}
	if t.Logf("%d accepted in a minute", n); n < 10 || n > 20 {
		t.Errorf("%d accepted in a minute, want 10 to 20", n)
	}
	time.Sleep(2 * time.Second)
	l.want("after the pause", l.opens(netlab.LAN, "10.0.0.3", netlab.WAN4, "80", 11), 10)
}

func TestLabLimitNAT(t *testing.T) {
	l := newLab(t)
	l.more()
	const lan, wan, a, b = netlab.LAN, netlab.WAN, netlab.WAN4, "203.0.113.3"
	l.add("office", "host", &model.Host{IPv4: netip.MustParseAddr(b)})

	pub := model.NAT{Type: "dnat", Source: model.Any, Service: "p80", Destination: "wan:address:web4", NewDestination: "lanhost", NewService: "p81", AutoRule: true, Limit: 10}
	l.nat(pub)
	l.load()
	l.want("published", l.opens(wan, a, web4, "80", 15), 10)
	l.want("another client", l.opens(wan, b, web4, "80", 3), 3)

	// the source changes after the count
	l.clear()
	full := pub
	full.Type, full.NewSource = "full", "lan:address"
	l.nat(full)
	l.load()
	l.want("full NAT, two clients", l.opens(wan, a, web4, "80", 8)+l.opens(wan, b, web4, "80", 8), 16)

	l.clear()
	free, tight := pub, pub
	free.Source, free.Limit, tight.Limit = "office", 0, 3
	l.nat(free)
	l.nat(tight)
	l.load()
	l.want("the office, translated above", l.opens(wan, b, web4, "80", 5), 5)
	l.want("the others", l.opens(wan, a, web4, "80", 5), 3)

	// to the DNS of the firewall, which the same source may use directly
	l.clear()
	netlab.Listen(t, netlab.FW, "53")
	l.add("dot", "service", &model.Service{Protocol: "tcp", Destination: model.Ports{From: 853, To: 853}})
	l.add("p53", "service", &model.Service{Protocol: "tcp", Destination: model.Ports{From: 53, To: 53}})
	l.settings("dns").(*model.DNS).Networks = []model.ID{"lan:network"}
	l.nat(model.NAT{Type: "dnat", Source: "lan:network", Service: "dot", Destination: "wan:address:web4", NewDestination: "lan:address", NewService: "p53", AutoRule: true, Limit: 3})
	l.load()
	l.want("translated to the DNS of the firewall", l.opens(lan, netlab.LAN4, web4, "853", 5), 3)
	l.want("the DNS directly", l.opens(lan, netlab.LAN4, fwLAN4, "53", 5), 5)

	// 1:1, and automatic rules of source translations, which come before a rule with a limit
	l.clear()
	l.add("inside", "network", &model.Network{IPv4: netip.MustParsePrefix("10.0.0.0/28")})
	l.add("outside", "network", &model.Network{IPv4: netip.MustParsePrefix("198.51.100.0/28")})
	if out, failed := netlab.Run(wan, "", "sh", "-ec", "ip route add 198.51.100.0/28 via "+fwWAN4); failed {
		t.Fatal(out)
	}
	l.nat(model.NAT{Type: "map_destination", Source: model.Any, Service: model.AnyService, Destination: "outside", MapTo: "inside", AutoRule: true, Limit: 3})
	l.load()
	l.want("1:1", l.opens(wan, a, "198.51.100.2", "80", 5), 3)
	for name, n := range map[string]model.NAT{
		"SNAT":       {Type: "snat", Source: "lan:network", Service: "p80", Destination: "wanhost", NewSource: "wan:address"},
		"1:1 source": {Type: "map_source", Source: "inside", Service: "p80", Destination: "wanhost", MapTo: "outside"},
	} {
		l.clear()
		x := l.nat(n)
		l.rule("allow", "lan:network", "p80", "wanhost").Limit = 3
		for auto, want := range map[bool]int{true: 5, false: 3} {
			x.AutoRule = auto
			l.load()
			l.want(name, l.opens(lan, netlab.LAN4, netlab.WAN4, "80", 5), want)
		}
	}
}
