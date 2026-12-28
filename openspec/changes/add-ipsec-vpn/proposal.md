# Proposal

## Why

Offices and partners are joined by IPsec tunnels, and the other end is usually a device that speaks nothing else. UTM 9
has them under Site-to-site VPN. Without them a firewall that has such tunnels cannot be replaced by this one.

## What Changes

- Site-to-site IPsec tunnels over IPv4 and IPv6: remote gateways, connections and policies, as separate objects like in
  UTM.
- IKEv2 by default. IKEv1 (main mode) can be chosen for a gateway that has nothing newer, which includes UTM 9 itself.
- Authentication by preshared key or by certificate. Keys are written once and never read back.
- Each connection is an interface of its own: rules, live state and traffic counters work as for any other.
- Status page: state of each tunnel, why it is down, connect and disconnect.
- Depends on `add-firewall-platform`.
- Out of scope: remote access over IPsec, dynamic routing over tunnels, two providers with failover, NAT of networks that
  overlap between the two ends, L2TP, and aggressive mode.

## Capabilities

### New Capabilities

- `site-to-site-vpn`: IPsec tunnels between this firewall and other gateways.

### Modified Capabilities

None. The automatic definitions and rules of a connection are described by `site-to-site-vpn`.

## Impact

- New Debian packages at run time: `charon-systemd` and `strongswan-swanctl` (6.0 in Debian 13).
- New kinds `ipsec_gateway`, `ipsec_connection` and `ipsec_policy` in the document, new API routes, new pages under
  Site-to-site VPN.
- `add-utm-import` can later bring gateways and connections; it cannot bring what only the other end knows.
