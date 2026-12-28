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

Not known yet: the exact file of an account that fits our version of Snort, its size, and how many of its rules are compiled; throughput, memory, whether it runs without root, and what the community rules hold. Group 1 of the tasks answers
these and writes the results here.

## Goals / Non-Goals

**Goals:**

- Off or missing, the firewall works as before this change.
- What the filter blocks stays blocked: the engine only takes away.
- The console is reached as before in every state of the engine.

**Non-Goals:**

- Losing no packet when the engine or the configuration changes.
- Containing an engine that was taken over, unless 1.3 finds how.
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

One queue for each worker, as many as processors up to 4, fixed while an engine runs. The range without `fanout` chooses by the
addresses, the same in both directions; `fanout` would choose by processor and split a connection. Each worker gets its number as an
input of its own.

Snaplen is 65535. `fail_open` of the module is **not** used: it may turn off the reception of joined packets. A full queue is left to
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
| Three failures in ten minutes | table taken away until somebody presses *Try again* | table stays |
| The agent ends or is updated | the engine goes on; a hang is not noticed until the agent is back | the same |
| `brickgate-snort` is removed | table taken away | the same: removing it is a decision of root |

Turning the feature on with *Block*, or changing to it, waits for a confirmation like a change of an interface. The console, the remote access
and the answers of the firewall itself are `input` and `output`, which are not inspected.

**Hang.** The agent sends a test packet (decision 4) to each queue every second. An engine is hung when in 5 seconds none came back **and** *last number, minus waiting, minus
refused* did not grow. The second part keeps an engine that is only too busy. Loading a table empties the queues, which looks like answers, so a second in which the agent loaded one does not count
as growth. The numbers have 32 bits and begin again with a new queue: only differences of one owner count. The worst case is about 7 seconds. The agent ends the engine with SIGKILL: one
that hangs may not listen to anything else. The packets that waited are lost.

The agent is who watches. While it is being updated or starts again nobody does, and `bypass` does not help with a hang: systemd starts it again, and the page shows
the time without a watch afterwards.

### 3. A service with little

`brickgate-ips@.service`, started by the agent: not root, but **not without power**. It has `CAP_NET_ADMIN`, which the queue asks for and which is
also the right to change the filter; systemd cannot tell one from the other, and `IPAddressDeny=any` does not reach netlink. The rest is closed:
only `AF_UNIX` and `AF_NETLINK`, a system call filter, read-only files, half of the memory at most. Whether `MemoryDenyWriteExecute` can stay depends on
the code that LuaJIT and PCRE2 write while they run; if it has to go, the unit says why.

This is the largest risk of this change. Task 1.3 tries the way out: the engine in a network namespace, as a bridge between two pairs of virtual cards,
with the right only inside. If it holds for the traffic of the lab, it takes the place of the queue, and decisions 1 and 2 are written again before group 2.

### 4. A new engine beside the old one

New rules, new settings and a new version are used in the same way. There is no reading again by a running engine: it is asynchronous, some
settings need a restart, and its answer does not prove what is in use.

1. `snort -T` reads the new files in the closed service, with limits of memory and time. Fewer rules loaded than sent is a failure.
2. A second engine starts with the queues that are free (0-3 or 4-7).
3. The agent sends test packets over `lo`, with a packet mark that a rule in `output` sends to each new queue. One matches a rule of ours
   and must not arrive; the other must.
4. The table changes to the new queues, the files become the last good ones, and the old engine ends.

If a step fails the old one goes on, and the page shows why. Connections that are open are followed by the new engine from the middle, and **one that was blocked is forgotten**: what comes
later on it passes unless it matches again. The guide says it. For some seconds
there are two engines in memory: 1.2 measures it, and a machine with too little is told so.

### 5. Our package

`brickgate-snort` is built in CI from the published source of libdaq and Snort, by version and checksum in one file of the repository, in a clean Debian 13,
with only the module NFQ. It has the program and the licences, no rules. Beside it goes all that is needed to build it again: source, our changes and the
scripts.

Whether a binary of GPL 2 linked with OpenSSL 3 may be distributed by us is answered in 1.1 before anything is published. We are not lawyers: without a clear
answer in public sources, the change stops and the user decides.

A new version that does not work is noticed by decision 4, and the old process goes on until the machine restarts. Then the choice of decision 2 counts, and the console warns before and after. The repository keeps
the version of before, and the page gives the command to go back to it. We do not go back by ourselves: apt is of the administrator.

A job each week compares with the last release and opens an issue. *System updates* brings a new version like any other package. When the engine in use is
older than 60 days behind a newer one, the page says so.

### 6. Rules

The process without privileges fetches over HTTPS, from `www.snort.org` and the hosts of its storage by name, never a private address, 60 seconds and 50 MB at most, once a
day at a random minute. The archive is read in memory, by known names, with a limit of the size unpacked.

One package of Go checks each rule as text: complete, one line, at most 32 KB, only options and forms of values on a list. No `include`, path, Lua or compiled rule.
What does not fit is left out and counted. The console process uses it to show; **the agent uses it again on all it receives**, before it writes
anything, because it does not trust the console process. The text of a rule that passes is kept as it is: building it again could change its meaning.

**The account.** The setting is one choice: *Community* or *My account*. One source at a time, so no rule exists twice. Registered or paid is
decided by snort.org from the code; we do not ask which, and show the date of the newest rule instead of guessing. Both go through the same checks, limits and
steps as the community rules; the limits of size are per source and come from 1.5. An account's set is larger: the page shows the memory of the engine, and a set
that does not fit is refused by step 1 of decision 4, with the old one in use.

The code is a secret that snort.org takes in the address. It is in the database, in a row of its own, never in a revision, the changelog, the agent or
an answer of the API, which says only that there is one. An error of Go's HTTP client has the whole address in it, and a redirect may send it on as referrer: errors are written with our
words, and no referrer is sent. The full backup, which is encrypted, has it, as it has the second factors. The code goes only to `www.snort.org`.

Saving asks the administrator to say that they accepted the licence at snort.org and may use the rules here. We do not answer for them whether a company may use the
registered ones.

When a download is refused or fails, the last good set stays and the page warns. It does not go back to *Community* by itself: that would change what is
blocked without anybody asking. What snort.org does when a subscription ends is not known: if it goes on with the registered rules, they come into use like any new set, and the
date of the newest rule shows it.

The choice *My account* is in the product only when 1.5 was passed. Until then the page shows the community rules alone.

Nobody signs these files. Who takes snort.org over can blind the engine, or block what they want where it blocks. Hence the last good set, and a set with less than half
of the rules in use waits for an administrator.

### 7. From settings to Snort

- One configuration of ours, with `ips.mode = inline`, `default_rule_state = no`, built-in rules off, and no active answers. Of the normalizer only `tcp.ips` is on: without it Snort may judge a segment after the server confirmed it, which is too late to block.
- Which rules are on, and what they do, is only in `ips.states`, by `gid:sid`. *Only warn* is `alert`, *Block* is `block`. The action in the text of a rule never counts.
- `HOME_NET` is the protected networks of both families. `EXTERNAL_NET` is `any`, or attacks between two protected networks would not be seen. The variables of servers are `HOME_NET`.
- Groups by the beginning of the message (`SERVER-`, `MALWARE-`, `OS-`, `BROWSER-`, `PROTOCOL-`…), in the five of UTM, and of each group the rules that name the policy *balanced* in their
  metadata. The table comes from the real file (1.1).
- A rule that waits for a `flowbits` of a rule that is off cannot work: it is off too, and counted.
- Every group begins as *Only warn*, unlike in UTM.
- A changed rule does nothing when its group is off, as in UTM.
- An exception matches who opened the connection: `ct original` for the source, and the source of `ct reply` for destination and service, which is the real server also
  behind a port forwarding. Both directions match with one rule, and a connection opened the other way does not. No bit of the mark is needed. It counts at once for connections that are open.

The files in use are of the agent, so a boot needs neither the network nor the database.

### 8. Events

Snort waits for who reads its log: a pipe that is full, or a file system that is full, stops the engine and with it the network. So a small reader of ours (a command of `brickgate`, in the same
service and with none of its rights) does nothing but empty the pipe into memory, at most 10,000 events, and throws the oldest away and counts them. The agent takes them from there; the reader never waits for
the agent. If the reader ends, the service ends with it, as in decision 2.

Fields: time in seconds, `gid`, `sid`, `rev`, message, class, protocol, addresses, ports, action. No content of packets. The group comes from the set in use. `block` and `drop` are *Blocked*, `alert` is
*Warned*, and `would_…` and `cant_…` are *Not blocked*, with the reason.

Events of one minute with the same rule, addresses, protocol, port of the server and outcome are one line with a count. At most 100 lines per second and 200,000 in all, 30 days by default.

## Risks / Trade-offs

- [Who takes the engine over can change the filter] → a closed service and 1.3; off by default; the page and the guide say it.
- [Nobody updates our Snort in time] → the weekly job and the age on the page. We promise no term.
- [A false alarm blocks work] → begins only warning, exception and changed rule from an event.
- [The engine is slower than the link] → limits of 1.2; the page shows when a queue was full. A full queue drops also under *Let pass*: a slow engine is a slow link.
- [People trust it too much] → the page says that the content of TLS is not seen, and how many rules are in use.
- [Somebody pays and gets less than they think] → the page says how many rules were left out and why; the guide says to try the registered ones first.
- [We cannot test the paid rules] → tests use an archive of ours in the same form; 1.5 needs an account of the user.
- [The community rules are few] → counted in 1.1, with a least number written before it is counted.

## Migration Plan

New and off. A configuration of before gets the missing object, as with `usage`. Going back to a revision with the feature off deletes the table and stops the engine.
