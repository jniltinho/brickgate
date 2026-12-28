# Tasks

## 1. Document and API

- [x] 1.1 Add the services and the optional host fields to the document, with validation, routes and `openapi.yaml`; tests cover each refusal scenario of the spec

## 2. Services

- [x] 2.1 Render and control unbound (access, forwarders, request routes, DNSSEC, static names, cache); integration tests cover each DNS scenario, including no answer to other networks
- [x] 2.2 Render and control Kea (ranges, options, static assignments, only known hosts) and read the leases; an integration test gets an address with a real client in each scenario
- [x] 2.3 Render and control chrony; tests cover a client answered, one refused and the "not synchronised" state
- [x] 2.4 Add the three services to apply and undo; a test makes each program refuse its configuration and checks that everything returns to the last good one
- [ ] 2.5 Update the package dependencies and the change from `systemd-timesyncd` to chrony; checked in a clean virtual machine for install, upgrade and removal

## 3. Console and lab

- [x] 3.1 Add the DNS, DHCP and NTP pages; browser tests save each and turn a lease into a definition
- [x] 3.2 Make the LAN client of the lab take address, names and time from the firewall; `make lab` checks the three
