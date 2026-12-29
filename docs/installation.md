# Installation

The [installer image](iso.md) puts Debian 13 and BrickGate on an empty machine: see [the guide with pictures](install-guide.md). This page is for a Debian that is there.

BrickGate needs a Debian 13 (amd64) machine of its own: it takes over the network cards, the routes and the packet
filter. Two cards are the minimum of a firewall between two networks; one is enough to try the console.

## The package

Build it, or take it from a release (publishing one makes the package and attaches it):

```bash
make deps deb        # Go 1.27, Node 24, nfpm; the result is dist/brickgate_amd64.deb
```

At the firewall:

```bash
sudo apt install ./brickgate_amd64.deb
```

That changes nothing in the network, and until the setup is done the screen of the machine says above its login what to do. The setup does:

```bash
sudo brickgate setup
```

It is a wizard at the terminal: one subject on each page, *Esc* to go back, and a review at the end. `TERM=dumb brickgate setup` asks the same in plain lines,
for a terminal or a screen reader that needs that.

It takes the cards as they are configured at that moment, asks for the card and address of the internal network, what
its computers get by DHCP and DNS, who reaches the console and SSH, and the administrator. The result is shown, applied, and **undone after 60 seconds unless
you confirm it at the terminal**: if your connection falls, wait a minute and the machine is as it was.

SSH is closed to every network that you do not name, also to the one you are connected from.

Afterwards `sudo brickgate menu` is the [menu of the machine](recovery.md#the-menu-at-the-machine).

Without a terminal nothing is asked. The answers go in a file, and the password in the first line of the standard
input, never in an argument:

```toml
# answers.toml
user = "admin"
allow = "192.0.2.0/24"      # reaches the console
ssh = "192.0.2.0/24"        # reaches SSH; leave it out to close it
internal = "eth1"
address = "192.0.2.1/24"
# the rest only when the setup is to configure the network outside too
external = "eth0"
external_address = "203.0.113.2/24"   # or "dhcp"
gateway = "203.0.113.1"
name_servers = "203.0.113.53"         # separated by commas; leave it out for those that the machine has now
dhcp = "192.0.2.100-192.0.2.199"      # addresses for the internal computers; leave it out to give none
dns = true                            # answer their questions for names
rules = "web"                         # what the internal network may do outside: web (web and DNS), all, none
```

```bash
sudo brickgate setup --from answers.toml < password.txt
```

The console is at `https://<address>:4444`. Its certificate is self-signed until you put one in *Management ›
Certificate*, or name one in `/etc/brickgate/config.toml`.

NetworkManager is refused: remove it first. Interfaces of `ifupdown` are taken over, and their files kept.

## Settings of the process

`/etc/brickgate/config.toml` has the port, the database, the certificate and the directories, each explained in place.
Everything about the firewall itself is in the console. After an edit:

```bash
sudo systemctl restart brickgate
```

**MariaDB** instead of SQLite: create an empty database and a user for it, and set `db_driver` and `db_dsn` before the
setup. The database is needed to change the configuration, not to filter. To move later, make a backup in the console,
and restore it on a machine with the other database.

## Upgrade

A new version of BrickGate appears by itself in *Management › System updates* and on the dashboard: read what is new, and
press **Update BrickGate**. The console comes back alone. At the machine it is `sudo apt update && sudo apt install brickgate`,
or a package that you downloaded:

```bash
sudo apt install ./brickgate_amd64.deb
```

The versions come from <https://jniltinho.github.io/brickgate/apt>, in a repository signed by the project; the package
brings its public key, and a list with another signature is refused. The firewall asks there once a day, so the site sees
its address. To stop that, write `Enabled: no` in `/etc/apt/sources.list.d/brickgate.sources`, and upgrade by hand.

An older version does not read a configuration with something that it does not know, and a newer one writes its new settings
with the first change, also those that are off, such as *Remote log*. To go back, install the older version and
[restore a backup](recovery.md) that it made itself.

The ruleset stays in the kernel while the processes restart: connections go on, except those of the VPN, whose clients
connect again within a minute. A copy of the configuration is made before (*Management › Backup and restore*).

## Updates of the system

*Management › System updates* shows BrickGate and the packages of which Debian has a newer version, those of security first. Install one,
several or all of them there, and follow what happens, with the output of `apt` when you want it.

- The dashboard warns, in red when security waits.
- It goes on when the page is closed. The rules stay in place; a service that is updated, such as the VPN, may stop for a moment.
- Nothing is ever removed. What would remove a package is held back and counted: do it at the machine, with `apt full-upgrade`.
- After an update of the kernel or of a library, the page says what still runs the old version: restart the machine when it suits you.
- The firewall needs a way to the repositories, and name servers. When no check works for three days, the dashboard says so.

## Security updates by themselves

The package recommends `unattended-upgrades`, so `apt install` brings it: the security corrections of Debian are
installed every day by themselves. BrickGate itself is not updated that way. To see that it works, and what it did:

```bash
systemctl is-enabled unattended-upgrades
sudo unattended-upgrade --dry-run --verbose
sudo cat /var/log/unattended-upgrades/unattended-upgrades.log
```

A new kernel counts only after a restart, which nobody makes for you:

```bash
[ -e /run/reboot-required ] && echo "restart when it suits you"
sudo apt update && sudo apt full-upgrade     # everything else, by hand
```

The filter is in place before the network when the machine starts.

## Removal

```bash
sudo apt remove brickgate    # the network goes back to how it was, WITHOUT A FILTER
sudo apt purge brickgate     # and the configuration, the keys of the VPN and the logs are deleted
```
