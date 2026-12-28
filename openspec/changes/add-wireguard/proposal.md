# Proposal


## Why

WireGuard is in the kernel of Debian, uses the battery of a telephone little, and changes networks without connecting
again. UTM 9 never had it; OPNsense does. For telephones and for who works outside every day it is the better remote
access, beside OpenVPN, which also passes where only TCP 443 is open.

## What Changes

- New page *Remote Access › WireGuard*: address, port and pool of the server, and the devices of each account.
- An administrator adds a device to an account and gets its file, and a QR code for a telephone, once.
- The profiles of the remote access decide what each account reaches, for OpenVPN and WireGuard in the same way.
- The page shows each device with its last handshake, address and traffic.
- Depends on `add-firewall-platform`.
- Out of scope: tunnels between sites, a password at each connection (WireGuard has none), and a portal for users.

## Capabilities

### New Capabilities

- `wireguard-access`: remote access with WireGuard for the accounts of the firewall.

### Modified Capabilities

None.

## Impact

- A second public UDP port while it is on.
- A device is known by its key only: a stolen telephone enters until its device is removed.
- A dependency in Go to configure the kernel, or the package `wireguard-tools`.
