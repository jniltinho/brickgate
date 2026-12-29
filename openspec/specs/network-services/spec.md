# network-services Specification

## Purpose
Offers the internal networks the basic services they expect from their gateway: name resolution, address assignment
and time.

## Requirements

### Requirement: DNS resolver

The system SHALL answer recursive DNS queries only from allowed networks, through the configured forwarders or,
without them, from the root servers.

#### Scenario: Allowed network

- **WHEN** a host of an allowed network asks for a name
- **THEN** it receives the answer

#### Scenario: Other network

- **WHEN** a host outside the allowed networks sends a query
- **THEN** it gets no answer

#### Scenario: Any refused

- **WHEN** the allowed networks, with groups expanded, include Any, Internet, 0.0.0.0/0, ::/0 or networks that
  together cover one of them
- **THEN** the change is refused, because it would create an open resolver

### Requirement: DNSSEC

The system SHALL offer DNSSEC validation, off by default.

#### Scenario: Bad signature

- **WHEN** validation is on and a signed domain has an invalid signature
- **THEN** the client receives an error instead of the address

### Requirement: Request routing

The system SHALL send queries for a chosen domain, and its subdomains, to chosen servers.

#### Scenario: Internal domain

- **WHEN** a route sends an internal domain to a directory server
- **THEN** names of that domain are resolved by it

#### Scenario: Internal domain without signatures

- **WHEN** validation is on and the route is marked as not signed, which is off by default
- **THEN** its names are resolved without validation, and the console says so

#### Scenario: Signed domain

- **WHEN** validation is on, the route is not marked, and the server gives an invalid answer
- **THEN** the client receives an error

### Requirement: Static names

The system SHALL answer for host names written in host definitions, with an optional reverse name.

#### Scenario: Static name

- **WHEN** a host definition has a name
- **THEN** the resolver returns its IPv4 and IPv6 addresses

### Requirement: Resolver cache

The system SHALL let an administrator empty the resolver cache.

#### Scenario: Cache emptied

- **WHEN** an administrator empties the cache after an outside record changed
- **THEN** the next query returns the new value

### Requirement: DHCP server

The system SHALL assign IPv4 addresses on chosen interfaces with range, gateway, up to two DNS servers, domain and
lease time between 10 minutes and 30 days (one day by default).

#### Scenario: New client

- **WHEN** a client asks for an address on a configured interface
- **THEN** it receives a free address of the range and the options

#### Scenario: Range outside the network

- **WHEN** the range is not inside a network of the interface
- **THEN** the change is refused

#### Scenario: Client blocked by a rule

- **WHEN** a firewall rule drops a client that asks for an address
- **THEN** it still receives one, and the console says that DHCP is controlled in the DHCP page and not by rules

#### Scenario: Interface with dynamic address

- **WHEN** a DHCP server is created on an interface that gets its address by DHCP
- **THEN** the change is refused

### Requirement: Static assignments

The system SHALL give a host the address of its definition when the definition has a MAC address and a DHCP server,
and SHALL offer to serve only such hosts.

#### Scenario: Known host

- **WHEN** a client with a registered MAC address asks for an address
- **THEN** it receives the address of its definition

#### Scenario: Address already leased

- **WHEN** another client has a current lease for that address
- **THEN** the change is refused with the client and the expiry of the lease

#### Scenario: Address inside the range

- **WHEN** the static address is inside the dynamic range
- **THEN** the server does not give it to another client

#### Scenario: Only known hosts

- **WHEN** the option is on and an unknown client asks for an address
- **THEN** it receives none

### Requirement: Leases

The system SHALL list current leases with address, MAC address, name and expiry, and SHALL create a host definition
from one.

#### Scenario: From lease to definition

- **WHEN** an administrator turns a lease into a definition
- **THEN** the form opens filled with address, MAC address and name

### Requirement: Time

The system SHALL keep its clock synchronised with configured servers and SHALL serve time to allowed networks.

#### Scenario: Client

- **WHEN** a host of an allowed network asks for the time
- **THEN** it receives an answer

#### Scenario: Program that ended

- **WHEN** the resolver, the DHCP server or the time server is in use and its program does not run
- **THEN** the dashboard says which one

#### Scenario: Time servers out of reach

- **WHEN** no time server answers
- **THEN** the dashboard shows that the clock is not synchronised
