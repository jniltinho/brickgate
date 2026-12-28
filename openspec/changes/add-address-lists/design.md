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

One interval set per family and list, with the networks merged first. The change is one transaction that empties and
fills the set. At most 200,000 networks in all lists together; the test measures the time and memory of that many.

### 4. Outside the revisions

The definition is configuration, its content is not: it changes by itself. The last good content is in a file of the
agent, so a boot needs neither network nor database. A backup has the definition; pasted content is part of it.

## Risks / Trade-offs

- [A list is taken over and names a service that is needed] → protected networks, the size of the change shown, and a
  warning when a list changes by more than half.
- [A fixed list of protected networks hides a wanted block of a private one] → that is what a network definition is for.
