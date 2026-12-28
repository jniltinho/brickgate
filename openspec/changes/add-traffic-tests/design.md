# Design

## Context

`internal/render/lab_test.go` proves the ruleset between namespaces: each kind of rule and NAT, both families. `internal/lab`
installs the package on `gate` between `lan` and `wan`; `TestTunnels` joins `gate` and `branch`, and lets `ubuntu` in. This
change does not repeat in machines what a namespace proves better (order, reject, periods, 1:1, exceptions, fragments); it proves the whole: package, agent, routes, forwarding, NAT and tunnels together.

## The machines

```
 lan   10.0.0.2, fd00:1::2 ---------- eth1 [gate] eth2 --- 203.0.113.0/24, 2001:db8:1::/64 --- wan, ubuntu, branch
 server 198.51.100.2, 2001:db8:2::2 - eth3 [gate]
```

`wan` is the Internet: it routes 198.51.100.0/28 and 2001:db8:2::/64 to `gate`, as a provider does. `lan` leaves with NAT over IPv4 and
with its own address over IPv6. `server` always keeps its addresses.

All of these are of the blocks for documentation or private. No address, name or rule of a real office is used.

## Decisions

**The table is the test.** Each line has: from, to, family, protocol, port, the answer (`open`, `silent`, `refused`) and the
source that the server must see. It is written by hand from what the rules are meant to do, never derived from the code that
renders them: that would only prove that the code agrees with itself. The document of the test has one rule for each kind of line.

**Published ports have a test of their own.** One group of lines says, for `wan` to the public addresses of `gate`, which service of `lan` answers:

| public address | port | target | seen by the target |
| --- | --- | --- | --- |
| additional | TCP 8443 | 443 | the address of `wan` |
| additional | TCP 8080 | 80 | the address of `wan` |
| main | TCP 3389 | the same | the address of `wan` |
| main | UDP 3000 | the same | the address of `wan` |

The group is tried with no rule (all closed), with a rule for one source, with one for the Internet, and with the automatic rule. A rule
names where the port leads to, so it also opens the private address for who has a route to it; the automatic rule only lets in what
was translated, and then the private address has to stay closed. Two things are written down as they are: a connection that is open goes on
when its forward is turned off, and from inside the LAN `dnat` alone does not work, because the target answers its neighbour directly; `full` does.
Behind two translations: the router on `ubuntu` publishes a port to `branch`, which publishes it to its own network.

**Everything else is closed.** For each pair the test also tries, over both families and TCP and UDP, a fixed list of ports: those opened to somebody else,
the usual ones (22, 25, 53, 80, 443, 445, 3306, 3389, 8080) and those of the firewall (4444, 1194, 1195, 500, 4500, 3000),
and the port before and after each one that is open. An answer that no line announces is an error. The table says from whom the
ports of a VPN are open: IPsec only from its gateway.

**A server that was taken over.** `server` faces the Internet, so it is tried as an attacker: `lan`, and the console, the shell, the
resolver and the other ports on every address of `gate`, with the link-local one of its own network. What the table opens to it is the exception. It, `lan` and `wan` also send with addresses of
each other: the console is opened by source address, and a forged one must not get there.

**A refusal needs a witness.** `silent` may also mean that the server is down. Each service is first asked from its own network, or
from the machine itself, and answers. During the closed half a machine behind `gate` records what arrives at its card: a packet of
the test there is an error, even when no answer came back. This also finds UDP, where silence says nothing. On `gate` itself a
capture sees every packet before the filter does, so there a table of the test, after ours, counts what passed the input chain.

**Only through the lab.** Every machine has a card of VirtualBox with a default route, which can fake both results: an answer that
leaves by it makes an open port look closed, and a page that comes by it proves nothing about `gate`. All networks of the lab have
a route by the lab card on every machine, and each line that is open is also found in the connection tracking of `gate`.

**Not by accident.** One broken configuration, in which a rule is wider than its line, must make the test fail. It runs first and is short.

**The real Internet only when asked for.** The lab leads nowhere on purpose. `LAB_INTERNET=1` lets `lan` leave through the first
card of `gate`, which VirtualBox translates, and asks for one page by name with HTTPS. Two cards cannot both have the default
gateway, so this part has a configuration of its own. VirtualBox often has no IPv6 there: the test then says that this
part was not checked, and does not pass it. Without the variable the same is asked of `wan`, which gets a name server, a certificate of
the lab, and both families; the resolver of `gate` forwards to it.

**A NAT in front of the far end.** A namespace on `ubuntu` is a home router: the client of OpenVPN sits behind it. For IPsec
`branch` sits behind such a router on a private network of their own and starts the tunnel. For `gate` the gateway is then the address
of the router, and both ends name their identities; both have to move to UDP 4500. IPv6 is not translated there.

**Tunnels do not go around the rules.** Both kinds of machine are tried through each VPN, with the same table: the private one, the public one,
one that the profile does not have, another client, the other office, and the firewall itself. The client gets a route into the tunnel
for what it may not reach: without one the probe would go around, and prove nothing about the profile.

**A tunnel that is down needs a way to leak.** Without a default gateway nothing could leave, and the test would pass with the
protection removed. So `gate` and `branch` have their default gateway on `wan` and masquerade, and a packet to an unrelated
address is first seen there. Then the tunnel is stopped, not deleted, while a connection through it is open, and its device is removed: while the device is there it
swallows the packets by itself. This holds for the
three kinds: OpenVPN between offices, IPsec, and the clients of remote access.

**Size.** Through every tunnel, over both families, 40 MB go in each direction, and a datagram that does not fit and may not be cut, whose sender has to learn the size.

**While it starts.** During the power cut and the start `wan` sends without a pause to closed ports: none may arrive before the rules are there.

## Risks

- **It passes because nothing works.** Witnesses, and the broken configuration that must fail.
- **It takes long.** Refusals wait for a timeout: they go in parallel, with one second each and one repetition when a line fails.
- **A capture that is not running looks like silence.** The test sends one packet that must be seen before each closed half. This happened with `TestUTM`.
- **A third card on `gate`** needs the machine off once. `make lab` says so when the card is missing.

## Found

- The port of an OpenVPN server between offices is open to every zone on every address of the firewall, also to `server`, to the clients of the
  VPN and to the other office. Remote access has an address for this, and IPsec only listens to its gateway. Seen on `gate` with port 1195, in
  the counter after the filter: `eth3 . 198.51.100.1 . udp . 1195`, `tun-ga0 . 10.0.0.1 . udp . 1195`.
  Corrected: it opens on the one address that is chosen, and the table wants it closed on the others.
- With 1400 as MTU of the LAN of `gate`, a datagram of 1450 bytes that the other office sends through the tunnel is lost over IPv4, and
  uploads stop. The device of a tunnel has no address, so the kernel answers with one of another card (`ga-o1 Out IP 10.0.2.15 > 10.9.0.2:
  ICMP 10.0.0.2 unreachable - need to frag (mtu 1400)`), and `branch` drops that as spoofed. IPv6 answers with an address of the LAN, and works.
  Corrected: the routes of a tunnel name the address of the firewall in the local network; `TestTunnels` has it.
- An MTU that is taken out of the configuration of an interface stays on the card: 1400 after it was cleared, and also after the package was purged.
  Corrected for the configuration: the card goes back to 1500. A purge leaves it until the next start.
- After a start IPv6 answers some two seconds later than IPv4, while the addresses are checked for duplicates. It is closed until then, not open.

## Left out

Throughput, IDS, load balancing, and two firewalls as a cluster: the product does not have the last two. IPv6 inside a tunnel
with a UTM 9 stays with that test.
