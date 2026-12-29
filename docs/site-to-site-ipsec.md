# Joining two offices with IPsec

**English** | [Português](pt-BR/site-to-site-ipsec.md)

Two BrickGate firewalls, one in each office, as in [Joining two offices with OpenVPN](site-to-site-openvpn.md), with IPsec between them. The
computers of both offices reach each other by their own addresses, and each office goes on using its own Internet.

Which one to use:

| | OpenVPN | IPsec | [WireGuard](site-to-site-wireguard.md) |
|---|---|---|---|
| Joining the ends | one file | the same form at both ends, and a key | one public key copied in each direction |
| In the Internet | one port, UDP or TCP | UDP 500 and 4500, and ESP | one port, UDP only |
| A branch whose address changes | nothing to do | possible, with identities | nothing to do |
| Work for the processor | in a program, one core for each tunnel | in the kernel | in the kernel |
| A firewall of another maker at the other end | seldom | nearly always | some |

![Two offices with their firewalls, the IPsec tunnel between them and what goes where](diagrams/site-to-site-ipsec.png)

## Before you begin

| | Head office | Branch office |
|---|---|---|
| Gateway type | **Respond only**: it waits | **Initiate connection**: it connects |
| Internal network | `10.0.0.0/24` | `10.9.0.0/24` |
| Address in the Internet | `203.0.113.1` | `198.51.100.7`, here the one of the router of its provider |
| Identity | `office.example.com` | `branch.example.com` |

- **The two internal networks have to be different.** The console refuses networks that overlap.
- An **identity** is the name with which an end presents itself. It does not have to exist in DNS. Without one, an end presents its own address, and
  behind a router that is not the address that the other end sees: then the tunnel is refused. With names it works in both cases.
- Both offices already reach the Internet, and the computers use BrickGate as their gateway.

In the pictures the internal interface is called *LAN* and the external one *Internet*. After the setup they are *Internal* and *External*.

![The seven steps at each office, in their order](diagrams/site-to-site-ipsec-steps.png)

## 1. Name the other end, at both offices

*Definitions & Users › Network definitions › New network definition…*, two in each office:

| In | Type | Name | Address |
|---|---|---|---|
| Head office | Network | `Branch office` | `10.9.0.0/24` |
| Head office | Host | `Branch firewall` | `198.51.100.7` |
| Branch | Network | `Head office` | `10.0.0.0/24` |
| Branch | Host | `Head office firewall` | `203.0.113.1` |

![The definition of the network of the branch](screenshots/site-to-site-network.png)

## 2. Head office: the end that waits

*Site-to-site VPN › IPsec › New connection*. The identities are under *Advanced*.

![The form of the end that waits](screenshots/site-to-site-ipsec-waits.png)

## 3. Branch: the end that connects

![The form of the end that connects](screenshots/site-to-site-ipsec-connects.png)

Both forms side by side. What changes places is in bold:

| Field | Head office | Branch |
|---|---|---|
| Name | `Branch` | `Headquarters` |
| Remote gateway | **`Branch firewall`** | **`Head office firewall`** |
| Gateway type | **Respond only** | **Initiate connection** |
| Authentication | Preshared key | Preshared key |
| Remote networks | **`Branch office`** | **`Head office`** |
| Local interface | *External* | *External* |
| Local networks | *Internal (Network)* | *Internal (Network)* |
| Version | IKEv2 | IKEv2 |
| Policy | Strong | Strong |
| Local identity | **`office.example.com`** | **`branch.example.com`** |
| Remote identity | **`branch.example.com`** | **`office.example.com`** |

**A new connection is off: turn it on with its switch in the list**, at both ends. The console may then ask to **Keep the change**; without the answer
it takes the change back.

UDP 500, UDP 4500 and ESP open by themselves, only for the address of the remote gateway. No rule, no NAT rule and no route is needed for them.

## 4 and 5. The key, the same at both ends

The console asks for it after saving; later it is *Actions › Set the key*.

![The dialog of the key](screenshots/site-to-site-ipsec-key.png)

1. In the head office press **Generate**, copy the key, save. It is never shown again.
2. In the branch paste the same key, and save.

Send it by a safe way, not in the same message as the addresses. If it gets lost, set a new one at both ends. For ends without a shared secret choose
*Certificate* in **Authentication**: each end downloads its own in *Actions › Certificate of this end*, and the other one gets it in its form.

After some seconds both lists say **Up**.

![The connection in the list, up](screenshots/site-to-site-ipsec-up.png)

## 6. The rules

They are the same for both kinds of tunnel: a packet passes both firewalls, and both have to allow it.

![The way of a packet from a computer of the branch to a server of the head office](diagrams/site-to-site-packet.png)

- **Automatic firewall rule on**: everything passes between the two networks. A **Drop** rule of yours comes first.
- **Automatic firewall rule off**: only what your rules allow, in **both** firewalls. The table with an example is in
  [the guide of OpenVPN](site-to-site-openvpn.md#6-the-rules).
- **NAT**: nothing to do. What enters the tunnel keeps its address, and while the tunnel is down nothing for the other office leaves to the Internet in clear.

## 7. Try it

From a **computer** of one office open something in the other, and then in the other direction. A page in the Internet still goes out by the provider of each office.

For the names of the other office see [Names of the other office](site-to-site-openvpn.md#names-of-the-other-office): it is the same.

## Behind the router of the provider

![Which end may be behind a router, and what the router needs](diagrams/site-to-site-ipsec-nat.png)

- **The branch is behind a router**: it is the case of this guide. The gateway of the head office is the public address of that *router*, both ends have
  their identities, and the tunnel moves to UDP 4500 by itself.
- **The address of the branch changes**: in the head office leave **Remote gateway** empty and choose *Respond only*. It then knows the branch by its identity, and
  the ports are open for every address. A DNS host as the gateway keeps them closed to the others.
- **The head office is behind a router**: forward **UDP 500 and UDP 4500** to its external address, and use the address of the router as the gateway in the branch.
- **Neither can forward a port**: the tunnel cannot start. Ask one provider for a public address.

A branch behind a router and a head office behind one are both tested in our lab, with IPv4 and IPv6 through the tunnel.

## When it does not work

| What you see | Look at |
|---|---|
| *Waits for the file or key* | the key is missing at this end |
| *the gateway does not answer* | the address of the gateway, and the router of the provider in front of it |
| *Down* without a reason, at both ends | one of them has to be set to *Initiate connection* |
| *the authentication failed: the keys, … or the identities … differ* | set the same key again at both ends; the identities have to be exchanged, not equal |
| *the other end has another identity* | *Local identity* of one end is *Remote identity* of the other |
| *the two ends have no cipher in common* | *Version* and *Policy*, the same at both ends |
| *the two ends do not have the same networks* | *Local networks* of one end are *Remote networks* of the other, exactly |
| *Partly up* | the networks: *Local networks* of one end are *Remote networks* of the other, exactly |
| *Up*, and nothing passes | the rules in **both** firewalls. *Logging & Reporting › Firewall log* shows what each one drops |
| *Up*, the firewall allows it, no answer | the gateway of the computer: it has to be BrickGate |
| *… overlaps …* when saving | the two offices, or a VPN for people, use the same addresses |
