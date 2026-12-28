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

## A change

![What happens from saving a change until it is kept or undone](diagrams/change.png)

The time to confirm is one minute, and three for a restore or an import. [Recovery](recovery.md) says what to do at the machine.
