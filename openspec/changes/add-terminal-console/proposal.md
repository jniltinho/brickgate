# Proposal

## Why

Who has only a screen and a keyboard, or a serial line, can set the firewall up today by answering loose questions, with no
way back to an earlier one. After the setup the same person gets a bare shell and has to know the commands. OPNsense shows a
numbered menu there, and that is what administrators of appliances expect.

## What Changes

- `brickgate setup` becomes a **wizard at the terminal**: one page for each subject, the list of steps beside it, the cards of the
  machine to choose from, the usual answer already filled in, errors beside their field, *Esc* to go back, and a review
  before anything changes. A simple terminal (`TERM=dumb`) gets the same pages as plain questions.
- On a machine of the installer image the first screen offers both ways: the browser of another computer, or here.
- `brickgate menu` is a **numbered menu** with the numbers of OPNsense where the action is the same: cards, addresses, passwords,
  factory defaults, power off, restart, ping, shell, connections, firewall log, services, update, an earlier configuration, and who reaches
  the console. On a machine of the image it opens when `root` signs in.
- Who lost the password of the console gives a new one in the menu. Who is locked out opens the console **to every address on every card**
  there, and returns to the restriction that was in use with one choice, in the menu or in the browser. While it is open the dashboard and the
  menu say so.
- The text above the login tells what to do: how to set the machine up while that was not done, and afterwards the address of the console
  and how to open the menu.
- Out of scope: other languages at the terminal; rules, NAT and VPN at the terminal, which the browser edits; IPv6 addresses in the menu.

## Capabilities

### New Capabilities

- `terminal-console`: the setup wizard, the menu and the instructions at the screen of the machine.

### Modified Capabilities

None: `installer-image` and `setup-wizard` are not archived yet, and what they ask of the setup in text stays true.

## Impact

- `internal/model`: the console keeps who reached it before it was opened. The page *Console access* and the dashboard.
- `cmd/setup.go`, `cmd/wizard.go`; new `cmd/pages.go` and `cmd/menu.go`; `internal/agent/announce.go`; the scripts of the package and of the image;
  the test of the image, which signs in as `root`.
- New dependency: `charm.land/huh/v2` with Bubble Tea and Lip Gloss (MIT, pure Go).
