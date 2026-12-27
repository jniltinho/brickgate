# Tasks

## 1. Project skeleton

- [x] 1.1 Create the Go module, `main.go`, `cmd/root.go`, `cmd/version.go` and `web/embed.go` with a tracked `web/dist/.gitkeep`; `go build` works on a clean checkout and `go-astaro version` prints the version
- [x] 1.2 Create `frontend/` (Vue 3, Vite+, Tailwind 4) and the `Makefile` (`frontend`, `build`, `check`, `test`, `test-integration`); `make check build` passes and the binary serves the empty console
- [x] 1.3 Add `internal/config` (TOML + `GO_ASTARO_*`, strict keys) and `config.toml.example`; tests cover precedence and an unknown key
- [x] 1.4 Add the namespace harness (LAN, firewall and WAN in a privileged Debian 13 container); `make test-integration` passes a packet through a hand-written ruleset and blocks another
- [x] 1.5 Add a CI workflow that runs `make check test test-integration`; it is green on the first push with code

## 2. Configuration document

- [ ] 2.1 Add `internal/model` with network and service definitions, groups and references; table tests cover every type, both families, cycles, duplicate names and host bits
- [ ] 2.2 Add interfaces, routes, rules, translations, services and access settings to the document with their validation; tests cover each refusal scenario of the specs, one case each
- [ ] 2.3 Add `internal/store` (SQLite, WAL) with objects, references and revisions, on SQLite (WAL) and MariaDB; tests run on both and cover undo, where-used, concurrent edit refused and a revision written together with its objects
- [ ] 2.4 Add predefined services and the automatic definitions (Any, Internet, interface address, network, broadcast); tests cover rename and that they cannot be edited

## 3. Agent

- [ ] 3.1 Add the unix-socket server with peer check and the fixed operations; tests cover another user refused, unknown operation and invalid document
- [ ] 3.2 Add apply with check, load, verification and return to `last-good`, with atomic files; a test injects a failure at each step and compares the final state with the initial one, and another sends blocked traffic while an interface changes VLAN
- [ ] 3.3 Add the confirmation timer; integration tests cover confirm, expiry, web process killed, agent restarted while waiting, a confirmation over an old connection, a risky change through a group, a connection admitted by an undone change, an apply counter still in use, and a drop rule on the VPN port saved from the VPN
- [ ] 3.4 Add the address watcher and the DNS resolver of definitions with the stored last answer; tests cover change, failure, never resolved and TTL limits
- [ ] 3.5 Add reconciliation between database and agent; tests stop the server between each pair of steps of an apply and of an account or certificate change, and send an old account list after a newer one

## 4. Packet filter and translation

- [ ] 4.1 Render the base ruleset (default policy, established, console and shell, neighbour discovery, ICMP settings); golden files pass `nft -c`, and namespace tests cover each ICMP and console scenario
- [ ] 4.2 Render user rules with interface binding, IPv4 and IPv6, groups and the rule for the firewall's own addresses; namespace tests cover each scenario of `firewall-rules`
- [ ] 4.3 Render masquerading, SNAT, DNAT, full, 1:1 and exceptions with automatic rules; namespace tests cover each scenario of `nat-rules`, for IPv4 and IPv6, including hairpin, overlapping rules and a DNAT of every service
- [ ] 4.4 Render the advanced settings; tests cover spoofed source, invalid packets, broadcasts, and active FTP and TFTP
- [ ] 4.5 Test replacement under load (no blocked packet passes, open connection survives) and the size target (1000 rules, 5000 definitions, 5 seconds)

## 5. Interfaces and routes

- [ ] 5.1 Render networkd files for Ethernet, VLAN, additional addresses, DHCP, gateway and routes; golden files cover each type, IPv6 modes and prefix advertisement
- [ ] 5.2 Apply them, removing VLAN devices that no longer exist; checked in the lab for create, change of tag and card, delete and undo, reading the live tag each time
- [ ] 5.3 Report link, addresses, traffic and unused cards; a namespace test covers link lost and a new card
- [ ] 5.4 Test IPv6 end to end: a client configures itself from the advertisement, a rogue advertisement is ignored, and IPv6 off drops everything

## 6. OpenVPN

- [ ] 6.1 Add the certificate authority, issue and revocation in the agent; tests check that the key is root only and that an old serial is refused
- [ ] 6.2 Render the server configuration and its unit; golden files, and a test that OpenVPN of Debian 13 starts with each
- [ ] 6.3 Add the management-socket authentication, addresses, routes and throttle; integration tests with a real client cover wrong password, another account's certificate, no profile, second connection, the web process stopped, and the management socket refused to the web user
- [ ] 6.4 Add profiles, automatic rules, "name (VPN)" definitions and full tunnel; namespace tests cover each scenario, including a forged address and, captured on the client's own card, no IPv6 leak
- [ ] 6.5 Add the client file, the list of connections and ending one; a test connects with the generated file, and one ends the connection of a disabled account within ten seconds

## 7. Access and API

- [ ] 7.1 Add users, bcrypt, sessions, roles, throttling and the origin check; handler tests cover each scenario of `admin-access`, and a table test calls every route as each role
- [ ] 7.2 Add the upload of a certificate (HTTPS with a self-signed one or files of the settings exists) and the check of allowed networks in the server; tests cover a mismatched key and an outside address
- [ ] 7.3 Add the CRUD, order, where-used, revision, confirm and undo routes with `openapi.yaml`; a test compares routes and document
- [ ] 7.4 Add the refusal of changes while one is pending and of stale edits; tests cover two administrators

## 8. Logs and monitoring

- [ ] 8.1 Add the NFLOG reader, daily files, rate limit, retention by age and size; tests cover the suppressed notice and the oldest day removed first
- [ ] 8.2 Add log search and the live stream; tests cover filters, exclusion and a client that disconnects
- [ ] 8.3 Add the dashboard data, the minute samples with seven days of history, and warnings; tests cover a stopped service, a stopped agent, an unresolved name, a database out of reach and samples kept after a restart

## 9. Console

- [ ] 9.1 Add the shell of the console: sign-in, menu with search, themes, languages, pending-change bar; browser tests cover sign-in, a direct address and confirmation, a test finds texts without translation, and screenshots at 1920x1080, 2560x1440 and 3840x2160 (100% and 200%) show no overlap or horizontal scrolling
- [ ] 9.2 Add the object list, the form dialog and the object field (search, drag, create on the spot, keyboard); component tests cover each and 5000 objects
- [ ] 9.3 Add the definition, interface and route pages; browser tests create, edit, clone and delete one of each
- [ ] 9.4 Add the firewall and NAT pages with ordering, groups, automatic rules and notices; browser tests move, enable and search rules, by mouse and by keyboard
- [ ] 9.5 Add the remote access pages (server, profiles, accounts, connections); browser tests enable the server, generate a client file and end a connection
- [ ] 9.6 Add the dashboard with its Chart.js component and table view, live log, log search, changelog, users and access pages; browser tests cover period, filter, difference between revisions and undo

- [ ] 9.7 Compare each page side by side with the same page of a UTM reference machine, at the three resolutions; differences of layout are fixed or explained in `docs/console.md`

## 10. Backup

- [ ] 10.1 Add export and restore with encryption, version check, card mapping and accounts and certificate in the same undo; tests cover wrong passphrase, damaged file, newer version, other cards, SQLite to MariaDB, an old client file after a rebuild on an empty machine, no VPN key in a console backup and restore not confirmed
- [ ] 10.2 Add the daily copy with retention and the backup page; tests cover the fifteenth copy and manual copies kept

## 11. Package and lab

- [ ] 11.1 Add `setup`, interactive and from a file, with undo; tests cover refused answers and that the password reaches no log or argument
- [ ] 11.2 Add `status`, `confirm`, `rollback`, `backup`, `access reset` and `user`; tests cover each and an ordinary user refused
- [ ] 11.3 Add the `.deb` (nfpm, `make deb`), the units with sandboxing, the boot ruleset and the maintainer scripts; checked in a clean virtual machine: install changes nothing, upgrade keeps filtering, removal gives the network back
- [ ] 11.4 Add the Vagrant lab (firewall, LAN client, WAN host); `make lab` ends with the reachability check passing in both directions, over IPv4 and IPv6, and a VPN client on the WAN host reaching the LAN
- [ ] 11.5 Write `docs/` (installation, recovery, architecture, lab with an optional UTM reference machine from the user's own ISO); each documented command is run as written

## 12. Integration

- [ ] 12.1 In the lab, test boot with a pending change of interface (network and ruleset from the same revision), boot with an unusable ruleset, both processes killed, a full disk and a flood; filtering stays correct in all of them, and the console is reachable whenever its process runs
- [ ] 12.2 Build a synthetic configuration of the reference size (600 networks, 200 services, 100 rules, VLANs, dual stack) in the lab, and check the browser flows against it
- [ ] 12.3 Run a security review of the server, the agent socket and the ruleset, and fix what it finds before the first release
