# Design

## Context

Builds on the document, agent, rendering and undo of `add-firewall-platform`; see its design. Only what is new is
here.

## Goals / Non-Goals

**Goals:** the three services follow the same life cycle as the ruleset: rendered from the document, checked, loaded,
returned to the last good version on failure.

**Non-Goals:** authoritative DNS zones, high availability of leases.

## Decisions

| Service | Program | Why |
|---------|---------|-----|
| DNS | `unbound` | recursion from the root servers when no forwarder is set, DNSSEC, per-domain forwarding; dnsmasq does not recurse |
| DHCPv4 | `kea-dhcp4` | JSON configuration, `-t` check, leases in a documented file; ISC dhcpd is discontinued |
| NTP | `chrony` | in Debian, client and server in one |

- Files go to `/etc/go-astaro/generated/`, with systemd drop-ins that point the programs there.
- DNS access is limited twice: in unbound and by the automatic rule of nftables.
- Validation also covers domains sent to chosen servers. A route has the option "not signed", off by default, which
  becomes `domain-insecure`; it is never set silently.
- Kea reads requests through a raw socket, before nftables sees them, and needs it to answer clients without an
  address. DHCP is therefore limited in Kea (interfaces, known hosts), and no firewall rule applies to it.
- Once the resolver is enabled, the firewall itself uses it, also for DNS definitions.

## Risks / Trade-offs

- [An open resolver is abused for amplification] → the check is made on the addresses after expanding groups, not on
  the name of the object.
- [Static address inside the dynamic range] → a reservation in Kea excludes it from the range; an address with a
  current lease is refused, since Kea would not take it back at once.
