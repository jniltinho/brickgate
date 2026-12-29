package render

import (
	"flag"
	"maps"
	"net/netip"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"brickgate/internal/model"
)

var update = flag.Bool("update", false, "write the golden files")

// office is a firewall with a dynamic Internet interface, a VLAN and one of everything.
func office(t *testing.T) (*model.Document, Facts) {
	t.Helper()
	d := model.NewDocument()
	add := func(id model.ID, kind model.Kind, name string, data any) {
		d.Objects = append(d.Objects, model.Object{ID: id, Kind: kind, Name: name, Data: data})
	}
	prefix, addr := netip.MustParsePrefix, netip.MustParseAddr
	add("wan", "interface", "WAN", &model.Interface{Device: "eth1", Enabled: true,
		IPv4: model.Addressing{Mode: model.ModeDHCP, DefaultRoute: true}, IPv6: model.Addressing{Mode: model.ModeAuto, DefaultRoute: true}})
	add("lan", "interface", "LAN", &model.Interface{Device: "eth0", VLAN: 10, Enabled: true,
		IPv4: model.Addressing{Mode: model.ModeStatic, Address: prefix("10.0.0.1/24")}, IPv6: model.Addressing{Mode: model.ModeStatic, Address: prefix("fd00:1::1/64")}})
	add("off", "interface", "Off", &model.Interface{Device: "eth2", IPv4: model.Addressing{Mode: model.ModeStatic, Address: prefix("10.9.0.1/24")}})
	add("web", "host", "Web", &model.Host{IPv4: addr("10.0.0.10"), IPv6: addr("fd00:1::10")})
	add("phones", "range", "Phones", &model.Range{IPv4From: addr("10.0.0.100"), IPv4To: addr("10.0.0.150")})
	add("near", "range", "Near", &model.Range{IPv4From: addr("10.0.0.151"), IPv4To: addr("10.0.0.160")})
	add("some", "network_group", "Some", &model.NetworkGroup{Members: []model.ID{"near", "phones", "web"}})
	add("known", "dns_group", "Known", &model.DNSGroup{Hostname: "known.example"})
	add("one", "dns_host", "One", &model.DNSHost{Hostname: "known.example"})
	add("never", "dns_host", "Never", &model.DNSHost{Hostname: "never.example"})
	add("sip", "service", "SIP source", &model.Service{Protocol: "tcp_udp", Source: model.Ports{From: 5060, To: 5061}, Destination: model.Ports{From: 5060, To: 5060}})
	add("p8443", "service", "8443", &model.Service{Protocol: "tcp", Destination: model.Ports{From: 8443, To: 8443}})
	rule := func(id model.ID, action string, log bool, from, services, to []model.ID) {
		add(id, "rule", "", &model.Rule{Sources: from, Services: services, Destinations: to, Action: action, Log: log, Enabled: true})
	}
	ids := func(i ...model.ID) []model.ID { return i }
	rule("r1", "allow", false, ids("lan:network"), ids("svc:web", "svc:dns", "svc:ping"), ids(model.Internet))
	rule("r2", "reject", true, ids("some"), ids("sip", "svc:esp"), ids("known"))
	rule("r3", "drop", true, ids(model.Any), ids(model.AnyService), ids("wan:broadcast", "one"))
	rule("r4", "allow", false, ids("never", "off:network"), ids(model.AnyService), ids(model.Any)) // matches nothing now
	add("work", "time_period", "Work", &model.TimePeriod{Type: model.PeriodRecurring, Weekdays: []string{"mon", "wed"}, From: "08:00", To: "18:00"})
	add("gone", "time_period", "Gone", &model.TimePeriod{Type: model.PeriodSingle, Start: "2026-01-01T00:00", End: "2026-01-02T00:00"})
	rule("r5", "drop", true, ids("web"), ids("svc:ssh"), ids(model.Any))
	rule("r6", "allow", false, ids("web"), ids("svc:ssh"), ids(model.Any)) // its time is over
	d.Index()["r5"].Data.(*model.Rule).Period, d.Index()["r6"].Data.(*model.Rule).Period = "work", "gone"
	add("n1", "nat", "", &model.NAT{Type: "none", Source: "web", Service: model.AnyService, Destination: "known", Enabled: true})
	add("n2", "nat", "", &model.NAT{Type: "dnat", Source: model.Internet, Service: "p8443", Destination: "wan:address", NewDestination: "web", NewService: "svc:https", AutoRule: true, Log: true, Enabled: true})
	add("router", "host", "Router", &model.Host{IPv4: addr("10.0.0.254"), IPv6: addr("fd00:1::fe")})
	add("isp", "host", "ISP router", &model.Host{IPv4: addr("198.51.100.254")})
	add("branch", "network", "Branch", &model.Network{IPv4: prefix("10.20.0.0/16"), IPv6: prefix("fd00:20::/48")})
	add("bogon", "network", "Bogon", &model.Network{IPv4: prefix("203.0.113.0/24")})
	add("t1", "route", "", &model.Route{Type: "gateway", Network: "branch", Gateway: "router", Metric: 50, Enabled: true})
	add("t2", "route", "", &model.Route{Type: "blackhole", Network: "bogon", Enabled: true})
	add("t3", "route", "", &model.Route{Type: "gateway", Network: "bogon", Gateway: "isp", Enabled: true})
	add("t4", "route", "", &model.Route{Type: "interface", Network: "branch", Interface: "guests", Metric: 60, Enabled: true})
	add("plant", "network", "Plant", &model.Network{IPv4: prefix("10.30.0.0/16")})
	add("t5", "vpn_site", "Plant", &model.Site{Role: model.SiteServer, Slot: 3, Local: ids("lan:network"), Remote: ids("plant"), AutoRule: true, Enabled: true,
		Protocol: "udp", Port: 1195, PublicHost: "fw.example.com", Address: "wan:address"})
	add("partner", "network", "Partner", &model.Network{IPv4: prefix("10.40.0.0/16"), IPv6: prefix("fd00:40::/48")})
	add("t6", "ipsec_connection", "Partner", &model.IPsec{Slot: 2, Local: ids("lan:network"), Remote: ids("partner"), AutoRule: true, Enabled: true,
		Gateway: "isp", Interface: "wan", IKE: "ikev2", Policy: model.PolicyStrong})
	add("works", "network", "Works", &model.Network{IPv4: prefix("10.50.0.0/16"), IPv6: prefix("fd00:50::/48")})
	add("t7", "wireguard_site", "Works", &model.WireGuardSite{Slot: 4, Local: ids("lan:network"), Remote: ids("works"), AutoRule: true, Enabled: true,
		Key: "xTIBA5rboUvnH4htodjb6e697QjLERt1NAB4mZqp8Dg=", Gateway: "isp", GatewayPort: 51821, Address: "wan:address", Port: 51822})
	add("guests", "interface", "Guests", &model.Interface{Device: "eth0", VLAN: 20, MTU: 1400, Enabled: true,
		IPv4:       model.Addressing{Mode: model.ModeStatic, Address: prefix("10.0.20.1/24"), Gateway: netip.Addr{}},
		IPv6:       model.Addressing{Mode: model.ModeStatic, Address: prefix("fd00:20:1::1/64")},
		Additional: []model.ExtraAddress{{ID: "x", Name: "x", Address: prefix("10.0.20.9/24")}},
		Advertise:  true, AdvertiseDNS: []netip.Addr{addr("fd00:20:1::53")}})
	add("backup", "interface", "Backup", &model.Interface{Device: "eth3", Enabled: true, IPv6: model.Addressing{Mode: model.ModeDHCP}})
	add("m1", "masquerading", "", &model.Masquerading{Network: "lan:network", Interface: "wan", IPv4: true, Enabled: true})
	wg := d.Index()["wireguard"].Data.(*model.WireGuard)
	wg.Address = "wan:address"
	wg.Enabled, wg.PublicHost, wg.PoolIPv6 = true, "vpn.example", prefix("fd00:51::/64")
	add("p1", "vpn_profile", "Phones", &model.VPNProfile{Accounts: ids("account:1"), Networks: ids("lan:network"), AutoRule: true, Enabled: true})
	d.Index()["console"].Data.(*model.Console).Networks = ids("lan:network")
	d.Index()["advanced"].Data.(*model.Advanced).FTPHelper = true
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	return d, Facts{Counter: 1, Accounts: map[model.ID][]netip.Addr{"account:1": {addr("10.242.3.2"), addr("fd00:51::2")}}, Now: time.Date(2026, 12, 28, 12, 0, 0, 0, time.FixedZone("-03", -3*3600)),
		Addresses: map[string][]netip.Prefix{"eth1": {prefix("198.51.100.7/24"), prefix("2001:db8:5::7/64"), prefix("fe80::1/64")}},
		Names:     map[string][]netip.Addr{"known.example": {addr("192.0.2.1"), addr("192.0.2.3"), addr("2001:db8:7::1")}}}
}

// After a wanted change: go test ./internal/render -update, and read the difference. The lab loads these files.
func TestGolden(t *testing.T) {
	d, facts := office(t)
	networks := func() string {
		files, out := Network(d, facts), ""
		for _, name := range slices.Sorted(maps.Keys(files)) {
			out += "# " + name + "\n" + files[name]
		}
		return out
	}
	limits, _ := office(t)
	limits.Index()["n2"].Data.(*model.NAT).Limit = 10
	limits.Index()["r1"].Data.(*model.Rule).Log = true
	limits.Objects = append(limits.Objects,
		model.Object{ID: "inside", Kind: "network", Name: "inside", Data: &model.Network{IPv4: netip.MustParsePrefix("10.0.0.0/28")}},
		model.Object{ID: "outside", Kind: "network", Name: "outside", Data: &model.Network{IPv4: netip.MustParsePrefix("198.51.100.32/28")}},
		model.Object{ID: "l2", Kind: "nat", Data: &model.NAT{Type: "full", Source: model.Any, Service: "svc:smtp", Destination: "wan:address", NewSource: "lan:address", NewDestination: "web", AutoRule: true, Limit: 40, Enabled: true}},
		model.Object{ID: "l3", Kind: "nat", Data: &model.NAT{Type: "map_destination", Source: model.Any, Service: model.AnyService, Destination: "outside", MapTo: "inside", AutoRule: true, Limit: 50, Enabled: true}})
	for id, limit := range map[model.ID]uint16{"r1": 20, "l1": 30} {
		if id == "l1" { // with a period, both protocols and no log
			limits.Objects = append(limits.Objects, model.Object{ID: id, Kind: "rule", Data: &model.Rule{Sources: []model.ID{model.Any}, Services: []model.ID{"svc:dns"},
				Destinations: []model.ID{"web", "wan:address"}, Action: "allow", Period: "work", Enabled: true}})
		}
		limits.Index()[id].Data.(*model.Rule).Limit = limit
	}
	if err := limits.Validate(); err != nil {
		t.Fatal(err)
	}
	for file, render := range map[string]func() string{
		"testdata/limits.nft":  func() string { return Ruleset(limits, facts, false) },
		"testdata/open.nft":    func() string { return Ruleset(d, facts, false) },
		"testdata/closed.nft":  func() string { return Ruleset(d, facts, true) },
		"testdata/network.txt": networks,
	} {
		got := render()
		if again := render(); again != got {
			t.Fatal("the same configuration gives two different files")
		}
		if *update {
			if err := os.WriteFile(file, []byte(got), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if got != string(want) {
			t.Errorf("%s differs; got:\n%s", file, got)
		}
	}
}

func TestMerge(t *testing.T) {
	s := func(a, b string) span { return span{netip.MustParseAddr(a), netip.MustParseAddr(b)} }
	got := merge([]span{s("10.0.0.9", "10.0.0.9"), s("10.0.0.0", "10.0.0.7"), s("10.0.0.8", "10.0.0.8"), s("10.0.0.2", "10.0.0.3"), s("10.0.0.11", "10.0.0.11"),
		s("255.255.255.255", "255.255.255.255"), s("255.255.255.0", "255.255.255.255")})
	if want := []span{s("10.0.0.0", "10.0.0.9"), s("10.0.0.11", "10.0.0.11"), s("255.255.255.0", "255.255.255.255")}; !slices.Equal(got, want) {
		t.Errorf("got %v", got)
	}
	if got := portList([]model.Ports{{From: 65535, To: 65535}, {From: 80, To: 81}, {From: 82, To: 90}, {From: 85, To: 86}}); got != "{ 80-90, 65535 }" {
		t.Error(got)
	}
}

func TestConsoleAddresses(t *testing.T) {
	d, f := office(t)
	for _, x := range []struct {
		from []model.ID
		want []string
	}{
		{[]model.ID{"lan:network"}, []string{"10.0.0.1", "fd00:1::1"}},
		{[]model.ID{"phones"}, []string{"10.0.0.1"}},
		{[]model.ID{"never"}, nil}, // nobody near: every address
	} {
		d.Index()["console"].Data.(*model.Console).Networks = x.from
		got := ConsoleAddresses(d, f)
		if x.want == nil && len(got) <= 2 || x.want != nil && !slices.Equal(got, x.want) {
			t.Errorf("%v: %v", x.from, got)
		}
	}
}

// Without uplinks nothing differs (TestGolden); with them each default route has its place, and all lead to the Internet.
func TestUplinks(t *testing.T) {
	d, facts := office(t)
	i := d.Index()
	off := i["off"].Data.(*model.Interface)
	off.Enabled, off.IPv4.Gateway = true, netip.MustParseAddr("10.9.0.254")
	back := i["backup"].Data.(*model.Interface)
	back.IPv6.DefaultRoute = true
	up := i["uplinks"].Data.(*model.Uplinks)
	file := func(name string) string { return Network(d, facts)[NetworkPrefix+name+".network"] }

	up.Interfaces = []model.ID{"wan"}
	if strings.Contains(file("eth1"), "Metric") {
		t.Error("one uplink alone needs no metric")
	}
	up.Interfaces = []model.ID{"wan", "off", "backup"}
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"eth1": "RouteMetric=100", "eth2": "Gateway=10.9.0.254\nMetric=200", "eth3": "RouteMetric=300"} {
		if got := file(name); !strings.Contains(got, want) {
			t.Errorf("%s has no %q:\n%s", name, want, got)
		}
	}
	if strings.Count(file("eth1"), "RouteMetric=100") != 2 || strings.Contains(file("eth0.10"), "Metric=1") {
		t.Error("both families of an uplink have its metric, and no other interface")
	}
	up.Interfaces[0], up.Interfaces[1] = "off", "wan"
	if !strings.Contains(file("eth1"), "RouteMetric=200") || !strings.Contains(file("eth2"), "Metric=100") {
		t.Error("the order of the list decides")
	}

	rules := Ruleset(d, facts, false)
	for _, device := range []string{"eth1", "eth2"} { // r1 opens the way to the Internet through each
		if !strings.Contains(rules, `oifname "`+device+`" ip saddr 10.0.0.0-10.0.0.255 tcp dport`) {
			t.Errorf("no rule opens the Internet through %s:\n%s", device, rules)
		}
	}
	if !strings.Contains(rules, `iifname { "eth1", "eth2", "eth3" } fib saddr oifname != { "eth1", "eth2", "eth3" } goto`) {
		t.Error("an answer through an uplink that is not in use is no false address")
	}
	srcnat := rules[strings.Index(rules, "chain c_srcnat"):]
	first, second := strings.Index(srcnat, `oifname "eth1"`), strings.Index(srcnat, `oifname "eth2"`)
	if first < 0 || second < first {
		t.Errorf("m1 hides its network behind each uplink, its own first:\n%s", srcnat)
	}
}
