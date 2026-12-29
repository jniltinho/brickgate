# site-to-site-vpn Specification

## Purpose
Joins the internal networks of this firewall to those of other gateways through encrypted OpenVPN or IPsec tunnels, with the same
rules and definitions as the rest of the network.

## Requirements

### Requirement: OpenVPN between firewalls

The system SHALL join two firewalls by an OpenVPN tunnel of which one end is the server. The server SHALL make one file
with all that the client needs, and the client SHALL import it.

#### Scenario: Two firewalls joined

- **WHEN** the server makes the file and the client imports it
- **THEN** the tunnel is up and the networks of both ends reach each other, over IPv4 and IPv6

#### Scenario: New file

- **WHEN** another file is made for the same connection
- **THEN** the one before no longer connects

#### Scenario: File with other options

- **WHEN** an imported file has options that run a program or change the system
- **THEN** they have no effect

#### Scenario: Damaged file

- **WHEN** the file lacks a part, or its certificate and key do not belong together
- **THEN** it is refused and the one in use stays

#### Scenario: Port in use

- **WHEN** the port of a server is that of the console, the shell, the VPN server or another connection
- **THEN** the change is refused with the name of the other

### Requirement: One address for a server of OpenVPN

The port of a server of OpenVPN, between firewalls or for accounts, SHALL open on the one address of the firewall that its
settings name. A change that turns a server on or keeps it on without an address SHALL be refused.

#### Scenario: Another address of the firewall

- **WHEN** somebody asks another address of the firewall at that port, over IPv4 or IPv6
- **THEN** nothing answers

#### Scenario: Server from before

- **WHEN** a configuration from before, or a backup of it, has a server that is on without an address
- **THEN** it goes on as it was, and the console warns until an address is chosen

### Requirement: Remote gateway

The system SHALL describe the other end by its address or host name, or as one without a fixed address, whether this
firewall starts the tunnel or only answers, its IKE version (2 by default), its identity, its authentication and its
remote networks.

#### Scenario: Gateway without a fixed address

- **WHEN** a gateway has no fixed address
- **THEN** it can only answer, needs an identity, and the change is refused with IKEv1 and a preshared key

#### Scenario: Name that changes address

- **WHEN** the host name of a gateway gets another address
- **THEN** the tunnel is established with the new one without a change by the administrator

### Requirement: Authentication

The system SHALL authenticate a gateway by preshared key or by certificate, and SHALL refuse a preshared key shorter
than 20 characters.

#### Scenario: Wrong key

- **WHEN** the keys of the two ends differ
- **THEN** the tunnel stays down and the status says that the authentication failed

#### Scenario: Two ends with certificates

- **WHEN** each end has the certificate of the other one
- **THEN** the tunnel comes up, with IKEv2 and with IKEv1, and no key was exchanged

#### Scenario: Certificate not registered yet

- **WHEN** a connection by certificate does not have that of the other end
- **THEN** it waits, its status says so, and the certificate of this end can be downloaded

#### Scenario: Certificate of the remote access VPN

- **WHEN** a gateway presents a certificate issued for a user of OpenVPN
- **THEN** it is refused

#### Scenario: Key asked back

- **WHEN** any API route, revision, changelog, log or console backup is read
- **THEN** it does not contain the key, only whether there is one

#### Scenario: Key missing

- **WHEN** a restore brings back a connection whose key does not exist
- **THEN** it stays down and the console asks for the key again

### Requirement: Policies

The system SHALL offer ready policies and own parameters of a connection, with proposals of IKE and ESP, lifetimes and
perfect forward secrecy, and SHALL NOT offer DES, 3DES, MD5, unencrypted ESP or groups under 1024 bits.

#### Scenario: Weak policy

- **WHEN** a connection uses a policy with SHA-1 or a group under 2048 bits
- **THEN** it is accepted and marked with a warning

#### Scenario: Aggressive mode

- **WHEN** a peer starts IKEv1 in aggressive mode
- **THEN** it is refused

#### Scenario: Nothing in common

- **WHEN** the other end proposes nothing that the policy accepts
- **THEN** the tunnel stays down and the status shows what was proposed

### Requirement: Connection

The system SHALL join a gateway, a local interface, local networks, remote networks and a policy in a connection, which can be enabled
and disabled, with an optional automatic firewall rule.

#### Scenario: Two networks at each end

- **WHEN** a connection has two local and two remote networks
- **THEN** each local network reaches each remote one

#### Scenario: IPv6 inside IPv4

- **WHEN** the gateways have IPv4 addresses and the networks are IPv6
- **THEN** the networks reach each other

#### Scenario: Networks in conflict

- **WHEN** a remote network overlaps an interface, a static route, the VPN pool or a remote network of another enabled
  connection
- **THEN** the change is refused with the name of the other

#### Scenario: Another connection changed

- **WHEN** a connection is changed
- **THEN** the traffic of the others is not interrupted

### Requirement: Rules

The system SHALL apply the firewall rules to the traffic of tunnels.

#### Scenario: Automatic rule on

- **WHEN** the automatic rule of a connection is on
- **THEN** its local and remote networks reach each other, and no other traffic is allowed

#### Scenario: Automatic rule off

- **WHEN** the automatic rule is off and no rule allows the traffic
- **THEN** the tunnel is up and the traffic is dropped

#### Scenario: Source outside the remote networks

- **WHEN** a packet arrives through a tunnel with a source that is not of its remote networks
- **THEN** it is dropped

### Requirement: Nothing in clear

The system SHALL NOT send traffic for the remote networks outside of the tunnel, also when the tunnel is down.

#### Scenario: Tunnel down

- **WHEN** a host sends to a remote network and the tunnel is down
- **THEN** nothing leaves by the Internet interface

#### Scenario: Masquerading

- **WHEN** the local network is masqueraded on the Internet interface
- **THEN** its traffic to the remote networks enters the tunnel with its own source address

### Requirement: Ports

The system SHALL open IKE and ESP only while a connection is enabled, and only to its gateways when all of them have an
address.

#### Scenario: No connection

- **WHEN** no connection is enabled
- **THEN** a host outside gets no answer from the IKE ports

#### Scenario: Behind address translation

- **WHEN** one of the ends is behind NAT
- **THEN** the tunnel is established over UDP 4500

### Requirement: Recovery

The system SHALL detect a peer that is gone and establish the tunnel again when it starts connections.

#### Scenario: Other end restarted

- **WHEN** the other end restarts without a goodbye
- **THEN** the tunnel is up again within two minutes

#### Scenario: Firewall restarted

- **WHEN** this firewall restarts
- **THEN** its enabled connections are established without an administrator

#### Scenario: Web process stopped

- **WHEN** the web process is not running
- **THEN** the tunnels stay up and are renewed

### Requirement: Status

The system SHALL show for each connection its state, the gateway, the networks, since when, the traffic in each
direction and the last error, and SHALL let an administrator start it
again.

#### Scenario: Tunnel partly up

- **WHEN** only some pairs of networks are established
- **THEN** the connection is shown as partly up, with the ones that are missing

#### Scenario: Auditor

- **WHEN** an auditor asks to restart a tunnel
- **THEN** it is refused

### Requirement: WireGuard between firewalls

The system SHALL join two firewalls by a WireGuard tunnel. Each end SHALL make its own key pair and show the public key, and SHALL accept only the end
whose public key is in the connection.

#### Scenario: Two firewalls joined

- **WHEN** each end has the public key of the other one, and one of them has the address of the other
- **THEN** the tunnel is up and the networks of both ends reach each other, over IPv4 and IPv6

#### Scenario: Key not there yet

- **WHEN** a connection does not have the public key of the other end
- **THEN** it waits, its status says so, and the public key of this end can be copied

#### Scenario: Own key by mistake

- **WHEN** the public key of this end is entered as that of the other
- **THEN** it is refused, and the message says that it is the key of this end

#### Scenario: Another key

- **WHEN** a gateway with a key that is not in the connection sends to the port
- **THEN** no answer leaves

#### Scenario: Another connection changed

- **WHEN** a WireGuard connection is changed
- **THEN** the open connections through the other tunnels go on

### Requirement: The end that waits and the end that connects

A WireGuard connection SHALL open a port only when it names an address of the firewall to listen on, and only on that address. A connection that has neither a gateway nor an
address to listen on SHALL be refused.

#### Scenario: Branch behind a router

- **WHEN** the end behind a router has a gateway and no address to listen on
- **THEN** the tunnel comes up, no port is open at that end, and the other end reaches it also after ten minutes without traffic

#### Scenario: Address of the branch changes

- **WHEN** the end that connects gets another address
- **THEN** the tunnel is up again without a change at the other end

#### Scenario: Name of the gateway gets another address

- **WHEN** the gateway is a DNS host and its address changes
- **THEN** the tunnel is established with the new one without a change by the administrator

#### Scenario: Gateway among its own networks

- **WHEN** the address of the gateway is in the remote networks
- **THEN** a host is refused when saving, and a name keeps the connection down with that reason

#### Scenario: Port in use

- **WHEN** the port is that of the remote access, of an OpenVPN server or connection, of IPsec, or of another WireGuard connection
- **THEN** the change is refused with the name of the other

#### Scenario: Another address of the firewall

- **WHEN** a packet for the port arrives at another address of the firewall
- **THEN** it is dropped

### Requirement: Guarantees of every tunnel

A WireGuard connection SHALL follow the requirements for rules, for nothing in clear and for conflicts between networks that hold for the other tunnels.

#### Scenario: Tunnel down

- **WHEN** a host sends to a remote network while the tunnel is down, also with connections that were open before
- **THEN** nothing leaves by the Internet interface in clear

#### Scenario: Tunnel turned off

- **WHEN** a tunnel of any kind is turned off or loses a network while a connection to that network is open
- **THEN** the connection ends, and no packet of an open TCP connection leaves in clear, also when a rule lets everything out

#### Scenario: Wrong key saved through the tunnel

- **WHEN** a tunnel that is on is changed, and the change is not confirmed in time
- **THEN** the change is taken back

#### Scenario: Source outside the remote networks

- **WHEN** a packet leaves the tunnel with a source that is not of the remote networks
- **THEN** it is dropped

#### Scenario: Automatic rule off

- **WHEN** the automatic rule is off and no rule allows the traffic
- **THEN** the tunnel is up and the traffic is dropped and logged

#### Scenario: Address of a computer

- **WHEN** the local network is masqueraded on the Internet interface
- **THEN** the other office sees the computers with their own addresses

#### Scenario: Power cut

- **WHEN** either firewall starts again
- **THEN** the tunnel comes up without an administrator, within two minutes

### Requirement: State of a WireGuard connection

The system SHALL show such a connection as up only when its last handshake is less than three minutes old, with the address of the other end, the time of the handshake and the
traffic in each direction.

#### Scenario: Other end switched off

- **WHEN** the other end is switched off
- **THEN** the connection is shown as down after three minutes at most, and the mail alert for tunnels is sent if it is on

#### Scenario: Clock set back

- **WHEN** the clock of the firewall goes back and the other end is switched off
- **THEN** the connection is shown as down after three minutes at most

#### Scenario: No answer

- **WHEN** there was never a handshake
- **THEN** the page names what it can be: the address, the port, or the key

### Requirement: Private keys of WireGuard connections

The system SHALL keep the private key of a connection only with the agent, for root.

#### Scenario: Key asked back

- **WHEN** any API route, revision, changelog, log, console backup or list of processes is read
- **THEN** no private key is in it

#### Scenario: Complete backup

- **WHEN** a complete backup is restored on another machine
- **THEN** the tunnel comes up without exchanging keys again

#### Scenario: Key damaged

- **WHEN** the file of a private key is damaged
- **THEN** the connection stays down, says that its key is damaged, and the text of the file is in no message
