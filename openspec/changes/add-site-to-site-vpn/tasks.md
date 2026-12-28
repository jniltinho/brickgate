# Tasks

## 0. OpenVPN

- [x] 0.1 Add the kind `vpn_site` with its checks, the files of both ends, their storage and the strict reader; tests cover each refusal, file modes, the complete backup and a deleted connection
- [x] 0.2 Render the device, routes and rules; golden files
- [x] 0.3 Lab with two ends over UDP and TCP: IPv4 and IPv6 in both directions, nothing in clear without a file, up and down, a forged source, an end that returns, a replaced file, no automatic rule, deleted
- [x] 0.4 Add the page with the state, and the dialogs that make and import the file

## 1. IPsec with a preshared key

- [x] 1.1 Add the kind `ipsec_connection`, the ready policies and own parameters; tests cover each refusal and the warning of a weak policy
- [x] 1.2 Render devices, routes, rules and segment size; golden files that pass `nft -c`
- [x] 1.3 Store the key, root only; run strongSwan and keep its connections as they are wanted; read the state and the reason of a failure
- [x] 1.4 Lab with two ends: IPv4 and IPv6 in both directions, nothing in clear, a transfer, a second connection that a change does not interrupt, a crash of the other end, another key, cipher and networks, identities, no fixed address, IKEv1, own parameters, both ends start, NAT
- [x] 1.5 Add the page, the dialog of the key and the state
- [x] 1.6 Add the package; checked in a clean virtual machine

## 2. What is left

- [x] 2.1 Certificates: a key pair for each connection, the certificate of the other end, and lab tests with a certificate of the remote access VPN that is refused
- [ ] 2.2 Test with a UTM 9 made from the user's own ISO in a virtual machine: IKEv1 with a key, in both directions; the settings that worked go to `docs/`
- [x] 2.4 Two machines with the package, joined with OpenVPN and with IPsec (IKEv2, IKEv1, certificates) without a restart after the installation: `TestTunnels`
- [x] 2.3 Browser tests: create a tunnel, set and replace its key, every state
