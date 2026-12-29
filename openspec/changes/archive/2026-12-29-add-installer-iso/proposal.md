# Proposal

## Why

A firewall appliance is installed from one disc: the machine starts from it, a few questions are answered at the screen,
and the console opens in a browser. Astaro / UTM 9 works that way. Today BrickGate needs somebody who installs Debian 13,
copies a package, runs the setup in a terminal and then writes the first rules, because after the setup everything is
dropped. That is an hour of work with many places for a mistake.

## What Changes

- `make iso` builds `dist/brickgate-<version>-amd64.iso`: the Debian 13 installer with every package that BrickGate needs
  and BrickGate itself. It starts with BIOS and with UEFI, from a disc or a USB stick, and installs without the Internet.
- The installer asks only what a machine needs: language, keyboard, time zone, password of root, and the disk that it is
  allowed to erase. Nothing is erased before that question.
- At the first start the screen of the machine shows the setup that exists today, extended: which card is internal and
  its address, how the external one gets its own, the administrator, and what the internal network may do.
- **Basic rules**, offered by the setup and shown before they are applied: masquerading of the internal network, and rules
  that let it use the web and DNS, or everything, or nothing. They are ordinary rules, changed later in the console.
- The screen of an installed machine shows the address of the console and what to do to recover the access.
- Each image comes with its checksum and the list of its packages with their versions.
- Out of scope: other architectures than amd64; images for virtual machines (`.ova`, `.vmdk`); installing without any
  question; high availability; an update service for BrickGate; ntopng, which is not in Debian; and an address server for
  the internal network, which belongs to `add-network-services`: until then its machines need addresses set by hand.

## Capabilities

### New Capabilities

- `installer-image`: a bootable image that turns an empty machine into a working firewall.

### Modified Capabilities

None. The first setup of `add-firewall-platform` is not archived as a specification yet; the added questions are
described here, and the setup without them goes on as it is.

## Impact

- New directory `packaging/iso/`, a target `make iso`, and one more systemd unit that exists only on machines installed
  from the image. The package `brickgate` stays the same for who installs it on their own Debian.
- `brickgate setup` gets questions and options for the external card and the basic rules.
- Building needs Docker, the Internet and some gigabytes of disk; the container has no special privilege.
- The image contains software of others. Publishing it, which is not part of this change, brings duties: the sources of
  the packages under the GPL, and the trademarks of Debian.
- Depends on `add-firewall-platform`.
