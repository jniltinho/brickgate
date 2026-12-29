# metrics Specification

## Purpose
The state of the firewall for a monitoring system that asks for it, such as Prometheus, beside the other machines that it watches.

## Requirements

### Requirement: Metrics in the format of Prometheus

The system SHALL answer `GET /api/metrics` in the text format of Prometheus, with the state of the machine, of its interfaces, of the
packet filter, of the parts of the firewall that are on, of tunnels, uplinks and VPN clients, and the number of warnings.

#### Scenario: Read by Prometheus

- **WHEN** Prometheus reads the route with a valid token
- **THEN** it accepts every line of the answer, and the firewall is shown as up

#### Scenario: Name with special characters

- **WHEN** a tunnel has a name with quotes, a backslash and accents
- **THEN** the answer is still valid, and the label has that name

#### Scenario: Part that is off

- **WHEN** the VPN server is off
- **THEN** the answer has no line of its state, so that an alarm on what failed does not fire

#### Scenario: Part that failed

- **WHEN** a tunnel that is on is down, or has only some of its networks up
- **THEN** its line says 0

### Requirement: Counters that lose nothing

Traffic and packets SHALL be counters that only grow until the agent or the machine starts again, whatever the time between two reads.

#### Scenario: Change of a rule

- **WHEN** the ruleset is loaded again between two reads
- **THEN** the packets of the second read are not less than those of the first

#### Scenario: Midnight

- **WHEN** a day ends between two reads
- **THEN** the packets go on, although those of the dashboard begin again

### Requirement: Age of the measure

The answer SHALL have the time of its measure, and SHALL NOT make the system measure again.

#### Scenario: Many reads

- **WHEN** the route is read 100 times between two measures
- **THEN** the agent is not asked once more than without them, and all the answers are equal

#### Scenario: Just started

- **WHEN** the route is read before the first measure
- **THEN** the answer is 503 and not zeros

### Requirement: Agent that does not answer

When the agent does not answer, the system SHALL say so and leave out what only the agent knows.

#### Scenario: Agent stopped

- **WHEN** the agent is stopped and a new measure was made
- **THEN** the answer says that the agent is down, has the machine and the disk, and has no line of interfaces, packets or tunnels

### Requirement: Who may read the metrics

The route SHALL be read only by who may read the configuration, with a session or a token.

#### Scenario: Without a token

- **WHEN** a program asks without a token
- **THEN** the answer is 401 and has nothing of the firewall

#### Scenario: Another address

- **WHEN** a token limited to the address of Prometheus is used from another one
- **THEN** it is refused as a wrong token

#### Scenario: Nothing private

- **WHEN** the metrics are read while people are connected by VPN and their traffic is logged
- **THEN** the answer has their number, and no name of a person, address of a client, or destination
