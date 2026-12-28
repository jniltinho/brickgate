package render

import (
	"fmt"
	"math/bits"
	"net"
	"net/netip"
	"slices"
	"strings"

	"go-astaro/internal/model"
)

// VPNDevice is the network device of the VPN server.
const VPNDevice = "tun-ga0"

// firstSlot is the first place of a pool that an account gets: the first address is the server's.
const firstSlot = 2

// Slots is how many accounts fit in the pool.
func Slots(x *model.VPN) uint32 { return 1<<(32-x.PoolIPv4.Bits()) - 1 - firstSlot }

// SlotAddresses are the fixed addresses of the place that an account has in the pools, from zero.
func SlotAddresses(x *model.VPN, slot uint32) (v4, v6 netip.Addr) {
	if slot >= Slots(x) {
		return
	}
	return nth(x.PoolIPv4, slot+firstSlot), nth(x.PoolIPv6, slot+firstSlot)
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

func mask(p netip.Prefix) string { return net.IP(net.CIDRMask(p.Bits(), 32)).String() }

// VPNServer is the configuration of OpenVPN; empty when the server is off. The files of the authority and the socket
// where the agent waits for it are in dir. It listens on every address: the packet filter opens only the chosen one.
func VPNServer(d *model.Document, dir string) string {
	x := d.Index()["vpn"].Data.(*model.VPN)
	if !x.Enabled {
		return ""
	}
	protocol := map[string]string{"udp": "udp6", "tcp": "tcp6-server"}[x.Protocol] // both families
	lines := []string{
		"dev " + VPNDevice, "dev-type tun", "mode server", "tls-server", "topology subnet",
		"proto " + protocol, fmt.Sprintf("port %d", x.Port),
		fmt.Sprintf("ifconfig %s %s", nth(x.PoolIPv4, 1), mask(x.PoolIPv4)),
		fmt.Sprintf("ifconfig-ipv6 %s/64 %s", nth(x.PoolIPv6, 1), nth(x.PoolIPv6, 2)),
		"ca " + dir + "/ca.crt", "cert " + dir + "/server.crt", "key " + dir + "/server.key", "dh none",
		"tls-crypt-v2 " + dir + "/tls-crypt-v2.key", "remote-cert-tls client", "tls-version-min 1.2",
		"data-ciphers " + ciphers, "allow-compression no", "disable-dco",
		"keepalive 10 60",
		"management " + dir + "/management unix", "management-client", "management-client-auth",
		"user nobody", "group nogroup", "persist-key", "persist-tun", "suppress-timestamps", "verb 1",
	}
	if x.Protocol == "udp" {
		lines = append(lines, "multihome") // answers leave from the address that was asked
	}
	return strings.Join(lines, "\n") + "\n"
}

const ciphers = "AES-256-GCM:AES-128-GCM:CHACHA20-POLY1305"

// VPNClient is what OpenVPN pushes to an account; false when no enabled profile lets it in.
func VPNClient(d *model.Document, f Facts, account model.ID) (push []string, ok bool) {
	r := &renderer{facts: f, index: d.Index(), gateway: map[bool]string{}}
	x := r.index["vpn"].Data.(*model.VPN)
	at := f.Accounts[account]
	if !x.Enabled || len(at) != 2 {
		return nil, false
	}
	var networks []model.ID
	for _, o := range d.Objects {
		if p, is := o.Data.(*model.VPNProfile); is && p.Enabled && slices.Contains(p.Accounts, account) {
			networks = append(networks, p.Networks...)
		}
	}
	if networks == nil {
		return nil, false
	}
	push = []string{
		fmt.Sprintf("ifconfig-push %s %s", at[0], mask(x.PoolIPv4)),
		fmt.Sprintf("ifconfig-ipv6-push %s/64 %s", at[1], nth(x.PoolIPv6, 1)),
		`push "topology subnet"`,
		fmt.Sprintf(`push "route-gateway %s"`, nth(x.PoolIPv4, 1)),
	}
	full := slices.ContainsFunc(r.index.Flatten(networks...), func(id model.ID) bool { return id == model.Any || id == model.Internet })
	var routes []string
	for _, p := range r.places(networks...) {
		for _, s := range p.spans {
			full = full || s == everything[p.v6]
			for _, n := range prefixes(s) {
				if n.Addr().Is4() {
					routes = append(routes, fmt.Sprintf(`push "route %s %s"`, n.Addr(), mask(n)))
				} else {
					routes = append(routes, fmt.Sprintf(`push "route-ipv6 %s"`, n))
				}
			}
		}
	}
	if full { // both families, also when the firewall has no IPv6: nothing may leave beside the tunnel
		routes = []string{`push "redirect-gateway def1 ipv6"`}
	}
	slices.Sort(routes)
	push = append(push, slices.Compact(routes)...)
	for _, a := range x.DNS {
		push = append(push, fmt.Sprintf(`push "dhcp-option DNS %s"`, a))
	}
	if x.Domain != "" {
		push = append(push, fmt.Sprintf(`push "dhcp-option DOMAIN %s"`, x.Domain))
	}
	return push, true
}

// VPNFile is the client file without its certificate and keys.
func VPNFile(d *model.Document, server string) string {
	x := d.Index()["vpn"].Data.(*model.VPN)
	return strings.Join([]string{
		"client", "dev tun", "proto " + x.Protocol, fmt.Sprintf("remote %s %d", x.PublicHost, x.Port), "resolv-retry infinite", "nobind",
		"persist-key", "persist-tun", "remote-cert-tls server", `verify-x509-name "` + server + `" name`, "tls-version-min 1.2",
		"data-ciphers " + ciphers, "auth-user-pass", "auth-nocache", "verb 3",
	}, "\n") + "\n"
}

// prefixes covers a span with networks, as few as possible.
func prefixes(s span) (out []netip.Prefix) {
	for from := s.from; from.IsValid() && from.Compare(s.to) <= 0; {
		size := from.BitLen()
		b := from.AsSlice()
		zeros := 0
		for i := len(b) - 1; i >= 0; i-- {
			zeros += bits.TrailingZeros8(b[i])
			if b[i] != 0 {
				break
			}
		}
		n := netip.PrefixFrom(from, size-zeros)
		for prefixSpan(n).to.Compare(s.to) > 0 {
			n = netip.PrefixFrom(from, n.Bits()+1)
		}
		out = append(out, n)
		from = prefixSpan(n).to.Next()
	}
	return out
}

// VPNEntrance is what the rules and translations of the user do with the port of the VPN server, for comparing two
// configurations: they come before the server's own rule, and can close it to an administrator who is connected.
func VPNEntrance(d *model.Document, f Facts) string {
	r := &renderer{facts: f, index: d.Index(), gateway: map[bool]string{}, sets: map[string]string{}, sinks: map[string]bool{}, numbers: map[int]bool{}}
	vpn := r.index["vpn"].Data.(*model.VPN)
	if !vpn.Enabled {
		return ""
	}
	for _, o := range d.Objects {
		if n, ok := o.Data.(*model.Interface); ok && n.Enabled {
			for _, v6 := range []bool{false, true} {
				if n.Leads(v6) {
					r.gateway[v6] = n.Link()
				}
			}
		}
	}
	meets := func(ids ...model.ID) bool {
		return slices.ContainsFunc(r.index.Flatten(ids...), func(id model.ID) bool {
			s := r.index[id].Data.(*model.Service)
			switch s.Protocol {
			case "any":
				return true
			case "ip":
				return s.Number == map[string]uint8{"tcp": 6, "udp": 17}[vpn.Protocol]
			}
			p := s.Destination
			return strings.Contains(s.Protocol, vpn.Protocol) && (p.From == 0 || p.From <= vpn.Port && vpn.Port <= p.To)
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
				out.all(r.combine(r.places(x.Sources...), to, r.services(x.Services...)), x.Action)
			}
		case *model.NAT:
			if x.Enabled && meets(x.Service) {
				r.nat(o.ID, x, r.number(o.ID), &out, &other, &other, &other, &other)
			}
		}
	}
	return r.head.String() + out.String()
}
