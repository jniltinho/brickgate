# configuration-lifecycle Specification

## Purpose
Turns each change made by an administrator into a recorded revision that is applied completely or not at all, and
that undoes itself when it cuts the administrator off.

## Requirements

### Requirement: Revisions

The system SHALL record every configuration change as a numbered revision with author, time, source address and the
objects changed, including changes made from the command line.

#### Scenario: Object edited

- **WHEN** an administrator edits a network definition
- **THEN** a new revision shows who changed it, when, from where, and the old and new values

#### Scenario: Command line

- **WHEN** a change is made with the command line
- **THEN** the revision names the operating-system account

### Requirement: Complete validation

The system SHALL validate the whole resulting configuration before applying it, and SHALL refuse it with a message
tied to the object and field at fault.

#### Scenario: Invalid value

- **WHEN** a definition is saved with an invalid address
- **THEN** nothing is applied and the form shows the error on that field

#### Scenario: Conflict elsewhere

- **WHEN** an edit to a definition makes a rule that uses it invalid
- **THEN** the edit is refused and the message names the rule

### Requirement: Atomic application

The system SHALL apply a revision so that every packet is judged by the previous ruleset or by the new one, never by
a mixture, and established connections survive. While interfaces, addresses or routes change, nothing SHALL be
forwarded until the result is verified.

#### Scenario: Rules replaced under load

- **WHEN** the ruleset is replaced while blocked traffic is being sent continuously
- **THEN** no blocked packet passes

#### Scenario: Interface moved to another VLAN

- **WHEN** an interface changes its VLAN while blocked traffic is sent on both networks
- **THEN** none of it passes or reaches the firewall, during the change or after it

#### Scenario: Established connection

- **WHEN** a rule unrelated to an open connection is changed
- **THEN** the connection continues

### Requirement: Failure to apply

The system SHALL return to the last good configuration when any part of a revision cannot be applied, and SHALL
report the cause.

#### Scenario: Service refuses the configuration

- **WHEN** one of the managed services does not accept its new configuration
- **THEN** filter, interfaces and services are all as before, and the administrator sees which part failed

### Requirement: Confirmation of risky changes

The system SHALL undo a change that alters, directly or through an object it uses, the interfaces, routes, console
or shell access, anti-spoofing or VPN server and profiles, unless an administrator confirms it within 60 seconds
over a network connection opened after the change.

#### Scenario: Through a group

- **WHEN** a network is removed from a group used in the allowed networks of the console
- **THEN** the change waits for confirmation

#### Scenario: Change made from the VPN

- **WHEN** an administrator connected through the VPN enables a rule that drops the VPN port
- **THEN** the change waits for confirmation

#### Scenario: Old connection

- **WHEN** the confirmation arrives over a connection opened before the change
- **THEN** it is refused and the browser has to connect again

#### Scenario: Connections of an undone change

- **WHEN** a host opened a connection that only the undone change allowed
- **THEN** the connection stops working when the change is undone

#### Scenario: Confirmed

- **WHEN** the administrator still reaches the console and confirms
- **THEN** the revision becomes final

#### Scenario: Not confirmed

- **WHEN** no confirmation arrives in time
- **THEN** the previous configuration returns and the revision is marked as undone

#### Scenario: Web process stops

- **WHEN** the web process dies while a change waits for confirmation
- **THEN** the change is still undone when the time ends

#### Scenario: Reboot while waiting

- **WHEN** the machine restarts before the confirmation
- **THEN** it starts with the last confirmed interfaces, routes, VPN and ruleset, all from the same revision

### Requirement: One risky change at a time

The system SHALL refuse other configuration changes while a change waits for confirmation.

#### Scenario: Second change

- **WHEN** another administrator saves a change during that time
- **THEN** it is refused with the author and the remaining time of the pending one

### Requirement: Concurrent editing

The system SHALL refuse a change based on an object that was modified since it was read.

#### Scenario: Two administrators

- **WHEN** two administrators open the same rule and both save
- **THEN** the second save is refused and shows that the rule changed

### Requirement: Undo

The system SHALL let an administrator return to an earlier revision, which creates a new revision with the old
content.

#### Scenario: Return to an earlier revision

- **WHEN** an administrator chooses an earlier revision
- **THEN** the differences are shown before applying, and history is kept

#### Scenario: Users not affected

- **WHEN** an earlier revision is restored
- **THEN** users, passwords and roles stay as they are

### Requirement: Start-up

The system SHALL restore every file of the last confirmed configuration and load its ruleset before any network
interface comes up, and SHALL NOT forward packets before that.

#### Scenario: Normal boot

- **WHEN** the firewall restarts
- **THEN** the last confirmed configuration is active without the web process

#### Scenario: Unusable ruleset

- **WHEN** the stored ruleset cannot be loaded
- **THEN** nothing is forwarded, and only console and shell from their allowed networks are accepted

### Requirement: Database

The system SHALL keep its data in SQLite by default and in MariaDB when configured, with the same behaviour in both.

#### Scenario: MariaDB chosen

- **WHEN** the process settings name a MariaDB database
- **THEN** the tables are created there and every function works as with SQLite

#### Scenario: Database out of reach

- **WHEN** the database stops answering
- **THEN** filtering, routing, VPN and confirmation timers continue, changes are refused with that reason, and the
  console recovers when it returns

#### Scenario: Full disk

- **WHEN** the disk of the firewall is full
- **THEN** filtering goes on, a signed-in user still sees the configuration, every change is refused with the reason, and
  changes are accepted again when there is space, without anyone starting a service

#### Scenario: Change of database

- **WHEN** an administrator moves from one database to the other
- **THEN** a backup taken with the first is restored with the second

### Requirement: Independence from the processes

The system SHALL keep filtering, translating and routing when its own processes stop.

#### Scenario: Last configuration damaged

- **WHEN** the machine starts and the file of the last configuration cannot be read
- **THEN** nothing passes until the console sends its copy to the agent, which it does by itself

#### Scenario: Processes stopped

- **WHEN** the web server and the agent are both stopped
- **THEN** traffic is treated exactly as before

### Requirement: Separation of privileges

The system SHALL run the web process without administrative rights over the machine, and the privileged process
SHALL accept only complete typed configurations and a fixed set of operations.

#### Scenario: Unknown operation

- **WHEN** the web process asks the privileged one for something outside the fixed set
- **THEN** the request is refused and recorded

#### Scenario: Late account list

- **WHEN** an older list of accounts arrives after a newer one
- **THEN** it is refused and a disabled account stays disabled

#### Scenario: Invalid configuration sent directly

- **WHEN** an invalid configuration is sent to the privileged process without passing through the web process
- **THEN** it is refused by that process's own validation
