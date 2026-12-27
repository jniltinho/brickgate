# go-astaro

Network firewall for Debian 13 with the working style of Astaro / Sophos UTM 9: reusable definitions, ordered rules,
NAT for IPv4 and IPv6, OpenVPN, one web console. One Go binary (Cobra, Echo v5) with an embedded Vue 3 console, on top
of nftables. Data in SQLite or MariaDB.

**Status: specification.** There is no code yet. The changes, in order:

1. [add-firewall-platform](openspec/changes/add-firewall-platform/proposal.md) — definitions, interfaces, IPv4 and
   IPv6 rules, NAT, OpenVPN, console ([design](openspec/changes/add-firewall-platform/design.md),
   [tasks](openspec/changes/add-firewall-platform/tasks.md))
2. [add-network-services](openspec/changes/add-network-services/proposal.md) — DNS, DHCP and NTP
3. [add-utm-import](openspec/changes/add-utm-import/proposal.md) — import of an Astaro / UTM 9 backup (`.abf`)

Independent project, not affiliated with or endorsed by Sophos. "Astaro" and "Sophos" are trademarks of their owner;
the working name must be reviewed before the repository becomes public.
