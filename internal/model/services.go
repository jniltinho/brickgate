package model

import (
	"net/netip"
	"regexp"
	"slices"
	"strings"
)

// The services of the network: names, addresses and time.
type (
	// DNS is the resolver. It runs while a network is allowed to ask it.
	DNS struct {
		Networks   []ID         `json:"networks" ref:"network"`
		Forwarders []netip.Addr `json:"forwarders,omitempty"` // empty: it asks from the root servers on
		DNSSEC     bool         `json:"dnssec,omitempty"`
	}
	// DNSRoute sends the questions for a domain to other servers.
	DNSRoute struct {
		Domain   string       `json:"domain"`
		Servers  []netip.Addr `json:"servers"`
		Unsigned bool         `json:"unsigned,omitempty"` // its answers are not validated
		Enabled  bool         `json:"enabled"`
	}
	// DHCPServer gives the hosts of an interface their IPv4 addresses.
	DHCPServer struct {
		Interface ID           `json:"interface" ref:"interface"`
		From      netip.Addr   `json:"from"`
		To        netip.Addr   `json:"to"`
		Gateway   netip.Addr   `json:"gateway"`       // the firewall when empty
		DNS       []netip.Addr `json:"dns,omitempty"` // the firewall when empty, if it has a resolver
		Domain    string       `json:"domain,omitempty"`
		Lease     uint32       `json:"lease"`                // seconds
		KnownOnly bool         `json:"known_only,omitempty"` // only hosts whose definition names this server
		Enabled   bool         `json:"enabled"`
	}
	// NTP says who may ask for the time. The clock of the firewall is a setting of the system.
	NTP struct {
		Networks []ID `json:"networks" ref:"network"`
	}
)

// The lease of a new server, and the limits.
const (
	leaseDefault = 86400
	leaseLeast   = 600
	leaseMost    = 30 * 86400
)

var macPattern = regexp.MustCompile(`^[0-9a-f]{2}(:[0-9a-f]{2}){5}$`)

// clients checks who may use a service of the firewall.
func (v *validator) clients(o Object, ids []ID, message string) {
	if len(ids) > 0 {
		v.notEmpty(o, "networks", ids)
	}
	var p4, p6 []netip.Prefix
	for _, l := range v.leaves(ids...) {
		if l.dns {
			v.fail(o, "networks", "%s is a DNS name: a change of the name would change who has access", l.name)
		}
		if l.all {
			v.fail(o, "networks", "%s", message)
			return
		}
		p4, p6 = append(p4, l.p4), append(p6, l.p6)
	}
	for _, id := range v.byID.Flatten(ids...) {
		if x, ok := v.byID[id]; ok {
			if r, ok := x.Data.(*Range); ok {
				p4, p6 = append(p4, Prefixes(r.IPv4From, r.IPv4To)...), append(p6, Prefixes(r.IPv6From, r.IPv6To)...)
			}
		}
	}
	if coversAll(p4, netip.IPv4Unspecified()) || coversAll(p6, netip.IPv6Unspecified()) {
		v.fail(o, "networks", "%s", message)
	}
}

// Prefixes are the networks that make a range, both ends included.
func Prefixes(from, to netip.Addr) (out []netip.Prefix) {
	for from.IsValid() && to.IsValid() && from.BitLen() == to.BitLen() && from.Compare(to) <= 0 {
		var p netip.Prefix
		for bits := 0; ; bits++ {
			p = netip.PrefixFrom(from, bits)
			if p.Masked() == p && last(p).Compare(to) <= 0 {
				break
			}
		}
		out = append(out, p)
		from = last(p).Next()
	}
	return out
}

func last(p netip.Prefix) netip.Addr {
	b := p.Addr().AsSlice()
	for i := p.Bits(); i < len(b)*8; i++ {
		b[i/8] |= 1 << (7 - i%8)
	}
	a, _ := netip.AddrFromSlice(b)
	return a
}

// coversAll tells whether networks together are every address of a family, from its first one.
func coversAll(ps []netip.Prefix, next netip.Addr) bool {
	ps = slices.DeleteFunc(slices.Clone(ps), func(p netip.Prefix) bool { return !p.IsValid() })
	slices.SortFunc(ps, func(a, b netip.Prefix) int { return a.Addr().Compare(b.Addr()) })
	for _, p := range ps {
		if p.Addr().Compare(next) > 0 {
			return false
		}
		if end := last(p); end.Compare(next) >= 0 {
			if next = end.Next(); !next.IsValid() {
				return true // after the last address
			}
		}
	}
	return false
}

func (v *validator) dnsRoute(o Object, x *DNSRoute) {
	v.check(hostname(x.Domain), o, "domain", "not a valid domain")
	v.check(len(x.Servers) > 0, o, "servers", "at least one server is needed")
	v.addresses(o, "servers", x.Servers)
	for _, other := range v.d.Objects {
		if y, ok := other.Data.(*DNSRoute); ok && x.Enabled && y.Enabled && other.ID != o.ID && strings.EqualFold(x.Domain, y.Domain) {
			v.fail(o, "domain", "this domain has a route already")
		}
	}
	v.toItself(o, "servers", x.Servers)
}

func (v *validator) toItself(o Object, field string, servers []netip.Addr) {
	for _, a := range servers {
		if _, own := v.own[a]; own || a.IsLoopback() {
			v.fail(o, field, "%s is the firewall itself: it would ask itself", a)
		}
	}
}

// Network is the network of the interface that a server gives addresses of, with the address of the firewall there.
func (x *DHCPServer) Network(n *Interface) (netip.Prefix, bool) {
	all := []netip.Prefix{}
	if n.IPv4.Mode == ModeStatic {
		all = append(all, n.IPv4.Address)
	}
	for _, e := range n.Additional {
		all = append(all, e.Address)
	}
	for _, p := range all {
		if p.IsValid() && p.Addr().Is4() && p.Contains(x.From) && p.Contains(x.To) {
			return p, true
		}
	}
	return netip.Prefix{}, false
}

func (v *validator) dhcp(o Object, x *DHCPServer) {
	v.check(x.Lease >= leaseLeast && x.Lease <= leaseMost, o, "lease", "from 10 minutes to 30 days")
	v.check(x.Domain == "" || hostname(x.Domain), o, "domain", "not a valid domain")
	v.check(len(x.DNS) <= 2, o, "dns", "at most two name servers")
	v.addresses(o, "dns", x.DNS)
	for _, a := range x.DNS {
		v.check(is4(a), o, "dns", "not an IPv4 address")
	}
	v.check(is4(x.From) && is4(x.To) && x.From.Compare(x.To) <= 0, o, "to", "a range of IPv4 addresses is needed, from the first to the last")
	if x.Interface == "" {
		v.fail(o, "interface", "an interface is needed")
		return
	}
	n := v.byID[x.Interface].Data.(*Interface)
	if n.IPv4.Mode == ModeDHCP {
		v.fail(o, "interface", "this interface gets its own address by DHCP")
		return
	}
	v.check(!x.Enabled || n.Enabled, o, "interface", "this interface is off")
	net, ok := x.Network(n)
	if !ok {
		v.fail(o, "from", "the range is not inside a network of the interface")
		return
	}
	v.check(net.Bits() <= 30 && x.From != net.Masked().Addr() && x.To != last(net.Masked()), o, "from", "the range has the address of the network or of its broadcast")
	for a, name := range v.own {
		if a.Is4() && a.Compare(x.From) >= 0 && a.Compare(x.To) <= 0 {
			v.fail(o, "from", "the range has %s, which is %s", a, name)
		}
	}
	v.check(!x.Gateway.IsValid() || net.Contains(x.Gateway) && x.Gateway != net.Masked().Addr() && x.Gateway != last(net.Masked()), o, "gateway", "the gateway is not in the network of the range")
	for _, other := range v.d.Objects {
		if y, ok := other.Data.(*DHCPServer); ok && other.ID != o.ID && x.Enabled && y.Enabled && x.Interface == y.Interface {
			v.fail(o, "interface", "%s serves this interface already", other.Name)
		}
	}
}

// known checks what a host has for the DHCP server and for the resolver.
func (v *validator) known(o Object, x *Host) {
	v.check((x.DHCP == "") == (len(x.MACs) == 0), o, "macs", "a DHCP server and a MAC address go together")
	for i, m := range x.MACs {
		v.check(macPattern.MatchString(m) && m != "00:00:00:00:00:00" && m != "ff:ff:ff:ff:ff:ff", o, "macs", "not a MAC address such as 00:1a:2b:3c:4d:5e")
		v.check(!slices.Contains(x.MACs[:i], m), o, "macs", "the same MAC address twice")
	}
	for i, n := range x.Names {
		v.check(hostname(n), o, "names", "not a valid host name")
		v.check(!slices.ContainsFunc(x.Names[:i], func(m string) bool { return strings.EqualFold(m, n) }), o, "names", "the same name twice")
	}
	v.check(!x.Reverse || len(x.Names) > 0, o, "reverse", "a name is needed")
	if x.DHCP == "" {
		return
	}
	s := v.byID[x.DHCP].Data.(*DHCPServer)
	if s.Interface == "" {
		return // told there
	}
	net, ok := s.Network(v.byID[s.Interface].Data.(*Interface))
	v.check(ok && net.Contains(x.IPv4) && x.IPv4 != net.Masked().Addr() && x.IPv4 != last(net.Masked()), o, "ipv4", "the address is not in the network of the DHCP server")
	for _, other := range v.d.Objects {
		y, is := other.Data.(*Host)
		if !is || other.ID == o.ID || y.DHCP != x.DHCP {
			continue
		}
		if y.IPv4 == x.IPv4 {
			v.fail(o, "ipv4", "the DHCP server gives this address to %s", other.Name)
		}
		if slices.ContainsFunc(x.MACs, func(m string) bool { return slices.Contains(y.MACs, m) }) {
			v.fail(o, "macs", "%s has the same MAC address", other.Name)
		}
	}
}
