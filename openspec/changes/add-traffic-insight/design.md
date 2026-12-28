# Design

## Context

Motivation: [proposal.md](proposal.md). The web process has no privilege; the agent, as root, takes typed requests over
a unix socket (`internal/agent/socket.go`). OpenVPN and strongSwan are children of the agent (`vpn.go`, `ipsec.go`).
`internal/service/monitor.go` measures every 5 seconds and stores a `Sample` per minute.

What is said here of ntopng was read in December 2026 in its guide, in its public source (branch `7.0-stable`) and in
the index of its repository. The package is built with parts that are not public, so what depends on it was then run, on
28 December 2026, in a clean Debian 13 machine with 2 processors and 4 GB: see *What was measured*.

| Fact | Source |
|------|--------|
| `apt-stable/trixie/x64` has `ntopng 7.0.261221-30814`, section `free`; it depends on `ntop-license`, section `non-free` | [index](https://packages.ntop.org/apt-stable/trixie/x64/Packages) |
| `pfring` recommends `pfring-dkms`, which needs `dkms` and `linux-headers-amd64`; `ntopng` recommends `nmap` | the same, and `all/Packages` |
| The Community edition is under GPLv3 and needs no licence key; without one, 7.0 starts as Community. Up to 6.x it was Enterprise for ten minutes, and `--community` is now ignored | [product](https://www.ntop.org/products/traffic-analysis/ntopng/), [7.0 in practice](https://www.ntop.org/ntopng-7-practice/), `src/Prefs.cpp` |
| After installing, its service is started and enabled, with HTTPS on port 3001 and the user `admin`, password `admin` | [guide](https://www.ntop.org/guides/ntopng/installation.html), `packages/etc/ntopng/ntopng.conf`, `src/Redis.cpp` |
| 8 interfaces in Community | [sizing](https://www.ntop.org/guides/ntopng/performances/hardware_sizing.html) |
| 256 local hosts and 131,072 flows are what is *suggested*: over them the public source shows a notice and goes on. What stops new hosts and flows is `-x` and `-X`, never under 1,024 | `include/ntop_defines.h`, `src/Prefs.cpp`, `predicates_defined_toasts.lua` |
| Without the module of PF_RING it captures with libpcap | `src/main.cpp` |
| A local host is forgotten after 300 idle seconds, a remote one after 60; its counters then begin again | `include/ntop_defines.h` |
| Series of hosts and applications are written to disk by default | [guide](https://www.ntop.org/guides/ntopng/basic_concepts/timeseries.html), `prefs_menu_schema.lua` |
| A job of cron, as root, updates the package when a key in Redis says so | `packages/etc/cron.d/ntopng`, `ntopng-utils-manage-updates.in` |

### What was measured

| Question | Answer |
|---|---|
| Packages with `--no-install-recommends` | 186 MB; no compiler and no kernel module. With what apt recommends, 63 packages |
| After installing | `ntopng`, `redis-server` and `pf_ring` run; the job of cron runs each minute as root |
| Edition without a key | Community; every operation of decision 1 answers, also with the token of an unprivileged user |
| First sign-in | Until the first password is changed on a form, every operation answers with a redirect to it, also with the right password |
| Users and tokens | Keys in Redis. Written there *before* ntopng starts, they count: 1.5 s after the start the token answered and `admin` with `admin` was refused |
| Wrong token | A redirect to the sign-in page, never an error |
| `application` | `TLS` filters. A name in two parts is ignored without an error, and gives every flow |
| Root | Not needed: `CAP_NET_RAW` is enough, and it works with every protection of decision 5, `MemoryDenyWriteExecute` too |
| `not vlan` | Traffic of a VLAN appears on the VLAN only |
| Packets that the kernel joined (GRO, GSO, TSO) | Dropped: everything over the MTU counts for the interface and for no host. Of 44 MB, a host got 0.02; without joining, 42 |
| 1,000 local hosts, 4,000 flows | Nothing refused and nothing lost; 212 MB of memory; `custom_data` 0.12 s and 112 kB |
| Forwarding between two virtual cards, ends without TSO | 17 Gbit/s as Debian comes; 7 to 8 without joining on the watched card; 4 to 5 with ntopng too |
| Series on the disk | 193 files in six minutes; with the settings of decision 7, four, all of the interface and none of a host |

## Goals / Non-Goals

**Goals:** answer who, what, where to and how much; keep filtering untouched if ntopng is slow, fails or is absent.

**Non-Goals:** a copy of ntopng, or a proxy or administration page for it.

## Decisions

### 1. Pages of our own over the API, not the interface of ntopng in a frame

One sign-in, one language and one look, and no second web application to protect. The console process asks a fixed list
of operations under `/lua/rest/v2/` and gives the browser its own typed answers; the browser never chooses a path.

| Need | Operation (`GET`) | Parameters |
|------|-------------------|------------|
| Interfaces, by name of the device | `get/ntopng/interfaces.lua` | none |
| Counters of an interface, number of hosts and flows | `get/interface/data.lua` | `ifid` |
| Applications of an interface | `get/interface/l7/stats.lua` | `ifid`, `ndpistats_mode=sinceStartup`, `collapse_stats=false` |
| Hosts now | `get/host/active.lua` | `ifid`, `mode`, `sortColumn=thpt`, `sortOrder=desc`, `currentPage`, `perPage` |
| One host | `get/host/data.lua` | `ifid`, `host` |
| Counters of every host by application | `get/host/custom_data.lua` | `ifid`, `field_alias` |
| Flows | `get/flow/active.lua` | `ifid`, `host`, `application`, `flowhosts_type`, order and page as above |
| Alerts of a host | `get/host/alert/list.lua`, `get/flow/alert/list.lua` | `ifid`, `ip`, `epoch_begin`, `epoch_end`, `length`, `format=json` |

All are in the [published API](https://www.ntop.org/guides/ntopng/api/rest/api_v2.html) and in the public source, and
none checks for a paid edition; the guide itself names no edition for them. `flowhosts_type` is only in the source.
Each answer is `{rc, rc_str, rsp}`. Two traps: without a valid sign-in the answer is a redirect and not an error, so the
client follows none; and `l7/stats` answers with an error without `ndpistats_mode`, and folds the small applications
into "Other" without `collapse_stats=false`.

`l7/stats` and the counters are totals since the start. What an application uses *now* is the difference between two
readings, taken every 5 seconds only while somebody looks. One reading serves every browser.

The client is in a package of its own, `internal/ntopng`: a constant address, no proxy, no redirect, 10 seconds and
32 MiB at most, and types that keep only what is shown.

Alternatives: nDPI inside the agent (cgo, and a parser of hostile packets in the root process); only the counters of
conntrack (no applications). The second stays as the way out if the free edition ever stops being enough.

### 2. Installed by the administrator, configured by the agent

The package comes from the repository of ntop, always the stable one, never the nightly builds. The source is GPLv3, but
the binary needs a non-free package and is built with parts that are not public. So it is not redistributed: the
console shows whether it is installed, and `docs/network-usage.md` how to do it:

- the repository added by hand with its key in `signed-by`, and not the script that ntop pipes into a shell as root. On
  28 December 2026 that script also asked for a file that did not exist for Debian;
- a preference of apt that takes from it only `ntopng`, `ntopng-data`, `pfring`, `ndpi` and `ntop-license`;
- `--no-install-recommends`, so that no compiler and no foreign kernel module comes to the firewall;
- updates by hand, since `unattended-upgrades` follows only Debian, and `redis-server.service` turned off when nothing
  else uses it: our service does not, and the job of cron named above obeys whoever writes in it.

### 3. Capture on the internal cards

On the Internet card every host has already been translated to the address of the firewall. Capturing the interfaces
that the administrator marks (usually Internal and VLANs) sees the real host. An interface with the default gateway is
accepted with a warning.

- **Local networks** (`-m`) come from the addresses of the marked interfaces, also those given by DHCP
  (`render.Facts`), and from the static routes that leave through them. Without the routes, the hosts behind an internal
  router would count as remote and be missing in the history. A change of address restarts ntopng.
- **VLANs**: a card also sees the tagged packets of its VLANs. The filter `not vlan` (`-B`) keeps each packet on one
  interface.
- **Two captured interfaces** see the traffic between them twice, and a flow between two local hosts counts for both.
  So totals are read per interface, never added together, and hosts are never summed to give an interface.
- **No promiscuous mode** (`--no-promisc`): only what the firewall handles is measured.

### 4. Nothing of ntopng listens on the network

`render.Usage` writes `/run/go-astaro/ntopng.conf`, without a secret:

| Option | Why |
|--------|-----|
| `-w=127.0.0.1:3000`, `-W=0` | HTTP on loopback only, HTTPS off. By default it would open both, on every address |
| `-r=/run/go-astaro-usage/redis.sock` | A Redis without a port |
| `-n=2` | Reads the names in DNS answers that pass, and asks nothing itself |
| `--offline` | No downloads of lists and no contact with ntop |
| `-x`, `-X`, `--limit-resources` | The size of decision 5 |

**A Redis of its own.** Redis has the sessions and tokens of ntopng, and the one of Debian has no password: any process
of the machine could read and change them. `go-astaro-usage-redis.service` runs the same program with `port 0`, a socket
for our user only, a limit of memory, and nothing saved to disk. Alternative: the shared one, with a password in the
configuration of ntopng; it changes a service that may belong to something else.

**Sign-in stays on.** Redis keeps nothing on the disk, so it starts empty. While only Redis runs, the agent writes what
ntopng reads at its start: a random password for `admin`, which nobody knows, an unprivileged user who may see alerts,
and its random token. So there is no moment with a known password. ntopng is bound to that Redis, and systemd starts neither
again by itself: whichever ends, the agent begins from the start, with an empty Redis and a new token. Without
these keys ntopng is not started. The token lives in
the memory of the agent and of the console process, which gets it over the socket (`GET /usage`) and sends it as
`Authorization: Token …`. It follows the rules of every secret here: never in an argument, log, changelog or answer.
Alternative: `--disable-login 0`, no sign-in from the machine itself. Simpler, but every local user would be
administrator of ntopng and see what everybody does.

**The service of the package stays off.** A drop-in for `ntopng.service`, with the condition that
`packaging/systemd/strongswan.conf` has, keeps it from starting on a machine that go-astaro runs.

### 5. It cannot take the firewall down

ntopng reads what attackers send. It is not a child of the agent as OpenVPN is: a child shares the limits, the rights
and the fate of the agent. The package ships `go-astaro-usage.service`, not enabled, which the agent starts, stops and
asks for its state with `systemctl`, as `machine.go` does with SSH.

- User `go-astaro-usage`, made by `postinst`. The only capability is `CAP_NET_RAW`. `CAP_NET_ADMIN` could change the
  firewall, and is not needed.
- `CAP_NET_RAW` can also send: who takes over ntopng could write forged packets to a captured card, past the packet
  filter. The kernel has no right to receive only. This is what the feature costs, and the guide says it. What remains
  closed is everything else: files, programs, the configuration, and connections of its own.
- `IPAddressDeny=any` with `IPAddressAllow=localhost`: even a wrong option opens nothing and sends nothing out.
- `MemoryMax=50%` of the machine and no swap, a high `OOMScoreAdjust`, low weights of processor and disk, a limit of
  tasks, and the protections that `go-astaro.service` has. ntopng needed 212 MB with 1,000 hosts.
- `-x` 4,096 and `-X` 32,768 under 4 GB of memory, and 16,384 and 131,072 from there on. Under 2 GB the page warns.

Capture is a copy: a full buffer loses statistics, not packets. It is not free, though: the kernel makes the copy while
it forwards. The larger cost is another one: on the
watched cards, and on the card of a watched VLAN, the agent turns off what joins packets (`ethtool -K … tso off gso off gro off`), or
the hosts would be missing nearly everything. It does so while the feature is on and returns what was on before. Up to one or two Gbit/s nobody
notices; the page of the settings and the guide say it.

What happens when it goes wrong, for which `internal/agent/usage.go` has one loop as `ipsec.go` has:

| Case | What the firewall does | What the console shows |
|------|------------------------|------------------------|
| Not installed | nothing is started; the change is saved | "ntopng is not installed", and how to |
| Wrong option, port 3000 in use | the agent tries again, up to 5 minutes apart | failed, with the last message |
| Stops, or its memory ends | the same | failed, and that memory ended when it was so |
| Runs and does not answer | after three questions of 10 seconds without an answer the agent restarts it, at most every 5 minutes | failed |
| Another answer than expected | nothing | "not understood", with the version of the package |
| Agent stopped | it stops ntopng at its end, and starts a new one later | as for every feature |

A failure of this feature never refuses or undoes a change of the configuration. The state is a `Feature` of the
dashboard, *Network usage*, with a `Warning` that links to the page.

### 6. History of our own

Once a minute the console process reads the counters by application of every host with one call per interface
(`custom_data`, with `ip`, `name`, `localhost`, `seen.first`, `bytes.sent`, `bytes.rcvd` and `ndpi`), keeps the local
hosts, and adds the difference to the hour. Remote ones are left out: they are the whole Internet, and would push the
people of the network out of the table. Where to is answered by the flows of now.

- **Restart of the console.** The rows of the hour of now are read back before anything is added, as `monitor.go` does.
- **Deleting a host** takes the same lock as writing the hour, and removes it from memory and database under it.
- **Counters that begin again.** A smaller counter began again, which `since` in `monitor.go` already does; so did a
  host whose `seen.first` is after the last reading. The first reading after a start of the console or of ntopng counts
  nothing of a host that was there before. So traffic may be missing around a restart, and is never counted twice.
- **Size.** Per hour and interface, the 200 largest hosts are kept by address and the rest as "other"; of each host the
  20 largest applications, and the rest as "other". One row is one host in one hour, with its applications as JSON, as
  `Sample` has its traffic: at most 201 rows, 145 thousand in 30 days and 1.8 million in 365, per interface.
  Alternative: a row per application, to let SQL add them up; up to twenty times the rows for the same pages.
- **Writing.** The current hour is in memory and replaces its rows each 5 minutes in one transaction, in both databases.
  A crash loses at most that. With less than 10 % of the disk free, nothing is written and the page says so.
- **Hours** begin with those of the time zone of the firewall (`clock.Zone`), so that "yesterday" is right in zones with
  half hours too, and pages and charts write them in that zone, not in the one of the browser. A question covers at most
  31 days, is added up row by row and not held in memory, and only one runs at a time. Old rows are deleted 5,000 at a
  time, so that a change of the configuration never waits for it.
- Retention is 30 days by default, from 1 to 365. Flows are never stored, and the history is not part of a backup.

Names of hosts come from the definitions of the firewall first, then from what ntopng saw. An address is not a person:
DHCP gives it to another one, and IPv6 changes it. The page says so.

### 7. ntopng keeps nothing

By default it writes series of every host to disk for up to a year, out of reach of our retention and of "delete this
host". They are settings in Redis, so the agent turns them off together with the users, before the start, and empties the
directory `/var/lib/go-astaro-usage` at each start. If a series of a host appears there all the same, as after an update
that renames a setting, the agent stops ntopng, empties the directory, and the feature is shown as failed with this reason.
Its alerts last until it starts again.

### 8. One settings object, and the documents that do not have it

`usage` is of `classSettings`, with `enabled`, `interfaces` (`ref:"interface"`, so a deletion in use is refused) and
`keep_days`. `Validate` demands every settings object and `Put` creates none, so a stored revision, a backup or
`last-good.json` of before would be refused. Decoding a `Document` therefore adds the missing one, turned off: the one
place that all of them pass. Alternative: an optional object; then every reader has to ask whether it is there.

### 9. From a flow to the log and to a rule

- **Log**: *Search* of the firewall log takes its fields from the address of the page, which it does not do today. It
  finds only what a rule logged, and an empty result says that.
- **Rule**: `ObjectDialog.vue` opens with a new `rule` already filled in. A rule names definitions, not addresses. When
  a host or service has none, its own form opens first, filled in too. Each form is saved only by its button. The page
  says that the rule is about the address, which many sites may share, and not about the application.

### 10. Who sees it

Every route is of `reader` (administrators and auditors), except deleting, which is of `changer`. A look at one host —
its page, or flows or history filtered by it — is an entry of the access log with account, address and host. The server
writes it once per account and host in ten minutes, so that a page that refreshes does not fill the log. It is written
before the answer: if it cannot be, nothing is shown. The browser
cannot turn it off.

## Risks / Trade-offs

- [Personal data of who uses the network] → off by default, limited retention, only for administrators and auditors, and
  each look at one host is recorded. Whether law or staff has to be informed is said in the guide of the feature.
- [A program of a third party, with a non-free part, on the firewall] → optional, own user, one capability, no network.
- [More hosts than ntopng holds] → `num_hosts` against `-x`: the page says that numbers may be incomplete.
- [An update of ntop changes an answer] → each answer is checked; the page shows "not understood" with the version.
- [Encrypted traffic] → the application comes from the name in the handshake; what hides it appears as "TLS" or "QUIC".
- [Text from the network in the pages] → names are cut to a length and shown as text, never as markup.
- [Hardware offload or a fast path hides packets from capture] → the ruleset has no flowtable.
- [The administrator already runs ntopng on this machine] → the drop-in stops it from the next start on; the release
  notes and the guide say so.

## Migration Plan

Without ntopng nothing changes. An older version refuses the kind `usage`, also turned off: to go back, restore the copy
that `preinst` makes before the upgrade. Disabling the feature stops both services, empties the directory of ntopng and
keeps the history until its retention ends, or until the administrator deletes it. Removing the package stops the
services; purging it also deletes the user and the directory.

## Open Questions

None that stops the work. Not measured: a machine of 2 GB with OpenVPN in use, and real cards at their full speed.
