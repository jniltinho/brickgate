# Connecting a computer to the VPN

In the console: turn on **Remote Access › OpenVPN**, make a profile with the user and the networks that they may reach, and
create the client file of the user. It has their key: give it to them in a safe way, and only once. The user needs the
file, the name and the password.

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

The file is an ordinary `.ovpn` for OpenVPN 2.6 or newer. Windows, macOS, Android and iOS have the client *OpenVPN Connect*,
which was not tested with go-astaro yet.

## When it does not connect

- **Remote Access › OpenVPN › Connections** shows who is connected, and **Management › Access log** who was refused.
- Nothing arrives: the *public name* in the settings must be an address of the firewall that the client reaches.
- Connected, and a network does not answer: it must be in the profile of the user.
