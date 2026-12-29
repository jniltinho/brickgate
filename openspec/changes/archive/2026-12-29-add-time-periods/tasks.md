# Tasks

## 1. Model and occurrences

- [x] 1.1 Load a ruleset with `meta time` and an interval set in the nftables of Debian 13, in a namespace of the lab, with three time zones; the test compares what the kernel has
- [x] 1.2 Add the kind `time_period`, its class of reference and the field `period` of the rule, with validation; tests cover each refused field, a deletion in use, a clone, and a configuration of before
- [x] 1.3 Compute the occurrences for a zone and a date, merged; table tests cover midnight, whole days, both changes of summer time in two zones, an hour that does not exist, and a single period

## 2. Ruleset and agent

- [x] 2.1 Write the occurrences in the rules, and add date and zone to the facts; golden tests cover allow, drop with log, a rule for the firewall itself, and a rule without a period, whose text does not change
- [x] 2.2 Read the zone with each rendering; a test changes it without a restart, and another one shows that the ruleset is loaded once per day and the changelog stays as it was
- [x] 2.3 Report whether the clock is synchronised; a test covers both answers
- [x] 2.4 Test with packets in namespaces: a connection before, in and after a short single period, an open one at the end, and the end with the agent stopped
- [x] 2.5 Measure loading 1,000 rules over 5,000 definitions that share a period, against the limits of `add-firewall-platform`; say in `docs/recovery.md` what happens when the services stay stopped for over a week

## 3. Console

- [x] 3.1 Tell the state of the periods in `GET /api/config`, with `openapi.yaml`, and add both warnings; tests cover a period that starts, one that ends and one that is over
- [x] 3.2 Add the page and the form with weekdays, times, dates and the zone, in both languages; browser tests cover both types, a refused one and the keyboard
- [x] 3.3 Add the period to the form of the rule, with creation on the spot, and its state to the list; browser tests run with the browser in another time zone, and at the three resolutions
- [x] 3.4 Update `docs/console.md`: the page is in the table, and time periods leave the list of what is missing

## 4. Integration

- [x] 4.1 Run the whole lab and browser tests with a rule that has a period; restore a backup of before and one with periods
