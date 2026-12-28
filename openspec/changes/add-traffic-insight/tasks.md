# Tasks

## 1. Before writing code

- [ ] 1.1 Install the Community edition of the ntop repository in a clean Debian 13 virtual machine and call each operation of the design with a token; record version, licence of the package, dependencies and the answers, with invented hosts; if one is missing, change the design first
- [ ] 1.2 Measure memory, processor and lost packets with the traffic of the lab, with 2 and 4 GB of memory

## 2. Agent

- [ ] 2.1 Add the `usage` settings to the document and render the configuration and limits of ntopng; tests cover interfaces, local networks, loopback only and disabled
- [ ] 2.2 Start, stop and report the state; tests cover not installed, stopped, stuck and out of memory, with traffic flowing

## 3. Console process

- [ ] 3.1 Add the client of the fixed operations with checked answers; tests cover each, an unexpected answer, a timeout and the token absent from every output
- [ ] 3.2 Add the totals per hour, retention and deletion; tests cover restarts, a counter that begins again, the 201st host and both databases
- [ ] 3.3 Add the API routes and `openapi.yaml`, with the look at one host in the audit log

## 4. Pages

- [ ] 4.1 Add usage now, one host and history, in English and Portuguese, with charts and their tables; browser tests cover search, period, rule from a flow and ntopng absent
- [ ] 4.2 Add the feature and its state to the dashboard

## 5. Documentation

- [ ] 5.1 Write `docs/network-usage.md`: installing ntopng, sizing, what is stored and for how long
