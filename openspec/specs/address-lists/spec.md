# address-lists Specification

## Purpose
Lets rules follow lists of addresses that others publish and change.

## Requirements

### Requirement: Definition from a list

The system SHALL offer a network definition whose IPv4 and IPv6 networks come from a published text file, fetched at the
chosen interval.

#### Scenario: New line

- **WHEN** the published list gains an address and the interval passes
- **THEN** the rules that use the definition match it, and no connection of others is interrupted

#### Scenario: Comments

- **WHEN** a line begins with `#` or `;`, or has a comment after the address
- **THEN** only the address counts

### Requirement: Last good list

The system SHALL keep the last good list when a new one cannot be fetched, is empty, is too large or has less than half
of its lines understood.

#### Scenario: An error page in place of the list

- **WHEN** the server answers with a web page
- **THEN** the list of before stays in use, and the console warns

#### Scenario: Start without the Internet

- **WHEN** the machine starts and the server of the list does not answer
- **THEN** the rules begin with the last good list

### Requirement: Never cuts the administrator off

The system SHALL ignore, in every list, the networks that would hold an address of the firewall, a private network or the
networks that may reach the console, and say how many it ignored.

#### Scenario: The whole Internet

- **WHEN** a list has `0.0.0.0/0` or `10.0.0.0/8`
- **THEN** that line does nothing, and the page shows it

### Requirement: Never fetched

The system SHALL treat a rule with a list that was never fetched as a rule that matches nothing.

#### Scenario: Allow from an empty list

- **WHEN** a rule allows a list that has no address yet
- **THEN** nobody is allowed by it
