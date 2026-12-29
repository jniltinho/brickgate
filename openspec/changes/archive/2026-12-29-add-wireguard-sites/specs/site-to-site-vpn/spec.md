## ADDED Requirements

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
