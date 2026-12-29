package model

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net/netip"
	"reflect"
	"slices"
	"strings"
	"testing"
)

var (
	addr   = netip.MustParseAddr
	prefix = netip.MustParsePrefix
)

func obj(id ID, kind Kind, name string, data any) Object {
	return Object{ID: id, Kind: kind, Name: name, Data: data}
}

// office is a valid configuration with one of everything.
func office(t *testing.T) *Document {
	t.Helper()
	d := NewDocument()
	for _, o := range []Object{
		obj("lan", "interface", "Internal", &Interface{Device: "eth0", Enabled: true,
			IPv4: Addressing{Mode: ModeStatic, Address: prefix("10.0.0.1/24")}, IPv6: Addressing{Mode: ModeStatic, Address: prefix("fd00:1::1/64")}, Advertise: true}),
		obj("wan", "interface", "External", &Interface{Device: "eth1", Enabled: true,
			IPv4:       Addressing{Mode: ModeStatic, Address: prefix("203.0.113.2/24"), Gateway: addr("203.0.113.1")},
			IPv6:       Addressing{Mode: ModeStatic, Address: prefix("2001:db8:1::2/64"), Gateway: addr("fe80::1")},
			Additional: []ExtraAddress{{"web", "web", prefix("203.0.113.3/24")}}}),
		obj("dmz", "interface", "DMZ", &Interface{Device: "eth0", VLAN: 20, Enabled: true, IPv4: Addressing{Mode: ModeStatic, Address: prefix("10.0.20.1/24")}}),
		obj("srv", "host", "Server", &Host{IPv4: addr("10.0.20.5"), IPv6: addr("fd00:20::5")}),
		obj("srv6", "host", "Server 6", &Host{IPv6: addr("fd00:20::6")}),
		obj("router", "host", "Router", &Host{IPv4: addr("10.0.0.254")}),
		obj("bound", "host", "Bound", &Host{IPv4: addr("198.51.100.7"), Interface: "wan"}),
		obj("branch", "network", "Branch", &Network{IPv4: prefix("10.9.0.0/24")}),
		obj("mapped", "network", "Mapped", &Network{IPv4: prefix("10.8.0.0/24")}),
		obj("small", "network", "Small", &Network{IPv4: prefix("10.7.0.0/28")}),
		obj("pcs", "range", "PCs", &Range{IPv4From: addr("10.0.0.10"), IPv4To: addr("10.0.0.99")}),
		obj("site", "dns_host", "Site", &DNSHost{Hostname: "www.example.com"}),
		obj("cdn", "dns_group", "CDN", &DNSGroup{Hostname: "cdn.example.com"}),
		obj("work", "time_period", "Work", &TimePeriod{Type: PeriodRecurring, Weekdays: []string{"mon", "fri"}, From: "08:00", To: "18:00"}),
		obj("once", "time_period", "Once", &TimePeriod{Type: PeriodSingle, Start: "2026-12-10T22:00", End: "2026-12-11T02:00"}),
		obj("inner", "network_group", "Inner", &NetworkGroup{Members: []ID{"pcs"}}),
		obj("outer", "network_group", "Outer", &NetworkGroup{Members: []ID{"inner", "srv"}}),
		obj("alt", "service", "Alt web", &Service{Protocol: "tcp", Destination: Ports{8000, 8010}}),
		obj("alt1", "service", "Alt one", &Service{Protocol: "tcp", Destination: Ports{8443, 8443}}),
		obj("apps", "service_group", "Apps", &ServiceGroup{Members: []ID{"alt", "svc:web"}}),
		obj("rt", "route", "", &Route{Type: "gateway", Network: "branch", Gateway: "router", Enabled: true}),
		obj("r1", "rule", "", &Rule{Sources: []ID{"outer", "lan:network"}, Services: []ID{"apps"}, Destinations: []ID{Internet}, Action: "allow", Enabled: true}),
		obj("r2", "rule", "", &Rule{Sources: []ID{Any}, Services: []ID{AnyService}, Destinations: []ID{"wan:address"}, Action: "drop"}),
		obj("n1", "nat", "", &NAT{Type: "dnat", Source: Any, Service: "svc:https", Destination: "wan:address:web", NewDestination: "srv", NewService: "alt1", AutoRule: true, Enabled: true}),
		obj("n2", "nat", "", &NAT{Type: "map_source", Source: "branch", Service: AnyService, Destination: Any, MapTo: "mapped", Enabled: true}),
		obj("m1", "masquerading", "", &Masquerading{Network: "lan:network", Interface: "wan", IPv4: true, Enabled: true}),
		obj("s1", "vpn_site", "Plant", &Site{Role: SiteServer, Local: []ID{"lan:network"}, Remote: []ID{"small"}, Protocol: "udp", Port: 1195, PublicHost: "fw.example.com", Address: "wan:address", Enabled: true}),
		obj("partner", "network", "Partner", &Network{IPv4: prefix("10.6.0.0/24")}),
		obj("i1", "ipsec_connection", "Partner", &IPsec{Local: []ID{"lan:network"}, Remote: []ID{"partner"}, Gateway: "bound", Interface: "wan", IKE: "ikev2", Policy: PolicyCustom, Enabled: true,
			Proposal: Proposal{"aes256", "sha256", "modp2048", 28800, "aes256gcm16", "", "", 3600}}),
		obj("works", "network", "Works", &Network{IPv4: prefix("10.5.0.0/24"), IPv6: prefix("fd00:5::/64")}),
		obj("w1", "wireguard_site", "Works", &WireGuardSite{Local: []ID{"lan:network"}, Remote: []ID{"works"}, Key: testKey, Gateway: "site", GatewayPort: 51821, Address: "wan:address", Port: 51821, AutoRule: true, Enabled: true}),
		obj("e1", "ips_exception", "", &IPSException{Sources: []ID{"small"}, Services: []ID{"alt"}, Destinations: []ID{"partner"}, Enabled: true}),
		obj("p1", "vpn_profile", "", &VPNProfile{Accounts: []ID{"account:1"}, Networks: []ID{"srv"}, Enabled: true}),
	} {
		if err := d.Put(o); err != nil {
			t.Fatal(err)
		}
	}
	get[Console](d, "console").Networks = []ID{"lan:network"}
	vpn := get[VPN](d, "vpn")
	vpn.Address = "wan:address"
	vpn.Enabled, vpn.PublicHost = true, "vpn.example.com"
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	return d
}

const testKey = "xTIBA5rboUvnH4htodjb6e697QjLERt1NAB4mZqp8Dg="

// second adds another connection by WireGuard.
func second(t *testing.T, d *Document, key string) *WireGuardSite {
	t.Helper()
	x := &WireGuardSite{Local: []ID{"lan:network"}, Remote: []ID{"other"}, Key: key, Address: "wan:address", Port: 51821, Enabled: true}
	for _, o := range []Object{{ID: "other", Kind: "network", Name: "Other", Data: &Network{IPv4: prefix("10.4.0.0/24")}}, {ID: "w2", Kind: "wireguard_site", Name: "Second", Data: x}} {
		if err := d.Put(o); err != nil {
			t.Fatal(err)
		}
	}
	return x
}

func get[T any](d *Document, id ID) *T { return d.Objects[d.index(id)].Data.(*T) }

func TestRefusals(t *testing.T) {
	rule := func(d *Document) *Rule { return get[Rule](d, "r1") }
	nat := func(d *Document) *NAT { return get[NAT](d, "n1") }
	for _, c := range []struct {
		name          string
		change        func(*Document)
		object, field string
		message       string
	}{
		// definitions
		{"host bits set", func(d *Document) { get[Network](d, "branch").IPv4 = prefix("192.0.2.10/24") }, "branch", "ipv4", "192.0.2.0/24"},
		{"duplicate name", func(d *Document) { d.Objects[d.index("srv6")].Name = "SERVER" }, "srv6", "name", "in use"},
		{"name of an automatic definition", func(d *Document) { d.Objects[d.index("srv")].Name = "internal (address)" }, "srv", "name", "automatic"},
		{"name of a predefined service", func(d *Document) { d.Objects[d.index("alt")].Name = "https" }, "alt", "name", "in use"},
		{"own address", func(d *Document) { get[Host](d, "srv").IPv4 = addr("203.0.113.3") }, "srv", "ipv4", "External [web] (Address)"},
		{"own IPv6 address", func(d *Document) { get[Host](d, "srv").IPv6 = addr("fd00:1::1") }, "srv", "ipv6", "Internal (Address)"},
		{"host without address", func(d *Document) { *get[Host](d, "srv") = Host{} }, "srv", "ipv4", "needed"},
		{"family in the wrong field", func(d *Document) { get[Host](d, "srv").IPv4 = addr("fd00::1") }, "srv", "ipv4", "not an IPv4"},
		{"range upside down", func(d *Document) { get[Range](d, "pcs").IPv4To = addr("10.0.0.1") }, "pcs", "ipv4_to", "before"},
		{"half a range", func(d *Document) { get[Range](d, "pcs").IPv4To = netip.Addr{} }, "pcs", "ipv4_to", "both ends"},
		{"host name", func(d *Document) { get[DNSHost](d, "site").Hostname = "a b" }, "site", "hostname", "host name"},
		{"group name", func(d *Document) { get[DNSGroup](d, "cdn").Hostname = "" }, "cdn", "hostname", "host name"},
		{"cycle", func(d *Document) { get[NetworkGroup](d, "inner").Members = []ID{"outer"} }, "inner", "members", "itself"},
		{"service cycle", func(d *Document) { get[ServiceGroup](d, "apps").Members = []ID{"apps"} }, "apps", "members", "itself"},
		{"group emptied under a rule", func(d *Document) {
			get[Rule](d, "r1").Sources = []ID{"inner"}
			get[NetworkGroup](d, "inner").Members = nil
		}, "r1", "sources", "empty"},
		{"invalid port range", func(d *Document) { get[Service](d, "alt").Destination = Ports{9, 8} }, "alt", "destination", "greater"},
		{"ports on ICMP", func(d *Document) { get[Service](d, "alt").Protocol = "icmp" }, "alt", "destination", "ports"},
		{"IP protocol without number", func(d *Document) { *get[Service](d, "alt") = Service{Protocol: "ip"} }, "alt", "number", "number"},
		{"missing reference", func(d *Document) { rule(d).Sources = []ID{"gone"} }, "r1", "sources", "does not exist"},
		{"reference of another class", func(d *Document) { rule(d).Sources = []ID{"alt"} }, "r1", "sources", "not a network"},
		// interfaces and routes
		{"tag in use", func(d *Document) { get[Interface](d, "dmz").VLAN = 0 }, "dmz", "vlan", "Internal"},
		{"device name", func(d *Document) { get[Interface](d, "dmz").Device = "eth0;x" }, "dmz", "device", "card"},
		{"overlapping networks", func(d *Document) { get[Interface](d, "dmz").IPv4.Address = prefix("10.0.0.129/25") }, "dmz", "ipv4", "Internal"},
		{"network as address", func(d *Document) { get[Interface](d, "dmz").IPv4.Address = prefix("10.0.20.0/24") }, "dmz", "ipv4", "host"},
		{"second gateway", func(d *Document) { get[Interface](d, "dmz").IPv4 = Addressing{Mode: ModeDHCP, DefaultRoute: true} }, "dmz", "ipv4", "External"},
		{"gateway out of reach", func(d *Document) { get[Interface](d, "wan").IPv4.Gateway = addr("192.0.2.1") }, "wan", "ipv4", "gateway"},
		{"advertised prefix", func(d *Document) { get[Interface](d, "lan").IPv6.Address = prefix("fd00:1::1/60") }, "lan", "advertise", "/64"},
		{"small MTU with IPv6", func(d *Document) { get[Interface](d, "lan").MTU = 1000 }, "lan", "mtu", "1280"},
		{"unreachable gateway", func(d *Document) { get[Host](d, "router").IPv4 = addr("192.0.2.1") }, "rt", "gateway", "no connected network"},
		{"gateway of the other family", func(d *Document) { get[Route](d, "rt").Gateway = "srv6" }, "rt", "gateway", "same family"},
		// packet filter
		{"firewall as source", func(d *Document) { rule(d).Sources = []ID{"lan:address"} }, "r1", "sources", "not filtered"},
		{"rule without service", func(d *Document) { rule(d).Services = nil }, "r1", "services", "at least one"},
		{"unknown action", func(d *Document) { rule(d).Action = "accept" }, "r1", "action", "action"},
		{"period without a day", func(d *Document) { get[TimePeriod](d, "work").Weekdays = nil }, "work", "weekdays", "at least one"},
		{"day that is repeated", func(d *Document) { get[TimePeriod](d, "work").Weekdays = []string{"mon", "mon"} }, "work", "weekdays", "repeated"},
		{"hour that does not exist", func(d *Document) { get[TimePeriod](d, "work").To = "24:00" }, "work", "to", "23:59"},
		{"hour in another form", func(d *Document) { get[TimePeriod](d, "work").From = "8:00" }, "work", "from", "23:59"},
		{"end before the start", func(d *Document) { x := get[TimePeriod](d, "once"); x.End = x.Start }, "once", "end", "not after"},
		{"date that does not exist", func(d *Document) { get[TimePeriod](d, "once").Start = "2026-02-30T10:00" }, "once", "start", "date"},
		{"type of a period", func(d *Document) { get[TimePeriod](d, "once").Type = "" }, "once", "type", "unknown"},
		{"network as period", func(d *Document) { rule(d).Period = "srv" }, "r1", "period", "not a time"},
		// translations
		{"target is a group", func(d *Document) { nat(d).NewDestination = "outer" }, "n1", "new_destination", "exactly one"},
		{"different protocol", func(d *Document) { get[Service](d, "alt1").Protocol = "udp" }, "n1", "new_service", "protocol"},
		{"range of new ports", func(d *Document) { nat(d).NewService = "alt" }, "n1", "new_service", "one port"},
		{"mixed families", func(d *Document) { nat(d).NewDestination = "srv6" }, "n1", "type", "family"},
		{"bound destination", func(d *Document) { nat(d).Destination = "bound" }, "n1", "destination", "bound"},
		{"Internet as translated destination", func(d *Document) { nat(d).Destination = Internet }, "n1", "destination", "bound"},
		{"missing new source", func(d *Document) { nat(d).Type = "full" }, "n1", "new_source", "needs it"},
		{"1:1 of different sizes", func(d *Document) { get[NAT](d, "n2").MapTo = "small" }, "n2", "map_to", "same size"},
		{"masquerading behind another interface", func(d *Document) { get[Masquerading](d, "m1").Address = "lan:address" }, "m1", "address", "not an address"},
		// access and VPN
		{"console closed to all", func(d *Document) { get[Console](d, "console").Networks = nil }, "console", "networks", "nobody"},
		{"name as allowed network", func(d *Document) {
			get[NetworkGroup](d, "inner").Members = []ID{"site"}
			get[Console](d, "console").Networks = []ID{"outer"}
		}, "console", "networks", "DNS name"},
		{"console open to any", func(d *Document) { get[Console](d, "console").Networks = []ID{Any} }, "console", "networks", "acknowledgement"},
		{"usage without an interface", func(d *Document) { get[Usage](d, "usage").Enabled = true }, "usage", "interfaces", "at least one"},
		{"usage of an interface that is off", func(d *Document) {
			*get[Usage](d, "usage") = Usage{Enabled: true, Interfaces: []ID{"lan"}, KeepDays: 30}
			get[Interface](d, "lan").Enabled = false
		}, "usage", "interfaces", "is off"},
		{"usage of an interface twice", func(d *Document) { get[Usage](d, "usage").Interfaces = []ID{"lan", "lan"} }, "usage", "interfaces", "twice"},
		{"usage of too many", func(d *Document) { get[Usage](d, "usage").Interfaces = slices.Repeat([]ID{"lan"}, 9) }, "usage", "interfaces", "at most 8"},
		{"usage kept for ever", func(d *Document) { get[Usage](d, "usage").KeepDays = 366 }, "usage", "keep_days", "365"},
		{"protection without a network", func(d *Document) { get[IPS](d, "ips").Enabled = true }, "ips", "networks", "at least one"},
		{"protection of every address", func(d *Document) { get[IPS](d, "ips").Networks = []ID{Internet} }, "ips", "networks", "every address"},
		{"protection of a name", func(d *Document) { get[IPS](d, "ips").Networks = []ID{"cdn"} }, "ips", "networks", "changes by itself"},
		{"unknown failure", func(d *Document) { get[IPS](d, "ips").Failure = "" }, "ips", "failure", "unknown"},
		{"group without an action", func(d *Document) { delete(get[IPS](d, "ips").Groups, "os") }, "ips", "groups", "needs an action"},
		{"unknown group of rules", func(d *Document) { get[IPS](d, "ips").Groups["x"] = IPSOff }, "ips", "groups", "unknown group"},
		{"changed rule without a number", func(d *Document) { get[IPS](d, "ips").Changed = []IPSChange{{0, IPSOff}} }, "ips", "changed", "number"},
		{"changed rule without an action", func(d *Document) { get[IPS](d, "ips").Changed = []IPSChange{{1, "drop"}} }, "ips", "changed", "unknown action"},
		{"changed rule twice", func(d *Document) { get[IPS](d, "ips").Changed = []IPSChange{{1, IPSOff}, {1, IPSWarn}} }, "ips", "changed", "twice"},
		{"too many changed rules", func(d *Document) { get[IPS](d, "ips").Changed = make([]IPSChange, 1001) }, "ips", "changed", "at most 1000"},
		{"events not kept", func(d *Document) { get[IPS](d, "ips").KeepDays = 0 }, "ips", "keep_days", "1 to"},
		{"exception without a source", func(d *Document) { get[IPSException](d, "e1").Sources = nil }, "e1", "sources", "at least one"},
		{"exception without a service", func(d *Document) { get[IPSException](d, "e1").Services = nil }, "e1", "services", "at least one"},
		{"exception without a destination", func(d *Document) { get[IPSException](d, "e1").Destinations = nil }, "e1", "destinations", "at least one"},
		{"exception of the firewall itself", func(d *Document) { get[IPSException](d, "e1").Sources = []ID{"wan:address"} }, "e1", "sources", "itself"},
		{"uplink twice", func(d *Document) { get[Uplinks](d, "uplinks").Interfaces = []ID{"wan", "wan"} }, "uplinks", "interfaces", "twice"},
		{"uplink that is no interface", func(d *Document) { get[Uplinks](d, "uplinks").Interfaces = []ID{"srv"} }, "uplinks", "interfaces", "not a interface"},
		{"one uplink", func(d *Document) { *get[Uplinks](d, "uplinks") = Uplinks{true, []ID{"wan"}, nil, 5, 60, false} }, "uplinks", "interfaces", "at least two"},
		{"impatient uplinks", func(d *Document) { get[Uplinks](d, "uplinks").Failed = 1 }, "uplinks", "failed", "2 to 60"},
		{"uplinks that return at once", func(d *Document) { get[Uplinks](d, "uplinks").Return = 5 }, "uplinks", "return", "10 to"},
		{"local address of the uplinks", func(d *Document) { get[Uplinks](d, "uplinks").Addresses = []netip.Addr{addr("fe80::1")} }, "uplinks", "addresses", "in the Internet"},
		{"own address of the uplinks", func(d *Document) { get[Uplinks](d, "uplinks").Addresses = []netip.Addr{addr("10.0.0.9")} }, "uplinks", "addresses", "Internal"},
		{"address of the uplinks twice", func(d *Document) {
			get[Uplinks](d, "uplinks").Addresses = []netip.Addr{addr("192.0.2.1"), addr("192.0.2.1")}
		}, "uplinks", "addresses", "twice"},
		{"four addresses of the uplinks", func(d *Document) {
			get[Uplinks](d, "uplinks").Addresses = []netip.Addr{addr("192.0.2.1"), addr("192.0.2.2"), addr("192.0.2.3"), addr("192.0.2.4")}
		}, "uplinks", "addresses", "up to three"},
		{"second gateway of which only one is an uplink", func(d *Document) {
			get[Uplinks](d, "uplinks").Interfaces = []ID{"wan", "lan"}
			get[Interface](d, "dmz").IPv4 = Addressing{Mode: ModeDHCP, DefaultRoute: true}
		}, "dmz", "ipv4", "uplinks"},
		{"usage not kept", func(d *Document) { get[Usage](d, "usage").KeepDays = 0 }, "usage", "keep_days", "1 to"},
		{"shell open to any", func(d *Document) { get[Shell](d, "shell").Networks = []ID{Internet} }, "shell", "networks", "acknowledgement"},
		{"pool over an interface", func(d *Document) { get[VPN](d, "vpn").PoolIPv4 = prefix("10.0.0.0/24") }, "vpn", "pool_ipv4", "Internal"},
		{"pool over a route", func(d *Document) { get[VPN](d, "vpn").PoolIPv4 = prefix("10.9.0.0/24") }, "vpn", "pool_ipv4", "Branch"},
		{"port of the console", func(d *Document) { v := get[VPN](d, "vpn"); v.Protocol, v.Port = "tcp", 4444 }, "vpn", "port", "Console"},
		{"profile without accounts", func(d *Document) { get[VPNProfile](d, "p1").Accounts = nil }, "p1", "accounts", "at least one"},
		{"tunnel to a network of its own", func(d *Document) { get[Site](d, "s1").Remote = []ID{"dmz:network"} }, "s1", "remote", "DMZ"},
		{"tunnel to any", func(d *Document) { get[Site](d, "s1").Remote = []ID{Any} }, "s1", "remote", "not a host or network"},
		{"tunnel to a connected host", func(d *Document) { get[Site](d, "s1").Remote = []ID{"router"} }, "s1", "remote", "Internal"},
		{"tunnel over a route", func(d *Document) { get[Site](d, "s1").Remote = []ID{"branch"} }, "s1", "remote", "Route 1"},
		{"tunnel over the pool", func(d *Document) { get[VPN](d, "vpn").PoolIPv4 = prefix("10.7.0.0/24") }, "s1", "remote", "of VPN server"},
		{"port of the VPN server", func(d *Document) { get[Site](d, "s1").Port = 1194 }, "s1", "port", "1194"},
		{"port of the console on a tunnel", func(d *Document) { x := get[Site](d, "s1"); x.Protocol, x.Port = "tcp", 4444 }, "s1", "port", "Console"},
		{"option in the public address", func(d *Document) { get[Site](d, "s1").PublicHost = "x\nup /bin/sh" }, "s1", "public_host", "needed"},
		{"card with the name of a tunnel", func(d *Document) { get[Interface](d, "dmz").Device = "ga-o1" }, "dmz", "device", "tunnel"},
		{"IPsec over the other tunnel", func(d *Document) { get[IPsec](d, "i1").Remote = []ID{"small"} }, "i1", "remote", "Plant"},
		{"gateway inside its tunnel", func(d *Document) { get[Network](d, "partner").IPv4 = prefix("198.51.100.0/24") }, "i1", "remote", "gateway itself"},
		{"gateway is a network", func(d *Document) { get[IPsec](d, "i1").Gateway = "branch" }, "i1", "gateway", "one address"},
		{"gateway with a name only", func(d *Document) { get[IPsec](d, "i1").Gateway = "site" }, "i1", "remote_id", "identity"},
		{"unknown gateway that is called", func(d *Document) {
			x := get[IPsec](d, "i1")
			x.Gateway, x.RemoteID, x.Initiate = "", "b.example.com", true
		}, "i1", "initiate", "only answer"},
		{"unknown gateway with IKEv1", func(d *Document) {
			x := get[IPsec](d, "i1")
			x.Gateway, x.RemoteID, x.IKE = "", "b.example.com", "ikev1"
		}, "i1", "ike", "address"},
		{"weak cipher that does not exist", func(d *Document) { get[IPsec](d, "i1").ESPEncryption = "3des" }, "i1", "esp_encryption", "list"},
		{"cipher without integrity", func(d *Document) { get[IPsec](d, "i1").ESPEncryption = "aes256" }, "i1", "esp_integrity", "list"},
		{"wildcard identity", func(d *Document) { get[IPsec](d, "i1").RemoteID = "%any" }, "i1", "remote_id", "identity"},
		{"tunnel on the port of IKE", func(d *Document) { get[Site](d, "s1").Port = 4500 }, "s1", "port", "Partner"},
		{"WireGuard that neither connects nor waits", func(d *Document) { x := get[WireGuardSite](d, "w1"); x.Gateway, x.Address = "", "" }, "w1", "gateway", "is needed"},
		{"WireGuard with a line for a key", func(d *Document) { get[WireGuardSite](d, "w1").Key = testKey + "\n" }, "w1", "key", "not a public key"},
		{"WireGuard with a short key", func(d *Document) { get[WireGuardSite](d, "w1").Key = "eHg=" }, "w1", "key", "not a public key"},
		{"WireGuard gateway without a port", func(d *Document) { get[WireGuardSite](d, "w1").GatewayPort = 0 }, "w1", "gateway_port", "needed"},
		{"WireGuard without a port", func(d *Document) { get[WireGuardSite](d, "w1").Port = 0 }, "w1", "port", "needed"},
		{"WireGuard on an address of another", func(d *Document) { get[WireGuardSite](d, "w1").Address = "srv" }, "w1", "address", "of the firewall"},
		{"WireGuard gateway inside its tunnel", func(d *Document) {
			get[WireGuardSite](d, "w1").Gateway = "bound"
			get[Network](d, "works").IPv4 = prefix("198.51.100.0/24")
		}, "w1", "remote", "gateway itself"},
		{"WireGuard over the other tunnel", func(d *Document) { get[WireGuardSite](d, "w1").Remote = []ID{"small"} }, "w1", "remote", "Plant"},
		{"WireGuard on the port of the VPN server", func(d *Document) { v := get[VPN](d, "vpn"); get[WireGuardSite](d, "w1").Port = v.Port }, "w1", "port", "VPN server"},
		{"WireGuard on the port of a tunnel", func(d *Document) { get[WireGuardSite](d, "w1").Port = 1195 }, "w1", "port", "Plant"},
		{"WireGuard on the port of IKE", func(d *Document) { get[WireGuardSite](d, "w1").Port = 500 }, "w1", "port", "Partner"},
		{"WireGuard on the port of another", func(d *Document) { second(t, d, "") }, "w2", "port", "Works"},
		{"WireGuard with the key of another", func(d *Document) { second(t, d, testKey).Port = 51822 }, "w2", "key", "same key"},
		{"limit out of range", func(d *Document) { rule(d).Limit = 10_001 }, "r1", "limit", "1 to 10000"},
		{"limit of a drop rule", func(d *Document) { rule(d).Action, rule(d).Limit = "drop", 1 }, "r1", "limit", "allows"},
		{"limit of a reject rule", func(d *Document) { rule(d).Action, rule(d).Limit = "reject", 1 }, "r1", "limit", "allows"},
		{"limit without TCP", func(d *Document) { rule(d).Services, rule(d).Limit = []ID{"svc:ipsec-ike"}, 1 }, "r1", "limit", "TCP"},
		{"limit of a source translation", func(d *Document) {
			*nat(d) = NAT{Type: "snat", Source: "lan:network", Service: AnyService, Destination: Internet, NewSource: "wan:address", AutoRule: true, Limit: 1}
		}, "n1", "limit", "destination"},
		{"limit of an exception", func(d *Document) {
			*nat(d) = NAT{Type: "none", Source: "lan:network", Service: AnyService, Destination: Internet, Limit: 1}
		}, "n1", "limit", "destination"},
		{"limit without the automatic rule", func(d *Document) { nat(d).AutoRule, nat(d).Limit = false, 1 }, "n1", "limit", "firewall rule"},
		{"settings missing", func(d *Document) { d.Objects = d.Objects[1:] }, "console", "", "missing"},
	} {
		d := office(t)
		c.change(d)
		var is Issues
		if !errors.As(d.Validate(), &is) || !slices.ContainsFunc(is, func(i Issue) bool {
			return i.Object == ID(c.object) && i.Field == c.field && strings.Contains(i.Message, c.message)
		}) {
			t.Errorf("%s: want %s.%s %q, got %v", c.name, c.object, c.field, c.message, is)
		}
	}
}

func TestAccepted(t *testing.T) {
	for name, change := range map[string]func(*Document){
		"any acknowledged": func(d *Document) { c := get[Console](d, "console"); c.Networks, c.AllowAny = []ID{Any}, true },
		"shell closed":     func(d *Document) { get[Shell](d, "shell").Networks = nil },
		"empty group, rule off": func(d *Document) {
			rl := get[Rule](d, "r1")
			rl.Sources, rl.Enabled = []ID{"inner"}, false
			get[NetworkGroup](d, "inner").Members = nil
			get[NetworkGroup](d, "outer").Members = []ID{"srv"}
		},
		"dual-stack to IPv4 only": func(d *Document) {
			n := get[NAT](d, "n1")
			n.Destination = "wan:address"
			get[Host](d, "srv").IPv6 = netip.Addr{}
		},
		"interface renamed": func(d *Document) { d.Objects[d.index("lan")].Name = "Office" },
		"gateway on a DHCP network": func(d *Document) {
			get[Interface](d, "dmz").IPv4 = Addressing{Mode: ModeDHCP}
			get[Host](d, "router").IPv4 = addr("192.0.2.1")
		},
		"both ends of a limit": func(d *Document) {
			get[Rule](d, "r1").Services, get[Rule](d, "r1").Limit = []ID{AnyService}, 10_000
			get[NAT](d, "n1").AutoRule, get[NAT](d, "n1").Limit = true, 1
		},
		"limit where only a part is TCP": func(d *Document) {
			get[Rule](d, "r1").Services, get[Rule](d, "r1").Limit = []ID{"svc:ipsec-ike", "svc:dns"}, 5
		},
		"point-to-point /31": func(d *Document) { get[Interface](d, "dmz").IPv4.Address = prefix("10.0.20.0/31") },
	} {
		d := office(t)
		change(d)
		if err := d.Validate(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	d := office(t)
	r := get[Rule](d, "r1")
	r.Sources, r.Destinations = []ID{"pcs"}, []ID{"srv6"}
	if w := d.Warnings(); len(w) != 1 || w[0].Object != "r1" || d.Validate() != nil {
		t.Errorf("an IPv4 source with an IPv6 destination is a warning, not an error: %v", w)
	}
	d = office(t)
	get[Site](d, "s1").Address = ""
	if w := d.Warnings(); len(w) != 1 || w[0].Object != "s1" || w[0].Field != "address" || d.Validate() != nil {
		t.Errorf("a server from before that is open everywhere is a warning, not an error: %v", w)
	}
	d = office(t)
	get[IPsec](d, "i1").IKEGroup = "modp1024"
	if w := d.Warnings(); len(w) != 1 || w[0].Object != "i1" {
		t.Errorf("a weak group is a warning: %v", w)
	}
	d = office(t)
	*get[Usage](d, "usage") = Usage{Enabled: true, Interfaces: []ID{"lan", "wan"}, KeepDays: 30}
	if w := d.Warnings(); len(w) != 1 || !strings.Contains(w[0].Message, "leads to the Internet") || d.Validate() != nil {
		t.Errorf("the interface outside is a warning: %v", w)
	}
	get[IPS](d, "ips").Networks = []ID{"branch"}
	for _, id := range []ID{"branch", "small", "alt"} { // of the protection, and of its exception
		d.Objects = slices.DeleteFunc(d.Objects, func(o Object) bool {
			return o.Kind == "vpn_site" || o.Kind == "route" || o.Kind == "nat" || o.ID == "apps" || o.Kind == "rule"
		})
		if err := d.Delete(id, d.Objects[d.index(id)].Version); err == nil || !strings.Contains(err.Error(), "uses") {
			t.Errorf("%s was deleted while in use: %v", id, err)
		}
	}
	if err := d.Delete("lan", d.Objects[d.index("lan")].Version); err == nil {
		t.Error("a watched interface was deleted")
	}
	if w := office(t).Warnings(); w != nil {
		t.Errorf("no warning expected: %v", w)
	}
}

// A document from before a settings object existed gets it, turned off, and one that lacks another is still refused.
func TestOlderDocument(t *testing.T) {
	d := office(t)
	d.Objects = slices.DeleteFunc(d.Objects, func(o Object) bool { return o.Kind == "usage" || o.Kind == "ips" || o.Kind == "remotelog" })
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	back := &Document{}
	if err := json.Unmarshal(b, back); err != nil || back.Validate() != nil || get[Usage](back, "usage").Enabled || get[RemoteLog](back, "remotelog").Enabled {
		t.Errorf("%v %v", err, back.Validate())
	}
	if x := get[IPS](back, "ips"); x.Enabled || x.Failure != IPSPass || x.Groups["servers"] != IPSWarn {
		t.Errorf("%+v", x)
	}
	if err := json.Unmarshal([]byte(`{"objects":[],"other":1}`), back); err == nil {
		t.Error("an unknown field was accepted")
	}
}

// The predefined services obey the rules of the others, and a new document only lacks who reaches the console.
func TestAutomatic(t *testing.T) {
	v := &validator{d: &Document{}, byID: map[ID]*Object{}, networks: map[ID]leaf{}}
	v.identities()
	v.issues = nil
	for _, o := range Predefined() {
		if s, ok := o.Data.(*Service); ok && o.ID != AnyService {
			v.service(o, s)
		}
		for _, r := range refs(o) {
			if v.byID[r.to] == nil {
				t.Errorf("%s: no service %s", o.Name, r.to)
			}
		}
	}
	if v.issues != nil {
		t.Error(v.issues)
	}
	var is Issues
	if errors.As(NewDocument().Validate(), &is); len(is) != 1 || is[0].Object != "console" {
		t.Errorf("a new document only lacks the networks of the console: %v", is)
	}
	d := office(t)
	for _, id := range []ID{Any, "svc:http", "lan:address"} {
		if err := d.Delete(id, 0); !errors.Is(err, ErrNotFound) {
			t.Errorf("%s cannot be deleted: %v", id, err)
		}
		if err := d.Put(obj(id, "host", "Mine", &Host{IPv4: addr("192.0.2.1")})); err == nil && d.Validate() == nil {
			t.Errorf("%s cannot be replaced", id)
		}
		d = office(t)
	}
	d.Objects[d.index("wan")].Name = "Uplink"
	if a := d.Automatics(); !slices.Contains(a, Automatic{"wan:address:web", "Uplink [web] (Address)"}) {
		t.Errorf("automatic definitions follow the interface's name: %v", a)
	}
}

func TestEdit(t *testing.T) {
	d := office(t)
	var is Issues
	if err := d.Delete("srv", 0); !errors.As(err, &is) || len(is) != 3 {
		t.Errorf("an object in use names its users (group, translation, profile): %v", err)
	}
	if err := d.Delete("wan", 0); !errors.As(err, &is) || !slices.ContainsFunc(is, func(i Issue) bool { return i.Object == "m1" && i.Name == "Masquerading rule 1" }) {
		t.Errorf("an interface used by masquerading or through its address cannot go: %v", err)
	}
	if err := d.Delete("vpn", 0); !errors.Is(err, ErrFixed) {
		t.Error(err)
	}
	if err := d.Delete("r2", 0); err != nil {
		t.Error(err)
	}
	stale := d.Objects[d.index("srv")]
	d.Objects[d.index("srv")].Version = 7
	if err := d.Put(stale); !errors.Is(err, ErrStale) {
		t.Errorf("an edit of an old version is refused: %v", err)
	}

	d = &Document{Objects: []Object{obj("a", "rule", "", &Rule{}), obj("h", "host", "H", &Host{}), obj("b", "rule", "", &Rule{}), obj("c", "rule", "", &Rule{})}}
	for _, c := range []struct {
		id   ID
		to   int
		want string
	}{{"c", 0, "cab"}, {"c", 1, "acb"}, {"a", 9, "cba"}} {
		if err := d.Move(c.id, c.to); err != nil {
			t.Fatal(err)
		}
		var got string
		for _, o := range d.Objects {
			if o.Kind == "rule" {
				got += string(o.ID)
			}
		}
		if got != c.want {
			t.Errorf("move %s to %d: %s, want %s", c.id, c.to, got, c.want)
		}
	}
}

func TestJSON(t *testing.T) {
	d := office(t)
	c := d.Clone()
	if !reflect.DeepEqual(d, c) {
		t.Error("a document survives its encoding")
	}
	for text, field := range map[string]string{
		`{"id":"x","kind":"host","data":{"ipv4":"10.0.0.300"}}`:            "ipv4",
		`{"id":"x","kind":"host","data":{"ipv5":"10.0.0.3"}}`:              "ipv5",
		`{"id":"x","kind":"service","data":{"destination":"99999"}}`:       "destination",
		`{"id":"x","kind":"interface","data":{"ipv4":{"modus":"static"}}}`: "ipv4",
		`{"id":"x","kind":"command","data":{}}`:                            "kind",
	} {
		var o Object
		var is Issues
		if err := json.Unmarshal([]byte(text), &o); !errors.As(err, &is) || is[0].Field != field {
			t.Errorf("%s: want an issue on %s, got %v", text, field, err)
		}
	}
}

func TestShell(t *testing.T) {
	key := "ssh-ed25519 " + base64.StdEncoding.EncodeToString(append([]byte("\x00\x00\x00\x0bssh-ed25519\x00\x00\x00\x20"), make([]byte, 32)...))
	with := func(user, key string) Shell {
		return Shell{Port: 22, Authorized: []AuthorizedKey{{User: user, Key: key}}}
	}
	for name, x := range map[string]struct {
		shell Shell
		field string
	}{
		"of before these settings": {Shell{Port: 22}, ""},
		"only keys":                {Shell{Port: 22, Root: "no", Keys: true}, ""},
		"off needs no way in":      {Shell{Port: 22, Root: "no", Off: true}, ""},
		"no way in":                {Shell{Port: 22, Root: "yes"}, "passwords"},
		"unknown":                  {Shell{Port: 22, Root: "maybe", Keys: true}, "root"},
		"a key":                    {with("ana", key+" ana at home"), ""},
		"two lines":                {with("ana", key+"\n"+key), "authorized"},
		"options":                  {with("ana", `command="sh" `+key), "authorized"},
		"another type inside":      {with("ana", strings.Replace(key, "ssh-ed25519", "ssh-rsa", 1)), "authorized"},
		"a path as user":           {with("../root", key), "authorized"},
	} {
		d := NewDocument()
		*d.Index()["shell"].Data.(*Shell) = x.shell
		got := ""
		var issues Issues
		errors.As(d.Validate(), &issues)
		for _, i := range issues {
			if i.Object == "shell" {
				got = i.Field
			}
		}
		if got != x.field {
			t.Errorf("%s: refused %q, want %q", name, got, x.field)
		}
	}
}

func TestPeerCertificate(t *testing.T) {
	make := func(bits int) string {
		k, err := rsa.GenerateKey(rand.Reader, bits)
		if err != nil {
			t.Fatal(err)
		}
		c := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "branch"}}
		der, err := x509.CreateCertificate(rand.Reader, c, c, &k.PublicKey, k)
		if err != nil {
			t.Fatal(err)
		}
		return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	}
	good := make(2048)
	key := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte("x")}))
	for text, want := range map[string]string{good: "", "": "", "x": "in PEM", good + key: "without its key", good + good: "alone", make(1024): "weak"} {
		d := office(t)
		x := get[IPsec](d, "i1")
		x.Auth, x.Certificate = "certificate", text
		x.Gateway, x.RemoteID, x.IKE, x.Initiate = "", "", "ikev1", false // the certificate says who it is
		err := d.Validate()
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%.60q: %v", text, err)
		}
	}
}

func TestRemoteLog(t *testing.T) {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	make := func(authority bool) string {
		c := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "log"}, IsCA: authority, BasicConstraintsValid: true}
		der, err := x509.CreateCertificate(rand.Reader, c, c, &k.PublicKey, k)
		if err != nil {
			t.Fatal(err)
		}
		return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	}
	ca := make(true)
	for _, x := range []struct {
		in   RemoteLog
		want string
	}{
		{RemoteLog{Port: 6514, Protocol: LogTLS}, ""},
		{RemoteLog{Enabled: true, Server: "log.example", Port: 6514, Protocol: LogTLS, CA: ca}, ""},
		{RemoteLog{Enabled: true, Server: "192.0.2.7", Port: 514, Protocol: LogTCP}, ""},
		{RemoteLog{Enabled: true, Server: "2001:db8::7", Port: 514, Protocol: LogUDP}, ""},
		{RemoteLog{Enabled: true, Port: 514, Protocol: LogTCP}, "not the name or the address"},
		{RemoteLog{Enabled: true, Server: "a b", Port: 514, Protocol: LogTCP}, "not the name or the address"},
		{RemoteLog{Server: "log.example", Protocol: LogTCP}, "a port from 1"},
		{RemoteLog{Port: 514, Protocol: "http"}, "the protocol is"},
		{RemoteLog{Port: 6514, Protocol: LogTLS, CA: "x"}, "in PEM"},
		{RemoteLog{Port: 6514, Protocol: LogTLS, CA: ca + ca}, "one certificate"},
		{RemoteLog{Port: 6514, Protocol: LogTLS, CA: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: []byte("x")}))}, "cannot be read"},
		{RemoteLog{Port: 6514, Protocol: LogTLS, CA: make(false)}, "not the certificate of an authority"},
		{RemoteLog{Port: 514, Protocol: LogTCP, CA: ca}, "only TLS"},
	} {
		d := office(t)
		*get[RemoteLog](d, "remotelog") = x.in
		err := d.Validate()
		if x.want == "" && err != nil || x.want != "" && (err == nil || !strings.Contains(err.Error(), x.want)) {
			t.Errorf("%+v: %v", x.in, err)
		}
	}
}
