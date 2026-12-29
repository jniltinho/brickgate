# Tasks

## 1. Before writing code

In a clean Debian 13 virtual machine, never on a firewall in use, with invented hosts. The answers are written in
`design.md`; if one is not as it says, the design is changed first.

- [x] 1.1 Install `ntopng` from the stable repository as decision 2 says; record version, licence files, packages, size, services and open ports, and what differs with the recommended packages
- [x] 1.2 Call each operation of decision 1 with the token of an unprivileged user, on ntopng without a licence key; keep one answer of each as a test file; check a wrong token, names of applications in two parts, and turning the series off
- [x] 1.3 Run it by the two units of decisions 4 and 5: without root, `CAP_NET_RAW` only, Redis by its socket, `not vlan` on a card with a VLAN; record which protections have to go
- [x] 1.4 Measure memory, processor, lost packets and forwarded throughput with 2 and 4 GB, with and without capture, also with 1,000 local hosts, and the time and size of `custom_data`; set the limits from that

## 2. Model and files

- [x] 2.1 Add the settings kind `usage` in `internal/model`, with validation (an interface when enabled, at most 8, each enabled, 1 to 365 days) and the warning for an interface with the default gateway; tests cover each refused field and an interface deleted in use
- [x] 2.2 Add the missing object when a document is decoded; tests cover a revision, a backup and a `last-good.json` of before, and that the changelog has no entry about it
- [x] 2.3 Render the configuration of ntopng; golden tests cover two interfaces, a VLAN, DHCP, IPv6, a network behind an internal router, both sizes of memory, and disabled

## 3. Package and agent

- [x] 3.1 Add the two units, the drop-in for `ntopng.service` and the system user, with `postinst`, `prerm` and `postrm`; the lab installs, removes and purges with and without ntopng
- [x] 3.2 Add to `System` the writing of the file, start, stop and state of the service, with `Linux` and the machines of the tests in `internal/agent` and `internal/browser`
- [x] 3.3 Follow the configuration in `internal/agent/usage.go`, without holding a change back; tests cover not installed, disabled, a changed address, and a change applied while ntopng fails
- [x] 3.4 Write users, token and "no series" in Redis before each start; tests with a double of Redis cover a start again with another token, a series of a host found, and the token absent from log, revision and `last-good.json`
- [x] 3.5 Notice and restart one that does not answer; tests cover stuck, memory at its end, and the least time between two restarts
- [x] 3.6 Add `GET /usage` to the socket, with state, version and token, and its method in `agent.Client` and `service.Agent`

## 4. Console process

- [x] 4.1 Add `internal/ntopng` with the fixed operations; tests with the answers of 1.2 cover each one, an unexpected answer, one too large, a redirect, a timeout, a name with markup, and the token absent from every error
- [x] 4.2 Compute usage now from two readings, one for all browsers, with the names of the definitions; tests cover a counter that begins again and nobody looking
- [x] 4.3 Add up the hour of now, read back after a restart; tests cover a restart of either process, a host that comes back, a flow between two local hosts, the 201st host, the 21st application and a zone with half hours
- [x] 4.4 Add the table to `internal/store`, with replacing an hour, reading, retention in small parts and deletion of a host; tests in both databases, a deletion while the hour is written, a year of rows, and none written with a full disk
- [x] 4.5 Add the routes for the state, usage now, flows, one host and history, and the deletion, with `openapi.yaml`; tests cover the roles, each refused parameter, and an operation not foreseen
- [x] 4.6 Record the look at one host in the access log before it is answered; tests cover a log that cannot be written, its page, both filters, a refreshing page, and the header of background requests
- [x] 4.7 Add the feature and its warnings to the monitor; tests cover off, active, not installed, failed and not understood

## 5. Pages

Each in English and Portuguese, in `menu.js`, `main.js` and the list of pages of `frontend/browser/console.js`; browser
tests at the sizes of the others. The double of ntopng in `internal/browser` serves the answers of 1.2.

- [x] 5.1 Settings: switch, interfaces, days, and the state with how to install; browser tests cover ntopng absent
- [x] 5.2 Usage now: applications, hosts and flows, with interface, search and direction; browser tests cover search, a name with markup, and an auditor
- [x] 5.3 One host: applications, flows, alerts and history, with `TimeChart.vue` and its table
- [x] 5.4 History: day, week, month or chosen days, by host or application, in the time zone of the firewall also in a browser of another one, and deletion of a host with confirmation
- [x] 5.5 Read the fields of the log search from the address of the page, and link to it from host and flow
- [x] 5.6 Open a new rule from a flow, creating the missing definitions first; browser tests cover both known, both missing, and leaving without saving
- [x] 5.7 Flag and name of the country of hosts outside, from the list that ntopng brings; the drawings are in the console, and nobody is asked

## 6. Lab and documentation

- [x] 6.1 Add ntopng to the machine `gate` when asked for, with the memory it needs, and test in `internal/lab`: ports closed from both networks with a rule that allows everything, a download seen within 15 seconds, and traffic while ntopng is stopped, stuck and out of memory
- [x] 6.2 Write `docs/network-usage.md`: installing and updating ntopng, sizing, what is stored, for how long and who sees it, informing the people of the network, and removing it; update `docs/console.md`, `docs/architecture.md` and `docs/recovery.md`
