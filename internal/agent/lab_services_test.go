//go:build integration

package agent

import (
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go-astaro/internal/model"
	"go-astaro/internal/netlab"
	"go-astaro/internal/render"
)

// put writes a rendered file where its program reads it.
func put(t *testing.T, name, text string) string {
	t.Helper()
	if text == "" {
		t.Fatal("no configuration for " + name)
	}
	if err := os.WriteFile(name, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return name
}

func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for start := time.Now(); !ok(); time.Sleep(100 * time.Millisecond) {
		if time.Since(start) > 15*time.Second {
			t.Fatal(what)
		}
	}
}

func check(t *testing.T, p program) {
	t.Helper()
	if out, err := exec.Command("nsenter", append(append([]string{"--net=/run/netns/" + netlab.FW}, p.check...), p.file)...).CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", p.unit, err, out)
	}
}

func TestLabDNS(t *testing.T) {
	netlab.New(t)
	d := networks(t)
	i := d.Index()
	dns := i["dns"].Data.(*model.DNS)
	dns.Networks, dns.Forwarders = []model.ID{"admins"}, []netip.Addr{netip.MustParseAddr(netlab.WAN4)}
	d.Objects = append(d.Objects,
		model.Object{ID: "pc", Kind: "host", Name: "PC", Data: &model.Host{IPv4: netip.MustParseAddr("10.0.0.50"), IPv6: netip.MustParseAddr("fd00:1::50"), Names: []string{"pc.lan"}, Reverse: true}},
		model.Object{ID: "corp", Kind: "dns_route", Data: &model.DNSRoute{Domain: "corp.test", Servers: []netip.Addr{netip.MustParseAddr("203.0.113.3")}, Enabled: true}},
		model.Object{ID: "back", Kind: "dns_route", Data: &model.DNSRoute{Domain: "168.192.in-addr.arpa", Servers: []netip.Addr{netip.MustParseAddr("203.0.113.3")}, Enabled: true}})
	netlab.Run(netlab.WAN, "", "ip", "addr", "add", "203.0.113.3/24", "dev", "eth0")
	record := filepath.Join(t.TempDir(), "hosts")
	put(t, record, "192.0.2.10 www.example.com\n")
	serve := []string{"dnsmasq", "-k", "-R", "-h", "-u", "root", "-z", "--log-facility=-", "--pid-file="}
	netlab.Start(t, netlab.WAN, append(serve, "-a", netlab.WAN4, "--addn-hosts="+record, "--local-ttl=600")...)
	netlab.Start(t, netlab.WAN, append(serve, "-a", "203.0.113.3", "--address=/corp.test/192.0.2.20", "--ptr-record=9.1.168.192.in-addr.arpa,inner.corp.test")...)
	ask := func(ns, server string, question ...string) string {
		out, _ := netlab.Run(ns, "", append([]string{"host", "-W", "1", "-R", "1"}, append(question, server)...)...)
		return out
	}
	expect := func(part string, question ...string) {
		t.Helper()
		if out := ask(netlab.LAN, "10.0.0.1", question...); !strings.Contains(out, part) {
			t.Errorf("%v: %q is not in %s", question, part, out)
		}
	}
	run := func() *exec.Cmd {
		t.Helper()
		put(t, resolver.file, render.ServicesOf(d, render.Facts{}).DNS)
		check(t, resolver)
		netlab.Load(t, render.Ruleset(d, render.Facts{Counter: 1}, false))
		c := exec.Command("nsenter", "--net=/run/netns/"+netlab.FW, "unbound", "-d", "-p", "-c", resolver.file)
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		until(t, "unbound does not answer", func() bool { return strings.Contains(ask(netlab.LAN, "10.0.0.1", "pc.lan"), "10.0.0.50") })
		return c
	}
	stop := func(c *exec.Cmd) { _ = c.Process.Kill(); _ = c.Wait() }

	c := run()
	expect("192.0.2.10", "www.example.com")
	expect("fd00:1::50", "pc.lan")
	expect("pc.lan", "10.0.0.50")
	expect("192.0.2.20", "deep.corp.test")
	expect("inner.corp.test", "192.168.1.9")
	if out := ask(netlab.WAN, "203.0.113.1", "pc.lan"); strings.Contains(out, "10.0.0.50") || !strings.Contains(out, "timed out") {
		t.Errorf("another network: %s", out)
	}
	netlab.Load(t, "") // also without the packet filter
	if out := ask(netlab.WAN, "203.0.113.1", "pc.lan"); strings.Contains(out, "10.0.0.50") || !strings.Contains(out, "timed out") {
		t.Errorf("another network, by the resolver alone: %s", out)
	}
	// the cache holds what it knows until it is emptied, which is a new start
	put(t, record, "192.0.2.11 www.example.com\n")
	_ = exec.Command("pkill", "-HUP", "dnsmasq").Run()
	until(t, "the server outside has the new record", func() bool { return strings.Contains(ask(netlab.LAN, netlab.WAN4, "www.example.com"), "192.0.2.11") })
	expect("192.0.2.10", "www.example.com")
	stop(c)
	c = run()
	expect("192.0.2.11", "www.example.com")
	stop(c)

	// nothing here is signed as the root says: it is refused, but for the route that is marked
	dns.DNSSEC = true
	d.Index()["corp"].Data.(*model.DNSRoute).Unsigned = true
	c = run()
	expect("SERVFAIL", "www.example.com")
	expect("192.0.2.20", "deep.corp.test")
	stop(c)
	d.Index()["corp"].Data.(*model.DNSRoute).Unsigned = false
	c = run()
	expect("SERVFAIL", "deep.corp.test")
	stop(c)
}

func TestLabDHCP(t *testing.T) {
	netlab.New(t)
	d := networks(t)
	d.Index()["dns"].Data.(*model.DNS).Networks = []model.ID{"admins"}
	pool := &model.DHCPServer{Interface: "lan", From: netip.MustParseAddr("10.0.0.100"), To: netip.MustParseAddr("10.0.0.101"), Domain: "lan.test", Lease: 3600, Enabled: true}
	known := "02:00:00:00:00:42"
	vlan := &model.Interface{Device: "lan0", VLAN: 7, Enabled: true, IPv4: model.Addressing{Mode: model.ModeStatic, Address: netip.MustParsePrefix("10.0.7.1/24")}, IPv6: model.Addressing{Mode: model.ModeOff}}
	d.Objects = append(d.Objects,
		model.Object{ID: "pool", Kind: "dhcp_server", Name: "Pool", Data: pool},
		model.Object{ID: "vlan", Kind: "interface", Name: "Phones", Data: vlan},
		model.Object{ID: "phones", Kind: "dhcp_server", Name: "Phones", Data: &model.DHCPServer{Interface: "vlan", From: netip.MustParseAddr("10.0.7.100"), To: netip.MustParseAddr("10.0.7.110"), Lease: 600, Enabled: true}},
		// in the range: nobody else gets it
		model.Object{ID: "pc", Kind: "host", Name: "PC", Data: &model.Host{IPv4: netip.MustParseAddr("10.0.0.100"), DHCP: "pool", MACs: []string{known}}},
		model.Object{ID: "no", Kind: "rule", Data: &model.Rule{Sources: []model.ID{model.Any}, Services: []model.ID{"svc:any"}, Destinations: []model.ID{model.Any}, Action: "drop", Enabled: true}})
	netlab.Run(netlab.FW, "", "sh", "-ec", "ip link add link lan0 name lan0.7 type vlan id 7; ip addr add 10.0.7.1/24 dev lan0.7; ip link set lan0.7 up")
	netlab.Run(netlab.LAN, "", "sh", "-ec", "ip link add link eth0 name eth0.7 type vlan id 7; ip link set eth0.7 up")
	netlab.Load(t, render.Ruleset(d, render.Facts{Counter: 1}, false))
	for _, dir := range []string{"/run/kea", "/run/lock/kea", "/var/lib/kea", filepath.Dir(leaser.file)} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	script := put(t, filepath.Join(t.TempDir(), "said"), "#!/bin/sh\n[ \"$1\" = bound ] && echo \"$ip router=$router dns=$dns domain=$domain lease=$lease\"; true\n")
	_ = os.Chmod(script, 0o755)
	// get asks for an address as a card with this MAC address would
	get := func(card, mac string) string {
		t.Helper()
		netlab.Run(netlab.LAN, "", "ip", "link", "set", card, "address", mac)
		out, _ := netlab.Run(netlab.LAN, "", "udhcpc", "-i", card, "-n", "-q", "-f", "-t", "3", "-T", "1", "-s", script)
		for line := range strings.Lines(out) {
			if strings.HasPrefix(line, "10.") {
				return strings.TrimSpace(line)
			}
		}
		return ""
	}
	run := func() func() {
		t.Helper()
		put(t, leaser.file, render.ServicesOf(d, render.Facts{Addresses: map[string][]netip.Prefix{"lan0": nil, "lan0.7": nil}}).DHCP)
		check(t, leaser)
		c := exec.Command("nsenter", "--net=/run/netns/"+netlab.FW, "kea-dhcp4", "-c", leaser.file)
		c.Env = append(os.Environ(), "KEA_LOCKFILE_DIR=/run/lock/kea")
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
		return func() { _ = c.Process.Kill(); _ = c.Wait() }
	}
	stop := run()
	if got := get("eth0", known); got != "10.0.0.100 router=10.0.0.1 dns=10.0.0.1 domain=lan.test lease=3600" {
		t.Errorf("a known host: %q", got)
	}
	if got := get("eth0", "02:00:00:00:00:01"); !strings.HasPrefix(got, "10.0.0.101 ") {
		t.Errorf("a new client, although a rule drops everything: %q", got)
	}
	if got := get("eth0", "02:00:00:00:00:02"); got != "" {
		t.Errorf("the only address left belongs to a host: %q", got)
	}
	if got := get("eth0.7", "02:00:00:00:00:03"); !strings.HasPrefix(got, "10.0.7.100 ") {
		t.Errorf("a client of the VLAN: %q", got)
	}
	list, err := leases(render.LeasesFile, time.Now())
	if err != nil || len(list) != 3 || list[1].Address.String() != "10.0.0.101" || list[1].MAC != "02:00:00:00:00:01" || time.Until(list[1].Until) > time.Hour {
		t.Errorf("leases: %+v, %v", list, err)
	}
	stop()

	pool.KnownOnly, pool.To = true, netip.MustParseAddr("10.0.0.110")
	defer run()()
	if got := get("eth0", "02:00:00:00:00:04"); got != "" {
		t.Errorf("an unknown host: %q", got)
	}
	if got := get("eth0", known); !strings.HasPrefix(got, "10.0.0.100 ") {
		t.Errorf("a known host, when only they are served: %q", got)
	}
}

func TestLabTime(t *testing.T) {
	netlab.New(t)
	d := networks(t)
	d.Index()["ntp"].Data.(*model.NTP).Networks = []model.ID{"admins"}
	d.Index()["system"].Data.(*model.System).TimeServers = []string{netlab.WAN4}
	// the clock of this container is the one of the machine: chronyd is told not to touch it
	for ns, text := range map[string]string{netlab.WAN: "local stratum 5\nallow all\ncmdport 0\nbindcmdaddress /\npidfile /run/wan.pid\n",
		netlab.FW: render.ServicesOf(d, render.Facts{}).Time + "bindcmdaddress /\npidfile /run/fw.pid\n"} {
		name := put(t, "/etc/chrony/"+ns+".conf", text)
		if ns == netlab.FW {
			put(t, timer.file, render.ServicesOf(d, render.Facts{}).Time)
			check(t, timer)
		}
		netlab.Start(t, ns, "chronyd", "-x", "-d", "-u", "root", "-f", name)
	}
	netlab.Load(t, render.Ruleset(d, render.Facts{Counter: 1}, false))
	ask := func(ns, server string) bool { // one question of an NTP client
		out, failed := netlab.Run(ns, "", "python3", "-c", `
import socket, sys
s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM); s.settimeout(1)
s.sendto(b"\x23" + 47 * b"\0", (sys.argv[1], 123)); b = s.recv(100)
print(b[0] >> 6, b[1])`, server)
		return !failed && strings.HasPrefix(out, "0 6") // synchronised, one step after the server outside
	}
	until(t, "a client of the LAN gets the time", func() bool { return ask(netlab.LAN, "10.0.0.1") })
	if ask(netlab.WAN, "203.0.113.1") {
		t.Error("another network gets the time")
	}
	netlab.Load(t, "")
	if ask(netlab.WAN, "203.0.113.1") {
		t.Error("another network gets the time, by the server alone")
	}
}
