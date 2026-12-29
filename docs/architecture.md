# Architecture

The decisions, with their reasons and the alternatives, are in
[design.md](../openspec/changes/archive/2026-12-29-add-firewall-platform/design.md). This is the map.

![The server without rights, the agent with them, and what each one touches](diagrams/architecture.png)

- **server**, user `brickgate`: pages, API, sessions, database. It sends the agent a typed configuration by a unix socket,
  never a command, a path or the content of a file.
- **agent**, root, not on the network: checks the configuration again, applies it, and keeps the last confirmed one and
  the keys of the VPN. OpenVPN and strongSwan are its children; unbound, Kea and chrony are services of Debian with
  a file of BrickGate; tcpdump runs as a user of its own while somebody captures; Redis and ntopng have no rights, and run only
  while network usage is on. Snort, the engine of the intrusion prevention, is a package of its own and runs as `brickgate-ips` with
  `CAP_NET_ADMIN`, which its queues need, and everything else closed.
- **kernel**: the rules are one nftables table, replaced in one transaction. They stay when both processes stop.

| Directory | What is in it |
|---|---|
| `cmd` | The commands |
| `internal/model` | The configuration: kinds of object, references, validation. No input or output |
| `internal/render` | Configuration and addresses in, ruleset and files out. No input or output either |
| `internal/agent` | The only code that runs as root: apply, confirm, undo, boot, VPN, log |
| `internal/service` | What the console may do, and the bridge between database and agent |
| `internal/ntopng` | The few questions that the console asks ntopng |
| `internal/pcap` | Reads the headers of a capture, without rights |
| `internal/store` | SQLite or MariaDB |
| `internal/server` | Routes, sessions, `openapi.yaml` |
| `frontend` | The console (Vue 3), embedded in the binary |

## The life of a change

![What happens from saving a change until it is kept or undone](diagrams/change.png)

1. The server validates the document and stores a revision as *pending*.
2. The agent validates it again, renders ruleset and network files, and lets `nft -c` check them.
3. It loads them. When the network changes, a closed ruleset is in place meanwhile.
4. If the change can cut the administrator off, it waits for a confirmation that arrives over a new connection.
   Otherwise, or when it is confirmed, the revision becomes *active* and the agent stores it as the last good one.
5. A failure, no answer, a crash or a power cut: the last good one.

Accounts are not in the document: undoing a rule must not bring an old password back.

## VPN modules

Each kind of VPN has a file of its own in each layer, and what the kinds share is in `vpn.go` beside them.

| Kind | `internal/render` | `internal/agent` | `internal/service` | Console |
|---|---|---|---|---|
| Shared | `vpn.go`: places in a pool, profiles, guards against leaks and false sources, ports, size of TCP segments | `vpn.go`: the accounts, the end of connections when a pool changes, keeping a program running | `vpn.go`: accounts and their addresses | `kinds.js` |
| OpenVPN, accounts | `vpn_openvpn.go` | `vpn_openvpn.go`, `authority.go` | `vpn_openvpn.go` | `openvpn.js`, `OpenVPNConnectionsPage.vue` |
| WireGuard, accounts | `vpn_wireguard.go` | `vpn_wireguard.go` | `vpn_wireguard.go`, `store/devices.go` | `wireguard.js`, `WireGuardDevicesPage.vue` |
| OpenVPN, site to site | `vpn_site.go` | `vpn_site.go` | `vpn_site.go` | `sites.js` |
| IPsec, site to site | `vpn_ipsec.go` | `vpn_ipsec.go` | `vpn_ipsec.go` | `sites.js` |
| WireGuard, site to site | `vpn_wireguard_site.go` | `vpn_wireguard_site.go` | `vpn_site.go` | `sites.js` |

The ruleset asks every enabled object that is a `model.RemoteAccess` (a server for the accounts) or a `model.Tunnel` (a
connection to another firewall) for its device, addresses and port. From that come the guards of `forward` and `output`, the
source check, the rules of the profiles, the TCP limit, the overlap check of the pools and the confirmation of a risky change.

A new kind for the accounts:

1. `internal/model`: its settings with an embedded `Pool` and the methods of `RemoteAccess`; one line in `kinds`, one in
   `later()` and one in `Validate`.
2. `internal/render/vpn_NAME.go`: its configuration and the file of a client. Nothing in `ruleset.go`.
3. `internal/agent/vpn_NAME.go`: a type with `use`, and with `review` for a change of the accounts; one line in the list
   `vpns` of `New`. The fixed addresses of its clients go into `Members.Addresses`; from them come the rules of the profiles.
4. `internal/service/vpn_NAME.go`, its routes, and its page.

A new kind of tunnel is the same with `Tunnel` in place of `RemoteAccess`, and one line in `kind` of `internal/render/vpn.go`.

## Tests

| Command | What it needs | What it tests |
|---|---|---|
| `make check test` | Go, Node | Format, lint, units |
| `make test-integration` | Docker | Real packets through network namespaces; MariaDB |
| `make test-snort` | Docker | Snort reads the configuration of the intrusion prevention; the first time it builds the package |
| `make test-browser` | Google Chrome | The console against the real server and agent, over a machine in memory |
| `make vm-test` | VirtualBox, Vagrant | The packets of `test-integration`, in a machine of its own |
| `make lab` | VirtualBox, Vagrant | The package between two hosts, and what goes wrong: see [lab.md](lab.md) |
