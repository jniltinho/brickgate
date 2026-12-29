# Design

## Context

Motivation: [proposal.md](proposal.md). `render.Ruleset` writes one line per combination of family, interfaces and protocol
of a rule, with a verdict; an allow rule with logging goes to a chain of its own (`sink`). Established connections are
accepted before any rule. A destination translation with `auto_rule` accepts by its connection mark, before the rules of
the user, in `forward` and `input`. The whole table is replaced in one transaction by each change, and by `Agent.Refresh`
when an address, a DNS name or the date changes; the content of an address list replaces it too.

What follows was tried with real packets between network namespaces, with nftables 1.1.3 of Debian 13 and 1.1.6, both on a
kernel 7.0. The kernel of Debian 13 is still to be checked (task 1.1).

## Goals / Non-Goals

**Goals:** enforced by the kernel, also with the services stopped; memory that does not depend on the number of rules; no text
of the ruleset changes when there is no limit.

**Non-Goals:** an exact count per calendar minute; keeping the count over a new ruleset.

## Decisions

### 1. One number

`Rule` and `NAT` get `limit`, an optional number: new TCP connections per minute and source. The burst is the same number.
The burst that nftables uses by itself, 5, would refuse a page that opens 10 connections at once under a limit of 30.
The price is that a quiet source may open twice the limit in its first minute: with a limit of 10, 19 of 210 attempts in 59
seconds were accepted. A second field for the burst, or a choice of the period, can come when somebody needs it.

### 2. A chain per limited rule, that ends with a verdict

```
chain limit_<id> {
	meta l4proto tcp ct state new update @limit4 { <n> . ip saddr limit rate over 10/minute burst 10 packets } goto drop_rule_<id>
	meta l4proto tcp ct state new update @limit6 { <n> . ip6 saddr and ffff:ffff:ffff:ffff:: limit rate over 10/minute burst 10 packets } goto drop_rule_<id>
	<verdict of today: accept, or goto allow_rule_<id>>
}
```

Every line of the rule goes there instead of to its verdict, so all its combinations share one allowance and each packet is
counted once. `ct state new` keeps invalid packets, which
pass this far when `block_invalid` is off, from using the allowance. Below the limit the statement does not match and the next line decides. The drop is the `sink` that exists, with
logging on: the entry has the action `drop` and the ID of the rule, which the log page already names and links.
The limit of 200 entries per second of the log protects the disk.

For a translation both lines `<mark> accept`, in `forward` and `input`, go to such a chain with `drop_nat_<id>`. `forward`
is before the translation of the source, so `saddr` is the client also in a full NAT. `<n>` is the number that
`renderer.number` gives to an ID today for the mark, unique in a ruleset; rules use it only as the key.

In `input` the services of the firewall are accepted before the translations: a translation to its port 53 would be accepted by the
line of the DNS and never counted. So the line of a *limited* translation is written in `input` after console and shell and before those
services. The other lines stay where they are.

Automatic rules of source translations stay before the rules of the user, as today, so a limit in a firewall rule does not see their
traffic. The form and the guide say to turn the automatic rule off, instead of a limit in one more kind of translation.

### 3. Two sets for all rules

`limit4` and `limit6` have the type `mark . ipv4_addr` and `mark . ipv6_addr`, `size 65535`, `flags dynamic,timeout` and
`timeout 2m`. They are written only when a rule in the ruleset has a limit.

The obvious way, a set per rule, was measured first: the kernel reserves the table for the whole `size` at once, 4 MB for the
two sets of a rule. 1,000 limited rules took 4 GB. Sets of 1,024 sources take 66 kB per rule, but are full with a small attack.
Shared sets take 4 MB empty and 31 MB with 65,000 sources of each family, for any number of rules.

`update` renews the timeout with each attempt, so who goes on trying stays counted. The allowance is whole again after one
minute, so forgetting a source after two gives it nothing.

### 4. Only TCP

For the kernel a connection is new until an answer comes. Of 30 UDP packets of one flow without an answer 20 were over a
limit of 10: a limit would break syslog or a stream, which are allowed today. TCP has one packet to open, and repeats it only
when nobody answers. Passwords are guessed over TCP. A rule that mixes protocols limits its TCP part, and the form says it;
one without any TCP refuses the limit, because it would do nothing.

### 5. Full means open

When a set is full the kernel cannot add a source, the statement does not match, and the connection is accepted (tried with a set
of one element). The other way round, whoever fills the set would close the service to everybody. A limit makes guessing slower and
is not what allows or forbids.

### 6. Validation in the model

`validate.go` checks the range, the action, the type of the translation with `auto_rule`, and that a service is TCP or
*Any*. The agent validates with the same code. The console hides the field where it does not apply and clears its value.

### 7. A limit can cut off who comes through the VPN

Rules of the user come before those of the VPN servers, so one that names the TCP port of OpenVPN limits it. `Agent.risky`
compares `render.VPNEntrance`, which today writes only the action of a rule: a change of the limit alone would not wait for
confirmation. `VPNEntrance` writes the limit beside the action. For a translation the chain is in the head of the text, which is
compared already, but only when its original service is the port of the VPN. One from port 8443 to 1194 of the firewall is not looked at,
today neither when it is turned off. So `VPNEntrance` also takes a translation whose new service meets that port. This may ask for a
confirmation too many, when the port is of another machine; that costs a click.

### Alternatives

- **CrowdSec or fail2ban**: read the logs of the servers, which are not on the firewall, and bring a service and a second
  writer of nftables. They also know which attempts failed, which this does not.
- **`ct count`**, connections open at once: does not see one attempt after another.
- **Only in the firewall rule**: for a published server the automatic rule would have to be turned off, and who does not know it
  would have a limit that never counts.

## Risks / Trade-offs

- [Many people behind one address, such as an office or a mobile operator, share an allowance] → the hint says so, and the log
  names the rule. A firewall rule above without a limit exempts an office; for a published server it has to be a
  translation above, because translations decide before the rules.
- [Each new ruleset begins the count again, so a source gets its allowance once more] → accepted: the established connections and
  the filter are not touched. With DNS names that change often the limit is looser; the guide says it.
- [Who has an IPv6 /48 has 65,536 networks, enough for a new allowance each time or to fill the set] → decision 5; the guide says
  that a limit does not replace a good password or a VPN.
- [Forged sources fill the set or use the allowance of somebody else] → anti-spoofing stops only those of the own networks;
  it is the same decision 5, and the timeout empties the set.
- [A server that does not answer makes clients repeat the opening, which counts] → they would not get a connection anyway.
- [The dropped entries use the shared limit of the log] → the log already says how many were suppressed.

## Migration Plan

Nothing to migrate: the field is optional. An older version refuses a configuration with a limit, as with every field it does not
know; before going back, the limits have to be removed.
