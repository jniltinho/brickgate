<h1 align="center"><img src="frontend/public/favicon.svg" alt="" width="72"><br>BrickGate</h1>

<h3 align="center">The firewall of your company, on a machine that you choose.</h3>

<p align="center">
  Rules, NAT, VPN and network services in one web console, over Debian 13 and nftables.<br>
  Free, open source, without a limit of users. At home for anyone coming from Sophos UTM 9.
</p>

<p align="center">
  <a href="https://github.com/jniltinho/brickgate/releases/latest"><img src="https://img.shields.io/github/v/release/jniltinho/brickgate?style=flat-square&amp;color=b3261a&amp;label=release" alt="Last release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-b3261a?style=flat-square" alt="MIT license"></a>
  <img src="https://img.shields.io/badge/Debian-13-b3261a?style=flat-square" alt="Debian 13">
  <img src="https://img.shields.io/badge/IPv4_and_IPv6-nftables-b3261a?style=flat-square" alt="IPv4 and IPv6 over nftables">
</p>

<p align="center">
  <a href="https://github.com/jniltinho/brickgate/releases/latest"><b>Download</b></a> &nbsp;
  <a href="https://jniltinho.github.io/brickgate/">Site</a> &nbsp;
  <a href="#install">Install</a> &nbsp;
  <a href="#what-it-does">Features</a> &nbsp;
  <a href="#which-machine">Hardware</a> &nbsp;
  <a href="docs/README.md">Documentation</a>
</p>

<p align="center"><img src="docs/screenshots/dashboard.png" alt="Dashboard: resources, interfaces and charts" width="900"></p>

> **In development.** Every feature below is tested with real packets in network namespaces and virtual machines, but it
> has not had years of use yet. Try it in a virtual machine before you trust a network to it.

## Why BrickGate

**You cannot lock yourself out.** A change that may cut your own access is undone by itself, unless you confirm it in time.
No more trips to the office at night because of one rule.

**You know it already.** Drag a definition into a rule. The menus and the words are those of UTM 9, and
[its backup is imported](docs/import-from-utm.md): you see first what each object becomes, and no rule arrives wider than it was.

**There is no license to count.** Ten people or a thousand, two tunnels or twenty: it is the same program, and it is free.

**A mistake stays small.** The console runs without privileges and sends a typed configuration to a small agent, the only
part that is root. The rules are in the kernel, in place before the network at the start, and filter without the console or its database.

**Somebody can check.** Every change has a name and an hour. Auditors read everything and change nothing. The console has a second factor.

## What it does

| | |
|---|---|
| **Firewall** | Ordered rules for IPv4 and IPv6, groups, rules for certain hours, ICMP, protection against forged addresses; [blocking by a published list or by country](docs/address-lists.md) |
| **Password guessing** | [A limit of new connections per minute for each source](docs/connection-limits.md), in a firewall rule or at a published server: who tries again and again is dropped and logged |
| **NAT** | Masquerading, SNAT, DNAT, full NAT and 1:1 NAT of whole networks, with the firewall rule made for you if you want |
| **VPN for people** | OpenVPN and WireGuard, with profiles that say who reaches what, a file or a QR code for the device, and who is connected now |
| **VPN between offices** | OpenVPN and IPsec, with a shared key or certificates, tested against Sophos UTM 9; WireGuard between two BrickGate |
| **Intrusion prevention** | [Snort 3](docs/intrusion-prevention.md) compares the traffic with known attacks, and warns or blocks (optional) |
| **Network** | Interfaces, additional addresses, VLANs, static routes, DNS, DHCP and NTP; [a second link](docs/uplinks.md) that takes over when the first one fails |
| **Definitions** | Hosts, networks, ranges, DNS names, groups, services, time periods and users: name it once, use it everywhere |
| **See what happens** | Dashboard with charts, live log, search in the log, packet capture, and who uses the network by host, country and application with [ntopng](docs/network-usage.md) (optional) |
| **Your monitoring** | [Metrics for Prometheus](docs/prometheus.md), with alarms to begin with, and [the firewall log on another server](docs/remote-log.md) by syslog over TLS, TCP or UDP: what it misses while it is away is sent when it is back |
| **Updates** | Debian and BrickGate in the browser: one package, some or all, with the output on the screen and security in red |
| **Care** | Daily backup and restore, [messages by mail](docs/notifications.md), list of changes, administrators and auditors, second factor, SSH access |
| **Rescue** | Setup wizard and numbered menu at the terminal: addresses, a new password, opening the console for a while |
| **API** | [Tokens](docs/api.md) with only the rights you give, described in OpenAPI |
| **Console** | English, Portuguese and Spanish, from Full HD to 4K; data in SQLite or MariaDB |

## The console

| Firewall rules | NAT |
|---|---|
| ![Firewall rules](docs/screenshots/rules.png) | ![NAT rules](docs/screenshots/nat.png) |

| Live log | Definitions |
|---|---|
| ![Live log](docs/screenshots/live-log.png) | ![Definitions](docs/screenshots/definitions.png) |

| The log on another server | A token for Prometheus |
|---|---|
| ![Remote log](docs/screenshots/remote-log.png) | ![Token that only reads](docs/screenshots/metrics-token.png) |

The data is invented.

## Install

**On an empty machine**, the [image](docs/iso.md) of the [last release](https://github.com/jniltinho/brickgate/releases/latest)
installs Debian 13 and BrickGate together, without a network. A wizard in the browser or at the terminal does the rest.

**On a Debian 13 that you have**, amd64, with two network cards:

```bash
wget https://github.com/jniltinho/brickgate/releases/latest/download/brickgate_amd64.deb{,.sha256}
sha256sum -c brickgate_amd64.deb.sha256
sudo apt install ./brickgate_amd64.deb   # changes nothing in the network yet
sudo brickgate setup                     # asks for the cards, who reaches the console, and the administrator
```

The setup is undone after a minute unless you confirm it. The console is then at `https://<address>:4444`, with a
self-signed certificate until you give it yours. Without a browser at hand, `sudo brickgate menu` is a numbered menu for
addresses, passwords, access and updates. Details, upgrade and removal: [installation](docs/installation.md).

**Only to look at it**, in a virtual machine (Vagrant and VirtualBox), without touching your computer:

```bash
make deps vm       # https://127.0.0.1:4445, user "admin"
make vm-password   # its password
```

## Which machine

| Network | VPN at once | Minimum | Recommended |
|---|---|---|---|
| Home or shop, 10 people, 2 servers | 5 | 2 cores, 2 GB, 8 GB of any disk, 2 cards | 2 cores, 4 GB, 32 GB SSD, 2 cards |
| Small office, 50 people, 5 servers | 15 | 2 cores, 2 GB, 16 GB of any disk, 2 cards | 4 cores, 4 GB, 64 GB SSD, 3 cards |
| Company, 200 people, 15 servers | 50 | 4 cores, 4 GB, 32 GB SSD, 3 cards | 4 cores, 8 GB, 120 GB SSD, 4 cards |
| Large company, 500 people, 40 servers | 150 | 4 cores, 8 GB, 64 GB SSD, 4 cards | 8 cores, 16 GB, 240 GB NVMe, 4 cards and 2 of 10 GbE |
| Campus, 1,000 people, 100 servers | 300 | 8 cores, 16 GB, 120 GB SSD, 2 of 10 GbE | 12 cores, 32 GB, two 480 GB NVMe, 4 of 10 GbE |

The sizes are an estimate. What each part uses, measured, and where to spend: [which machine to use](docs/hardware.md).

## How it works

![The server without rights, the agent with them, and what each one touches](docs/diagrams/architecture.png)

In which order a packet is judged, and how a mistake is undone: [How it decides](docs/how-it-decides.md).

## Documentation

| Read | To |
|---|---|
| **[Documentation](docs/README.md)** | the list of everything |
| [First steps](docs/first-steps.md) | let the inside out, publish a server, connect a person |
| [Which machine to use](docs/hardware.md) | processor, memory, disk and network cards for the size of the network |
| [Installing, with pictures](docs/install-guide.md) | from an empty machine to a working firewall, in the browser or at its screen; also [in Portuguese](docs/pt-BR/install-guide.md) |
| [Installation](docs/installation.md) · [Installer image](docs/iso.md) | install, upgrade, remove |
| [Moving from UTM 9](docs/import-from-utm.md) · [The console for who knows it](docs/console.md) | import its backup, and see what is different |
| [The firewall of an office](docs/office-firewall.md) | an internal network behind NAT, guests, and the usual rules, step by step |
| [Joining two offices](docs/site-to-site-openvpn.md) | OpenVPN between two BrickGate, step by step; also with [IPsec](docs/site-to-site-ipsec.md) and [WireGuard](docs/site-to-site-wireguard.md) |
| [A limit of connections](docs/connection-limits.md) | slow down who tries passwords at a published server; also [in Portuguese](docs/pt-BR/connection-limits.md) |
| [The log on another server](docs/remote-log.md) | send the firewall log to rsyslog, Graylog or another collector; also [in Portuguese](docs/pt-BR/remote-log.md) |
| [Metrics for Prometheus](docs/prometheus.md) | watch the firewall, and be told when a part fails; also [in Portuguese](docs/pt-BR/prometheus.md) |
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

What the firewall does is specified in [openspec/specs](openspec/specs); a new feature begins in [openspec/changes](openspec/changes). Proposed and not begun:
[second factor for the VPN](openspec/changes/add-second-factor/proposal.md) (the console has it).

---

Independent project, not affiliated with or endorsed by Sophos. "Sophos" and "Astaro" are trademarks of their
owner, named here only to say whose backup can be imported. License: [MIT](LICENSE).
