# Metrics for Prometheus

**English** | [Português](pt-BR/prometheus.md)

[Prometheus](https://prometheus.io/) can read the state of the firewall: processor, memory, traffic, blocked packets, services, tunnels and uplinks.
Grafana shows it from there, and Prometheus tells when something fails. It reads `/api/metrics`, which has the last measure, at most a few seconds old.

There is no switch of its own: it is on when a token for it is on.

## Turn it on

1. *Management › Console settings › Console access*: the address of the Prometheus server belongs in the allowed networks. Write that one address, not its network.
2. *Management › Console settings › API › New API token*: give it a name, *May* **Read**, and in *Only from* the address of the Prometheus server. The token is shown once.

   ![The token of Prometheus, which only reads and comes from one address](screenshots/metrics-token.png)

3. On the Prometheus server, keep the token in `/etc/prometheus/brickgate.token`. It also reads the configuration and the firewall log, so let only Prometheus read that file.
4. Keep the certificate of the firewall in `/etc/prometheus/brickgate.pem`. [The examples of the API](api.md#examples) get it as `firewall.pem` and show how to verify it.
5. In `prometheus.yml`:

```yaml
scrape_configs:
  - job_name: brickgate
    scheme: https
    metrics_path: /api/metrics
    authorization:
      credentials_file: /etc/prometheus/brickgate.token
    tls_config:
      ca_file: /etc/prometheus/brickgate.pem # leave it out when the computer trusts the certificate
    static_configs:
      - targets: ["192.0.2.1:4444"]
```

The certificate has to be valid for the name or the address in `targets`. One that the firewall made by itself changes when it is made again: save it again then.

## See whether it works

In Prometheus, *Status › Target health* shows the firewall as *UP*. On the firewall, the list of the tokens has the last use:

![The list of the tokens, with the switch and the last use](screenshots/metrics-list.png)

| Prometheus says | Reason |
|---|---|
| 401 | The token is wrong, off or past its last day, or the request comes from another address |
| 503 | The firewall has just started, and has not measured yet |
| certificate signed by unknown authority, or valid for another name | Step 4, or the address in `targets` |
| No connection | The address is not in the allowed networks of the console |

## Turn it off

Turn the token off in that list, or delete it. Take the address out of the allowed networks when nothing else there uses the console.

## Alarms

Three to begin with:

```yaml
groups:
  - name: brickgate
    rules:
      - alert: FirewallDown
        expr: up{job="brickgate"} == 0
        for: 2m
      - alert: FirewallNotMeasured
        expr: time() - brickgate_measured_timestamp_seconds > 60
        for: 1m
      - alert: FirewallPartFailed
        expr: brickgate_agent_up == 0 or brickgate_service_up == 0 or brickgate_tunnel_up == 0 or brickgate_uplink_up == 0
        for: 5m
```

## The metrics

| Metric | What it is |
|---|---|
| `brickgate_info` | always 1, with `version`, `hostname` and `system` |
| `brickgate_measured_timestamp_seconds` | when it was measured |
| `brickgate_uptime_seconds` | since the machine started |
| `brickgate_cpu_usage_ratio` | from 0 to 1 |
| `brickgate_memory_used_bytes` | |
| `brickgate_memory_size_bytes` | |
| `brickgate_disk_used_bytes` | |
| `brickgate_disk_size_bytes` | |
| `brickgate_warnings` | on the dashboard, by `urgent` |
| `brickgate_service_up` | 1 or 0 for each `service` that is on; one that is off is absent |
| `brickgate_agent_up` | 0 when the agent does not answer; everything below is absent then |
| `brickgate_packets_total` | by `action`: `allowed` or `blocked` |
| `brickgate_interface_receive_bytes_total` | by `device` |
| `brickgate_interface_transmit_bytes_total` | by `device` |
| `brickgate_interface_up` | whether the `device` has a cable or a carrier |
| `brickgate_tunnel_up` | by `id` and `name`; 0 also when only some of its networks are up |
| `brickgate_uplink_up` | by `id`, `device` and `family`, when the uplinks are watched |
| `brickgate_vpn_clients` | clients of OpenVPN, as on the dashboard |

The totals begin again when the machine or the agent starts, which `rate()` and `increase()` know.
