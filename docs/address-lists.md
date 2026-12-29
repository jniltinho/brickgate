# Address lists

An **address list** is a network definition whose networks come from somewhere else: a file that somebody publishes, the
networks of a country, or a text that you paste. Rules of the firewall and of NAT use it like any other network, as source
or destination, alone or inside a group.

## Block what a list has

1. *Definitions & Users › Network definitions › New network definition*, type **Address list**.
2. Choose one of these:
   - **Address of the list**: a text file at an `https://` address, with one address or network in each line. What follows
     `#` or `;` is a comment.
   - **Country**: the networks that the regional registries gave out to it, IPv4 and IPv6.
   - neither, and type the networks or take them from a file, up to 5000 lines.
3. *Network Protection › Firewall*: a new rule with the list as source, *Any* as service and destination, and the action
   *Drop*. Put it above the rules that allow.

The firewall fetches the list within seconds, and again after the hours of the definition. The line of the definition shows
how many networks it has; its details show the last fetch, the next one, and what was left out. *Fetch now*, among its
actions, does not wait.

A connection that is open when its address gets into a list goes on until it ends: rules decide about new connections.

## What protects you from a bad list

- Networks that would hold a private network, an address of the firewall, or who reaches the console are **left out**, whole,
  and shown. So a list cannot close the console to you. To block a private network use a network definition.
- When a fetch fails, or what came is empty, too large or mostly something else than addresses, **the last good list stays**
  and the dashboard says so. [Messages by mail](notifications.md) tell it too, under *Services*.
- When a list changes by more than half it is used, and the dashboard asks you to look.
- A list that was never fetched matches nothing. In a rule that allows, nothing gets in; in one that blocks, nothing is
  blocked yet.
- The last good lists are kept, and are in use again at the start of the machine, before the network.

Only `https://` with a valid certificate is fetched, at most 20 MB in 30 seconds, and never from this firewall or a private
network. A list from inside is pasted, or taken from a file.

## Size

All the published lists together have at most 200,000 networks. Measured in a virtual machine with Debian 13 and 4 GB:

| With 200,000 networks | |
|---|---|
| Put a new list in use | 0.9 s |
| Change a rule of the firewall | 2 s |
| At the start of the machine | 1 s |
| Memory of the kernel | about 30 MB |
| 25,000 new connections, with a list of one network | 0.17 s |
| 25,000 new connections, with the full list | 0.18 s |

Only the first packet of a connection is compared, so the lists do not slow down what is open.

## Countries

The networks come from [ipverse/country-ip-blocks](https://github.com/ipverse/country-ip-blocks) (CC0), made each day from
the registries. They tell to which country a network was **given out**, not where its user is: a cloud provider or a VPN may
answer from anywhere. To block a country is a way to have less noise, not a protection against somebody who wants in.

A definition of a country is the configuration; its networks are not part of a backup or of a revision, and a fetch is not a
change that somebody confirms. The access log has each fetch that changed something.
