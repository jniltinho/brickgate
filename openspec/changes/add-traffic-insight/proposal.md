# Proposal

## Why

The firewall log tells what was allowed and blocked, packet by packet. It does not answer the daily questions: who is
using the link now, with which application, where to, and how much it was yesterday. ntopng recognises applications by
deep packet inspection and gives what it sees through a REST API, so this console can answer them on pages of its own.

## What Changes

- Optional "Network usage" feature, off by default, fed by ntopng running on the firewall itself.
- Pages under Logging and reporting: usage now (applications, hosts, flows), one host, and history.
- The console reads ntopng through its REST API v2 on the loopback address. The web interface of ntopng is not exposed.
- History kept by this console, as totals per hour of host and application, because the Community edition of ntopng has
  no historical flows.
- From a host or flow, a click opens the firewall log already filtered, or a new rule already filled in.
- Depends on `add-firewall-platform`.
- Out of scope: blocking by application, decrypting traffic, features of the paid editions, collecting NetFlow from
  other devices, and ntopng on another machine.

## Capabilities

### New Capabilities

- `traffic-insight`: who uses the network, with which application and how much, now and over time.

### Modified Capabilities

None.

## Impact

- ntopng is not a package of Debian 13: it was removed from Debian. The administrator adds the repository of ntop; the
  package of go-astaro neither contains nor installs it, and works the same without it.
- The stable repository of ntop (`packages.ntop.org/apt-stable`) has ntopng 7.0 for Debian 13. It brings
  `redis-server`, `pfring`, `ndpi` and `ntop-license`. The guide of ntop asks for 2 cores and 2 GB of memory for small networks, 4 and 4 GB up to 1 Gbps.
- The Community edition suggests at most 256 active local hosts, 128 thousand flows and 8 interfaces.
- New kind `usage` in the document, one table in the database, new API routes and pages.
- What people access is personal data: retention is limited and each look at one host is recorded.
