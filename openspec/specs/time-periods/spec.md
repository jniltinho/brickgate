# time-periods Specification

## Purpose
Lets an administrator say when a rule of the firewall holds, by definitions that several rules share.

## Requirements

### Requirement: Recurring period

The system SHALL let an administrator define a period by one or more weekdays, a start time and an end time, with a
precision of one minute. The end is not part of the period. An end that is not after the start is on the next day, and
the period belongs to the weekday on which it starts.

#### Scenario: Working hours

- **WHEN** a period is Monday to Friday from 08:00 to 18:00
- **THEN** it holds on Friday at 17:59, and neither on Friday at 18:00 nor on Saturday at 10:00

#### Scenario: Over midnight

- **WHEN** a period is Friday from 22:00 to 06:00
- **THEN** it holds on Saturday at 05:59, and not on Friday at 05:00

#### Scenario: Whole day

- **WHEN** a period is Saturday and Sunday from 00:00 to 00:00
- **THEN** it holds from the first to the last second of both days, without a gap between them

#### Scenario: No weekday

- **WHEN** a period has no weekday
- **THEN** it is refused, with the message beside the field

### Requirement: Single period

The system SHALL let an administrator define a period that happens once, from a date and time to a later one.

#### Scenario: Maintenance

- **WHEN** a period is from the 10th at 22:00 to the 11th at 02:00
- **THEN** it holds between these instants, and never again

#### Scenario: End before the start

- **WHEN** the end is not after the start
- **THEN** the period is refused, with the message beside the field

### Requirement: Local time

The system SHALL read periods in the time zone of the firewall, including summer time, and SHALL show that zone beside
the times. A period starts and ends at the time that a clock on the wall shows.

#### Scenario: Summer time begins

- **WHEN** the clocks go forward on Sunday and a period is every day from 08:00 to 18:00
- **THEN** it holds from 08:00 of the new time on that Sunday, without a change by the administrator

#### Scenario: Other time zone

- **WHEN** the administrator changes the time zone of the firewall
- **THEN** the periods hold by the new one as soon as the change is applied

#### Scenario: Hour that does not exist

- **WHEN** a period starts at 02:30 and the clocks go from 02:00 to 03:00
- **THEN** the period of that day is not lost, and the rules are applied without an error

### Requirement: Rules with a period

The system SHALL let a rule of the firewall name one period, or none. Outside its period a rule SHALL match nothing, and
the rules after it decide, as if it were off.

#### Scenario: Allowed in working hours

- **WHEN** an allow rule has the period of working hours, and no other rule allows its traffic
- **THEN** a new connection passes within the period and is refused outside it

#### Scenario: Blocked in a period

- **WHEN** a drop rule with a period stands before an allow rule for the same traffic
- **THEN** the traffic is dropped within the period and allowed outside it

#### Scenario: Rule turned off

- **WHEN** a rule is off and its period holds
- **THEN** the rule matches nothing

#### Scenario: Open connection at the end

- **WHEN** the period of an allow rule ends while a connection that it let in is open
- **THEN** that connection goes on and new ones are refused, and the form says so

### Requirement: On time without help

The system SHALL start and end periods within two seconds, without a person and without a new revision, and SHALL do so
for at least seven days while its own processes are stopped.

#### Scenario: Processes stopped

- **WHEN** the services of BrickGate stop during a period and it ends the next day
- **THEN** the rule stops matching at that time

#### Scenario: Months of operation

- **WHEN** the configuration does not change for months
- **THEN** recurring periods keep holding, and the changelog has no entry about them

### Requirement: Definitions in use

The system SHALL treat periods as the other definitions: listed, searched, cloned, with the details of who uses them,
and refused for deletion while a rule uses them.

#### Scenario: Deleted in use

- **WHEN** the administrator deletes a period that a rule uses
- **THEN** it is refused and the rule is named

#### Scenario: Created from the rule

- **WHEN** the period does not exist yet while a rule is edited
- **THEN** it can be created from the form of the rule, and what was typed there stays

### Requirement: State in the console

The system SHALL show in the list of rules the period of each one and whether it holds now, by the clock of the firewall
and not by that of the browser, and not by colour alone.

#### Scenario: Browser in another time zone

- **WHEN** the browser is in another time zone, or its clock is wrong
- **THEN** the state shown is the one that the firewall applies

### Requirement: Warnings

The system SHALL warn when an enabled rule names a single period that is over, and when an enabled rule names a period
while the clock of the firewall is not synchronised.

#### Scenario: Period over

- **WHEN** the single period of an enabled rule has ended
- **THEN** the rule has a warning that it will not match again

#### Scenario: Clock not synchronised

- **WHEN** no time server answers and a rule has a period
- **THEN** the dashboard says that periods may start and end at the wrong time
