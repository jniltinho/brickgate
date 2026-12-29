# Proposal

## Why

A published port is tried day and night by programs that guess passwords. A rule can only allow or block a source, and the
address lists only know those who are known already. Who has to leave remote desktop or mail open to the Internet has nothing that slows down
an address that tries again and again.

## What Changes

- A firewall rule that allows gets an optional limit, under *Advanced*: how many new TCP connections per minute each source
  may open. What is over it is dropped and logged under the name of the rule.
- The same limit in a NAT rule that translates the destination and has the automatic firewall rule, because that traffic
  is allowed before the rules of the firewall are read.
- An IPv4 address is one source; in IPv6 a /64 network is one, since a single computer has all of its addresses.
- A changed limit on a port of a VPN server waits for confirmation, as other changes that may cut off who comes through it.
- The lists of rules show the limit. Without one nothing changes.
- Out of scope: UDP and ICMP; a limit of connections open at once; blocking an address for hours after it went over;
  limits for what the firewall allows by itself (console, SSH, DNS, the automatic rules of VPN and of source translations);
  periods other than the minute; a limit for
  all sources together. It is no protection against an attack that comes from many addresses.

## Capabilities

### New Capabilities

- `connection-limits`: how many new connections each source may open through a rule or a published service.

### Modified Capabilities

None. A rule and a translation without a limit do what their specifications say today, and the confirmation of risky
changes in `configuration-lifecycle` already asks for what `connection-limits` says of the VPN.

## Impact

- Model: an optional field of `rule` and `nat`. Existing configurations and backups stay valid.
- The ruleset has two sets and a chain per limited rule, only when there is a limit. No new package, service or route;
  `openapi.yaml` describes the field.
- About 4 MB of kernel memory with the first limit, and about 31 MB when both sets are full, whatever the number of rules.
- The agent compares the limit too when it decides whether a change needs confirmation.
- Console: two forms, two lists, the texts about logging and three languages. Guides: first steps, how it decides, and installation for the downgrade.
