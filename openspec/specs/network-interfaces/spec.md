# network-interfaces Specification

## Purpose
Defines how the firewall connects to its networks: physical and VLAN interfaces, their addresses, the default
gateway and static routes.

## Requirements

### Requirement: Interface types

The system SHALL configure Ethernet interfaces and VLAN interfaces, with a symbolic name, MTU and an enabled state.

#### Scenario: VLANs on one card

- **WHEN** two VLANs are created on the same card
- **THEN** each one sends and receives with its own tag and has its own definitions

#### Scenario: Tag in use

- **WHEN** a VLAN tag is repeated on the same card
- **THEN** the change is refused

#### Scenario: Tag changed

- **WHEN** the tag of an existing VLAN is changed, and the change is then undone
- **THEN** the device uses the new tag, and afterwards the old one

#### Scenario: VLAN removed

- **WHEN** a VLAN interface is deleted
- **THEN** the device disappears from the system

### Requirement: Addressing

The system SHALL accept, per interface, static IPv4 and IPv6 addresses, IPv4 by DHCP, IPv6 by router advertisement
or DHCPv6, and additional addresses. It SHALL ignore router advertisements where IPv6 is static or off.

#### Scenario: Additional address

- **WHEN** an additional address is added
- **THEN** the firewall answers on it and it can be used in NAT rules through its own automatic definition

#### Scenario: Overlapping networks

- **WHEN** two interfaces receive overlapping networks
- **THEN** the change is refused with both names

#### Scenario: Rogue advertisement

- **WHEN** a host of the LAN sends router advertisements
- **THEN** the firewall's addresses and default route do not change

#### Scenario: Dynamic address

- **WHEN** an interface uses DHCP
- **THEN** the address and gateway received are shown in the console

### Requirement: Default gateway

The system SHALL allow one interface with a default gateway per address family.

#### Scenario: Second gateway

- **WHEN** a second IPv4 default gateway is configured
- **THEN** the change is refused with the name of the first interface

#### Scenario: Gateway out of reach

- **WHEN** the gateway is not in a network of its interface
- **THEN** the change is refused

### Requirement: Static routes

The system SHALL configure static routes through a gateway, through an interface, or to nowhere (blackhole), with a
metric and an enabled state.

#### Scenario: Network behind a router

- **WHEN** a gateway route is enabled
- **THEN** packets for that network are sent to the router

#### Scenario: Unreachable gateway

- **WHEN** the gateway is in no connected network
- **THEN** the route is refused

### Requirement: IPv6 prefix advertisement

The system SHALL advertise, on chosen interfaces, the IPv6 network of the interface, itself as router, and optional
DNS servers, so that clients configure themselves.

#### Scenario: Client configures itself

- **WHEN** advertisement is enabled on an interface with a /64
- **THEN** a client gets an address of that network and reaches the IPv6 Internet when a rule allows it

#### Scenario: Prefix that is not /64

- **WHEN** the IPv6 network of the interface is not a /64
- **THEN** enabling is refused, because clients could not configure themselves

#### Scenario: Advertisement disabled

- **WHEN** an administrator disables it
- **THEN** the firewall announces that it is no longer a router

### Requirement: IPv6 off

The system SHALL let IPv6 be turned off for the whole firewall, and SHALL then drop all IPv6 traffic instead of
ignoring it.

#### Scenario: IPv6 off

- **WHEN** IPv6 is off and a host sends IPv6 packets through the firewall
- **THEN** they are dropped

### Requirement: Own name servers

The system SHALL let the administrator set the name servers and the host name of the firewall itself, used to
resolve DNS definitions and to find updates.

#### Scenario: Name servers changed

- **WHEN** the administrator changes them
- **THEN** DNS definitions are resolved again through the new ones

### Requirement: Interface in use

The system SHALL refuse to delete an interface referred to by rules, routes or services.

#### Scenario: In use

- **WHEN** an administrator deletes an interface used by a masquerading rule
- **THEN** it is refused and the rule is named

### Requirement: Interface status

The system SHALL show, for each interface, whether it is enabled, whether it has link, its IPv4 and IPv6 addresses
and its traffic.

#### Scenario: Cable removed

- **WHEN** an enabled interface loses link
- **THEN** the console shows it enabled and without link

### Requirement: Unmanaged hardware

The system SHALL list network cards that have no configuration and SHALL leave them down.

#### Scenario: New card

- **WHEN** a card is added to the machine
- **THEN** it appears as unused and passes no traffic
