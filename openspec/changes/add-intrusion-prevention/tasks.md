# Tasks

## 1. Go or stop

Each result goes to `design.md`. A task that misses its limit stops the change, and the user decides.

- [x] 1.1 Read one community archive, by its checksum: rules by beginning of the message, class and policy, options used, `flowbits` that miss their rule. And read whether a binary with OpenSSL 3 may be distributed, with sources. Go: at least 300 rules on in at least three groups, and a clear yes on the licence. Done: 479 in five groups; no clear yes, so OpenSSL was taken out
- [x] 1.2 Build Snort and libdaq in a clean Debian 13 and measure in the lab with these rules, 2 and 4 processors, 4 GB: throughput, delay, memory with one and two engines, time to be ready. Go, with 4 processors: 500 Mbit/s forwarded, 2 ms more of delay in the middle value, 1.5 GB with two engines, ready in 60 seconds
- [x] 1.3 Write the whole unit and run it as a user with only `CAP_NET_ADMIN`; then try the namespace of decision 3. Done when both were run in the lab and the design says which one stays
- [x] 1.4 See with the real engine: a match beyond byte 1518, in fragments by IPv4 and IPv6, in joined packets, in a connection split over segments, and on another port; both directions in one queue. Done when each is recognised **and does not arrive** in a group that blocks, or the design and the page say that it does
- [x] 1.5 With a code that the user types in the lab: which file of the account fits our Snort, its size, the memory it takes, and how many rules are compiled. Done when the limits and the numbers are in the design. The code never goes into a file of the repository, a log or a chat. Until this is done *My account* is not offered, 5.2 and 7.4 wait, and the rest goes on

## 2. Rules and files

- [x] 2.1 Add the package that checks a rule; tests with the real archive (`BRICKGATE_RULES`, by hand: it is not in the repository), and a fuzz test that nothing it accepts ends its line, opens a file or adds a rule
- [x] 2.2 Add the kinds `ips` and `ips_exception` with validation; tests cover each refused field, a definition deleted in use, and a revision, a backup and a `last-good.json` of before
- [x] 2.3 Render the table for each state of decision 2; tests compare both choices, both families, exceptions and queues
- [x] 2.4 Render the configuration and `ips.states`; golden tests, and the real `snort -T` reads them in CI

## 3. Agent

- [x] 3.1 Add the unit, its user and its limits, with `postinst` and `prerm`; the lab installs, removes and purges
- [x] 3.2 Follow the states of decision 2, without holding another change back; a test for each cell of the table, with a double
- [x] 3.3 Notice one hung worker and an idle engine that hangs; the lab stops them with a signal, right after a test packet, with a full socket, and with a change of the filter every second, and measures the seconds without network
- [x] 3.4 Change engines as in decision 4; tests fail each of the four steps and find the old one in use
- [x] 3.5 Check again all that comes from the console process; tests send what 2.1 refuses straight to the socket
- [x] 3.6 Add the reader and read the events; tests cover a broken line, a flood, and a reader that ends; the lab stops the agent under a flood of events and sees the traffic go on

## 4. Package

- [x] 4.1 Build `brickgate-snort` in CI by version and checksum, with licences and all to build it again; the job installs it in a clean Debian 13 and runs `snort -V` and `snort -T`
- [x] 4.2 Publish it in the signed repository of apt; the lab installs it from there, updates it, removes it with the feature on, and updates to one that does not start, with a restart of the machine and the way back
- [x] 4.3 Add the weekly job that opens an issue for a new release; run it once by hand against an older version

## 5. Console process

- [x] 5.1 Fetch the rules; tests with a double cover another host, a private address, a wrong certificate, an archive that unpacks too large, names with `..`, an error page, and half of the rules
- [x] 5.2 Add the source *My account* and its code; tests look for the code in log, changelog, revision, `last-good.json`, errors (also of a redirect and a time that ran out), referrer and answers of the API, and cover a refused code, removing it and a full backup
- [x] 5.3 Store the events, joined by minute, with retention; tests in both databases, and two outcomes that stay apart
- [x] 5.4 Add the routes with `openapi.yaml`; tests cover the roles and each refused field
- [x] 5.5 Add the state and the warnings to the monitor and the dashboard; tests cover off, active, missing, failed, taken away, and old rules

## 6. Pages

Each in English and Portuguese, and in the list of pages of `frontend/browser/console.js`.

- [x] 6.1 Global, with the state, how to install, what it cannot see, and the source of the rules with the code; browser tests cover missing, active, failed, *Try again*, and a code that is typed, not shown again and removed
- [x] 6.2 Attack patterns, with the rules in use of each group; browser tests cover each action
- [x] 6.3 Exceptions and changed rules, in dialogs; browser tests cover adding, disabling and a number that does not exist
- [x] 6.4 Events, with search, and a new exception or a changed rule from one; browser tests cover both and an auditor

## 7. Lab and guide

- [x] 7.1 Test with a rule of the test and harmless traffic that matches it: warned, blocked, excepted, by IPv4 and IPv6, with NAT, without, and through a tunnel
- [x] 7.2 Run the whole suite of the lab with the feature on; every test of before passes
- [x] 7.3 Write `docs/intrusion-prevention.md`: what it sees and does not, size of the machine, first weeks only warning, the risks, and how to turn it off from the menu of the machine
- [x] 7.4 Write in the same guide, step by step, how to use the rules of an account: create it at snort.org, find the *oinkcode*, type it on the page, see that the rules came, change it when it leaks, and remove it; what the free and the paid ones give, what is left out, and the licence. The page links to it. Done when somebody who never saw snort.org gets the registered rules with the guide alone; no real code in text or image

## 8. Block after a quiet time

- [x] 8.1 Count each hour the time without an alarm of the groups that only warn, and let those block that were quiet for the chosen days; tests cover an alarm, an engine that failed, lost events, a group that is off, one that is set back, and that an alarm does not open the way again
- [x] 8.2 Show it in *Attack patterns*, in three languages; a browser test turns it on
