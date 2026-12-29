# system-updates Specification

## Purpose
Keeps the Debian under the firewall up to date from the console, and tells when it is not.

## Requirements

### Requirement: List of updates

The system SHALL list the packages that have a newer version, with both versions, what they are, their size and where they come from,
and mark those of the security repository of Debian.

#### Scenario: Security update

- **WHEN** the security repository has a newer version of an installed package
- **THEN** the package is listed first, with the mark of security

#### Scenario: Held back

- **WHEN** a newer version cannot be installed without removing a package
- **THEN** the page says how many are held back, and does not install them

### Requirement: Installation

The system SHALL let an administrator install one, several or all of the listed updates, show the progress of each package and what apt writes,
and never remove a package.

#### Scenario: Some of them

- **WHEN** an administrator chooses two packages and installs them
- **THEN** those two are installed, with the packages that they need, and the others stay

#### Scenario: The agent restarts

- **WHEN** the agent restarts during an installation
- **THEN** the installation goes on, and the page shows its end

#### Scenario: Power cut

- **WHEN** the machine stops during an installation
- **THEN** the page says that it was interrupted, and the next installation finishes it

#### Scenario: Waiting change

- **WHEN** a change of the configuration waits for its confirmation
- **THEN** an installation is refused

#### Scenario: Name that is not listed

- **WHEN** a request names something that is not in the list, such as an option of apt
- **THEN** it is refused before any program starts

### Requirement: Access

The system SHALL allow checks and installations to administrators only, not to tokens, and record them in the access log.

#### Scenario: Auditor

- **WHEN** an auditor opens the page
- **THEN** the updates are seen, and nothing can be installed

### Requirement: Warnings

The system SHALL warn in the dashboard of updates of security, as urgent, of other updates, of repositories that do not
answer, and of programs that still run an old version.

#### Scenario: Security update waits

- **WHEN** an update of security is not installed
- **THEN** the dashboard shows it before the other warnings, in the colour of an error, with a link to the page

#### Scenario: Old library in memory

- **WHEN** an update replaced a library that a running program uses
- **THEN** the page and the dashboard say that a restart of the machine is needed

#### Scenario: No way to the repositories

- **WHEN** no check worked for three days
- **THEN** the dashboard says so
