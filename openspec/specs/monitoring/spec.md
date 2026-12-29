# monitoring Specification

## Purpose
Shows the state of the firewall and what it does with traffic, so that a problem or a wrong rule can be found
quickly.

## Requirements

### Requirement: Dashboard

The system SHALL show, in one page, host name, version, uptime, CPU, memory and disk use, the interfaces with state
and current traffic, the state of each feature and the packets blocked today.

#### Scenario: Live values

- **WHEN** the dashboard stays open
- **THEN** values are updated at least every five seconds

#### Scenario: Service down

- **WHEN** a managed service that should be running has stopped
- **THEN** the dashboard shows it as failed, not as active

### Requirement: Charts

The system SHALL draw charts of traffic per interface, CPU, memory, allowed and blocked packets and connected VPN
clients, for the last hour, day and week.

#### Scenario: Period changed

- **WHEN** an administrator chooses the last week
- **THEN** the charts show that period, and a gap where the firewall was off

#### Scenario: Restart

- **WHEN** the web process restarts
- **THEN** the history of the charts is kept

#### Scenario: Without colour or sight

- **WHEN** a user cannot tell the colours apart or uses a screen reader
- **THEN** series are named and the same values are available as a table

### Requirement: Warnings

The system SHALL show on the dashboard what needs attention: agent out of reach, failed service, unresolved names in
enabled rules, little disk space, database out of reach, certificate about to expire.

#### Scenario: Agent stopped

- **WHEN** the privileged process is not running
- **THEN** the dashboard says so, and changes are refused with that reason

### Requirement: Firewall log

The system SHALL record for each logged packet the time, action, rule, interfaces, addresses, protocol and ports.

#### Scenario: Rule with logging

- **WHEN** a rule with logging matches a new connection
- **THEN** one entry names the rule by its current name or position

#### Scenario: Rule deleted

- **WHEN** the rule of an old entry was deleted
- **THEN** the entry still appears with the rule's identifier

### Requirement: Live log

The system SHALL show new log entries as they happen, coloured by action, with pause and a text filter in which a
leading dash excludes.

#### Scenario: Filter

- **WHEN** an administrator types "-443"
- **THEN** entries that contain 443 are hidden

#### Scenario: From entry to rule

- **WHEN** an administrator chooses an entry
- **THEN** the rule that decided it opens

### Requirement: Log search

The system SHALL search stored entries by period, address, port, action and rule.

#### Scenario: Search

- **WHEN** an administrator searches one address in the last day
- **THEN** matching entries are listed, newest first, in pages

### Requirement: Log limits

The system SHALL limit the rate and the space of the log, by age (30 days by default) and size, and SHALL show when
entries were suppressed.

#### Scenario: Flood

- **WHEN** an attack produces far more blocked packets than the limit
- **THEN** filtering and the console keep working, and the log says entries were suppressed

#### Scenario: Size reached

- **WHEN** the log reaches its size limit
- **THEN** the oldest days are removed first
