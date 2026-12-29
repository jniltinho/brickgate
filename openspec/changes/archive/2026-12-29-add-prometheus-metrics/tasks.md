# Tasks

## 1. Service and server

- [x] 1.1 Keep in `Load`, outside its JSON, the totals of the packet filter, whether the agent answered and the state of each tunnel; tests cover a ruleset loaded again, midnight and an agent that does not answer, and that `/api/status` does not change
- [x] 1.2 Write the metrics of the design from `Load`; tests cover the whole answer, a name with quotes, a backslash, a line break and accents, a part that is off and one that failed, and 503 before the first measure
- [x] 1.3 Add the route and describe it in `openapi.yaml` in the same commit; tests cover no token, a token that reads, one from another address, an auditor's session, and that 100 reads ask the agent nothing

## 2. Real Prometheus

- [x] 2.1 Check an answer with `promtool check metrics` in the container of Prometheus, by hand and also with a VPN, a tunnel and two uplinks, and write down the version that was used (promtool 3.17.0: the answer of the VM and one with tunnels and two uplinks)
- [x] 2.2 Let Prometheus read the firewall of the lab with the configuration of the guide, certificate and token included, and verify `up == 1` and a rate of the traffic that matches the dashboard (`up == 1`; 2.25 MB/s, and 17.8 Mbit/s on the dashboard)

## 3. Guide

- [x] 3.1 Add to `docs/prometheus.md` the token limited to one address, the networks of the console, the configuration with `credentials_file` and `ca_file`, the list of the metrics, and three alarms: firewall down, measure too old, and something that failed; a test compares the list with the answer

## 4. Integration

- [x] 4.1 Run `make check test`, and the browser tests of the API page
