# The installer image

One file for a USB stick or a DVD, for amd64 with BIOS or UEFI. It installs Debian 13 and go-astaro without a network, and
the machine asks for its first setup on its own screen. The installer is the one of Debian; the image is not a product of
the Debian project.

## Make it

```bash
make iso          # needs docker; the result is dist/go-astaro-VERSION-amd64.iso, in about ten minutes, later ones in three
```

It is made in a container without privileges from the packages of one day of `snapshot.debian.org`, written in
[packaging/iso/snapshot](../packaging/iso/snapshot): before a release, write a recent day there, so that the image has the
corrections of Debian. The packages stay in the volume `go-astaro-iso-packages` of Docker, for the next image to take less
time; `docker volume rm go-astaro-iso-packages` frees that gigabyte. Beside the image are its checksum and the list of every package in it.

The workflow of a release makes only the package. When the image is wanted too, ask for it. This makes the image of a tag and attaches it to the release; without a release it
makes a draft, which only you see until you publish it:

```bash
gh workflow run iso.yml -f tag=v0.2.0
```

It never runs by itself. The checksums are not signed.

## Write it to a stick

Everything on the stick is lost. Look twice at the name of the device:

```bash
sha256sum -c go-astaro-VERSION-amd64.sha256
lsblk -d -o NAME,SIZE,MODEL,TRAN
sudo dd if=go-astaro-VERSION-amd64.iso of=/dev/sdX bs=4M conv=fsync status=progress
```

## Install

The machine needs 2 GB of memory, a disk of 8 GB that may be erased, and two network cards; with one it works, but nothing
passes through it.

1. Start from the stick and choose *Install*. The installer asks for the language, the keyboard, the time zone, the
   password of `root`, and the disk. **The chosen disk is erased after you confirm it**, never before.
2. The machine starts again and shows the network cards with their addresses and cables. Say which one is inside and which
   one outside, who administers the console, and what the internal network may do outside: web and DNS, everything, or
   nothing.
3. Read the summary and apply it. It is undone after 60 seconds unless you confirm it there.
4. Open the address on the screen from the internal network. Compare the fingerprint of the certificate with the one on the
   screen when the browser warns about it.

Until step 3 the machine has no address and no port open, and SSH does not run. If the power fails before, the setup is
offered again. With a serial port, add `console=ttyS0,115200n8` to the end of the line of the kernel at the menu: the
setup is asked there too.

The internal machines get no address until the console has a DHCP server for their network (Network Services). Give the
first one a fixed address, with the firewall as its gateway.

## Another machine from a backup

Sign in at the second terminal (Alt+F2) as `root` in place of the setup, and bring the file on a stick:

```bash
go-astaro restore FILE
rm /var/lib/go-astaro-first-start && systemctl start ssh
```

[recovery.md](recovery.md) says what the backup has and what it does not.

## Try the image

```bash
make test-iso     # needs VirtualBox and Vagrant
```

It installs the newest image of `dist/` in new machines with BIOS, UEFI and Secure Boot, answers the setup wrongly, not at all and
rightly, sends packets through the firewall from both sides, and starts it again. Another machine starts the image and nobody
answers: its disk must not change. The machines are removed at the end, unless something failed.

## Before the image is given to others

- Decide who signs the checksums, and with which key.
- The packages of Debian on it are free software whose licences ask that their sources stay available. The
  snapshot of the day has them; say so where the image is offered.
- The firmware of network cards is not free software, but may be given on, as Debian does.
