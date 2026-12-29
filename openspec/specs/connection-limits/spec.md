# connection-limits Specification

## Purpose
Slows down an address that opens connection after connection to a service that has to stay open, such as one that guesses
passwords, without closing the service to the others.

## Requirements

### Requirement: Limit of a rule

The system SHALL let an administrator set, in a firewall rule that allows, how many new TCP connections per minute each
source may open, from 1 to 10,000. Each attempt to open one counts, also a repeated one. Without a limit the rule SHALL
allow as many as come.

#### Scenario: Over the limit

- **WHEN** a rule has a limit of 10 and one address opens 15 connections within two seconds
- **THEN** the first 10 are accepted and the other 5 are dropped

#### Scenario: Another source

- **WHEN** one address is over the limit and another one opens its first connection
- **THEN** the other one is accepted

#### Scenario: Several services and destinations

- **WHEN** a rule with a limit of 10 has two services, and one address opens 6 connections to each within two seconds
- **THEN** 10 are accepted in all

#### Scenario: Two rules

- **WHEN** an address is over the limit of one rule and opens a connection that another rule with a limit allows
- **THEN** the other rule counts it by itself and accepts it

### Requirement: Rate over time

The system SHALL accept a source again as its allowance returns, evenly over the minute. A source that was quiet SHALL be
able to use a whole minute's allowance at once, so up to twice the limit may pass in its first minute.

#### Scenario: Continuous attempts

- **WHEN** an address that was quiet tries without a pause for one minute against a limit of 10
- **THEN** at least 10 and at most 20 connections are accepted

#### Scenario: Pause

- **WHEN** an address went over the limit and then opens nothing for a minute
- **THEN** its next connection is accepted

### Requirement: Decision over the limit

The system SHALL drop a connection over the limit without looking at the rules that follow.

#### Scenario: Wider rule below

- **WHEN** a connection is over the limit of a rule, and a later rule allows the same traffic without a limit
- **THEN** it is dropped

#### Scenario: Exception above

- **WHEN** a firewall rule without a limit, above the one with it, allows an office to the same service
- **THEN** connections of the office are neither counted nor limited

### Requirement: Open connections are not limited

The system SHALL count only the opening of connections, never the packets of one that is established, nor those that
belong to no connection.

#### Scenario: Open session

- **WHEN** an address has an open connection and goes over the limit with new ones
- **THEN** the open connection keeps working

#### Scenario: Packets of no connection

- **WHEN** blocking of invalid packets is off, and an address sends 50 invalid TCP packets and then opens 10 connections
  against a limit of 10
- **THEN** the 10 are accepted

### Requirement: Limit of a published service

The system SHALL offer the same limit in a translation of the destination that has the automatic firewall rule, and count
the address of the client, not the one after the translation.

#### Scenario: Published server

- **WHEN** a destination rule with the automatic rule and a limit of 10 publishes a server, and one address on the Internet
  opens 15 connections to it within two seconds
- **THEN** the server receives 10

#### Scenario: Full translation

- **WHEN** the translation also changes the source, and two clients open 8 connections each
- **THEN** each one is counted by its own address, and all are accepted

#### Scenario: Office without a limit

- **WHEN** a translation of the same service for the office, without a limit, comes before the limited one
- **THEN** connections of the office are neither counted nor limited

#### Scenario: Translation to a service of the firewall

- **WHEN** a limited translation leads to the DNS port of the firewall, and the source may also use that DNS directly
- **THEN** connections that were translated are limited, and direct ones are not

### Requirement: What is allowed before the rules

The system SHALL say in the form of a firewall rule that its limit does not count connections that the automatic rule of
a translation or a service of the firewall allows before it.

#### Scenario: Source translation

- **WHEN** a source translation with its automatic rule on allows the traffic of a limited firewall rule
- **THEN** it is not limited, and it is once the automatic rule is turned off

### Requirement: What is one source

The system SHALL count each IPv4 address by itself, and all the addresses of an IPv6 /64 network together.

#### Scenario: Addresses of one computer

- **WHEN** two addresses of the same /64 open 8 connections each within two seconds against a limit of 10
- **THEN** 10 are accepted in all

#### Scenario: Another IPv6 network

- **WHEN** an address of another /64 opens a connection meanwhile
- **THEN** it is accepted

### Requirement: Only TCP

The system SHALL limit TCP only, SHALL allow the other protocols of the rule as without a limit, and SHALL refuse a limit
where no service of the rule is TCP.

#### Scenario: Service with both protocols

- **WHEN** a rule with a limit allows a service over TCP and UDP
- **THEN** its UDP packets are not counted, and the form says so

#### Scenario: Only UDP

- **WHEN** an administrator sets a limit in a rule whose services are all UDP
- **THEN** it is refused on that field, with the reason

### Requirement: Validation of limits

The system SHALL refuse, also through the API, a limit out of range, in a rule that drops or rejects, and in a translation
without the automatic rule or that does not translate the destination.

#### Scenario: Drop rule

- **WHEN** a program sends a drop rule with a limit
- **THEN** it is refused on the field of the limit, and nothing changes

#### Scenario: Automatic rule off

- **WHEN** a destination rule has a limit and its automatic firewall rule is off
- **THEN** it is refused, and the message says to put the limit in the firewall rule

### Requirement: Visible limit

The system SHALL log each connection dropped by a limit as dropped by its rule, within the limits of the log and also when
the rule does not log what it allows, and SHALL show the limit in the lists of rules.

#### Scenario: Who was dropped

- **WHEN** a connection is over the limit of an allow rule
- **THEN** the firewall log has a dropped entry with the source, that leads to the rule

#### Scenario: Logging off

- **WHEN** an administrator looks at the logging option of a rule with a limit, or searches the log without a result
- **THEN** the console says that what a limit drops is logged also with the option off

### Requirement: Limits never lock out

The system SHALL accept console and shell access before any limit, and SHALL treat a source as within the limit when it
cannot count it because too many sources are being counted.

#### Scenario: Console

- **WHEN** an address allowed to the console goes over the limit of a rule that includes the port of the console
- **THEN** the console still answers it

#### Scenario: Too many sources

- **WHEN** the count is full and a new address opens a connection that a limited rule allows
- **THEN** it is accepted

### Requirement: Limits on the entrance of the VPN

The system SHALL treat adding, changing or removing a limit that applies to a port of an enabled VPN server as a risky
change, which is undone unless it is confirmed.

#### Scenario: Lower limit

- **WHEN** the limit of a rule that allows the TCP port of the VPN server goes from 100 to 1
- **THEN** the change waits for confirmation

#### Scenario: Another port that leads to it

- **WHEN** the limit changes in a translation from another port to the TCP port of the VPN server
- **THEN** the change waits for confirmation

#### Scenario: Other port

- **WHEN** the limit of a rule for a web server behind the firewall changes
- **THEN** the change is in use at once

### Requirement: Existing configurations

The system SHALL keep the meaning of configurations, revisions and backups made before limits existed.

#### Scenario: Backup without limits

- **WHEN** a backup of an older version is restored
- **THEN** its rules allow as many connections as before
