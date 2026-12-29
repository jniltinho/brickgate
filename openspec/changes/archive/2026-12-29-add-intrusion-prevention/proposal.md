# Proposal

## Why

The packet filter decides by address, port and connection. An attack against a server that is published on purpose, or
the traffic of an infected machine to the port 443, passes. UTM 9 has *Network Protection › Intrusion Prevention* for
this, made with Snort; an administrator who comes from there finds nothing in its place here.

## What Changes

- Optional *Intrusion Prevention*, off by default, made with Snort 3 on the firewall itself: it reads what the filter
  already allowed between networks, warns, and when told to, drops.
- Pages under *Network Protection › Intrusion Prevention*, in the order of UTM: *Global* (networks to protect, only warn
  or block, what happens while the engine is down), *Attack patterns* (five groups, each off, warn or block),
  *Exceptions*, *Advanced* (single rules changed by their number, `gid:sid`), and the events, with a way from an event to an exception.
- Rules: the community rules of Snort by default, fetched every day. In the settings the administrator may choose *My
  account at snort.org* instead and type its code (*oinkcode*): the registered rules, which are free and 30 days late, or
  the paid ones, as the account has. This choice is offered only after it was tested with a
  real account (task 1.5). They accept the licence of these there; we neither ship nor pass them on.
- **A package of our own, `brickgate-snort`**, in our signed repository of apt: Debian 13 has no Snort. BrickGate works
  the same without it.
- Depends on `add-firewall-platform`.
- Out of scope: traffic to and from the firewall itself, decrypting TLS, recognising applications, antivirus, rules
  written by the administrator, and the compiled rules that come with an account, which would be a program of others in the
  firewall. Protection against floods and port scans, which UTM shows beside this, needs no Snort: it is another change,
  over nftables. Choosing rules by their age, extra warnings and limits by kind of server (*Performance tuning*) come later.

## Capabilities

### New Capabilities

- `intrusion-prevention`: recognising attacks in the traffic that the firewall forwards, warning about them and dropping
  them, without the protection becoming a cause of failure.

### Modified Capabilities

None.

## Impact

- **We become who keeps Snort safe in this product.** It had six releases from February to December 2026. A flaw in it is
  a flaw in the firewall, and Debian will not correct it. A build of our own, watched every week, is part of this change
  and does not end with it.
- Debian 13 has Suricata 7.0.10 with corrections of security by Debian, which does the same work with other rules. It was
  not chosen because Snort was asked for and is what UTM has. Changing later is work: rules, actions and events differ.
- The engine reads what strangers send and holds the right to change the network of the machine: see the risks.
- Applying any change of the firewall loses the few packets that wait for the engine at that moment. TCP sends them again.
- The package has GnuTLS in the place of OpenSSL, whose licence may not fit the one of Snort. The change is ours, and each new version of Snort has to take it.
- Most traffic is encrypted. The content of TLS is not seen; what is seen is its beginning, DNS, and what is not encrypted.
- Forwarded traffic of the protected networks passes through a program: less throughput, more delay and memory. Group 1 of
  the tasks measured it in a VM: 1 Gbit/s between two computers with 4 processors, far above the 500 Mbit/s that were the limit.
- Who pays gets only the rules that are text. The page counts what is left out, and the free registered rules show it
  before anybody pays.
- Model: a settings kind `ips` and a kind `ips_exception`. A configuration written from this version on is not read by
  an older one.
- One service that nothing enables, one system user, one table of nftables, one table in the database, new routes with their
  description, five pages, and one more job in CI.
- Events hold addresses of people: retention is limited.
