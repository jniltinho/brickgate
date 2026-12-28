# Design

## Context

Builds on the document, the agent, the rendering and the undo of `add-firewall-platform`; see its design. Only what is
new is here.

## Goals / Non-Goals

**Goals:** a tunnel follows the life cycle of the ruleset (rendered from the document, checked, loaded, undone); a
change of one tunnel does not interrupt the others; traffic of a tunnel can never leave in clear.

**Non-Goals:** replacing OpenVPN for people; being a router for hundreds of sites.

## Decisions

### 1. strongSwan, driven over its socket

`charon-systemd` from Debian 13, started by the agent with a configuration of its own and only while there is an enabled
connection that has its key. Connections and keys go over the VICI socket, so no file of strongSwan has them, and a
change loads only the connection that changed. The service of the package (`strongswan.service`) does not start on a
machine that go-astaro runs: both would want the same ports. The agent stops it when it starts, because `apt` leaves it running and it would answer in place of ours. Alternatives: `swanctl` with files, which would hold the
keys and load everything; Libreswan, whose configuration is loaded through a script; the kernel by hand, without IKE.

The agent starts the tunnels itself and tries again every 10 to 20 seconds. The wait is random because two ends that both
start would otherwise do it at the same moment again and again.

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

The document does not have the key. It goes once from the console to the agent, which stores it root only; the status says
when it is missing. An answer of the API, the changelog, a revision or a console backup never has it; the complete backup
of root does. A key is deleted when a confirmed configuration no longer has the connection.

With certificates each connection has its own key pair, made by the agent and signed by itself, and the administrator
exchanges the two certificates, which are not secret. Exactly the registered one is accepted. An authority would add
nothing: with two ends there is nobody else to vouch for, and one that signs more than the other gateway, such as that of
the remote access VPN, would let its users in. The certificate of the other end is in the configuration, because it is
public; the key of this end is with the agent, as the preshared one. It is RSA, the only kind that many gateways accept
with IKEv1. The names of the ends are those of the certificates. This also gives IKEv1 to an end without a fixed address.

### 3a. One object for a connection

UTM has gateways, connections and policies apart. The remote networks belong to the gateway there, so a gateway can only
have one connection, and two objects say no more than one. The policy is one of three, or the parameters of the
connection itself; to share own parameters between connections is left for when somebody has many.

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
connection and only in main mode. Aggressive mode shows a hash of the key to anybody who asks and is not offered. In
main mode the key is found by address, so IKEv1 with a key needs a fixed remote address.

IKEv1 has one pair of networks for each negotiation: a connection with several is rendered as one child for each pair,
in both versions, which also works with devices that accept only one.

### 6. Packets

- UDP 500, UDP 4500 and ESP are accepted only from the addresses of enabled gateways, or from any when a gateway has no
  fixed address. The names of gateways use the DNS resolver of definitions.
- The devices have an MTU of 1400, and TCP segments are limited to it in both directions.
- A packet that arrives by a tunnel with a source outside its remote networks is dropped.
- The address of the gateway cannot be in its remote networks, and Any is not a remote network: IKE and ESP would enter
  their own tunnel.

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
- [Tunnel up and no traffic, the most reported problem] → the status shows bytes in each direction, and the pairs
  of networks that are not up.
- [The two ends differ in one parameter] → the last error of IKE is shown in plain words, with the proposals received.
- [The XFRM devices need a kernel module] → it is in the kernel of Debian 13; where it is missing the change fails and
  is undone.

## Migration Plan

Nothing changes for who has no connection: strongSwan stays stopped. Undoing the change removes files, devices and
routes that have the mark of go-astaro, and leaves connections written by hand in other files alone.

## Open Questions

- Remote access over IKEv2, which phones and Windows have without another program: the usual way needs the password in a
  form that can be read back, and here only its bcrypt hash exists. With certificates alone it would be possible; it is
  left for a change of its own.
