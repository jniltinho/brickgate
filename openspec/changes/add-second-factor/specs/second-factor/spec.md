## Purpose

Makes a stolen password insufficient to enter the console or the VPN.

## ADDED Requirements

### Requirement: Code at the sign-in

The system SHALL ask an account with a second factor for a valid code after the right password, and give no session
before.

#### Scenario: Password without the code

- **WHEN** the password is right and the code is missing
- **THEN** there is no session, and the code is asked for

#### Scenario: Wrong code

- **WHEN** the password is right and the code is wrong
- **THEN** there is no session, and the attempt counts for the limit of attempts

#### Scenario: Same code again

- **WHEN** a code that was accepted is sent once more
- **THEN** it is refused

#### Scenario: Wrong password

- **WHEN** the password is wrong
- **THEN** the answer does not say whether the account has a second factor

### Requirement: Set up

The system SHALL turn the second factor on only after a first valid code, and show the secret and the recovery codes once.

#### Scenario: Left half way

- **WHEN** the page is closed before a valid code
- **THEN** the account signs in as before

### Requirement: Demanded

The system SHALL let an administrator with a second factor demand it from every account of the console.

#### Scenario: Account without one

- **WHEN** it is demanded and an account without one signs in
- **THEN** it can only set it up or sign out

### Requirement: Way back

The system SHALL accept each recovery code once, and let the second factor be removed at the machine as root.

#### Scenario: Lost telephone and no codes

- **WHEN** `go-astaro password` gives the account a new password at the machine
- **THEN** its second factor is gone, and the access log says so

### Requirement: Remote access

The system SHALL ask for the code when a user with a second factor connects with OpenVPN, and not at each renewal of the
keys.

#### Scenario: An hour later

- **WHEN** the connection renews its keys
- **THEN** it goes on without a question
