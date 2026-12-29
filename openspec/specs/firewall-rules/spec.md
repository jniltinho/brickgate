# firewall-rules Specification

## Purpose
Decides which connections pass through the firewall or reach it, using ordered rules over definitions, with
everything else blocked and logged.

## Requirements

### Requirement: Default policy

The system SHALL block and log every packet that no rule allows, both through the firewall and to it.

#### Scenario: No rule

- **WHEN** no enabled rule matches a new connection
- **THEN** it is dropped and appears in the log as default drop

### Requirement: Rule content

The system SHALL build a rule from one or more sources, services and destinations, an action (allow, drop or
reject), an optional group, comment and logging, and SHALL apply it to every combination of them.

#### Scenario: Combinations

- **WHEN** a rule has two sources, two services and two destinations
- **THEN** the eight combinations match and nothing else does

#### Scenario: Reject

- **WHEN** a rule with the reject action matches a TCP connection
- **THEN** the client receives an immediate refusal

#### Scenario: Mixed families

- **WHEN** a rule has an IPv4 source and an IPv6-only destination
- **THEN** the console warns that the rule can never match

### Requirement: Order

The system SHALL evaluate enabled rules by position and stop at the first match. Moving a rule SHALL be one
revision.

#### Scenario: Drop before allow

- **WHEN** a drop rule comes before an allow rule and both match
- **THEN** the connection is dropped

#### Scenario: Rule moved

- **WHEN** the allow rule is moved above it
- **THEN** new connections are allowed

### Requirement: New rules are disabled

The system SHALL create rules disabled, and SHALL enable and disable them with one action in the list.

#### Scenario: New rule

- **WHEN** an administrator creates a rule
- **THEN** it has no effect until enabled

### Requirement: Established connections

The system SHALL allow packets of connections already accepted and related ones. A changed rule SHALL affect only
new connections, and the console SHALL say so.

#### Scenario: Rule disabled

- **WHEN** an allow rule is disabled while a connection it allowed is open
- **THEN** that connection continues, and new ones are blocked

### Requirement: Rules and the firewall itself

The system SHALL let an allow rule open a port of the firewall only when its destination names one of the firewall's
own addresses. Drop and reject rules whose destination includes the firewall SHALL also protect it.

#### Scenario: Allow to Any

- **WHEN** a rule allows the LAN to Any with any service, and a LAN host connects to a service of the firewall not
  offered to it
- **THEN** the connection is dropped

#### Scenario: Drop to Any

- **WHEN** a rule drops a host to Any and that host connects to the firewall's VPN port
- **THEN** the packet is dropped

#### Scenario: Explicit address

- **WHEN** a rule allows a service to "External (Address)"
- **THEN** that port of the firewall is reachable

#### Scenario: Firewall as source

- **WHEN** a rule has one of the firewall's own addresses as source
- **THEN** it is refused with the explanation that the firewall's own traffic is not filtered

### Requirement: Automatic rules

The system SHALL create the rules its own features need, show them on request, read-only, with the feature that
created them, and remove them with it.

#### Scenario: Service enabled

- **WHEN** the VPN server is enabled
- **THEN** an automatic rule allows its port, and disappears when it is disabled

#### Scenario: Order of automatic rules

- **WHEN** a user drop rule covers a client's address and the VPN server is enabled
- **THEN** the client does not reach the VPN port, because user rules come before service rules

### Requirement: Console always reachable

The system SHALL evaluate console and shell access before every user rule and translation.

#### Scenario: Drop everything

- **WHEN** a rule that drops Any to Any is enabled at the top
- **THEN** the console still answers from its allowed networks

### Requirement: IPv4 and IPv6 alike

The system SHALL apply the same rules, order, logging and default policy to IPv4 and IPv6, and SHALL filter IPv6
also when no rule mentions it.

#### Scenario: IPv6 without a rule

- **WHEN** the only rule allows IPv4 definitions and an IPv6 connection arrives
- **THEN** it is dropped and logged

#### Scenario: Any

- **WHEN** a rule has Any as source and destination
- **THEN** it applies to both families

#### Scenario: Extension headers

- **WHEN** an IPv6 packet carries extension headers before TCP
- **THEN** the rule sees the real TCP port

### Requirement: ICMP settings

The system SHALL have separate settings for the firewall answering ping, for forwarding ping from internal networks
and for forwarding other ICMP. ICMP errors of accepted connections and IPv6 neighbour discovery SHALL always work.

#### Scenario: Ping hidden

- **WHEN** answering ping is turned off
- **THEN** the firewall does not answer echo requests, and connections through it keep working

#### Scenario: Large packets

- **WHEN** a router on the path reports that a packet is too big
- **THEN** the message reaches the sender

### Requirement: Advanced settings

The system SHALL offer anti-spoofing, blocking of invalid packets, logging of dropped broadcasts, and helpers for
FTP and TFTP, each with its own switch.

#### Scenario: Spoofed source

- **WHEN** anti-spoofing is on and a packet with a LAN source enters through the external interface
- **THEN** it is dropped and logged as spoofed

#### Scenario: Addresses without a route back

- **WHEN** anti-spoofing is on and a client asks for an address by DHCP or uses IPv6 neighbour discovery
- **THEN** the packet is not taken as spoofed

#### Scenario: Broadcasts

- **WHEN** logging of broadcasts is off, its default
- **THEN** dropped broadcasts do not appear in the log

#### Scenario: Active FTP

- **WHEN** the FTP helper is on and a rule allows FTP
- **THEN** the data connection works without another rule

### Requirement: Finding rules

The system SHALL filter rules by group and by text over names of sources, services, destinations, group and comment.

#### Scenario: Search

- **WHEN** an administrator types the name of a host
- **THEN** rules that use it are listed, also those that use it through a group
