# Proposal

## Why

The dashboard shows how the firewall is now and keeps eight days of charts, for one firewall and only while somebody looks.
Who already watches servers with Prometheus and Grafana cannot put the firewall beside them, compare several firewalls,
keep years of history, or write alarms of their own, without a program that translates the API.

## What Changes

- A new route, `GET /api/metrics`, answers in the text format of Prometheus with what the console already measures: the
  machine, the interfaces, allowed and blocked packets, the parts of the firewall, tunnels, uplinks and VPN clients.
- It is read with an API token that reads, limited to the address of the Prometheus server, as every other route.
- It gives the last measure, which is at most a few seconds old, so that reading it costs the firewall nearly nothing.
- The guide of the API shows the token, the configuration of Prometheus with the certificate of the firewall, and
  three alarms.
- Out of scope: an agent or a port of its own; a token that reads only metrics; a dashboard for Grafana; metrics by rule,
  address or person; the figures of intrusion prevention and of network usage; sending metrics to another server.

## Capabilities

### New Capabilities

- `metrics`: the state of the firewall for a monitoring system that asks for it.

### Modified Capabilities

None. `api-tokens` already says who may read a route, and `monitoring` keeps measuring what it does today.

## Impact

- Server: one route and its entry in `openapi.yaml`. Service: the monitor keeps a few counters that it already reads.
- No new package, dependency, setting, port or page. Nothing changes for who does not use it.
- Guide: `docs/prometheus.md`.
