# Proposal

## Why

Two offices are joined today with OpenVPN, which uses one core of the processor for each tunnel, or with IPsec, whose two forms have to agree in
many fields. WireGuard runs in the kernel and has nothing to agree on but a public key for each end. BrickGate already uses it for people
(`add-wireguard`), where tunnels between sites were left out. For two BrickGate firewalls it can be both the fastest and the simplest.

## What Changes

- New page *Site-to-site VPN › WireGuard*, beside IPsec and OpenVPN: connections with a gateway, a port, local and remote networks and an automatic
  firewall rule, with the same list, states and actions as the other two.
- Each end makes its own key pair and shows its public key. The administrator copies the public key of each end into the other. No secret
  travels, and there is no file to protect.
- An end that only connects opens no port, and may be behind a router or have an address that changes.
- What holds for the other tunnels holds here: nothing leaves in clear while it is down, false sources are dropped, rules and counters see a device,
  and a change that can cut the administrator off waits for its confirmation.
- A guide, `docs/site-to-site-wireguard.md`, with diagrams and pictures of each step, as the ones of OpenVPN and IPsec. It is published
  together with the function.
- Depends on `add-site-to-site-vpn` and `add-wireguard`.
- Out of scope: a preshared key on top of the key pairs, a file for a firewall of another maker, one device with many offices, dynamic routing,
  and networks that overlap.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `site-to-site-vpn`: a third kind of tunnel, with its own way of joining the ends. The requirements about rules, about nothing in clear
  and about the confirmation apply to it as they are.

## Impact

- New kind `wireguard_site` in the document, a page, and texts in the three languages. No new package: `wireguard-tools` is there already.
- The route `GET /api/sites` also returns these connections, with a new field for the public key of this end. No other route is new.
- One UDP port for each connection that waits, open on one address only.
- The complete backup of root has the new private keys; the console backup does not.
