package model

import (
	"net/netip"
	"strings"
	"testing"
)

func TestServices(t *testing.T) {
	addr, prefix := netip.MustParseAddr, netip.MustParsePrefix
	make := func() *Document {
		d := NewDocument()
		d.Index()["console"].Data.(*Console).Networks = []ID{"net"}
		d.Objects = append(d.Objects,
			Object{ID: "net", Kind: "network", Name: "Net", Data: &Network{IPv4: prefix("10.0.0.0/24")}},
			Object{ID: "low", Kind: "network", Name: "Low", Data: &Network{IPv4: prefix("0.0.0.0/1")}},
			Object{ID: "high", Kind: "range", Name: "High", Data: &Range{IPv4From: addr("128.0.0.0"), IPv4To: addr("255.255.255.255")}},
			Object{ID: "both", Kind: "network_group", Name: "Both", Data: &NetworkGroup{Members: []ID{"low", "high"}}},
			Object{ID: "lan", Kind: "interface", Name: "LAN", Data: &Interface{Device: "lan0", Enabled: true, IPv4: Addressing{Mode: ModeStatic, Address: prefix("10.0.0.1/24")}, IPv6: Addressing{Mode: ModeOff}}},
			Object{ID: "wan", Kind: "interface", Name: "WAN", Data: &Interface{Device: "wan0", Enabled: true, IPv4: Addressing{Mode: ModeDHCP}, IPv6: Addressing{Mode: ModeOff}}},
			Object{ID: "pool", Kind: "dhcp_server", Name: "Pool", Data: &DHCPServer{Interface: "lan", From: addr("10.0.0.100"), To: addr("10.0.0.200"), Lease: 86400, Enabled: true}},
			Object{ID: "pc", Kind: "host", Name: "PC", Data: &Host{IPv4: addr("10.0.0.120"), DHCP: "pool", MACs: []string{"02:00:00:00:00:01"}, Names: []string{"pc.lan"}, Reverse: true}},
			Object{ID: "other", Kind: "host", Name: "Other", Data: &Host{IPv4: addr("10.0.0.121")}},
			Object{ID: "inner", Kind: "dns_route", Data: &DNSRoute{Domain: "corp.example", Servers: []netip.Addr{addr("10.0.0.5")}, Enabled: true}})
		return d
	}
	if err := make().Validate(); err != nil {
		t.Fatal(err)
	}
	pool := func(f func(*DHCPServer)) func(Index) { return func(i Index) { f(i["pool"].Data.(*DHCPServer)) } }
	host := func(id ID, f func(*Host)) func(Index) { return func(i Index) { f(i[id].Data.(*Host)) } }
	open := "a resolver that answers everyone"
	for want, change := range map[string]func(Index){
		open:                                  func(i Index) { i["dns"].Data.(*DNS).Networks = []ID{Any} },
		open + " ":                            func(i Index) { i["dns"].Data.(*DNS).Networks = []ID{Internet} },
		open + "  ":                           func(i Index) { i["dns"].Data.(*DNS).Networks = []ID{"both"} },
		"a time server that answers everyone": func(i Index) { i["ntp"].Data.(*NTP).Networks = []ID{"low", "high"} },
		"it would ask itself":                 func(i Index) { i["dns"].Data.(*DNS).Forwarders = []netip.Addr{addr("10.0.0.1")} },
		"it would ask itself ":                func(i Index) { i["inner"].Data.(*DNSRoute).Servers = []netip.Addr{addr("127.0.0.1")} },
		"not inside a network":                pool(func(x *DHCPServer) { x.To = addr("10.0.1.5") }),
		"address of the network or of its broadcast": pool(func(x *DHCPServer) { x.To = addr("10.0.0.255") }),
		"which is LAN (Address)":                     pool(func(x *DHCPServer) { x.From = addr("10.0.0.1") }),
		"gets its own address by DHCP":               pool(func(x *DHCPServer) { x.Interface = "wan" }),
		"from 10 minutes to 30 days":                 pool(func(x *DHCPServer) { x.Lease = 599 }),
		"at most two name servers":                   pool(func(x *DHCPServer) { x.DNS = []netip.Addr{addr("10.0.0.2"), addr("10.0.0.3"), addr("10.0.0.4")} }),
		"not in the network of the range":            pool(func(x *DHCPServer) { x.Gateway = addr("10.0.1.1") }),
		"gives this address to PC":                   host("other", func(x *Host) { *x = Host{IPv4: addr("10.0.0.120"), DHCP: "pool", MACs: []string{"02:00:00:00:00:02"}} }),
		"PC has the same MAC address":                host("other", func(x *Host) { x.DHCP, x.MACs = "pool", []string{"02:00:00:00:00:01"} }),
		"go together":                                host("other", func(x *Host) { x.DHCP = "pool" }),
		"not a MAC address":                          host("pc", func(x *Host) { x.MACs = []string{"02-00-00-00-00-01"} }),
		"not in the network of the DHCP server":      host("pc", func(x *Host) { x.IPv4 = addr("10.0.9.9") }),
		"not a valid host name":                      host("pc", func(x *Host) { x.Names = []string{"pc\" \n"} }),
	} {
		d := make()
		change(d.Index())
		if err := d.Validate(); err == nil || !strings.Contains(err.Error(), strings.TrimSpace(want)) {
			t.Errorf("%s: %v", want, err)
		}
	}
	d := make()
	d.Index()["dns"].Data.(*DNS).Networks = []ID{"low"}
	if err := d.Validate(); err != nil {
		t.Errorf("half of the Internet is unwise and not everyone: %v", err)
	}
}
