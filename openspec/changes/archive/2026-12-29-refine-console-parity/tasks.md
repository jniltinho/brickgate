# Tasks

## 1. Base

- [x] 1.1 Add the page of components in development, with every state; screenshots in all themes at the three resolutions are read and their faults fixed
- [x] 1.2 Add time, author and source of the last change to `/api/config` and `openapi.yaml`; a test covers created, changed, undone and predefined
- [x] 1.3 Draw the icons of objects and actions as our own SVG, coloured, with the badges 4, 6 and 46; screenshots in a light and a dark theme

## 2. Lists and forms

- [x] 2.1 Open the forms that add and edit in modal dialogs, with folding sections and the question before leaving; component tests cover each scenario
- [x] 2.2 Add the details in place, with uses as links; a test covers each kind of use
- [x] 2.4 Make lists scroll inside their panel with fixed titles; checked with 600 objects at the three resolutions
- [x] 2.3 Add sorting, pages, the state in the address and the actions on several objects; tests cover Back and a deletion refused as a whole

## 3. Pages

- [x] 3.1 Rename and order the menu and tabs; a table in `docs/console.md` has each entry of UTM and where it is here
- [x] 3.2 Move every page to the components: definitions, users, interfaces, firewall, NAT, remote access, changelog, dashboard, sign-in; browser tests of each still pass
- [x] 3.4 Make the header lower, and fit the dashboard on one screen, its cards aligned, without a scroll bar at the three resolutions; checked with warnings shown and with ten interfaces
- [x] 3.5 Add an icon to the password of a user, new or edited, that generates a strong one, shows it and copies it; a test covers length and the source of chance
- [x] 3.6 Fold and open each section of the side menu, and collapse the whole menu to icons; refine hover, focus and the chosen entry; the state survives a reload; browser tests by mouse and keyboard in a light and a dark theme
- [x] 3.7 Split the system settings into tabs (organization, host name, time and date, shell access), each with boxed sections, a short explanation at the right and its own Apply
- [x] 3.8 Complete the shell access: switch, allowed networks, password and public key authentication, root login, authorized keys and the passwords of the shell users; the agent validates and writes the settings of the SSH server, and a change that may lock out waits for confirmation; tests in the lab cover each option, a refused key and the undo
- [x] 3.9 Make the package create loginuser, who signs in by SSH without being root; a lab test signs in as it, with no privilege
- [x] 3.10 Fade from page to page, and turn an icon where something loads or is being saved; a browser test covers both and reduced motion
- [x] 3.3 Compare each page with the reference machine at the three resolutions, fix or explain each difference
- [x] 3.11 Give the console the look of the public site in red, black and blue, and let a tab of the console settings offer each theme or not; the test of the contrast covers it, and a browser test turns the setting on and off
