package render

import (
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"brickgate/internal/model"
)

// Peer is a device that may connect.
type Peer struct {
	Key  string // the public one, in Base64
	Slot uint32 // its place in the pool
}

// WireGuardServer is what "wg syncconf" reads; it has the private key. A device sends only from its own addresses:
// WireGuard drops the rest.
func WireGuardServer(x *model.WireGuard, private string, peers []Peer) string {
	var out strings.Builder
	fmt.Fprintf(&out, "[Interface]\nPrivateKey = %s\nListenPort = %d\n", private, x.Port)
	for _, p := range peers {
		if v4, v6 := SlotAddresses(x.Pool, p.Slot); v4.IsValid() {
			fmt.Fprintf(&out, "[Peer]\nPublicKey = %s\nAllowedIPs = %s/32, %s/128\n", p.Key, v4, v6)
		}
	}
	return out.String()
}

// ServerAddresses are the first ones of a pool.
func ServerAddresses(p model.Pool) []netip.Prefix {
	return []netip.Prefix{netip.PrefixFrom(nth(p.PoolIPv4, 1), p.PoolIPv4.Bits()), netip.PrefixFrom(nth(p.PoolIPv6, 1), p.PoolIPv6.Bits())}
}

// WireGuardFile is the file of a device, which any client of WireGuard reads; false when no enabled profile lets the
// account in. It names the networks of the profiles of now. What the device reaches is up to the rules, at any time.
func WireGuardFile(d *model.Document, f Facts, account model.ID, slot uint32, private, server string) (string, bool) {
	r := &renderer{facts: f, index: d.Index(), gateway: map[bool][]string{}}
	x := r.index["wireguard"].Data.(*model.WireGuard)
	networks, all, ok := r.reach(d, account)
	if !ok {
		return "", false
	}
	var allowed []string
	if all { // both families, also when the firewall has no IPv6: nothing may leave beside the tunnel
		allowed = []string{"0.0.0.0/0", "::/0"}
	} else {
		for _, a := range ServerAddresses(x.Pool) {
			networks = append(networks, netip.PrefixFrom(a.Addr(), a.Addr().BitLen()))
		}
		for _, n := range networks {
			allowed = append(allowed, n.String())
		}
		slices.Sort(allowed)
		allowed = slices.Compact(allowed)
	}
	host := x.PublicHost
	if a, err := netip.ParseAddr(host); err == nil && a.Is6() {
		host = "[" + host + "]"
	}
	v4, v6 := SlotAddresses(x.Pool, slot)
	lines := []string{"[Interface]", "PrivateKey = " + private, fmt.Sprintf("Address = %s/32, %s/128", v4, v6)}
	if x.DNS != nil {
		var dns []string
		for _, a := range x.DNS {
			dns = append(dns, a.String())
		}
		lines = append(lines, "DNS = "+strings.Join(dns, ", "))
	}
	return strings.Join(append(lines, fmt.Sprintf("MTU = %d", x.MTU()), "", "[Peer]", "PublicKey = "+server,
		fmt.Sprintf("Endpoint = %s:%d", host, x.Port), "AllowedIPs = "+strings.Join(allowed, ", ")), "\n") + "\n", true
}
