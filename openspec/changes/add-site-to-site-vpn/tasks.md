# Tasks

## 0. OpenVPN

- [x] 0.1 Add the kind `vpn_site` with its checks, the files of both ends, their storage and the strict reader; tests cover each refusal, file modes, the complete backup and a deleted connection
- [x] 0.2 Render the device, routes and rules; golden files
- [x] 0.3 Lab with two ends over UDP and TCP: IPv4 and IPv6 in both directions, nothing in clear without a file, up and down, a forged source, an end that returns, a replaced file, no automatic rule, deleted
- [x] 0.4 Add the page with the state, and the dialogs that make and import the file

## 1. Document and API

- [ ] 1.1 Add the three kinds, and the predefined policies to the document; tests cover each refusal of the spec
- [ ] 1.2 Add the routes of keys and status and `openapi.yaml`; a test searches every answer, revision and log for the key

## 2. Agent

- [ ] 2.1 Store the keys and the authority of IPsec, root only; tests cover file modes, a key replaced, deleted and missing after an undo
- [ ] 2.2 Render devices, routes and `swanctl` files; golden files for IKEv2, IKEv1, key, certificate, several networks and IPv6 inside IPv4, each loaded by strongSwan of Debian 13
- [ ] 2.3 Render the rules (ports, automatic rule, MSS, source check); golden files pass `nft -c`
- [ ] 2.4 Load, undo and read the state; a test makes strongSwan refuse a file and checks that the last good configuration returns, and one changes a connection during a transfer of another

## 3. Lab

- [ ] 3.1 Add a second gateway with strongSwan to the network lab; tests cover each scenario of the spec, with a capture on the Internet side that shows nothing in clear with the tunnel up, down and during a change
- [ ] 3.2 Test with a UTM 9 made from the user's own ISO in a virtual machine: IKEv1 with a key, in both directions; the settings that worked go to `docs/`

## 4. Console

- [ ] 4.1 Add the pages of connections, gateways and policies, with a key field that is only written; browser tests create a tunnel and replace its key
- [ ] 4.2 Add the status page; browser tests cover up, partly up, down with a reason, connect and disconnect

## 5. Package

- [ ] 5.1 Add the packages and the unit order; checked in a clean virtual machine: strongSwan stays stopped until the first connection, and the tunnels return after a restart
