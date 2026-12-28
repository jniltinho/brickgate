# Recovery

Everything here is done as root at the machine, by its keyboard or by SSH. None of it needs the console.

## The menu at the machine

![The menu at the machine](screenshots/terminal-menu.png)

```bash
sudo brickgate menu
```

On a machine of the installer image it opens by itself when `root` signs in, at the screen, over serial or by SSH; `8` gives the shell. Who knows OPNsense finds the
same numbers.

- **2** gives a card another IPv4 address. The range of its DHCP server follows, and so does the access to the console of who had it from that network. As
  with **1**, which puts another card in the place of one, everything returns after 60 seconds unless you confirm it.
- **3** sets a new password for an administrator who lost it, or for root.
- **4** erases the configuration, the accounts, the keys of the VPN, the stored backups and the logs, once `ERASE` is typed. The machine then asks for its first
  setup. Make a [backup](#a-new-machine) before.
- **13** returns to one of the last configurations.
- **14** says who reaches the console: see [below](#nobody-reaches-the-console).

## What is going on

```bash
sudo brickgate status
```

It says which revision is in use, whether a change waits for its confirmation, and whether the agent and the VPN work.

## A change cut me off

Wait. A change that touches interfaces, routes, the console, SSH or the VPN is undone after 60 seconds (a restore,
after three minutes) unless somebody confirms it from a new connection. Turning the machine off does the same.

At the machine there is no need to wait:

```bash
sudo brickgate rollback      # undoes the waiting change or, without one, returns to the revision before
sudo brickgate confirm       # keeps the waiting change
```

`rollback 42` returns to revision 42; the numbers are in *Management › Changelog*.

## Nobody reaches the console

```bash
sudo brickgate access reset --allow 192.0.2.0/24 --ssh 192.0.2.0/24
```

It replaces the networks that reach the console and SSH, and applies that at once. Without `--ssh`, SSH stays as it is.

Who does not know from which address the browser comes opens the console to every address on every card, and returns to the restriction afterwards:

```bash
sudo brickgate access open
sudo brickgate access restrict
```

Both are **14** in the menu too. **The whole Internet can try passwords while it is open**, and it does not close by itself: the dashboard warns until somebody returns to the restriction, with
the button in *Management › Console access* or here. SSH is not opened.

## I lost the password

```bash
sudo brickgate user list
sudo brickgate user password admin
```

The new password is asked, or read from the first line of the standard input. The sessions of the user end, and the second factor of
the user is removed.

## Which packets arrive

*Support › Packet capture* in the console, or here, in [termshark](https://termshark.io), which is not installed with the
package:

```bash
sudo apt install termshark
sudo brickgate capture LAN --host 192.0.2.10 --port 443
```

The interface has the name of the console, or that of its device. Leave it with `q`: the capture ends too. `--host` twice is
both ends; `--protocol`, `--whole` and `--minutes` are the other limits. The ports of the console and of SSH are left out,
unless you ask for one. Without an interface it opens the last capture of the console:

```bash
sudo brickgate capture
```

termshark runs as the user who called sudo, never as root.

## The console does not answer

The console and the filter are apart: while the console is off, the firewall filters.

```bash
systemctl status brickgate brickgate-agent
sudo journalctl -u brickgate -u brickgate-agent -u brickgate-boot -b
sudo systemctl restart brickgate
```

| What happened | What the firewall does |
|---|---|
| The console stopped | Filters, translates and keeps the VPN. No change is possible |
| The agent stopped | Filters and translates. The VPN is off until it returns, in seconds |
| Both were killed | The same: the ruleset lives in the kernel |
| Everything stayed stopped for over a week | Rules with a recurring time period stop matching after the eighth day, until the agent runs again: an allow rule stays closed, and a **drop rule stays open**. Single periods are not affected |
| Power cut with a change waiting | Starts with the last confirmed configuration |
| The last ruleset does not load at boot | Forwards nothing; the console and SSH answer their allowed networks. The agent makes the ruleset again as soon as it starts |
| The file of the last configuration is damaged | Answers nobody until the console sends its copy to the agent, seconds after the start |
| The disk is full | Filters. The console shows, refuses every change and every new sign-in, and does not start if it was stopped; it returns by itself as soon as there is space (`df -h /var`) |
| The database is away | Filters. No sign-in and no change |

Allow the console from at least one network written as an address. The network of an interface that gets its address by
DHCP is not known while the agent is off.

## A new machine

Make a complete backup beforehand, and keep it somewhere else. It has the keys of the VPN, that of WireGuard too, so the client files that
were delivered go on working:

```bash
sudo brickgate backup /root/firewall.backup
```

The passphrase is asked; without it the file is useless, also to you. On the new machine, instead of the setup:

```bash
sudo apt install ./brickgate_amd64.deb
sudo brickgate restore firewall.backup --card eth0=enp1s0 --card eth1=enp2s0
```

`--card OLD=NEW` says which card replaces each one, and `--card OLD=-` switches an interface off. Restore only backups
that you made: one brings accounts, rules and passwords. An old one also brings back the VPN client files and passwords that were
valid then.

The history of the network usage is in no backup, and ntopng has to be installed again:
[network-usage.md](network-usage.md).

A backup made in the console has no keys of the VPN: every user needs a new client file after it is restored on
another machine.
