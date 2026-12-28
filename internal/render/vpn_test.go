package render

import (
	"net/netip"
	"slices"
	"strings"
	"testing"

	"brickgate/internal/model"
)

func TestPrefixes(t *testing.T) {
	for _, c := range [][]string{
		{"10.0.0.0", "10.0.0.255", "10.0.0.0/24"},
		{"10.0.0.5", "10.0.0.9", "10.0.0.5/32", "10.0.0.6/31", "10.0.0.8/31"},
		{"0.0.0.0", "255.255.255.255", "0.0.0.0/0"},
		{"2001:db8::", "2001:db8::1:ffff", "2001:db8::/111"},
		{"255.255.255.254", "255.255.255.255", "255.255.255.254/31"},
	} {
		var got []string
		for _, p := range prefixes(span{netip.MustParseAddr(c[0]), netip.MustParseAddr(c[1])}) {
			got = append(got, p.String())
		}
		if !slices.Equal(got, c[2:]) {
			t.Errorf("%s-%s: %v", c[0], c[1], got)
		}
	}
}

func TestVPN(t *testing.T) {
	d := model.NewDocument()
	x := d.Index()["vpn"].Data.(*model.VPN)
	x.Enabled, x.PublicHost, x.PoolIPv4, x.PoolIPv6 = true, "vpn.example", netip.MustParsePrefix("10.9.0.0/29"), netip.MustParsePrefix("fd00:9::/64")
	x.DNS, x.Domain = []netip.Addr{netip.MustParseAddr("10.0.0.3")}, "office.example"
	d.Index()["console"].Data.(*model.Console).Networks = []model.ID{"lan"}
	d.Objects = append(d.Objects,
		model.Object{ID: "lan", Kind: "network", Name: "LAN", Data: &model.Network{IPv4: netip.MustParsePrefix("10.0.0.0/24"), IPv6: netip.MustParsePrefix("fd00:1::/64")}},
		model.Object{ID: "dmz", Kind: "network", Name: "DMZ", Data: &model.Network{IPv4: netip.MustParsePrefix("10.0.5.0/24")}},
		model.Object{ID: "p1", Kind: "vpn_profile", Name: "Office", Data: &model.VPNProfile{Accounts: []model.ID{"account:1"}, Networks: []model.ID{"lan"}, AutoRule: true, Enabled: true}},
		model.Object{ID: "p2", Kind: "vpn_profile", Name: "Servers", Data: &model.VPNProfile{Accounts: []model.ID{"account:1", "account:2"}, Networks: []model.ID{"dmz"}, Enabled: true}},
		model.Object{ID: "p3", Kind: "vpn_profile", Name: "All", Data: &model.VPNProfile{Accounts: []model.ID{"account:3"}, Networks: []model.ID{model.Any}, Enabled: true}},
		model.Object{ID: "r1", Kind: "rule", Data: &model.Rule{Sources: []model.ID{"account:2"}, Services: []model.ID{"svc:ssh"}, Destinations: []model.ID{"dmz"}, Action: "allow", Enabled: true}})
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	f := Facts{Counter: 1, Accounts: map[model.ID][]netip.Addr{}}
	for i := range Slots(x.Pool) {
		v4, v6 := SlotAddresses(x.Pool, i)
		f.Accounts[model.Account(uint(i+1))] = []netip.Addr{v4, v6}
	}
	if n := Slots(x.Pool); n != 5 { // .2 to .6 of a /29
		t.Errorf("%d places", n)
	}
	if v4, _ := SlotAddresses(x.Pool, 4); v4.String() != "10.9.0.6" {
		t.Errorf("last address: %s", v4)
	}
	if v4, _ := SlotAddresses(x.Pool, 5); v4.IsValid() {
		t.Error("an address outside the pool")
	}
	text := func(id model.ID) string {
		push, ok := VPNClient(d, f, id)
		if !ok {
			return "refused"
		}
		return strings.Join(push, "\n")
	}
	for id, c := range map[model.ID][2][]string{
		"account:1": {{"ifconfig-push 10.9.0.2 255.255.255.248", "ifconfig-ipv6-push fd00:9::2/64 fd00:9::1", `"route 10.0.0.0 255.255.255.0"`, `"route 10.0.5.0 255.255.255.0"`,
			`"route-ipv6 fd00:1::/64"`, `"dhcp-option DNS 10.0.0.3"`, `"dhcp-option DOMAIN office.example"`}, {"redirect"}},
		"account:2": {{`"route 10.0.5.0 255.255.255.0"`}, {"10.0.0.0", "route-ipv6"}},
		"account:3": {{`"redirect-gateway def1 ipv6"`}, {`"route `}},
		"account:4": {{"refused"}, nil}, // no profile
		"account:9": {{"refused"}, nil}, // no such account
	} {
		got := text(id)
		for _, w := range c[0] {
			if !strings.Contains(got, w) {
				t.Errorf("%s: no %q in\n%s", id, w, got)
			}
		}
		for _, w := range c[1] {
			if strings.Contains(got, w) {
				t.Errorf("%s: %q in\n%s", id, w, got)
			}
		}
	}
	rules := Ruleset(d, f, false)
	for _, w := range []string{
		`iifname "tun-ga0" ip saddr 10.9.0.2 ip daddr 10.0.0.0-10.0.0.255 accept`,
		`iifname "tun-ga0" ip6 saddr fd00:9::2 ip6 daddr fd00:1::-fd00:1::ffff:ffff:ffff:ffff accept`,
		`iifname "tun-ga0" ip saddr 10.9.0.3 ip daddr 10.0.5.0-10.0.5.255 tcp dport 22 accept`,
		"udp dport 1194 accept",
	} {
		if !strings.Contains(rules, w) {
			t.Errorf("no %q in\n%s", w, rules)
		}
	}
	if strings.Contains(rules, "ip saddr 10.9.0.4") || strings.Contains(Ruleset(d, f, true), "1194") {
		t.Error("a profile without the automatic rule, or a closed firewall, opened something")
	}
	x.Enabled = false
	if VPNServer(d, "/x") != "" || text("account:1") != "refused" || strings.Contains(Ruleset(d, f, false), "10.9.0.2") {
		t.Error("the server is off and still lets people in")
	}
}
