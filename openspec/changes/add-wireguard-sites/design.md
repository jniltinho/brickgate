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
the guide says to compare the first characters by telephone.

The public key of the other end is in the document, because it is not secret. The private one is only with the agent, in `sites/<id>/`, for root only, and is
deleted when a confirmed configuration no longer has the connection. That directory is in the complete backup already.

### 2. One device for each connection

`ga-w<slot>`, with one peer. A single device with a peer for each office would need only one port, but a mistake in one office would touch the others, and
rules and counters could not tell them apart by device. The cost is one port for each connection that waits, as with OpenVPN.

### 3. systemd-networkd makes the device, the agent gives it the keys

As with the other two, the `.netdev` and `.network` files make the device and its routes, which therefore stay while the tunnel is down. The `.netdev` has
no key: systemd-networkd could read one, but it would then be in a file that is written from the configuration. The agent runs `wg syncconf` on the device afterwards,
and once more whenever systemd-networkd has made it again.

That a `.netdev` of WireGuard without a key is accepted, and that a reload does not take away what `wg` has set, has to be seen in the lab first (task 1.1). If not,
the agent makes the device, as it does for `wg-ga0`, and the guard rules, which do not depend on the device, still hold.

### 4. Who waits and who connects

There are no roles in WireGuard, so the form has none. Two fields say it:

| Field | Filled | Empty |
|---|---|---|
| Remote gateway (a host or DNS host) | this end connects, and sends a sign of life every 25 seconds, which keeps the NAT of a router open | this end waits |
| Listen on (an address of an interface), with its port | the port opens there, for the gateway only when it has an address, or for all | no port opens |

Both empty is refused, because that end could never have a tunnel. The port is 51821 by default: 51820 belongs to the remote access.

The kernel asks for the address of a name only when it is configured. The agent therefore resolves it, with the definitions it already follows, and gives the
kernel the new one when it changes. It leaves the address alone otherwise: WireGuard learns by itself where the other end is now.

### 5. What "up" means

WireGuard has no connection. After a handshake its keys are valid for three minutes, and an end with the sign of life makes one every two. So:

| State | When |
|---|---|
| Waits for the key | the public key of the other end is not there |
| Up | the last handshake is less than three minutes old |
| Down | none, or an older one |

There is no *partly up*: the networks are not negotiated. If they differ between the ends, the tunnel is up and the traffic is dropped. The kernel does not say why, so the page
shows the traffic in each direction, and the guide names this case.

A wrong key gets no answer at all, by design. The page cannot tell it from a closed port, and says both.

### 6. The mistake of the own key

The most likely mistake is to paste the key of this end into its own form. The agent knows its own key and refuses it, and the validator refuses the same key in two
connections.

### 7. Packets

The device has an MTU of 1420, as `wg-ga0`, and the size of TCP segments is limited to it. `AllowedIPs` are the remote networks. The source check of the ruleset stays
as well: it is the one that the log shows.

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
