# Tasks

## 1. Model and ruleset

- [x] 1.1 Load the sets and a chain of the design in Debian 13 with its own kernel (the virtual machine of `make vm`), and verify that the eleventh connection of an address is dropped and that the memory is near the 4 MB and 31 MB of the design
- [x] 1.2 Add `limit` to `Rule` and `NAT` with validation; unit tests cover both ends of the range, a drop and a reject rule, each type of translation, the automatic rule off, only UDP, TCP with UDP, *Any*, and a configuration of before
- [x] 1.3 Write the sets and the chains for rules and translations; golden tests cover a rule with and without logging, one with a period, a DNAT, a full NAT and a 1:1 NAT, and show that the text without limits does not change
- [x] 1.4 Write the limit in `render.VPNEntrance`; `TestVPNEntrance` covers adding, lowering and removing only the limit, in a rule, in a translation for the port of OpenVPN over TCP and in one from another port to it, also turning that one off, and a limit for another port, which does not wait
- [x] 1.5 Describe the field in `openapi.yaml`, in the same commit as 1.2, and verify that the test of the document passes

## 2. Real packets

- [x] 2.1 Test firewall rules in the lab: over the limit, another source, two services, two rules, a wider rule below, an exception above, an open connection, invalid packets with `block_invalid` off, a pause, and one minute of attempts
- [x] 2.2 Test translations in the lab: DNAT, full NAT with two clients, 1:1, the office in an unlimited translation above, one to the DNS port of the firewall from a network that may use its DNS, and a limited firewall rule under a SNAT and a 1:1 NAT of the source with the automatic rule on and off
- [x] 2.3 Test IPv6 in the lab: two addresses of a /64, and another /64
- [x] 2.4 Test in the lab that UDP without an answer passes, that the console answers a source over the limit, that a full set accepts, and that the log has a dropped entry with the ID of the rule although the rule does not log
- [x] 2.5 Give a limit to all rules of `TestLabSize` and verify that it still loads within its 5 seconds

## 3. Console and guides

- [x] 3.1 Add the field to both forms, hidden and cleared where it does not apply, with the hint about shared addresses and TCP, and the limit in both lists, in the three languages; browser tests cover setting, clearing, changing the action to drop, and turning the automatic rule off
- [x] 3.2 Verify in a browser test that a dropped entry of the log leads to the limited rule, and to the limited translation
- [x] 3.3 Say in the hint of *Log the connections*, and in the empty search of the log, that what a limit drops is logged always, in the three languages; verify with a browser test
- [x] 3.4 Explain the limit in `docs/first-steps.md` where a server is published, and in `docs/how-it-decides.md`, with what it does not protect from, how to exempt an office, what is allowed before the rules, and the downgrade in `docs/installation.md`; verify the steps in the console

## 4. Integration

- [x] 4.1 Run `make check test test-integration test-browser`, and verify that a backup of before and one with limits are restored
