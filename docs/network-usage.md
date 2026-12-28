# Network usage

*Logging & Reporting › Network usage* shows who uses the network now, with which application and where to, and the totals
of each host by hour. It is off until you turn it on.

The measuring is done by [ntopng](https://www.ntop.org/products/traffic-analysis/ntopng/), Community edition, a program of
ntop.org. It is not part of Debian nor of this firewall: you install it, and BrickGate runs it. The packet filter does not
depend on it: without ntopng, or when it fails, everything passes as before.

Hosts outside have the flag of their country; type its name in the search to see only those. The countries are from the list of
[DB-IP](https://db-ip.com) that comes with ntopng, and nothing is asked on the Internet. The list is right about most addresses, not all: a
service with machines in many countries, or a VPN, shows where the address is registered, not who is behind it.

## Before you turn it on

- **People.** It shows what each machine of the network does. Tell the people who use the network, and check what the law
  of your country and your contracts ask for. Every administrator and auditor of the console can see it; each look at one
  host is written in the access log.
- **Speed.** On the cards that are measured, packets are no longer joined into larger ones, or most traffic would not be
  counted. Between two virtual cards 17 Gbit/s became 4 to 5. Up to one or two Gbit/s you will not notice it.
- **Memory.** 2 GB at least, better 4. ntopng gets at most half of the memory, and stops before anything else does.
- **Risk.** ntopng reads what anybody sends. It runs without being root, sees no file that it does not need and cannot
  open a connection to another machine. But who took it over could send forged packets to a measured card, past the packet
  filter: Linux has no right to only receive.
- **Licence.** The source is GPLv3; the package also needs `ntop-license`, which is not free software, and is built with
  parts that are not public.

## Install

As root on the firewall. First the key, whose fingerprint must be `8E07 231F 0575 7F56 FECE 3977 3D84 C955 924F 7599`:

```bash
apt install --no-install-recommends wget gpg ca-certificates
```

```bash
wget -O /etc/apt/keyrings/ntop.asc https://packages.ntop.org/apt-stable/ntop.key
```

```bash
gpg --show-keys /etc/apt/keyrings/ntop.asc
```

Then its repository, for nothing but these packages:

```bash
cat >/etc/apt/sources.list.d/ntop.list <<'EOF'
deb [signed-by=/etc/apt/keyrings/ntop.asc] https://packages.ntop.org/apt-stable/trixie x64/
deb [signed-by=/etc/apt/keyrings/ntop.asc] https://packages.ntop.org/apt-stable/trixie all/
EOF
cat >/etc/apt/preferences.d/ntop <<'EOF'
Package: *
Pin: origin packages.ntop.org
Pin-Priority: -1

Package: ntopng ntopng-data pfring ndpi ntop-license
Pin: origin packages.ntop.org
Pin-Priority: 500
EOF
```

```bash
apt update && apt install --no-install-recommends ntopng
```

`--no-install-recommends` matters: without it a compiler and a foreign module of the kernel come too.

The package starts a Redis and a job that nothing here needs. The job runs each minute as root and obeys that Redis. If no
other program of the machine uses Redis, turn both off:

```bash
systemctl disable --now redis-server
```

```bash
sed -i 's/^[^#]/#&/' /etc/cron.d/ntopng
```

BrickGate keeps the service of the package, with its open port and known password, from starting, and runs ntopng with a
Redis of its own that listens on no port.

## Turn it on

*Network usage › Settings*: mark *Measure* and choose the interfaces inside. A VLAN is an interface of its own. On the
interface of the Internet every host already has the address of the firewall, so there is nothing to learn from it. After
some seconds the state says that the usage is measured; the first numbers by hour come after a minute.

## What is stored

| What | Where | For how long |
|------|-------|--------------|
| Bytes sent and received by each host inside and its applications, by hour | Database of the console | 30 days, or from 1 to 365 as you choose |
| Connections, names of sites, alerts | Memory of ntopng | Until the connection ends, or ntopng stops |

Of each hour and interface the 200 largest hosts are kept, with the 20 largest applications of each; the rest is one line,
*the others*. The history is not in the backups. With less than 10 % of the disk free nothing is written. The history of
one host can be deleted on its page.

A line is an address, not a person. DHCP gives an address to another machine, and a machine changes its IPv6 address by
itself. Traffic around a restart of ntopng may be missing; it is never counted twice.

A name of an application is what ntopng recognised from the outside of encrypted traffic, and can be wrong. A rule made from
a flow is about the address, which many sites may share.

## Update

The updates of Debian that come by themselves do not include ntopng. From time to time:

```bash
apt update && apt install --only-upgrade ntopng ntopng-data pfring ndpi ntop-license
```

The package may bring its job of cron back: look at `/etc/cron.d/ntopng` again. Then turn *Measure* off and on.

## Remove

Turn *Measure* off, then:

```bash
apt purge ntopng ntopng-data pfring ndpi ntop-license && rm /etc/apt/sources.list.d/ntop.list /etc/apt/preferences.d/ntop /etc/apt/keyrings/ntop.asc
```

The history stays until its days are over.

## When it does not run

The page says why. More is in the journal:

```bash
journalctl -u brickgate-usage -u brickgate-usage-redis -u brickgate-agent --since -10min
```

A change of the configuration is never refused or undone because of ntopng.

## What the numbers may miss for a moment

- On a network with no other traffic, ntopng adds the end of a transfer to its host only when another packet passes, so
  a total may stay behind for a while. Nothing is lost.
- At bursts of about a gigabit ntopng may not see every packet; the page then says how many were lost.
