# product-updates Specification

## Purpose
Brings a new version of the firewall from the site to the console.

## Requirements

### Requirement: New version

The system SHALL tell in the page of the updates and in the dashboard when the site has a newer version of BrickGate, and
let an administrator install it there.

#### Scenario: Update from the console

- **WHEN** an administrator installs the new version
- **THEN** the package is installed, the console comes back by itself with the new version, and the configuration is the same

#### Scenario: By itself

- **WHEN** there is a new version and nobody installs it
- **THEN** the firewall stays with the one that it has

### Requirement: Signature

The system SHALL accept from the site only packages of a list signed with the key of the project.

#### Scenario: Another key

- **WHEN** the list is signed with another key, or not signed
- **THEN** the check fails, the page says so, and nothing is offered from it
