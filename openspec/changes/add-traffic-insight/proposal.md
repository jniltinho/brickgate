# Proposal

## Why

The firewall log tells what was allowed and blocked, connection by connection, and only for the rules that log. It does
not answer the daily questions: who is using the link now, with which application, where to, and how much it was
yesterday. ntopng recognises applications by deep packet inspection and gives what it sees through a REST API, so this
console can answer them on pages of its own.

## What Changes

- Optional "Network usage" feature, off by default, fed by ntopng running on the firewall itself.
- Pages under *Logging & Reporting › Network usage*: usage now (applications, hosts, flows), one host, history, and the
  settings.
- The console reads ntopng through its REST API v2 on the loopback address. The web interface of ntopng is not exposed.
- ntopng runs in a service of BrickGate, with limits and a Redis of its own. The service that comes with the package of
  ntopng, which listens on every address, stays off.
- History kept by this console, as totals per hour of host and application, because in ntopng the history of flows
  starts at the paid Enterprise M edition.
- From a host or flow, a click opens the firewall log already filtered, or a new rule already filled in.
- Depends on `add-firewall-platform`.
- Out of scope: blocking by application, decrypting traffic, features of the paid editions, collecting NetFlow from
  other devices, ntopng on another machine, and capturing the devices of the VPN.

## Capabilities

### New Capabilities

- `traffic-insight`: who uses the network, with which application and how much, now and over time.

### Modified Capabilities

None.

## Impact

- ntopng is not a package of Debian 13: it left testing in December 2024 and unstable in March 2026. The administrator
  adds the repository of ntop; the package of BrickGate neither contains nor installs it, and works the same without it.
- The stable repository of ntop has ntopng 7.0 for Debian 13. It needs `ntopng-data`, `redis-server`, `pfring`, `ndpi`
  and `ntop-license`, about 240 MB installed without Redis. By default apt also adds what it recommends: `nmap`, and
  through `pfring` a kernel module that is compiled on the firewall. The guide of this feature leaves both out.
- ntop asks for 2 cores and 2 GB of memory under 100 Mbps, and 4 cores and 4 GB up to 1 Gbps, for ntopng alone.
- The Community edition suggests at most 256 active local hosts and 128 thousand flows, and takes 8 interfaces.
- Our package: two new services that nothing enables, a drop-in for the service of ntopng, and a system user.
- Model: a new settings kind `usage`. A configuration written from this version on is not read by an older one, also
  with the feature off; the copy that the package makes before an upgrade is the way back.
- One table in the database, one operation of the agent, new API routes with their description, four pages.
- What people access is personal data: retention is limited and each look at one host is recorded.
