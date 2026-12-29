# traffic-insight Specification

## Purpose
Shows who uses the network, with which application, where to and how much, now and over time.

## Requirements

### Requirement: Optional feature

The system SHALL offer network usage as a feature that is off by default, and SHALL work in full without ntopng.

#### Scenario: Not installed

- **WHEN** ntopng is not installed and an administrator opens the page
- **THEN** the page says so and how to install it, and nothing else of the console changes

#### Scenario: Enabled before it is installed

- **WHEN** the feature is enabled and ntopng is not installed
- **THEN** the change is applied, the feature is shown as failed with the reason, and it works once ntopng is installed

#### Scenario: Interfaces chosen

- **WHEN** an administrator enables the feature for two internal interfaces
- **THEN** only the traffic of these is measured, with the addresses that hosts have before translation

#### Scenario: No interface

- **WHEN** the feature is enabled without an interface
- **THEN** it is refused, with the message beside the field

#### Scenario: Interface with VLANs

- **WHEN** a card and a VLAN on it are both chosen and a host of the VLAN downloads a file
- **THEN** the traffic is shown on the VLAN and not on the card

#### Scenario: Disabled

- **WHEN** the feature is disabled
- **THEN** ntopng stops, what it stored itself is deleted, and the history stays until its retention ends

#### Scenario: Configuration of before

- **WHEN** a revision or a backup made before this feature existed is restored
- **THEN** it is accepted, with the feature off

### Requirement: Filtering is independent

The system SHALL keep filtering, translating and serving the VPN whatever happens to ntopng, and SHALL NOT refuse, delay
or undo a change of the configuration because of it.

#### Scenario: Stopped

- **WHEN** ntopng stops
- **THEN** traffic and the rest of the console go on, the dashboard shows the feature as failed, and it is started again

#### Scenario: Stuck

- **WHEN** ntopng runs and does not answer
- **THEN** the pages say so within 15 seconds, the rest of the console is not slower, and ntopng is restarted

#### Scenario: Memory exhausted

- **WHEN** ntopng reaches its limit of memory
- **THEN** only ntopng is ended and started again, and the dashboard says that its memory ended

#### Scenario: Change while it fails

- **WHEN** a rule is changed while ntopng fails to start
- **THEN** the change is applied as always

#### Scenario: Answer not understood

- **WHEN** another version of ntopng answers in another way
- **THEN** the page says that the answer was not understood, with the version, and shows no wrong number

### Requirement: Not exposed

The system SHALL reach ntopng only on the loopback address and SHALL NOT expose its interface or its token. ntopng SHALL
NOT contact other machines.

#### Scenario: From the network

- **WHEN** a host of any network connects to the ports of ntopng or Redis, even with a rule that allows everything
- **THEN** nothing answers

#### Scenario: Service of the package

- **WHEN** ntopng is installed, updated, or the machine starts
- **THEN** the service that comes with it does not run on a firewall that BrickGate manages

#### Scenario: Other user of the machine

- **WHEN** a process of another user of the firewall asks the running ntopng or its Redis without the token
- **THEN** it gets no data

#### Scenario: Token asked back

- **WHEN** any API route, revision, log or console backup is read
- **THEN** it does not contain the token

#### Scenario: Request not foreseen

- **WHEN** a client asks the console for another operation of ntopng
- **THEN** it is refused

### Requirement: Usage now

The system SHALL show the applications, hosts and flows with most traffic now, for each interface, with search and
filters by host, application and direction. It SHALL NOT add interfaces together.

#### Scenario: Who fills the link

- **WHEN** a host downloads a large file
- **THEN** it is first in the list within 15 seconds, with its application and the other end

#### Scenario: Known host

- **WHEN** an address belongs to a definition
- **THEN** the name of the definition is shown with the address

#### Scenario: Country of an address

- **WHEN** ntopng knows the country of an address outside
- **THEN** its flag is shown beside the host, with the name of the country in the language of the console, and the search finds the host by that name

#### Scenario: Country not known

- **WHEN** an address is of the internal network, or ntopng has no country for it
- **THEN** no flag is shown

#### Scenario: Name with markup

- **WHEN** a name seen on the network contains markup
- **THEN** it is shown as text

#### Scenario: Too many hosts

- **WHEN** ntopng has as many hosts as it can hold
- **THEN** the page says that the numbers may be incomplete

#### Scenario: Large packets

- **WHEN** the card or the kernel joins the packets of a download into larger ones
- **THEN** the host is shown with the whole volume, and what joined them works again once the feature is off

### Requirement: One host

The system SHALL show for one host its applications, its open flows, its alerts since ntopng started and its history,
and SHALL lead to the firewall log filtered by it and to a new rule with it already filled in.

#### Scenario: Log of a host

- **WHEN** a user asks for the firewall log of a host
- **THEN** the search opens with its address and has already run, and says that only rules that log appear there

#### Scenario: Rule from a flow

- **WHEN** an administrator asks for a rule from a flow whose ends and service have definitions
- **THEN** the form opens with source, service and destination, and nothing is saved until it is confirmed

#### Scenario: Definition missing

- **WHEN** an end or the service of the flow has no definition
- **THEN** its form opens first, filled in, and the form of the rule follows with it once it is saved

#### Scenario: Look recorded

- **WHEN** a user opens the page of one host, or filters flows or history by it
- **THEN** the access log has who looked, from where, at which host and when, once in ten minutes

#### Scenario: Idle host

- **WHEN** the host has no traffic now
- **THEN** its history is shown, and the page says that it is not active

### Requirement: History

The system SHALL keep totals per hour by local host and application, for 30 days by default and at most 365, and SHALL
NOT store individual flows. Of each hour and interface it SHALL keep the 200 largest hosts, with their 20 largest
applications each, and the rest as "other".

#### Scenario: Yesterday

- **WHEN** a user chooses yesterday
- **THEN** hosts and applications are listed by volume of that day in the time zone of the firewall, with a chart and
  its table

#### Scenario: Restart in the middle of an hour

- **WHEN** ntopng or the console restarts
- **THEN** no traffic is counted twice, and at most the last 5 minutes and the time of the restart are missing

#### Scenario: Host that comes back

- **WHEN** a host is idle until ntopng forgets it, and then sends again
- **THEN** its new traffic is added to what it had

#### Scenario: More hosts than are kept

- **WHEN** 250 hosts have traffic in one hour
- **THEN** 200 are listed by address, and the sum with "other" is the traffic of all of them

#### Scenario: Retention

- **WHEN** a total is older than the retention
- **THEN** it is deleted

#### Scenario: Nothing beside it

- **WHEN** the feature has been on for a day
- **THEN** ntopng has no series of hosts on the disk

#### Scenario: Disk nearly full

- **WHEN** less than 10 % of the disk is free
- **THEN** no totals are written, the page says so, and the configuration can still be changed

#### Scenario: Deleted by request

- **WHEN** an administrator deletes the history of one host
- **THEN** its totals no longer exist, also those of the hour of now, and the deletion is in the access log

#### Scenario: Auditor

- **WHEN** an auditor asks to delete the history of a host
- **THEN** it is refused
