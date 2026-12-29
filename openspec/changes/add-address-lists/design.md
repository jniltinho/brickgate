# Design


## Context

A definition by DNS name already works like this: the agent keeps the addresses in a set of nftables and changes the set
without touching the rules (`internal/agent/names.go`).

## Decisions

### 1. The console process fetches, the agent decides

The process without privileges fetches and parses, and sends the agent typed networks, never text. The agent checks size
and protected networks again. Fetching as root was rejected.

### 2. What may be fetched

HTTPS only, with a verified certificate, no redirect to another scheme, 30 seconds and 20 MB at most. The address must
not lead to the firewall itself or to a private network, checked on the address really connected to: otherwise the
console would be a way to ask questions inside. A list from inside is pasted or uploaded.

### 3. Sets

One interval set per family and list, with the networks merged first. The ruleset only declares it, so that its text stays
small. A change loads the ruleset again with the new content, in one transaction. To empty and fill the set alone was
rejected after a measure: on the kernel of Debian 13 (6.12) one packet of a blocked address got through in 60 changes, and
none with the whole ruleset. Kernels since 6.19 are the other way round: there one to
seven packets got through at each load of the rules. This has to be looked at again before Debian goes to such a kernel. At most 200,000 networks in all lists together; the test measures the time and memory of that many.

### 4. Outside the revisions

The definition is configuration, its content is not: it changes by itself. The last good content is in a file of the
agent, so a boot needs neither network nor database. A backup has the definition; pasted content is part of it.

### 5. Countries

ipverse/country-ip-blocks: CC0, one network in each line, by HTTPS, new each day, no key and no account. ipdeny.com has the
same data free of charge but without a named licence, and with limits for each address. The databases for the country of one
address (MaxMind, DB-IP) ask for a key or for attribution, and answer another question. The firewall ships no data: each one
fetches its own. A definition has a country or an address, so nobody has to know the two files of a country.

## Risks / Trade-offs

- [A list is taken over and names a service that is needed] → protected networks, the size of the change shown, and a
  warning when a list changes by more than half.
- [A fixed list of protected networks hides a wanted block of a private one] → that is what a network definition is for.
