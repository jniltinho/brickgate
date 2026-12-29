# Installing BrickGate, with pictures

**English** | [Português](pt-BR/install-guide.md)

From an empty machine to a firewall that lets the internal network out: about twenty minutes. The installer puts Debian 13 and BrickGate on the disk, and
then the machine asks for its first setup. You answer in **one** of two places:

| | [In the browser](#3a-setup-in-the-browser) | [At the screen of the machine](#3b-setup-at-the-screen) |
|---|---|---|
| You need | a second computer, on a cable of the firewall | only the machine, its screen and a keyboard |
| Languages | English, Portuguese, Spanish | English |
| Without a confirmation it is undone after | 3 minutes, and the page confirms by itself | 60 seconds, and you confirm |
| Choose it when | you are at a table with a notebook | there is no other computer, or you work by a remote screen (IPMI, virtual machine) |

Both ask the same and end in the same firewall.

![Six steps from an empty machine to a firewall](diagrams/setup.png)

## Before you start

- A machine of its own (amd64) with 2 GB of memory and a disk of 8 GB or more. **Everything on that disk is erased.** For a real network, see [which machine to use](hardware.md).
- Two network cards: one for the inside, one for the cable of the provider. With one card it installs, but nothing passes through it.
- A USB stick of 1 GB or more. Everything on it is lost too.
- If the provider gave you a **fixed address**: the address with its mask, the gateway and the name servers, on paper.
- An address for the firewall inside, such as `192.168.100.1/24`. If you may join offices by VPN one day, do not take `192.168.0.0/24` or `192.168.1.0/24`: everybody has those.

**Connect the cables** like this. Until the setup is done, the machine has no address and no open port, so the cable of the provider may be in place from the start.

```text
  provider's modem or router ──── [card outside]  BrickGate  [card inside] ──── switch, or directly your computer
```

## 1. Make the stick

Take the file `brickgate-VERSION-amd64.iso` and its `.sha256` from the [last release](https://github.com/jniltinho/brickgate/releases/latest). On Linux:

```bash
sha256sum -c brickgate-VERSION-amd64.sha256
lsblk -d -o NAME,SIZE,MODEL,TRAN
sudo dd if=brickgate-VERSION-amd64.iso of=/dev/sdX bs=4M conv=fsync status=progress
```

`/dev/sdX` is the stick in the list of `lsblk`: look twice, the wrong name erases another disk. On Windows, a program such as Rufus or balenaEtcher writes the same file;
in Rufus, choose the *DD image* mode.

**In a virtual machine** there is no stick: put the file in the virtual DVD drive. Give the machine two network cards, Linux / Debian 64-bit, and 2 GB of memory.

## 2. Install

Start the machine from the stick. BIOS and UEFI work, also with Secure Boot.

### Menu

![The menu of the installer, with Graphical install marked](screenshots/install-1-menu.png)

*Graphical install* is marked: press Enter. If nobody presses a key, the installer starts with speech, for people who do not see the screen; it erases nothing by itself.
Then use the mouse, or the arrows, *Tab* and Enter.

### Language, location and keyboard

![The list of languages](screenshots/install-2-language.png)

The installer goes on in the language that you choose, so its texts may differ from these pictures. The screens of BrickGate at the machine stay in English, and the
console in the browser has a language of its own.

![The list of countries](screenshots/install-3-location.png)

The country gives the time zone.

![The list of keyboards](screenshots/install-4-keyboard.png)

Choose the keyboard that is really in front of you: you are about to type a password with it.

### Password of root

![The password of root, typed twice](screenshots/install-5-password.png)

It is the account of the machine itself, for the screen and the [menu](#4-the-menu-at-the-machine). It is **not** the one of the console in the browser, which comes later.

> **Do not leave it empty**, although the page says that you may. The page speaks of another user who would have the rights, and this installer creates none:
> nobody could sign in at the machine.

### Time zone

![The time zone](screenshots/install-6-time-zone.png)

It is asked only for countries with more than one.

### The disk

![The question whether to write to the disk, with Yes chosen](screenshots/install-7-disk.png)

With more than one disk, you are asked first which one to use. Then this page shows what will be written. ***No* is marked: choose *Yes*, and continue.**
**From here on the disk is erased**; up to here nothing was touched, and you could switch off the machine.

![The packages are being copied](screenshots/install-8-copying.png)

The copy takes some minutes, and needs no network.

### Boot loader (only with BIOS)

![The device for the boot loader, with the disk chosen](screenshots/install-9-boot-loader.png)

A machine with UEFI does not ask this. With BIOS, *Enter device manually* is marked, and is not what you want: **choose the disk**, such as `/dev/sda`.

The machine then restarts by itself. Take out the stick.

### The first question of BrickGate

![Where do you want to set it up, with the browser chosen](screenshots/install-screen-0-browser.png)

Here the ways part: Enter for [the browser](#3a-setup-in-the-browser), or arrow down and Enter for [this screen](#3b-setup-at-the-screen).

Lines such as `[ 3.744975] vmwgfx ... ERROR` or `systemd-ssh-generator ... Failed` may appear between the texts on virtual machines. They come from Debian, and do not matter.

## 3a. Setup in the browser

### At the machine: the card and the code

![The card where the computer with the browser is, and the address of the firewall](screenshots/install-browser-1-card.png)

Choose the card of the **inside**, where your computer is, and the address of the firewall there. **The marked card is only a
suggestion.** The list says which cards have a cable. Not sure which one is which? Pull a cable, press *Ctrl+C* to start over, and look which card says *no cable*.

![The address, the setup code and the fingerprint of the certificate](screenshots/install-browser-2-code.png)

Leave this screen on. It has what the browser will ask for:

- **Address**: open it in the browser, with `https://`;
- **Setup code**: good for one browser and for one hour. Enter makes a new one, and ends the session of the old;
- **Certificate**: the fingerprint to compare.

Connect your computer to that card. It gets an address by itself. If another machine on that cable already gives addresses, BrickGate does not, and the screen says which network
your computer needs an address of.

**The browser warns that it does not know the certificate.** That is expected: the firewall made it a moment ago. Open the details of the certificate in the browser, compare the SHA-256
fingerprint with the one on the screen, and go on only if they are the same.

In the pictures below the machine has other card names and the address `10.0.0.1`; yours shows your own.

### Step 1: the code

![The first page of the wizard asks for the setup code](screenshots/install-web-1-code.png)

Type the code of the screen, and choose the language.

### Step 2: the administrator

![User, password, name of the firewall and time zone](screenshots/install-web-2-administrator.png)

This is the account of the **console**. The password has at least 10 characters; the buttons in the field make one, show it and copy it. Keep it in your password manager.

### Step 3: the Internet

![Address outside: automatic, fixed or not now](screenshots/install-web-3-internet.png)

| Choose | When |
|---|---|
| *Automatically (DHCP)* | the cable goes to a router or modem that gives addresses. It is the usual one |
| *With a fixed address* | the provider gave you an address, a gateway and name servers: the fields for them appear |
| *Not now* | you want only the inside for now, and add the card outside in the console |

*Network card* is the one with the cable of the provider.

### Step 4: the internal network

![DHCP and DNS for the computers inside](screenshots/install-web-4-inside.png)

- **Give addresses to the computers (DHCP)**: keep it on if nothing else does it. There can be only one DHCP server on a network: switch off the one of the old router first.
  Leave addresses outside the range for servers, printers and switches.
- **Answer their questions for names (DNS)**: keep it on unless you have a name server inside.

### Step 5: what may go out

![Web pages, everything or nothing](screenshots/install-web-5-access.png)

*Web pages* is a good start: the computers browse, and everything else waits for a rule of yours. Whatever you choose, nothing comes **in** from the Internet.

### Step 6: the review

![Every answer, with a link to change it](screenshots/install-web-6-review.png)

Nothing has changed so far. Read it, use *Change* where something is wrong, and press **Set up**.

![The page while the firewall is being set up](screenshots/install-web-7-applying.png)

Do not close the page. It has to reach the firewall again and confirm; if it cannot within three minutes, everything is undone, the page or the screen says why, and you correct the answer.

### Ready

![The firewall is ready, with the address of the console](screenshots/install-web-8-ready.png)

Press *Go to the sign-in*, and enter with the account of step 2. Continue with [is it working?](#5-is-it-working)

## 3b. Setup at the screen

![Where do you want to set it up, with this screen chosen](screenshots/install-screen-0-here.png)

The steps are at the left, the questions at the right.

| Key | Does |
|---|---|
| arrows | choose in a list |
| *Enter* | next field, and next page after the last one |
| *Tab*, *Shift+Tab* | next field, field before |
| *Esc* | page before, with what you typed still there |
| *Ctrl+C* | start over; nothing was changed |

### 1. Internal network

![The card inside and its address](screenshots/install-screen-1-internal.png)

The card where your computers are, and the address of the firewall there. **Look at the marked card**: it is a suggestion, and with a cable in both it may be the one of the provider.

### 2. DHCP and DNS

![The addresses for the computers, and DNS](screenshots/install-screen-2-dhcp.png)

The range that the firewall gives to the computers; `-` gives none.

If this page appears instead, another DHCP server answered on that cable:

![Another server gives addresses there already](screenshots/install-screen-other-dhcp.png)

Either it is the old router, which you switch off, or **you chose the card of the provider as the internal one**: *Esc*, and choose the other.

### 3. Internet

![The card outside, and how it gets its address](screenshots/install-screen-3-internet.png)

*By DHCP* is the usual one. With *It is fixed*, a page more asks for the address with its mask, such as `203.0.113.2/24`, and the gateway.

### 4. Name servers

![The name servers](screenshots/install-screen-4-names.png)

`-` takes those that the provider gives by DHCP. With a fixed address, write those of the provider, separated by commas.

### 5. What may go out

![Web and DNS, everything, or nothing](screenshots/install-screen-5-out.png)

*Web and DNS* is a good start. Nothing comes in from outside, whatever you choose.

### 6. Access

![Who reaches the console, and SSH](screenshots/install-screen-6-access.png)

The network whose computers may open the console: the internal one is offered. SSH stays closed with `-`; you may open it later in the console.

### 7. Administrator

![Name and password of the administrator](screenshots/install-screen-7-administrator.png)

The account of the **console** in the browser, not the `root` of the machine. The password has at least 10 characters.

### 8. Review

![Everything that will be set up](screenshots/install-screen-8-review.png)

Nothing has changed so far. *Esc* goes back to correct; *Yes, use it* applies.

![The question whether to keep it](screenshots/install-screen-9-keep.png)

**Type `yes` within 60 seconds**, or press Enter, which means the same. Without an answer everything returns to how it was, and the setup starts again.

### Ready

![The address of the console, above the login](screenshots/install-screen-10-ready.png)

The screen now shows the address of the console and the fingerprint of its certificate. In a computer of the internal network, open that address, compare the
[certificate](#at-the-machine-the-card-and-the-code), and enter with the account of page 7.

## 4. The menu at the machine

Sign in at the screen as `root`, with the password of the installer:

![The menu of the machine](screenshots/install-menu.png)

It is for the day when the browser does not reach the firewall: **2** changes an address, **3** gives a new password, **14** says who reaches the console, **4** starts from zero.
See [Recovery](recovery.md#the-menu-at-the-machine).

## 5. Is it working?

In a computer inside:

1. It got an address of the range, and its gateway is the firewall.
2. A page of the Internet opens.
3. The console opens at `https://ADDRESS:4444`, and the dashboard shows both cards with a cable.

Then, in this order:

- *Management › System updates*: install what waits.
- *Management › Backup/Restore*: make the first backup, and keep it **outside** the firewall.
- [The firewall of an office](office-firewall.md): the usual rules, guests, a published server.
- [Messages by mail](notifications.md): be told when something fails.

## When something does not work

| You see | Do |
|---|---|
| the machine does not start from the stick | choose the stick in the boot menu of the machine (often F12, F11 or Esc), and check the sum of the file |
| after the installation, the installer starts again | take out the stick, or put the disk first in the boot order |
| the computer gets no address | check the card and the cable; ask for the address again (pull and plug the cable). The screen says whether BrickGate gives addresses there |
| the browser does not open the address | type `https://` and the port `:4444`; the computer must be on the cable of the internal card |
| the code is refused | it is good for one hour and one browser: Enter at the screen makes a new one |
| "is in the internal network" when setting up | the provider's router uses the same network as you chose for the inside. Choose another address inside, such as `192.168.100.1/24` |
| everything returned to how it was | the browser, or you, did not confirm in time. Nothing was lost: do it again |
| the power failed in the middle | before the confirmation, the setup is offered again. After it, the firewall starts with what you set up |
| computers have an address, but no page opens | the card outside has no address or no cable (*Interfaces & Routing*), or step 5 was *Nothing* |
| you lost the password of the console | the [menu](#4-the-menu-at-the-machine), number 3 |

On a Debian 13 that is already there, install [the package](installation.md) and run `sudo brickgate setup`: it is the same setup as [at the screen](#3b-setup-at-the-screen).
How the image is made and tried is in [The installer image](iso.md).
