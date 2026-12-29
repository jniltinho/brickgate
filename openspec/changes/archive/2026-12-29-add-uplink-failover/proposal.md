# Proposal


## Why

A company with two links to the Internet expects the second to take over when the first one fails, also when the cable is
in and the provider is not. UTM 9 has *Uplink balancing*, and OPNsense *gateway groups*. Here an interface may have a
gateway of its own, but nobody watches it: a dead provider with a living cable leaves the network without Internet until
somebody changes the configuration.

## What Changes

- New page *Interfaces & Routing › Uplinks*: the interfaces that lead to the Internet in their order, what to ask to know
  that each one works, and how patient to be.
- The first uplink that works carries the traffic. When it fails the next one takes over, and it returns after it has
  worked again for a while.
- The dashboard shows each uplink with its state, delay and loss, and a warning while the first one is not in use.
- Masquerading follows the uplink in use. Connections translated to an address that is gone are forgotten, so that clients
  open new ones at once.
- Depends on `add-firewall-platform`.
- Out of scope: sharing the traffic between links, choosing the link by rule, and dynamic routing. They need a table of
  routes for each link; the design leaves room for them.

## Capabilities

### New Capabilities

- `uplink-failover`: watches the links to the Internet and uses the first one that works.

### Modified Capabilities

None.

## Impact

- A new kind of object, `uplinks`, a loop in the agent, one page, a card of the dashboard.
- The agent sends probes to addresses that the administrator chooses.
- Site-to-site tunnels and the remote access keep the address that their settings name: after a switch the other end must
  know the second address.
