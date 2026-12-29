# First steps

After the [installation](installation.md), or the [installer image](iso.md). Everything is closed until something opens it.

![A firewall between the Internet, an internal network, servers and guests](diagrams/network.png)

## 1. Say what exists

In *Definitions & Users › Network definitions* give a name to each host and network. Rules use names, so an address
is changed in one place. The interfaces make theirs: *Internal (Network)* and *External (Address)* are there already.

## 2. Let the internal network out

The setup offers this; without it:

1. *Network Protection › NAT › Masquerading*: network *Internal (Network)*, interface *External*.
2. *Network Protection › Firewall › Rules*: from *Internal (Network)*, services *Web surfing* and *DNS*, to *Internet*, **Allow**.

Step by step, with pictures, guests and the rules that a company needs: [The firewall of an office](office-firewall.md).

A rule to *Any* does not open the firewall itself. For its computers to ask it for names, add the network in *Network
Services › DNS*.

## 3. Publish a server

*Network Protection › NAT › NAT*, a new rule of type **DNAT**:

| Field | For a web server |
|---|---|
| For traffic from | *Any* |
| Using service | *HTTPS* |
| Going to | *External (Address)* |
| Change the destination to | the host of the server |
| Automatic firewall rule | on, or write the rule yourself |
| Advanced › New connections per minute from each source | empty, or a limit for who tries again and again |

The limit slows down an address that guesses passwords, such as on a remote desktop or a mail server. What is over it is dropped, and is in the
firewall log. People behind one address, as in an office, share it: put a NAT rule for that office above, without a limit. A web page
opens many connections at once, so give a web server a high limit, or none. Step by step: [A limit of connections for each source](connection-limits.md).

A server with a public address of its own needs no NAT: only a rule that allows it.

## 4. Connect a person

![The four kinds of VPN and what each one opens](diagrams/vpn.png)

1. *Definitions & Users › Users*: the user, with access to the VPN.
2. *Remote Access › OpenVPN* or *WireGuard*: turn it on, and choose in **Listen on** the external address. The port opens there
   by itself; no rule is needed.
3. *Remote Access*, a **profile**: which users reach which networks. With *Automatic firewall rule* they reach all of those networks;
   without it, write rules for what they may do.
4. Create the client file, or add the device, and follow [Connecting to the VPN](vpn-client.md).

Another office is joined in *Site-to-site VPN*, step by step in [OpenVPN](site-to-site-openvpn.md) and [IPsec](site-to-site-ipsec.md).

## 5. Before you leave

- *Management › Backup/Restore*: make a backup, and keep the file and its passphrase in different places.
- *Management › Console settings*: see who reaches the console, and turn on the [second factor](console.md#second-factor).
- *Logging & Reporting › Firewall log*: what is dropped is there, live.
