package render

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"brickgate/internal/model"
)

// Services are the configuration files of the programs that serve the networks; one without a text does not run.
type Services struct {
	DNS  string // unbound
	DHCP string // kea-dhcp4
	Time string // chrony, which always keeps the clock of the firewall
}

// LeasesFile is where kea-dhcp4 writes its leases.
const LeasesFile = "/var/lib/kea/kea-leases4.csv"

// ServicesOf renders the services. As in the ruleset, no text of the user is written without having been checked by
// the validation: names of hosts are letters, digits, dots, hyphens and underscores.
func ServicesOf(d *model.Document, f Facts) Services {
	r := &renderer{facts: f, index: d.Index(), gateway: map[bool][]string{}}
	return Services{DNS: r.dns(d), DHCP: r.dhcp(d), Time: r.time()}
}

// clients are the networks of a list of definitions.
func (r *renderer) clients(ids []model.ID) (out []netip.Prefix) {
	for _, p := range r.places(ids...) {
		for _, s := range p.spans {
			out = append(out, model.Prefixes(s.from, s.to)...)
		}
	}
	return out
}

func (r *renderer) dns(d *model.Document) string {
	x := r.index["dns"].Data.(*model.DNS)
	if len(x.Networks) == 0 {
		return ""
	}
	var b strings.Builder
	say := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	b.WriteString(heading)
	say("server:")
	say("\tdirectory: \"/etc/unbound\"\n\tusername: unbound\n\tuse-syslog: yes\n\thide-identity: yes\n\thide-version: yes")
	say("\tinterface-automatic: yes") // every address, also those that come later, and answers from the one that was asked
	say("\taccess-control: 0.0.0.0/0 deny\n\taccess-control: ::/0 deny\n\taccess-control: 127.0.0.0/8 allow\n\taccess-control: ::1/128 allow")
	for _, p := range r.clients(x.Networks) {
		say("\taccess-control: %s allow", p)
	}
	if x.DNSSEC {
		say("\tmodule-config: \"validator iterator\"\n\ttrust-anchor-file: \"/usr/share/dns/root.key\"")
	} else {
		say("\tmodule-config: \"iterator\"")
	}
	var zones strings.Builder
	forward := func(domain string, to []netip.Addr) {
		fmt.Fprintf(&zones, "forward-zone:\n\tname: %q\n", domain)
		for _, a := range to {
			fmt.Fprintf(&zones, "\tforward-addr: %s\n", a)
		}
	}
	for _, o := range d.Objects {
		switch y := o.Data.(type) {
		case *model.DNSRoute:
			if !y.Enabled {
				continue
			}
			domain := strings.TrimSuffix(y.Domain, ".") + "."
			say("\tlocal-zone: %q transparent", domain) // unbound itself denies the private ones, as 168.192.in-addr.arpa
			if y.Unsigned {
				say("\tdomain-insecure: %q", domain)
			}
			forward(domain, y.Servers)
		case *model.Host:
			for i, name := range y.Names {
				for _, a := range []netip.Addr{y.IPv4, y.IPv6} {
					if !a.IsValid() {
						continue
					}
					say("\tlocal-data: \"%s. 300 IN %s %s\"", name, map[bool]string{true: "A", false: "AAAA"}[a.Is4()], a)
					if y.Reverse && i == 0 {
						say("\tlocal-data-ptr: \"%s 300 %s.\"", a, name)
					}
				}
			}
		}
	}
	if len(x.Forwarders) > 0 {
		forward(".", x.Forwarders)
	}
	return b.String() + zones.String()
}

func (r *renderer) dhcp(d *model.Document) string {
	type m map[string]any
	var devices []string
	var subnets []m
	join := func(as []netip.Addr) string {
		s := make([]string, len(as))
		for i, a := range as {
			s[i] = a.String()
		}
		return strings.Join(s, ", ")
	}
	for _, o := range d.Objects {
		x, ok := o.Data.(*model.DHCPServer)
		if !ok || !x.Enabled {
			continue
		}
		n := r.index[x.Interface].Data.(*model.Interface)
		net, ok := x.Network(n)
		if _, there := r.facts.Addresses[n.Link()]; !ok || !there {
			continue // Kea starts for no card when one is missing; the agent renders again when it comes
		}
		gateway, dns := x.Gateway, x.DNS
		if !gateway.IsValid() {
			gateway = net.Addr()
		}
		if len(dns) == 0 && len(r.index["dns"].Data.(*model.DNS).Networks) > 0 {
			dns = []netip.Addr{net.Addr()}
		}
		options := []m{{"name": "routers", "data": gateway.String()}}
		if len(dns) > 0 {
			options = append(options, m{"name": "domain-name-servers", "data": join(dns)})
		}
		if x.Domain != "" {
			options = append(options, m{"name": "domain-name", "data": x.Domain})
		}
		pool := m{"pool": fmt.Sprintf("%s - %s", x.From, x.To)}
		if x.KnownOnly {
			pool["client-class"] = "KNOWN"
		}
		reservations := []m{}
		for _, h := range d.Objects {
			if y, ok := h.Data.(*model.Host); ok && y.DHCP == o.ID {
				for _, mac := range y.MACs {
					reservations = append(reservations, m{"hw-address": mac, "ip-address": y.IPv4.String()})
				}
			}
		}
		devices = append(devices, n.Link())
		base := net.Masked().Addr().As4()
		subnets = append(subnets, m{
			"id":     binary.BigEndian.Uint32(base[:]), // the leases name it, so it stays the same for a network
			"subnet": net.Masked().String(), "interface": n.Link(), "pools": []m{pool}, "option-data": options,
			"valid-lifetime": x.Lease, "min-valid-lifetime": x.Lease, "max-valid-lifetime": x.Lease, "reservations": reservations,
		})
	}
	if subnets == nil {
		return ""
	}
	slices.Sort(devices)
	b, err := json.MarshalIndent(m{"Dhcp4": m{
		// a card without a cable gets its server when the cable comes
		"interfaces-config":            m{"interfaces": devices, "dhcp-socket-type": "raw", "service-sockets-max-retries": 1 << 30, "service-sockets-retry-wait-time": 5000},
		"lease-database":               m{"type": "memfile", "persist": true, "name": LeasesFile, "lfc-interval": 3600},
		"authoritative":                true,
		"ip-reservations-unique":       false, // a host may have several cards; the validation refuses two hosts
		"host-reservation-identifiers": []string{"hw-address"},
		"loggers":                      []m{{"name": "kea-dhcp4", "severity": "WARN", "output-options": []m{{"output": "stdout"}}}},
		"subnet4":                      subnets,
	}}, "", "\t")
	if err != nil {
		panic(err) // only texts and numbers
	}
	return string(b) + "\n"
}

func (r *renderer) time() string {
	b := &strings.Builder{}
	b.WriteString(heading)
	servers := r.index["system"].Data.(*model.System).TimeServers
	if len(servers) == 0 {
		servers = []string{"2.debian.pool.ntp.org"}
	}
	for _, s := range servers {
		word := "pool" // of a name every address is used
		if _, err := netip.ParseAddr(s); err == nil {
			word = "server"
		}
		fmt.Fprintf(b, "%s %s iburst\n", word, s)
	}
	b.WriteString("driftfile /var/lib/chrony/chrony.drift\nmakestep 1 3\nrtcsync\nleapseclist /usr/share/zoneinfo/leap-seconds.list\ncmdport 0\n")
	for _, p := range r.clients(r.index["ntp"].Data.(*model.NTP).Networks) {
		fmt.Fprintf(b, "allow %s\n", p)
	}
	return b.String()
}
