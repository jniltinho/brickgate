# Proposal

## Why

When a connection fails, the firewall log says whether a rule let it pass, not whether the packet arrived, was answered
or left translated. The answer is in the packets. Today that needs SSH, tcpdump, and copying files around.
[termshark](https://github.com/gcla/termshark) shows a capture in a terminal in the way of Wireshark, and deserves a
place here, but a terminal program does not fit in a web page.

## What Changes

- New page *Support › Packet capture*: choose interface, addresses, protocol and port from the definitions, start, see
  the packets as they come, stop, and download the file for Wireshark.
- New command `brickgate capture`, for who is at the machine or on SSH: it opens a capture of the console, or a live
  one, in termshark, with the interface named as in the console.
- From a line of the firewall log, a click opens the page with its addresses and port filled in.
- termshark is optional: the package suggests it, and the page works without it.
- Depends on `add-firewall-platform`.
- Out of scope: a terminal inside the browser, permanent recording, decryption, and Wireshark's dissectors in the console.

## Capabilities

### New Capabilities

- `packet-capture`: short captures of the traffic of an interface, limited in time and size, for diagnosis.

### Modified Capabilities

None.

## Impact

- termshark 2.4.0 is a package of Debian 13 (MIT licence) and needs `tshark`. Its last release is of 2022 and its last
  change of 2024: a reason to suggest it and not to depend on it.
- `tcpdump` becomes a dependency of the package (1.3 MB).
- New operations of the agent, new API routes with their description, one page, one command.
- A capture has personal data and possibly passwords of protocols without encryption: administrators only, recorded in
  the access log, and deleted after a day.
