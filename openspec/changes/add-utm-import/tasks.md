# Tasks

## 1. Reader

- [ ] 1.1 Install UTM 9.720 in VirtualBox from the user's own ISO, isolated, with an invented configuration that has one object of each type; record in `docs/utm-backup.md` the fields of NAT, masquerading, static routes, additional addresses, time periods and MAC lists, each seen in its backup
- [ ] 1.2 Add `internal/storable` with its limits; tests use files made by Perl from invented data, and a fuzz test runs ten minutes without panic or excess of memory
- [ ] 1.3 Add the allow list; a test puts a marker in every secret field of an invented backup and finds none after reading, nor in database, report and logs after an import

## 2. Import

- [ ] 2.1 Add the translation of definitions, services, groups, interfaces and routes; table tests cover each type, binding, unsupported members and unknown fields
- [ ] 2.2 Add the translation of firewall and NAT rules with order and notes; a property test checks that no enabled imported rule matches a packet the original did not
- [ ] 2.3 Add upload, preview, conflicts, card mapping, application and report to the API; tests cover each scenario, including an abandoned import, a second import and undo

## 3. Console and check

- [ ] 3.1 Add the import page; a browser test goes from upload to confirmation with the keyboard only
- [ ] 3.2 Import the backup of task 1.1 into the lab and send the same set of connections through both firewalls; every difference is explained in the report
- [ ] 3.3 Import a real backup outside the repository; numbers and order of the rules match the UTM, and nothing of it is committed
- [ ] 3.4 Write `docs/import-from-utm.md`; each step is followed as written in the lab
