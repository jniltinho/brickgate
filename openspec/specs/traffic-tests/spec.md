# traffic-tests Specification

## Purpose
Proves with real packets, between machines of a laboratory, that the rules, the translations and the tunnels do what the console says.

## Requirements

### Requirement: Table of who reaches what

The lab SHALL try, with real packets between machines with the package, each line of a table written by hand, and SHALL fail on any answer that the table does not announce.

#### Scenario: Open port

- **WHEN** a line says that `wan` reaches port 443 of `server` over IPv6
- **THEN** the service answers, and the source that it saw is that of the line

#### Scenario: Port that nobody opened

- **WHEN** the test tries a port that no line opens
- **THEN** there is no answer, and no packet of the test passed the filter

#### Scenario: Server that is down

- **WHEN** a service does not answer from its own network either
- **THEN** the test fails, and does not count the silence as a refusal

#### Scenario: Rule that is too wide

- **WHEN** the configuration allows one port more than the table
- **THEN** the test fails and names the line

### Requirement: Servers without NAT

The lab SHALL have a server with public addresses behind the firewall, which keeps them in both directions.

#### Scenario: From the Internet

- **WHEN** `wan` asks for the page of `server` by its own address
- **THEN** a rule decides, and `server` sees the address of `wan`

#### Scenario: To the Internet

- **WHEN** `server` opens a connection to `wan`
- **THEN** `wan` sees the address of `server`, and not that of the firewall

#### Scenario: Server that was taken over

- **WHEN** `server` tries `lan`, or the console, the shell and the other ports of the firewall on any of its addresses, over both families
- **THEN** nothing lets it in

#### Scenario: Forged address

- **WHEN** a machine sends with an address of another network of the lab
- **THEN** the packet is dropped and logged as spoofed

### Requirement: Browsing behind NAT

A machine of the LAN SHALL browse by name over HTTP and HTTPS, over IPv4 with the address of the firewall and over IPv6 with its own.

#### Scenario: Page by name

- **WHEN** `lan` asks for a page by name, with the resolver of the firewall
- **THEN** it arrives whole over both families

#### Scenario: From outside

- **WHEN** `wan` opens a connection to the private address of `lan`, or to its IPv6 address without a rule
- **THEN** it is not let through

#### Scenario: Real Internet not reachable

- **WHEN** the real Internet was asked for and there is no IPv6
- **THEN** the report says that this part was not checked

### Requirement: Ports published to a machine behind NAT

The lab SHALL try published ports from the Internet, over TCP and UDP and both families, on the main and on an additional address, and SHALL show with a capture at the target what stays closed.

#### Scenario: Published port

- **WHEN** `wan` asks a public address of the firewall for a port that is published and that a rule opens
- **THEN** the machine of the LAN answers, it saw the address of `wan`, and the answer comes from the address and port that were asked

#### Scenario: No rule

- **WHEN** a port is published and no rule opens it, or the rule names another source
- **THEN** no packet arrives at the machine of the LAN

#### Scenario: Automatic rule

- **WHEN** a port is published with its automatic rule and `wan` asks for the private address
- **THEN** no packet arrives at the machine of the LAN

#### Scenario: Turned off and on

- **WHEN** the translation is turned off, and later on again
- **THEN** new connections are closed, and later open

#### Scenario: From inside

- **WHEN** a machine of the LAN asks for the public address and the translation is of the type full
- **THEN** the machine that is published answers

#### Scenario: Behind two translations

- **WHEN** a router with NAT in front of a firewall publishes a port to it, and the firewall publishes that port
- **THEN** the machine behind both answers, and saw the address of `wan`

### Requirement: Machines behind the firewall through the VPN

Each kind of VPN SHALL reach the private and the public machine behind the firewall, and nothing that its profile or its rule does not allow.

#### Scenario: Client behind a NAT

- **WHEN** a computer behind a home router connects with OpenVPN
- **THEN** it reaches the networks of its profile, and no other

#### Scenario: Office behind a NAT

- **WHEN** a firewall behind a NAT starts an IPsec tunnel
- **THEN** both offices reach each other with their own addresses

#### Scenario: Tunnel down

- **WHEN** a tunnel of any kind stops while a connection is open, and the firewall has a default gateway
- **THEN** no packet for the networks behind it leaves by the card of the Internet

#### Scenario: Large transfer

- **WHEN** 40 MB go through a tunnel in each direction, over IPv4 and IPv6
- **THEN** they arrive whole
