# log-forwarding Specification

## Purpose
A copy of the firewall log on a log server of the network, so that it can be kept for longer, searched with the logs of other machines, and
survives the loss of the firewall.

## Requirements

### Requirement: Remote log server

The system SHALL let an administrator choose one server, its port and TLS, TCP or UDP, to which every new entry of the firewall log is sent as a syslog
message of RFC 5424. It SHALL be off until it is turned on.

#### Scenario: New entry

- **WHEN** it is on and a rule with logging decides a packet
- **THEN** the server gets one message within 5 seconds, with the time of the packet, the action, the rule, the interfaces, the addresses, the protocol and the ports

#### Scenario: Turned on

- **WHEN** it is turned on and the log has older entries
- **THEN** only the entries from then on are sent

#### Scenario: Another server

- **WHEN** the server is changed while entries wait for the one before
- **THEN** the new one gets only the entries from then on

#### Scenario: Turned off

- **WHEN** it is turned off
- **THEN** the connection is closed and nothing more is sent

#### Scenario: Auditor

- **WHEN** an auditor tries to change the server or to send a test
- **THEN** it is refused

### Requirement: Content of a message

A message SHALL have the rule by its current name and by its identifier. No text of the configuration SHALL be able to add a field or a
message.

#### Scenario: Name with quotes and a line break

- **WHEN** the name of a rule or of an object in the message has quotes, a backslash or a control character
- **THEN** the server gets one message, and the name is one value in it

#### Scenario: Rule deleted

- **WHEN** the rule was deleted before the entry was sent
- **THEN** the message has its identifier

#### Scenario: Flood

- **WHEN** the log left entries out because of its rate
- **THEN** the server gets a message with how many

### Requirement: Server that does not answer

While the server does not answer, entries SHALL wait in the firewall log, and SHALL be sent in their order when it answers again. Entries that
the limits of the log remove meanwhile are not sent.

#### Scenario: Outage with TCP or TLS

- **WHEN** the server is away for ten minutes while packets are logged, and comes back
- **THEN** it gets every entry of those minutes at least once, in order, without the administrator

#### Scenario: Restart

- **WHEN** the console process or the firewall starts again while entries wait
- **THEN** they are sent after the start

#### Scenario: Server that takes the connection and reads nothing

- **WHEN** the server accepts the connection and stops reading
- **THEN** filtering, the log on the firewall and the console go on as before, and the connection is given up and tried again

#### Scenario: Removed meanwhile

- **WHEN** the log removed the file up to which entries had been sent
- **THEN** sending goes on with the oldest entry that is left

### Requirement: Protected sending

With TLS the system SHALL send only after it verified that the certificate of the server is valid for the chosen name and comes from an authority of
Debian or, when the administrator gave one, from that one only.

#### Scenario: Wrong certificate

- **WHEN** the certificate is of another name, past its end, or of an unknown authority
- **THEN** no entry is sent, and the console says why

#### Scenario: Authority of the company

- **WHEN** the administrator pastes the certificate of the authority that signed the one of the server
- **THEN** entries are sent, and a server with a certificate of a public authority is refused

#### Scenario: In clear

- **WHEN** an administrator chooses TCP or UDP
- **THEN** the page says that anybody on the way can read and change the messages

### Requirement: Test and state

The system SHALL send a test message on request and give its result, and SHALL show whether sending works and since when entries wait.

#### Scenario: Refused test

- **WHEN** the test is sent and nothing listens at the port
- **THEN** the page shows the reason within 15 seconds

#### Scenario: Test with UDP

- **WHEN** the test is sent with UDP
- **THEN** the page says that it was sent and that only the server knows whether it arrived

#### Scenario: Failure that lasts

- **WHEN** the server does not answer for more than a minute
- **THEN** the dashboard warns, and the mail tells it when services are chosen there

### Requirement: Older configurations

A configuration or a backup made before SHALL be valid, with the remote log off.

#### Scenario: Backup of before

- **WHEN** a backup without these settings is restored
- **THEN** it is accepted, and nothing is sent
