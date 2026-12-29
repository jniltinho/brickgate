# remote-access-vpn Specification

## Purpose
Lets people outside reach chosen internal networks through an encrypted OpenVPN tunnel, with an account, a personal
certificate and the same firewall rules as everyone else.

## Requirements

### Requirement: VPN server

The system SHALL offer one OpenVPN server for remote access, with listening address, protocol (UDP by default, or
TCP), port, public host name, an IPv4 pool, an IPv6 pool (a private one is generated), DNS servers and domain for
clients, and an enabled state, off by default.

#### Scenario: Server enabled

- **WHEN** an administrator enables the server
- **THEN** an automatic rule opens only its port, and clients can connect over IPv4 and, when the firewall has a
  public IPv6 address, over IPv6

#### Scenario: Pool in conflict

- **WHEN** the pool overlaps a network of an interface or a static route
- **THEN** the change is refused with the name of the other network

#### Scenario: Port in use

- **WHEN** the port and protocol are those of the console or the shell
- **THEN** the change is refused

### Requirement: Encryption

The system SHALL accept only TLS 1.2 or newer and authenticated ciphers, SHALL hide the server from peers without
its key, and SHALL NOT offer compression or legacy ciphers.

#### Scenario: Legacy client

- **WHEN** a client offers only a CBC cipher
- **THEN** the connection is refused

#### Scenario: Probe

- **WHEN** a host without a client file sends packets to the VPN port over UDP
- **THEN** it receives no answer

### Requirement: Two proofs

The system SHALL require both a valid personal certificate and the password of the same account.

#### Scenario: Someone else's certificate

- **WHEN** a user connects with the certificate of another account and the own password
- **THEN** the connection is refused

#### Scenario: Wrong password

- **WHEN** the certificate is valid and the password is wrong
- **THEN** the connection is refused and recorded, and repeated failures are slowed down as at the console

### Requirement: VPN accounts

The system SHALL let an account have VPN access, console access or both. An account with only VPN access SHALL NOT
sign in to the console.

#### Scenario: VPN only

- **WHEN** an account with only VPN access signs in to the console
- **THEN** access is refused with the same message as a wrong password

### Requirement: Profiles

The system SHALL grant access through profiles that join accounts, reachable networks and an optional automatic
firewall rule. An account without an enabled profile SHALL NOT connect.

#### Scenario: Reachable networks

- **WHEN** an account belongs to a profile with one network
- **THEN** the client receives a route to that network only, and other traffic stays outside the tunnel

#### Scenario: Several profiles

- **WHEN** an account belongs to two enabled profiles
- **THEN** it receives the networks of both

#### Scenario: Automatic rule on

- **WHEN** the profile has the automatic rule on
- **THEN** its accounts reach its networks, and accounts of other profiles do not

#### Scenario: Automatic rule off

- **WHEN** the option is off and no rule allows the traffic
- **THEN** the client connects and its traffic is dropped and logged

### Requirement: Full tunnel

The system SHALL send all client traffic, IPv4 and IPv6, through the tunnel when a profile reaches Any or Internet.

#### Scenario: Client with IPv6

- **WHEN** the client has IPv6 at home and the firewall has no IPv6 Internet
- **THEN** the client's IPv6 traffic enters the tunnel and is dropped, and none leaves directly

### Requirement: Nothing in clear

While the VPN is on, the system SHALL NOT send packets for the networks of its clients outside of the tunnel.

#### Scenario: Server that starts again

- **WHEN** a client has a connection open and the VPN server stops or starts again
- **THEN** no packet for its address leaves by another interface, over IPv4 or IPv6, also when the firewall itself answers

#### Scenario: Other network for the clients

- **WHEN** the VPN is turned off or its network changes
- **THEN** the connections of the old network end

### Requirement: Fixed addresses

The system SHALL give each account a fixed address of each pool and an automatic definition "name (VPN)" usable in
rules, and SHALL NOT let a client use another source address.

#### Scenario: Rule for one person

- **WHEN** a rule allows "ana (VPN)" to one server
- **THEN** only that account reaches it through the VPN

#### Scenario: Forged address

- **WHEN** a client sends packets with the address of another account
- **THEN** they are dropped

#### Scenario: Second connection

- **WHEN** an account connects while already connected
- **THEN** the new connection replaces the old one

#### Scenario: Pool full

- **WHEN** there is no free address for a new VPN account
- **THEN** the change is refused

### Requirement: Client file

The system SHALL generate for an account one file with everything the client needs, delivered once to an
administrator over the console. A new file SHALL invalidate the previous one.

#### Scenario: File delivered

- **WHEN** an administrator generates the file
- **THEN** it works in the OpenVPN clients for Windows, macOS, Linux, Android and iOS, and the private key is not
  kept on the firewall

#### Scenario: New file

- **WHEN** a file is generated again for the account
- **THEN** the certificate of the previous file is refused

### Requirement: Revocation

The system SHALL end the open connection and refuse new ones when an account is disabled, deleted, loses its profile
or has its certificate revoked or its password changed.

#### Scenario: Own access

- **WHEN** an administrator connected through the VPN disables the account used for that connection
- **THEN** it is refused with the reason

#### Scenario: Account disabled

- **WHEN** an administrator disables a connected account
- **THEN** its connection ends within ten seconds and it cannot connect again

#### Scenario: Control channel

- **WHEN** the web process or an ordinary user tries to reach the control channel of the VPN server
- **THEN** access is refused by the system

#### Scenario: Web process stopped

- **WHEN** the web process is not running
- **THEN** connected clients stay, and authorised accounts can still connect

#### Scenario: Configuration undone

- **WHEN** an earlier configuration revision is restored
- **THEN** a revoked certificate stays revoked and a disabled account stays disabled

### Requirement: Connections

The system SHALL show who is connected, from which address, since when and with how much traffic, SHALL let an
administrator end a connection, and SHALL record connections, refusals and ends.

#### Scenario: End a connection

- **WHEN** an administrator ends a connection
- **THEN** it closes and the action is recorded with the administrator's name

### Requirement: Certificate authority

The system SHALL create its own certificate authority for the VPN, keep its key out of reach of the web process, and
warn 30 days before a certificate expires.

#### Scenario: Key requested

- **WHEN** any API route is called
- **THEN** no answer contains the key of the authority
