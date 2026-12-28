# Tests of real traffic: NAT, routed servers, rules and tunnels

## Why

NAT and rules are tested in network namespaces, with the real kernel and the ruleset alone. On machines with the package
the lab has one host behind the firewall, asks for one page and tries few ports. Nobody has checked there:

- a server with an address of its own, reached **without NAT**, as offices with a block of addresses have it;
- a machine that **browses**: a name, HTTPS, a large download, over IPv4 with NAT and over IPv6 without;
- port by port, that what a rule opens is open **and that everything else is closed**, over both families;
- the VPN, from a computer and from another office, to machines with private and with public addresses, also when the far
  end is itself behind a NAT.

A firewall that lets too much through looks exactly like one that works, so the closed half matters most.

## What Changes

- A new machine, `server`, on a network of its own behind `gate`, with public addresses from the blocks for documentation, routed and
  not translated.
- `TestTraffic`: one table says who reaches what, by address family, protocol and port; the test tries every line of it,
  and everything that is not in it has to be refused. A refusal counts only when the service answers from beside it.
- `TestForward`: ports published to a machine behind NAT, also behind two of them.
- Browsing from `lan`: names by the resolver of the firewall, HTTP and HTTPS against `wan`; and, only when asked for,
  against the real Internet.
- Each VPN reaches the private and the public machine and only what its profile or its rule allows; a client and an office behind a NAT too.
- What the tests find becomes a change of its own.

Nothing changes in the product by itself, and nothing runs against a firewall in production.

## Capabilities

### New Capabilities

- `traffic-tests`: what is proved with real packets between machines before a version goes out

## Impact

- `vagrant/Vagrantfile` (machine `server`, a third card on `gate`), `internal/lab`, `docs/lab.md`, `make lab`
- 512 MB more memory and about six minutes more in `make lab`
