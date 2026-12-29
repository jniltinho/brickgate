# Design

## Context

`Service.Monitor` ([internal/service/monitor.go](../../../internal/service/monitor.go)) measures every five seconds: `/proc`, the disk, and through the agent the
links, the counters of the packet filter, uplinks, VPN clients and tunnels. `Load()` gives the last measure, which `GET /api/status` sends as JSON.
A route says in the table of [internal/server/api.go](../../../internal/server/api.go) who may read it and whether a token may.

Two things keep a program from using `/api/status` for this. Its rates are of the last five seconds, so a Prometheus that asks once a
minute would miss the rest. And its packets are those of today, which go back to zero at midnight.

## Goals / Non-Goals

**Goals:** Prometheus reads the firewall with nothing between them; counters that lose nothing between two reads; no way in that is new.

**Non-Goals:** replacing the dashboard or its alerts by mail; a stable name for things that BrickGate does not measure today.

## Decisions

### 1. A route of the API, with the tokens of the API

`{"GET", "/api/metrics", reader, program, a.metrics}`. Prometheus sends `Authorization: Bearer` from a file (`credentials_file`), which is what
`guard` already takes. The network of the token, its end, the delay for wrong tokens and the access log come with it, and the ruleset
still decides who reaches the console.
*Alternatives:* the customary `/metrics` without a password: it tells strangers what runs here. `node_exporter`: one more package and port, and it
knows nothing of rules, tunnels or uplinks.

### 2. The text is written by hand

The format is lines of `name{label="value"} number` with `# HELP` and `# TYPE` before each family. One file of the server writes it from `Load`.
*Alternative:* `client_golang`: a dependency with several more, made for programs that count by themselves; here everything is counted already.

Label values may have any text (the name of a tunnel): `\`, `"` and the line break are escaped, as the format asks. The answer is
`text/plain; version=0.0.4; charset=utf-8`; Prometheus 3 refuses an answer without a type that it knows.

### 3. The last measure, not a new one

The route reads `Load()` and asks the agent nothing, so ten servers that read every second cost no `nft` and no system call of the agent.
`brickgate_measured_timestamp_seconds` says when it was measured: an alarm on it finds a monitor that stopped, which old numbers would hide.
Before the first measure the answer is 503, which Prometheus takes as *down*.

### 4. Names and units

Base units and suffixes of Prometheus: seconds, bytes, ratios from 0 to 1, `_total` for what only grows.

| Metric | Type | Labels |
|---|---|---|
| `brickgate_info` | gauge, always 1 | `version`, `hostname`, `system` |
| `brickgate_measured_timestamp_seconds` | gauge | |
| `brickgate_uptime_seconds` | gauge | |
| `brickgate_cpu_usage_ratio` | gauge | |
| `brickgate_memory_used_bytes`, `brickgate_memory_size_bytes` | gauge | |
| `brickgate_disk_used_bytes`, `brickgate_disk_size_bytes` | gauge | |
| `brickgate_agent_up` | gauge 0 or 1 | |
| `brickgate_packets_total` | counter | `action`: `allowed`, `blocked` |
| `brickgate_interface_receive_bytes_total`, `brickgate_interface_transmit_bytes_total` | counter | `device` |
| `brickgate_interface_up` | gauge 0 or 1: it has a carrier | `device` |
| `brickgate_service_up` | gauge 0 or 1; absent when it is off | `service`, as the dashboard names it in English |
| `brickgate_tunnel_up` | gauge 0 or 1; absent when it is off | `id`, `name` |
| `brickgate_uplink_up` | gauge 0 or 1 | `id`, `device`, `family`: `ipv4`, `ipv6` |
| `brickgate_vpn_clients` | gauge | |
| `brickgate_warnings` | gauge | `urgent`: `true`, `false` |

A tunnel of which only some networks are up is 0, as the dashboard takes it for failed. The text of a warning is not a label: it changes with
its numbers, and each new text would be a new series for ever.

### 5. Counters that go on

The packets come from the totals of the agent, which go on when the ruleset is loaded again; the bytes are those of the kernel. Both begin at zero
when the agent or the machine starts, and Prometheus sees a smaller number as a new beginning. `Load` keeps the totals and the
state of each tunnel in fields that are not in the JSON, so `/api/status` does not change.

### 6. When the agent does not answer

`brickgate_agent_up` is 0, and what only the agent knows is absent rather than zero: a zero would be taken as *no traffic* or as a counter that began
again. What the process measures by itself (machine, disk) stays.

## Risks / Trade-offs

- [The token of Prometheus lies in a file there, and a token that reads gets the whole configuration and the firewall log too] → the guide asks for
  a token of its own, that only reads, limited to the address of Prometheus. A right for metrics alone would be a third
  kind of token in the database, the form and each route; it can come when somebody asks for it.
- [The Prometheus server has to reach the console] → it goes into the networks of the console as one address; the guide says so.
- [The firewall has a certificate of its own] → the guide saves it as `ca_file`; it never shows `insecure_skip_verify`.
- [A renamed tunnel is a new series] → the label `id` stays, and alarms can use it.
- [A name of a metric is a promise] → the guide lists them, and a test compares the list with the answer.

## Migration Plan

Nothing to migrate. Going back to an older version, the route is gone and Prometheus reports the firewall as down.

## Open Questions

None.
