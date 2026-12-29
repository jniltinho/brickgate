# A limit of connections for each source

**English** | [Português](pt-BR/connection-limits.md)

A rule may say how many new connections per minute each source opens. It slows down who tries passwords again and again at a published server, such as
a remote desktop or a mail server. It is off in every rule until you type a number.

## Turn it on

For a server that is published with NAT:

1. Open *Network Protection › NAT › NAT*, and make or edit the rule of the server.
2. Mark *Automatic firewall rule*. Without it the field of the limit is not there, because then a firewall rule allows the traffic: put the limit in that one.
3. Under *Advanced*, type the number in *New connections per minute from each source*, from 1 to 10000, and save.
4. A new rule is off: turn it on in the list.

![The NAT rule of a remote desktop, with ten new connections per minute](screenshots/limit-nat.png)

For a firewall rule it is the same field, in *Network Protection › Firewall › Rules*. Only a rule that allows has it.

The list shows the limit beside the comment:

![The rule in the list, with its limit](screenshots/limit-list.png)

## Which number

| Server | Begin with |
|---|---|
| Remote desktop, SSH | 10 |
| Mail that people read | 60 |
| Web page | no limit, or a high one: a browser opens many connections at once |

These are only a beginning: look at the log for a few days, and raise the number when it drops somebody whom you know.

People behind one address, as in an office, share one limit. To exempt them, put a rule for that address **above**, without a limit.

## See what was dropped

*Logging & Reporting › Firewall log › Search*. What a limit drops is always there, also when *Log the connections* is off in the rule, and the entry leads to the rule.

## Turn it off

Edit the rule, empty the field and save. The rule goes on without a limit.

## What to know

- It counts new TCP connections, by IPv4 address or by IPv6 /64 network. Those that are open go on.
- A source that was quiet may open a whole minute's worth at once.
- It does not stop an attack that comes from many addresses. A good password and a [VPN](first-steps.md#4-connect-a-person) are still needed.

The details are in [How the firewall decides](how-it-decides.md#a-limit).
