//go:build lab

package lab

import (
	"net/netip"
	"strings"
	"sync"
	"testing"

	"brickgate/internal/model"
)

const friend4, friend6 = "203.0.113.50", "2001:db8:1::50" // the other address of wan

// What the forwards of TestForward lead to. Whoever answers says which address asked: it has to be that of wan. The one who asks takes
// an answer only from the address and port that it asked.
const forwardTable = `
wan  gate.web  4  tcp/8443,tcp/8080           lan 203.0.113.2
wan  gate.web  6  tcp/8443,tcp/8080           lan 2001:db8:1::2
wan  gate.wan  4  tcp/3389,udp/3000           lan 203.0.113.2
wan  gate.wan  6  tcp/3389,udp/3000           lan 2001:db8:1::2
`

// A rule for the target opens it without the translation too, for who has a route to a private address.
const directTable = `
wan  lan       4  tcp/443,tcp/80,tcp/3389,udp/3000  lan 203.0.113.2
wan  lan       6  tcp/443,tcp/80,tcp/3389,udp/3000  lan 2001:db8:1::2
`

const vpnPort = `
wan  gate.wan  4  udp/1194                    passes
wan  gate.wan  6  udp/1194                    passes
`

// TestForward publishes services of a machine that is behind NAT.
func TestForward(t *testing.T) {
	l := newLab(t, 4446, "gate", "lan", "wan", "server")
	d := town()
	add := func(id string, kind model.Kind, name string, data any) {
		d.Objects = append(d.Objects, model.Object{ID: model.ID(id), Kind: kind, Name: name, Data: data})
	}
	port := func(protocol string, n uint16) *model.Service {
		return &model.Service{Protocol: protocol, Destination: model.Ports{From: n, To: n}}
	}
	add("8080", "service", "Published, the other", port("tcp", 8080))
	add("3389", "service", "The same port", port("tcp", 3389))
	add("3000", "service", "UDP", port("udp", 3000))
	add("friend", "host", "Friend", &model.Host{IPv4: netip.MustParseAddr(friend4), IPv6: netip.MustParseAddr(friend6)})
	forward := func(id, service, to string, as model.ID) {
		add(id, "nat", "", &model.NAT{Type: "dnat", Source: model.Internet, Service: model.ID(service), Destination: model.ID(to), NewDestination: "computer", NewService: as, Enabled: true})
	}
	forward("f1", "8080", "wan:address:web4", "svc:http")
	forward("f2", "8080", "wan:address:web6", "svc:http")
	forward("f3", "3389", "wan:address", "")
	forward("f4", "3000", "wan:address", "")
	forwards := []string{"to-web4", "to-web6", "f1", "f2", "f3", "f4"}
	var wait sync.WaitGroup
	wait.Go(l.street)
	wait.Go(func() { l.purge("gate"); l.install("gate", d) })
	wait.Wait()
	l.signIn()
	l.watch()
	l.ready()
	l.run("wan", "ip addr replace "+friend4+"/24 dev eth1; ip -6 addr replace "+friend6+"/64 dev eth1 nodad preferred_lft 0")
	only, targets := []string{"wan"}, []string{"lan", "gate.wan", "gate.web"}
	as := func(text string) (out []line) { // the same, asked by the friend
		for _, x := range table(text) {
			x.source, x.want = friend4, "lan "+friend4
			if strings.Contains(x.address, ":") {
				x.source, x.want = friend6, "lan "+friend6
			}
			out = append(out, x)
		}
		return
	}

	l.all("no rule", l.follows(table(vpnPort), only, targets))

	services := []model.ID{"svc:https", "svc:http", "3389", "3000"}
	rule := l.add("rule", "", &model.Rule{Sources: []model.ID{"friend"}, Services: services, Destinations: []model.ID{"computer"}, Action: "allow", Enabled: true})
	l.all("a rule for one source", l.follows(append(as(forwardTable+directTable), table(vpnPort)...), only, targets))
	l.remove(rule)

	rule = l.add("rule", "", &model.Rule{Sources: []model.ID{model.Internet}, Services: services, Destinations: []model.ID{"computer"}, Action: "allow", Enabled: true})
	l.all("a rule for the Internet", l.follows(table(forwardTable+directTable+vpnPort), only, targets))
	l.remove(rule)

	// with its automatic rule the private address stays closed; and the LAN still leaves with the address of the firewall
	for _, id := range forwards {
		l.edit(id, func(x any) { x.(*model.NAT).AutoRule = true })
	}
	var whole []line
	for _, x := range table(townTable) {
		if x.from == "lan" || x.from == "server" || x.from == "wan" && x.to == "server" {
			whole = append(whole, x)
		}
	}
	whole = append(whole, table(forwardTable+vpnPort)...)
	hosts, everybody := []string{"lan", "server", "wan"}, []string{"lan", "server", "wan", "gate.lan", "gate.wan", "gate.web", "gate.server"}
	l.all("automatic rules", l.follows(whole, hosts, everybody))

	t.Run("off and on", func(t *testing.T) {
		l := l.of(t)
		l.run("wan", `for a in `+gate4+` [`+gate6+`]; do n=$((n+1)); rm -f /tmp/open$n
systemctl reset-failed lab-open$n 2>/dev/null; systemd-run -q --unit lab-open$n curl -gsN -m 90 -o /tmp/open$n http://$a:3389/slow; done; sleep 1`)
		defer l.run("wan", "systemctl stop lab-open1 lab-open2 2>/dev/null; true")
		grows := func() string { // of the two open connections
			return l.run("wan", `for n in 1 2; do a=$(stat -c %s /tmp/open$n); sleep 1; b=$(stat -c %s /tmp/open$n); [ $b -gt $a ] && echo goes on || echo stands; done`)
		}
		if out := grows(); out != "goes on\ngoes on" {
			t.Fatal("no connection to look at: ", out)
		}
		tries := []try{{"", gate4, 3389, "tcp"}, {"", gate6, 3389, "tcp"}}
		l.edit("f3", func(x any) { x.(*model.NAT).Enabled = false })
		l.listen("lan")
		l.passed()
		if out := l.ask("wan", tries); out[0] != "silent" || out[1] != "silent" {
			t.Error("off: ", out)
		}
		t.Log("observed: the connections that were open when the forward was turned off: ", strings.ReplaceAll(grows(), "\n", " (IPv4), "), " (IPv6)")
		if out := l.heard("lan"); out != "" {
			t.Error("off, and lan received ", out)
		}
		l.edit("f3", func(x any) { x.(*model.NAT).Enabled = true })
		if out := l.ask("wan", tries); out[0] != "lan "+wan4 || out[1] != "lan "+wan6 {
			t.Error("on again: ", out)
		}
	})

	// from inside: a second computer of the LAN asks the public address, and so does the one that serves
	t.Run("from inside", func(t *testing.T) {
		l := l.of(t)
		l.run("lan", `ip netns del second 2>/dev/null; set -e; ip netns add second; ip link add mv1 link eth1 type macvlan mode bridge; ip link set mv1 netns second; ip link set eth1 promisc on
ip -n second link set lo up; ip -n second link set mv1 up; ip -n second addr add 10.0.0.3/24 dev mv1; ip -n second addr add fd00:1::3/64 dev mv1 nodad
ip -n second route add default via 10.0.0.1; ip -n second -6 route add default via fd00:1::1; ip netns exec second ping -q -c 1 -W 3 10.0.0.1; ip netns exec second ping -q -c 1 -W 5 fd00:1::1
mac=$(ip -n second -br link show mv1 | awk '{print $3}') # the card under a macvlan does not find it by itself
ip neigh replace 10.0.0.3 lladdr $mac dev eth1; ip -6 neigh replace fd00:1::3 lladdr $mac dev eth1`)
		defer l.run("lan", "ip neigh del 10.0.0.3 dev eth1; ip -6 neigh del fd00:1::3 dev eth1; ip netns del second; ip link set eth1 promisc off")
		ends["second"] = end{"lan", "ip netns exec second ", "mv1", "gate", "10.0.0.3", "fd00:1::3"}
		defer delete(ends, "second")
		tries := []try{{"", published, 8443, "tcp"}, {"", published6, 8443, "tcp"}}
		is := func(what string, want ...string) {
			t.Helper()
			for _, from := range []string{"second", "lan"} {
				if out := l.ask(from, tries); out[0] != want[0] || out[1] != want[1] {
					t.Errorf("%s, from %s: %q, want %q", what, from, out, want)
				}
			}
		}
		is("the forward is only for the Internet", "silent", "silent")
		inner := map[string]string{}
		for _, a := range []string{"web4", "web6"} {
			inner[a] = l.add("nat", "", &model.NAT{Type: "dnat", Source: "lan:network", Service: "8443", Destination: model.ID("wan:address:" + a), NewDestination: "computer", NewService: "svc:https", AutoRule: true, Enabled: true})
		}
		// the target answers the second computer without going through the firewall, from an address that nobody asked
		l.run("lan", `rm -f /tmp/hair; systemctl reset-failed lab-hair 2>/dev/null; systemd-run -q --unit lab-hair tcpdump -Z root -Uni eth1 -w /tmp/hair 'src port 443'; for i in $(seq 50); do [ -s /tmp/hair ] && break; sleep .1; done`)
		is("only dnat", "silent", "silent")
		out := l.run("lan", "sleep .5; systemctl stop lab-hair; tcpdump -nqr /tmp/hair 2>/dev/null | sort -u -k3,5 | head")
		if !strings.Contains(out, "10.0.0.2.443 > 10.0.0.3.") || !strings.Contains(out, "fd00:1::2.443 > fd00:1::3.") {
			t.Error("only dnat, and the reason is another one: ", out)
		}
		for _, id := range inner {
			l.edit(id, func(x any) { n := x.(*model.NAT); n.Type, n.NewSource = "full", "lan:address" })
		}
		is("full", "lan 10.0.0.1", "lan fd00:1::1")
	})

	t.Run("power cut", func(t *testing.T) {
		l := l.of(t)
		l.reboot()
		l.signIn()
		l.ready()
		// the forward for the LAN of the part before leaves the lines of the LAN to it
		l.all("after the power cut", l.follows(table(forwardTable+vpnPort), only, targets))
		if out := l.ask("lan", []try{{"", published, 8443, "tcp"}, {"", wan4, 80, "tcp"}}); out[0] != "lan 10.0.0.1" || out[1] != "wan "+gate4 {
			t.Error(out)
		}
	})
}
