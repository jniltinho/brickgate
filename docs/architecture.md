# Architecture

The decisions, with their reasons and the alternatives, are in
[design.md](../openspec/changes/add-firewall-platform/design.md). This is the map.

```
 browser ──HTTPS──▶ go-astaro server            user go-astaro, no capabilities
                      │   database: revisions, accounts, sessions, measures
                      │
                      │ unix socket: a typed configuration, never a command, a path or the content of a file
                      ▼
                    go-astaro agent             root
                      │   last confirmed configuration, keys of the VPN
                      ├─▶ nftables              one table, replaced in one transaction
                      ├─▶ systemd-networkd      addresses, VLANs, routes
                      ├─▶ OpenVPN, strongSwan   its children
                      ├─▶ unbound, Kea, chrony  services of Debian with a file of go-astaro: names, addresses, time
                      ├─▶ tcpdump               as a user of its own, while somebody captures
                      ├─▶ Redis, ntopng         services of systemd without rights, only while network usage is on
                      └─▶ firewall log          files that the server only reads
```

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

1. The server validates the document and stores a revision as *pending*.
2. The agent validates it again, renders ruleset and network files, and lets `nft -c` check them.
3. It loads them. When the network changes, a closed ruleset is in place meanwhile.
4. If the change can cut the administrator off, it waits for a confirmation that arrives over a new connection.
   Otherwise, or when it is confirmed, the revision becomes *active* and the agent stores it as the last good one.
5. A failure, no answer, a crash or a power cut: the last good one.

Accounts are not in the document: undoing a rule must not bring an old password back.

## Tests

| Command | What it needs | What it tests |
|---|---|---|
| `make check test` | Go, Node | Format, lint, units |
| `make test-integration` | Docker | Real packets through network namespaces; MariaDB |
| `make test-browser` | Google Chrome | The console against the real server and agent, over a machine in memory |
| `make vm-test` | VirtualBox, Vagrant | The packets of `test-integration`, in a machine of its own |
| `make lab` | VirtualBox, Vagrant | The package between two hosts, and what goes wrong: see [lab.md](lab.md) |
