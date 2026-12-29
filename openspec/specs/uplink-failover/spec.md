# uplink-failover Specification

## Purpose
Keeps the internal network on the Internet when one of several links fails.

## Requirements

### Requirement: Order of the uplinks

The system SHALL send the traffic to the Internet through the first uplink of the list that works, for IPv4 and IPv6
apart.

#### Scenario: The provider fails and the cable stays

- **WHEN** no monitored address answers through the first uplink for the configured time
- **THEN** new connections leave through the second one within ten seconds after that, with its address

#### Scenario: Return

- **WHEN** the first uplink answers again without a break for the configured time
- **THEN** the traffic returns to it, and not before

#### Scenario: One family

- **WHEN** only the IPv6 of the first uplink fails
- **THEN** IPv4 stays on it

### Requirement: Monitoring

The system SHALL ask one to three addresses through each uplink, and judge an uplink failed only when none answers.

#### Scenario: One address is away

- **WHEN** one of two monitored addresses stops answering
- **THEN** nothing changes

#### Scenario: Nothing answers anywhere

- **WHEN** every uplink fails
- **THEN** the first one with an active cable stays in use, and the console says that none works

### Requirement: Not a change of the configuration

The system SHALL keep a switch out of the revisions, and decide again after a start.

#### Scenario: Start on the second uplink

- **WHEN** the machine starts while the first uplink is failed
- **THEN** it begins with the first one and switches as soon as the failure is seen

#### Scenario: The agent stops

- **WHEN** the agent stops while the second uplink is in use
- **THEN** the routes stay as they are

### Requirement: Visible

The system SHALL show state, delay and loss of each uplink, and keep a list of the switches with their reason.

#### Scenario: Night

- **WHEN** the uplink failed and returned while nobody looked
- **THEN** both moments are in the list, with the address that did not answer
