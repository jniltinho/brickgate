# Proposal

## Why

A rule of the firewall holds all day, every day. Who wants remote access only in working hours, or social networks
blocked outside the lunch break, has to turn rules on and off by hand. UTM 9 has time period definitions for this, and
its backups have rules that use them; today such a rule could only be imported disabled.

## What Changes

- New page *Definitions & Users › Time period definitions*: a period recurs (weekdays, from a time to another one, also
  over midnight) or happens once (from a date and time to another one).
- A rule of the firewall may name one period, under *Advanced*, as in UTM. Without one it holds always, as now.
- The list of rules shows the period, and whether the rule holds now.
- Periods follow the time zone of the firewall, also when summer time begins and ends.
- Warnings for a single period that is over, and for a clock that is not synchronised while a rule depends on it.
- Out of scope: periods for NAT and masquerading, which UTM does not have either; groups of periods; periods for the VPN,
  for accounts and for the access to the console; holidays; importing periods from a UTM backup, which belongs to
  `add-utm-import`; and predefined periods.

## Capabilities

### New Capabilities

- `time-periods`: definitions of when, and rules of the firewall that hold only then.

### Modified Capabilities

None. The rules of the platform are not archived as a specification yet; a rule without a period does not change.

## Impact

- Model: a new kind `time_period`, and an optional field of the rule. Existing configurations and backups stay valid.
- The generated ruleset gets instants, and is loaded again about once a day while a rule has a period.
- The agent reports whether the clock is synchronised. `openapi.yaml` describes the additions; no new route is needed
  for the definitions, which are objects like the others.
- Depends on `add-firewall-platform`. `add-utm-import` can afterwards import these rules as they are.
