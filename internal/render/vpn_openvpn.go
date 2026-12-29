package render

import (
	"brickgate/internal/model"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
)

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
		"dev " + x.Link(), "dev-type tun", "mode server", "tls-server", "topology subnet",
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
	r := &renderer{facts: f, index: d.Index(), gateway: map[bool][]string{}}
	x := r.index["vpn"].Data.(*model.VPN)
	at := f.Accounts[account]
	if !x.Enabled || len(at) != 2 {
		return nil, false
	}
	networks, full, ok := r.reach(d, account)
	if !ok {
		return nil, false
	}
	push = []string{
		fmt.Sprintf("ifconfig-push %s %s", at[0], mask(x.PoolIPv4)),
		fmt.Sprintf("ifconfig-ipv6-push %s/64 %s", at[1], nth(x.PoolIPv6, 1)),
		`push "topology subnet"`,
		fmt.Sprintf(`push "route-gateway %s"`, nth(x.PoolIPv4, 1)),
	}
	var routes []string
	for _, n := range networks {
		if n.Addr().Is4() {
			routes = append(routes, fmt.Sprintf(`push "route %s %s"`, n.Addr(), mask(n)))
		} else {
			routes = append(routes, fmt.Sprintf(`push "route-ipv6 %s"`, n))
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
