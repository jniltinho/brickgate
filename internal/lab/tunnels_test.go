//go:build lab

package lab

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"brickgate/internal/model"
)

const branch4, branch6 = "10.9.0.2", "fd00:9::2"

// office is a small firewall: its own networks, and the other side.
func office(lan4, lan6, wan4, wan6, far4, far6, gateway string) *model.Document {
	d := model.NewDocument()
	add := func(id string, kind model.Kind, name string, data any) {
		d.Objects = append(d.Objects, model.Object{ID: model.ID(id), Kind: kind, Name: name, Data: data})
	}
	fixed := func(a string) model.Addressing {
		return model.Addressing{Mode: model.ModeStatic, Address: netip.MustParsePrefix(a)}
	}
	add("lan", "interface", "LAN", &model.Interface{Device: "lan0", Enabled: true, IPv4: fixed(lan4), IPv6: fixed(lan6)})
	add("wan", "interface", "Internet", &model.Interface{Device: "wan0", Enabled: true, IPv4: fixed(wan4), IPv6: fixed(wan6)})
	add("nat", "interface", "Outside of the lab", &model.Interface{Device: "eth0", Enabled: true, IPv4: model.Addressing{Mode: model.ModeDHCP}})
	add("here", "network", "This computer", &model.Network{IPv4: netip.MustParsePrefix("10.0.2.0/24")})
	add("far", "network", "The other office", &model.Network{IPv4: netip.MustParsePrefix(far4), IPv6: netip.MustParsePrefix(far6)})
	add("peer", "host", "The other firewall", &model.Host{IPv4: netip.MustParseAddr(gateway)})
	add("mask", "masquerading", "", &model.Masquerading{Network: "lan:network", Interface: "wan", IPv4: true, IPv6: true, Enabled: true})
	i := d.Index()
	i["console"].Data.(*model.Console).Networks = []model.ID{"here"}
	i["shell"].Data.(*model.Shell).Networks = []model.ID{"here"}
	vpn := i["vpn"].Data.(*model.VPN)
	vpn.Enabled, vpn.PublicHost = true, strings.Split(wan4, "/")[0]
	add("home", "vpn_profile", "Home office", &model.VPNProfile{Accounts: []model.ID{model.Account(2)}, Networks: []model.ID{"lan:network"}, AutoRule: true, Enabled: true})
	return d
}

type siteStatus struct {
	State, Problem, Certificate, Peer string
	PublicKey                         string `json:"public_key"`
}

func (l *lab) site(id string) (x siteStatus) {
	var all []struct {
		ID string `json:"id"`
		siteStatus
	}
	b, _ := l.call("GET", "/api/sites", nil)
	_ = json.Unmarshal(b, &all)
	for _, s := range all {
		if s.ID == id {
			return s.siteStatus
		}
	}
	return
}

// change asks for one, and confirms it when it waits.
func (l *lab) change(method, path string, body any) string {
	l.Helper()
	var x struct {
		ID       string
		Revision struct {
			Number uint64
			State  string
		}
	}
	b := l.want(method, path, body)
	if err := json.Unmarshal(b, &x); err != nil || x.Revision.Number == 0 {
		l.Fatalf("%v: %s", err, b)
	}
	if out, code := l.call("POST", fmt.Sprintf("/api/revisions/%d/confirm", x.Revision.Number), struct{}{}); code/100 != 2 && x.Revision.State == "pending" {
		l.Fatalf("%s %s: %d %s", method, path, code, out)
	}
	return x.ID
}

func (l *lab) add(kind model.Kind, name string, data any) string {
	l.Helper()
	return l.change("POST", "/api/objects", map[string]any{"kind": kind, "name": name, "data": data})
}

func (l *lab) put(id string, kind model.Kind, name string, data any) {
	l.Helper()
	l.change("PUT", "/api/objects/"+id, map[string]any{"id": id, "version": l.version(id), "kind": kind, "name": name, "data": data})
}

// wireguard makes both ends of a connection, and gives each the public key of the other.
func wireguard(l, b *lab, mine, theirs *model.WireGuardSite) (x, y string) {
	l.Helper()
	x, y = l.add("wireguard_site", "Branch", mine), b.add("wireguard_site", "Office", theirs)
	l.until("both ends have a key", 20*time.Second, func() bool { return l.site(x).PublicKey != "" && b.site(y).PublicKey != "" })
	if l.site(x).State != "missing" {
		l.Errorf("without the key of the other end: %+v", l.site(x))
	}
	mine.Key, theirs.Key = b.site(y).PublicKey, l.site(x).PublicKey
	l.put(x, "wireguard_site", "Branch", mine)
	b.put(y, "wireguard_site", "Office", theirs)
	return
}

func (l *lab) version(id string) (n uint64) {
	l.Helper()
	var config struct{ Objects []model.Object }
	if err := json.Unmarshal(l.want("GET", "/api/config", nil), &config); err != nil {
		l.Fatal(err)
	}
	for _, o := range config.Objects {
		if string(o.ID) == id {
			n = o.Version
		}
	}
	return
}

func (l *lab) remove(id string) {
	l.Helper()
	l.change("DELETE", fmt.Sprintf("/api/objects/%s?version=%d", id, l.version(id)), nil)
}

// behindBranch makes the host of the other office, in a namespace of the machine wan with a card of its own.
func (l *lab) behindBranch() {
	l.Helper()
	l.run("wan", `systemctl stop lab-branch lab-pc 2>/dev/null
ip -n pc link set eth2 netns 1 2>/dev/null # a connection that never ended keeps the namespace, and the card in it, for minutes
ip netns del pc 2>/dev/null; for i in 1 2 3 4 5 6 7 8 9; do ip link show eth2 >/dev/null 2>&1 && break; sleep 1; done; set -e
ip netns add pc; ip link set eth2 netns pc
in="ip netns exec pc"
$in ip link set lo up; $in ip link set eth2 up
$in ip addr add 10.9.0.2/24 dev eth2; $in ip addr add fd00:9::2/64 dev eth2 nodad
$in ip route add default via 10.9.0.1; $in ip -6 route add default via fd00:9::1`)
}

// TestTunnels joins two machines with the package, as two offices do, and lets a computer with Ubuntu in.
func TestTunnels(t *testing.T) {
	gate := newLab(t, 4446, "gate", "lan", "wan", "branch", "ubuntu")
	branch := newLab(t, 4448, "gate", "lan", "wan", "branch", "ubuntu")
	var wait sync.WaitGroup
	wait.Go(func() {
		gate.host("lan", lan4, lan6, "10.0.0.1", "fd00:1::1")
		gate.run("lan", "ip route replace 10.9.0.0/24 via 10.0.0.1 dev eth1")
	})
	wait.Go(func() { // the host behind the second firewall; the first card of the machine is not used here
		gate.host("wan", wan4, wan6, gate4, gate6)
		gate.behindBranch()
		gate.run("wan", `systemctl reset-failed lab-branch 2>/dev/null || true
systemd-run -q --unit lab-branch ip netns exec pc python3 /tmp/web.py branch`)
	})
	wait.Go(func() {
		gate.purge("gate")
		gate.install("gate", office("10.0.0.1/24", "fd00:1::1/64", gate4+"/24", gate6+"/64", "10.9.0.0/24", "fd00:9::/64", "203.0.113.9"))
	})
	wait.Go(func() {
		branch.purge("branch")
		branch.install("branch", office("10.9.0.1/24", "fd00:9::1/64", "203.0.113.9/24", "2001:db8:1::9/64", "10.0.0.0/24", "fd00:1::/64", gate4))
	})
	wait.Wait()
	gate.signIn()
	branch.signIn()
	// a host whose gateway was away leaves by the card of VirtualBox for up to a minute, unless it hears from it
	for host, ping := range map[string]string{"lan": "ping -c 1 -W 1 fd00:1::1", "wan": "ip netns exec pc ping -c 1 -W 1 fd00:9::1"} {
		gate.until(host+" and its firewall", 30*time.Second, func() bool { _, err := gate.try(host, ping); return err == nil })
	}

	// both directions and families; the web servers say who asked, so a translated address is seen
	const both = "curl -s -m 2 http://%s/ || echo none; echo; curl -gs -m 2 http://[%s]/ || echo none"
	reach := func(l *lab, what string, want bool) {
		l.Helper()
		a, b := "none\n\nnone", "none\n\nnone"
		if want {
			a, b = "branch "+lan4+"\nbranch "+lan6, "lan "+branch4+"\nlan "+branch6
		}
		if got := l.run("lan", fmt.Sprintf(both, branch4, branch6)); got != a {
			l.Errorf("%s, from the LAN: %q, want %q", what, got, a)
		}
		if got := l.run("wan", "ip netns exec pc sh -c '"+fmt.Sprintf(both, lan4, lan6)+"'"); got != b {
			l.Errorf("%s, from the branch: %q, want %q", what, got, b)
		}
	}
	// what a machine between them would see
	wire := func(l *lab, filter string) {
		l.Helper()
		l.run("wan", `ip link set eth1 promisc on; rm -f /tmp/w; systemctl reset-failed lab-wire 2>/dev/null
systemd-run -q --unit lab-wire tcpdump -Z root -Uni eth1 -w /tmp/w; sleep 1`)
		reach(l, "while somebody listens", true)
		l.run("wan", "sleep 1; systemctl stop lab-wire")
		clear := l.run("wan", `tcpdump -nr /tmp/w 'net 10.0.0.0/24 or net 10.9.0.0/24 or net fd00::/16' 2>/dev/null | wc -l`)
		sealed := l.run("wan", `tcpdump -nr /tmp/w '`+filter+`' 2>/dev/null | wc -l`)
		l.Logf("on the wire: %s packets of the tunnel, %s in clear", sealed, clear)
		if clear != "0" || sealed == "0" {
			l.Errorf("in clear: %s, in the tunnel: %s", clear, sealed)
		}
	}
	up := func(l *lab, x, y string) {
		l.Helper()
		start := time.Now()
		for gate.site(x).State != "up" || branch.site(y).State != "up" {
			if time.Since(start) > 40*time.Second {
				l.Fatalf("no tunnel: %+v, %+v", gate.site(x), branch.site(y))
			}
			time.Sleep(500 * time.Millisecond)
		}
		l.Logf("up after %v", time.Since(start).Round(time.Second/10))
	}
	// a card of the LAN with a small MTU behind the tunnel: the other office has to hear of it. Taken back, the card has its usual one
	small := func(l *lab) {
		l.Helper()
		mtu := func(n uint16, want string) {
			l.Helper()
			l.edit("lan", func(x any) { x.(*model.Interface).MTU = n })
			if got := l.run("gate", "cat /sys/class/net/eth1/mtu"); got != want {
				l.Errorf("MTU %s, want %s", got, want)
			}
		}
		mtu(1300, "1300")
		l.until("the LAN again: the card goes off for a moment to change its MTU", 10*time.Second, func() bool {
			_, err := l.try("wan", "ip netns exec pc ping -c 1 -W 1 "+lan4)
			return err == nil
		})
		if out, err := l.try("wan", "ip netns exec pc ping -c 5 -i .3 -W 1 -M want -s 1322 "+lan4+" | grep ' bytes from "+lan4+"'"); err != nil {
			l.Error("a datagram larger than the MTU of the LAN is lost: ", out)
		}
		mtu(0, "1500")
	}
	lan, far := []model.ID{"lan:network"}, []model.ID{"far"}
	reach(gate, "without a tunnel", false)

	t.Run("openvpn", func(t *testing.T) {
		g, b := gate.of(t), branch.of(t)
		x := g.add("vpn_site", "Branch", &model.Site{Role: model.SiteServer, Local: lan, Remote: far, Protocol: "udp", Port: 1195, PublicHost: gate4, Address: "wan:address", AutoRule: true, Enabled: true})
		y := b.add("vpn_site", "Office", &model.Site{Role: model.SiteClient, Local: lan, Remote: far, AutoRule: true, Enabled: true})
		file := g.want("POST", "/api/sites/"+x+"/file", struct{}{})
		b.want("PUT", "/api/sites/"+y+"/file", map[string]string{"text": string(file)})
		up(g, x, y)
		reach(g, "OpenVPN", true)
		wire(g, "udp port 1195")
		small(g)
		g.remove(x)
		b.remove(y)
		reach(g, "OpenVPN deleted", false)
	})

	for name, change := range map[string]func(*model.IPsec){
		"ikev2 strong":      func(x *model.IPsec) { x.IKE, x.Policy = "ikev2", model.PolicyStrong },
		"ikev1 compatible":  func(x *model.IPsec) { x.IKE, x.Policy = "ikev1", model.PolicyCompatible },
		"ikev2 certificate": func(x *model.IPsec) { x.IKE, x.Policy, x.Auth = "ikev2", model.PolicyStrong, "certificate" },
	} {
		t.Run("ipsec "+name, func(t *testing.T) {
			g, b := gate.of(t), branch.of(t)
			mine := &model.IPsec{Local: lan, Remote: far, AutoRule: true, Enabled: true, Gateway: "peer", Interface: "wan", Initiate: true}
			change(mine)
			theirs := *mine
			theirs.Initiate = false
			byCertificate := mine.ByCertificate()
			if byCertificate { // each end shows its own only after it exists
				mine.Enabled, theirs.Enabled = false, false
			}
			x, y := g.add("ipsec_connection", "Branch", mine), b.add("ipsec_connection", "Office", &theirs)
			if byCertificate {
				g.until("the certificates", 20*time.Second, func() bool { return g.site(x).Certificate != "" && b.site(y).Certificate != "" })
				mine.Certificate, theirs.Certificate, mine.Enabled, theirs.Enabled = b.site(y).Certificate, g.site(x).Certificate, true, true
				g.put(x, "ipsec_connection", "Branch", mine)
				b.put(y, "ipsec_connection", "Office", &theirs)
			} else {
				key := map[string]string{"key": rand.Text()}
				g.want("PUT", "/api/sites/"+x+"/key", key)
				b.want("PUT", "/api/sites/"+y+"/key", key)
			}
			up(g, x, y)
			reach(g, "IPsec", true)
			wire(g, "esp or udp port 4500")
			if !byCertificate {
				small(g)
			}
			g.remove(x)
			b.remove(y)
			reach(g, "IPsec deleted", false)
		})
	}

	t.Run("wireguard", func(t *testing.T) {
		g, b := gate.of(t), branch.of(t)
		x, y := wireguard(g, b,
			&model.WireGuardSite{Local: lan, Remote: far, Address: "wan:address", Port: 51821, AutoRule: true, Enabled: true},
			&model.WireGuardSite{Local: lan, Remote: far, Gateway: "peer", GatewayPort: 51821, AutoRule: true, Enabled: true})
		up(g, x, y)
		reach(g, "WireGuard", true)
		wire(g, "udp port 51821")
		small(g)

		// another connection is made and taken away: what is open through this one goes on, after a pause of a second or two
		g.run("wan", `systemctl stop lab-open 2>/dev/null; systemctl reset-failed lab-open 2>/dev/null; rm -f /tmp/open
systemd-run -q --unit lab-open ip netns exec pc python3 -c "import socket; s = socket.create_server(('10.9.0.2', 7070)); c = s.accept()[0]; f = open('/tmp/open', 'wb', 0)
while d := c.recv(65536): f.write(d)"; sleep 1`)
		g.run("lan", `systemctl stop lab-open 2>/dev/null; systemctl reset-failed lab-open 2>/dev/null
systemd-run -q --unit lab-open python3 -c "import socket, time; c = socket.create_connection(('10.9.0.2', 7070))
while True: c.send(b'x' * 100); time.sleep(.1)"; sleep 1`)
		third := g.add("network", "A third office", &model.Network{IPv4: netip.MustParsePrefix("10.66.0.0/24")})
		z := g.add("wireguard_site", "Third", &model.WireGuardSite{Local: lan, Remote: []model.ID{model.ID(third)}, Address: "wan:address", Port: 51822, AutoRule: true, Enabled: true})
		time.Sleep(3 * time.Second)
		g.remove(z)
		g.remove(third)
		time.Sleep(3 * time.Second)
		if out := g.run("wan", "a=$(stat -c %s /tmp/open); sleep 2; b=$(stat -c %s /tmp/open); [ $a -gt 0 ] && [ $b -gt $a ] && echo goes on || echo $a $b"); out != "goes on" {
			g.Error("the open connection, after another one changed: ", out)
		}
		g.run("lan", "systemctl stop lab-open")

		// the branch gets another address; the office knows it by its key
		move := func(to string) {
			g.Helper()
			b.edit("wan", func(x any) {
				x.(*model.Interface).IPv4 = model.Addressing{Mode: model.ModeStatic, Address: netip.MustParsePrefix(to + "/24")}
			})
			start := time.Now()
			g.until("the office hears the branch from "+to, 60*time.Second, func() bool {
				_, err := g.try("lan", "curl -s -m 1 http://"+branch4+"/")
				return err == nil && strings.HasPrefix(g.site(x).Peer, to+":")
			})
			g.Logf("the branch at %s: after %v", to, time.Since(start).Round(time.Second/10))
		}
		move("203.0.113.19")
		reach(g, "the branch with another address", true)
		move("203.0.113.9")

		for _, m := range []string{"gate", "branch"} {
			g.powerCut(m)
			start := time.Now()
			g.until("the tunnel after a power cut of "+m, 2*time.Minute, func() bool {
				_, one := g.try("lan", "curl -s -m 1 http://"+branch4+"/")
				_, two := g.try("wan", "ip netns exec pc curl -gs -m 1 http://["+lan6+"]/")
				return one == nil && two == nil
			})
			g.Logf("%s after a power cut: the tunnel %v after the machine answers", m, time.Since(start).Round(time.Second/10))
			reach(g, "after a power cut of "+m, true)
		}
		g.signIn()
		b.signIn()
		g.remove(x)
		b.remove(y)
		reach(g, "WireGuard deleted", false)
	})

	t.Run("ubuntu", func(t *testing.T) {
		l := gate.of(t)
		client := string(l.want("POST", "/api/accounts/2/vpn-file", struct{}{}))
		l.run("ubuntu", `nmcli connection delete office away >/dev/null 2>&1; systemctl stop lab-vpn 2>/dev/null; systemctl reset-failed lab-vpn 2>/dev/null
printf '[keyfile]\nunmanaged-devices=interface-name:enp0s3\n' >/etc/NetworkManager/conf.d/99-lab.conf # cards are its own, as on a desktop
systemctl restart NetworkManager; for i in 1 2 3 4 5 6 7 8 9; do nmcli -t device | grep -q '^eth1:.*:unmanaged' || break; sleep 1; done; set -e
nmcli connection add type ethernet ifname eth1 con-name away ipv4.method manual ipv4.addresses 203.0.113.3/24 ipv4.gateway 203.0.113.1 ipv4.route-metric 900 ipv6.method manual ipv6.addresses 2001:db8:1::3/64 >/dev/null
nmcli connection up away >/dev/null
umask 077; cat >/tmp/office.ovpn <<'EOF'
`+client+`
EOF
printf 'bia\n`+l.password+`\n' >/tmp/client.pass`)
		defer l.run("ubuntu", "systemctl stop lab-vpn 2>/dev/null; nmcli connection delete office >/dev/null 2>&1; rm -f /tmp/office.ovpn /tmp/client.pass")
		arrives := func(how string) {
			l.Helper()
			l.until("Ubuntu reaches the LAN with "+how, 40*time.Second, func() bool {
				out, _ := l.try("ubuntu", "curl -s -m 2 http://"+lan4+"/ ; echo; curl -gs -m 2 http://["+lan6+"]/")
				a, b, _ := strings.Cut(out, "\n")
				return strings.HasPrefix(a, "lan 10.242.2.") && strings.HasPrefix(b, "lan fd")
			})
			if out := string(l.want("GET", "/api/vpn", nil)); !strings.Contains(out, `"username":"bia"`) || !strings.Contains(out, "203.0.113.3") {
				l.Error(how, out)
			}
			if out := l.run("ubuntu", "curl -s -m 2 http://"+lan4+":81/ >/dev/null && echo open; . /etc/os-release; echo $PRETTY_NAME; openvpn --version | head -n 1"); true {
				l.Logf("%s: %s", how, out)
			}
		}
		l.run("ubuntu", "systemd-run -q --unit lab-vpn openvpn --config /tmp/office.ovpn --auth-user-pass /tmp/client.pass")
		arrives("openvpn")
		l.run("ubuntu", "systemctl stop lab-vpn")
		if out := l.run("ubuntu", "curl -s -m 2 http://"+lan4+"/ || echo none"); out != "none" {
			l.Error("without the VPN: ", out)
		}
		// as the settings of the desktop do it: import the file, type the name and the password
		l.run("ubuntu", `nmcli connection import type openvpn file /tmp/office.ovpn >/dev/null && nmcli connection modify office +vpn.data username=bia
{ printf 'vpn.secrets.password:'; tail -n 1 /tmp/client.pass; } >/tmp/client.nm; nmcli connection up office passwd-file /tmp/client.nm; e=$?; rm -f /tmp/client.nm; exit $e`)
		arrives("NetworkManager")
	})
}

// TestUTM joins a machine with the package to the UTM 9 of docs/lab.md, which is set by hand as docs/console.md says. The
// first run makes the key, in the file that UTM_KEY names, for whoever types it there.
func TestUTM(t *testing.T) {
	file := os.Getenv("UTM_KEY")
	if file == "" {
		t.Skip("UTM_KEY is not set: it needs a UTM 9")
	}
	key, err := os.ReadFile(file)
	if os.IsNotExist(err) {
		key = []byte(rand.Text())
		err = os.WriteFile(file, key, 0o600)
	}
	if err != nil {
		t.Fatal(err)
	}
	plug := func(machine, card, network string) {
		t.Helper()
		if out, err := exec.Command("VBoxManage", "controlvm", "brickgate-"+machine, card, "intnet", network).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	plug("branch", "nic3", "utm-reference")
	plug("lan", "nic2", "utm-reference")
	t.Cleanup(func() {
		plug("branch", "nic3", "brickgate-lab-wan")
		plug("lan", "nic2", "brickgate-lab-lan")
	})
	l := newLab(t, 4448, "branch", "lan", "wan")
	// behind the UTM, in its VLAN 20; and behind the machine with the package
	l.run("lan", `systemctl stop lab-hello 2>/dev/null; ip netns exec pc ip link del guests 2>/dev/null; ip netns del pc 2>/dev/null; set -e
ip netns add pc; ip link set eth1 up; for i in 1 2 3 4 5 6 7 8 9; do ip link add link eth1 name guests type vlan id 20 && break; sleep 1; done # the one of before goes a little later
ip link set guests netns pc
in="ip netns exec pc"
$in ip link set lo up; $in ip link set guests up; $in ip addr add 10.20.0.2/24 dev guests; $in ip route add default via 10.20.0.1`)
	l.run("lan", "command -v tcpdump || apt-get -qq install -y tcpdump >/dev/null 2>&1; command -v tcpdump")
	l.run("wan", `systemctl stop lab-branch lab-hello 2>/dev/null; ip netns del pc 2>/dev/null; for i in 1 2 3 4 5 6 7 8 9; do ip link show eth2 >/dev/null 2>&1 && break; sleep 1; done; set -e
ip netns add pc; ip link set eth2 netns pc
in="ip netns exec pc"
$in ip link set lo up; $in ip link set eth2 up; $in ip addr add 10.9.0.2/24 dev eth2; $in ip route add default via 10.9.0.1`)
	for _, m := range []string{"lan", "wan"} {
		l.run(m, `systemctl reset-failed lab-hello 2>/dev/null; systemctl stop lab-hello 2>/dev/null; mkdir -p /tmp/hello; echo "`+m+`" >/tmp/hello/index.html
systemd-run -q --unit lab-hello ip netns exec pc python3 -m http.server 80 -d /tmp/hello`)
	}
	l.purge("branch")
	d := office("10.9.0.1/24", "fd00:9::1/64", "203.0.113.9/24", "2001:db8:1::9/64", "10.20.0.0/24", "fd00:20::/64", "203.0.113.1")
	d.Index()["far"].Data.(*model.Network).IPv6 = netip.Prefix{} // that end of the UTM has none
	l.install("branch", d)
	l.signIn()
	for from, gateway := range map[string]string{"lan": "10.20.0.1", "wan": "10.9.0.1"} { // the cards were just plugged
		l.until(from+" reaches its firewall", time.Minute, func() bool {
			_, err := l.try(from, "ip netns exec pc ping -c 1 -W 1 "+gateway)
			return err == nil
		})
	}
	x := &model.IPsec{Local: []model.ID{"lan:network"}, Remote: []model.ID{"far"}, AutoRule: true, Enabled: true, Gateway: "peer", Interface: "wan",
		Initiate: true, IKE: "ikev1", Policy: model.PolicyCompatible}
	id := l.add("ipsec_connection", "UTM", x)
	l.want("PUT", "/api/sites/"+id+"/key", map[string]string{"key": strings.TrimSpace(string(key))})

	check := func(what string) {
		l.Helper()
		l.until("the tunnel, "+what, 90*time.Second, func() bool { return l.site(id).State == "up" })
		l.run("lan", `ip link set eth1 promisc on; rm -f /tmp/w; systemctl reset-failed lab-wire 2>/dev/null
systemd-run -q --unit lab-wire tcpdump -Z root -Uni eth1 -w /tmp/w host 203.0.113.9; sleep 1`)
		for from, to := range map[string]string{"wan": "10.20.0.2 lan", "lan": "10.9.0.2 wan"} {
			address, answer, _ := strings.Cut(to, " ")
			if out := l.run(from, "ip netns exec pc curl -s -m 5 http://"+address+"/ || echo none"); out != answer {
				l.Errorf("%s, from %s: %q", what, from, out)
			}
		}
		l.run("lan", "sleep 1; systemctl stop lab-wire")
		sealed := l.run("lan", "tcpdump -nr /tmp/w 'esp or udp port 4500' 2>/dev/null | wc -l")
		clear := l.run("lan", "tcpdump -nr /tmp/w 'tcp' 2>/dev/null | wc -l")
		l.Logf("%s: %s packets of the tunnel, %s in clear; %s", what, sealed, clear, l.run("branch", "journalctl -b --no-pager -o cat | grep -oE '(initiating Main Mode|is initiating a Main Mode|selected proposal: (IKE|ESP).*|CHILD_SA .* established).*' | tail -4"))
		if sealed == "0" || clear != "0" {
			l.Errorf("%s: %s packets of the tunnel, %s in clear", what, sealed, clear)
		}
	}
	check("made by this end")
	x.Initiate = false
	l.change("PUT", "/api/objects/"+id, map[string]any{"id": id, "version": l.version(id), "kind": "ipsec_connection", "name": "UTM", "data": x})
	l.want("POST", "/api/sites/"+id+"/restart", struct{}{})
	check("made by the UTM")
}
