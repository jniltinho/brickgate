# Proposal

## Why

Sophos UTM 9 (formerly Astaro) reached end of life on 30 June 2026, and its extended support ends on 31 December 2026.
Firewalls that still run it will get no more security fixes, and its successor is a different product with a different
way of working. go-astaro offers the core of a network firewall (packet filter for IPv4 and IPv6, NAT and VPN), with
the workflow administrators already know, on the current Debian stable.

## What Changes

- New single-binary application `go-astaro` (Go, Cobra CLI, Echo v5 API) with an embedded Vue 3 console (Vite+ `vp`,
  Tailwind 4), installed as a `.deb` on Debian 13. No asset is loaded from a CDN.
- Two processes from the same binary: an unprivileged web server and a small root agent that accepts only a typed
  configuration, never commands.
- Reusable network and service definitions, referenced by name everywhere, with "where is it used".
- IPv4 and IPv6 treated alike: the same rules, order and logging for both. Ethernet and VLAN interfaces, additional
  addresses, static routes and IPv6 prefix advertisement.
- Ordered firewall rules (allow, drop, reject) with groups, logging and automatic rules; default policy is to block
  and log.
- NAT for both families: masquerading, SNAT, DNAT, full NAT, 1:1 NAT (prefix translation in IPv6) and exceptions.
- Remote access VPN with OpenVPN: accounts, personal certificates, profiles that say which networks each account
  reaches, one definition per account for use in rules.
- Every change is a numbered revision. The ruleset is replaced in one step; when the network changes too, traffic
  stops until the result is verified. Changes that can cut the administrator off are undone automatically unless
  confirmed.
- Dashboard with charts (Chart.js), live firewall log, changelog, backup and restore.
- Data in SQLite by default, or in MariaDB.
- A lab: two virtual machines around the firewall, and network-namespace tests, so that nothing is tried on a
  production firewall.
- DNS, DHCP and NTP servers are in the change `add-network-services`, to be done after this one.
- Import from an Astaro / UTM 9 backup file is in the change `add-utm-import`, also after this one.
- Out of scope, each a candidate for a later change: site-to-site VPN and IPsec (see `add-site-to-site-vpn`), WireGuard, intrusion prevention,
  country blocking, QoS, uplink balancing and policy routes, PPPoE, bridges and link aggregation, OSPF and BGP, DHCPv6
  prefix delegation, time periods, MAC lists, availability groups, one-time passwords and external authentication,
  high availability, an installer ISO.
- Not planned: e-mail, web filtering, antivirus, wireless, RED and endpoint features.

## Capabilities

### New Capabilities

- `admin-access`: sign-in, roles and sessions, and from which networks the console and the shell can be reached.
- `configuration-lifecycle`: revisions, validation, atomic application, confirmation and automatic undo, behaviour at
  boot, changelog.
- `object-definitions`: network and service definitions, groups, automatic interface definitions and references.
- `network-interfaces`: Ethernet and VLAN interfaces, IPv4 and IPv6 addresses, default gateway, static routes and
  prefix advertisement.
- `firewall-rules`: ordered packet filter rules, default policy, automatic rules, ICMP and advanced settings.
- `nat-rules`: masquerading and address translation rules.
- `remote-access-vpn`: OpenVPN server, VPN accounts, profiles, client files, revocation and connections.
- `monitoring`: dashboard, charts, firewall log and live log.
- `backup-restore`: export, scheduled copies and restore of the configuration.
- `web-console`: navigation, object lists, forms, language, themes and API description.
- `packaging`: package, first setup, command line and lab.

### Modified Capabilities

None — this is the first change of the project.

## Impact

- New private repository `go-astaro`. The name uses a third party's trademark: it must be reviewed before publication.
- Go dependencies: `labstack/echo/v5`, `spf13/cobra`, `gorm.io/gorm` with `libtnb/sqlite` (pure Go) and
  `gorm.io/driver/mysql`, `pelletier/go-toml/v2`, `golang.org/x/crypto`, `vishvananda/netlink`,
  `florianl/go-nflog/v2`, `miekg/dns`, `filippo.io/age`.
- Frontend dependencies: `vue`, `vue-router`, `chart.js`, `lucide-vue-next`, `tailwindcss` 4, `vite-plus`.
- Debian packages used at run time: `nftables`, `systemd` (networkd), `openvpn`. MariaDB is optional and may be on
  another machine.
- The application takes over the network configuration of the machine it is installed on.
