# The firewall of an office

**English** | [Português](pt-BR/office-firewall.md)

The basic firewall that most companies have: an internal network behind NAT that uses the Internet, a network for guests, and nothing that comes
in from outside. It is for IPv4 with one public address; [IPv6](#ipv6) is at the end.

![The Internet, the firewall, the internal network and the guests](diagrams/office-network.png)

## NAT or masquerading?

**To use the Internet: masquerading, and nothing else.** Masquerading *is* a kind of NAT: it changes the source address of what goes out to the address of the external
interface, and follows it when the provider changes it. The other kinds are for other needs:

| You want | Use | Where |
|---|---|---|
| computers inside that use the Internet | **Masquerading** | *Network Protection › NAT › Masquerading* |
| a server inside that people outside can open | DNAT | *Network Protection › NAT › NAT* |
| a server that goes out with one certain public address of several | SNAT, or *Use address* in the masquerading rule | the same pages |
| computers with public addresses of their own | no NAT, only firewall rules | *Network Protection › Firewall* |

![A computer asks a site, and the firewall puts its own address in place of the one inside](diagrams/office-masquerading.png)

Two things are always needed, and one is easily forgotten: **masquerading translates, the firewall rule allows.** With only one of them nothing works.

## What the setup has done already

The [setup](installation.md) asks for all of this. With an external card and the answer *Web pages* you have:

- the interfaces *Internal* and *External*;
- the DHCP server and the name server for the internal network, if you chose them;
- the masquerading of *Internal (Network)* on *External*;
- a rule that allows *Web surfing* and *DNS* from *Internal (Network)* to *Internet*.

Then the computers inside already use the Internet, and you can go to [the rules](#5-the-rules). The steps below make the same by hand.

In the pictures the internal interface is called *LAN* and the external one *Internet*. **What you add to a list is off until you turn it on with its switch.**

## 1. The interfaces

*Interfaces & Routing › Interfaces › New interface…*

| Name | Network card | IPv4 | Default gateway |
|---|---|---|---|
| *External* | the one to the provider, such as `eth0` | DHCP, or static with the address of the provider | the one of the provider; with DHCP it comes by itself |
| *Internal* | the one to the switch, such as `eth1` | static, `10.0.0.1/24` | none |

`10.0.0.1` becomes the gateway of the computers. If you will join offices by VPN one day, choose a network that is not `192.168.0.0/24` or
`192.168.1.0/24`: half of the world has those, and two offices cannot have the same.

## 2. Addresses for the computers: DHCP

*Network Services › DHCP › Servers › New DHCP server…*

![The form of the DHCP server](screenshots/office-dhcp.png)

Leave *Default gateway* and *Name servers* empty: the computers then get the firewall for both. Keep addresses outside of the range for what
has a fixed one: servers, printers, the switch. Only one DHCP server may be in a network: turn off the one in the router of the provider or in the wireless box.

## 3. Names: DNS

*Network Services › DNS › Resolver*, **Allowed networks**: *Internal (Network)*. The firewall then answers the questions for names, and its port opens to that network by itself. **Forwarders** may
stay empty.

In the same way *Network Services › NTP* gives the time to the computers.

## 4. The masquerading

*Network Protection › NAT › Masquerading › New masquerading rule…*

![The form of the masquerading rule](screenshots/office-masquerading.png)

- **Network**: *Internal (Network)*. Each network inside needs a rule of its own.
- **Interface**: *External*, the one that the connections **leave through**. To choose the internal one is the usual mistake.

## 5. The rules

*Network Protection › Firewall › Rules › New rule…*

![The form of the rule that lets the internal network see web pages](screenshots/office-rule.png)

What a company usually needs:

![Who may do what: four rules, and what is closed without one](diagrams/office-rules.png)

| | Sources | Services | Destinations | Why |
|---|---|---|---|---|
| 1 | the host of the IT | *Any* | *Internet* | who looks after the network has to test things |
| 2 | *Internal (Network)* | *Web surfing* | *Internet* | HTTP, HTTPS and HTTP/3 |
| 3 | *Internal (Network)* | *IMAPS*, *SMTP submission* | *Internet* | programs such as Outlook and Thunderbird. Mail in the browser does not need it |
| 4 | *Guests (Network)* | *Web surfing* | *Internet* | the guests, and only this |

All with the action **Allow**. Good to know:

- **The destination *Internet* is not *Any*.** *Internet* is what leaves by the external interface. *Any* is also the other networks inside: with it the guests
  would reach your computers.
- **No rule is needed for the way back**, nor one at the end that closes the rest: it is closed.
- **DNS may leave the rule** when the computers use the firewall as their name server. Then nobody uses another one by its usual port, and a program that tries is in the log.
- **Do not allow *SMTP* (port 25)** from the computers, nor the group *E-mail*, which has it. Only a mail server of yours needs it. A computer with a virus sends its mail there, and the provider
  blocks your address.
- **Do not open RDP, SMB or the console** to the outside, neither by a rule nor by DNAT. People outside come in by [VPN](first-steps.md#4-connect-a-person).
- For a program that does not work, look at the *Live log* for the port that it wants, make it in *Definitions & Users › Service definitions*, and allow just that.

## 6. A network for the guests

It needs a card of its own, or a switch and an access point that know VLANs.

![The form of the interface of the guests, with its VLAN](screenshots/office-interface.png)

1. The interface *Guests*: the card, **VLAN tag** 20, `10.0.20.1/24`. The switch has to bring VLAN 20 *tagged* to the port of the firewall.
2. A DHCP server on *Guests*, such as `10.0.20.100` to `10.0.20.199`.
3. *Guests (Network)* in the allowed networks of DNS.
4. A masquerading rule for *Guests (Network)* on *External*.
5. Rule 4 of the table.

There is no rule between *Guests* and *Internal*, so neither reaches the other. Telephones, televisions, cameras and door openers belong there, or in one more network of the same kind.

## 7. Try it

From a computer inside:

1. It got an address of the range, and `10.0.0.1` as gateway and name server.
2. A web page opens.
3. A site that shows your address says the public one, and not `10.0.0.x`.

From the network of the guests: a web page opens, and `10.0.0.20` does not answer.

From outside, such as a telephone without the wireless of the office: nothing answers on the public address, except what you published.

## When it does not work

| What you see | Look at |
|---|---|
| The computer has an address that begins with `169.254` | DHCP: is it on, and on the right interface? The cable, the VLAN |
| It opens `https://1.1.1.1`, but no names | DNS: is the network in the allowed ones? |
| Nothing opens, and the log shows drops from the computer | the rule: is it **on**? is its destination *Internet*? |
| Nothing opens, and the log shows nothing | the masquerading: is it on, and on *External*? The gateway of the computer |
| Not even the firewall reaches the Internet | *Interfaces*: address and gateway of *External* |
| *External* got an address such as `192.168.1.5` | the router of the provider does NAT too. To use the Internet that works; to publish a server or for a VPN, forward the port there or ask for *bridge* mode |
| The guests see the internal network | a rule with *Any* as the destination |

*Logging & Reporting › Firewall log › Live log* shows it while you try.

## IPv6

IPv6 needs no NAT: each computer has an address of its own, and the rules above hold for it too, also the one that nothing comes in. Leave **IPv6** off in the masquerading. The setup does not
give IPv6 to the internal network: for it you need a network from your provider, a static IPv6 address on *Internal*, and *Advertise the IPv6 network* there.

## What this firewall does not do

It decides by address and port, not by the content of a page. Known attacks are recognised by [intrusion prevention](intrusion-prevention.md), which is
turned on apart. It does not block sites by category, and does not look for viruses in downloads: that is for a protection on the
computers, or a name server that filters, set in **Forwarders**.

## Then

- [Publish a server](first-steps.md#3-publish-a-server), [connect a person](first-steps.md#4-connect-a-person), [join another office](site-to-site-openvpn.md).
- Make a backup, and read [Before you leave](first-steps.md#5-before-you-leave).
