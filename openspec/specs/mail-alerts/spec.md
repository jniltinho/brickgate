# mail-alerts Specification

## Purpose
Tells who administers the firewall, by mail, what the dashboard warns about.

## Requirements

### Requirement: Events

The system SHALL send a message when a chosen event begins and when it is over: a feature that failed, an uplink or cable
lost, little space on the disk, a certificate that ends within 14 days, a restart of the machine, a change of the
configuration that was undone by itself, and many refused sign-ins.

#### Scenario: A warning that lasts

- **WHEN** the disk stays full for a day
- **THEN** one message says that it began, and one that it is over

#### Scenario: A warning that comes and goes

- **WHEN** a tunnel fails and returns twenty times in an hour
- **THEN** at most four messages are sent about it, and they say how many times

### Requirement: Delivery

The system SHALL keep messages that could not be delivered, try again for a day, and show the last problem.

#### Scenario: Link lost

- **WHEN** the only link to the Internet fails and returns after an hour
- **THEN** the message about the failure arrives after the return, with the time of the failure

### Requirement: Protected connection

The system SHALL send only over TLS with a verified certificate, unless the administrator accepts a server without it, and
then without a password.

#### Scenario: Server without TLS and with a password

- **WHEN** a password is set and the server offers no TLS
- **THEN** nothing is sent, and the page says why

### Requirement: Password

The system SHALL never give the password of the mail account back, nor write it in a log or in the changelog.

#### Scenario: Read the settings

- **WHEN** any role reads the settings
- **THEN** the answer says only whether there is a password
