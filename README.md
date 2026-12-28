<h1 align="center"><img src="frontend/public/favicon.svg" alt="" width="64"><br>BrickGate</h1>

<p align="center">
  <b>A network firewall for Debian 13, familiar to anyone coming from Sophos UTM 9.</b><br>
  Reusable definitions, ordered rules, NAT, OpenVPN and IPsec in one web console.<br>
  One Go binary over nftables, IPv4 and IPv6.
</p>

<p align="center">
  <a href="#install">Install</a> ·
  <a href="#the-console">Screenshots</a> ·
  <a href="#what-it-does">Features</a> ·
  <a href="#documentation">Documentation</a> ·
  <a href="#development">Development</a> ·
  <a href="https://github.com/jniltinho/brickgate/releases/latest">Download</a> ·
  <a href="https://jniltinho.github.io/brickgate/">Site</a>
</p>

<p align="center"><img src="docs/screenshots/dashboard.png" alt="Dashboard: resources, interfaces and charts" width="900"></p>

> **In development.** Every feature below is tested with real packets in network namespaces and virtual machines, but it
> has not had years of use yet. Try it in a virtual machine before you trust a network to it.

## Why

- **You cannot lock yourself out.** A change that may cut your access is undone by itself unless you confirm it in time.
- **You know it already.** Definitions are dragged into rules, and menus and words are those of UTM 9.
- **You can bring your UTM 9.** Its backup is read, shown first, and imported; no rule arrives wider than it was.
- **The console has no power over the machine.** It runs without privileges and sends a typed configuration to a small
  agent, the only part that is root.
- **It keeps filtering without its database.** The rules are in the kernel, and in place before the network at the start.

## What it does

| | |
|---|---|
| **Definitions** | hosts, networks, ranges, DNS names, groups, services, time periods, users |
| **Network** | interfaces, additional addresses, VLANs, static routes, DNS, DHCP and NTP |
| **Protection** | ordered firewall rules, ICMP, masquerading, SNAT, DNAT, full and 1:1 NAT, automatic rules, spoof protection |
| **VPN** | remote access with OpenVPN and WireGuard; site to site with OpenVPN and IPsec (key or certificate) |
| **See** | dashboard, updates of Debian and of BrickGate, live and searchable log, packet capture, who uses the network with [ntopng](docs/network-usage.md) (optional) |
| **Care** | backup and restore, list of changes, administrators and auditors, SSH access, commands for when the network is gone |
| **Console** | English and Portuguese, 22 themes, from Full HD to 4K |

Data is in SQLite, or in MariaDB.

## Install

On a Debian 13 (amd64) machine of its own, with two network cards. Take `brickgate_amd64.deb` and its checksum from the
[last release](https://github.com/jniltinho/brickgate/releases/latest):

```bash
sha256sum -c brickgate_amd64.deb.sha256
sudo apt install ./brickgate_amd64.deb   # changes nothing in the network yet
sudo brickgate setup                     # asks for the cards, who reaches the console, and the administrator
```

The setup is a wizard at the terminal, for a machine without a browser at hand too, and `sudo brickgate menu` is a numbered menu for addresses, passwords, access and updates.
The setup is undone after a minute unless you confirm it. The console is then at `https://<address>:4444`, with a
self-signed certificate until you give it yours. Details, upgrade and removal: [installation](docs/installation.md).

For an empty machine there is an [image](docs/iso.md) that installs Debian and BrickGate together, attached to the [release](https://github.com/jniltinho/brickgate/releases/latest) or made with `make iso`.

**Only to look at it**, in a virtual machine (Vagrant and VirtualBox), without touching your computer:

```bash
make deps vm       # https://127.0.0.1:4445, user "admin"
make vm-password   # its password
```

## The console

| Firewall rules | NAT |
|---|---|
| ![Firewall rules](docs/screenshots/rules.png) | ![NAT rules](docs/screenshots/nat.png) |

| Live log | Definitions |
|---|---|
| ![Live log](docs/screenshots/live-log.png) | ![Definitions](docs/screenshots/definitions.png) |

Four of the themes; the data is invented.

## How it works

![The server without rights, the agent with them, and what each one touches](docs/diagrams/architecture.png)

In which order a packet is judged, and how a mistake is undone: [How it decides](docs/how-it-decides.md).

## Documentation

| Read | To |
|---|---|
| **[Documentation](docs/README.md)** | the list of everything |
| [First steps](docs/first-steps.md) | let the inside out, publish a server, connect a person |
| [Installation](docs/installation.md) · [Installer image](docs/iso.md) | install, upgrade, remove |
| [Moving from UTM 9](docs/import-from-utm.md) · [The console for who knows it](docs/console.md) | import its backup, and see what is different |
| [Connecting to the VPN](docs/vpn-client.md) | OpenVPN and WireGuard, on a computer or telephone |
| [API](docs/api.md) | read and change the firewall with a program |
| [Recovery](docs/recovery.md) | get back in, restore, start again |

## Development

Go 1.27, Node 24 and, for the network tests, Docker. The rules for who changes the code are in [AGENTS.md](AGENTS.md).

```bash
make deps build
export BRICKGATE_DATA_DIR=data
./bin/brickgate setup --store-only --allow 127.0.0.0/8   # once: asks for the password of "admin"
./bin/brickgate server                                   # https://127.0.0.1:4444; stores, and applies nothing
```

| Command | Does |
|---|---|
| `make check test` | format, lint and unit tests |
| `make test-integration` | real packets through the rules, in a network lab; MariaDB |
| `make test-browser` | the whole console, in Google Chrome |
| `make lab` | the package between two hosts: power cuts, full disk, flood |
| `make deb` · `make iso` | the package · the installer image |
| `make screenshots` · `make diagrams` | the pictures and the diagrams |

Each feature is specified in [openspec/changes](openspec/changes) before it is written. Proposed and not begun:
[second uplink](openspec/changes/add-uplink-failover/proposal.md),
[address lists](openspec/changes/add-address-lists/proposal.md),
[alerts by mail](openspec/changes/add-mail-alerts/proposal.md) and
[second factor for the VPN](openspec/changes/add-second-factor/proposal.md) (the console has it).

---

Independent project, not affiliated with or endorsed by Sophos. "Sophos" and "Astaro" are trademarks of their
owner, named here only to say whose backup can be imported. License: [MIT](LICENSE).
