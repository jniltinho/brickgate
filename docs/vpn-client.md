# Connecting to the VPN

![The four kinds of VPN and what each one opens](diagrams/vpn.png)

There are two kinds. OpenVPN asks for a password and also passes where only TCP is open; WireGuard is faster and simpler
on a telephone, and who has the device is in. A user may have both, with the same profiles.

# OpenVPN

In the console: turn on **Remote Access › OpenVPN**, make a profile with the user and the networks that they may reach,
and create the client file of the user. It has their key: give it to them in a safe way, and only once. The user needs
the file, the name and the password.

## Ubuntu

Tested with Ubuntu 26.04 (OpenVPN 2.7), IPv4 and IPv6.

On the desktop, install the support for these files, and then import it in **Settings › Network › VPN › + › Import from
file**. Type the user name there; the password is asked when it connects.

```bash
sudo apt install network-manager-openvpn-gnome
```

The same without the desktop:

```bash
nmcli connection import type openvpn file office.ovpn
nmcli connection modify office +vpn.data username=bia
nmcli --ask connection up office
```

Or without NetworkManager, such as on a server:

```bash
sudo apt install openvpn
sudo openvpn --config office.ovpn
```

## Other systems

The file is an ordinary `.ovpn` for OpenVPN 2.6 or newer. Windows, macOS, Android and iOS have the client *OpenVPN
Connect*, which was not tested with go-astaro yet.

## When it does not connect

- **Remote Access › OpenVPN › Connections** shows who is connected, and **Management › Access log** who was refused.
- Nothing arrives: the *public name* in the settings must be an address of the firewall that the client reaches.
- Connected, and a network does not answer: it must be in the profile of the user.

# WireGuard

In the console: turn on **Remote Access › WireGuard › Settings**, see that the user has access to the VPN and a profile
(they are those of OpenVPN), and add each device in **Remote Access › WireGuard › Devices**. Its file is shown once: the
firewall keeps no copy of the key in it. A device that lost its file, or changed hands, gets another with **New file**,
and the one before stops working.

Networks of a profile that are added later work after a new file: the file says what goes through the tunnel.

## Telephone

Install the application *WireGuard*, choose **+ › Scan from QR code** and point it at the code in the console. With very
many networks the file does not fit in a code: take the file itself to the telephone, and delete it afterwards.

## Computer

On Windows and macOS, install *WireGuard* and import the file. On Debian and Ubuntu:

```bash
sudo apt install wireguard-tools resolvconf
sudo install -m 600 bia-notebook.conf /etc/wireguard/
sudo wg-quick up bia-notebook
```

`resolvconf` is only for a file with a line `DNS`. Tested with the client of Debian 13, IPv4 and IPv6; the applications
for telephones, Windows and macOS were not tested with go-astaro yet.

## When it does not connect

- **Devices** shows when each one was last heard, and from where. *Never*: nothing arrived with its key. See the public
  address and the port, which is UDP, and that nobody made a newer file.
- It worked, and stopped after the clock of the device or firewall went back: set the clock right, and make a new file
  if that is not enough. WireGuard refuses what is older than it has seen.
- WireGuard never answers a wrong key, so a closed port and a wrong file look the same from outside.
