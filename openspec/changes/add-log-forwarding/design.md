# Design

## Context

The agent reads the packets that the ruleset logs and writes them as lines of JSON in files ([internal/fwlog](../../../internal/fwlog/fwlog.go)); a file ends with
its day or a tenth of the space, and the oldest are removed by age and size. The ruleset logs at most 200 packets per second (500 at once), and an entry says
how many were left out. The web process, without privileges, reads the files; `fwlog.Follow` gives up to 1,000 entries after a
place (`file:offset`) and the next place, and goes on with the oldest file left when the one of the place was removed. The live log of the console uses it.

The web process already opens connections to other machines (mail, address lists), and its unit allows IPv4 and IPv6.

## Goals / Non-Goals

**Goals:** a complete copy when the server or the network fails for hours; nothing that can slow the filter or the log down; no secret.

**Non-Goals:** exactly one copy of each entry; a general log collector for the machine.

## Decisions

### 1. The web process sends, and the files are the queue

A task of the service asks `Follow` once a second, as the live log does, writes each entry to the connection, and goes on at once while pages come full.
An outage needs no memory and no second queue: the place simply stays behind, and the limits of the log
are the limits of the wait. A slow server delays only this task.
*Alternatives:* the agent sends as it writes: the process with all privileges would talk to the network, with a queue of its own. `rsyslog`: one more
service to configure and protect, which would have to read our format.

### 2. The place is kept ten seconds back

The database has the place up to which the log was sent, with the server that it is for. A connection that breaks does not tell which of the
last messages arrived, so what is kept is always a place of at least ten seconds before, and after a break or a restart the task goes on
from there. Some entries arrive twice and, with TCP and TLS, those of a short break are not lost. With UDP nobody knows what arrived.

It begins at the end of the log when it is turned on or when the server, port or protocol changes, and is forgotten when it is turned off: nobody expects 30 days of history to leave
at once. The place is not in backups.

### 3. TLS, TCP and UDP

| Choice | Port offered | One message is |
|---|---|---|
| TLS (first) | 6514 | its length, a space and the text (RFC 5425) |
| TCP | 514 | a line (RFC 6587, 3.4.2), which every collector reads; the text never has a line break |
| UDP | 514 | a datagram (RFC 5426) |

TLS 1.2 or newer, and the certificate has to be valid for the name or address that was typed. Log servers inside a company often have an authority of their own, so its
certificate can be pasted (`ca`, PEM); then only that one counts. It is public, so it lives in the configuration. There is no button to accept any certificate:
who wants no check chooses TCP and knows it. The page says that TCP and UDP send in clear.

Dial and write end after 10 seconds. After a failure the next try waits 5 seconds, then twice as long each time, up to one minute. A
reader on the connection notices that the server closed it.

### 4. The message

```
<132>1 2026-12-29T15:04:05.123Z fw.example brickgate - firewall - action=drop rule="Block guests" rule_id=r7 in=lan0 out=wan0 protocol=TCP source=10.0.0.5 source_port=40000 target=198.51.100.80 target_port=443 length=60
```

- Facility `local0`; severity *warning* for what was dropped or rejected, *informational* for what was allowed, *notice* for the entry that says how many
  were left out (`suppressed=1234`).
- The time is that of the packet, in UTC. The host is the name in *Management*. `rule` is the name that the console shows at that moment; `rule_id` is what never changes. What
  is empty is left out.
- `key=value` is what Splunk reads by itself, and Graylog and Elastic with a function that they have for it. Values that a person typed are always in quotes, with `"` and `\` escaped and
  control characters replaced by a space, so that a name cannot forge another field or a second message.

*Alternative:* structured data of RFC 5424: it needs a registered number of an enterprise, and several collectors ignore it.

### 5. The settings

`remotelog`, a kind of the settings such as `notifications`: `enabled`, `server` (a name or an address), `port`, `protocol` (`tls`, `tcp`, `udp`), `ca`. When it is on it needs a
server. A certificate that cannot be read, or that is not of an authority, is refused, and so is one with a protocol other than TLS. It opens nothing on the firewall and cannot cut the administrator off, so it is applied without a
confirmation.

### 6. State, test and warnings

`GET /api/remote-log` gives the last failure with its time, when something was last sent, and the time of the oldest entry that waits. `POST /api/remote-log/test` sends one
message with the settings in use and gives the failure, as the test of the mail does; for UDP the page says that only the server knows whether it arrived. The monitor adds the part
*Remote log* (active or failed; when it is off the dashboard has no line of it) and, after a failure of one minute, a warning with an event of the topic *services*, so that the mail and the metrics have it too.

## Risks / Trade-offs

- [The log is larger than its space while the server is away: the oldest entries are removed and never sent] → the state shows since when entries wait; the warning
  comes long before.
- [The disk is full and the log is not written] → nothing is sent either; the dashboard already warns of it.
- [Who talks to whom leaves the firewall] → off by default, TLS first, and the guide says what is in a message.
- [An administrator, or a token that changes, sends the log to a server of their own] → both can read it already, and the change is in the changelog.
- [An entry arrives twice after a break] → the guide says so; losing it would be worse.
- [A flood: 200 entries per second are about 50 kB/s] → the limit of the log is the limit of what is sent.
- [Sending makes entries that are sent again] → the firewall does not log its own traffic, so there is no circle.

## Migration Plan

An older configuration has no `remotelog` and gets it turned off, as it got other settings before. An older version refuses a configuration that has it: the
guide of the installation says to restore the copy that was made before the upgrade.

## Open Questions

None.
