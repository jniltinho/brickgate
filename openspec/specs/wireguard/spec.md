# wireguard Specification

## Purpose
Lets the accounts of the firewall reach the internal network with WireGuard.

## Requirements

### Requirement: Devices

The system SHALL let an administrator add named devices to an account with access to the VPN, and give the file of each
one once.

#### Scenario: Telephone

- **WHEN** a device is added and its QR code is read by the application of WireGuard
- **THEN** it reaches over IPv4 and IPv6 what the profiles of its account allow, and nothing else

#### Scenario: File asked again

- **WHEN** the file of a device is needed once more
- **THEN** the device gets a new key, and the one of before stops working

### Requirement: The account decides

The system SHALL close the devices of an account at once when the account is turned off, deleted or loses the VPN.

#### Scenario: Person who leaves

- **WHEN** an administrator turns the account off
- **THEN** its devices reach nothing within two seconds, also with a connection that is open

### Requirement: Closed by default

The system SHALL open the port only while it is on and only on the one address of the firewall that its settings name, and answer
nothing to who has no known key. A change that turns it on without an address SHALL be refused.

#### Scenario: Scan

- **WHEN** a stranger sends packets to the port
- **THEN** no answer leaves

#### Scenario: Another address of the firewall

- **WHEN** a device with a known key asks another address of the firewall
- **THEN** the packet is dropped

### Requirement: Private keys

The system SHALL not keep the private key of a device, and never show the one of the server.

#### Scenario: Copy of the database

- **WHEN** somebody reads the database
- **THEN** no key in it opens a connection as a device

### Requirement: Visible

The system SHALL show for each device when it was last heard, from where, and its traffic.

#### Scenario: Forgotten device

- **WHEN** a device was not heard for 90 days
- **THEN** the page marks it
