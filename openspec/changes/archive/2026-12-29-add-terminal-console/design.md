# Design

## Context

Motivation: [proposal.md](proposal.md). The setup already checks its answers in `internal/service` for the browser and the text
alike, holds a trial of 60 seconds and undoes it. Only how it asks changes.

## Goals / Non-Goals

**Goals:** a firewall set up and repaired with a keyboard and 80×24 characters, on the Linux console, over serial and over SSH;
one implementation of the pages for good and for simple terminals.

**Non-Goals:** a second complete console.

## Decisions

### 1. huh, inside a frame of ours

`huh` has the fields, their validation and a mode of plain questions. A small Bubble Tea model puts the frame around it (name, steps, keys)
and gives *Esc* the meaning *back*. Each page is a program of its own, so that what takes time between two pages, such as looking
for another DHCP server, prints as usual, and the state is only the answers. Colours are the 16 of the terminal, and
nothing is told by colour alone.

*Alternative:* `tview`: heavier widgets, no plain mode, and it needs a terminfo entry. *Alternative:* `dialog`/`whiptail`: a program more on the
image, and passwords through pipes.

### 2. The menu runs what exists

Every entry is an existing command of `brickgate` or of Debian, attached to the terminal; only cards, addresses and factory defaults are new.
A change of a card or an address is an ordinary revision, undone unless somebody answers within a minute, also when the SSH session is cut.

The new address of a card would leave two things behind: the DHCP range of that network, which gets the usual one of the new network, and the
networks that reach the console, to which the new network is added when it is not covered. Both are shown in the question.

### 3. The menu opens only where the machine is an appliance

The image writes `/etc/profile.d/brickgate.sh`, for interactive logins of `root`. On a Debian of one's own nothing changes at the login.
If the menu fails the shell follows, so that an error never locks anybody out. *Shell* is a child, and returns to the menu.

### 4. Factory defaults

It asks for a typed word, stops both processes, gives the network back, and deletes what `apt purge` deletes except the settings of the process, and
the password and keys of `loginuser`. The password of `root` and the packages stay. A machine of the image starts
again in its first setup; elsewhere `brickgate setup` follows. With MariaDB it refuses: the database is on another machine.

### 5. Open to everybody, and back

`access open` puts *Any* in the networks of the console, with the acknowledgement that the model already demands, and keeps the networks of before in
a new field, `before`. They are references as any other, so a definition that is needed for the way back cannot be deleted meanwhile.
`access restrict`, and a button in the browser, put them back; it is a change like any other, undone when the browser that made it is cut off and cannot
confirm. SSH is not opened.

It does not close by itself: whoever opens it is locked out, and a clock would lock them out again. The dashboard shows an urgent warning until then.

## Risks / Trade-offs

- [A terminal that does not know a sequence shows garbage] → tried on the Linux console and on a serial line; `TERM=dumb` avoids them all.
- [The menu hides the shell from a program that signs in] → only interactive logins get it: `ssh root@… command` and `scp` do not.
- [The console stays open to the Internet] → an urgent warning at every sign-in, the limiter of wrong passwords, and the question that opens it says so.
- [Somebody at the machine erases it] → whoever has the password of `root` could already.
