# go-astaro

Network firewall for Debian 13 with the working style of Astaro / Sophos UTM 9: reusable definitions, ordered rules,
NAT for IPv4 and IPv6, OpenVPN and IPsec, DNS, DHCP and NTP, one web console. One Go binary (Cobra, Echo v5) with an embedded Vue 3 console, on top
of nftables. Data in SQLite or MariaDB.

**Status: in development.** Definitions, users, interfaces, static routes, DNS, DHCP and NTP, firewall, NAT, the
OpenVPN server and site-to-site tunnels are configured in the console and applied by the agent; dashboard, firewall log
and packet capture show what happens. The configuration of a UTM 9 can be imported from its backup.

```bash
make deps build                    # Go 1.27, Node 24
export GO_ASTARO_DATA_DIR=data
./bin/go-astaro setup --store-only --allow 127.0.0.0/8   # once: asks the password of "admin"
./bin/go-astaro server                      # https://127.0.0.1:4444
make check test test-integration   # the last one needs Docker (network lab, MariaDB)
make test-browser                  # the console, in Google Chrome
```

That stores the configuration and applies nothing. To see the firewall at work without touching your computer, use the
virtual machines (Vagrant and VirtualBox, Debian 13):

```bash
make vm            # builds, installs and starts it: https://127.0.0.1:4445, user "admin". Again: updates it
make vm-password   # of that user, made on the first start
make deb           # the package, dist/go-astaro_amd64.deb
make vm-test       # the packet tests, in a second machine
make lab           # the package between two hosts: power cuts, full disk, flood
cd vagrant && vagrant halt        # turns them off; "vagrant destroy" deletes them
```

For an empty machine there is an image that installs Debian and go-astaro: [docs/iso.md](docs/iso.md).

On a Debian 13 machine of its own, installing the package changes nothing; the setup does, and is undone unless you
confirm it within a minute:

```bash
sudo apt install ./go-astaro_amd64.deb
sudo go-astaro setup     # asks for the cards, who reaches the console and SSH, and the administrator
```

At the machine, `go-astaro status`, `confirm`, `rollback`, `access reset`, `user`, `backup` and `restore` get you out of
trouble. Removing the package returns the network to how it was, without a filter.

The console is always HTTPS: with your certificate (`tls_cert_file`, `tls_key_file`) or a self-signed one made on the
first start. See [config.toml.example](config.toml.example).

Documentation: [installation](docs/installation.md), [recovery](docs/recovery.md), [architecture](docs/architecture.md),
[lab](docs/lab.md), [network usage](docs/network-usage.md), [the console for who knows UTM 9](docs/console.md).

The changes, in order:

1. [add-firewall-platform](openspec/changes/add-firewall-platform/proposal.md) — definitions, interfaces, IPv4 and
   IPv6 rules, NAT, OpenVPN, console ([design](openspec/changes/add-firewall-platform/design.md),
   [tasks](openspec/changes/add-firewall-platform/tasks.md))
2. [add-network-services](openspec/changes/add-network-services/proposal.md) — DNS, DHCP and NTP
3. [refine-console-parity](openspec/changes/refine-console-parity/proposal.md) — the way of working of UTM 9 and the
   finish of the console
4. [add-site-to-site-vpn](openspec/changes/add-site-to-site-vpn/proposal.md) — site-to-site tunnels with OpenVPN and
   IPsec (certificates are still to come)
5. [add-utm-import](openspec/changes/add-utm-import/proposal.md) — import of an Astaro / UTM 9 backup (`.abf`)
6. [add-traffic-insight](openspec/changes/add-traffic-insight/proposal.md) — who uses the network and for what, with
   ntopng
7. [add-packet-capture](openspec/changes/add-packet-capture/proposal.md) — see the packets of an interface, in the console
   and, at the terminal, with termshark
8. [add-time-periods](openspec/changes/add-time-periods/proposal.md) — rules of the firewall that hold only at certain
   times
9. [add-installer-iso](openspec/changes/add-installer-iso/proposal.md) — an image that installs Debian 13 with go-astaro

Proposed, to be decided, after looking at what [OPNsense](https://docs.opnsense.org/) has:

- [add-uplink-failover](openspec/changes/add-uplink-failover/proposal.md) — the second link takes over when the first fails
- [add-address-lists](openspec/changes/add-address-lists/proposal.md) — definitions from published lists of addresses
- [add-mail-alerts](openspec/changes/add-mail-alerts/proposal.md) — the warnings of the dashboard by mail
- [add-second-factor](openspec/changes/add-second-factor/proposal.md) — one-time codes for the console and the VPN
- [add-wireguard](openspec/changes/add-wireguard/proposal.md) — remote access with WireGuard

Independent project, not affiliated with or endorsed by Sophos. "Astaro" and "Sophos" are trademarks of their owner;
the working name must be reviewed before the repository becomes public.
