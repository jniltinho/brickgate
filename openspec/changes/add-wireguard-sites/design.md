# Design

## Context

`add-site-to-site-vpn` left the tunnels with one interface, `model.Tunnel`: device, networks of both ends, automatic rule. From it come the routes that
stay while the tunnel is down, the guards against leaks and false sources, the overlap check and the confirmation. `add-wireguard` left
an agent that gives `wg syncconf` its configuration by the standard input and reads `wg show dump`. This change joins the two.

## Goals / Non-Goals

**Goals:** two BrickGate joined with four fields and one copied key at each end; the guarantees of the other tunnels without writing them
again; a change of one connection does not touch the others.

**Non-Goals:** replacing OpenVPN, which also passes where only TCP is open, or IPsec, which other makers speak.

## Decisions

### 1. The public keys are exchanged, not a file

Each agent makes the key pair of its end when the connection is saved, and the console shows the public one with a button that copies it. The administrator
puts it in the form of the other end, as is done now with the certificates of IPsec.

The alternative was the way of OpenVPN: one end makes both pairs and a file. It is one step less, but the file is a secret that has to be sent, and whoever
keeps a copy can take the place of the branch. With public keys a message that is read by somebody else gives nothing away. It has to arrive *unchanged*, so
the guide asks to compare the whole key by telephone, or to copy both with both consoles open. No API token may choose it.

The public key of the other end is in the document, because it is not secret. The private one is only with the agent, in `sites/<id>/`, for root only, and is
deleted when a confirmed configuration no longer has the connection. That directory is in the complete backup already.

### 2. One device for each connection

`ga-w<slot>`, with one peer. A single device with a peer for each office would need only one port, but a mistake in one office would touch the others, and
rules and counters could not tell them apart by device. The cost is one port for each connection that waits, as with OpenVPN.

### 3. The agent makes the device, systemd-networkd gives it the routes

With the other two the `.netdev` file makes the device. The one of WireGuard would need the private key, in a file that is written from the configuration.

Seen in the lab (systemd 257.13): networkd ignores a `.netdev` of WireGuard without a key. **So the agent makes the device**, and networkd has only its `.network`: addresses, routes and MTU.
Such a device keeps its key and port through a reload, and gets its routes back when it is deleted and made again. The agent compares what should be there with the devices of the kernel after each
change and every ten seconds, so one that is missing is made and set again, and one that is left over is removed. No rule or file has to change for that.

### 4. Who waits and who connects

There are no roles in WireGuard, so the form has none. Two fields say it:

| Field | Filled | Empty |
|---|---|---|
| Remote gateway (a host or DNS host), with its port | this end connects, and sends a sign of life every 25 seconds, which keeps the NAT of a router open | this end waits |
| Listen on (an address of an interface), with its port | the port opens there, for the gateway only when it has an address, or for all | no port opens |

The two ports are fields of their own: a router may forward another one than that of the firewall behind it.

Both empty is refused, because that end could never have a tunnel. The port is 51821 by default: 51820 belongs to the remote access.

WireGuard in the kernel knows no names. The agent therefore resolves it, with the definitions it already follows, and gives the
kernel the new one when it changes. It leaves the address alone while the tunnel is up: WireGuard learns by itself where the other end is now. When it is down for half a minute the agent sets the address again,
the next one if the name has several. An address inside the remote networks would send the tunnel into itself: a host is refused when saving, and a name stops the connection with that reason.

Without *Listen on* the kernel still has a socket, on a port of its choice, but the firewall opens nothing for it. A rule that the administrator writes for the port is theirs: it comes first, as
with every service of the firewall, and WireGuard answers only to a known key.

### 5. What "up" means

WireGuard has no connection. After a handshake its keys are valid for three minutes, and an end with the sign of life makes one every two. So:

| State | When |
|---|---|
| Waits for the key | the public key of the other end is not there |
| Up | the last handshake is less than three minutes old |
| Down | none, or an older one |

The kernel gives the handshake by the clock of the wall. The agent notes when it saw a new one by a clock that nobody sets, so a clock that goes back does not keep a dead tunnel up.

There is no *partly up*: the networks are not negotiated. If they differ between the ends, the tunnel is up and the traffic is dropped. The kernel does not say why, so the page
shows the traffic in each direction, and the guide names this case.

A wrong key gets no answer at all, by design. The page cannot tell it from a closed port, and says both.

### 6. The mistake of the own key

The most likely mistake is to paste the key of this end into its own form. The agent knows its own key and refuses it, and the validator refuses the same key in two
connections.

### 7. Packets

The device has an MTU of 1400, as IPsec, which also fits a line of 1492 bytes over IPv6, and the size of TCP segments is limited to it. `AllowedIPs` are the remote networks: WireGuard drops a false
source by itself, before the firewall could log it. The source check of the ruleset stays as a second wall.

### 8. What the review found in the shared code

Two gaps held for every kind of tunnel, and were closed for all of them:

- A connection that was open when a tunnel was turned off, or lost a network, could go on in clear, because the guard went away with the tunnel. The agent now ends such connections while the closed
  rules are in place, before the new ones. A small table of its own then refuses TCP packets to such a network that do not begin a connection: the kernel would take them for a new one, and a rule
  that lets everything out would send them in clear. UDP has no beginning, so a stream that goes on is judged by the rules like a new one.
- A change of a tunnel that is on, such as a wrong key, was applied without a confirmation when no rule or route changed. Whoever works through that tunnel would have been locked out.
  The same holds for the address of its gateway, which is in a definition of its own.

## Risks / Trade-offs

- [The clock goes back, and handshakes are refused] → the warning about time servers covers these connections too.
- [Networks where UDP does not pass] → the guide points to OpenVPN over TCP.
- [The state changes up to three minutes after the line fails] → said in the guide; the mail alert waits for the same time.
- [An older BrickGate at the other end] → it has no such page; nothing breaks, the connection just waits.

## Migration Plan

Nothing changes for who has no connection of this kind. A package from before does not know the kind: going back needs the connections deleted first, as with every new kind.

## Open Questions

- A preshared key on top, against somebody who records today and breaks the key exchange with a quantum computer years later. WireGuard has a place for it. It would be a secret to
  send, so it is left out until somebody asks.
