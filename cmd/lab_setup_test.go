//go:build integration

package cmd

import (
	"errors"
	"net/netip"
	"os/exec"
	"testing"

	"go-astaro/internal/model"
	"go-astaro/internal/netlab"
	"go-astaro/internal/render"
	"go-astaro/internal/service"
)

// What each choice of the setup lets through, with packets.
func TestLabSetup(t *testing.T) {
	netlab.New(t)
	for _, card := range []string{"lan0", "wan0"} { // the real ones are in the namespace of the firewall
		if out, err := exec.Command("ip", "link", "add", card, "type", "dummy").CombinedOutput(); err != nil {
			t.Fatalf("%s", out)
		}
	}
	for _, port := range []string{"80", "81"} {
		netlab.Listen(t, netlab.WAN, port)
		netlab.Listen(t, netlab.LAN, port)
	}
	if out, failed := netlab.Run(netlab.FW, "", "sh", "-ec", "ip route add default via "+netlab.WAN4+"; ip -6 route add default via "+netlab.WAN6); failed {
		t.Fatal(out)
	}
	netlab.Listen(t, netlab.FW, "4444")
	netlab.Listen(t, netlab.FW, "22")
	for _, x := range []struct{ inside, network, lan, outside, wan, own, seen string }{
		{"10.0.0.1/24", "10.0.0.0/24", netlab.LAN4, "203.0.113.1/24", netlab.WAN4, "203.0.113.1", "203.0.113.1"},
		{"fd00:1::1/64", "fd00:1::/64", netlab.LAN6, "2001:db8:1::1/64", netlab.WAN6, "2001:db8:1::1", netlab.LAN6},
	} {
		for rules, open := range map[string][2]bool{"web": {true, false}, "all": {true, true}, "none": {}} {
			in := service.Answers{User: "admin", Allow: x.network, Internal: "lan0", Address: x.inside, External: "wan0", ExternalAddress: x.outside, Gateway: x.wan, Rules: rules}
			edit, err := in.Configuration(nil)
			if err != nil {
				t.Fatal(err)
			}
			d := model.NewDocument()
			if err := errors.Join(edit(d), d.Validate()); err != nil {
				t.Fatal(err)
			}
			netlab.Load(t, render.Ruleset(d, render.Facts{Addresses: map[string][]netip.Prefix{
				"lan0": {netip.MustParsePrefix(x.inside)}, "wan0": {netip.MustParsePrefix(x.outside)}}, Counter: 1}, false))
			for i, port := range []string{"80", "81"} {
				want := ""
				if open[i] {
					want = "wan " + x.seen // IPv4 is translated
				}
				if got := netlab.Dial(t, netlab.LAN, "", x.wan, port); got != want {
					t.Errorf("%s, %s to %s: %q", rules, x.network, port, got)
				}
				if netlab.Connects(t, netlab.WAN, x.lan, port) {
					t.Errorf("%s: %s port %s is open from outside", rules, x.lan, port)
				}
			}
			for _, port := range []string{"4444", "22"} {
				if netlab.Connects(t, netlab.WAN, x.own, port) {
					t.Errorf("%s: port %s of the firewall is open from outside", rules, port)
				}
			}
			gate := netip.MustParsePrefix(x.inside).Addr().String()
			if !netlab.Connects(t, netlab.LAN, gate, "4444") || netlab.Connects(t, netlab.LAN, gate, "22") {
				t.Errorf("%s: from inside only the console is open", rules)
			}
		}
	}
}
