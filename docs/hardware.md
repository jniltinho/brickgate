# Which machine to use

Any computer with an amd64 processor runs BrickGate, a virtual machine too. Count the people, the servers and the VPN
connections, and take the row where all three fit.

| Network | People | Servers | VPN at once | | Processor | Memory | Disk | Network cards |
|---|---|---|---|---|---|---|---|---|
| **Home or shop** | up to 10 | 2 | 5 | minimum | 2 cores | 2 GB | 8 GB, any disk | 2 × 1 GbE |
| | | | | recommended | 2 cores | 4 GB | 32 GB SSD | 2 × 1 GbE |
| **Small office** | up to 50 | 5 | 15 | minimum | 2 cores | 2 GB | 16 GB, any disk | 2 × 1 GbE |
| | | | | recommended | 4 cores | 4 GB | 64 GB SSD | 3 × 1 GbE |
| **Company** | up to 200 | 15 | 50 | minimum | 4 cores | 4 GB | 32 GB SSD | 3 × 1 GbE |
| | | | | recommended | 4 cores, 3 GHz | 8 GB | 120 GB SSD | 4 × 1 GbE |
| **Large company** | up to 500 | 40 | 150 | minimum | 4 cores | 8 GB | 64 GB SSD | 4 × 1 GbE |
| | | | | recommended | 8 cores, 3 GHz | 16 GB | 240 GB NVMe | 4 × 1 GbE and 2 × 10 GbE |
| **Campus or data centre** | up to 1,000 | 100 | 300 | minimum | 8 cores | 16 GB | 120 GB SSD | 2 × 10 GbE |
| | | | | recommended | 12 cores, 3 GHz | 32 GB | 2 × 480 GB NVMe, mirrored | 4 × 10 GbE |

These sizes are an estimate, with room to grow. Nobody has measured BrickGate with hundreds of people yet: for the two
last rows, try it with your own traffic before you buy.

## Where the memory goes

Measured on a virtual machine with Debian 13, at rest:

| Part | Runs | Memory |
|---|---|---|
| Debian, the console and the agent | always | 400 to 450 MB in all; the console 33 MB, the agent 28 MB |
| DNS, DHCP and time | when turned on | 18, 23 and 3 MB |
| OpenVPN | when turned on | 11 MB before anybody connects |
| IPsec | when turned on | 10 MB before the first tunnel |
| WireGuard | when turned on | in the kernel, almost nothing |
| [Intrusion prevention](intrusion-prevention.md) | optional package | 110 to 560 MB; have 4 cores and 4 GB |
| Network usage ([ntopng](network-usage.md)) | optional package | 260 MB in a quiet network; it may take half of the memory |

With everything on, a quiet firewall uses about 800 MB. The rest is for the connections and for the disk cache.

**Connections.** Linux follows at most 65,536 at a time with 4 GB of memory or less, and 262,144 above that. A person with
a browser and a telephone makes 100 to 200, so go over 4 GB before 300 people. See yours, and the limit:

```bash
cat /proc/sys/net/netfilter/nf_conntrack_count /proc/sys/net/netfilter/nf_conntrack_max
```

## Speed of the VPN between offices

Measured in our lab in December 2026: a file of 40 MB between a machine behind each firewall, the middle one of five times.
The firewalls were virtual machines in VirtualBox on one desktop computer.

| Tunnel | 2 processors each, memory 4 GB and 512 MB | 4 processors and 8 GB each |
|---|---|---|
| OpenVPN | 261 Mbit/s | 260 Mbit/s |
| IPsec | 481 Mbit/s | 494 Mbit/s |
| WireGuard | 469 Mbit/s | 393 Mbit/s |

More processors and memory changed nothing for OpenVPN and IPsec. That of WireGuard went down; the computer was also used for other
things during that second measurement, so do not read more into it.

To see the tunnels without the virtual network cards, we ran both ends inside one virtual machine with 4 processors:

| Tunnel | Speed | |
|---|---|---|
| OpenVPN | 1,200 Mbit/s | one core at 98%, the others with little to do |
| WireGuard | 3,500 Mbit/s | all four cores at work |

**OpenVPN is slower because it is a program, not a part of the kernel.** Each packet goes from the kernel to the program and back,
and the program uses a single core. So a faster core helps it, and more cores do not. The encryption is not what holds it: the
same processor encrypts many times more. Its newer way inside the kernel (DCO) freed the processor in our test but was not faster
(950 Mbit/s), and needs a module that is built on the firewall, so BrickGate does not use it.

For a fast line between two offices choose [WireGuard](site-to-site-wireguard.md) or [IPsec](site-to-site-ipsec.md). For people who
work from home, OpenVPN is seldom the limit: their line is.

## Choosing the parts

- **Processor.** Rules cost little; VPN costs more. Take one with AES instructions (`grep -c aes /proc/cpuinfo` is not 0).
  OpenVPN uses one core for all its connections, so for it a fast core is better than many. WireGuard and IPsec run in the kernel.
- **Disk.** The rules are in memory, so a hard disk filters as fast as an NVMe. An SSD makes the search in the log quick, and lasts
  if it is not the cheapest: the log writes all day. NVMe is worth it with months of network usage from many hosts.
- **Network cards.** Two at least: Internet and inside. One more for servers and one for guests keep them apart; with a
  switch that knows VLANs, one card carries several networks. Cards of Intel are well supported by Debian.
- **Network usage.** It makes the firewall slower on the cards that it measures, which you notice above one or two Gbit/s:
  see [its page](network-usage.md).
- **Virtual machine.** Two virtual cards, `virtio` where there is a choice, and memory that is not shared with others.
