# installer-image Specification

## Purpose
Turns an empty machine into a working firewall from one bootable image.

## Requirements

### Requirement: Bootable image

The system SHALL provide one image for amd64 that starts with BIOS and with UEFI, from an optical drive or a USB stick,
and installs Debian 13 with BrickGate without a network connection.

#### Scenario: Without the Internet

- **WHEN** the machine has no network while it is installed
- **THEN** the installation ends without an error and BrickGate is installed

#### Scenario: Both kinds of firmware

- **WHEN** the image is started on a machine with BIOS and on one with UEFI
- **THEN** both install, and both start from their disk afterwards

### Requirement: No disk erased without a person

The image SHALL NOT erase or change a disk before a person at the machine has chosen it and confirmed it.

#### Scenario: Forgotten stick

- **WHEN** a machine with data starts from the image and nobody answers
- **THEN** the installer waits, and the disk is unchanged

### Requirement: No known secret

The image SHALL contain no password, key or certificate that two installed machines would share.

#### Scenario: Two machines

- **WHEN** two machines are installed from the same image
- **THEN** their SSH host keys, machine identities and console certificates are different, and no account has a password that nobody typed

### Requirement: Closed until the setup

A machine installed from the image SHALL accept no connection from the network until a person at its screen answered, and
forward nothing until the first setup was applied, and again when that setup is not confirmed. When the person chose the browser, only the
card chosen at the screen SHALL answer, and only the wizard, opened with the code of the screen.

#### Scenario: Before the setup

- **WHEN** the machine has started and the setup was not answered
- **THEN** no port answers from any card

#### Scenario: Power cut in the setup

- **WHEN** the power is cut before the setup is confirmed
- **THEN** the setup is offered again at the next start, and the machine is still closed

### Requirement: First setup on the screen

The first start SHALL offer the setup on the screen of the machine: internal card and address, external card by DHCP,
fixed or none, administrator, and what the internal network may do. The result is shown before it is applied, and undone
without a confirmation within 60 seconds.

#### Scenario: Two cards

- **WHEN** the setup is answered with an internal address and an external card by DHCP
- **THEN** the console answers from the internal network at that address and not from outside

#### Scenario: Impossible answers

- **WHEN** both cards have the same network, or the same card is chosen twice
- **THEN** the answer is refused with the reason and asked again

#### Scenario: Not confirmed

- **WHEN** nobody confirms within 60 seconds
- **THEN** the machine is closed as before and the setup is offered again

#### Scenario: Two terminals

- **WHEN** the setup is answered at the screen and at the serial terminal at the same time
- **THEN** one of them is applied and the other is refused without disturbing it

#### Scenario: Power cut at the end

- **WHEN** the power is cut after the confirmation and before the services are enabled
- **THEN** the next start completes the setup without asking again

#### Scenario: Power cut before the administrator

- **WHEN** the power is cut after the confirmation and before the administrator is made
- **THEN** the next start asks only for the administrator, and the network stays as it was confirmed

#### Scenario: Name servers of DHCP

- **WHEN** the external card is set by DHCP and no name server is given
- **THEN** those that DHCP offers become the name servers of the firewall

#### Scenario: Done once

- **WHEN** the setup was confirmed and the machine starts again
- **THEN** the setup is not offered, and the login shows the address of the console

### Requirement: Basic rules

The setup SHALL offer basic rules for the internal network: web and DNS, everything, or nothing. They SHALL be shown before
they are applied, SHALL allow nothing from outside, and SHALL be ordinary objects that the console changes and deletes.

#### Scenario: Web and DNS

- **WHEN** the offered choice is kept
- **THEN** a machine of the internal network opens a web page outside, with the address of the firewall as source, and other ports are refused

#### Scenario: From outside

- **WHEN** a machine outside connects to the firewall or to an internal machine
- **THEN** it gets no answer, with each of the three choices

#### Scenario: Changed later

- **WHEN** the administrator deletes a basic rule in the console
- **THEN** it does not come back, neither after a restart nor after an upgrade

### Requirement: Corrections of Debian

A machine installed from the image SHALL get the security corrections of Debian by itself once it reaches the Internet.

#### Scenario: First Internet access

- **WHEN** a machine that was installed without a network reaches the Internet
- **THEN** its package sources are those of Debian 13 with the security archive, and the daily corrections find them

### Requirement: Engine of the intrusion prevention

The image SHALL install the engine of the intrusion prevention without a network, and SHALL leave it off. It SHALL contain no
rules of snort.org, and the source of the engine SHALL be offered in the same release.

#### Scenario: Installed and off

- **WHEN** a machine was installed from the image without a network and its setup was confirmed
- **THEN** the engine is installed and can start, no process of it runs, and the console does not say that it is missing

### Requirement: Known content

Each image SHALL come with its checksum and with the name and version of every package in it. Two builds of one commit
SHALL contain the same packages.

#### Scenario: Built twice

- **WHEN** the image is built twice from the same commit
- **THEN** the two lists of packages are equal
