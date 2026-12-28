# Design

## Context

Builds on the document, the agent and the monitoring pages of `add-firewall-platform`. Facts about ntopng come from its
public documentation, read in December 2026; what it does not say is a task of the first group, not an assumption.

## Goals / Non-Goals

**Goals:** answer who, what, where to and how much; keep filtering untouched if ntopng is slow, fails or is absent.

**Non-Goals:** a copy of ntopng, or a proxy or administration page for it.

## Decisions

### 1. Pages of our own over the API, not the interface of ntopng in a frame

One sign-in, one language and one look, and no second web application to protect. The console process asks a fixed list
of `GET` operations of `/lua/rest/v2/` and gives the browser its own typed answers; the browser never chooses a path.

| Need | Operation |
|------|-----------|
| Interfaces and counters | `get/ntopng/interfaces.lua`, `get/interface/data.lua` |
| Applications | `get/interface/l7/stats.lua`, `get/host/l7/stats.lua` |
| Hosts | `get/host/active.lua`, `get/host/data.lua` |
| Flows | `get/flow/active.lua` |
| Alerts | `get/host/alert/list.lua`, `get/flow/alert/list.lua` |

Top talkers have an operation under `/lua/pro/`; here they are calculated from the active hosts, so that nothing depends
on a paid edition.

Alternatives: nDPI inside the agent (cgo, and a parser of hostile packets in the root process); only the counters of
conntrack (no applications). The second stays as the way out if the first task shows that Community is not enough.

### 2. Installed by the administrator, configured by the agent

The package comes from the repository of ntop, always the stable one, never the nightly builds. The licence of that
build is stated neither in the pages read nor in the index of the repository, while the source is GPLv3. So it is not redistributed: the console shows whether it is installed, and `docs/` how to do it.
When the feature is enabled the agent writes its configuration and starts it; when disabled, stops it.

### 3. Capture on the internal cards

On the Internet card every host has already been translated to the address of the firewall. Capturing the cards the
administrator marks (usually Internal and VLANs) sees the real host, once. Local networks (`-m`) come from the
networks of those interfaces. Traffic between two captured cards is seen twice, so totals are read per interface and
never added together.

### 4. Nothing of ntopng listens on the network

HTTP on `127.0.0.1` only, HTTPS off, Redis on loopback, no DNS queries for the addresses seen. Sign-in stays on: the
console uses a token of a user made for it, which the API accepts in the `Authorization` header. The token follows the
rules of every secret here: never in an argument, log, changelog or answer.

### 5. It cannot take the firewall down

ntopng runs as its own user, with limits of memory and processor in its unit and with low priority. Capture is a copy:
a full buffer loses statistics, not packets. Limits of hosts and flows are set from the memory of the machine.

### 6. History of our own

Once a minute the console reads the counters of the active hosts and adds the difference to a total per hour, interface,
host and application. The 200 largest hosts of each hour are kept by name and the rest as "other", which limits the
table to a known size. Retention is 30 days by default, at most 365. Flows are never stored.

Names of hosts come from the definitions of the firewall first, then from what ntopng saw.

## Risks / Trade-offs

- [Personal data of who uses the network] → off by default, limited retention, visible to administrators and auditors
  only, and each look at one host goes to the audit log.
- [More than 256 active hosts in Community] → the page says that numbers may be incomplete; filtering is not affected.
- [An update of ntop changes an answer] → each answer is checked; the page shows "not understood" with the version.
- [Encrypted traffic] → the application comes from the name in the handshake; what hides it appears as "TLS" or "QUIC".
- [Hardware offload or a fast path hides packets from capture] → none is used by `add-firewall-platform`.

## Migration Plan

Without ntopng nothing changes. Disabling the feature stops it and keeps the history until its retention ends, or until
the administrator deletes it.

## Open Questions

- Do the operations above, and the token, work in the Community edition for Debian 13? The documentation gives no tier
  for them. Task 1.1 answers before anything else is written.
- Is a machine of 2 GB enough with OpenVPN and the console? Task 1.2 measures.
