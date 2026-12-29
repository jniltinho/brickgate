# backup-restore Specification

## Purpose
Keeps copies of the configuration outside its current state, so that a firewall can be rebuilt on the same or
another machine.

## Requirements

### Requirement: Backup content

The system SHALL export the configuration, accounts with password hashes and addresses, and the console certificate
with its key, with version, date, author and comment. The keys of the VPN SHALL be included only in full backups,
made by root on the machine.

#### Scenario: VPN after a rebuild

- **WHEN** a full backup is restored on an empty machine
- **THEN** client files delivered before keep working

#### Scenario: Backup from the console

- **WHEN** an administrator downloads a backup
- **THEN** it has no VPN key, and the page says that a full backup is made on the machine

#### Scenario: Restore without VPN keys

- **WHEN** such a backup is restored on another machine
- **THEN** the console warns that new client files are needed

#### Scenario: Backup created

- **WHEN** an administrator creates a backup with a comment
- **THEN** it appears in the list with author, date, version and comment

### Requirement: Encrypted download

The system SHALL encrypt every downloaded backup with a passphrase of at least 12 characters given at that moment,
and SHALL NOT store the passphrase.

#### Scenario: Download

- **WHEN** an administrator downloads a backup
- **THEN** the file cannot be read without the passphrase

### Requirement: Automatic copies

The system SHALL create a daily local copy and keep the last 14 by default.

#### Scenario: Fifteenth copy

- **WHEN** a fifteenth automatic copy is created
- **THEN** the oldest automatic one is removed and manual ones stay

### Requirement: Restored access

The system SHALL put restored accounts and certificate into use together with the configuration, and SHALL accept
the confirmation only from an administrator signed in with a restored account.

#### Scenario: Restored certificate does not work

- **WHEN** the browser cannot connect with the restored certificate
- **THEN** nobody confirms, and accounts, certificate and configuration return

### Requirement: Restore

The system SHALL check a backup completely and show what will change before restoring it, and SHALL apply it as a
change that needs confirmation.

#### Scenario: Wrong passphrase or damaged file

- **WHEN** the file cannot be opened
- **THEN** nothing changes and the reason is shown

#### Scenario: Newer version

- **WHEN** the backup has a newer format than the installed version knows
- **THEN** the restore is refused

#### Scenario: Restore not confirmed

- **WHEN** the restore is not confirmed in time
- **THEN** configuration, users and certificate return to what they were

### Requirement: Other hardware

The system SHALL ask which network card replaces each card of the backup that the machine does not have.

#### Scenario: Different cards

- **WHEN** a backup is restored on a machine with other cards
- **THEN** the administrator maps them, or says which interfaces are off or wait for their card, before anything is applied
