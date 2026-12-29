# Two or more links to the Internet

*Interfaces & Routing › Uplinks* puts the interfaces that lead to the Internet in an order. The first one that works
carries the traffic, for IPv4 and IPv6 apart.

## Set it up

1. *Uplinks*: add the interfaces, the one to prefer first (the arrow moves one up), and apply. This comes before the second
   default gateway: without the list the firewall refuses a second one.
2. *Interfaces*: give the second interface its address and its default gateway, or let it take the gateway that its network
   offers, and turn it on.
3. *Uplinks*: turn on *Watch and switch* and name one to three **monitored addresses** of each family.

Choose addresses that are far behind each provider, that answer pings and that you may ask once per second. Two are better
than one: an uplink fails only when none answers. Without an address the gateway of each uplink is asked. That finds a
broken cable or a dead router, but not a provider that lost its own way to the Internet.

## When it switches

| | Default |
|---|---|
| The card has no cable | at once |
| No address answers | after 5 seconds |
| A better uplink is used again | after 60 seconds of answers without a break, with less than 20% of loss |
| Between two switches | at least 30 seconds |

With *Do not go back* the uplink that took over stays in use for as long as it works. When every uplink fails the first one
with a cable is used, and the dashboard says that none works. An uplink that begins to answer while no other works is used
right away.

The page shows the state, the delay and the loss of each uplink and the last 100 switches with their reason. The dashboard
warns while the first uplink is not in use; [messages by mail](notifications.md) tell it too, under *Interfaces and cables*.
A switch is not a change of the configuration: it is in no revision, and nobody confirms it.

## What a switch does to connections

- **Clients inside**: connections that were translated to the address of the last uplink end, and the clients open new ones,
  which leave with the address of the new uplink. A network that is masqueraded on one uplink is masqueraded on each,
  without another rule. A masquerading rule with an address of its own is only for its interface.
- **IPv6 without translation**: hosts keep the addresses of the first provider, and the second one does not carry them. For
  the switch to help IPv6, masquerade it.
- **Published servers**: who comes in through an uplink that is not in use gets the answer through the one that is, and the
  connection does not work. Point the name of the server to the uplink in use, or publish it on each and change the name.
- **Tunnels and remote access** keep the address of their settings. The other end has to know the second address, and
  clients need a name that follows the switch.
- **The console** is reached through the uplink in use.

The traffic is not shared between uplinks, and no rule chooses one.

## For the curious

systemd-networkd writes a default route for each uplink with the metric of its place, 100, 200 and so on. The agent asks by
ICMP through each card and keeps one better route, with metric 50, on the uplink in use. When the agent stops that route
stays; without it the order of the list decides.
