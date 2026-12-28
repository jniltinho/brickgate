## Purpose

Shows who uses the network, with which application, where to and how much, now and over time.

## ADDED Requirements

### Requirement: Optional feature

The system SHALL offer network usage as a feature that is off by default, and SHALL work in full without ntopng.

#### Scenario: Not installed

- **WHEN** ntopng is not installed and an administrator opens the page
- **THEN** the page says so and how to install it, and nothing else of the console changes

#### Scenario: Interfaces chosen

- **WHEN** an administrator enables the feature for two internal interfaces
- **THEN** only the traffic of these is measured, with the addresses that hosts have before translation

#### Scenario: Disabled

- **WHEN** the feature is disabled
- **THEN** ntopng stops

### Requirement: Filtering is independent

The system SHALL keep filtering, translating and serving the VPN whatever happens to ntopng.

#### Scenario: Stopped or stuck

- **WHEN** ntopng stops or does not answer
- **THEN** traffic and the rest of the console go on, and the dashboard shows the feature as failed

#### Scenario: Memory exhausted

- **WHEN** ntopng reaches its limit of memory
- **THEN** only ntopng is ended and started again

### Requirement: Not exposed

The system SHALL reach ntopng on the loopback address only, and SHALL NOT expose its interface or its token.

#### Scenario: From the network

- **WHEN** a host of any network connects to the ports of ntopng or Redis, even with a rule that allows everything
- **THEN** nothing answers

#### Scenario: Token asked back

- **WHEN** any API route, revision, log or console backup is read
- **THEN** it does not contain the token

#### Scenario: Request not foreseen

- **WHEN** a client asks the console for another operation of ntopng
- **THEN** it is refused

### Requirement: Usage now

The system SHALL show the applications, hosts and flows with most traffic now, for each interface, with search and
filters by host, application and direction.

#### Scenario: Who fills the link

- **WHEN** a host downloads a large file
- **THEN** it is first in the list within 15 seconds, with its application and the other end

#### Scenario: Known host

- **WHEN** an address belongs to a definition
- **THEN** the name of the definition is shown with the address

#### Scenario: Name with markup

- **WHEN** a name seen on the network contains markup
- **THEN** it is shown as text

### Requirement: One host

The system SHALL show for one host its applications, its open flows, its alerts and its history, and SHALL lead to the
firewall log filtered by it and to a new rule with it already filled in.

#### Scenario: Rule from a flow

- **WHEN** an administrator asks for a rule from a flow
- **THEN** the form opens with source, service and destination, and nothing is saved until it is confirmed

#### Scenario: Look recorded

- **WHEN** a user opens the page of one host
- **THEN** the audit log has who looked, at which host and when

### Requirement: History

The system SHALL keep totals per hour by host and application, for 30 days by default and at most 365, and SHALL NOT
store individual flows.

#### Scenario: Yesterday

- **WHEN** a user chooses yesterday
- **THEN** hosts and applications are listed by volume of that day, with a chart and its table

#### Scenario: Restart in the middle of an hour

- **WHEN** ntopng or the console restarts
- **THEN** no traffic is counted twice

#### Scenario: Retention

- **WHEN** a total is older than the retention
- **THEN** it is deleted

#### Scenario: Deleted by request

- **WHEN** an administrator deletes the history of one host
- **THEN** its totals no longer exist and the deletion is in the audit log
