# packaging Specification

## Purpose
Delivers the firewall as an installable package with a safe first setup, a command line for local recovery and an
environment to test it.

## Requirements

### Requirement: Package

The system SHALL be delivered as one Debian 13 amd64 package with the binary, service units and the dependencies
declared. Installing it SHALL NOT change the network or filter anything before setup.

#### Scenario: Installed only

- **WHEN** the package is installed on a remote server
- **THEN** network, SSH and services work as before until setup runs

### Requirement: First setup

The system SHALL be set up by a command on the machine that asks for the internal interface, addresses, console and
shell networks and the administrator's password, and shows the result before applying it.

#### Scenario: Setup over SSH

- **WHEN** setup is run over SSH and the connection is lost
- **THEN** the previous network returns after 60 seconds without confirmation

#### Scenario: No default password

- **WHEN** setup ends
- **THEN** the only account is the one just created, with the chosen password

#### Scenario: Web before setup

- **WHEN** setup has not been run
- **THEN** the console does not listen on the network

### Requirement: Unattended setup

The system SHALL accept setup answers from a file, with the password from standard input.

#### Scenario: Lab

- **WHEN** the lab runs setup from a file
- **THEN** it ends without questions and the password is in no argument or log

### Requirement: Command line

The system SHALL offer local commands for status, confirming, undoing, backup and restore, users and resetting
console access.

#### Scenario: Locked out

- **WHEN** an administrator resets console access on the local console
- **THEN** the console answers from the network given in the command

#### Scenario: Forgotten password

- **WHEN** an administrator changes a user's password on the local console
- **THEN** the new password works and the user's sessions end

#### Scenario: Not root

- **WHEN** an ordinary user runs a command that changes something
- **THEN** it is refused

### Requirement: Upgrade and removal

The system SHALL keep configuration and filtering during an upgrade, take a backup before changing its data format,
and give the network back on removal.

#### Scenario: Upgrade

- **WHEN** a newer package is installed
- **THEN** traffic keeps being filtered during the upgrade

#### Scenario: Removal

- **WHEN** the package is removed
- **THEN** the network configuration saved at setup returns, packet forwarding is off, and the administrator is told
  that the machine is no longer filtering

### Requirement: Lab

The project SHALL include a virtual lab with the firewall, an internal client and an external host, created with one
command.

#### Scenario: Lab from nothing

- **WHEN** a developer runs the lab command
- **THEN** the internal client reaches the external host through the firewall, and the external host does not reach
  the client
