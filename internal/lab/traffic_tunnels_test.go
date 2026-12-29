//go:build lab

package lab

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"brickgate/internal/model"
)

const (
	router4    = "203.0.113.3" // of the home router, in front of branch and of the computers with a client
	inner4     = "192.168.77.2"
	inner6     = "2001:db8:77::2"
	far4, far6 = "10.9.0.0/24", "fd00:9::/64"
	elsewhere4 = "192.0.2.1" // an address of the Internet that nobody has
	elsewhere6 = "2001:db8:ffff::1"
)

// What the rules of gate let through its tunnels. Branch lets everything out and in: gate is the one that decides.
const siteTable = `
pc      lan          4  tcp/443,udp/3000                        lan 10.9.0.2
pc      lan          6  tcp/443,udp/3000                        lan fd00:9::2
pc      server       4  tcp/80,udp/53                           server 10.9.0.2
pc      server       6  tcp/80,udp/53                           server fd00:9::2
lan     pc           4  tcp/80                                  pc 10.0.0.2
lan     pc           6  tcp/80                                  pc fd00:1::2
`

// homes makes of ubuntu a router with NAT: branch is behind it, and one computer for each account, in a namespace.
func (l *lab) homes() {
	l.Helper()
	l.run("ubuntu", `systemctl stop NetworkManager 'lab-*' 2>/dev/null; systemctl reset-failed 'lab-*' 2>/dev/null
for n in bia caio; do ip netns del $n 2>/dev/null; ip link del v-$n 2>/dev/null; done; ip link del eth1.77 2>/dev/null; nft delete table ip lab 2>/dev/null; set -e
ip addr flush dev eth1; ip link set eth1 down; sysctl -qw net.ipv6.conf.eth1.addr_gen_mode=0 # NetworkManager leaves it without a link-local address, which a router needs
ip link set eth1 up; ip addr add 203.0.113.3/24 dev eth1; ip -6 addr add 2001:db8:1::3/64 dev eth1 nodad
ip link add link eth1 name eth1.77 type vlan id 77; ip link set eth1.77 up
ip addr add 192.168.77.1/24 dev eth1.77; ip -6 addr add 2001:db8:77::1/64 dev eth1.77 nodad
sysctl -qw net.ipv4.ip_forward=1 net.ipv6.conf.all.forwarding=1
i=78; for n in bia caio; do ip netns add $n; ip link add v-$n type veth peer name eth0 netns $n
ip link set v-$n up; ip addr add 192.168.$i.1/24 dev v-$n
ip -n $n link set lo up; ip -n $n link set eth0 up; ip -n $n addr add 192.168.$i.2/24 dev eth0; ip -n $n route add default via 192.168.$i.1; i=$((i+1)); done
nft -f - <<'EOF'
table ip lab {
	chain out { type nat hook postrouting priority 100; ip saddr 192.168.0.0/16 oifname "eth1" masquerade; }
	chain in { type nat hook prerouting priority -100; iifname "eth1" ip daddr 203.0.113.3 tcp dport { 8443, 8444 } dnat to 192.168.77.2; }
}
EOF`)
	l.Cleanup(func() {
		l.run("ubuntu", `systemctl stop 'lab-*' 2>/dev/null; for n in bia caio; do ip netns del $n; done; ip link del eth1.77; nft delete table ip lab; rm -f /tmp/*.ovpn /tmp/*.pass
sysctl -qw net.ipv4.ip_forward=0 net.ipv6.conf.all.forwarding=0; systemctl start NetworkManager`)
	})
}

type connection struct{ Username, Source, IPv4, IPv6 string }

func (l *lab) connections() (out map[string]connection) {
	var x struct{ Connections []connection }
	_ = json.Unmarshal(l.want("GET", "/api/vpn", nil), &x)
	out = map[string]connection{}
	for _, c := range x.Connections {
		out[c.Username] = c
	}
	return
}

// client connects the computer of an account; inside is where its program runs.
func (l *lab) client(id int, name, inside string) connection {
	l.Helper()
	file := string(l.want("POST", fmt.Sprintf("/api/accounts/%d/vpn-file", id), struct{}{}))
	l.run("ubuntu", "umask 077; cat >/tmp/"+name+".ovpn <<'EOF'\n"+file+"\nEOF\nprintf '"+name+"\\n"+l.password+"\\n' >/tmp/"+name+".pass\n"+
		"systemctl reset-failed vpn-"+name+" 2>/dev/null; systemd-run -q --unit lab-vpn-"+name+" "+inside+"openvpn --config /tmp/"+name+".ovpn --auth-user-pass /tmp/"+name+".pass")
	l.until(name+" is connected", 40*time.Second, func() bool {
		_, err := l.try("ubuntu", inside+"ping -c 1 -W 1 10.242.2.1") // the answer to a ping of the firewall is on
		return l.connections()[name].IPv4 != "" && err == nil
	})
	return l.connections()[name]
}

// large moves 40 MB each way over both families, and then a datagram that does not fit.
func (l *lab) large(from, to, port, datagram string) {
	l.Helper()
	e := ends[from]
	for _, v6 := range []bool{false, true} {
		a := address(to, v6)
		web := "http://" + a + ":" + port
		if v6 {
			web = "http://[" + a + "]:" + port
		}
		out := l.run(e.machine, fmt.Sprintf(`%[1]scurl -gsS -m 60 -o /dev/null -w '%%{size_download} %%{speed_download}\n' %[2]s/large 2>&1
head -c 40000000 /dev/zero >/tmp/lab40; %[1]scurl -gsS -m 60 -T /tmp/lab40 %[2]s/x 2>&1; echo
%[1]spython3 /tmp/probe.py fits %[3]s %[4]s 2>&1; rm -f /tmp/lab40`, e.inside, web, a, datagram))
		f := strings.Split(out, "\n")
		if len(f) != 3 || !strings.HasPrefix(f[0], "40000000 ") || f[1] != "40000000" || !strings.HasPrefix(f[2], "arrives") {
			l.Errorf("%s to %s: %q", from, a, out)
			continue
		}
		speed, _ := strconv.ParseFloat(strings.Fields(f[0])[1], 64)
		l.Logf("%s to %s: 40 MB each way, %.0f MB/s; the datagram %s", from, a, speed/1e6, f[2])
	}
}

// speed is the median of five downloads through a tunnel, and how busy the processor of the firewall was meanwhile.
func (l *lab) speed(what string) {
	l.Helper()
	const busy = `awk '/^cpu /{print $2+$3+$4+$7+$8+$9, $2+$3+$4+$5+$6+$7+$8+$9}' /proc/stat`
	before := l.run("gate", busy)
	var speeds []float64
	for _, x := range strings.Fields(l.run("wan", `for i in 1 2 3 4 5; do ip netns exec pc curl -gsS -m 60 -o /dev/null -w '%{speed_download}\n' http://`+lan4+`:443/large; done`)) {
		n, _ := strconv.ParseFloat(x, 64)
		speeds = append(speeds, n*8/1e6)
	}
	var a, b [2]float64
	fmt.Sscan(before, &a[0], &a[1])
	fmt.Sscan(l.run("gate", busy), &b[0], &b[1])
	slices.Sort(speeds)
	l.Logf("SPEED %s: %.0f Mbit/s (%.0f), processor of the firewall %.0f%%", what, speeds[2], speeds, 100*(b[0]-a[0])/(b[1]-a[1]))
}

// outage is a firewall whose tunnels end while a connection through each is open.
type outage struct {
	firewall, from, observer, card string
	remotes                        []string
	port                           string // open at from for the remotes
	stop                           string // what ends the tunnels and takes their devices away
}

// leaks shows that nothing for the remotes leaves by the card of the Internet, and that it would without the guard.
func (l *lab) leaks(x outage) {
	l.Helper()
	var inner []string
	var tries, canaries []try
	own := ""
	for _, r := range x.remotes {
		e := ends[r]
		inner = append(inner, "dst host "+e.v4, "dst host "+e.v6)
		for _, a := range []string{e.v4, e.v6} {
			tries = append(tries, try{"", a, 80, "tcp"})
			own += " " + a
		}
		for n, v6 := range []bool{false, true} {
			web := address(x.from, v6)
			if v6 {
				web = "[" + web + "]"
			}
			l.run(e.machine, fmt.Sprintf(`u=lab-slow-%s%d; systemctl stop $u 2>/dev/null; systemctl reset-failed $u 2>/dev/null; rm -f /tmp/$u
systemd-run -q --unit $u %scurl -gsN -m 120 -o /tmp/$u http://%s:%s/slow; for i in $(seq 30); do [ -s /tmp/$u ] && break; sleep .1; done; [ -s /tmp/$u ]`, r, n, e.inside, web, x.port))
			defer l.try(e.machine, fmt.Sprintf("systemctl stop lab-slow-%s%d", r, n))
		}
	}
	for _, a := range []string{elsewhere4, elsewhere6} {
		canaries = append(canaries, try{"", a, 80, "tcp"})
	}
	// the counts: to elsewhere over each family; then for the remotes, what is new, what was open, and what the firewall sends
	look := func() (n [8]int) {
		l.Helper()
		l.run(x.observer, fmt.Sprintf(`systemctl stop lab-leak 2>/dev/null; systemctl reset-failed lab-leak 2>/dev/null; rm -f /tmp/leak
systemd-run -q --unit lab-leak tcpdump -Z root -Uni %s -w /tmp/leak '%s or dst host %s or dst host %s'
for i in $(seq 50); do [ -s /tmp/leak ] && break; sleep .1; done; [ -s /tmp/leak ]`, x.card, strings.Join(inner, " or "), elsewhere4, elsewhere6))
		l.ask(x.from, append(tries, canaries...))
		l.run(x.firewall, `for a in`+own+`; do python3 -c 'import socket, sys
a = socket.getaddrinfo(sys.argv[1], 3000, type=socket.SOCK_DGRAM)[0]
try: socket.socket(a[0], a[1]).sendto(b"x", a[4])
except OSError: pass' $a; done; sleep 3`) // the open connections send again meanwhile
		all := "(" + strings.Join(inner, " or ") + ")"
		out := strings.Fields(l.run(x.observer, fmt.Sprintf(`systemctl stop lab-leak; for f in 'dst host %s' 'dst host %s' 'ip and %[3]s and tcp dst port 80' 'ip6 and %[3]s and dst port 80' 'ip and %[3]s and src port %[4]s' 'ip6 and %[3]s and src port %[4]s' 'ip and %[3]s and udp dst port 3000' 'ip6 and %[3]s and udp dst port 3000'; do
tcpdump -nr /tmp/leak "$f" 2>/dev/null | wc -l; done`, elsewhere4, elsewhere6, all, x.port)))
		for i := range n {
			n[i], _ = strconv.Atoi(out[i])
		}
		return
	}
	// the agent sleeps, or it would mend everything at once
	l.run(x.firewall, "systemctl kill -s STOP brickgate-agent; "+x.stop)
	defer func() {
		l.run(x.firewall, "systemctl restart brickgate-agent")
	}()
	n := look()
	l.Logf("%s, tunnels down: elsewhere %v; for the remotes: new %v, open before %v, of the firewall %v", x.firewall, n[:2], n[2:4], n[4:6], n[6:])
	if n[0] == 0 || n[1] == 0 {
		l.Errorf("nothing left by %s at all, so this proves nothing", x.card)
	}
	for _, c := range n[2:] {
		if c != 0 {
			l.Error("it leaves in clear")
			break
		}
	}
	gone := l.run(x.firewall, `for c in c_forward c_output; do nft -a list chain inet brickgate $c | grep 'oifname != ' | grep 'counter name "blocked" drop' | sed 's/.*handle //' | while read h; do nft delete rule inet brickgate $c handle $h; echo $h; done; done | wc -l`)
	n = look()
	l.Logf("%s, without its %s rules of the guard: new %v, open before %v, of the firewall %v", x.firewall, gone, n[2:4], n[4:6], n[6:])
	for i, c := range []int{n[2], n[3], n[6], n[7]} {
		if c == 0 {
			l.Errorf("without the guard nothing leaves either (%d), so the test proves nothing about it", i)
		}
	}
}

// TestTrafficTunnels tries the same through the tunnels, from behind a NAT.
func TestTrafficTunnels(t *testing.T) {
	gate := newLab(t, 4446, "gate", "lan", "wan", "server", "branch", "ubuntu")
	branch := newLab(t, 4448, "gate", "lan", "wan", "server", "branch", "ubuntu")
	add := func(d *model.Document, id string, kind model.Kind, name string, data any) {
		d.Objects = append(d.Objects, model.Object{ID: model.ID(id), Kind: kind, Name: name, Data: data})
	}

	near := town()
	near.Index()["peer"].Data.(*model.Host).IPv4 = netip.MustParseAddr(router4)
	near.Index()["home"].Data.(*model.VPNProfile).Networks = []model.ID{"lan:network", "server"}
	add(near, "home2", "vpn_profile", "Only the server", &model.VPNProfile{Accounts: []model.ID{model.Account(3)}, Networks: []model.ID{"server"}, AutoRule: true, Enabled: true})
	add(near, "peer6", "host", "The other firewall, IPv6", &model.Host{IPv6: netip.MustParseAddr(inner6)})
	add(near, "far-lan", "rule", "", &model.Rule{Sources: []model.ID{"far"}, Services: []model.ID{"svc:https", "u3000"}, Destinations: []model.ID{"lan:network"}, Action: "allow", Enabled: true})
	add(near, "u3000", "service", "UDP", &model.Service{Protocol: "udp", Destination: model.Ports{From: 3000, To: 3000}})
	add(near, "far-server", "rule", "", &model.Rule{Sources: []model.ID{"far"}, Services: []model.ID{"svc:http", "udp53"}, Destinations: []model.ID{"server"}, Action: "allow", Enabled: true})
	add(near, "udp53", "service", "UDP 53", &model.Service{Protocol: "udp", Destination: model.Ports{From: 53, To: 53}})
	add(near, "lan-far", "rule", "", allow("lan:network", "svc:http", "far"))

	away := office("10.9.0.1/24", "fd00:9::1/64", inner4+"/24", inner6+"/64", "10.0.0.0/24", "fd00:1::/64", gate4)
	wan := away.Index()["wan"].Data.(*model.Interface)
	wan.VLAN, wan.IPv4.Gateway, wan.IPv6.Gateway = 77, netip.MustParseAddr("192.168.77.1"), netip.MustParseAddr("2001:db8:77::1")
	away.Index()["vpn"].Data.(*model.VPN).Enabled = false // its pool is the one of gate
	add(away, "peer6", "host", "The other firewall, IPv6", &model.Host{IPv6: netip.MustParseAddr(gate6)})
	add(away, "farsrv", "network", "The servers of the other office", &model.Network{IPv4: netip.MustParsePrefix("198.51.100.0/28"), IPv6: netip.MustParsePrefix("2001:db8:2::/64")})
	add(away, "out", "rule", "", allow("lan:network", model.AnyService, model.Any))
	add(away, "in", "rule", "", &model.Rule{Sources: []model.ID{"far", "farsrv"}, Services: []model.ID{model.AnyService}, Destinations: []model.ID{"lan:network"}, Action: "allow", Enabled: true})
	add(away, "pc", "host", "PC", &model.Host{IPv4: netip.MustParseAddr(branch4)})
	add(away, "8443", "service", "Published", &model.Service{Protocol: "tcp", Destination: model.Ports{From: 8443, To: 8443}})
	add(away, "publish", "nat", "", &model.NAT{Type: "dnat", Source: model.Internet, Service: "8443", Destination: "wan:address", NewDestination: "pc", NewService: "svc:https", AutoRule: true, Enabled: true})

	var wait sync.WaitGroup
	wait.Go(func() {
		gate.street()
		gate.behindBranch()
		gate.serves("pc", "")
		gate.run("lan", "ip route replace 192.0.2.0/24 via 10.0.0.1 dev eth1") // elsewhere, and not by the card of VirtualBox
		// it is the Internet: it knows the way to the network behind the router
		gate.run("wan", "ip -6 route replace 2001:db8:77::/64 via 2001:db8:1::3 dev eth1; sysctl -qw net.ipv4.ip_forward=1 net.ipv6.conf.all.forwarding=1")
	})
	gate.Cleanup(func() {
		gate.run("wan", "sysctl -qw net.ipv4.ip_forward=0 net.ipv6.conf.all.forwarding=0; ip -6 route del 2001:db8:77::/64 dev eth1")
	})
	wait.Go(gate.homes)
	wait.Go(func() { gate.purge("gate"); gate.install("gate", near) })
	wait.Go(func() { branch.purge("branch"); branch.install("branch", away) })
	wait.Wait()
	gate.signIn()
	branch.signIn()
	gate.watch()
	gate.ready()

	up := func(l *lab, x, y string) {
		l.Helper()
		l.until(fmt.Sprintf("both ends are up: %+v, %+v", gate.site(x), branch.site(y)), 60*time.Second, func() bool {
			_, err := l.try("wan", "ip netns exec pc curl -s -m 1 http://"+lan4+":443/")
			return gate.site(x).State == "up" && branch.site(y).State == "up" && err == nil
		})
	}
	local, remote := []model.ID{"lan:network", "srv:network"}, []model.ID{"far", "farsrv"}
	siteOver := func(l *lab, host string) (x, y string) {
		l.Helper()
		b := branch.of(l.T)
		x = l.add("vpn_site", "Branch", &model.Site{Role: model.SiteServer, Local: local, Remote: []model.ID{"far"}, Protocol: "udp", Port: 1195, PublicHost: host, Address: "wan:address", Enabled: true})
		y = b.add("vpn_site", "Office", &model.Site{Role: model.SiteClient, Local: []model.ID{"lan:network"}, Remote: remote, Enabled: true})
		file := l.want("POST", "/api/sites/"+x+"/file", struct{}{})
		b.want("PUT", "/api/sites/"+y+"/file", map[string]string{"text": string(file)})
		up(l, x, y)
		return
	}
	ipsecOver := func(l *lab, peer model.ID, change func(mine, theirs *model.IPsec)) (x, y string) {
		l.Helper()
		b := branch.of(l.T)
		mine := &model.IPsec{Local: local, Remote: []model.ID{"far"}, Enabled: true, Gateway: peer, Interface: "wan", IKE: "ikev2", Policy: model.PolicyStrong}
		theirs := &model.IPsec{Local: []model.ID{"lan:network"}, Remote: remote, Enabled: true, Gateway: peer, Interface: "wan", IKE: "ikev2", Policy: model.PolicyStrong, Initiate: true}
		change(mine, theirs)
		x, y = l.add("ipsec_connection", "Branch", mine), b.add("ipsec_connection", "Office", theirs)
		key := map[string]string{"key": rand.Text()}
		l.want("PUT", "/api/sites/"+x+"/key", key)
		b.want("PUT", "/api/sites/"+y+"/key", key)
		up(l, x, y)
		return
	}
	drop := func(l *lab, x, y string) {
		l.Helper()
		l.remove(x)
		branch.of(l.T).remove(y)
	}
	// of the table of the rules, what is not of the Internet
	var inside []line
	for _, x := range table(townTable) {
		if (x.from == "lan" || x.from == "server") && (x.to == "server" || x.to == "gate.lan" || x.to == "gate.server") {
			inside = append(inside, x)
		}
	}

	t.Run("openvpn", func(t *testing.T) {
		l := gate.of(t)
		x, y := siteOver(l, gate4)
		clients := map[string]connection{}
		for id, name := range map[int]string{2: "bia", 3: "caio"} {
			in := "ip netns exec " + name + " "
			c := l.client(id, name, in)
			if !strings.HasPrefix(c.Source, router4) {
				t.Errorf("%s does not come from behind the router: %s", name, c.Source)
			}
			clients[name] = c
			ends[name] = end{"ubuntu", in, "tun0", "gate", c.IPv4, c.IPv6}
			defer delete(ends, name)
			// into the tunnel also for what it may not reach: around it, the refusal would be of somebody else
			l.run("ubuntu", "for r in 10.0.0.0/24 10.9.0.0/24 198.51.100.0/28; do ip -n "+name+" route replace $r dev tun0; done; for r in fd00:1::/64 fd00:9::/64 2001:db8:2::/64; do ip -n "+name+" -6 route replace $r dev tun0; done")
			l.serves(name, "")
		}
		lines := append(table(siteTable), inside...)
		for _, a := range []struct{ from, to string }{{"bia", "lan"}, {"bia", "server"}, {"caio", "server"}} {
			for family, source := range map[string]string{"4": clients[a.from].IPv4, "6": clients[a.from].IPv6} {
				for _, x := range table(a.from + " " + a.to + " " + family + " * " + a.to + " " + source) {
					if x.port == 22 && x.protocol == "tcp" {
						x.want = "open"
					}
					lines = append(lines, x)
				}
			}
		}
		l.all("tunnels of OpenVPN", l.follows(lines, []string{"lan", "server", "pc", "bia", "caio"}, []string{"lan", "server", "pc", "bia", "caio", "gate.lan", "gate.server"}))
		arrived := l.run("gate", "nft list set inet lab tunnel4; nft list set inet lab tunnel6")
		for from, others := range map[string][]string{"bia": {"pc", "caio", "gate.lan", "gate.server"}, "caio": {"lan", "pc", "bia", "gate.lan", "gate.server"}} {
			for _, to := range others {
				for _, v6 := range []bool{false, true} {
					if pair := address(from, v6) + " . " + address(to, v6); !strings.Contains(arrived, pair) {
						t.Errorf("%s to %s did not come through the tunnel, so its refusal proves nothing", from, address(to, v6))
					}
				}
			}
		}
		l.large("pc", "lan", "443", "3000")
		l.large("bia", "lan", "443", "3000")
		l.speed("OpenVPN")
		l.leaks(outage{firewall: "branch", from: "pc", observer: "ubuntu", card: "eth1.77", remotes: []string{"lan"}, port: "80",
			stop: "pkill openvpn; sleep 1; for d in $(ls /sys/class/net | grep ^ga-o); do ip link del $d; done"})
		up(l, x, y)
		l.leaks(outage{firewall: "gate", from: "lan", observer: "wan", card: "eth1", remotes: []string{"pc", "bia"}, port: "443",
			stop: "pkill openvpn; sleep 1; for d in $(ls /sys/class/net | grep -e ^ga-o -e ^tun-ga); do ip link del $d; done"})
		drop(l, x, y)
	})

	t.Run("published behind two", func(t *testing.T) { // the router and branch translate, each one once
		l := gate.of(t)
		l.listen("pc")
		if got := l.ask("wan", []try{{"", router4, 8443, "tcp"}, {"", router4, 8444, "tcp"}}); got[0] != "pc "+wan4 || got[1] != "silent" {
			t.Error(got)
		}
		if out := l.heard("pc"); strings.Count(out, "\n") != 0 || !strings.Contains(out, "10.9.0.2.443") {
			t.Error("the machine behind the two received: ", out)
		}
	})

	t.Run("ipsec", func(t *testing.T) {
		l := gate.of(t)
		x, y := ipsecOver(l, "peer", func(mine, theirs *model.IPsec) {
			mine.LocalID, mine.RemoteID, theirs.LocalID, theirs.RemoteID = "office.example", "branch.example", "branch.example", "office.example"
		})
		if out := l.run("gate", "conntrack -L -p udp 2>/dev/null | grep 'src="+router4+" ' | grep 'dport=4500'; true"); out == "" {
			t.Error("the two ends did not move to port 4500")
		}
		l.all("the tunnel of IPsec", l.follows(append(table(siteTable), inside...), []string{"lan", "server", "pc"}, []string{"lan", "server", "pc", "gate.lan", "gate.server"}))
		l.large("pc", "lan", "443", "3000")
		l.speed("IPsec")
		down := "pkill charon; sleep 1; for d in $(ls /sys/class/net | grep ^ga-s); do ip link del $d; done"
		l.leaks(outage{firewall: "branch", from: "pc", observer: "ubuntu", card: "eth1.77", remotes: []string{"lan"}, port: "80", stop: down})
		up(l, x, y)
		l.leaks(outage{firewall: "gate", from: "lan", observer: "wan", card: "eth1", remotes: []string{"pc"}, port: "443", stop: down})
		drop(l, x, y)
	})

	t.Run("wireguard", func(t *testing.T) {
		l, b := gate.of(t), branch.of(t)
		x, y := wireguard(l, b, &model.WireGuardSite{Local: local, Remote: []model.ID{"far"}, Address: "wan:address", Port: 51821, Enabled: true},
			&model.WireGuardSite{Local: []model.ID{"lan:network"}, Remote: remote, Gateway: "peer", GatewayPort: 51821, Enabled: true})
		up(l, x, y)
		if p := l.site(x).Peer; !strings.HasPrefix(p, router4+":") {
			t.Error("it does not come from behind the router: ", p)
		}
		l.all("the tunnel of WireGuard", l.follows(append(table(siteTable), inside...), []string{"lan", "server", "pc"}, []string{"lan", "server", "pc", "gate.lan", "gate.server"}))
		l.large("pc", "lan", "443", "3000")
		l.speed("WireGuard")
		// silence for longer than the keys are valid, at a router that forgets sooner than usual; then the office begins
		l.run("ubuntu", "sysctl -qw net.netfilter.nf_conntrack_udp_timeout=30 net.netfilter.nf_conntrack_udp_timeout_stream=40")
		time.Sleep(200 * time.Second)
		if got := l.ask("lan", []try{{"", address("pc", false), 80, "tcp"}}); got[0] != "pc "+lan4 {
			t.Error("after the silence: ", got)
		}
		l.run("ubuntu", "sysctl -qw net.netfilter.nf_conntrack_udp_timeout=30 net.netfilter.nf_conntrack_udp_timeout_stream=120")
		down := "for d in $(ls /sys/class/net | grep ^ga-w); do ip link del $d; done"
		l.leaks(outage{firewall: "branch", from: "pc", observer: "ubuntu", card: "eth1.77", remotes: []string{"lan"}, port: "80", stop: down})
		up(l, x, y)
		l.leaks(outage{firewall: "gate", from: "lan", observer: "wan", card: "eth1", remotes: []string{"pc"}, port: "443", stop: down})
		drop(l, x, y)
	})

	t.Run("the end that waits is behind the router", func(t *testing.T) {
		l, b := gate.of(t), branch.of(t)
		// for WireGuard another port outside than inside
		l.run("ubuntu", "nft add rule ip lab in iifname eth1 ip daddr "+router4+" udp dport { 500, 4500, 1195 } dnat to "+inner4+"; nft add rule ip lab in iifname eth1 ip daddr "+router4+" udp dport 40000 dnat to "+inner4+":51821")
		lan := []model.ID{"lan:network"}
		both := func(what string) {
			t.Helper()
			for from, to := range map[string]string{"pc": "lan", "lan": "pc"} {
				port := map[string]int{"pc": 443, "lan": 80}[from]
				if got := l.ask(from, []try{{"", address(to, false), port, "tcp"}, {"", address(to, true), port, "tcp"}}); got[0] != to+" "+address(from, false) || got[1] != to+" "+address(from, true) {
					t.Errorf("%s, from %s: %v", what, from, got)
				}
			}
		}
		x, y := wireguard(l, b, &model.WireGuardSite{Local: local, Remote: []model.ID{"far"}, Gateway: "peer", GatewayPort: 40000, Enabled: true},
			&model.WireGuardSite{Local: lan, Remote: remote, Address: "wan:address", Port: 51821, Enabled: true})
		up(l, x, y)
		both("WireGuard")
		drop(l, x, y)

		y = b.add("vpn_site", "Office", &model.Site{Role: model.SiteServer, Local: lan, Remote: remote, Protocol: "udp", Port: 1195, PublicHost: router4, Address: "wan:address", Enabled: true})
		x = l.add("vpn_site", "Branch", &model.Site{Role: model.SiteClient, Local: local, Remote: []model.ID{"far"}, Enabled: true})
		file := b.want("POST", "/api/sites/"+y+"/file", struct{}{})
		l.want("PUT", "/api/sites/"+x+"/file", map[string]string{"text": string(file)})
		up(l, x, y)
		both("OpenVPN")
		drop(l, x, y)

		x, y = ipsecOver(l, "peer", func(mine, theirs *model.IPsec) {
			mine.Initiate, theirs.Initiate = true, false
			mine.LocalID, mine.RemoteID, theirs.LocalID, theirs.RemoteID = "office.example", "branch.example", "branch.example", "office.example"
		})
		both("IPsec")
		drop(l, x, y)
	})

	t.Run("only IPv6 between the ends", func(t *testing.T) {
		l := gate.of(t)
		reach := func(what, outer string) {
			t.Helper()
			for _, v6 := range []bool{false, true} {
				if got := l.ask("pc", []try{{"", address("lan", v6), 443, "tcp"}}); got[0] != "lan "+address("pc", v6) {
					t.Errorf("%s: %v", what, got)
				}
			}
			if out := l.run("gate", outer); out == "" {
				t.Errorf("%s: it does not go over IPv6", what)
			}
		}
		x, y := siteOver(l, gate6)
		reach("OpenVPN", "conntrack -L -f ipv6 -p udp 2>/dev/null | grep 'src="+inner6+" ' | grep dport=1195; true")
		drop(l, x, y)
		x, y = ipsecOver(l, "peer6", func(_, _ *model.IPsec) {})
		reach("IPsec", "ip xfrm state | grep 'src "+inner6+" '; true")
		drop(l, x, y)

		x, y = wireguard(l, branch.of(t), &model.WireGuardSite{Local: local, Remote: []model.ID{"far"}, Address: "wan:address", Port: 51821, Enabled: true},
			&model.WireGuardSite{Local: []model.ID{"lan:network"}, Remote: remote, Gateway: "peer6", GatewayPort: 51821, Enabled: true})
		up(l, x, y)
		reach("WireGuard", "wg show all endpoints | grep -F '["+inner6+"]'; true")
		drop(l, x, y)

		l.edit("vpn", func(x any) { x.(*model.VPN).PublicHost = gate6 })
		l.run("ubuntu", "systemctl stop lab-vpn-bia lab-vpn-caio 2>/dev/null; true")
		l.client(2, "bia", "")
		var c connection // the one of before is on the list until the server gives it up
		l.until("the client comes over IPv6", 20*time.Second, func() bool {
			c = l.connections()["bia"]
			return strings.Contains(c.Source, "2001:db8:1::3")
		})
		if out := l.run("ubuntu", "curl -s -m 3 http://"+lan4+":443/; echo; curl -gs -m 3 http://["+lan6+"]:443/"); out != "lan "+c.IPv4+"\nlan "+c.IPv6 {
			t.Error(out)
		}
	})
}
