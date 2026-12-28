# Proposal

## Why

The security corrections of Debian install themselves once a day, and nobody sees whether they do: a firewall without a way
to the repositories stays old in silence. Everything else needs SSH and apt.

## What Changes

- New page *Management › System updates*: the packages of which Debian has a newer version, those of security first and marked.
  One, several or all of them are installed from there, with their progress and, for who wants it, what apt writes.
- The dashboard warns of security updates, in red, of other updates, of a check that does not work, and of programs
  that still run the version from before an update.
- The agent looks for updates once a day when Debian does not do it.
- Out of scope: going to another release of Debian, removing packages, updating BrickGate itself, choosing the
  repositories, and restarting the machine from the console.

## Capabilities

### New Capabilities

- `system-updates`: the packages of the system that have a newer version, their installation and its state.

### Modified Capabilities

None.

## Impact

- New operations of the agent, new API routes with their description, one page, new warnings of the dashboard.
- No new dependency: apt, dpkg and systemd-run are part of Debian.
