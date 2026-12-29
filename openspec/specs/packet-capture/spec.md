# packet-capture Specification

## Purpose
Shows an administrator which packets an interface sees, for diagnosis, without giving a shell to the console.

## Requirements

### Requirement: Capture from the console

The system SHALL let an administrator capture the packets of one interface, filtered by addresses, protocol and port,
see their headers while it runs, stop it, and download it in the format of Wireshark.

#### Scenario: Client without an answer

- **WHEN** an administrator captures on the LAN with a client's address and port 443, and the client connects
- **THEN** its packets appear within two seconds, and only those

#### Scenario: From the log

- **WHEN** an administrator chooses to capture from a line of the firewall log
- **THEN** the page opens with the interface, the addresses, the protocol and the port of that line

### Requirement: Limits

The system SHALL end a capture at its limit of time or size, run one at a time, and delete it after 24 hours.

#### Scenario: Forgotten capture

- **WHEN** nobody stops a capture
- **THEN** it ends by itself, and the page says which limit it reached

#### Scenario: Both processes killed

- **WHEN** the agent is killed during a capture
- **THEN** no tcpdump stays running, and filtering goes on

### Requirement: Access

The system SHALL allow captures to administrators only, and record who captured what and who downloaded it.

#### Scenario: Auditor

- **WHEN** an auditor asks for a capture or for its file
- **THEN** it is refused

#### Scenario: Filter with a command

- **WHEN** a request has text instead of an address, a protocol or a port
- **THEN** it is refused before any program starts

### Requirement: Privileges

The system SHALL not decode packets as root, and SHALL not run a program from the web process.

#### Scenario: Running capture

- **WHEN** a capture runs
- **THEN** tcpdump belongs to a user without privileges

### Requirement: Terminal

The system SHALL have a command that opens a capture in termshark when it is installed.

#### Scenario: termshark missing

- **WHEN** `brickgate capture` runs without termshark
- **THEN** it says how to install it, and changes nothing
