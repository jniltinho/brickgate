# Design

## Context

Builds on the document, the agent, the rendering and the undo of `add-firewall-platform`; see its design. Only what is
new is here.

## Goals / Non-Goals

**Goals:** a tunnel follows the life cycle of the ruleset (rendered from the document, checked, loaded, undone); a
change of one tunnel does not interrupt the others; traffic of a tunnel can never leave in clear.

**Non-Goals:** replacing OpenVPN for people; being a router for hundreds of sites.

## Decisions

### 1. strongSwan, driven by swanctl

`charon-systemd` from Debian 13, configured by files in `/etc/swanctl/conf.d/` that the agent writes and loads with
`swanctl --load-all`, and asked for state over its VICI socket. Alternatives: Libreswan, whose configuration is loaded
connection by connection through a script; the kernel by hand, which has no IKE.

### 2. An XFRM interface for each connection

Each connection has a device `ga-s<slot>` with its own `if_id`; the agent routes the remote networks to it.

- Rules and counters see a device, as with a card.
- Masquerading of the Internet interface does not touch the tunnel, because its traffic leaves by another device. With
  tunnels made only of policies, masquerading changes the source before the policy is looked up, and the traffic leaves
  in clear by the Internet: the most common mistake of such setups.
- While the tunnel is down the route stays and the device drops the traffic, so nothing leaves in clear.

Alternative: policies alone, matched in nftables by `ipsec` expressions. Rejected for the reasons above.

The slot is stored with the connection, so that a rename or another order does not change the device.

### 3. Keys are outside the document

The document has only whether a gateway has a key and its number. The key goes once from the console to the agent, which
stores it root only. An answer of the API, the changelog, a revision or a console backup never has it. A key is deleted
with the gateway; a gateway that an undo brings back without its key is shown as "key missing" and its connections stay
down. The certificate of the firewall for IPsec comes from an authority of its own in the agent: a certificate of the
remote access VPN proves nothing here.

### 4. Policies

A policy joins the proposals of IKE and of ESP, both lifetimes and PFS. Three are predefined:

| Policy | IKE | Use |
|--------|-----|-----|
| Strong (default) | AES-256-GCM, SHA-384, ECP-384 | two current gateways |
| Compatible | AES-256-CBC, SHA-256, MODP-2048 | most devices |
| Legacy | AES-128-CBC, SHA-1, MODP-1024 | only what cannot be replaced; marked with a warning |

DES, 3DES, MD5, NULL and groups under 1024 bits do not exist, even in a policy of the administrator.

### 5. IKEv1 only by choice

UTM 9 speaks only IKEv1, so leaving it out would prevent joining one, or migrating office by office. It is chosen per
gateway and only in main mode. Aggressive mode shows a hash of the key to anybody who asks and is not offered. In
main mode the key is found by address, so IKEv1 with a key needs a fixed remote address.

IKEv1 has one pair of networks for each negotiation: a connection with several is rendered as one child for each pair,
in both versions, which also works with devices that accept only one.

### 6. Packets

- UDP 500, UDP 4500 and ESP are accepted only from the addresses of enabled gateways, or from any when a gateway has no
  fixed address. The names of gateways use the DNS resolver of definitions.
- MSS is limited to the route on the tunnel devices in both directions.
- A packet that arrives by a tunnel with a source outside its remote networks is dropped.
- IKE and ESP to the gateway itself never enter a tunnel, even one whose remote network is Any.

### 7. OpenVPN between firewalls

- One process and one device `ga-o<slot>` for each tunnel, in TLS mode between two points and without addresses of its
  own. A change of one tunnel does not touch the others, and the kernel alone decides the routes.
- systemd-networkd makes the device, with the routes to the remote networks. Both stay while the tunnel is down, so the
  traffic is dropped there instead of leaving in clear.
- Each end knows the fingerprint of the certificate of the other; there is no authority. The server makes both
  certificates and a `tls-crypt` key, keeps its own and gives the rest in one file, once. A new file replaces the old one.
- The file is a valid `.ovpn` for any OpenVPN from 2.6 on. When it is imported only the address, the protocol, the
  fingerprint, the certificate and the keys are taken from it, and checked: OpenVPN has options that run programs, and
  the file comes from another organization.
- The keys are in the state directory of the agent, root only, in the complete backup of root, and deleted when a
  confirmed configuration no longer has the connection.
- The file of UTM 9 (`.apc`) is another format and is not read.

## Risks / Trade-offs

- [The console is reached through the tunnel that a change breaks] → the change waits for confirmation, as one of
  interfaces does.
- [Tunnel up and no traffic, the most reported problem] → the status shows negotiated networks and bytes in each
  direction, and names the end that is silent.
- [The two ends differ in one parameter] → the last error of IKE is shown in plain words, with the proposals received.
- [The XFRM devices need a kernel module] → it is in the kernel of Debian 13; the agent refuses to enable a connection
  with a clear reason where it is missing, as in some containers.

## Migration Plan

Nothing changes for who has no connection: strongSwan stays stopped. Undoing the change removes files, devices and
routes that have the mark of go-astaro, and leaves connections written by hand in other files alone.

## Open Questions

- Remote access over IKEv2, which phones and Windows have without another program: the usual way needs the password in a
  form that can be read back, and here only its bcrypt hash exists. With certificates alone it would be possible; it is
  left for a change of its own.
