# Design

## Context

The web process runs no command; the agent, as root, receives typed requests only. Its unit has limits (no set-user-ID
files, no /home) under which packages cannot be installed, and an update may restart the agent.

## Decisions

### 1. apt runs in a unit of its own

The agent starts `systemd-run --unit=brickgate-update` with a fixed script. It has none of the limits of the agent, goes on when
the agent or the console restarts, and there can be only one. It writes its output, its progress (`APT::Status-Fd`) and its exit code to files
of the agent, which are read again after a restart. No code, and no process: it was interrupted.

### 2. Only names that the agent listed

A request has names of packages, or "all". The agent refuses a name that is not in its own list, so no option and no
text of a user reaches apt.

### 3. Nothing is removed

`apt-get upgrade --with-new-pkgs` for all, and `apt-get install --only-upgrade` for some, both with `--no-remove`. An update that needs a
removal could take the firewall away: apt refuses it, the page counts what is held back, and it is done at the machine. Files of the
configuration that were changed stay as they are.

### 4. No button to stop

dpkg that is killed leaves packages half installed. What was interrupted is finished by the next installation, which starts with
`dpkg --configure -a`.

### 5. The list is read, not asked for each time

The agent reads it with a simulation of apt (0.4 s) when the lists or the installed packages change, and every ten minutes. The
question to the repositories is another action: by hand, by the daily timer of Debian, or by the agent when none
worked for 25 hours.

### 6. What still runs the old version

After an update of a library its programs go on with the one in memory. The agent looks in `/proc/*/maps` for
program files that were deleted, and compares the running kernel with `/vmlinuz`.

## Risks / Trade-offs

- [An update of the kernel or of systemd changes how the machine starts] → nothing restarts by itself; the page says that it is needed.
- [A security correction that came with a point release is listed as an ordinary update] → apt names where the newest version comes from, and
  "all" has both.
- [The confirmation of a change and an update at once] → an installation is refused while a change waits.
