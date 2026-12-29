# Lab

Virtual machines for VirtualBox, made with Vagrant from `bento/debian-13`. The networks between them exist only inside
VirtualBox: nothing of your computer or of your network is touched.

## To look at the console

```bash
make vm
make vm-password
```

`https://127.0.0.1:4445`, user `admin`. `make vm` again installs what you changed and keeps the configuration.

## To test the package

```bash
make lab
```

Three machines: `gate` (the firewall), `lan` (a client) and `wan` (a host of the Internet). The package is removed and
installed again, and set up from a backup with the reference configuration: 600 networks, 200 services, 100 rules, eight
VLANs, IPv4 and IPv6. Then it checks who reaches whom, in both directions and both families, and again:

- with a VPN client on `wan`;
- with a client on `lan` that takes its address, names and time from the firewall, also after each of the three programs
  refused its configuration;
- with a packet capture, during which the agent is killed;
- with both processes killed;
- after a power cut with a change of interface waiting;
- after a boot with an unusable ruleset, with and without the agent, and with a damaged configuration;
- with a full disk;
- during a flood of packets.

Two more machines are for the VPN: `branch`, a second firewall, and `ubuntu`, a computer of somebody away. The two firewalls are
joined with OpenVPN, and with IPsec by IKEv2, IKEv1 and certificates. Each time both networks reach each other over IPv4 and
IPv6 with their own addresses, a capture between them sees nothing in clear, and nothing passes after the connection is deleted. Ubuntu
connects with `openvpn` and with NetworkManager.

### The guides

`TestGuide` follows the [guide of WireGuard between two offices](site-to-site-wireguard.md) with Chrome, in the consoles of both firewalls, and looks with real packets
whether the offices reach each other, whether the Internet still goes out at each one, and whether both firewalls have to allow it. It needs `npm ci` in `frontend/`.

### Intrusion prevention

`TestIPS` needs `dist/brickgate-snort_amd64.deb` (`make dist/brickgate-snort_amd64.deb`). A harmless request that a rule of the test knows is warned about,
blocked and excepted, by IPv4 through a port forwarding, by IPv6 without NAT, and by both through a tunnel. Then the engine is
killed, stopped and flooded, its package gets another version, one that does not start, and is removed; and the community rules come
from snort.org, by the card of VirtualBox. With `LAB_IPS=1` every other test runs with the engine in between, and it must
work until the end of the test.

### Who reaches whom

`TestTraffic`, `TestForward` and `TestTrafficTunnels` send real packets and compare each answer with a table written by hand in
the test: from, to, family, port, and the address that the other side saw. `server` has public addresses on a third card of `gate`.
Every other port of a list has to stay closed, over TCP and UDP and both families, with a capture at the target that first shows
that it sees. A rule that is wider than the table is tried first, and has to be found.

- `TestTraffic`: the LAN with NAT, the server without, a server that attacks, forged addresses, ping, browsing by name, and the
  whole table again after a power cut during which `wan` never stops sending. With `LAB_INTERNET=1` also a page of the real Internet, which
  leaves this computer.
- `TestForward`: ports published to a machine behind NAT: TCP and UDP, the same port and another one, on the main address and on an
  additional one; closed until a rule opens them, for one source or for all; off and on again; from inside the LAN; after a power cut.
- `TestTrafficTunnels`: the same through OpenVPN and IPsec, with the other office and two clients behind a home router; 40 MB each way, a
  datagram that does not fit, a port published behind two translations, and only IPv6 between the ends. The tunnels are
  stopped with connections open: nothing may leave in clear, and without the rules of the guard the same packets are seen.

What it showed about published ports: a connection that is open goes on when its forward is turned off; and from inside the LAN a forward
only works with the type *full*, because with *DNAT* alone the target answers its neighbour directly.

Not proved: IPv6 of the real Internet when VirtualBox has none, ports outside of the list, speed, and the two offices with
another maker's firewall, which is `TestUTM`. The table through a tunnel with no NAT in front is not repeated: `TestTunnels` only asks for pages there.
Fragments and a second IPv6 address of a host are in the namespaces (`internal/render/lab_fragment_test.go`).

If `gate` was made before it had the third card, the test says so. Give it the card once:

```bash
cd vagrant && vagrant halt gate && vagrant up gate server
```

`LAB_DEB` names another package than the one of `make deb`.

One part alone, on machines that are on (`TestLab/...` and `TestTunnels/...`):

```bash
go test -tags=lab -count=1 -v -run TestLab/vpn ./internal/lab
```

The firewalls of the lab answer at `https://127.0.0.1:4446` and, `branch`, at `4448`; the password changes at each run and is not shown. If a test
stops half way and the machine answers nobody, go to its window in VirtualBox, sign in as `vagrant` (password
`vagrant`) and run `sudo systemctl unmask --now brickgate-agent`.

Network usage is only tested when ntopng is on `gate`. It comes from the repository of ntop, so it is installed only
when you ask for it; `vagrant destroy gate` and `vagrant up gate` give a machine without it:

```bash
cd vagrant && vagrant up gate && vagrant provision gate --provision-with ntopng
```

To turn the machines off:

```bash
cd vagrant && vagrant halt gate lan wan branch ubuntu server
```

## A UTM 9 to compare with

Optional, for who has an installation image and a licence of Sophos UTM 9. The image, the machine and its screenshots
never go into this repository. No third-party images: install your own ISO.

```bash
export ISO=$HOME/isos/asg-9.iso
```

```bash
VBoxManage createvm --name utm-reference --ostype Linux26_64 --register
```

```bash
VBoxManage modifyvm utm-reference --memory 4096 --cpus 2 --nic1 nat --nictype1 82540EM --natpf1 webadmin,tcp,127.0.0.1,4447,,4444 --nic2 intnet --intnet2 utm-reference --nictype2 82540EM --boot1 disk --boot2 dvd
```

```bash
VBoxManage createmedium disk --filename "$HOME/VirtualBox VMs/utm-reference/disk.vdi" --size 40960
```

```bash
VBoxManage storagectl utm-reference --name SATA --add sata
```

```bash
VBoxManage storageattach utm-reference --storagectl SATA --port 0 --type hdd --medium "$HOME/VirtualBox VMs/utm-reference/disk.vdi"
```

```bash
VBoxManage storageattach utm-reference --storagectl SATA --port 1 --type dvddrive --medium "$ISO"
```

```bash
VBoxManage startvm utm-reference
```

In the installer choose the first card for the administration, with the address `10.0.2.15`, netmask `255.255.255.0`
and gateway `10.0.2.2`. After the restart its WebAdmin is at `https://127.0.0.1:4447`, only from this computer. Accepting the
licence is up to you.

To compare a page, open both consoles at the same size of window; what differs, and why, is in [console.md](console.md).

### A tunnel with it

`TestUTM` joins `branch` to this UTM with IPsec, and asks for a page through the tunnel from each side. Set in the UTM, once:

1. *Interfaces*: `External` on the second card, `203.0.113.1/24`; an *Ethernet VLAN* on the same card, tag 20, `10.20.0.1/24`.
2. *Site-to-site VPN › IPsec › Policies*: the one of [console.md](console.md).
3. *Remote Gateways*: initiate connection, host `203.0.113.9`, the key, remote network `10.9.0.0/24`.
4. *Connections*: that gateway, `External`, that policy, the network of the VLAN, automatic firewall rules.

The key is made by the first run, in a file outside the repository or in `data/`, which git ignores:

```bash
UTM_KEY=$PWD/data/utm-ipsec.key go test -tags=lab -count=1 -v -run TestUTM ./internal/lab
```

`TestSideBySide` sends the same connections through this UTM and through the package with the backup of that UTM. The
machines `lan` and `server` are the inside and the outside; only the firewall between them changes. It signs in nowhere
and changes no setting of the UTM, whose first card leaves the NAT of VirtualBox for a minute, so its page does not
answer meanwhile. The addresses in the test are those of the UTM above, because a backup without the unique site data
has none.

```bash
UTM_BACKUP=file.abf go test -tags=lab -count=1 -v -run TestSideBySide ./internal/lab
```

With UTM 9.720, of 2575 questions (TCP and UDP on 51 ports, and ping) 2557 had the same answer, and so had every one that
goes through the firewall: rules of the internal network, the closed ports, the source address, and a DNAT that changes
the port. The 18 others are about the firewall itself: UTM opened its console to everyone and its DNS to the internal
network. Those two lists are not imported, and here they are closed until they are chosen. What was off in that UTM is
not compared: SNAT, full NAT, 1:1 NAT, no NAT, masquerading, and the rule with a time period. Nor is IPv6.
