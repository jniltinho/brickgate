package render

import (
	"strings"
	"testing"

	"brickgate/internal/model"
)

func TestUsage(t *testing.T) {
	d, f := office(t)
	if got := Usage(d, f, 8e9); got != "" {
		t.Error("options of what is off:", got)
	}
	x := d.Index()["usage"].Data.(*model.Usage)
	*x = model.Usage{Enabled: true, Interfaces: []model.ID{"lan", "guests"}, KeepDays: 30}
	// two VLANs; the branch is behind a router of the LAN, and once more behind the guests
	want := `-i=eth0.10
-i=eth0.20
-m=10.0.0.0/24,10.0.20.0/24,10.20.0.0/16,fd00:1::/64,fd00:20:1::/64,fd00:20::/48
-w=127.0.0.1:3000
-W=0
-r=/run/brickgate-usage/redis.sock
-n=2
-d=/var/lib/brickgate-usage
--offline
--no-promisc
-B=not vlan
-x=16384
-X=131072
--limit-resources
`
	if got := Usage(d, f, 4e9); got != want {
		t.Errorf("got\n%s", got)
	}
	d.Index()["system"].Data.(*model.System).IPv6 = false
	if got := Usage(d, f, 2e9); strings.Contains(got, "::") || !strings.Contains(got, "-x=4096\n-X=32768\n") {
		t.Errorf("without IPv6, little memory:\n%s", got)
	}
	d.Index()["t3"].Data.(*model.Route).Enabled = false
	x.Interfaces = []model.ID{"wan"} // the address comes from DHCP
	if got := Usage(d, f, 2e9); !strings.Contains(got, "-m=198.51.100.0/24\n") {
		t.Errorf("DHCP:\n%s", got)
	}
	f.Addresses = nil
	if got := Usage(d, f, 2e9); !strings.Contains(got, "-m=127.0.0.0/8\n") {
		t.Errorf("no address yet:\n%s", got)
	}
}
