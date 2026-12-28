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

One part alone, on machines that are on:

```bash
go test -tags=lab -count=1 -v -run TestLab/vpn ./internal/lab
```

The firewall of the lab answers at `https://127.0.0.1:4446`; the password changes at each run and is not shown. If a test
stops half way and the machine answers nobody, go to its window in VirtualBox, sign in as `vagrant` (password
`vagrant`) and run `sudo systemctl unmask --now go-astaro-agent`.

Network usage is only tested when ntopng is on `gate`. It comes from the repository of ntop, so it is installed only
when you ask for it; `vagrant destroy gate` and `vagrant up gate` give a machine without it:

```bash
cd vagrant && vagrant up gate && vagrant provision gate --provision-with ntopng
```

To turn the machines off:

```bash
cd vagrant && vagrant halt gate lan wan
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
