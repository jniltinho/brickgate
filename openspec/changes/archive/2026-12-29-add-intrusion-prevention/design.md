# Design

## Context

Motivation: [proposal.md](proposal.md). The web process has no privilege; the agent, as root, takes typed requests over a
unix socket and keeps the services (`internal/agent/usage.go` is the closest example). `internal/render/ruleset.go`
writes the whole filter and replaces its table at every change; the hook `forward` accepts established traffic first, and a
chain of priority 10 counts what was accepted. All 32 bits of the connection mark are in use there.

Read on 28 December 2026:

| Fact | Source |
|------|--------|
| `snort`, `snort3` and `libdaq3` have no candidate in Debian 13; `suricata` is `1:7.0.10-1+deb13u4` | `apt-cache policy` in the VM |
| Snort 3.13.3.0 is of 8 December 2026, the sixth release since February; libdaq is 3.0.29 | releases in GitHub |
| Snort is GPL version 2; its `LICENSE` has no exception for OpenSSL | its repository |
| The module NFQ says `DAQ_TYPE_NO_UNPRIV`, and with it Snort refuses its own option to drop privileges | `daq_nfq.c`, `Snort::drop_privileges` |
| With `fail_open` the module sends the flags of GSO and of `fail_open` as two attributes of one type | `daq_nfq.c`, start of the queue |
| Packets arrive already put together from fragments; the module asks for a snaplen near 64 KB | `README.nfq.md` of libdaq |
| `drop` drops a packet, `block` the rest of the connection | docs.snort.org |
| Community rules: GPL version 2, every day, no account | FAQ of snort.org |
| Registered rules: free account, 30 days late. Paid: by sensor. Both are fetched with a code in the address, under a licence that forbids passing them on | FAQ, downloads and rule licence of snort.org |
| UTM: protected networks, *Drop silently* and *Drop* during a restart by default, five groups, exceptions | public manual 9.707, 8.3 |

Tried on the same day in namespaces, kernel 6.12 of Debian 13, with a small program in the place of the engine:

| What | Result |
|------|--------|
| `queue flags bypass`, nobody listens | passes |
| The program drops | nothing arrives, and the counter at priority 10 does not count it |
| The program listens and does not answer | **everything stops, also with `bypass`** |
| `delete table` and `table` of the *filter* in one load, or only `flush chain` of it | **the packets that wait in the queue of the other table are lost**: 3 waited, 0 after, 0 arrived |
| One rule is added to the filter | they stay |
| The program hangs and its socket is full | the number of the last packet goes on (20, 40, 60), 2 wait, and the rest is in the column of what the socket refused (18, 38, 58) |
| Last number, minus waiting, minus refused by the socket (`/proc/net/netfilter/nfnetlink_queue`) | is what was answered: 10 of 10 when healthy, 0 of 60 when hung |

### Results of group 1: go

28 December 2026, Snort 3.13.3.0, the community archive with SHA-256 `b50c9d4e…89ec`. The machine is a VM with 4 processors and 4 GB, and the cards are virtual (`veth`): a real machine
has cards with interrupts, and other work. The numbers say that the engine is not what limits a link of 500 Mbit/s, not what a given machine reaches.

**Rules (1.1).** 4045 rules, all `alert` and `gid` 1, 58 options, the longest has 1386 characters, no `flowbits` without its rule. Of the policy *balanced*: 499.

| Group | Beginning of the message | On |
|-------|--------------------------|----|
| Operating systems | `OS-` | 12 |
| Servers | `SERVER-` | 118 |
| Client software | `BROWSER-`, `FILE-` | 92 |
| Protocol anomaly | `PROTOCOL-` | 2 |
| Malware | `MALWARE-`, `EXPLOIT-KIT` | 255 |
| None, so off and counted | `INDICATOR-`, `POLICY-`, `PUA-`, `APP-DETECT`, `NETBIOS`, `SQL`, `X11` | 20 |

**Licence (1.1).** Snort is GPL 2 only and has no exception for OpenSSL 3, and the lists of Debian do not agree on whether that may be distributed. So the question is not answered but avoided: the package
has no OpenSSL. The few functions that Snort uses come from GnuTLS (decision 5).

**Speed (1.2).** Packets of 1500 bytes, nothing joined; the limits were 500 Mbit/s, 2 ms, 1.5 GB and 60 seconds.

| | Without | With, 4 processors | With, 2 processors |
|-|---------|--------------------|--------------------|
| TCP, eight computers | 21 Gbit/s | 2.8 Gbit/s | 0.73 Gbit/s |
| TCP between two computers | 20 Gbit/s | 1.0 Gbit/s | not measured alone |
| HTTP between two computers, large files | 1.15 GB/s | 0.12 GB/s | not measured |
| HTTP between two computers, new connections in a second | 9962 | 1239 | not measured |
| New connection at 500 Mbit/s, middle value | 0.03 ms | 0.07 ms | 0.12 ms |
| The same with all of it in one queue | 0.04 ms | 0.30 ms | 1.5 ms |

One engine took 110 to 170 MB with these packets and 557 MB with joined ones at 30 Gbit/s; two engines, 250 MB. Ready 0.2 seconds after its start, `snort -T` in 0.1. The least machine that we recommend: 4 processors
and 4 GB; with 2 processors, links up to 300 Mbit/s.

**Failure (1.2).** Longest silence for who sends a packet each 5 ms: engine killed, 15 ms; stopped, 15 ms; hung and ended after 1.5 seconds, 1.5 seconds; change to a second engine at 500 Mbit/s, 10 ms, with the open connections going on.
With `fail_open` packets are no longer joined and one connection falls from 8.5 to 1.1 Gbit/s.

**Rights (1.3).** It runs under a user of its own, with `CAP_NET_ADMIN` alone and everything of decision 3 closed. Two things were needed: `jit.off()` at the beginning of our configuration, or `MemoryDenyWriteExecute` ends it with a
signal; and one line of Snort changed, because it wants a raw socket for answers that we never send.

**What is recognised (1.4).** 52 cases by IPv4 and IPv6. Blocked, and the server did not get it: in one packet, at byte 4000 and 60000 of joined ones, in fragments of UDP, in an address of HTTP on the port 80 and on others, encoded, cut in
segments and byte by byte, in the body of HTTP, and all that follows on that connection. **Not blocked: something cut over several segments in a protocol that Snort does not know.** It arrives. Four settings of the
reassembly were tried and do not change it. The page says it.

**The file of an account (1.5).** `snortrules-snapshot-3900.tar.gz`, the newest that snort.org lists for Snort 3, works with 3.13.3.0; of it, `rules/snort3-*.rules`. Free account, December 2026:

| | |
|---|---|
| Packed, unpacked | 14.2 MB, 56 MB; the text of the rules 26 MB |
| Rules in text | 48,060, of which 47,896 pass the check |
| Compiled rules, in `so_rules` | about 4,700, never used |
| In use, every group on | 9,673: clients 4,671, malware 3,115, servers 1,199, systems 637, protocols 26 (counted before the last options were allowed) |
| Ready | 0.5 s |
| Memory, four queues, no traffic | 226 MB with one engine, 440 MB with two |
| If all of them were in use | 1.3 GB with two engines, ready in 2.5 s |

It fits the limits of the community rules, 50 MB packed and 80 MB unpacked, so there is one limit for both. `Talos_LightSPD.tar.gz`, 169 MB, is for many versions of Snort and is not needed.
Not seen: these rules with real traffic, and a paid subscription.

## Goals / Non-Goals

**Goals:**

- Off or missing, the firewall works as before this change.
- What the filter blocks stays blocked: the engine only takes away.
- The console is reached as before in every state of the engine.

**Non-Goals:**

- Losing no packet when the engine or the configuration changes.
- Containing an engine that was taken over: see decision 3.
- An interface for several engines. There is one.

## Decisions

### 1. After the filter, in a table of its own

A base chain on `forward` with priority 5: after the filter (0), before the counter of what was allowed (10). Only what the filter
accepted arrives, new or established, with the real addresses of inside. An accepted packet goes on at the next chain.

```
table inet brickgate_ips {
  chain inspect {
    type filter hook forward priority 5; policy accept;
    <exceptions> accept
    ip saddr @home4 queue flags bypass to 0-3
    ip daddr @home4 queue flags bypass to 0-3
    ip6 saddr @home6 queue flags bypass to 0-3
    ip6 daddr @home6 queue flags bypass to 0-3
  }
}
```

The table of its own makes turning the feature off one deletion. It does not keep waiting packets when the filter changes: that loss was
measured and is accepted, because the queue is nearly empty in normal work and TCP repeats.

One queue for each worker, as many as processors up to 4, fixed while an engine runs. The range without `fanout` chooses by both
addresses and the protocol, the same in both directions; `fanout` would choose by processor and split a connection. So all TCP between two computers is
in one queue, about 1 Gbit/s at most in 1.2. Each worker gets its number with an `-i` of its own.

Snaplen is 65535. `fail_open` of the module is **not** used: it turns off the reception of joined packets, see 1.2. A full queue is left to
the kernel, which drops, as any link that is too slow does. The page shows when a queue was full.

Rejected: a copy of the packets, which can warn but not drop; a queue in the chain of the filter, where an accepted packet would leave
before the rules that follow.

### 2. States

The administrator chooses what happens while the engine does not work: *Let pass* (default) or *Block*. UTM has *Drop* by default; here an
engine that fails at night must not take a network down.

| State | *Let pass* | *Block* |
|-------|------------|---------|
| Off, or the engine not installed | no table | no table; the console warns if it is on |
| Boot, starting | no table until it is ready | table with `drop` in the place of `queue`, from the file loaded at boot |
| Ready | `queue flags bypass` | `queue` |
| It ended | passes by `bypass`; started again | stops; started again |
| It hangs | ended within 10 seconds while the agent runs, then as above | the same |
| Three failures in ten minutes | table taken away until somebody presses *Try again*, or another version is installed | table stays |
| The agent ends or is updated | the engine goes on; a hang is not noticed until the agent is back | the same |
| `brickgate-snort` is removed | table taken away | the same: removing it is a decision of root |

Turning the feature on with *Block*, or changing to it, waits for a confirmation like a change of an interface. The console, the remote access
and the answers of the firewall itself are `input` and `output`, which are not inspected.

**Hang.** The agent sends a test packet (decision 4) to each queue every second. An engine is hung when in 5 seconds none came back **and** *last number, minus waiting, minus
refused* did not grow. The second part keeps an engine that is only too busy. Loading a table empties the queues, which looks like work, so a second in which the generation number of nftables changed, whoever loaded one, does not count
as growth. The numbers have 32 bits and begin again with a new queue: only differences of one owner count. The worst case is about 7 seconds. The agent ends the engine with SIGKILL: one
that hangs may not listen to anything else. The packets that waited are lost.

The agent is who watches. While it is being updated or starts again nobody does, and `bypass` does not help with a hang: systemd starts the agent again, and the page shows
the time without a watch afterwards.

### 3. A service with little

`brickgate-ips@.service`, started by the agent: not root, but **not without power**. It has `CAP_NET_ADMIN`, which the queue asks for and which is
also the right to change the filter; systemd cannot tell one from the other, and `IPAddressDeny=any` does not reach netlink. The rest is closed:
only `AF_UNIX` and `AF_NETLINK`, a system call filter, read-only files, half of the memory at most. `MemoryDenyWriteExecute` stays, with
`jit.off()` in our configuration.

This is the largest risk of this change. Task 1.3 tried the way out: the engine in a network namespace, as a bridge between two pairs of virtual cards,
with the right only inside. It recognised the same and could not reach the filter outside. But each packet then crosses the firewall twice, and the first time fixes the translation of the connection: with masquerading
the server saw the address of inside. It would need a conntrack zone for each half, and with it another way to write every NAT rule, counter and mark. **The queue stays.**

### 4. A new engine beside the old one

New rules, new settings and a new version are used in the same way. There is no reading again by a running engine: it is asynchronous, some
settings need a restart, and its answer does not prove what is in use.

0. Success is never read from the exit code: Snort ends with 0 also when it cannot open a queue.
1. `snort -T` reads the new files in the closed service, with limits of memory and time. Fewer rules loaded than sent is a failure.
2. A second engine starts with the queues that are free (0-3 or 4-7), and all of them have an owner in `/proc/net/netfilter/nfnetlink_queue`.
3. The agent sends test packets over `lo`, with a packet mark that a rule in `output` sends to each new queue. One matches a rule of ours
   and must not arrive; the other must. They have sockets of their own, because an engine that blocks a packet blocks its connection, and a table of their own.
4. The table changes to the new queues, the files become the last good ones, and the old engine ends.

If a step fails the old one goes on, and the page shows why. Connections that are open are followed by the new engine from the middle, and **one that was blocked is forgotten**: what comes
later on it passes unless it matches again. The guide says it. For some seconds
there are two engines in memory, 250 MB with the community rules; a machine with too little is told so.

### 5. Our package

`brickgate-snort` is built in CI from the published source of libdaq and Snort, by version and checksum in one file of the repository, in a clean Debian 13,
with only the module NFQ. It has the program and the licences, no rules. Beside it, in `apt/source/` of the site, goes all that is needed to build it again: source, our changes and the
scripts. A version is built once: the next publication takes it, checked by our signature, from the repository itself, and keeps the one before it.

`packaging/snort/patch.py` makes our three changes and stops the build when one no longer fits: digests and the like go to GnuTLS through a header, certificates of TLS are read by GnuTLS, and there is no raw socket. GnuTLS may refuse a
damaged certificate that OpenSSL reads; then its name is not in what the rules see. The rest that the package needs is under BSD, MIT or LGPL terms. We are not lawyers.

A new version that does not work is noticed by decision 4, and the old process goes on until the machine restarts. Then the choice of decision 2 counts, and the console warns before and after. The repository keeps
the version of before, and the page gives the command to go back to it. We do not go back by ourselves: apt is of the administrator.

A job each week compares with the last release and opens an issue. *System updates* brings a new version like any other package. When the engine in use is
older than 60 days behind a newer one, the page says so.

### 6. Rules

The process without privileges fetches over HTTPS, from `www.snort.org` and the hosts of its storage by name, never a private address, 2 minutes and 50 MB at most, once a
day at a random minute. The archive is read in memory, by known names, with a limit of the size unpacked.

One package of Go checks each rule as text: complete, one line, at most 32 KB, only options and forms of values on a list. No `include`, path, Lua or compiled rule.
What does not fit is left out and counted. The console process uses it to show; **the agent uses it again on all it receives**, before it writes
anything, because it does not trust the console process. The text of a rule that passes is kept as it is: building it again could change its meaning.

**The account.** The setting is one choice: *Community* or *My account*. One source at a time, so no rule exists twice. Registered or paid is
decided by snort.org from the code; we do not ask which, and show the date on which snort.org packed the files instead of guessing. Both go through the same checks, limits and
steps as the community rules; the limits of size are the same (1.5). An account's set is larger: the page shows the memory of the engine, and a set
that does not fit is refused by step 1 of decision 4, with the old one in use.

The code is a secret that snort.org takes in the address. It is in the database, in a row of its own, never in a revision, the changelog, the agent or
an answer of the API, which says only that there is one. An error of Go's HTTP client has the whole address in it, and a redirect may send it on as referrer: errors are written with our
words, and no referrer is sent. The full backup, which is encrypted, has it, as it has the second factors. The code goes only to `www.snort.org`.

Saving asks the administrator to say that they accepted the licence at snort.org and may use the rules here. We do not answer for them whether a company may use the
registered ones.

When a download is refused or fails, the last good set stays and the page warns. It does not go back to *Community* by itself: that would change what is
blocked without anybody asking. What snort.org does when a subscription ends is not known: if it goes on with the registered rules, they come into use like any new set, and the
date of the files does not show it: those of a free account were six days old.

An earlier revision or a backup without the code may bring *My account* back: it is not refused, and the page says that the code is missing.

1.5 was passed, so *My account* is offered.

Nobody signs these files. Who takes snort.org over can blind the engine, or block what they want where it blocks. Hence the last good set, and a set with less than half
of the rules in use waits for an administrator.

### 7. From settings to Snort

- One configuration of ours, with `ips.mode = inline`, `default_rule_state = no`, built-in rules off, and no active answers. Of the normalizer only `tcp.ips` is on: without it Snort may judge a segment after the server confirmed it, which is too late to block.
- The file of rules has only those that are on: one that is off cannot make the engine refuse the set. What they do is only in `ips.states`, by `gid:sid`, written in the configuration itself: it takes no file. *Only warn* is `alert`, *Block* is `block`. The action in the text of a rule never counts.
- `HOME_NET` is the protected networks of both families. They cannot be every address, nor a name: its address changes by itself, and each change would need a new engine. `EXTERNAL_NET` is `any`, or attacks between two protected networks would not be seen. The variables of servers are `HOME_NET`.
- Groups by the beginning of the message (`SERVER-`, `MALWARE-`, `OS-`, `BROWSER-`, `PROTOCOL-`…), in the five of UTM, and of each group the rules that name the policy *balanced* in their
  metadata. The table is in the results of 1.1.
- A rule that only sets a `flowbits` for others never blocks.
- A rule that waits for a `flowbits` of a rule that is off cannot work: it is off too, and counted.
- Every group begins as *Only warn*, unlike in UTM.
- *Block by itself* is of the console process: it has the events. It counts by the hour and changes the group like an administrator does, as *system*, so the agent has nothing new and the changelog has it. It goes only one way: an alarm that set a group back to *Only warn* would let an attack open the way for itself. Known limit: a network without traffic is quiet too.
- A changed rule does nothing when its group is off, as in UTM.
- An exception matches who opened the connection: `ct original` for the source, and the source of `ct reply` for destination and service, which is the real server also
  behind a port forwarding. For a ping the connection has type and code in the place of a port. A definition bound to an interface gives one rule for each direction. Both directions match with one rule, and a connection opened the other way does not. No bit of the mark is needed. It counts at once for connections that are open.

The files in use are of the agent, so a boot needs neither the network nor the database.

### 8. Events

Snort waits for who reads its log: a pipe that is full, or a file system that is full, stops the engine and with it the network. So a small reader of ours (a command of `brickgate`, in the same
service and with none of its rights) does nothing but empty the pipe into memory, at most 10,000 events, and throws the oldest away and counts them. The agent takes them from there; the reader never waits for
the agent. If the reader ends, the service ends with it, as in decision 2.

Fields: time in seconds, `gid`, `sid`, `rev`, message, class, protocol, addresses, ports, action. No content of packets. The group comes from the set in use. `block` and `drop` are *Blocked*, `allow` (what Snort writes for a rule that only alerts) is
*Warned*, and `would_…` and `cant_…` are *Not blocked*, with the reason.

Events of one minute with the same rule, addresses, protocol, port of the server and outcome are one line with a count. At most 100 lines per second and 200,000 in all, 30 days by default.

The output of Snort is set to be written line by line: into a pipe the C library waits for 4 kB, and an event would wait for the next ones.

### Results of group 3

In the lab, with a connection each tenth of a second from outside, and the longest time without an answer:

| | *Let pass* | *Block* |
|---|---|---|
| The engine is killed | 0.1 s | 5.8 s |
| It is stopped with a signal | 5.7 s | 9.3 s |
| … right after a test packet | 7.2 s | 8.6 s |
| … with a full queue | 5.9 s | 9.9 s |
| … with a change of the filter each second | 7.1 s | 8.2 s |

## Risks / Trade-offs

- [Who takes the engine over can change the filter] → a closed service and 1.3; off by default; the page and the guide say it.
- [Nobody updates our Snort in time] → the weekly job and the age on the page. We promise no term.
- [A false alarm blocks work] → begins only warning, exception and changed rule from an event.
- [The engine is slower than the link] → limits of 1.2; the page shows when a queue was full. A full queue drops also under *Let pass*: a slow engine is a slow link.
- [People trust it too much] → the page says that the content of TLS is not seen, and how many rules are in use.
- [Somebody pays and gets less than they think] → the page says how many rules were left out and why; the guide says to try the registered ones first.
- [We cannot test the paid rules] → tests use an archive of ours in the same form; 1.5 needs an account of the user.
- [The community rules are few: 479 in use, and 2 of them for protocols] → the page shows the number of each group; *My account* has more.
- [An attack cut in pieces in an unknown protocol passes] → the page says it; the filter should not allow such ports from outside.

## Migration Plan

New and off. A configuration of before gets the missing object, as with `usage`. Going back to a revision with the feature off deletes the table and stops the engine.
