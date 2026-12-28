# Tasks

## 1. Agent

- [ ] 1.1 Add start, stop and state of a capture to the agent, with the filter built from typed values; tests cover each field, refused text, limits, one at a time and the user of the process
- [ ] 1.2 Delete old files and leftovers of a killed agent; a namespace test captures IPv4, IPv6 and a VLAN and compares the file with what was sent

## 2. Console

- [ ] 2.1 Decode the headers in Go, with a fuzz test and captures cut at each byte
- [ ] 2.2 Add the routes, their description and the access log; tests cover each role
- [ ] 2.3 Add the page and the link from the firewall log, in both languages; browser tests cover filter, live list, stop and download

## 3. Terminal

- [ ] 3.1 Add `go-astaro capture` and suggest termshark in the package; checked in the lab with and without it
- [ ] 3.2 Add the page and the command to `docs/recovery.md`; each command is run as written
