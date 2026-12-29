## Purpose

Gives administrators one place to run the firewall, as close as possible to the layout and habits of UTM 9, on
desktop screens, without using its brand.

## ADDED Requirements

### Requirement: Navigation

The system SHALL have a side menu with Dashboard, Management, Definitions, Interfaces and Routing, Network
Protection, Remote Access and Logging, with a search over menu entries.

#### Scenario: Menu search

- **WHEN** an administrator types "masq"
- **THEN** the entry for masquerading is shown

#### Scenario: Direct address

- **WHEN** the address of a page is opened in a new tab
- **THEN** that page opens, after sign-in if needed

### Requirement: Familiar layout

The system SHALL follow the layout of UTM 9: header bar with user, changelog, help and reload;
menu at the left that opens its entries in place; tabs over each page; boxed sections with their own Apply button;
dense lists; on/off switches; object boxes with folder and plus.

#### Scenario: User of UTM

- **WHEN** an administrator who knows UTM 9 looks for the firewall rules
- **THEN** they are under Network Protection > Firewall > Rules, with position, sources, services, destinations and
  action on one line

#### Scenario: Dashboard

- **WHEN** the dashboard opens
- **THEN** it has the blocks of UTM: system, version, resources and blocked packets at the left; interfaces and
  state of each feature at the right

### Requirement: Desktop screens

The system SHALL be made for screens of 1920x1080, 2560x1440 and 3840x2160, using the added space for more columns
and lines and not only for margins. Smaller screens and phones are not supported.

#### Scenario: Full HD

- **WHEN** the rule list opens at 1920x1080 and 100% scale
- **THEN** every column is visible without horizontal scrolling

#### Scenario: QHD and 4K

- **WHEN** the same page opens at 2560x1440 or at 3840x2160, at 100% scale
- **THEN** more lines fit, text stays readable from a normal distance and icons are sharp

#### Scenario: System scale

- **WHEN** a 4K screen uses a scale of 150% or 200%
- **THEN** the page is complete and nothing overlaps

### Requirement: Object lists

The system SHALL show objects and rules in lists with search, type filter, sorting and pages, with edit, clone,
delete and where-used on each line. Rule lists SHALL be ordered by position.

#### Scenario: Large list

- **WHEN** there are 5000 network definitions
- **THEN** the first page appears within one second and search covers all of them

### Requirement: Object fields

The system SHALL let fields that take definitions be filled by searching, by dragging from a side list, or by
creating the object without leaving the form.

#### Scenario: Create on the spot

- **WHEN** an administrator creates a host from inside a rule form
- **THEN** the host is added to the field and what was typed stays

#### Scenario: Keyboard only

- **WHEN** an administrator uses only the keyboard
- **THEN** every field can be filled and every rule can be moved

### Requirement: Pending change

The system SHALL show on every page, while a change waits for confirmation, the remaining time and the actions to
confirm or undo.

#### Scenario: Address of the console changed

- **WHEN** the change moves the console to another address
- **THEN** the page gives the new address before applying and confirmation works from there

### Requirement: Errors

The system SHALL show a validation error next to its field and keep what was typed.

#### Scenario: Refused form

- **WHEN** the server refuses a form
- **THEN** the dialog stays open with the message on the field

### Requirement: Languages and themes

The system SHALL offer English (the default), Brazilian Portuguese and Spanish, a choice that is remembered per browser. It SHALL have
the look of the public site in three themes, `brickgate` (red, the default), `brickgate-black` and `brickgate-blue`, also at
the sign-in and in the setup. The console settings SHALL have a tab with every theme, where each can be offered or not, except
the default, which always is; at first only those three are. The choice is remembered per browser. Text SHALL keep a contrast of at least 7:1 in every theme.

#### Scenario: Language changed

- **WHEN** a user chooses Portuguese or Spanish
- **THEN** every text of the console is in that language, including server messages

#### Scenario: Theme changed

- **WHEN** a user chooses another theme and reloads the page
- **THEN** the console opens in that theme

#### Scenario: A theme turned off

- **WHEN** an administrator turns a theme off
- **THEN** the header does not offer it any more, and a browser that had it shows `brickgate`

#### Scenario: Incomplete or unreadable theme

- **WHEN** a theme leaves a colour role without a value, or a text pair falls below the contrast
- **THEN** the project's tests fail

### Requirement: Self-contained and original

The system SHALL load no resource from another host and SHALL NOT use logos, icons, images or texts of Sophos.

#### Scenario: No Internet

- **WHEN** the browser reaches only the firewall
- **THEN** the console works completely

### Requirement: Documented API

The system SHALL describe every API route in a document served to signed-in users.

#### Scenario: Route without description

- **WHEN** a route exists without its description
- **THEN** the project's tests fail
