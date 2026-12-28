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

- The programs run as services of Debian, with a systemd drop-in that the agent writes: `/etc/unbound/go-astaro.conf`,
  `/etc/kea/go-astaro/kea-dhcp4.conf` and `/etc/chrony/go-astaro.conf`. The AppArmor profiles of Debian let each program read only
  its own directory. The dashboard warns when one of
  them should run and does not. Without its file a program does not start; when the package is removed the drop-ins go away.
- They are rendered again when an address or a card appears. Kea refuses its whole configuration when one card is
  missing, so a server of an absent card is left out until the card comes.
- The cache is emptied by a restart of unbound, which takes milliseconds: no control channel is opened for it.
- chrony replaces systemd-timesyncd (the packages exclude each other) and always keeps the clock of the firewall.
- At a start, what waits for the network waits at most 5 seconds: no interface is required, because a card without a
  cable must not hold the others, and systemd would wait two minutes for nothing. Kea looks for its addresses by itself.
- With DNSSEC the trust anchor is the file of the package `dns-root-data`, which Debian updates.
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
