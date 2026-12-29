# Joining two offices with OpenVPN

**English** | [Português](pt-BR/site-to-site-openvpn.md)

Two BrickGate firewalls, one in each office. When you finish, the computers of both offices reach each other by their own addresses, and each
office goes on using its own Internet. It takes about ten minutes with both consoles open.

For IPsec instead, see [Joining two offices with IPsec](site-to-site-ipsec.md). Between two BrickGate, OpenVPN is the simpler one:
one file joins them, only one port is used, and the branch may have any address.

![Two offices with their firewalls, the tunnel between them and what goes where](diagrams/site-to-site.png)

## Before you begin

Fill this in for your offices. The addresses here are examples.

| | Head office | Branch office |
|---|---|---|
| This end is | **Server**: it waits | **Client**: it connects |
| Internal network | `10.0.0.0/24` | `10.9.0.0/24` |
| Address in the Internet | `203.0.113.1`, or a name such as `vpn.example.com` | any, also one that changes, also behind a router |

- **The two internal networks have to be different.** With `192.168.0.0/24` on both sides no computer could say which one it means, and
  the console refuses it. Change one of the offices first.
- The server is the office with a public address of its own. If neither has one, read
  [Behind the router of the provider](#behind-the-router-of-the-provider).
- Both offices already reach the Internet, with their masquerading rule ([First steps](first-steps.md)). Nothing of that changes.
- The computers use BrickGate as their gateway.

In the pictures the internal interface is called *LAN* and the external one *Internet*. After the setup they are *Internal* and *External*.

![The seven steps at each office, in their order](diagrams/site-to-site-steps.png)

## 1. Name the other network, at both offices

*Definitions & Users › Network definitions › New network definition…*, type **Network**.

- In the head office: `Branch office`, `10.9.0.0/24`.
- In the branch: `Head office`, `10.0.0.0/24`.

![The definition of the network of the branch](screenshots/site-to-site-network.png)

## 2. Head office: make the server end

*Site-to-site VPN › OpenVPN › New connection*.

![The form of the server end](screenshots/site-to-site-openvpn-server.png)

| Field | Value |
|---|---|
| Name | `Branch` |
| This end is | **Server** |
| Public address | what the branch connects to: the name or the address of the head office in the Internet |
| Listen on | *External (Address)*. The port opens only there |
| Protocol, Port | UDP, 1195. A second branch gets a connection of its own with another port, such as 1196 |
| Local networks | *Internal (Network)* |
| Remote networks | `Branch office` |
| Automatic firewall rule | on to begin with; see [The rules](#6-the-rules) |

Save. **A new connection is off: turn it on with its switch in the list.** The console may then ask to **Keep the change**; without the
answer it takes the change back, so that a mistake cannot lock you out.

The port opens by itself. No rule, no NAT rule and no route is needed for it.

## 3. Branch: make the client end

The same page in the console of the branch. The client end asks for less, because the file brings the rest.

![The form of the client end](screenshots/site-to-site-openvpn-client.png)

| Field | Value |
|---|---|
| Name | `Headquarters` |
| This end is | **Client** |
| Local networks | *Internal (Network)* |
| Remote networks | `Head office` |

Save, and turn it on. It says *Waits for the file or key*.

## 4. Head office: make the file

*Actions › File for the other end › Make and download*. You get `Branch.ovpn`.

![The dialog that makes the file](screenshots/site-to-site-openvpn-file.png)

**This file is the key of the tunnel.** Take it to the branch by a safe way, and delete the copies when the tunnel is up. If it gets lost,
make another one: the one before stops working at that moment.

## 5. Branch: import the file

*Actions › Import the file*, choose `Branch.ovpn`, **Use this file**.

![The dialog that imports the file](screenshots/site-to-site-openvpn-import.png)

After some seconds both lists say **Up**, with the address of the other end and the traffic in each direction.

![The connection in the list, up](screenshots/site-to-site-openvpn-up.png)

## 6. The rules

A packet between the offices passes both firewalls, and both have to allow it.

![The way of a packet from a computer of the branch to a server of the head office](diagrams/site-to-site-packet.png)

**Automatic firewall rule on**: everything passes between the two networks, in both directions, also to the firewall's own address in them.
Good to begin with, and for offices that trust each other completely. A **Drop** rule of yours comes first, so you can still close one thing.

**Automatic firewall rule off**: nothing passes without a rule. This is the safer choice: a virus in the branch does not reach everything in the
head office. Turn it off at **both** ends, and write the rules in *Network Protection › Firewall › Rules*. For a branch that only uses
the web server and the shared folders of the head office:

| In the firewall of | Sources | Services | Destinations | Action |
|---|---|---|---|---|
| Branch | *Internal (Network)* | *HTTPS*, *SMB* | `Head office` | Allow |
| Head office | `Branch office` | *HTTPS*, *SMB* | the host of the server | Allow |

If the head office has to reach the printers of the branch, that is another pair, in the other direction: *Internal (Network)* to `Branch office` in the
head office, and `Head office` to the printer in the branch. Answers need no rule. A new rule is off until you turn it on.

![A rule for what comes from the branch](screenshots/site-to-site-rule.png)

### NAT: nothing to do

- The masquerading rule is for what leaves by *External*. What enters the tunnel keeps its address, so the server sees
  `10.9.0.50` and not the firewall, and its logs and rules can tell the computers apart.
- Do not write a masquerading or *No NAT* rule for the tunnel. If a rule of type SNAT or 1:1 of yours has *Any* as its destination, look
  whether it also takes the traffic to the other office.
- While the tunnel is down, packets for the other office are dropped. They never leave to the Internet in clear.

## 7. Try it

1. **From a computer** of one office open something in the other: `ping 10.0.0.20`, a page, a shared folder.
2. Do the same in the other direction.
3. Look at a web page in the Internet from both offices: it goes out by its own provider, as before.

The firewall of Windows refuses *ping* from other networks until it is allowed there. Try a real service before you look for the fault in the tunnel.

## Names of the other office

The tunnel carries addresses. For the branch to open `files.corp.example.com`, tell its firewall who knows that domain: *Network Services › DNS ›
Request routing*, domain `corp.example.com`, server `10.0.0.20`, the name server of the head office. The computers of the branch have to use BrickGate as
their name server. With the automatic rule off, the head office also needs a rule that allows *DNS* from `Branch office` to that server.

## Behind the router of the provider

![Which end may be behind a router, and what the router needs](diagrams/site-to-site-nat.png)

- **The branch is behind a router, or its address changes**: nothing to do. The client connects outwards.
- **The head office is behind a router**: forward **UDP 1195** in that router to the external address of BrickGate, and write the address or name of the
  *router* in **Public address**. *Listen on* stays *External (Address)*.
- **Only one of them can forward a port**: make that one the server. Any of the two can be.
- **Neither can**: the tunnel cannot start. Ask one provider for a public address.

The first case is tested in our lab with IPv4 and IPv6. The second follows from how OpenVPN works and was not tested there yet.

## When it does not work

| What you see | Look at |
|---|---|
| *Waits for the file or key* | the file was not imported in the branch, or not made in the head office |
| *Down*, from the beginning | the **Public address**: is it the one of the head office today? Is UDP 1195 forwarded, if there is a router? |
| *Down* after a new file was made | the branch still has the old one: import the new one |
| *Up*, and nothing passes | the rules in **both** firewalls. *Logging & Reporting › Firewall log* shows what each one drops |
| *Up*, and it passes in one direction | the other direction has no rule, or the computer there has a firewall of its own |
| *Up*, the firewall allows it, no answer | the gateway of the computer: it has to be BrickGate |
| *… overlaps …* when saving | the two offices, or a VPN for people, use the same addresses |
| It passes, but the provider blocks UDP | choose **TCP** at the server and make a new file; it is slower |

*Support › Packet capture* on the internal interface shows whether a packet arrives at all.

## More than two offices

Each branch gets a connection of its own at the head office, with its own port. For two branches to reach each other through the head office,
add the network of the other branch to *Remote networks* in each branch and to *Local networks* of each connection in the head office, and allow it in the rules.
This way of joining branches was not tested in our lab.
