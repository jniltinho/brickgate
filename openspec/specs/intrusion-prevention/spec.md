# intrusion-prevention Specification

## Purpose
Recognises attacks in the traffic that the firewall forwards, warns about them and drops them when told to, without
becoming itself a reason for the network to stop or the filter to open.

## Requirements

### Requirement: Optional protection

The system SHALL offer intrusion prevention, off by default, for the networks that the administrator chooses. Without the
engine installed, or with the feature off, the firewall SHALL behave as without it.

#### Scenario: Not installed

- **WHEN** the engine is not installed
- **THEN** the page says so and how to install it, and every other feature works

#### Scenario: No network chosen

- **WHEN** the administrator turns it on without a network to protect
- **THEN** the change is refused, with the reason beside the field

#### Scenario: Turned off

- **WHEN** the administrator turns it off
- **THEN** no traffic passes through the engine any more, and new packets of open connections are forwarded

### Requirement: Only takes away

The system SHALL inspect only traffic that the firewall rules allowed, in both directions, and SHALL never let pass what
they block.

#### Scenario: Blocked by a rule

- **WHEN** a firewall rule blocks a connection
- **THEN** it stays blocked with the protection on, off or failing

#### Scenario: Published server

- **WHEN** an attack that a rule in use recognises arrives through a port forwarding to a protected server, by IPv4 or IPv6
- **THEN** it is recognised, and the event has the address of the server inside

#### Scenario: Console

- **WHEN** the protection is on, in any state and with any choice
- **THEN** the console and the remote access of the firewall itself answer as before

### Requirement: Warn or block

The system SHALL let the administrator set each group of attack patterns to off, only warn or block, and single rules by
their number. Every group SHALL begin as only warn.

#### Scenario: Only warn

- **WHEN** traffic matches a rule of a group that only warns
- **THEN** it passes, and there is an event that says so

#### Scenario: Block

- **WHEN** traffic matches a rule of a group that blocks
- **THEN** neither the packet nor the rest of its connection arrives while this engine runs, and the event says that it was blocked

#### Scenario: Changed rule

- **WHEN** a rule was changed to off and its group blocks
- **THEN** traffic that matches only this rule passes without an event

#### Scenario: Group off

- **WHEN** a rule was changed to block and its group is off
- **THEN** the rule does nothing, and the page says it beside the rule

### Requirement: Block after a quiet time

The system SHALL let the administrator choose that a group that only warns begins to block by itself after 7 to 90 days
without an alarm. This SHALL be off at first. Only time in which the traffic was inspected SHALL count. The page SHALL show
how long each group was quiet.

#### Scenario: Quiet for long enough

- **WHEN** a group that only warns had no alarm for the chosen days
- **THEN** it blocks, the changelog says that the system changed it, and the dashboard tells it for a week

#### Scenario: An alarm

- **WHEN** a group that only warns has an alarm, events were lost, or the networks or the source of the rules change
- **THEN** its count begins again

#### Scenario: Not inspected

- **WHEN** the engine did not run for some hours
- **THEN** those hours do not count

#### Scenario: No way back by itself

- **WHEN** a group that began to block by itself has an alarm
- **THEN** it goes on blocking until the administrator changes it

#### Scenario: Off

- **WHEN** a group is off
- **THEN** it stays off, however quiet it is

### Requirement: Failure of the engine

The system SHALL let the administrator choose whether traffic of the protected networks passes or stops while the engine
does not work. It SHALL pass by default. The system SHALL notice an engine that does not answer and start it again.

#### Scenario: It ends

- **WHEN** the engine ends under *Let pass*
- **THEN** packets that arrive one second later are forwarded, and the console warns; those that the engine held may be lost

#### Scenario: It hangs

- **WHEN** the engine stays alive and gives no answer, under *Let pass*, and the agent of the firewall runs
- **THEN** packets that arrive 10 seconds later are forwarded, without the administrator

#### Scenario: Block while it does not work

- **WHEN** the engine ends under *Block*
- **THEN** traffic of the protected networks stops until it works again, and other traffic goes on

#### Scenario: Turning block on

- **WHEN** the administrator turns the protection on with *Block* and does not confirm in time
- **THEN** the change is undone

#### Scenario: One part hangs

- **WHEN** only one of the workers of the engine stops answering
- **THEN** it is noticed and corrected like the whole engine

#### Scenario: It fails again and again

- **WHEN** the engine fails three times in ten minutes under *Let pass*
- **THEN** traffic passes without it, and the console warns until an administrator tries again

#### Scenario: Start of the machine

- **WHEN** the machine starts under *Block*
- **THEN** no traffic of the protected networks is forwarded before the engine is ready

#### Scenario: Too much traffic

- **WHEN** more arrives than the engine can read
- **THEN** the page says when that happened, and that packets were lost

### Requirement: Rules kept up to date

The system SHALL fetch the rules of the chosen source every day, by default the community rules, and use a new set only after an engine that runs with it was seen to work. It SHALL
keep the last good set, also after a restart. It SHALL never run a program that comes with the rules.

#### Scenario: Damaged set

- **WHEN** what was fetched is not a set of rules, or the engine does not read it
- **THEN** the set of before stays in use, and the page shows the problem and the age of the set

#### Scenario: Much smaller set

- **WHEN** a new set of the same source has less than half of the rules of before
- **THEN** it waits for the agreement of an administrator

#### Scenario: Compiled rule

- **WHEN** a set has compiled rules, scripts, a reference to another file, or something that is not understood
- **THEN** these are left out and counted on the page, also when they come from a console process that was taken over

#### Scenario: New set under traffic

- **WHEN** a new set comes into use
- **THEN** open connections are still forwarded, and traffic is inspected without a pause

#### Scenario: New engine that does not work

- **WHEN** an update brings an engine that does not start
- **THEN** the one that runs goes on, and the page says so and how to go back

#### Scenario: Start without the Internet

- **WHEN** the machine starts and snort.org does not answer
- **THEN** the protection works with the last good set

### Requirement: Rules of an account

Where the source *My account* is offered, the system SHALL let the administrator choose the rules of their own account at snort.org, registered or paid, in the
place of the community rules, with the code of that account. It SHALL never show the code again, nor write it in a log, the
changelog, an error or an answer. It SHALL NOT pass these rules on to anybody.

#### Scenario: Chosen

- **WHEN** the administrator chooses the account, types its code and says that they accepted the licence
- **THEN** the rules of the account are fetched, checked like any other, and take the place of the community rules

#### Scenario: Without a code

- **WHEN** the account is chosen and there is no code, or the licence was not accepted
- **THEN** the change is refused, with the reason beside the field

#### Scenario: Code refused

- **WHEN** snort.org refuses the code or the download fails
- **THEN** the page says it without the code, and the set of before stays in use

#### Scenario: Read back

- **WHEN** anybody reads the settings, the changelog or a revision, in the console or through the API
- **THEN** they learn only that a code is set

#### Scenario: Back to community

- **WHEN** the administrator goes back to the community rules
- **THEN** these take the place of the others only after they were seen to work, and the code can be removed

### Requirement: Exceptions

The system SHALL let the administrator leave traffic out of the protection by source, service and destination, all of them
together.

#### Scenario: Backup server

- **WHEN** an exception has a source, a service and a destination
- **THEN** only connections opened from that source to that service of that destination are not inspected, in both directions

#### Scenario: Behind a port forwarding

- **WHEN** the destination of an exception is a server that is published by a port forwarding
- **THEN** its real address is what counts

#### Scenario: From an event

- **WHEN** the administrator chooses a new exception on an event
- **THEN** the form opens filled in, and nothing changes until it is saved

### Requirement: Events

The system SHALL show what was recognised: when, which rule and group, both ends, and whether it was blocked, only warned about, or should have been blocked and was not. It SHALL limit
how much it keeps and say what it left out. It SHALL NOT keep the content of the traffic.

#### Scenario: Flood

- **WHEN** one machine causes thousands of equal events in a minute
- **THEN** they are one line with their number, and the console stays usable

#### Scenario: Nobody reads

- **WHEN** the console and its agent are stopped while attacks arrive
- **THEN** traffic goes on, and the page says how many events were thrown away

#### Scenario: Text with markup

- **WHEN** a text of an event contains markup
- **THEN** it is shown as text

#### Scenario: Auditor

- **WHEN** an auditor opens the pages
- **THEN** they see settings and events, and can change nothing

### Requirement: Limits said

The system SHALL say on the page what the protection does not see, how old the rules and the engine are, how many rules are in
use, and how many were left out.

#### Scenario: What is not seen

- **WHEN** an administrator opens the page
- **THEN** it says that the content of TLS is not seen, and that an attack cut in pieces in an unknown protocol passes

#### Scenario: Old rules

- **WHEN** no new set was fetched for 7 days
- **THEN** the page and the dashboard warn
