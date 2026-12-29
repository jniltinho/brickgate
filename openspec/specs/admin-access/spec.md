# admin-access Specification

## Purpose
Controls who can administer the firewall, with which rights, and from which networks the console and the shell can
be reached.

## Requirements

### Requirement: Sign-in

The system SHALL require a user name and password for every page and API route that shows or changes data, and SHALL
give the same answer for an unknown user, a wrong password and a disabled user.

#### Scenario: Valid credentials

- **WHEN** an enabled user signs in with the right password
- **THEN** a session starts and the console opens on the dashboard

#### Scenario: Invalid credentials

- **WHEN** the user is unknown, disabled or the password is wrong
- **THEN** access is refused with one identical message, and the attempt is recorded with the user name and address

#### Scenario: No session

- **WHEN** an API route other than sign-in is called without a session
- **THEN** the answer is 401 and carries no data

### Requirement: Sign-in throttling

The system SHALL slow down repeated failed sign-ins per account and per source address, without permanently locking
an account.

#### Scenario: Repeated failures

- **WHEN** an address fails five times within ten minutes for the same account
- **THEN** further attempts from that address for that account are refused for ten minutes, even with the right
  password

#### Scenario: Other address

- **WHEN** the same account signs in with the right password from another address during that time
- **THEN** access is granted

### Requirement: Sessions

The system SHALL end a session on sign-out, after a configurable idle time (30 minutes by default), and when the
user is disabled, deleted or has the password or role changed.

#### Scenario: Idle session

- **WHEN** a session has no user activity for the configured time
- **THEN** the next request is refused and the console returns to sign-in; automatic refreshes do not count as
  activity

#### Scenario: User disabled

- **WHEN** an administrator disables a user who is signed in
- **THEN** that user's next request is refused

### Requirement: Forged requests

The system SHALL refuse a state-changing request that does not come from the console's own origin.

#### Scenario: Foreign origin

- **WHEN** a page of another site makes the browser of a signed-in administrator send a change
- **THEN** the change is refused and nothing is modified

### Requirement: Roles

The system SHALL have two roles: administrator, who can do everything, and auditor, who can see configuration, logs
and changelog but change nothing. The rule SHALL be enforced by the server.

#### Scenario: Auditor tries to change

- **WHEN** an auditor calls a route that changes something
- **THEN** the answer is 403 and the attempt is recorded

#### Scenario: Auditor and backups

- **WHEN** an auditor asks for a backup download
- **THEN** the request is refused

### Requirement: Last administrator

The system SHALL refuse to delete, disable or demote the last enabled administrator.

#### Scenario: Last administrator

- **WHEN** an administrator tries to delete the only enabled administrator
- **THEN** the operation is refused with the reason

### Requirement: Allowed networks of the console

The system SHALL accept console connections only from the configured networks, both in the packet filter and in the
web server.

#### Scenario: Outside address

- **WHEN** a host outside the allowed networks opens the console port
- **THEN** the connection is dropped and logged

#### Scenario: Change that excludes oneself

- **WHEN** an administrator saves allowed networks that do not include the address being used
- **THEN** the console warns before saving, and the change waits for confirmation

#### Scenario: Name as allowed network

- **WHEN** an administrator adds a DNS definition to the allowed networks
- **THEN** it is refused, because a change of the name would change who has access

#### Scenario: Any as allowed network

- **WHEN** an administrator chooses Any
- **THEN** the change is refused unless a separate acknowledgement of the exposure is given

### Requirement: Shell access

The system SHALL allow SSH to the firewall only from configured networks, and SHALL allow closing it completely.

#### Scenario: Shell closed

- **WHEN** the list of networks for the shell is empty
- **THEN** new SSH connections to the firewall are dropped from every network

### Requirement: Encrypted console

The system SHALL serve the console only over HTTPS, with a self-signed certificate made on the first start, one named
in the process settings, or one uploaded by an administrator.

#### Scenario: First start

- **WHEN** the console starts without a certificate
- **THEN** it makes a self-signed one, with a key only its account reads, and later starts keep it

#### Scenario: Certificate of the settings does not load

- **WHEN** the settings name a certificate that is missing or whose key does not match
- **THEN** the console does not start and says why, instead of using a self-signed one

#### Scenario: Certificate uploaded

- **WHEN** an administrator uploads a certificate and its key
- **THEN** the pair is checked and used after confirmation

#### Scenario: Key does not match

- **WHEN** the key does not belong to the certificate
- **THEN** the upload is refused and the current certificate stays

#### Scenario: Key is never returned

- **WHEN** the certificate settings are read through the API
- **THEN** the answer has the subject, names and expiry, not the private key
