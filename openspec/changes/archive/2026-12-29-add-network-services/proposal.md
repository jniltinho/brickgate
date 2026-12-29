# Proposal

## Why

Internal networks expect name resolution, address assignment and time from their gateway, and UTM 9 provides them.
They were split from `add-firewall-platform`, which concentrates on filtering, IPv4 and IPv6, NAT and VPN, so that the
core can be finished and tested first.

## What Changes

- Recursive DNS resolver for allowed networks, with forwarders, per-domain request routes, static names, optional
  DNSSEC validation and cache flush.
- DHCPv4 server per interface, with static assignments taken from host definitions, and a lease list.
- NTP client and server.
- Host definitions gain optional MAC address, DHCP server, host name and reverse name.
- Depends on `add-firewall-platform`. Out of scope: DHCPv6, DHCP relay, custom DHCP options and dynamic DNS.

## Capabilities

### New Capabilities

- `network-services`: DNS resolver, DHCPv4 server and NTP server for the internal networks.

### Modified Capabilities

None. The new host fields are optional and described by `network-services`.

## Impact

- New Debian packages at run time: `unbound`, `kea-dhcp4-server`, `chrony` (instead of `systemd-timesyncd`).
- New pages under Network Services in the console, new automatic rules, new fields in the configuration document.
