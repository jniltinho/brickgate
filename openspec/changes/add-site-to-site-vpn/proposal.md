# Proposal

## Why

Offices and partners are joined by tunnels. Between two firewalls of the same kind OpenVPN is the simplest: one file
joins them. With a device of another maker it is IPsec, which is usually all that it speaks. UTM 9 has both under
Site-to-site VPN. Without them a firewall that has such tunnels cannot be replaced by this one.

## What Changes

- Site-to-site OpenVPN tunnels: one end is the server and makes a file, the other imports it.
- Site-to-site IPsec tunnels over IPv4 and IPv6. A connection holds its gateway, its networks and its policy: ready ones,
  or its own parameters.
- IKEv2 by default. IKEv1 (main mode) can be chosen for a gateway that has nothing newer, which includes UTM 9 itself.
- Authentication by preshared key, which is written and never read back, or by the certificate of the
  other end.
- Each connection is an interface of its own: rules, live state and traffic counters work as for any other.
- Status page: state of each tunnel, why it is down, and start it again.
- Depends on `add-firewall-platform`.
- Out of scope: remote access over IPsec, dynamic routing over tunnels, two providers with failover, NAT of networks that
  overlap between the two ends, L2TP, and aggressive mode.

## Capabilities

### New Capabilities

- `site-to-site-vpn`: OpenVPN and IPsec tunnels between this firewall and other gateways.

### Modified Capabilities

None. The automatic rules of a connection are described by `site-to-site-vpn`.

## Impact

- New Debian packages at run time: `charon-systemd` (strongSwan 6.0 in Debian 13). New Go module `github.com/strongswan/govici`, the client of its makers.
- New kinds `vpn_site` and `ipsec_connection` in the document, new API routes, new pages under
  Site-to-site VPN.
- `add-utm-import` can later bring gateways and connections; it cannot bring what only the other end knows.
