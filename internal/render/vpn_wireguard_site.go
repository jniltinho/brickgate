package render

import (
	"fmt"
	"net/netip"
	"strings"

	"brickgate/internal/model"
)

// The agent makes the device, because it has the key; systemd-networkd refuses one without.
func wireguardSiteTunnel(x *model.WireGuardSite) tunnel {
	return tunnel{
		mtu: TunnelMTU,
		open: func(r *renderer, input *chain) {
			if x.Address == "" {
				return
			}
			from := x.Gateway // a name without an address matches nothing
			if from == "" {
				from = model.Any
			}
			input.all(r.combine(r.places(from), r.places(x.Address), []traffic{{"udp", fmt.Sprintf("udp dport %d", x.Port)}}), "accept")
		},
	}
}

// WireGuardSite is what "wg syncconf" reads for one connection; it has the private key. Without an endpoint this end
// waits. The sign of life keeps the way through a router open for the other end.
func WireGuardSite(x *model.WireGuardSite, private string, networks []netip.Prefix, endpoint netip.AddrPort) string {
	var out strings.Builder
	fmt.Fprintf(&out, "[Interface]\nPrivateKey = %s\n", private)
	if x.Address != "" {
		fmt.Fprintf(&out, "ListenPort = %d\n", x.Port)
	}
	var allowed []string
	for _, n := range networks {
		allowed = append(allowed, n.String())
	}
	fmt.Fprintf(&out, "[Peer]\nPublicKey = %s\nAllowedIPs = %s\n", x.Key, strings.Join(allowed, ", "))
	if endpoint.IsValid() {
		fmt.Fprintf(&out, "Endpoint = %s\n", endpoint)
	}
	if x.Gateway != "" {
		out.WriteString("PersistentKeepalive = 25\n")
	}
	return out.String()
}
