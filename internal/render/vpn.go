// What the kinds of VPN share. What only one of them needs is in the file of its name.
package render

import (
	"brickgate/internal/model"
	"fmt"
	"net/netip"
	"slices"
	"strings"
)

// firstSlot is the first place of a pool that a client gets: the first address is the server's.
const firstSlot = 2

// Slots is how many clients fit in a pool.
func Slots(p model.Pool) uint32 { return 1<<(32-p.PoolIPv4.Bits()) - 1 - firstSlot }

// SlotAddresses are the fixed addresses of the place that a client has in a pool, from zero.
func SlotAddresses(p model.Pool, slot uint32) (v4, v6 netip.Addr) {
	if slot >= Slots(p) {
		return
	}
	return nth(p.PoolIPv4, slot+firstSlot), nth(p.PoolIPv6, slot+firstSlot)
}

func nth(p netip.Prefix, n uint32) netip.Addr {
	b := p.Masked().Addr().AsSlice()
	for i := len(b) - 1; n > 0; i-- {
		n += uint32(b[i])
		b[i] = byte(n)
		n >>= 8
	}
	a, _ := netip.AddrFromSlice(b)
	return a
}

// remotes are the enabled servers for the accounts.
func remotes(d *model.Document) (out []model.RemoteAccess) {
	for _, o := range d.Objects {
		if x, ok := o.Data.(model.RemoteAccess); ok && x.On() {
			out = append(out, x)
		}
	}
	return
}

// deviceOf is the device behind which an address of an account is. Only the pools of the servers that are on are apart
// from each other, so these come first.
func (r *renderer) deviceOf(a netip.Addr) string {
	if r.servers == nil {
		for _, o := range r.index {
			if x, ok := o.Data.(model.RemoteAccess); ok {
				r.servers = append(r.servers, x)
			}
		}
		slices.SortFunc(r.servers, func(x, y model.RemoteAccess) int {
			if x.On() != y.On() {
				return map[bool]int{true: -1, false: 1}[x.On()]
			}
			return strings.Compare(x.Link(), y.Link())
		})
	}
	for _, x := range r.servers {
		if slices.ContainsFunc(x.Clients().Networks(), func(p netip.Prefix) bool { return p.Contains(a) }) {
			return x.Link()
		}
	}
	return ""
}

// tunnels are the enabled connections to other firewalls.
func tunnels(d *model.Document) (out []model.Tunnel) {
	for _, o := range d.Objects {
		if x, ok := o.Data.(model.Tunnel); ok && x.On() {
			out = append(out, x)
		}
	}
	return
}

// networks of one family in a list of definitions, as few as possible and apart from each other.
func (r *renderer) networks(v6 bool, ids ...model.ID) (out []netip.Prefix) {
	for _, p := range r.places(ids...) {
		if p.v6 == v6 {
			for _, s := range p.spans {
				out = append(out, prefixes(s)...)
			}
		}
	}
	return
}

// Tunneled are the networks behind the tunnels that are on.
func Tunneled(d *model.Document) (out []netip.Prefix) {
	for _, x := range tunnels(d) {
		out = append(out, RemoteNetworks(x, d)...)
	}
	return
}

// RemoteNetworks are those behind the other end of a tunnel.
func RemoteNetworks(x model.Tunnel, d *model.Document) []netip.Prefix {
	r := &renderer{index: d.Index()}
	_, far := x.Ends()
	return append(r.networks(false, far...), r.networks(true, far...)...)
}

// tunnel is what differs between the kinds of tunnel.
type tunnel struct {
	device func(*unit)             // sections that make the device; nil: the agent makes it
	mtu    int                     // of the device, also for the size of TCP segments; 0: the program takes care of it
	open   func(*renderer, *chain) // lets the other end in
}

// kind is the one list of the kinds of tunnel.
func kind(x model.Tunnel) tunnel {
	switch x := x.(type) {
	case *model.Site:
		return siteTunnel(x)
	case *model.IPsec:
		return ipsecTunnel(x)
	case *model.WireGuardSite:
		return wireguardSiteTunnel(x)
	}
	panic(fmt.Sprintf("render: a tunnel of an unknown kind: %T", x)) // a mistake of the program, which every test of the kind finds
}

// tunnelNetwork gives the files of the device. The device and its routes stay while the tunnel is down: what goes to
// the other end is then dropped, and never leaves by the Internet in clear.
func (r *renderer) tunnelNetwork(x model.Tunnel, links []Link, v6on bool, files map[string]string) {
	var dev, u unit
	link := []string{"RequiredForOnline=no"}
	k := kind(x)
	if k.device != nil {
		k.device(&dev)
		files[NetworkPrefix+x.Link()+".netdev"] = dev.String()
	}
	if k.mtu != 0 {
		link = append(link, fmt.Sprintf("MTUBytes=%d", k.mtu))
	}
	u.section("Match", "Name="+x.Link())
	u.section("Link", link...)
	u.section("Network", "DHCP=no", "IPv6AcceptRA=no", "LinkLocalAddressing=no", "LLMNR=no", "MulticastDNS=no", "ConfigureWithoutCarrier=yes")
	local, remote := x.Ends()
	// The device has no address: without one of the local network the kernel would answer with that of any card, also
	// when a packet is too big, and the other end drops that as spoofed. IPv6 chooses well by itself.
	own := inside(links, r.networks(false, local...))
	for _, v6 := range []bool{false, true} {
		if v6 && !v6on {
			continue
		}
		for _, n := range r.networks(v6, remote...) {
			route := []string{"Destination=" + n.String(), "Scope=" + map[bool]string{false: "link", true: "global"}[v6]}
			if !v6 && own.IsValid() {
				route = append(route, "PreferredSource="+own.String())
			}
			u.section("Route", route...)
		}
	}
	files[NetworkPrefix+x.Link()+".network"] = u.String()
}

// inside gives a fixed address of the firewall in one of these networks, if it has one.
func inside(links []Link, networks []netip.Prefix) (own netip.Addr) {
	for _, l := range links {
		for _, a := range l.Addresses {
			if slices.ContainsFunc(networks, func(n netip.Prefix) bool { return n.Contains(a.Addr()) }) {
				return a.Addr()
			}
		}
	}
	return
}

// tunnelRules opens the ports, lets the networks of both ends reach each other, and drops what comes out of the tunnel
// with a source that is not behind it.
func (r *renderer) tunnelRules(x model.Tunnel, raw, away, input, forward *chain) {
	near, far := x.Ends()
	for _, v6 := range []bool{false, true} {
		var list []string
		for _, n := range r.networks(v6, far...) {
			list = append(list, n.String())
		}
		what := "meta nfproto " + map[bool]string{false: "ipv4", true: "ipv6"}[v6]
		if list != nil {
			what = fmt.Sprintf("%s saddr != { %s }", ipWord[v6], strings.Join(list, ", "))
		}
		if list != nil {
			// whatever route the network of an interface offers, these never leave in clear
			away.add("oifname != %q %s daddr { %s } %s", x.Link(), ipWord[v6], strings.Join(list, ", "), r.sink("drop", "", false))
		}
		raw.add("iifname %q %s %s", x.Link(), what, r.sink("drop", "spoofed", true))
	}
	kind(x).open(r, input)
	if !x.Automatic() {
		return
	}
	local, remote := r.places(near...), r.places(far...)
	for i := range remote {
		remote[i].dev = x.Link()
	}
	foreign := func(p place) bool { return !p.own }
	forward.all(r.combine(only(local, foreign), remote, []traffic{{}}), "accept")
	forward.all(r.combine(remote, only(local, foreign), []traffic{{}}), "accept")
	input.all(r.combine(remote, only(local, func(p place) bool { return p.own }), []traffic{{}}), "accept")
}

// vpnGuards opens the ports of the tunnels, and keeps what belongs in a VPN inside of it: what comes out of a device
// with a foreign address is dropped, and what goes to an address behind it never leaves by another one, in clear. That
// also holds while a program starts again, when its device and its route are gone.
func (r *renderer) vpnGuards(d *model.Document, raw, away, input, forward *chain) {
	for _, x := range tunnels(d) {
		r.tunnelRules(x, raw, away, input, forward)
	}
	for _, x := range remotes(d) {
		for _, pool := range x.Clients().Networks() {
			away.add("oifname != %q %s daddr %s %s", x.Link(), ipWord[pool.Addr().Is6()], pool, r.sink("drop", "", false))
		}
	}
}

// entrance opens the port of a server on its address.
func (r *renderer) entrance(input *chain, protocol string, port uint16, address model.ID) {
	to := r.places(model.Any)
	if address != "" {
		to = r.places(address)
	}
	input.all(r.combine(r.places(model.Any), to, []traffic{{protocol, fmt.Sprintf("%s dport %d", protocol, port)}}), "accept")
}

// remoteRules opens the ports of the servers for the accounts, and lets these reach the networks of their profiles.
func (r *renderer) remoteRules(d *model.Document, input, forward *chain) {
	servers := remotes(d)
	for _, x := range servers {
		protocol, port, address := x.Entrance()
		r.entrance(input, protocol, port, address)
	}
	if servers == nil {
		return
	}
	for _, o := range d.Objects {
		if x, ok := o.Data.(*model.VPNProfile); ok && x.Enabled && x.AutoRule {
			from, to := r.places(x.Accounts...), r.places(x.Networks...)
			forward.all(r.combine(from, only(to, func(p place) bool { return !p.own }), []traffic{{}}), "accept")
			input.all(r.combine(from, only(to, func(p place) bool { return p.own }), []traffic{{}}), "accept")
		}
	}
}

// segments limits TCP to what fits in the devices, in both directions: many networks lose the ICMP messages that would
// tell so.
func segments(d *model.Document) string {
	var c chain
	limit := func(device string, mtu int) {
		if mtu == 0 {
			return
		}
		for _, way := range []string{"iifname", "oifname"} {
			for _, f := range []struct {
				family  string
				headers int
			}{{"ipv4", 40}, {"ipv6", 60}} {
				most := mtu - f.headers
				c.add("%s %q meta nfproto %s tcp flags syn tcp option maxseg size > %d tcp option maxseg size set %d", way, device, f.family, most, most)
			}
		}
	}
	for _, x := range tunnels(d) {
		limit(x.Link(), kind(x).mtu)
	}
	for _, x := range remotes(d) {
		limit(x.Link(), x.MTU())
	}
	return c.String()
}

// profiled are the networks of the enabled profiles of an account; none when it may not connect.
func profiled(d *model.Document, account model.ID) (ids []model.ID) {
	for _, o := range d.Objects {
		if p, is := o.Data.(*model.VPNProfile); is && p.Enabled && slices.Contains(p.Accounts, account) {
			ids = append(ids, p.Networks...)
		}
	}
	return ids
}

// Admitted tells whether an enabled profile lets an account in.
func Admitted(d *model.Document, account model.ID) bool { return profiled(d, account) != nil }

// reach is what the enabled profiles let an account reach, everything when all is set; not ok when none names it.
func (r *renderer) reach(d *model.Document, account model.ID) (networks []netip.Prefix, all, ok bool) {
	ids := profiled(d, account)
	if ids == nil {
		return nil, false, false
	}
	all = slices.ContainsFunc(r.index.Flatten(ids...), func(id model.ID) bool { return id == model.Any || id == model.Internet })
	for _, p := range r.places(ids...) {
		for _, s := range p.spans {
			all = all || s == everything[p.v6]
			networks = append(networks, prefixes(s)...)
		}
	}
	return networks, all, true
}

// VPNEntrance is what the rules and translations of the user do with the ports of the VPN servers, for comparing two
// configurations: they come before the own rules of the servers, and can close it to an administrator who is connected.
func VPNEntrance(d *model.Document, f Facts) string {
	r := &renderer{facts: f, index: d.Index(), gateway: gateways(d), sets: map[string]string{}, sinks: map[string]bool{}, numbers: map[int]bool{}}
	servers := remotes(d)
	if servers == nil {
		return ""
	}
	meets := func(ids ...model.ID) bool {
		return slices.ContainsFunc(r.index.Flatten(ids...), func(id model.ID) bool {
			return slices.ContainsFunc(servers, func(x model.RemoteAccess) bool {
				protocol, port, _ := x.Entrance()
				s := r.index[id].Data.(*model.Service)
				switch s.Protocol {
				case "any":
					return true
				case "ip":
					return s.Number == map[string]uint8{"tcp": 6, "udp": 17}[protocol]
				}
				p := s.Destination
				return strings.Contains(s.Protocol, protocol) && (p.From == 0 || p.From <= port && port <= p.To)
			})
		})
	}
	// a rule that only names other machines does not close the port
	mine := func(p place) bool {
		for _, list := range f.Addresses {
			for _, a := range list {
				if slices.ContainsFunc(p.spans, func(s span) bool { return s.from.Compare(a.Addr()) <= 0 && a.Addr().Compare(s.to) <= 0 }) {
					return true
				}
			}
		}
		return false
	}
	var out, other chain
	for _, o := range d.Objects {
		switch x := o.Data.(type) {
		case *model.Rule:
			if x.Enabled && meets(x.Services...) {
				to := only(r.places(x.Destinations...), func(p place) bool { return p.own || x.Action != "allow" && p.dev == "" && mine(p) })
				out.all(r.combine(r.places(x.Sources...), to, r.services(x.Services...)), fmt.Sprint(x.Action, x.Limit))
			}
		case *model.NAT:
			if x.Enabled && (meets(x.Service) || x.NewService != "" && meets(x.NewService)) {
				r.nat(o.ID, x, r.number(o.ID), &out, &other, &other, &other, &other)
			}
		}
	}
	return r.head.String() + out.String()
}
