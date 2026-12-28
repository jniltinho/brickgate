## ADDED Requirements

### Requirement: Forms in dialogs

The system SHALL open every form that adds or edits something as a modal dialog over its list, and SHALL ask before
leaving a form with changes.

#### Scenario: Add and edit

- **WHEN** the user adds or edits an object or an account
- **THEN** its form opens in a dialog, and the list behind it keeps its search, order and page

#### Scenario: Leave with changes

- **WHEN** the user closes the form, or goes to another page, with changes not saved
- **THEN** the system asks before it discards them

#### Scenario: Error in a closed section

- **WHEN** the server refuses a field of a closed section
- **THEN** the section opens and shows the error beside the field

### Requirement: Details of an object

The system SHALL show in the list, on request, what an object contains, what uses it, what it uses, and when, by whom and
from where it was last changed.

#### Scenario: Used in a rule

- **WHEN** the user opens the details of a host that a firewall rule uses
- **THEN** the rule is listed with its place in the menu, and opens in its list

#### Scenario: Never changed

- **WHEN** an object came with the system
- **THEN** no author is shown

### Requirement: Work on lists

The system SHALL let lists be sorted and paged, with 10, 25, 50, 100 or 250 lines per page, remembered per browser, and
SHALL let several objects be enabled, disabled or deleted together.

#### Scenario: Back

- **WHEN** the user searches, opens another page and goes back
- **THEN** the list has the same search, order and page

#### Scenario: Several deleted, one in use

- **WHEN** one of the chosen objects is in use
- **THEN** none is deleted and the ones in use are named

#### Scenario: Ordered rules

- **WHEN** a list has positions
- **THEN** it is always in their order, and offers no other

#### Scenario: New rule at a place

- **WHEN** the user creates a rule and chooses its position
- **THEN** it is there from its first revision, and never at another place first

### Requirement: Table that scrolls

The system SHALL scroll a list inside its own panel, with the column titles, the search and the pages always in sight.

#### Scenario: Long list

- **WHEN** a list has more lines than fit the screen
- **THEN** only the lines scroll, and the titles of the columns stay

### Requirement: Icons

The system SHALL show coloured icons of its own for each kind of object and each action, with the meanings and colours
that UTM users know: a host with a badge of its address family, a group with a folder, green to add, red to delete.

#### Scenario: Host with IPv4 only

- **WHEN** a host has only an IPv4 address
- **THEN** its icon has the badge 4, in lists, fields and rules

#### Scenario: Without colour

- **WHEN** the icons are seen without colour, or in a dark theme
- **THEN** they are told apart by their shape

### Requirement: Names of UTM

The system SHALL name and order the menu and the tabs as UTM 9 does for the functions that exist, and SHALL NOT show
entries for functions that do not.

#### Scenario: User of UTM

- **WHEN** somebody who knows UTM looks for network definitions, users, masquerading or site-to-site VPN
- **THEN** each one is under the same group as there

### Requirement: Visual finish

The system SHALL give each list, form and panel defined states for loading, empty, error, disabled and focus, in every
theme and resolution.

#### Scenario: Slow server

- **WHEN** an answer takes more than 300 milliseconds
- **THEN** the place of the content shows that it is loading, and nothing jumps when it arrives

#### Scenario: From page to page

- **WHEN** the user goes to another page
- **THEN** the old one fades and the new one comes in, in at most 300 milliseconds, and the menu stays still

#### Scenario: Reduced motion

- **WHEN** the system asks for reduced motion
- **THEN** nothing moves by itself or slides

#### Scenario: Components in every theme

- **WHEN** the page of components is opened in each theme at the three resolutions
- **THEN** no text overlaps, is cut or loses the required contrast

### Requirement: Dashboard on one screen

The system SHALL show the whole dashboard without a scroll bar on the supported resolutions, with a header that takes
no more height than its icons need.

#### Scenario: Full HD

- **WHEN** the dashboard opens at 1920x1080 in a browser with its own bars
- **THEN** facts, interfaces, features and the four charts are visible at the same time

### Requirement: Generated password

The system SHALL offer to generate a strong password in the form of a user.

#### Scenario: New user

- **WHEN** the administrator uses the icon beside the password
- **THEN** the field has a random password that meets the rules, is readable and can be copied

### Requirement: Side menu

The system SHALL open one section of the side menu at a time, let the user collapse the whole menu to icons, and show
hover, keyboard focus and the current entry each in its own way.

#### Scenario: Collapsed menu

- **WHEN** a user collapses the menu and reloads the page
- **THEN** the menu is still collapsed, each icon has its name as a hint, and every page is reached by mouse and keyboard

### Requirement: System settings in tabs

The system SHALL divide the system settings into tabs, with boxed sections that have an explanation and an Apply button
of their own.

#### Scenario: One section applied

- **WHEN** an administrator edits two sections and applies one
- **THEN** only that one is saved, and what was typed in the other stays

### Requirement: Shell access

The system SHALL let an administrator switch SSH on and off, choose its networks, the kinds of authentication and
whether root may sign in, and manage the authorized keys and passwords of the shell users. Passwords SHALL never be shown,
logged or kept in the configuration or its history.

#### Scenario: Not as root

- **WHEN** the package is installed
- **THEN** the machine has the user loginuser, without privileges, who signs in only after being given a password or a key

#### Scenario: Access by key only

- **WHEN** password authentication is switched off and a public key is added
- **THEN** SSH accepts that key and refuses every password

#### Scenario: No way in

- **WHEN** the new settings would leave SSH on with no kind of authentication
- **THEN** the change is refused with the reason
