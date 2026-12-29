# Design

## Context

Motivation: [proposal.md](proposal.md). What exists: the package `dist/brickgate_amd64.deb`, which changes nothing when it
is installed; `brickgate setup` ([cmd/setup.go](../../../../cmd/setup.go)), which finds the cards as they are configured now,
asks for the internal one and who reaches the console and SSH, applies, and undoes everything after 60 seconds without a
confirmation; `brickgate-boot.service`, which loads the last ruleset before the network; and `loginuser`, made by the
package without a password.

## Goals / Non-Goals

**Goals:** the installer of Debian, unchanged; no Internet needed; no known password in any image; one setup, the same
for the image and for the package; an image that is tested by installing it.

**Non-Goals:** an installer of our own; a live system; a distribution.

## Decisions

### 1. The image is made by simple-cdd

[`simple-cdd`](https://packages.debian.org/trixie/simple-cdd) is a package of Debian 13. It takes a list of packages, a
file of answers and our own `.deb` (`--local-packages`), collects them with their dependencies from a mirror of Debian,
and has `debian-cd`, the tool of the official discs, make the image.

A prototype made on 28 December 2026 proved it: an ordinary user in a Debian 13 container without privileges made an image
of 451 MiB in about four minutes, with our package and what it needs in it, one start entry for BIOS and one for UEFI. It
started a virtual machine with UEFI up to the menu of the installer; the installation itself is task 4.1. Two facts change
the build:

- Version 0.6.9, the one of Debian 13, cannot make an image of Debian 13: it asks for the 32-bit installer, which this
  release does not have, and needs `distro-info-data` without saying so. Version 0.6.10, of Debian unstable, corrects both.
  It is a package of scripts for any architecture; the container takes that one file, with its checksum in the repository.
- `tasksel` and `tasksel-data` have to be in our list, or `debian-cd` stops.

Alternatives:

| Project | Why not |
|---|---|
| [live-build](https://packages.debian.org/trixie/live-build), as [VyOS](https://docs.vyos.io/en/latest/contributing/build-vyos.html) does | Makes a live system. VyOS runs from an image and wrote an installer of its own for it; here Debian is installed normally, and corrected by `apt` |
| [FAI](https://fai-project.org/fai-cd/) | Installs without the Debian installer, by classes and scripts of its own. Good for many machines from a server; more to maintain for one |
| [Editing the official image](https://wiki.debian.org/DebianInstaller/Preseed/EditIso) with `xorriso` | Small, but the package list, its dependencies and the signed index of the disc become our scripts |
| mkosi, debos | Make disk images. They fit a later `.ova`, and leave the disk and the firmware of a real machine to somebody else |

### 2. The build is a container without privileges

`make iso` runs `simple-cdd` in a Debian 13 container as an ordinary user: it sees nothing of the machine. A volume of Docker
keeps the packages of earlier builds, whose checksums are compared with the signed index again. The mirror is a date of
`snapshot.debian.org`, written in the repository, with the security archive of the same date, so that two builds of
one commit have the same packages. Byte for byte equality is not promised. `apt` checks the signatures of Debian as always. Changing the date is a commit.

### 3. The installer asks for what cannot be guessed

The file of answers presets the package selection, no mirror, no ordinary user, and one file system for everything. It
does not preset the disk, its confirmation or the password of root: a stick forgotten in a server must not erase it.
Without an answer the installer waits.

After the installation the package sources of Debian and its security archive are configured, although there was no
network, so that `unattended-upgrades` works as soon as there is one.

Firmware of network cards comes from the `non-free-firmware` section of Debian, as on the official discs.

### 4. The setup runs at the first start, on the screen

The image, and not the package, leaves the file `/var/lib/brickgate-first-start` and two small additions to the units of
Debian. The login of the first terminal, and of a serial one when the kernel has it, runs `brickgate setup --first` before it
asks for a name; `ssh.service` does not start while the file is there. The setup removes the file when it was confirmed,
starts SSH, and from then on ends at once. Interrupted, or cut by a power failure, it is offered again. When it is
answered at one terminal, the other goes on to its login. The login on the other terminals works, with the password of
root.

A service of its own was the first idea. It would have to take the terminal from the login and give it back; as a step
of the login there is nothing to order.

The trial of 60 seconds is already the configuration of the person at the screen, with its rules; without a confirmation
the machine is closed again. A lock keeps two terminals from trying at the same time.

Until the setup is applied no card has an address, SSH does not run and no port is open. So there is no moment in which
whoever comes first over the network takes the firewall, as with a wizard in the browser.

Alternatives: asking inside the installer — its questions need a package of another format (`udeb`), and the packet filter
cannot be tried there; a wizard in the browser at a fixed address, as UTM — nicer, and open to the first who connects
unless the screen shows a code. It can come later on top of this.

*Since then* `add-setup-wizard` made that wizard, with the code: the screen offers it first, and the text of this decision
remains. With the wizard one card, chosen at the screen, has an address before the setup is applied, and only the code opens it.

### 5. The setup learns to configure cards that have nothing

Today `detect` takes over what is configured. On a new machine nothing is, so `--first` lists every card with its name,
MAC address, speed and whether a cable is there, and asks:

1. the internal card and its address, with `192.168.100.1/24` offered;
2. the external card: DHCP, a fixed address with gateway, or none for now;
3. name servers, when they do not come by DHCP;
4. the administrator, with a password of at least 10 characters;
5. what the internal network may do.

The console is allowed from the internal network, and SSH from nobody unless it is asked for. The summary, the trial of
60 seconds and the undo are those of today. The same values are options and keys of the file of answers, so the package
and the tests use the same code.

Refused: internal and external the same card, overlapping networks when both are fixed, and a machine with a single card
as a firewall between networks; that one can be set up with the internal card only, and the setup says what it cannot do.

### 6. Basic rules are a choice, made of ordinary objects

| Choice | What is made |
|---|---|
| Web and DNS (offered) | An allow rule from the internal network to Internet for *Web surfing* and *DNS*, and masquerading |
| Everything | An allow rule from the internal network to Internet for *Any*, and masquerading |
| Nothing | No rule; masquerading only |

They are logged off, have a comment that says where they come from, and count as the change of the setup in the changelog. Without an external card there is nothing to
translate, and the question is not asked. For IPv6 the rules are the same and there is no translation; the setup configures IPv6 outside only as the
router announces it. No rule lets anything in from outside.

### 7. What the screen shows afterwards

The first terminal has the usual login, below the address of the console, its certificate fingerprint and `brickgate access reset`.
It names no user and no password. The agent asks the console itself for the certificate, writes the text to
`/run/issue.d/brickgate.issue` again when an address or the certificate changes, and tells the waiting logins. This is so on
every machine with BrickGate, also without the image.

### 8. An image is tested by installing it

A test installs the image in VirtualBox machines that exist only for it, once with BIOS and once with UEFI, with no network
that leads anywhere, and answers at the serial terminal. Then it checks the console, the rules with packets between the hosts of the lab, a restart, and that no
service failed (`make test-iso`). The disk question is answered by the test and never by the image.

## Risks / Trade-offs

- [The packages of the image grow old] → the corrections of Debian come by themselves with the first Internet access; the
  image is built again for each version of BrickGate.
- [`simple-cdd` changes little and few people look after it] → what is ours is a list, a file of answers and a script,
  which `debian-cd` alone or `xorriso` could use too.
- [A card without a driver or firmware] → the setup shows that there is no card and says so, instead of a list that is empty.
- [Secure Boot] → the image uses the signed programs of Debian, unchanged. The test turns Secure Boot on; until it passes, the
  documentation does not promise it.
- [Erasing the wrong disk] → the installer shows model and size and asks; the image never answers for the person.
- [Internal machines have no addresses, without an address server] → written in the summary of the setup and in the documentation, until
  `add-network-services`.
- [The name of the product and of Debian on a public image] → the image says "based on Debian" and carries no Debian logo as its own;
  whether it is published, and under which name, is decided by the owner.

## Migration Plan

Nothing to migrate: machines installed before are the same package. A backup of another machine is restored with
`brickgate restore` in place of the setup, from a login at the second terminal.

## Open Questions

- Who signs the checksums. `make iso` leaves the image in `dist/`, and the workflow *iso* attaches it to the release of a tag
  when it is asked to; both with a checksum and no signature.
