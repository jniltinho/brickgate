package render

import (
	"net/netip"
	"strings"
	"testing"

	"brickgate/internal/model"
)

func TestWireGuard(t *testing.T) {
	d, f := office(t)
	x := d.Index()["wireguard"].Data.(*model.WireGuard)
	x.PublicHost, x.DNS = "2001:db8::7", []netip.Addr{netip.MustParseAddr("10.0.0.3")}
	text, ok := WireGuardFile(d, f, "account:1", 0, "PRIVATE", "SERVER")
	want := `[Interface]
PrivateKey = PRIVATE
Address = 10.242.3.2/32, fd00:51::2/128
DNS = 10.0.0.3
MTU = 1420

[Peer]
PublicKey = SERVER
Endpoint = [2001:db8::7]:51820
AllowedIPs = 10.0.0.0/24, 10.242.3.1/32, fd00:1::/64, fd00:51::1/128
`
	if !ok || text != want {
		t.Errorf("file:\n%s", text)
	}
	if _, ok := WireGuardFile(d, f, "account:2", 1, "", ""); ok {
		t.Error("a file for an account without a profile")
	}
	d.Index()["p1"].Data.(*model.VPNProfile).Networks = []model.ID{model.Internet}
	if text, _ := WireGuardFile(d, f, "account:1", 0, "", ""); !strings.Contains(text, "AllowedIPs = 0.0.0.0/0, ::/0\n") {
		t.Errorf("not everything goes through the tunnel:\n%s", text)
	}
	if got := WireGuardServer(x, "KEY", []Peer{{"A", 0}, {"B", 9999}}); got != "[Interface]\nPrivateKey = KEY\nListenPort = 51820\n[Peer]\nPublicKey = A\nAllowedIPs = 10.242.3.2/32, fd00:51::2/128\n" {
		t.Errorf("server:\n%s", got)
	}
	d.Index()["p1"].Data.(*model.VPNProfile).Networks = []model.ID{"lan:network"}
	// both servers on: each address of an account is behind its own device
	d.Index()["vpn"].Data.(*model.VPN).Enabled = true
	f.Accounts["account:1"] = append(f.Accounts["account:1"], netip.MustParseAddr("10.242.2.2"))
	rules := Ruleset(d, f, false)
	for _, line := range []string{`iifname "wg-ga0" ip saddr 10.242.3.2 `, `iifname "tun-ga0" ip saddr 10.242.2.2 `, `oifname != "wg-ga0" ip daddr 10.242.3.0/24 `, `oifname != "tun-ga0" ip daddr 10.242.2.0/24 `} {
		if !strings.Contains(rules, line) {
			t.Errorf("no rule with %s", line)
		}
	}
	x.Enabled = false
	if rules := Ruleset(d, f, false); strings.Contains(rules, "udp dport 51820") || strings.Contains(rules, `oifname != "wg-ga0"`) {
		t.Error("the port stays open while WireGuard is off")
	}
}
