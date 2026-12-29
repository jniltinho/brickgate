//go:build integration

package agent

import (
	"net/netip"
	"strings"
	"testing"
	"time"

	"brickgate/internal/model"
	"brickgate/internal/netlab"
)

// Two providers in front of one server, on the real kernel: each is cut with the cable in, and each family alone.
func TestLabUplinks(t *testing.T) {
	netlab.New(t)
	sh := func(ns, script string) string {
		t.Helper()
		out, failed := netlab.Run(ns, "", "sh", "-ec", script)
		if failed {
			t.Fatalf("%s: %s", script, out)
		}
		return strings.TrimSpace(out)
	}
	// the providers are the two cards of "wan"; behind them is the Internet, a device of its own
	sh(netlab.WAN, `ip link add net0 type dummy; ip link set net0 up; ip addr add 198.18.0.1/24 dev net0; ip addr add 2001:db8:99::1/64 dev net0 nodad`)
	netlab.Second(t)
	sys := Linux{Prefix: netlab.Networkd(t), Inside: netlab.Inside(netlab.FW)}
	a, err := New(sys, t.TempDir(), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)

	d := networks(t)
	i := d.Index()
	first := i["wan"].Data.(*model.Interface)
	first.IPv4.Gateway, first.IPv6.Gateway = netip.MustParseAddr("203.0.113.2"), netip.MustParseAddr("2001:db8:1::2")
	static := func(address, gateway string) model.Addressing {
		return model.Addressing{Mode: model.ModeStatic, Address: netip.MustParsePrefix(address), Gateway: netip.MustParseAddr(gateway)}
	}
	d.Objects = append(d.Objects,
		model.Object{ID: "wan2", Kind: "interface", Name: "WAN 2", Data: &model.Interface{Device: "wan1", Enabled: true, IPv4: static("192.0.2.1/24", "192.0.2.2"), IPv6: static("2001:db8:2::1/64", "2001:db8:2::2")}},
		model.Object{ID: "r1", Kind: "rule", Data: &model.Rule{Sources: []model.ID{"lan:network"}, Services: []model.ID{"svc:http"}, Destinations: []model.ID{model.Internet}, Action: "allow", Enabled: true}},
		model.Object{ID: "m1", Kind: "masquerading", Data: &model.Masquerading{Network: "lan:network", Interface: "wan", IPv4: true, IPv6: true, Enabled: true}})
	*i["uplinks"].Data.(*model.Uplinks) = model.Uplinks{Enabled: true, Interfaces: []model.ID{"wan", "wan2"}, Failed: 3, Return: 10,
		Addresses: hosts("198.18.0.1", "2001:db8:99::1")}
	if _, err := a.Apply(1, d); err != nil {
		t.Fatal(err)
	}
	netlab.Listen(t, netlab.WAN, "80")
	seen := func(v6 bool) string {
		to := map[bool]string{false: "198.18.0.1", true: "2001:db8:99::1"}[v6]
		return strings.TrimPrefix(netlab.Dial(t, netlab.LAN, "", to, "80"), netlab.WAN+" ")
	}
	// becomes waits until the server sees new connections of a family with an address, and tells how long it took
	becomes := func(what string, v6 bool, want string) time.Duration {
		t.Helper()
		start := time.Now()
		for got := ""; ; time.Sleep(200 * time.Millisecond) {
			if got = seen(v6); got == want {
				return time.Since(start)
			}
			if time.Since(start) > 50*time.Second {
				t.Fatalf("%s: seen with %q instead of %q\n%+v\n%s", what, got, want, a.uplinks.status(),
					sh(netlab.FW, "ip route; ip -6 route; nft list ruleset | grep spoofed"))
			}
		}
	}
	one4, two4, one6, two6 := "203.0.113.1", "192.0.2.1", "2001:db8:1::1", "2001:db8:2::1"
	becomes("start", false, one4)
	becomes("start", true, one6)
	time.Sleep(2 * time.Second)
	for _, x := range a.uplinks.status().Uplinks { // also the one that is not in use, whose answers come by another card than the route says
		for _, f := range []*UplinkFamily{x.IPv4, x.IPv6} {
			if f == nil || !f.Works || len(f.Targets) != 1 || !f.Targets[0].Answers || f.Targets[0].Loss > 50 {
				t.Errorf("%s: %+v", x.ID, f)
			}
		}
	}

	// an address of the internal network that comes from a provider is still false
	spoofed := func() string {
		return sh(netlab.FW, "nft list counters table inet brickgate | grep -A1 'counter logged '")
	}
	before := spoofed()
	sh(netlab.WAN, "ip addr add 10.0.0.77/32 dev net0; ip route add 10.0.0.1/32 via 192.0.2.1; ping -c1 -W1 -I 10.0.0.77 10.0.0.1 || true; ip route del 10.0.0.1/32")
	if spoofed() == before {
		t.Error("a false address came in through the second uplink")
	}

	// the provider loses its way for IPv4 only; the cable stays
	sh(netlab.FW, `conntrack -I -p tcp -s 10.0.0.2 -d 198.18.0.1 --sport 4000 --dport 80 --src-nat 203.0.113.1 --state ESTABLISHED -t 300 >/dev/null 2>&1
		conntrack -I -p tcp -s 198.18.0.9 -d 203.0.113.1 --sport 4001 --dport 4444 --state ESTABLISHED -t 300 >/dev/null 2>&1`)
	block := func(ns4, dev string) string { return "nft add rule " + ns4 + " cut in iifname " + dev + " drop" }
	sh(netlab.WAN, `nft add table ip cut; nft 'add chain ip cut in { type filter hook prerouting priority -400; }'
		nft add table ip6 cut; nft 'add chain ip6 cut in { type filter hook prerouting priority -400; }'; `+block("ip", "eth0"))
	if took := becomes("the first provider fails", false, two4); took > 13*time.Second {
		t.Errorf("it took %v", took)
	}
	if got := seen(true); got != one6 {
		t.Errorf("IPv6 did not fail, and is seen with %q", got)
	}
	tracked := sh(netlab.FW, "conntrack -L 2>/dev/null")
	if strings.Contains(tracked, "sport=4000") || !strings.Contains(tracked, "sport=4001") {
		t.Errorf("only what was translated to the address of the last uplink ends:\n%s", tracked)
	}
	// a reload of networkd takes the route of others away: it is back at once
	sh(netlab.FW, "networkctl reconfigure wan0 wan1")
	becomes("networkd read its files", false, two4)

	sh(netlab.WAN, "nft flush chain ip cut in; "+block("ip6", "eth0"))
	becomes("the first provider fails for IPv6", true, two6)
	becomes("return", false, one4)
	// the second one fails, while IPv6 is there
	sh(netlab.WAN, "nft flush chain ip6 cut in; "+block("ip6", "eth1"))
	becomes("the second provider fails for IPv6", true, one6)
	if s := a.uplinks.status().Switches; len(s) != 4 {
		t.Errorf("the list: %+v", s)
	}

	// the agent stops: the route stays
	a.Close()
	if out := sh(netlab.FW, "ip route show default proto 201"); !strings.Contains(out, "dev wan0") {
		t.Errorf("without the agent: %q", out)
	}
}
