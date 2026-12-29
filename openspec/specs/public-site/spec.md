# public-site Specification

## Purpose
Shows the project to who does not know it, and serves its last version.

## Requirements

### Requirement: Languages

The site SHALL say the same in English, Brazilian Portuguese and Spanish, each at its own address, with links to the others.

#### Scenario: Change of language

- **WHEN** a visitor of the English page chooses Portuguese
- **THEN** the same page in Portuguese opens

### Requirement: Downloads

The site SHALL link the package and the image of the last release, with their version and checksums.

#### Scenario: New release

- **WHEN** a release with a package is published
- **THEN** the site shows its version and links its files without a change to the pages

### Requirement: Nothing of others

The site SHALL load nothing from other addresses.

#### Scenario: Visit

- **WHEN** a page of the site is opened
- **THEN** every request goes to the site itself
