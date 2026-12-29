# object-definitions Specification

## Purpose
Provides the named network and service objects that rules, translations, routes and services refer to, so that an
address or port is written once.

## Requirements

### Requirement: Network definitions

The system SHALL offer the types host, DNS host, DNS group, network, range and network group, each with a unique
name and an optional comment. Host, network and range SHALL accept IPv4, IPv6 or both.

#### Scenario: Dual-stack host

- **WHEN** a host is saved with an IPv4 and an IPv6 address and used in a rule
- **THEN** the rule applies to both addresses

#### Scenario: Host bits set

- **WHEN** a network is saved as 192.0.2.10/24
- **THEN** it is refused and 192.0.2.0/24 is suggested

#### Scenario: Duplicate name

- **WHEN** a definition is saved with a name already in use, whatever the case
- **THEN** it is refused

#### Scenario: Own address

- **WHEN** a host is saved with an address of one of the firewall's interfaces
- **THEN** it is refused and the automatic definition is suggested

### Requirement: Service definitions

The system SHALL offer the types TCP, UDP, TCP/UDP, ICMP, ICMPv6, IP protocol and service group. TCP and UDP SHALL
accept a port or range for destination and for source.

#### Scenario: Port range

- **WHEN** a TCP service has destination 8000:8010
- **THEN** a rule with it matches both ends and everything between them

#### Scenario: Invalid range

- **WHEN** the first port is greater than the last
- **THEN** the service is refused

### Requirement: Predefined services

The system SHALL come with definitions for common services and for Any, which can be used but not deleted.

#### Scenario: First use

- **WHEN** an administrator creates the first rule
- **THEN** HTTP, HTTPS, DNS, SSH and other common services can be chosen

### Requirement: Groups

The system SHALL allow groups inside groups and SHALL refuse a cycle.

#### Scenario: Cycle

- **WHEN** group A contains B and an administrator adds A to B
- **THEN** the change is refused

#### Scenario: Group changed

- **WHEN** a member is added to a group used by rules
- **THEN** the rules apply to the new member without being edited

#### Scenario: Empty group

- **WHEN** the last member of a group used by an enabled rule is removed
- **THEN** the change is refused with the rule's name

### Requirement: Automatic interface definitions

The system SHALL keep, for each interface, the definitions "(Address)", "(Network)" and "(Broadcast)", which follow
the interface and cannot be edited or deleted.

#### Scenario: Address changes

- **WHEN** an interface with a dynamic address receives a new one
- **THEN** rules that use its "(Address)" definition follow it without administrator action

#### Scenario: Interface renamed

- **WHEN** an interface is renamed
- **THEN** its definitions take the new name and rules keep working

### Requirement: Any and Internet

The system SHALL provide "Any", which matches every address, and "Internet", which matches every address reached
through the interface with the default gateway.

#### Scenario: Internet as destination

- **WHEN** a rule allows the LAN to reach Internet and a packet goes to another internal network
- **THEN** the rule does not match

### Requirement: Binding to an interface

The system SHALL let a definition be bound to an interface, so that it matches only packets that enter (as source)
or leave (as destination) through it.

#### Scenario: Outgoing interface unknown

- **WHEN** a definition bound to an interface is used as destination of a destination translation, or as an address
  of the firewall
- **THEN** it is refused, because the outgoing interface is not known there

#### Scenario: Wrong interface

- **WHEN** a packet with the bound source address enters through another interface
- **THEN** the rule does not match

### Requirement: DNS definitions

The system SHALL resolve DNS hosts and DNS groups periodically and SHALL keep the last known addresses when a lookup
fails. A DNS host uses one address per family; a DNS group uses all.

#### Scenario: Address changes

- **WHEN** the name resolves to a new address
- **THEN** rules use it after the record expires, without a new revision

#### Scenario: Lookup fails

- **WHEN** the name server does not answer
- **THEN** the last known addresses stay in use and the definition is marked as outdated

#### Scenario: Never resolved

- **WHEN** a name has never been resolved
- **THEN** rules that use it do not match through it, and the console shows a warning on the definition and on the
  rules

### Requirement: Where an object is used

The system SHALL show every place that uses an object and SHALL refuse to delete one in use.

#### Scenario: Delete in use

- **WHEN** an administrator deletes a host used by two rules
- **THEN** it is refused and both rules are listed
