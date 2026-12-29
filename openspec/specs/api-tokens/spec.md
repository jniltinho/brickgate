# api-tokens Specification

## Purpose
Access of programs to the API of the console, with secrets of their own that can be limited and taken away.

## Requirements

### Requirement: Tokens of an administrator

An administrator SHALL make, turn off and delete API tokens, each with a name, an account, a right to read or to change, optional
networks and an end. The secret SHALL be shown once and stored only as a hash.

#### Scenario: Made

- **WHEN** an administrator makes a token
- **THEN** the secret is in that answer only, and is not in the list, the log, the changelog, or a backup

#### Scenario: Auditor

- **WHEN** an auditor tries to make a token
- **THEN** it is refused

### Requirement: Requests with a token

The API SHALL accept a token in the header `Authorization: Bearer`, with the lower of the right of the token and the role of its account.

#### Scenario: Read

- **WHEN** a program sends a valid token that reads
- **THEN** it gets the configuration, and any change is refused with 403

#### Scenario: Change

- **WHEN** a program with a token that changes makes a host
- **THEN** the host exists, and the changelog names the account and the token

#### Scenario: Account with less

- **WHEN** the account of a token that changes becomes an auditor
- **THEN** the next change with the token is refused

#### Scenario: Change that waits

- **WHEN** a program makes a risky change and does not confirm it
- **THEN** it is undone as one from the browser

### Requirement: End of a token

A token SHALL stop at once when it is turned off, deleted or past its end, or when its account is off or deleted.

#### Scenario: Turned off

- **WHEN** a token is turned off between two requests
- **THEN** the second one is answered with 401

#### Scenario: Another network

- **WHEN** a token limited to a network is used from another one that reaches the console
- **THEN** the answer is that of a wrong token, and the log has the name of the token and the address

#### Scenario: Guessing

- **WHEN** an address sends many wrong tokens
- **THEN** its requests are delayed as wrong sign-ins are

### Requirement: What no token may do

Accounts, tokens, certificates, keys, client files, passwords, backups, restore, import and packet capture SHALL be refused to every token.

#### Scenario: New account

- **WHEN** a token that changes tries to make an account or another token
- **THEN** it is refused with 403

#### Scenario: Older configuration

- **WHEN** a token that changes brings back an earlier revision
- **THEN** it is accepted, because a revision has no account and no secret

#### Scenario: Certificate of a tunnel

- **WHEN** a token makes, changes or restores an IPsec connection so that it trusts another certificate
- **THEN** it is refused with 403

#### Scenario: Change of a person

- **WHEN** a token confirms or undoes a change that it did not make
- **THEN** it is refused with 403

#### Scenario: Request that waits

- **WHEN** a token ends while its change waits to be made
- **THEN** the change is not made
