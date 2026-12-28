# Design

## Context

Greenfield project; see proposal.md for motivation. The shape follows the author's `ad-manager` and `go-webbackup`: a
Cobra binary, an Echo v5 API, a Vue 3 SPA built by Vite+ into `web/dist` and embedded with `go:embed`, TOML plus
environment configuration, GORM, English everywhere with a pt-BR catalogue.

The functional reference is the UTM 9 administration guide shipped in the user's installation ISO. The product licence
forbids reverse engineering, so packages of the ISO are not unpacked and no code, text or image is reused.

Sizing reference: a real UTM in service with about 600 network definitions, 200 services, 100 rules, a VLAN trunk and
dual-stack public networks.

## Goals / Non-Goals

**Goals:**

- The packet filter never passes through a state that is neither the old nor the new configuration.
- An administrator who makes a mistake over the network gets back in without a console.
- A flaw in the web process does not give root.
- The kernel forwards nothing before a ruleset is loaded, and keeps filtering if both processes die.

**Non-Goals:**

- Several firewalls managed from one console.
- Coexistence with another manager of nftables or addresses on the same machine.
- Distributions other than Debian 13 (the current stable; the next stable replaces it when released), architectures
  other than amd64.
- Filtering the traffic the firewall itself originates.

## Decisions

### 1. Layout

```
main.go                cmd/{root,server,agent,setup,status,confirm,rollback,backup,access,user,version}.go
internal/config        process settings (TOML + GO_ASTARO_*), strict keys
internal/model         the typed configuration document: pure data, validation, references
internal/store         GORM, SQLite (WAL) or MariaDB: revisions, accounts, sessions, metrics
internal/service       business rules, authorization, changelog
internal/server        Echo routes, sessions, SPA fallback, openapi.yaml
internal/agent         unix-socket API, apply, confirm timer, address and DNS watchers, VPN, firewall log
internal/render        document + runtime facts → nftables, networkd, openvpn (pure functions)
frontend/ web/         Vue 3 + JavaScript + Tailwind 4; embed.go + dist/
packaging/ lab/        nfpm, systemd units; Vagrant (VirtualBox)
```

`internal/render` has no I/O: input document and facts, output files. This is where most tests are (golden files).

### 2. Two processes, one typed document between them

`go-astaro server` runs as the user `go-astaro` with no capability; port 4444 needs none. `go-astaro agent` runs as
root and listens on `/run/go-astaro/agent.sock`, mode 0660, group `go-astaro`, checking the peer with `SO_PEERCRED`.

The agent's API is small: apply a document, confirm, roll back, status, live facts (addresses, counters, VPN
connections), replace the account list, issue or revoke a VPN certificate, end a VPN connection, create or open a
backup. It receives the whole typed document, validates it again with `internal/model`, and renders every file itself.
No operation carries a command, a path or file content.

What this does not give: whoever controls the web process can still send a valid but permissive configuration, or ask
for a VPN client file. The split removes arbitrary code execution as root, not control of the firewall. UTM's WebAdmin
had a remote code execution flaw before sign-in (CVE-2020-25223), which is why the console is also limited by network
(decision 8).

Alternative: one root process. Rejected for that reason. D-Bus: rejected, more machinery for one client.

### 3. Configuration as a document of typed objects

An object has an id, a kind, a name and data, decoded into one Go struct per kind. `ref` tags on the fields say what
they may refer to, so references, where-used and their validation are one function for every kind. References are by
id, so a rename changes nothing else; a delete of a referenced object is refused with the list of users. The order of
the objects is the position of the rules.

A revision stores the complete document (compressed JSON), its author, time and the list of changed objects, and the
current configuration is the last revision not undone. There is no separate table of objects or references, so a
revision cannot disagree with them; an object keeps the revision that last changed it, which refuses stale edits. The
revision number is the primary key and the lock: of two processes that write from the same revision, one gets it.
About 6000 objects are read in memory in milliseconds, so no query needs their columns. That gives the changelog,
undo and backup from one mechanism. Accounts, sessions, certificates and password hashes are **not** in the document:
undoing a firewall change must not bring back an old password.

The self-signed certificate and its key are files of the web process; an uploaded or restored one is in the database
next to the accounts, so that a restore replaces both in one transaction. Each new connection gets the certificate of
that moment. Copies made in the console, by hand or daily, are in the database too and never have the VPN keys:
encryption would not hide them from the process that knows the passphrase. The complete backup (`go-astaro backup`, root
only) adds them: authority, server certificate and `tls-crypt-v2` key; the serial and address of each account are with
the accounts. The daily copy leaves them out because it lies on the same disk. A file is sealed with AES-256-GCM under a
key of its own, derived from the passphrase with Argon2id. How a restore is undone is in decision 6.

Alternative: one table per kind. Rejected: revisions, references and export would be written once per kind.

### 4. nftables: one owned table, replaced in one transaction

The agent renders a single table and loads it with `nft -f -`, after `nft -c -f -`:

```
add table inet go_astaro
delete table inet go_astaro
table inet go_astaro { … }
```

One file is one kernel transaction, so there is no instant without rules. This holds for the ruleset only; decision 6
says what happens when the network changes as well. Established connections live in conntrack and survive. `flush
ruleset` is never used.

Alternatives: `google/nftables` over netlink — no text to review, compare in tests or load at boot without our binary;
`sigs.k8s.io/knftables` — made for incremental updates of large service maps, while here every apply is a full
replacement. Both would add a dependency to save one `exec`.

Tried with nftables 1.1 in a network namespace: this replacement, prefix translation in both families, `ct original`
and helpers load. Chain names need a prefix, since `dnat` or `fwd` are keywords.

Values interpolated into the file are only parsed addresses, numbers, interface names checked against a strict
pattern, and object ids. Names and comments typed by users never reach the ruleset.

### 5. Packet path

| Hook | Order |
|------|-------|
| prerouting, raw | anti-spoofing (reverse path; unspecified and link-local sources are exempt) |
| prerouting, dstnat | console and shell protection (accept: ends translation), then NAT rules by position |
| input | IPv6 off, loopback, established, invalid, console and shell, ICMP settings, user rules by position, automatic rules of services, default |
| forward | IPv6 off, established, invalid, ICMP settings, automatic rules, user rules by position, default |
| output | accept |
| postrouting, srcnat | NAT rules by position, then masquerading |

As in UTM, DNAT happens before filtering (rules see the translated destination) and SNAT after (rules see the original
source). Accepting the console's own traffic first in the translation chain keeps a DNAT of "all services" from taking
the console away.

The connection mark carries what a later hook must know: 24 bits for the number of the translation rule chosen in
prerouting (from its id, so that reordering does not hand an open connection to another rule), 8 bits for the apply counter. Full NAT is a destination translation plus a source translation that matches
that rule number, and so does the automatic rule of a translation; matching the original destination would also catch
overlapping rules. 1:1 NAT uses prefix translation (`snat|dnat ip prefix to`, `ip6 prefix to`), with conntrack.
Masquerading covers IPv4 unless IPv6 is chosen too, since most IPv6 networks should keep their addresses.

The `inet` family gives one chain for both protocols. Ports are matched with `meta l4proto` and `th dport`, which skip
IPv6 extension headers; `ip6 nexthdr` would not.

**User rules and the firewall's own addresses.** UTM's manual does not say what "Any" as destination means for traffic
to the firewall itself. Ours is explicit: an allow rule opens a port of the firewall only if its destination names one
of the firewall's own addresses; a drop or reject rule whose destination includes the firewall applies to it as well.
So "LAN → any service → Any → allow" does not open the firewall's services, and "bad host → Any → drop" does protect
them. The automatic console rules come before both.

**Interface binding.** A definition bound to an interface also matches the incoming interface (as source) or the
outgoing one (as destination). "Internet" is `0.0.0.0/0` or `::/0` bound to the interface with the default gateway. A
rule is therefore expanded per combination of address family and interface, with sets for addresses and ports. A
binding as destination is refused where there is no outgoing interface: destination translation, which runs before
routing, and traffic to the firewall.

### 6. Apply, confirm, undo

```
validate → render → check (nft -c) → load → verify → active
                                                             └ failure → load the last good one, report
```

- Only the nftables step is a transaction. When interfaces, addresses or routes change, the agent first loads the new
  ruleset with forwarding and input closed, except console and shell, changes the network, verifies it, and then opens
  forwarding; the way back does the same. Traffic through the firewall pauses for those seconds instead of crossing a
  mixture of two configurations.
- The agent keeps `active` and `last-good` (document and rendered files) in `/var/lib/go-astaro-agent`, root only,
  written with fsync and rename.
- Whether a change is risky is decided on the rendered result, not on the page where it was made: if the network
  files, the console and shell rules, anti-spoofing, or the VPN server and profiles differ, it waits for confirmation:
  60 seconds, counted by the agent. No answer, a crash or a reboot means `last-good`. The confirmation must arrive
  over a TCP connection accepted after the change: the server notes when each connection began, closes the idle ones
  on activation and refuses to confirm over an older one, which would only prove that conntrack works.
- Undoing deletes the conntrack entries whose mark has the counter of the undone apply, so that a connection it
  allowed does not outlive it. A counter still present in conntrack is not reused: the agent takes the next free one
  of the 255, and refuses the apply if there is none. Other changes are refused while one is waiting.
- Every other change is final once verified: the rendered console rules are the same as before. An administrator
  connected through the VPN has one more path to lose, so for that session any change to the rules for traffic to the
  firewall itself also waits for confirmation.
- The database records a revision as pending before calling the agent. At start-up and after a lost connection the
  server asks the agent which revision is active; the agent's answer wins. A restore puts accounts and certificate
  into use at once and keeps the previous ones until the confirmation, so the test covers them too. It always waits, for
  three minutes, because the administrator has to sign in again with a restored account; no account or certificate
  changes meanwhile, since the undo would lose it.

Interfaces: `systemd-networkd` files `10-go-astaro-*` with `networkctl reload`, and explicit deletion of VLAN devices
that no longer exist, or whose tag or card changed, since a reload neither removes a device nor changes its tag.
Alternative: netlink calls of our own. Rejected: networkd already does the DHCP client, router advertisements in both
directions, VLANs and boot. `IPv6AcceptRA=no` is written wherever IPv6 is not automatic, because the kernel default
differs with forwarding. A card that lost its link-local address while it stayed up gets it back, because the kernel
finds no neighbour for a forwarded IPv6 packet without one.

Reloading keeps established connections, so a connection allowed by a removed rule lives until it ends. UTM users know
this; the console says so.

### 7. Boot and failure

`go-astaro-boot.service` runs before `network-pre.target`, networkd and OpenVPN. It puts the network files of
`last-good` in place, discarding those of a change that was waiting, and loads its ruleset with `nft` alone. If that
fails it loads the closed ruleset, which forwards nothing and allows only console and shell from their allowed networks;
if `last-good` itself cannot be read, one that answers nobody until the server, which has the configuration in its
database, sends it to the agent again. The agent alone switches forwarding on, always after a
whole ruleset is loaded, and off when there is none; the package does not touch it. The ruleset stays in the kernel if
the agent or the server stops.

### 8. Console access

HTTPS only, port 4444, self-signed certificate made on the first start, one named in the process settings (for example
from Let's Encrypt), or an uploaded one. Allowed networks are filtered by
nftables **and** checked by the server against the peer address. "Any" needs an explicit acknowledgement. Sessions:
random token in an `HttpOnly`, `Secure`, `SameSite=Strict` cookie, stored hashed; state-changing requests need the
`X-Requested-With` header and a matching `Origin`, as in go-webbackup. Passwords: bcrypt, length limited to its 72
bytes, sign-in throttled per account and address.

First setup is a console command, not a web page: there is never a moment in which whoever arrives first on the
network becomes administrator.

Setup adopts the cards as they are configured at that moment and takes them over from ifupdown, whose files are kept in
`before-setup` of the agent's directory; NetworkManager is refused. The first configuration waits for a confirmation at
the terminal like any risky change. Without it, after a lost connection or after a power cut, everything returns, and
the same operation gives the network back when the package is removed. A restore on an empty machine follows the same way.

### 9. Dynamic names and addresses

The agent resolves DNS hosts and DNS groups through the name servers configured for the firewall, honouring TTL
between 60 seconds and one hour, and looks at the interface addresses every 2 seconds. A change renders and loads the ruleset
again, without a new revision. A failed lookup keeps the last known addresses, stored on disk so that boot has them. A
name never resolved matches nothing, and the console marks it.

Without a configured name server, those of the machine itself are used. The agent asks the servers itself (UDP, then TCP for a long answer), because the resolver of the system hides the TTL.
Answers are sorted, so that a server that rotates them changes nothing. Loopback, multicast and unspecified addresses in
an answer are ignored. After the setup took the network over, the same servers are written to `/etc/resolv.conf`.

### 10. OpenVPN

The agent writes the server configuration and runs OpenVPN from Debian as its child, on the device `tun-ga0`, which has
automatic definitions like any interface. OpenVPN depends on the agent for each authentication, so a unit of its own
would bring nothing: it ends with the agent and the agent starts it again if it falls. A restart of the agent therefore
ends the connections, and clients return by themselves within a minute; a restart of the web process does not.

- **Management socket.** In a directory 0700 of root, with `management-client-user root`: whoever reaches it can
  approve clients.
- **Authentication over that socket.** With `management-client-auth` OpenVPN asks the agent, over a Unix socket, about
  each client. The agent checks certificate serial, that the certificate name is the account ("account-N", which a new
  user name does not change), password (bcrypt),
  profile and throttle, and answers with the account's addresses and routes. No script runs, and it does not depend on
  the web process, which collects the events (connections, refusals, ends) every few seconds and records them.
  Alternative: `auth-user-pass-verify` with a script; rejected, a process per attempt and a password
  passed through a file or the environment.
- **Accounts.** The agent keeps a copy of the VPN accounts (name, hash, serial, addresses, enabled), replaced by the
  server on each change and after each reconnection. Each list has a version from the database and the agent stores
  the last one accepted: an older list that arrives late is refused. It is outside the revisioned document, so undoing
  a configuration cannot bring back a revoked access.
- **Certificates.** The agent creates the authority (ECDSA P-256, `crypto/x509`) and keeps its key, root only. It
  returns a client file once, with the private key, and stores only the serial: a certificate is valid when its serial
  is the current one of the account, which makes a new file or a revocation immediate without a CRL.
- **Protection.** `tls-crypt-v2`, one key per client; `tls-version-min 1.2`; AES-GCM and ChaCha20-Poly1305 only; no
  compression; `remote-cert-tls` in both directions; OpenVPN drops root after start.
- **Addresses.** `topology subnet`, fixed addresses pushed per client. OpenVPN refuses other source addresses from a
  client, so "name (VPN)" in a rule identifies the account.
- **Full tunnel.** `redirect-gateway def1 ipv6`. Every client always gets an IPv6 address, from a random private /64
  if the administrator gives no pool, because the client installs the IPv6 route only with one. Without IPv6 Internet
  the firewall drops that traffic: it does not leak at the client.
- Compression, legacy ciphers and several connections per account exist in UTM and are left out on purpose.

UDP on IPv6, which UTM does not support, works with a dual-stack socket. Kernel offload (DCO) is left off: it needs a
module that Debian 13 does not enable by default.

### 11. Firewall log

Rules log to an NFLOG group with a prefix that carries only the rule id. The agent reads it with
`florianl/go-nflog/v2` and writes JSON lines to `/var/log/go-astaro/firewall-<time>.log`, group readable; a file ends
with its day or with a tenth of the space. The server reads those files backwards for search. The live log asks each
second for what follows a place in the files: with it each request passes the same check of session and network as any
other, and nothing is left open when a browser goes away, which server-sent events would need code for. A rate limit
in nftables protects disk and CPU during a flood, and the size cap removes the oldest part first. Counters before and
after the limit tell how many packets were not written; others count what was allowed and blocked.

Alternative: rows in SQLite. Rejected: a flood would compete with configuration writes.

### 12. Database

GORM with `libtnb/sqlite` (pure Go, WAL), the default, or `gorm.io/driver/mysql` for MariaDB, chosen by `db_driver`
and `db_dsn` in the process settings; the DSN has a password, so the file is 0640 `root:go-astaro` and the value never
reaches a log. The document is decoded in Go, never queried in SQL, so both databases behave alike. Tests of
`internal/store` run on both; failures of the connection are simulated with `go-sqlmock`.

The database is needed to edit, not to filter: the agent has its own files. With MariaDB on another machine its
address must stay reachable, and an outage only stops changes and sign-ins.

### 13. Charts

The server takes a sample per minute from the agent (bytes per interface, CPU, memory, packets allowed and blocked,
VPN clients) and keeps seven days in the database; longer periods are grouped in the query. The console draws them
with `chart.js`, importing only the line controller and its parts, in one component that takes colours from the theme,
and offers the same data as a table. The live dashboard values do not go through the database.

### 14. Console

Same menu order as UTM for what exists: Dashboard, Management, Definitions, Interfaces & Routing, Network Protection,
Remote Access, Logging. Object fields accept picking, dragging from a side list, and creating the object on the spot.
The default theme, `classic`, follows UTM 9 closely: grey gradient header, white panels, orange section lines, blue
links, square corners, dense lists. Logo, icons, images and texts are our own. One file per theme, as in ad-manager
and go-webbackup: `themes/contract.css` names the colour roles, components use only those roles, and each theme file
gives them values. The set is `classic`, `admanager` and the nine of go-webbackup; a new theme is a file, its import
and a line in `themes.js`.

Three screens are designed and tested: 1920×1080, 2560×1440 and 3840×2160. UTM has a fixed page of about 980 pixels;
here the page fills the width, with a base size in `rem` that grows from 14 px at 1920 to 24 px at 3840, and icons in
SVG. The minimum is 1280 CSS pixels, which covers 4K at 200% and Full HD at 150%. No phone or tablet layout: fewer
states to build and test. The API document `openapi.yaml` is hand-written, with a test that compares it with the
routes.

### 15. Tests

Golden files for `internal/render`; `nft -c` on every golden ruleset; behaviour tests that build LAN, firewall and WAN
network namespaces inside a privileged container and send real packets; and a Vagrant lab on VirtualBox (firewall, LAN
client, WAN host) for boot, networkd and the undo timer, which containers do not reproduce.

A UTM reference machine helps to compare behaviour. Sophos does not offer a ready VMDK that we could find, so
`docs/lab.md` describes installing it in VirtualBox from the user's own ISO. Images from third parties are not used.

## Risks / Trade-offs

- [A mistake locks the administrator out] → automatic undo by the agent, console rules ahead of user rules, `go-astaro
  rollback` and `go-astaro access reset` on the local console.
- [Rules expand: sources × services × destinations] → sets instead of one rule per combination; the target of 1000
  rules and 5000 definitions within 5 seconds is a test.
- [An unresolved name in a drop rule blocks nothing] → warning on the rule and on the dashboard.
- [Log limit hides packets during a flood] → the log records that messages were suppressed.
- [networkd takes over a remote server at setup] → setup shows the detected network, uses the same undo timer and
  keeps the previous files.
- [Kernel or nftables behaviour changes] → one supported distribution; behaviour tests run on its packages.
- [Account list in the agent out of date after a lost connection] → a change of accounts succeeds only when the agent
  has it; the whole list is sent again on reconnection.
- [The firewall is lost with the VPN authority] → it is part of the backup.
- [MariaDB behind the firewall itself] → documented; filtering never waits for it.
- [Trademark in the name] → private repository until the name is reviewed.

## Migration Plan

New installation only; there is nothing to migrate from in this change. The recommended path is to build go-astaro
next to the existing firewall, compare it in the lab, and swap in a maintenance window, keeping the old machine
powered off as the way back. Removing the package restores the network files saved at setup.
