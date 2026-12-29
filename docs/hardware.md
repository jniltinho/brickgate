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
