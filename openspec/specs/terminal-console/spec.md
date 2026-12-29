# terminal-console Specification

## Purpose
Setting the firewall up and repairing it at the screen of the machine, over serial or over SSH, without a browser.

## Requirements

### Requirement: Setup wizard at the terminal

At a terminal `brickgate setup` SHALL ask one subject on each page, with the usual answer filled in, SHALL show an error beside the field
that has it, SHALL let the person return to an earlier page with its answers kept, and SHALL change nothing before the review is accepted.

#### Scenario: Back

- **WHEN** the person returns from the access page to the internal network and gives another address
- **THEN** the pages that follow offer what fits the new network, and the other answers are still there

#### Scenario: Impossible answer

- **WHEN** an answer cannot be, such as an external address inside the internal network
- **THEN** the page stays and says why

#### Scenario: Nobody confirms

- **WHEN** the review is accepted and nobody answers within 60 seconds
- **THEN** the machine is as it was before the setup

#### Scenario: Simple terminal

- **WHEN** the terminal is `dumb`
- **THEN** the same subjects are asked as lines of text

### Requirement: Choice at the first start

A machine of the installer image SHALL offer, at its first start, the setup in the browser of another computer and the complete setup at the terminal.

#### Scenario: No other computer

- **WHEN** the terminal is chosen
- **THEN** the whole setup is done there, and nothing answers from the network until it is applied

### Requirement: Menu at the terminal

`brickgate menu` SHALL show the name, the cards with their addresses and the address of the console, and SHALL offer: cards, address of a card, passwords,
factory defaults, power off, restart, ping, shell, connections, firewall log, services, update, an earlier configuration, and who reaches the console.
On a machine of the installer image it SHALL open when root signs in interactively after the setup.

#### Scenario: New internal address

- **WHEN** the address of the internal card is changed in the menu and confirmed
- **THEN** the console answers at the new address from the new network, and DHCP gives addresses of it

#### Scenario: Cut off

- **WHEN** a change of an address is not confirmed within 60 seconds
- **THEN** the address before it is in use again

#### Scenario: Shell

- **WHEN** the shell is chosen and left
- **THEN** the menu is there again

#### Scenario: Not interactive

- **WHEN** a command is run as root over SSH without a terminal
- **THEN** it runs without the menu

### Requirement: Lost password

The menu SHALL set a new password for an account of the console without the old one, and end its sessions and its second factor.

#### Scenario: Forgotten

- **WHEN** a new password is given to `admin` in the menu
- **THEN** it signs in at the console, and the old one does not

### Requirement: Console open to every address, and back

The menu SHALL open the console to every address on every card after saying what that means, and SHALL keep who reached it before. While it is open
the dashboard SHALL warn, and the menu and the console SHALL offer to return to the earlier restriction with one choice.

#### Scenario: Locked out

- **WHEN** the console is opened in the menu
- **THEN** a computer on any card reaches it at any address of the firewall, and SSH is as restricted as before

#### Scenario: Back in the browser

- **WHEN** an administrator chooses to return to the restriction in the console
- **THEN** only the networks of before reach it, and when that cuts the browser off the change is undone unless it is confirmed

#### Scenario: Never opened

- **WHEN** the console was not opened this way
- **THEN** no return is offered

### Requirement: Factory defaults

The menu SHALL erase the configuration, the accounts and the keys only after a typed word, and SHALL leave a machine that asks for its first setup.

#### Scenario: Erased

- **WHEN** the word is typed on a machine of the installer image
- **THEN** it starts again closed, with the first setup, and no earlier account signs in

#### Scenario: Another word

- **WHEN** anything else is typed
- **THEN** nothing changes

### Requirement: Instructions above the login

The text above the login SHALL say how to set the machine up while that was not done, and afterwards the address of the console and how to open the menu.

#### Scenario: Only the package

- **WHEN** the package was installed and the machine starts without a setup
- **THEN** the screen says to sign in as root and run `brickgate setup`

#### Scenario: Set up

- **WHEN** the setup was confirmed
- **THEN** that text is gone, and the address of the console is shown
