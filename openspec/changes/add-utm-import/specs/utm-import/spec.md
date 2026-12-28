## Purpose

Moves the network configuration of an Astaro / Sophos UTM 9 to go-astaro through its backup file, showing what was
translated, what was not, and never making a rule wider than it was.

## ADDED Requirements

### Requirement: Backup file as source

The system SHALL read the unencrypted backup file (.abf) that UTM 9 creates in Management > Backup/Restore, uploaded
in the console, without access to the UTM.

#### Scenario: Backup of the UTM

- **WHEN** an administrator uploads an unencrypted backup
- **THEN** definitions, services, interfaces, routes, firewall and NAT rules and their order are read from it

#### Scenario: Encrypted backup

- **WHEN** the file is an encrypted backup (.ebf)
- **THEN** it is refused with the instruction to download it without encryption

#### Scenario: Backup without site data

- **WHEN** the backup was created on the UTM with the option that removes passwords, certificates and keys, as the
  page recommends
- **THEN** definitions and rules are read, and what is missing is listed

### Requirement: File treated as hostile

The system SHALL read the file only as data, with limits of size, depth and number of elements, and SHALL never
execute or instantiate anything it names.

#### Scenario: Damaged file

- **WHEN** the file is cut, has a false length or refers to itself without end
- **THEN** it is refused within the limits of time and memory, and the console keeps working

### Requirement: Secrets in the file

The system SHALL ignore users, password hashes, private keys and certificates in the file, SHALL NOT keep the file
after the import or its cancellation, and SHALL NOT write its content to logs.

#### Scenario: Backup with keys

- **WHEN** the backup has private keys and password hashes, as every UTM backup does
- **THEN** none appears in the database, the preview, the report or the logs

#### Scenario: Import abandoned

- **WHEN** the administrator leaves the preview without importing
- **THEN** the server has nothing of the file, because it never keeps it after an answer

### Requirement: Preview

The system SHALL show, before changing anything, what will be created, what already exists, what is incomplete and
what is not supported.

#### Scenario: Preview

- **WHEN** an administrator uploads a file
- **THEN** the page counts and lists each group, and the current configuration is untouched

#### Scenario: Unknown version

- **WHEN** the backup comes from a version that was not tested
- **THEN** the preview says so, and what is not recognised counts as unsupported

### Requirement: Never wider

The system SHALL import a rule that lost any condition, or whose definitions are incomplete, disabled and marked
with the reason, and SHALL NOT replace what it does not support with Any.

#### Scenario: Time period

- **WHEN** an allow rule was limited to a recurring time period
- **THEN** the period is imported and the rule uses it

#### Scenario: Single time period

- **WHEN** an allow rule was limited to a single event with its dates as year, month and day
- **THEN** the period is imported with the same start and end and the rule uses it

#### Scenario: Time period of another kind

- **WHEN** an allow rule was limited to a time period whose form is not known
- **THEN** it arrives disabled, with a note that the period was not imported

#### Scenario: Group with an unsupported member

- **WHEN** a rule uses a group with an availability group inside
- **THEN** the rule arrives disabled and the note names the member

#### Scenario: Empty group beside others

- **WHEN** a field of a rule has a host and an empty group
- **THEN** the rule is imported with the host alone, enabled if it was, with a note about the group

#### Scenario: Only an empty group

- **WHEN** a field of a rule has nothing but an empty group
- **THEN** the rule arrives disabled, since it matched nothing

#### Scenario: Drop rule not imported

- **WHEN** a drop rule arrives disabled
- **THEN** the preview says that rules after it may now allow more, and lists them

### Requirement: Fidelity

The system SHALL keep names, comments, groups, positions, logging and the enabled state of rules that were
completely translated, and SHALL offer to import every rule disabled.

#### Scenario: Rule of the firewall's own traffic

- **WHEN** a rule has an address of the UTM as source
- **THEN** it is reported as not needed, because that traffic is not filtered here

#### Scenario: Binding

- **WHEN** a definition is bound to an interface
- **THEN** the imported one is bound to the interface chosen for it

#### Scenario: Order

- **WHEN** the UTM has 100 rules in a given order
- **THEN** the imported rules are in the same order

#### Scenario: Predefined service

- **WHEN** a UTM rule uses its predefined HTTPS
- **THEN** the imported rule uses the predefined service with the same protocol and ports

#### Scenario: Rule that opened the firewall

- **WHEN** an allow rule to Any also reached the UTM itself
- **THEN** the preview explains that here it does not open the firewall's own services

### Requirement: Existing objects

The system SHALL use an existing object with the same name and content, and SHALL ask what to do when the content
differs.

#### Scenario: Different content

- **WHEN** a host with the same name has another address
- **THEN** the administrator chooses to keep, replace or rename, and nothing is imported before that

#### Scenario: Names that differ only in case

- **WHEN** two definitions of the UTM have names that are equal here
- **THEN** the administrator chooses the new name of one

#### Scenario: Second import

- **WHEN** the same file is imported again
- **THEN** nothing is duplicated

#### Scenario: Later backup with a new rule

- **WHEN** a later backup has a new rule before one that an earlier import brought
- **THEN** the new one comes before it here too, and the administrator's own rules keep their places

#### Scenario: File that would fill the memory

- **WHEN** many objects of a small file share one long list
- **THEN** the file is refused as too large before it takes that memory

### Requirement: Interfaces

The system SHALL ask which card replaces each card of the UTM, and SHALL offer to import definitions and rules
without interfaces and routes.

#### Scenario: Mapping

- **WHEN** the machine has other cards
- **THEN** the administrator maps them before anything is applied

#### Scenario: Without interfaces

- **WHEN** the administrator leaves interfaces out
- **THEN** definitions that depend on one are linked to an existing interface or marked as incomplete

### Requirement: Application

The system SHALL apply an import as one revision, under the same confirmation and undo as any risky change.

#### Scenario: Not confirmed

- **WHEN** the import is not confirmed in time
- **THEN** no imported object remains, also when it was the first configuration

#### Scenario: Changed meanwhile

- **WHEN** the configuration changed between the preview and the import
- **THEN** the import is refused, and the preview is shown again

### Requirement: Report

The system SHALL offer the result of the import as a file, with each network object, service, interface, route and
rule of the UTM and what became of it.

#### Scenario: Report

- **WHEN** an import ends
- **THEN** the numbers of imported, incomplete and unsupported objects add up to the number of those objects in the
  backup
