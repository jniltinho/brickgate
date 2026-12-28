# Tasks


## 1. Agent

- [ ] 1.1 Decide between netlink and `wg syncconf`, with the reasons in the design
- [ ] 1.2 Make interface, key and devices, and take them away; tests cover a killed agent and leftovers
- [ ] 1.3 Render the rules of the devices; a namespace test connects two devices with different profiles, over IPv4 and IPv6, inside and outside of the tunnel
- [ ] 1.4 Close the devices of an account at once; a namespace test with an open connection

## 2. Console

- [ ] 2.1 Add devices, their file and state, with routes and descriptions; tests cover each role and that no private key is stored
- [ ] 2.2 Add the page with the QR code, in both languages; browser tests add, replace and remove a device
- [ ] 2.3 Write the guide, for telephone and computer, and test with the client of Debian in the lab
