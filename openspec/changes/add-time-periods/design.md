# Design

## Context

Motivation: [proposal.md](proposal.md). The agent renders the whole ruleset from the configuration and from facts of the
machine (addresses, names, VPN accounts). `Agent.Refresh` renders again every two seconds and loads the result only when
the text is another one; this is not a new revision, and established connections survive it. Access to the console and
SSH stands before every rule of the user.

## Goals / Non-Goals

**Goals:** right across time zones and summer time; enforced by the kernel, also with the agent stopped; no new timer.

**Non-Goals:** ending open connections; precision under one second.

## Decisions

### 1. Instants, not hours of the day

nftables can match `meta hour` and `meta day`, but they do not know time zones. Checked with nftables 1.1.6 in an empty
network namespace: the same `meta hour "08:00"-"18:00"` becomes other numbers in the kernel in UTC, São Paulo and
Berlin, because `nft` applies the offset of the moment of loading, while `meta day "Monday"` stays the same number. After
a change to summer time the hours are off by one until the next load, and near midnight weekday and hour can disagree.

So Go computes the occurrences with the zone and writes them as seconds since 1970:

```
meta time { 1798444800-1798480800, 1798531200-1798567200 } <match of the rule> <verdict>
```

The same check gave identical numbers in the three zones. Overlapping and touching occurrences are merged, since an
interval set does not take conflicting ones.

Alternatives: only the active rules in the ruleset, loaded again at each start and end — with the agent stopped, an allow
rule would stay open after its period; `meta hour` with a load at each change of the offset — two mechanisms and still the
problem of the weekday.

### 2. Nine days ahead, rendered by the refresh that exists

`render.Facts` gets the date and the zone. The renderer writes the occurrences from yesterday (one may have started then
and go over midnight) to eight days ahead. The text depends on the local date and not on the time, so `Refresh` loads it
about once a day. If the agent stays stopped, the kernel is right for at least seven days; after that a rule with a
recurring period matches nothing. That closes allow rules and also loosens drop rules, and is written in
`docs/recovery.md`. A single period is written whole.

A rule whose period has no occurrence in this time is left out of the ruleset.

### 3. The zone is read, not remembered

A Go process reads its local zone once, at the start. The agent sets the zone of the machine while it runs, so it loads
the zone by name with each rendering: `time_zone` of the system settings or, when that is empty, the target of
`/etc/localtime`. An unknown zone fails the change as today, before anything is loaded.

Times that do not exist, or exist twice, on a day of change follow Go's `time.Date`; an occurrence that would end
before it starts by this is left out.

### 4. One kind with two forms

`time_period` has `type` (`recurring`, `single`), and `weekdays`, `from`, `to` as `HH:MM`, or `start`, `end` as local
date and time without a zone. The zone is a setting of the machine, so a backup restored elsewhere keeps its meaning.
A new class of reference, `time`, lets the existing code check the reference, list the uses and refuse a deletion. The
rule gets an optional `period`, absent in existing configurations.

### 5. An open connection goes on

At the end of a period only new connections are refused: it is what the ruleset does already when a rule is turned off,
and cutting transfers by surprise is worse as a default. The alternative, ending them with conntrack, needs to know which rule let
each connection in, which the mark does not have room for. If it is asked for, it is a change of its own.

### 6. State from the firewall

`GET /api/config` tells for each period in use whether it holds and when that changes next, computed by the same function
as the ruleset. The console refreshes at that moment. Whether the clock is synchronised is asked by the
agent of `timedatectl` once a minute, and only when an enabled rule has a period: the service may not call `adjtimex`
(`ProtectClock`).

## Risks / Trade-offs

- [The clock is wrong at boot, on a machine without a battery] → the warning; the kernel compares with its own clock, so
  the rules are right as soon as it is corrected.
- [The text of the ruleset changes daily and the counters of the table begin again] → the agent already adds them up over
  loads, as with a change of address.
- [Many rules share a period and repeat its set] → at most ten intervals each; measured: 1,000 rules with a period over
  5,000 definitions load in 1.7 seconds of the 5 allowed, so no chain per period is needed.
- [The nftables of Debian 13 is older than the one checked] → the first task runs the check there.

## Migration Plan

Nothing to migrate: the field is optional. An older version refuses a configuration with a period, as with every kind it
does not know; before going back, the rules have to be without one.
