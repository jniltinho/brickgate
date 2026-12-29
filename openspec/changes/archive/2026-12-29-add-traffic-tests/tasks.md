# Tasks

## 1. Machines

- [x] 1.1 Add `server` and the third card of `gate`; `make lab` starts them, and says what to do when the card is missing
- [x] 1.2 Services on every host over both families: HTTP, HTTPS, TCP on any port, UDP that says who asked; a capture that first proves that it sees; the routes of the lab on every machine

## 2. Rules and NAT

- [x] 2.1 The table, its runner and the closed half; the broken configuration makes it fail
- [x] 2.2 `lan` with NAT, also not translated towards `server`, `server` without, a published server on another port, closed until a rule opens it; IPv4 and IPv6, TCP and UDP, with the source that the other side sees
- [x] 2.3 `server` as an attacker, and forged addresses between the three networks, over both families; a ping from `server` to `lan` with the forwarding of ping on and off
- [x] 2.4 Browsing: name, HTTP, HTTPS, a large download over both families; with `LAB_INTERNET=1` a real page
- [x] 2.5 A power cut with `wan` sending all the time; the table again after it
- [x] 2.6 In the namespaces: a fragmented datagram to an open and to a closed port; a second IPv6 address of a host that a rule names
- [x] 2.7 Ports published to a machine behind NAT, over both families: same port, another one, UDP, two services, main and additional address; closed without a rule, for one source, off and on, with a connection open; masquerading beside it; from inside with DNAT and full; behind two translations; after a power cut

## 3. Tunnels

- [x] 3.1 OpenVPN from `ubuntu`, also behind a NAT: the private and the public machine, what the profile does not have, another client, the other office, the firewall itself
- [x] 3.2 Site to site with OpenVPN and with IPsec, also with `branch` behind a NAT: the same, in both directions
- [x] 3.3 Tunnels down, with a default gateway and a connection open: nothing leaves in clear, for both kinds between offices and for the clients
- [x] 3.4 40 MB in each direction and a datagram that does not fit, through each tunnel, over both families
- [x] 3.5 Each kind of VPN once with only IPv6 between its ends

## 4. Close

- [x] 4.1 Write down what was found, each as a change of its own
- [x] 4.2 `docs/lab.md`: what is proved, how to run one part, what is not proved
