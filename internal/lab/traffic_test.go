//go:build lab

package lab

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"brickgate/internal/model"
)

//go:embed probe.py
var probe string

const (
	server4, server6 = "198.51.100.2", "2001:db8:2::2"
	published6       = "2001:db8:1::10"
	canary           = 9 // the port of the packet that a capture has to see
)

// end is somebody who sends and answers. A capture runs on its card; its firewall sends the packet that proves it.
type end struct{ machine, inside, card, firewall, v4, v6 string }

var ends = map[string]end{
	"lan":    {"lan", "", "eth1", "gate", lan4, lan6},
	"server": {"server", "", "eth1", "gate", server4, server6},
	"wan":    {"wan", "", "eth1", "gate", wan4, wan6},
	"pc":     {"wan", "ip netns exec pc ", "eth2", "branch", branch4, branch6},
}

// own are the addresses of gate, each with its name in the tables.
var own = map[string][2]string{
	"gate.lan":    {"10.0.0.1", "fd00:1::1"},
	"gate.wan":    {gate4, gate6},
	"gate.web":    {published, published6},
	"gate.server": {"198.51.100.1", "2001:db8:2::1"},
}

// ports are tried between any two that a table names; what no line opens has to be closed. They are the usual ones, those
// of the firewall, and the one before and after each that a table opens.
var ports = func() (out []int) {
	for _, p := range []int{22, 25, 53, 80, 443, 445, 3306, 3389, 8080, 8443, 4444, 1194, 1195, 500, 4500, 3000} {
		out = append(out, p-1, p, p+1)
	}
	slices.Sort(out)
	return slices.Compact(out)
}()

type try struct {
	source, address string
	port            int
	protocol        string
}

func (x try) MarshalJSON() ([]byte, error) {
	return json.Marshal([]any{x.source, x.address, x.port, x.protocol})
}

func (l *lab) ask(from string, tries []try) (out []string) {
	l.Helper()
	if len(tries) == 0 {
		return
	}
	b, _ := json.Marshal(tries)
	e := ends[from]
	got := l.run(e.machine, e.inside+"python3 /tmp/probe.py ask <<'EOF'\n"+string(b)+"\nEOF")
	if err := json.Unmarshal([]byte(got), &out); err != nil || len(out) != len(tries) {
		l.Fatalf("%s: %v: %s", from, err, got)
	}
	return
}

// serves starts the server of an end on every port, and asks each from the machine itself: from here on silence is a refusal.
func (l *lab) serves(name, certificate string) {
	l.Helper()
	e := ends[name]
	var list []string
	var tries []try
	for _, p := range ports {
		list = append(list, strconv.Itoa(p))
		for _, a := range []string{e.v4, e.v6} {
			tries = append(tries, try{"", a, p, "tcp"}, try{"", a, p, "udp"})
		}
	}
	l.run(e.machine, "cat >/tmp/probe.py <<'EOF'\n"+probe+"EOF\n"+
		"for u in lab-web lab-"+name+"; do systemctl stop $u 2>/dev/null; systemctl reset-failed $u 2>/dev/null; done; sysctl -qw net.ipv4.icmp_ratelimit=0\n"+
		"systemd-run -q --unit lab-"+name+" -p LimitNOFILE=65536 "+e.inside+"python3 /tmp/probe.py serve "+name+" "+strings.Join(list, ",")+" "+certificate+"\nsleep 1")
	for i, a := range l.ask(name, tries) {
		if a == "silent" || a == "refused" || strings.HasPrefix(a, "broken") {
			l.Fatalf("%s does not answer itself on %+v: %s", name, tries[i], a)
		}
	}
}

// line is one of a table: who reaches which port, and what the other side says: its name and the address that it saw;
// "open" when it is a program of the machine, and "passes" when it is let in and says nothing.
type line struct {
	from, to, want string
	try
}

// table reads "from to family ports answer...", with "*" for every port.
func table(text string) (out []line) {
	for _, row := range strings.Split(strings.TrimSpace(text), "\n") {
		f := strings.Fields(row)
		if len(f) == 0 || f[0] == "#" {
			continue
		}
		var list []try
		for _, x := range strings.Split(f[3], ",") {
			protocol, port, _ := strings.Cut(x, "/")
			if x == "*" {
				for _, p := range ports {
					list = append(list, try{port: p, protocol: "tcp"}, try{port: p, protocol: "udp"})
				}
				continue
			}
			n, err := strconv.Atoi(port)
			if err != nil {
				panic(row)
			}
			list = append(list, try{port: n, protocol: protocol})
		}
		for _, x := range list {
			x.address = address(f[1], f[2] == "6")
			out = append(out, line{f[0], f[1], strings.Join(f[4:], " "), x})
		}
	}
	return
}

func address(name string, v6 bool) string {
	a, ok := own[name]
	if e, is := ends[name]; is {
		a, ok = [2]string{e.v4, e.v6}, true
	}
	if !ok {
		panic("nobody is called " + name)
	}
	if v6 {
		return a[1]
	}
	return a[0]
}

// watch is a table of the test after the filter of gate: what is in its sets was let in. A capture there would also see
// what the filter then drops. It is loaded at the start of the machine too.
const watch = `table inet lab
delete table inet lab
table inet lab {
	counter arrived { }
	set in4 { typeof iifname . ip daddr . meta l4proto . th dport; flags dynamic; size 65535; }
	set in6 { typeof iifname . ip6 daddr . meta l4proto . th dport; flags dynamic; size 65535; }
	set tunnel4 { typeof ip saddr . ip daddr; flags dynamic; size 65535; }
	set tunnel6 { typeof ip6 saddr . ip6 daddr; flags dynamic; size 65535; }
	chain arrives {
		type filter hook prerouting priority -350; policy accept;
		iifname "eth2" counter name "arrived"
		iifname "tun-ga0" update @tunnel4 { ip saddr . ip daddr }
		iifname "tun-ga0" update @tunnel6 { ip6 saddr . ip6 daddr }
	}
	chain passed {
		type filter hook input priority 5; policy accept;
		iifname { "lo", "eth0" } accept
		ct state established,related accept
		meta l4proto { tcp, udp } update @in4 { iifname . ip daddr . meta l4proto . th dport }
		meta l4proto { tcp, udp } update @in6 { iifname . ip6 daddr . meta l4proto . th dport }
	}
}
`

func (l *lab) watch() {
	l.Helper()
	l.run("gate", "cat >/etc/lab.nft <<'EOF'\n"+watch+`EOF
cat >/etc/systemd/system/lab-watch.service <<'EOF'
[Unit]
DefaultDependencies=no
Before=network-pre.target brickgate-agent.service
Wants=network-pre.target
[Service]
Type=oneshot
ExecStart=/usr/sbin/nft -f /etc/lab.nft
[Install]
WantedBy=sysinit.target
EOF
systemctl daemon-reload; systemctl enable -q lab-watch; systemctl restart lab-watch`)
	l.Cleanup(func() { l.run("gate", "systemctl disable -q lab-watch; nft delete table inet lab") })
}

// passed is what the filter of gate let in to itself since the last time.
func (l *lab) passed() string {
	l.Helper()
	out := l.run("gate", "for s in in4 in6; do nft list set inet lab $s; nft flush set inet lab $s; done")
	var found []string
	for _, x := range strings.FieldsFunc(out, func(r rune) bool { return strings.ContainsRune("{},\n", r) }) {
		if x = strings.TrimSpace(x); strings.HasPrefix(x, `"`) && strings.Count(x, " . ") == 3 {
			found = append(found, strings.ReplaceAll(x, `"`, ""))
		}
	}
	return strings.Join(found, "\n")
}

// listen starts a capture at an end, and shows that it sees.
func (l *lab) listen(name string) {
	l.Helper()
	e := ends[name]
	unit := "lab-wire-" + name
	l.run(e.machine, fmt.Sprintf(`systemctl stop %[1]s 2>/dev/null; systemctl reset-failed %[1]s 2>/dev/null; rm -f /tmp/%[1]s
systemd-run -q --unit %[1]s %[2]stcpdump -Z root -Uni %[3]s -w /tmp/%[1]s '(tcp or udp) and dst portrange 1-9999 and (dst host %[4]s or dst host %[5]s)'
for i in $(seq 50); do [ -s /tmp/%[1]s ] && break; sleep .1; done; [ -s /tmp/%[1]s ]`, unit, e.inside, e.card, e.v4, e.v6))
	l.run(e.firewall, fmt.Sprintf(`for a in %s %s; do python3 -c 'import socket, sys
a = socket.getaddrinfo(sys.argv[1], %d, type=socket.SOCK_DGRAM)[0]; socket.socket(a[0], a[1]).sendto(b"x", a[4])' $a; done`, e.v4, e.v6, canary))
}

// heard ends the capture and returns what began a conversation, besides the packet that proves that it saw.
func (l *lab) heard(name string) string {
	l.Helper()
	unit := "lab-wire-" + name
	out := l.run(ends[name].machine, fmt.Sprintf(`sleep .5; systemctl stop %[1]s; tcpdump -nqr /tmp/%[1]s 'dst port %[2]d' 2>/dev/null | wc -l
tcpdump -nqr /tmp/%[1]s 'not dst port %[2]d and (udp or (ip and tcp[13] & 18 == 2) or (ip6 and ip6[6] == 6 and ip6[53] & 18 == 2))' 2>/dev/null | head -n 20`, unit, canary))
	seen, rest, _ := strings.Cut(out, "\n")
	if n, _ := strconv.Atoi(seen); n < 2 {
		l.Errorf("the capture at %s saw %s of 2 packets that were sent to it: it proves nothing", name, seen)
	}
	return rest
}

// follows tries each line, then every other port of whoever the table names, and says what is not as it is written.
// The targets are those that the closed half tries besides.
func (l *lab) follows(lines []line, senders, targets []string) (wrong []string) {
	l.Helper()
	lines = slices.DeleteFunc(slices.Clone(lines), func(x line) bool { return !slices.Contains(senders, x.from) })
	say := func(format string, args ...any) { wrong = append(wrong, fmt.Sprintf(format, args...)) }
	each := func(run func(from string)) {
		var wait sync.WaitGroup
		for _, from := range senders {
			wait.Go(func() { run(from) })
		}
		wait.Wait()
	}
	var mu sync.Mutex
	isOpen := map[string]bool{}
	key := func(from string, x try) string {
		if x.source != "" {
			from += " as " + x.source
		}
		return fmt.Sprint(from, " to ", x.address, " ", x.protocol, " ", x.port)
	}

	l.passed()
	each(func(from string) {
		var mine []line
		var tries []try
		for _, x := range lines {
			if x.from == from {
				mine, tries = append(mine, x), append(tries, x.try)
			}
		}
		got := l.ask(from, tries)
		var again []try
		for i, x := range mine {
			if got[i] != x.want && x.want != "passes" {
				again = append(again, x.try)
			}
		}
		second := l.ask(from, again) // one lost packet is not a rule
		mu.Lock()
		defer mu.Unlock()
		for i, x := range mine {
			isOpen[key(from, x.try)] = true
			if got[i] != x.want && x.want != "passes" {
				if second[0] != x.want {
					say("%s: %q, want %q", key(from, x.try), second[0], x.want)
				}
				second = second[1:]
			}
		}
	})
	// each went through gate, and not by the other card of the machine
	in := l.passed()
	followed := l.run("gate", "conntrack -L 2>/dev/null; conntrack -L -f ipv6 2>/dev/null")
	for _, x := range lines {
		if _, itself := own[x.to]; itself && x.want == "passes" {
			if !strings.Contains(in, fmt.Sprintf(" . %s . %s . %d", x.address, x.protocol, x.port)) {
				say("%s: it was not let in", key(x.from, x.try))
			}
		} else if !strings.Contains(followed, fmt.Sprintf("dst=%s ", x.address)) {
			say("%s: gate did not see it", key(x.from, x.try))
		}
	}

	for _, name := range targets {
		if _, ok := ends[name]; ok {
			l.listen(name)
		}
	}
	l.passed()
	closed := 0
	each(func(from string) {
		var tries []try
		for _, to := range targets {
			if to == from {
				continue
			}
			for _, a := range []string{address(to, false), address(to, true)} {
				for _, p := range ports {
					for _, protocol := range []string{"tcp", "udp"} {
						if x := (try{"", a, p, protocol}); !isOpen[key(from, x)] {
							tries = append(tries, x)
						}
					}
				}
			}
		}
		got := l.ask(from, tries)
		mu.Lock()
		defer mu.Unlock()
		closed += len(tries)
		for i, x := range tries {
			if got[i] != "silent" {
				say("%s: %q, and nothing opens it", key(from, x), got[i])
			}
		}
	})
	if out := l.passed(); out != "" {
		say("gate let in what nothing opens:\n%s", out)
	}
	for _, name := range targets {
		if _, ok := ends[name]; ok {
			if out := l.heard(name); out != "" {
				say("%s received what nothing opens:\n%s", name, out)
			}
		}
	}
	l.Logf("%d lines, %d closed", len(lines), closed)
	return
}

func (l *lab) all(what string, wrong []string) {
	l.Helper()
	for _, x := range wrong {
		l.Errorf("%s: %s", what, x)
	}
}

// edit changes one object of the configuration.
func (l *lab) edit(id string, change func(any)) {
	l.Helper()
	var config struct{ Objects []model.Object }
	if err := json.Unmarshal(l.want("GET", "/api/config", nil), &config); err != nil {
		l.Fatal(err)
	}
	for _, o := range config.Objects {
		if string(o.ID) == id {
			change(o.Data)
			l.change("PUT", "/api/objects/"+id, o)
			return
		}
	}
	l.Fatal("no object ", id)
}

func allow(from, service, to model.ID) *model.Rule {
	return &model.Rule{Sources: []model.ID{from}, Services: []model.ID{service}, Destinations: []model.ID{to}, Action: "allow", Enabled: true}
}

// town is an office with its LAN behind NAT and a server that has public addresses.
func town() *model.Document {
	d := office("10.0.0.1/24", "fd00:1::1/64", gate4+"/24", gate6+"/64", "10.9.0.0/24", "fd00:9::/64", "203.0.113.9")
	add := func(id string, kind model.Kind, name string, data any) {
		d.Objects = append(d.Objects, model.Object{ID: model.ID(id), Kind: kind, Name: name, Data: data})
	}
	i := d.Index()
	wan := i["wan"].Data.(*model.Interface)
	wan.IPv4.Gateway, wan.IPv6.Gateway = netip.MustParseAddr(wan4), netip.MustParseAddr(wan6)
	wan.Additional = []model.ExtraAddress{{ID: "web4", Name: "Web", Address: netip.MustParsePrefix(published + "/24")}, {ID: "web6", Name: "Web, IPv6", Address: netip.MustParsePrefix(published6 + "/64")}}
	i["mask"].Data.(*model.Masquerading).IPv6 = false
	i["console"].Data.(*model.Console).Networks = []model.ID{"here", "lan:network"}
	i["vpn"].Data.(*model.VPN).Address = "wan:address"
	*i["dns"].Data.(*model.DNS) = model.DNS{Networks: []model.ID{"lan:network"}, Forwarders: []netip.Addr{netip.MustParseAddr(wan4)}}
	fixed := func(a string) model.Addressing {
		return model.Addressing{Mode: model.ModeStatic, Address: netip.MustParsePrefix(a)}
	}
	add("srv", "interface", "Servers", &model.Interface{Device: "eth3", Enabled: true, IPv4: fixed("198.51.100.1/28"), IPv6: fixed("2001:db8:2::1/64")})
	add("server", "host", "Server", &model.Host{IPv4: netip.MustParseAddr(server4), IPv6: netip.MustParseAddr(server6)})
	add("computer", "host", "Computer", &model.Host{IPv4: netip.MustParseAddr(lan4), IPv6: netip.MustParseAddr(lan6)})
	add("8443", "service", "Published", &model.Service{Protocol: "tcp", Destination: model.Ports{From: 8443, To: 8443}})
	add("surf", "rule", "", allow("lan:network", "svc:web", model.Internet))
	add("care", "rule", "", &model.Rule{Sources: []model.ID{"lan:network"}, Services: []model.ID{"svc:ssh", "svc:http"}, Destinations: []model.ID{"server"}, Action: "allow", Enabled: true})
	add("offer", "rule", "", &model.Rule{Sources: []model.ID{model.Internet}, Services: []model.ID{"svc:https", "svc:smtp", "svc:dns"}, Destinations: []model.ID{"server"}, Action: "allow", Enabled: true})
	add("fetch", "rule", "", &model.Rule{Sources: []model.ID{"server"}, Services: []model.ID{"svc:https", "svc:dns"}, Destinations: []model.ID{model.Internet}, Action: "allow", Enabled: true})
	for _, a := range []string{"web4", "web6"} {
		add("to-"+a, "nat", "", &model.NAT{Type: "dnat", Source: model.Internet, Service: "8443", Destination: model.ID("wan:address:" + a), NewDestination: "computer", NewService: "svc:https", Enabled: true})
	}
	return d
}

// What town means, written by hand. A translated port is opened by a rule for where it leads to, so that port is open
// without the translation too, for who has a route to it.
const townTable = `
lan     wan          4  tcp/80,tcp/443,udp/443                  wan 203.0.113.1
lan     wan          6  tcp/80,tcp/443,udp/443                  wan fd00:1::2
lan     server       4  tcp/80                                  server 10.0.0.2
lan     server       6  tcp/80                                  server fd00:1::2
lan     server       4  tcp/22                                  open
lan     server       6  tcp/22                                  open
wan     server       4  tcp/443,tcp/25,tcp/53,udp/53            server 203.0.113.2
wan     server       6  tcp/443,tcp/25,tcp/53,udp/53            server 2001:db8:1::2
server  wan          4  tcp/443,tcp/53,udp/53                   wan 198.51.100.2
server  wan          6  tcp/443,tcp/53,udp/53                   wan 2001:db8:2::2
wan     gate.web     4  tcp/8443                                lan 203.0.113.2
wan     gate.web     6  tcp/8443                                lan 2001:db8:1::2
wan     lan          4  tcp/443                                 lan 203.0.113.2
wan     lan          6  tcp/443                                 lan 2001:db8:1::2
# the console and the resolver, for the LAN on every address of the firewall
lan     gate.lan     4  tcp/4444,tcp/53,udp/53                  passes
lan     gate.lan     6  tcp/4444,tcp/53,udp/53                  passes
lan     gate.wan     4  tcp/4444,tcp/53,udp/53                  passes
lan     gate.wan     6  tcp/4444,tcp/53,udp/53                  passes
lan     gate.web     4  tcp/4444,tcp/53,udp/53                  passes
lan     gate.web     6  tcp/4444,tcp/53,udp/53                  passes
lan     gate.server  4  tcp/4444,tcp/53,udp/53                  passes
lan     gate.server  6  tcp/4444,tcp/53,udp/53                  passes
# the VPN, for everybody on the one address that it has
lan     gate.wan     4  udp/1194                                passes
lan     gate.wan     6  udp/1194                                passes
wan     gate.wan     4  udp/1194                                passes
wan     gate.wan     6  udp/1194                                passes
server  gate.wan     4  udp/1194                                passes
server  gate.wan     6  udp/1194                                passes
`

// street gives the hosts of gate their addresses, and a route by the card of the lab to every network of it.
func (l *lab) street() {
	l.Helper()
	if out, err := l.try("gate", "ip link show eth3"); err != nil {
		l.Fatalf("gate has no third card yet: cd vagrant && vagrant halt gate && vagrant up gate server\n%s", out)
	}
	var wait sync.WaitGroup
	wait.Go(func() { l.host("lan", lan4, lan6, "10.0.0.1", "fd00:1::1"); l.serves("lan", "") })
	wait.Go(func() {
		l.host("server", server4, server6, "198.51.100.1", "2001:db8:2::1")
		l.serves("server", "")
	})
	wait.Go(func() {
		l.host("wan", wan4, wan6, gate4, gate6)
		l.run("wan", `openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 30 -subj /CN=lab -addext subjectAltName=DNS:www.lab.example -keyout /tmp/lab.pem -out /tmp/lab.crt 2>/dev/null; cat /tmp/lab.crt >>/tmp/lab.pem`)
		l.serves("wan", "/tmp/lab.pem")
	})
	wait.Wait()
	for _, m := range []string{"lan", "server", "wan"} {
		l.run(m, `for net in 10.0.0.0/24 198.51.100.0/24 203.0.113.0/24 10.9.0.0/24 10.242.2.0/24; do
via=$(ip route show 10.242.2.0/24 | cut -d' ' -f3); ip route show $net | grep -q eth1 || ip route replace $net via $via dev eth1; done`)
	}
}

// ready waits until each host has its firewall over both families: IPv6 comes some two seconds later than IPv4.
func (l *lab) ready() {
	l.Helper()
	for host, gateway := range map[string]string{"lan": "gate.lan", "server": "gate.server", "wan": "gate.wan"} {
		l.until(host+" and gate", 30*time.Second, func() bool {
			_, err := l.try(host, "ping -c 1 -W 1 "+own[gateway][0]+" && ping -c 1 -W 1 "+own[gateway][1])
			return err == nil
		})
	}
}

// TestTraffic tries who reaches whom with real packets, line by line, and everything else.
func TestTraffic(t *testing.T) {
	l := newLab(t, 4446, "gate", "lan", "wan", "server")
	var wait sync.WaitGroup
	wait.Go(l.street)
	// the firewall asks for updates and the time by itself, and its questions for names would look like something that it let out
	l.run("gate", `printf 'Dir::Etc::sourcelist "/dev/null";\nDir::Etc::sourceparts "/dev/null";\n' >/etc/apt/apt.conf.d/99lab; systemctl disable -q --now chrony`)
	t.Cleanup(func() { l.run("gate", "rm -f /etc/apt/apt.conf.d/99lab; systemctl enable -q --now chrony") })
	wait.Go(func() { l.purge("gate"); l.install("gate", town()) })
	wait.Wait()
	l.signIn()
	l.watch()
	l.ready()
	hosts, everybody := []string{"lan", "server", "wan"}, []string{"lan", "server", "wan", "gate.lan", "gate.wan", "gate.web", "gate.server"}

	for _, a := range l.ask("wan", []try{{"", published, 8443, "tcp"}, {"", published6, 8443, "tcp"}}) {
		if a != "silent" {
			t.Errorf("published, and no rule opens it: %q", a)
		}
	}
	l.add("rule", "", allow(model.Internet, "svc:https", "computer"))
	lines := table(townTable)

	// a rule wider than the table has to be found, or the rest proves nothing
	wide := l.add("rule", "", allow("server", "svc:mysql", "computer"))
	if wrong := strings.Join(l.follows(lines, []string{"server"}, []string{"lan"}), "\n"); !strings.Contains(wrong, "server to 10.0.0.2 tcp 3306") ||
		!strings.Contains(wrong, "server to fd00:1::2 tcp 3306") || !strings.Contains(wrong, "lan received") {
		t.Fatalf("a rule that is too wide was not found:\n%s", wrong)
	}
	l.remove(wide)
	l.all("the table", l.follows(lines, hosts, everybody))

	t.Run("link-local", func(t *testing.T) { // the server that was taken over, at the only address that needs no route
		l := l.of(t)
		a := l.run("gate", "ip -6 -br addr show dev eth3 scope link | awk '{print $3}' | cut -d/ -f1") + "%eth1"
		var tries []try
		for _, p := range ports {
			tries = append(tries, try{"", a, p, "tcp"}, try{"", a, p, "udp"})
		}
		l.passed()
		l.run("server", "ping -c 1 -W 2 "+a)
		for i, got := range l.ask("server", tries) {
			if got != "silent" {
				l.Errorf("%+v: %s", tries[i], got)
			}
		}
		if out := l.passed(); out != "" {
			l.Error("let in: ", out)
		}
	})

	t.Run("forged", func(t *testing.T) {
		l := l.of(t)
		false4 := map[string][2]string{"lan": {"10.0.0.77", "fd00:1::77"}, "server": {"198.51.100.7", "2001:db8:2::77"}, "wan": {"203.0.113.77", "2001:db8:1::77"}}
		for _, name := range hosts {
			l.listen(name)
		}
		l.passed()
		n := 0
		for _, from := range hosts {
			var tries []try
			for as, a := range false4 {
				if as == from {
					continue
				}
				l.run(from, "ip addr replace "+a[0]+"/32 dev lo; ip -6 addr replace "+a[1]+"/128 dev lo nodad")
				defer l.run(from, "ip addr del "+a[0]+"/32 dev lo; ip -6 addr del "+a[1]+"/128 dev lo")
				for _, x := range lines { // what that one may do
					if x.from == as && x.to != from {
						x.source = a[0]
						if strings.Contains(x.address, ":") {
							x.source = a[1]
						}
						tries = append(tries, x.try)
					}
				}
			}
			n += len(tries)
			for i, got := range l.ask(from, tries) {
				if got != "silent" {
					l.Errorf("%s as %+v: %s", from, tries[i], got)
				}
			}
		}
		if out := l.passed(); out != "" {
			l.Error("let in: ", out)
		}
		for _, name := range hosts {
			if out := l.heard(name); out != "" {
				l.Errorf("%s received: %s", name, out)
			}
		}
		for _, a := range false4 {
			for _, address := range a {
				l.until(address+" in the log", 5*time.Second, func() bool {
					return strings.Contains(string(l.want("GET", "/api/log?address="+address, nil)), `"rule":"spoofed"`)
				})
			}
		}
		l.Logf("%d forged", n)
	})

	t.Run("ping", func(t *testing.T) {
		l := l.of(t)
		for _, on := range []bool{false, true} {
			if on {
				l.edit("icmp", func(x any) { x.(*model.ICMP).ForwardPing = true })
			}
			for _, x := range []struct {
				from, to string
				passes   bool
			}{{"lan", "wan", on}, {"lan", "server", on}, {"server", "lan", on}, {"server", "wan", on}, {"wan", "lan", false}, {"wan", "server", false}} {
				for _, v6 := range []bool{false, true} {
					if _, err := l.try(x.from, "ping -n -c 1 -W 1 "+address(x.to, v6)); (err == nil) != x.passes {
						l.Errorf("forwarded %v: %s to %s: %v", on, x.from, address(x.to, v6), err == nil)
					}
				}
			}
		}
		l.edit("icmp", func(x any) { x.(*model.ICMP).ForwardPing = false })
	})

	t.Run("browse", func(t *testing.T) {
		l := l.of(t)
		crt := l.run("wan", "cat /tmp/lab.crt")
		out := l.run("lan", "cat >/tmp/lab.crt <<'EOF'\n"+crt+`
EOF
echo 'nameserver 10.0.0.1' >/tmp/resolv.conf
unshare -m sh -c 'mount --bind /tmp/resolv.conf $(readlink -f /etc/resolv.conf)
for f in 4 6; do for s in http https; do curl -sS -$f -m 5 --cacert /tmp/lab.crt $s://www.lab.example/ 2>&1; echo; done; done
for f in 4 6; do curl -sS -$f -m 40 --cacert /tmp/lab.crt -o /dev/null -w "%{size_download}\n" https://www.lab.example/large 2>&1; done
curl -sS -m 5 http://nobody.lab.example/ 2>&1; true'`)
		if want := "wan 203.0.113.1\nwan 203.0.113.1\nwan fd00:1::2\nwan fd00:1::2\n40000000\n40000000\n"; !strings.HasPrefix(out, want) || !strings.Contains(out, "Could not resolve") {
			l.Errorf("%s\nwant %s", out, want)
		}
	})

	t.Run("power cut", func(t *testing.T) {
		l := l.of(t)
		var tries []try
		for _, to := range []string{"lan", "server", "gate.lan", "gate.wan", "gate.server"} {
			for _, v6 := range []bool{false, true} {
				for _, p := range []int{22, 80, 3306, 4444} {
					tries = append(tries, try{"", address(to, v6), p, "tcp"}, try{"", address(to, v6), p, "udp"})
				}
			}
		}
		b, _ := json.Marshal(tries)
		for _, name := range []string{"lan", "server"} {
			l.listen(name)
		}
		l.passed()
		arrived := func() int {
			f := strings.Fields(l.run("gate", "nft list counter inet lab arrived | grep packets"))
			n, _ := strconv.Atoi(f[1])
			return n
		}
		before := arrived()
		l.run("wan", "echo '"+string(b)+"' >/tmp/flood; systemctl reset-failed lab-flood 2>/dev/null; systemd-run -q --unit lab-flood sh -c 'python3 /tmp/probe.py flood </tmp/flood'")
		defer l.try("wan", "systemctl stop lab-flood")
		time.Sleep(2 * time.Second)
		sent := arrived() - before
		l.reboot()
		l.signIn()
		l.ready()
		during := arrived() // since the first program of this start
		if out := l.run("gate", "systemctl show -P ExecMainStartTimestampMonotonic lab-watch; systemctl show -P ActiveEnterTimestampMonotonic brickgate-agent"); sent < 100 || during < 100 {
			l.Errorf("not enough was sent: %d before, %d during the start", sent, during)
		} else {
			l.Logf("%d packets before, %d since the start; the counter and the rules began at (µs) %s", sent, during, strings.ReplaceAll(out, "\n", ", "))
		}
		l.run("wan", "systemctl stop lab-flood")
		if out := l.passed(); out != "" {
			l.Error("gate let in: ", out)
		}
		for _, name := range []string{"lan", "server"} {
			if out := l.heard(name); out != "" {
				l.Errorf("%s received: %s", name, out)
			}
		}
		l.all("after the power cut", l.follows(lines, hosts, everybody))
	})

	t.Run("internet", func(t *testing.T) {
		l := l.of(t)
		if os.Getenv("LAB_INTERNET") == "" {
			t.Skip("LAB_INTERNET is not set: the real Internet was not tried")
		}
		l.edit("wan", func(x any) { n := x.(*model.Interface); n.IPv4.Gateway, n.IPv6.Gateway = netip.Addr{}, netip.Addr{} })
		l.edit("nat", func(x any) { x.(*model.Interface).IPv4.DefaultRoute = true })
		l.edit("dns", func(x any) { x.(*model.DNS).Forwarders = nil })
		l.add("masquerading", "", &model.Masquerading{Network: "lan:network", Interface: "nat", IPv4: true, Enabled: true})
		l.run("lan", "ip route replace 0.0.0.0/1 via 10.0.0.1 dev eth1; ip route replace 128.0.0.0/1 via 10.0.0.1 dev eth1") // before the one of the card of VirtualBox
		defer l.run("lan", "ip route del 0.0.0.0/1 dev eth1; ip route del 128.0.0.0/1 dev eth1")
		page := `unshare -m sh -c 'mount --bind /tmp/resolv.conf $(readlink -f /etc/resolv.conf); curl -sS -m 20 -%d -o /dev/null -w "%%{http_code} %%{remote_ip}" https://example.com/ 2>&1; true'`
		out := l.run("lan", fmt.Sprintf(page, 4))
		code, ip, _ := strings.Cut(out, " ")
		if code != "200" || !strings.Contains(l.run("gate", "conntrack -L 2>/dev/null"), "src="+lan4+" dst="+ip+" ") {
			l.Errorf("a page of the Internet: %s", out)
		}
		if out := l.run("lan", fmt.Sprintf(page, 6)); !strings.HasPrefix(out, "200") {
			l.Log("IPv6 to the real Internet was NOT checked, there is none here: ", out)
		}
	})
}
