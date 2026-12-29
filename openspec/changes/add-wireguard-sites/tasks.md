# Tasks

## 1. The tunnel

- [x] 1.1 In a namespace of the lab, see whether systemd-networkd accepts a `.netdev` of WireGuard without a key, and keeps what `wg syncconf` has set through a reload; write the result into decision 3
- [x] 1.2 Add the kind `wireguard_site` to `internal/model` as a `Tunnel`, with its validation; table tests cover both fields empty, a port in use by each of the others, a wrong key, the same key twice and overlapping networks
- [x] 1.3 Add `internal/render/vpn_wireguard_site.go`: device, port, configuration for `wg`; a test shows that the guards, the source check and the automatic rule come from the shared code, without a line in `ruleset.go`
- [x] 1.4 Add `internal/agent/vpn_wireguard_site.go`: key pair, following the name of the gateway, state, deletion; `System.WireGuard` and `Peers` take the device, and the remote access goes on through its own tests; a test looks for the private key in arguments, messages and answers
- [x] 1.5 Join it to `GET /api/sites` and to the restart of a tunnel, with the public key of this end, and update `openapi.yaml`; the complete backup and the warnings, from which the mail alert is sent, include it, each with a test
- [x] 1.6 End the open connections of a tunnel that goes away, and ask for a confirmation when a tunnel that is on changes, for every kind; `TestLabWireGuardSite` fails without the first

## 2. Console

- [x] 2.1 Add the page and the form with its texts in the three languages: *Public key of this end* with a button to copy it, and the state with its reasons; a browser test makes a connection, copies the key, refuses the own key, and shows each state

## 3. Proof

- [x] 3.1 Extend `TestTunnels` with WireGuard: both families, what a machine between them sees, a changed address, another connection that goes on, a power cut at each end
- [x] 3.2 Extend `TestTrafficTunnels` with either end behind a router: the table of who reaches whom, large packets, 200 seconds of silence at a router that forgets after 40 (instead of ten minutes at a usual one) and then the other end begins, and nothing in clear with the tunnel down
- [x] 3.3 Measure the three kinds of tunnel in the same lab, with the same machines, and put the numbers in `docs/hardware.md` with what they were measured on

## 4. Documentation

- [x] 4.1 Write `docs/site-to-site-wireguard.md` for two BrickGate, as the guides of OpenVPN and IPsec: architecture, order of the work, NAT, rules, trying it, what to look at when it fails; diagrams in `docs/diagrams/make.py`, pictures in `screens.spec.js`. It is followed as written in the lab
- [x] 4.2 Add WireGuard to the table that compares the kinds in `docs/site-to-site-ipsec.md`, to `docs/README.md`, `docs/architecture.md`, `docs/console.md`, the README and the site in its three languages
