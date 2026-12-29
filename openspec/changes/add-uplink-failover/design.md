# Design


## Context

Every interface may have a default gateway. systemd-networkd writes the routes, and lets the metric decide. The card
without a cable already loses its routes.

## Decisions

### 1. The metric decides

networkd gives the default route of each uplink a metric by its place in the list. The agent adds one better route for
the chosen uplink, and moves it. When the agent dies the last choice stays, and when it is gone the order of the list
holds. Alternatives: rewriting the files of networkd, which restarts what depends on them; a table for each uplink with
`ip rule`, which sharing will need and failover does not.

### 2. Probes in the agent

ICMP echo from the address of the uplink and bound to its device (`SO_BINDTODEVICE`), so that a probe never leaves
through another one. A host route is not needed. Once per second; failed after 5 seconds without any answer, working
after 60 with less than 20 % of loss; both can be changed. Default addresses are none: the gateway alone says nothing
about the provider, and an address of a third party is the choice of the administrator. The page says so and offers the
gateway as the weaker choice.

Without a monitored address the gateway of each uplink is asked: no separate option.

A second default gateway is refused unless both interfaces are in the list, so the list comes first and may name an
interface that has no gateway yet; the console warns about it. The list alone, not watched, gives the metrics.

Answers through an uplink that is not in use come by another card than the best route says. Strict anti-spoofing would
drop them, so for the cards of the list it accepts a source that any of them leads to, and still drops the others.

### 3. Connections

After a switch the agent deletes from conntrack the entries whose translated source is the address of the uplink that
was left. Others stay: published servers that answer through the uplink where the question came in need the mark of
their connection, and that is part of sharing, not of this change. A masquerading rule for one uplink, unless it names an
address, holds for each.

### 4. No flapping

A switch waits at least 30 seconds after the one before. The return has its own, longer time. While nothing works, an
uplink that answers again is used without that time.

## Risks / Trade-offs

- [A monitored address is down and not the link] → up to three addresses, and all must fail.
- [Published servers answer through the wrong link while the second one is in use] → documented; solved with sharing.
- [The administrator comes through the uplink that is left] → the switch happens only when it no longer works, or on the
  return, which can be turned off.
