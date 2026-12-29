# nat-rules Specification

## Purpose
Translates addresses and ports of IPv4 and IPv6 connections that cross the firewall, so that private networks reach
the Internet and internal servers can be published.

## Requirements

### Requirement: Masquerading

The system SHALL translate the source of connections from a chosen network, IPv4 or IPv6, to the current primary
address, or a chosen additional address, of the interface they leave through.

#### Scenario: Dynamic address

- **WHEN** the external address changes
- **THEN** new connections use the new address without administrator action

#### Scenario: IPv6 not chosen

- **WHEN** a dual-stack network is masqueraded only for IPv4, the default
- **THEN** its IPv6 connections keep their address

#### Scenario: Other interface

- **WHEN** the same network reaches another internal network
- **THEN** its address is not translated

### Requirement: Rule types

The system SHALL offer source, destination, full (source and destination) and 1:1 translation, and exceptions (no
translation), each matching source, service and destination, evaluated by position until the first match.

#### Scenario: Published server

- **WHEN** a destination rule sends the external address and port 443 to an internal host
- **THEN** the host receives the connection with the client's address

#### Scenario: Full translation

- **WHEN** a LAN client uses the external address of a server in the same LAN with a full NAT rule
- **THEN** the connection works in both directions

#### Scenario: Overlapping rules

- **WHEN** a destination rule comes before a full NAT rule for the same address and port
- **THEN** only the first applies: the source is not translated and only its automatic rule counts

#### Scenario: Exception

- **WHEN** an exception comes before a source rule
- **THEN** the connections it matches keep their address

#### Scenario: Exception and masquerading

- **WHEN** an exception matches connections that masquerading would also cover
- **THEN** they are not masqueraded

#### Scenario: 1:1

- **WHEN** a /28 is mapped to another /28
- **THEN** each address is translated to the one in the same place of the other network

#### Scenario: 1:1 with IPv6

- **WHEN** an internal IPv6 prefix is mapped to another prefix of the same length
- **THEN** the prefix changes and the rest of the address stays

### Requirement: Validation of translations

The system SHALL refuse a translation to a definition that does not give exactly one address, a service change
between protocols, and a 1:1 mapping between networks of different sizes.

#### Scenario: Target is a group

- **WHEN** the new destination is a network group
- **THEN** the rule is refused

#### Scenario: Different protocol

- **WHEN** a TCP service is translated to a UDP service
- **THEN** the rule is refused

#### Scenario: Mixed families

- **WHEN** an IPv4 destination is translated to an IPv6 address
- **THEN** the rule is refused

### Requirement: Order with the filter

The system SHALL filter after translating the destination and before translating the source.

#### Scenario: Rule for a published server

- **WHEN** an administrator writes the rule for a published server
- **THEN** the rule needs the internal address as destination, and the NAT form says so

### Requirement: Automatic rule of a translation

The system SHALL optionally create the firewall rule that allows the traffic of a translation, limited to it.

#### Scenario: Automatic rule on

- **WHEN** a destination rule has the option on
- **THEN** the published service works without a manual rule, and other ports of the host stay blocked

#### Scenario: Direct access

- **WHEN** a host reaches the internal server's address directly, without the translation
- **THEN** the automatic rule does not allow it

#### Scenario: Option off

- **WHEN** the option is off and no rule allows the traffic
- **THEN** the connection is dropped and logged

### Requirement: New translations are disabled

The system SHALL create translation rules disabled.

#### Scenario: New rule

- **WHEN** an administrator creates a translation
- **THEN** it has no effect until enabled

### Requirement: Console protected from translation

The system SHALL NOT translate console and shell traffic that comes from their allowed networks to the firewall.

#### Scenario: Every service translated

- **WHEN** a destination rule sends every service of the external address to a host
- **THEN** the console still answers from its allowed networks
