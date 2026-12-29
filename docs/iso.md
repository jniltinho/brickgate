# The installer image

![Six steps from an empty machine to a firewall](diagrams/setup.png)

One file for a USB stick or a DVD, for amd64 with BIOS or UEFI. It installs Debian 13 and BrickGate without a network, and
the machine asks for its first setup on its own screen. The engine of the [intrusion prevention](intrusion-prevention.md) is installed too,
and off until you turn it on: its rules come from the Internet. The installer is the one of Debian; the image is not a product of
the Debian project.

## Make it

```bash
make iso          # needs docker; the result is dist/brickgate-VERSION-amd64.iso, in about ten minutes, later ones in three
```

It is made in a container without privileges from the packages of one day of `snapshot.debian.org`, written in
[packaging/iso/snapshot](../packaging/iso/snapshot): before a release, write a recent day there, so that the image has the
corrections of Debian. The packages stay in the volume `brickgate-iso-packages` of Docker, for the next image to take less
time; `docker volume rm brickgate-iso-packages` frees that gigabyte. Beside the image are its checksum and the list of every package in it.

The workflow of a release makes only the package. When the image is wanted too, ask for it. This makes the image of a tag and attaches it to the release; without a release it
makes a draft, which only you see until you publish it:

```bash
gh workflow run iso.yml -f tag=v0.3.0
```

It never runs by itself. The checksums are not signed.

## Write it to a stick

Everything on the stick is lost. Look twice at the name of the device:

```bash
sha256sum -c brickgate-VERSION-amd64.sha256
lsblk -d -o NAME,SIZE,MODEL,TRAN
sudo dd if=brickgate-VERSION-amd64.iso of=/dev/sdX bs=4M conv=fsync status=progress
```

## Install

Every screen, with a picture: [Installing BrickGate](install-guide.md). In short:

The machine needs 2 GB of memory, a disk of 8 GB that may be erased, and two network cards; with one it works, but nothing
passes through it.

1. Start from the stick and choose *Install*. The installer asks for the language, the keyboard, the time zone, the
   password of `root`, and the disk. **The chosen disk is erased after you confirm it**, never before.
2. The machine starts again and asks where you want to set it up. For the browser press Enter, and say which card is the internal one and which address
   the firewall has there; Enter takes what is offered. Without another computer choose *Here*: see [below](#without-a-second-computer).
3. Connect a computer to that card. It gets its address from the firewall, unless something else on the cable gives
   addresses already: the screen then says so, and which network the computer needs an address of.
4. Open the address that the screen shows. The browser warns about the certificate: compare its fingerprint with the one on
   the screen. Type the setup code.
5. Answer the steps: administrator, Internet, internal network, access. Nothing changes before the last one. The change is
   undone after three minutes when the page cannot confirm it, and you may correct the answers.

![The wizard, at the step of the internal network](screenshots/setup.png)

Until step 2 the machine has no address and no port open. Until step 5 only the internal card answers, and only to the code;
nothing is forwarded and SSH does not run. The code is good once and for an hour: Enter at the screen makes a new one, and
ends the session of whoever used the last. If the power fails, the setup is offered again.

### Without a second computer

![The setup at the screen of the machine](screenshots/terminal-setup.png)

Choose *Here, at this screen* in step 2. The same subjects follow, one on each page: internal network, DHCP and DNS, Internet, what may go out, who reaches
the console, administrator, and a review. The arrows choose, *Tab* goes to the next field, *Esc* to the page before with what you typed still there, and *Ctrl+C*
starts over. The result is undone after 60 seconds unless you confirm it. With a serial port, add
`console=ttyS0,115200n8` to the end of the line of the kernel at the menu: the setup is asked there too.

### Afterwards

The screen shows the address of the console and the fingerprint of its certificate above the login. Whoever signs in as `root` gets the
[menu](recovery.md#the-menu-at-the-machine).

## Another machine from a backup

Sign in at the second terminal (Alt+F2) as `root` in place of the setup, and bring the file on a stick:

```bash
brickgate restore FILE
rm /var/lib/brickgate-first-start && systemctl start ssh
```

[recovery.md](recovery.md) says what the backup has and what it does not.

## Try the image

```bash
make test-iso     # needs VirtualBox and Vagrant
```

It installs the newest image of `dist/` in new machines with BIOS, UEFI and Secure Boot, answers the setup in text and in the
browser, wrongly, not at all and rightly, sends packets through the firewall from both sides, and starts it again. Another machine starts the image and nobody
answers: its disk must not change. The machines are removed at the end, unless something failed.

## Before the image is given to others

- Decide who signs the checksums, and with which key.
- The packages of Debian on it are free software whose licences ask that their sources stay available. The
  snapshot of the day has them; say so where the image is offered.
- Snort is GPL 2: its source is the file `brickgate-snort-source.tar` of the same release. Offer both together.
- The firmware of network cards is not free software, but may be given on, as Debian does.
