//go:build integration

package netlab

import "testing"

// The lab itself: without a ruleset everything passes, so what a ruleset blocks is blocked by it.
func TestLab(t *testing.T) {
	New(t)
	Listen(t, WAN, "80")
	Listen(t, WAN, "81")
	Listen(t, LAN, "80")
	check := func(when, ns, addr, port string, want bool) {
		t.Helper()
		if got := Connects(t, ns, addr, port); got != want {
			t.Errorf("%s: %s to %s port %s: connected=%v, want %v", when, ns, addr, port, got, want)
		}
	}
	for _, a := range []struct{ lan, wan string }{{LAN4, WAN4}, {LAN6, WAN6}} {
		Load(t, "")
		check("no ruleset", LAN, a.wan, "80", true)
		check("no ruleset", LAN, a.wan, "81", true)
		check("no ruleset", WAN, a.lan, "80", true)

		Load(t, `table inet t {
			chain c_forward {
				type filter hook forward priority filter; policy drop;
				ct state established,related accept
				iifname "lan0" oifname "wan0" tcp dport 80 accept
			}
		}`)
		check("allowed port", LAN, a.wan, "80", true)
		check("other port", LAN, a.wan, "81", false)
		check("from outside", WAN, a.lan, "80", false)
	}
}
