# setup-wizard Specification

## Purpose
The first setup of a machine installed from the image, in the browser, opened with a code from its own screen.

## Requirements

### Requirement: Way to the wizard

At the first start the screen SHALL ask for the internal card and its address, and then show the address of the wizard, the
fingerprint of its certificate and a setup code. It SHALL also offer the complete setup in text.

#### Scenario: Usual answers

- **WHEN** the person at the screen accepts what is offered and connects a computer to the internal card
- **THEN** the computer gets an address by DHCP and the wizard opens at the address on the screen

#### Scenario: Another address server

- **WHEN** another address server answers on the internal card
- **THEN** the firewall starts none, and the screen says which address to give to the computer

#### Scenario: Text

- **WHEN** the setup in text is chosen
- **THEN** it asks everything at the screen, and no wizard answers from the network

### Requirement: Only with the code

The wizard SHALL do nothing without the code of the screen. The code SHALL be stored only as a hash, SHALL be used once, SHALL end after one
hour or a restart, and wrong codes SHALL be delayed without replacing it.

#### Scenario: Wrong codes

- **WHEN** another computer on the cable sends many wrong codes
- **THEN** its answers are delayed, and the code on the screen still opens the wizard from the right computer

#### Scenario: Code used again

- **WHEN** a code that opened the wizard is sent again, or twice at the same time
- **THEN** only the first one opens it

#### Scenario: New code

- **WHEN** a new code is asked for at the screen
- **THEN** the session that was open ends, and the new code opens the wizard

#### Scenario: From outside

- **WHEN** a machine on another card than the internal one connects
- **THEN** no port answers

#### Scenario: Nothing passes yet

- **WHEN** the wizard is open and the review was not accepted
- **THEN** the firewall forwards no packet and SSH does not run

### Requirement: The wizard ends for good

The routes of the setup SHALL exist only from the start of the setup at the machine until its confirmation.

#### Scenario: After the setup

- **WHEN** the setup was confirmed and the old code is sent
- **THEN** the answer is that the page does not exist

#### Scenario: No administrator left

- **WHEN** a machine that was set up has no usable administrator
- **THEN** the wizard does not come back by itself

### Requirement: One question at a time

The wizard SHALL ask in steps, each checked by the server when it is left, with a way back that keeps every answer. A refused
answer SHALL be explained beside its field.

#### Scenario: Overlapping networks

- **WHEN** the fixed address outside overlaps the internal network
- **THEN** the step is not left, and the field says which networks overlap

#### Scenario: Another address server

- **WHEN** another address server answered on the internal card at the start
- **THEN** DHCP is off in the wizard, and turning it on warns of the other one

#### Scenario: Back

- **WHEN** the person returns from the review to the Internet step and changes the card
- **THEN** the other answers are as they were, and the review shows the new card

#### Scenario: Page loaded again

- **WHEN** the page is loaded again in the middle
- **THEN** the answers are there, except the password, which is asked again

### Requirement: Shown before it is applied, and undone without a confirmation

The review SHALL show everything that will be made. It SHALL be applied as one change that is undone after three minutes unless the
browser confirms it over a new connection. The administrator SHALL be made with the confirmation.

#### Scenario: The network outside is the one inside

- **WHEN** the uplink gets by DHCP an address in the internal network
- **THEN** the change is not confirmed, the page says why, and the provisional configuration returns

#### Scenario: Answer lost

- **WHEN** the change cuts the browser off before the server answers
- **THEN** the page asks what came of it, and confirms the change that waits or says why it was undone

#### Scenario: Browser gone

- **WHEN** nobody confirms
- **THEN** the machine returns to the state before, without an administrator, and the wizard can apply again

#### Scenario: Power cut

- **WHEN** the power is cut before the confirmation
- **THEN** the next start shows the address and a new code, or lets another card be chosen, and the machine forwards nothing

#### Scenario: Web server killed

- **WHEN** the web server is killed after the agent confirmed and before the administrator exists
- **THEN** its next start makes the administrator, who can sign in, and the setup ends

### Requirement: Ready to use

After the setup the internal machines SHALL have what was chosen: addresses, names and the way outside.

#### Scenario: What is offered

- **WHEN** every offered answer is kept
- **THEN** an internal machine gets an address and names from the firewall, opens a web page outside, and other ports are refused

#### Scenario: Same result as in text

- **WHEN** the same answers are given in text and in the wizard
- **THEN** both make the same configuration

### Requirement: For everybody

The wizard SHALL work by keyboard alone and with a screen reader, in English and Portuguese, in every theme, from 1366 pixels of width to 4K, and
without movement when the system asks for that.

#### Scenario: Keyboard

- **WHEN** the setup is made without a mouse
- **THEN** each new step has the focus on its title, and every answer can be given and corrected
