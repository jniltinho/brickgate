# Proposal


## Why

Many networks block addresses that others publish as hostile, or let a service in only from the networks that its
provider publishes. These lists have thousands of lines and change every day. OPNsense has them as *URL table aliases*,
and UTM 9 blocks countries and has *Advanced Threat Protection*. Here every network is written by hand.

## What Changes

- New network definition *Address list*: an HTTPS address of a text file with one address or network per line, and how
  often to fetch it. It is used in rules like any other definition.
- The last good list stays in use when a fetch fails, also after a restart; the page shows its age, its size and the last
  problem.
- An administrator can paste or upload the content in place of an address.
- Countries come after, as lists of the same kind, once a source with a suitable licence is chosen.
- Depends on `add-firewall-platform`.
- Out of scope: lists of names, reputation of single files, and lists with a payment or a key.

## Capabilities

### New Capabilities

- `address-lists`: network definitions whose addresses come from a published list.

### Modified Capabilities

None.

## Impact

- The first feature in which the firewall fetches something by itself. What it fetches becomes part of the filter: who
  controls the list decides what the rules that use it do.
- Memory of the kernel for sets of up to 200,000 networks.
