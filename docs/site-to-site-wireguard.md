# Joining two offices with WireGuard

**English** | [Português](pt-BR/site-to-site-wireguard.md)

Two BrickGate firewalls, one in each office, as in [Joining two offices with OpenVPN](site-to-site-openvpn.md), with WireGuard between them. The
computers of both offices reach each other by their own addresses, and each office goes on using its own Internet. Which of the three kinds to use is in
[the table of the IPsec guide](site-to-site-ipsec.md).

![Two offices with their firewalls, the WireGuard tunnel between them and what goes where](diagrams/site-to-site-wireguard.png)

## Before you begin

| | Head office | Branch office |
|---|---|---|
| What it does | **listens**: it waits | **has a gateway**: it connects |
| Internal network | `10.0.0.0/24` | `10.9.0.0/24` |
| Address in the Internet | `203.0.113.1` | any, also one that changes |

- **The two internal networks have to be different.** The console refuses networks that overlap.
- Both offices already reach the Internet, and the computers use BrickGate as their gateway.
- **The clocks have to be right**, at both ends: *Network Services › NTP*. An end whose clock went back is refused until it is right again.

In the pictures the internal interface is called *LAN* and the external one *Internet*. After the setup they are *Internal* and *External*.

![The seven steps at each office, in their order](diagrams/site-to-site-wireguard-steps.png)

## 1. Name the other end

*Definitions & Users › Network definitions › New network definition…*:

| In | Type | Name | Address |
|---|---|---|---|
| Head office | Network | `Branch office` | `10.9.0.0/24` |
| Branch | Network | `Head office` | `10.0.0.0/24` |
| Branch | Host, or DNS host | `Head office firewall` | `203.0.113.1`, or its name |

![The definition of the network of the branch](screenshots/site-to-site-network.png)

## 2. Head office: the end that waits

*Site-to-site VPN › WireGuard › New connection*. Leave the public key of the other end empty: it does not exist yet.

![The form of the end that waits](screenshots/site-to-site-wireguard-waits.png)

## 3. Branch: the end that connects

![The form of the end that connects](screenshots/site-to-site-wireguard-connects.png)

Both forms side by side. What differs is in bold:

| Field | Head office | Branch |
|---|---|---|
| Name | `Branch` | `Headquarters` |
| Remote gateway | **empty** | **`Head office firewall`** |
| Port of the gateway | | **`51821`** |
| Public key of the other end | **the one of the branch** | **the one of the head office** |
| Remote networks | **`Branch office`** | **`Head office`** |
| Listen on | ***External (Address)*** | **empty** |
| Port | **`51821`** | |
| Local networks | *Internal (Network)* | *Internal (Network)* |

**A new connection is off: turn it on with its switch in the list**, at both ends. The console then asks to **Keep the change**; without the answer it takes
the change back.

The port opens by itself, only on the address of *Listen on*. No rule, no NAT rule and no route is needed for it. Port 51820 belongs to the VPN for people, and a second office
needs a port of its own.

## 4 and 5. The two public keys

Each end made its own pair of keys when the connection was saved. The list shows the public one, with a button that copies it.

![The connection in the list, with the public key of this end](screenshots/site-to-site-wireguard-key.png)

1. Copy the key in the list of the **branch**, and put it into *Public key of the other end* in the **head office**.
2. Copy the key in the list of the **head office**, and put it into *Public key of the other end* in the **branch**.

To put it there, choose *Edit* among the actions of the connection. The console asks again to **Keep the change**, at each end.

A public key is not a secret, and may go by mail. But whoever *replaces* it on the way takes the place of the other office: read the **whole** key to each other by telephone, or
copy both yourself, with both consoles open. The private keys never leave their firewalls, and nothing shows them.

After some seconds both lists say **Up**.

![The connection in the list, up](screenshots/site-to-site-wireguard-up.png)

## 6. The rules

They are the same for every kind of tunnel: a packet passes both firewalls, and both have to allow it.

![The way of a packet from a computer of the branch to a server of the head office](diagrams/site-to-site-packet.png)

- **Automatic firewall rule on**: everything passes between the two networks. A **Drop** rule of yours comes first.
- **Automatic firewall rule off**: only what your rules allow, in **both** firewalls. The table with an example is in
  [the guide of OpenVPN](site-to-site-openvpn.md#6-the-rules).
- **NAT**: nothing to do. What enters the tunnel keeps its address, and while the tunnel is down nothing for the other office leaves to the Internet in clear.

## 7. Try it

From a **computer** of one office open something in the other, and then in the other direction. A page in the Internet still goes out by the provider of each office.

For the names of the other office see [Names of the other office](site-to-site-openvpn.md#names-of-the-other-office): it is the same.

## Behind the router of the provider

![Which end may be behind a router, and what the router needs](diagrams/site-to-site-wireguard-nat.png)

- **The branch is behind a router, or its address changes**: it is the case of this guide, and there is nothing to do. The branch sends a sign of life every 25 seconds, which keeps
  the way back open.
- **The head office is behind a router**: forward **UDP 51821** to its external address, and use the address of the router as the gateway in the branch. If the router forwards
  another port, that one goes into *Port of the gateway*.
- **Both have public addresses**: fill *Remote gateway* and *Listen on* at both ends. Each may then begin, and each opens its port only for the other.
- **Neither can forward a port**: the tunnel cannot start. Ask one provider for a public address.

The first two cases are tested in our lab with real packets, also with an address that changes, with another port at the router, and after 200 seconds of silence at a router that forgets after 40.
After a change of its address the branch is back in about 10 seconds. A change of any VPN connection makes all traffic pause for a second or two; what is open goes on.

## When it does not work

WireGuard does not answer who it does not know: a wrong key looks the same as a closed port.

| What you see | Look at |
|---|---|
| *Waits for the file or key* | the public key of the other end is missing at this end |
| *nothing was heard from the other end …* | the connection is on at both ends; the address and the port of the gateway; both keys, whole; the clocks; the router in front of the head office |
| *this is the key of this firewall …* when saving | the key has to come from the other console |
| *the name of the gateway has no address* | the DNS host, and *Network Services › DNS* |
| *the gateway itself is in the remote networks* | the remote networks: they are the internal ones of the other office |
| *Up*, and nothing passes | *Local networks* of one end are *Remote networks* of the other, exactly: WireGuard does not compare them. Then the rules in **both** firewalls |
| *Up*, *Received* does not grow | the other firewall drops it: *Logging & Reporting › Firewall log* there |
| *Up*, the firewall allows it, no answer | the gateway of the computer: it has to be BrickGate |
| It still says *Up* after the line failed | wait: it is known after three minutes at most |
| *… overlaps …* when saving | the two offices, or a VPN for people, use the same addresses |
