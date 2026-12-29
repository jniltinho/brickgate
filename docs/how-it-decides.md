# How it decides

## A packet

![The order in which the firewall looks at a packet](diagrams/packet.png)

- Rules are read from the top. The first that matches decides, and the rest is not looked at.
- An answer belongs to its connection: write a rule for who begins, never for the way back.
- After a rule is taken away, connections that are open may go on. New ones are refused.
- Rules see the destination **after** DNAT and the source **before** masquerading: name the server, not the public address.

| You want to | Do |
|---|---|
| block somebody in a VPN | a drop rule: it comes before the automatic rules of the VPN |
| let only some networks reach a published server | choose them in *For traffic from* of the NAT rule, or turn off its automatic rule and write yours |
| open the console, SSH, DNS or a VPN | their own pages, not a rule |
| find out why something does not pass | *Firewall log*, and then *Support › Packet capture* |

### A limit

A rule that allows, and a NAT rule with its automatic firewall rule, may say how many new connections per minute each source opens.

- One source is an IPv4 address, or a whole IPv6 /64 network. Each rule counts by itself. Only TCP is counted, and connections that are open go on.
- A source that was quiet may open a whole minute's worth at once, so up to twice the limit passes in its first minute.
- What is over the limit is dropped there: a rule below does not let it in. A rule above, without a limit, exempts who it names.
- Not counted is what was allowed before: by the automatic rule of a NAT (also of a SNAT: turn it off, and the rule counts), and by the services of the
  firewall, such as its DNS. The console and SSH have no limit.
- Each time the rules are loaded again the count begins again: after a change, and when an address, a DNS name or a list in use changes.
- With 65,535 sources counted at once, more are let through. An attack from many addresses, or from many IPv6 networks, is not stopped: a good password
  and a [VPN](first-steps.md#4-connect-a-person) are still needed.

## A change

![What happens from saving a change until it is kept or undone](diagrams/change.png)

The time to confirm is one minute, and three for a restore or an import. [Recovery](recovery.md) says what to do at the machine.
