// Package sample makes the configuration of the reference size, for the tests: 600 networks, 200 services, 100 rules,
// VLANs and both families. Every name and address in it is invented or reserved for documentation.
package sample

import (
	"fmt"
	"net/netip"

	"go-astaro/internal/model"
)

// Document has its LAN on lan0 and its Internet on wan0, with the addresses of the packet lab.
func Document() *model.Document {
	d := model.NewDocument()
	add := func(id string, kind model.Kind, name string, data any) model.ID {
		d.Objects = append(d.Objects, model.Object{ID: model.ID(id), Kind: kind, Name: name, Data: data})
		return model.ID(id)
	}
	static := func(a, gateway string) model.Addressing {
		x := model.Addressing{Mode: model.ModeStatic, Address: netip.MustParsePrefix(a)}
		if gateway != "" {
			x.Gateway = netip.MustParseAddr(gateway)
		}
		return x
	}
	add("lan", "interface", "LAN", &model.Interface{Device: "lan0", Enabled: true, IPv4: static("10.0.0.1/24", ""), IPv6: static("fd00:1::1/64", "")})
	add("wan", "interface", "Internet", &model.Interface{Device: "wan0", Enabled: true, IPv4: static("203.0.113.1/24", "203.0.113.2"), IPv6: static("2001:db8:1::1/64", "2001:db8:1::2"),
		Additional: []model.ExtraAddress{{ID: "web", Name: "Web", Address: netip.MustParsePrefix("203.0.113.10/24")}}})
	vlans := []string{"Servers", "Offices", "Guests", "Voice", "Cameras", "Printers", "Laboratory", "Management"}
	for i, name := range vlans {
		add(fmt.Sprintf("v%d", i), "interface", name, &model.Interface{Device: "lan0", VLAN: uint16(10 * (i + 1)), Enabled: true,
			IPv4: static(fmt.Sprintf("10.%d.0.1/16", i+10), ""), IPv6: static(fmt.Sprintf("fd00:%d::1/64", i+10), "")})
	}
	var hosts, services []model.ID
	for i := range 480 {
		v := i % len(vlans)
		hosts = append(hosts, add(fmt.Sprintf("h%d", i), "host", fmt.Sprintf("%s host %03d", vlans[v], i),
			&model.Host{IPv4: netip.AddrFrom4([4]byte{10, byte(v + 10), byte(i>>8 + 1), byte(i)}), IPv6: netip.MustParseAddr(fmt.Sprintf("fd00:%d::1:%x", v+10, i))}))
	}
	for i := range 80 {
		hosts = append(hosts, add(fmt.Sprintf("n%d", i), "network", fmt.Sprintf("Partner network %02d", i),
			&model.Network{IPv4: netip.PrefixFrom(netip.AddrFrom4([4]byte{172, 20, byte(i), 0}), 24), IPv6: netip.MustParsePrefix(fmt.Sprintf("fd00:172:%x::/48", i))}))
	}
	var groups []model.ID
	for i := range 40 {
		groups = append(groups, add(fmt.Sprintf("g%d", i), "network_group", fmt.Sprintf("Group %02d", i), &model.NetworkGroup{Members: hosts[i*14 : i*14+14]}))
	}
	for i := range 180 {
		p := uint16(2000 + 10*i)
		services = append(services, add(fmt.Sprintf("s%d", i), "service", fmt.Sprintf("Application %03d", i),
			&model.Service{Protocol: []string{"tcp", "udp", "tcp_udp"}[i%3], Destination: model.Ports{From: p, To: p + uint16(i%4)}}))
	}
	for i := range 20 {
		services = append(services, add(fmt.Sprintf("sg%d", i), "service_group", fmt.Sprintf("Applications %02d", i), &model.ServiceGroup{Members: services[i*9 : i*9+9]}))
	}
	add("web", "rule", "", &model.Rule{Sources: []model.ID{"lan:network"}, Services: []model.ID{"svc:web", "svc:dns"}, Destinations: []model.ID{model.Internet}, Action: "allow", Log: true, Enabled: true, Group: "Internet"})
	for i := range 99 {
		add(fmt.Sprintf("r%d", i), "rule", "", &model.Rule{Sources: []model.ID{groups[i%40]}, Services: []model.ID{services[i*2], services[180+i%20]},
			Destinations: []model.ID{groups[(i+7)%40], hosts[i*5]}, Action: []string{"allow", "allow", "allow", "drop", "reject"}[i%5], Log: i%4 == 0, Enabled: i%9 != 0, Group: vlans[i%len(vlans)]})
	}
	add("m0", "masquerading", "", &model.Masquerading{Network: "lan:network", Interface: "wan", IPv4: true, Enabled: true})
	for i := range 10 {
		add(fmt.Sprintf("d%d", i), "nat", "", &model.NAT{Type: "dnat", Source: model.Internet, Service: services[i], Destination: "wan:address:web", NewDestination: hosts[i*8], AutoRule: true, Enabled: true, Group: "Published"})
	}
	add("work", "time_period", "Working hours", &model.TimePeriod{Type: model.PeriodRecurring, Weekdays: []string{"mon", "tue", "wed", "thu", "fri"}, From: "08:00", To: "18:00"})
	add("move", "time_period", "Move of the office", &model.TimePeriod{Type: model.PeriodSingle, Start: "2040-05-10T22:00", End: "2040-05-11T02:00"})
	d.Index()["r0"].Data.(*model.Rule).Period = "work"
	d.Index()["console"].Data.(*model.Console).Networks = []model.ID{"lan:network"}
	return d
}
