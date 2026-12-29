# Proposal

## Why

The firewall log stays on the firewall, for 30 days by default. Who has to keep it for longer, search the logs of several machines together, or
show an attack with a tool such as Graylog, Wazuh, Splunk or Elastic has to copy it by hand. And who takes over a firewall can
delete the only copy.

## What Changes

- A new page, *Logging & Reporting › Remote log*: a server, a port and how to send (TLS, TCP or UDP). It is off until somebody turns it on.
- Each entry of the firewall log also goes there as a syslog message (RFC 5424), about a second later, with the rule by its name and its identifier.
- When the server does not answer, the entries wait in the log that is already on the disk, and are sent when it answers again. Filtering never waits.
- TLS is offered first and always checks the certificate, against the authorities of Debian or one that the administrator pastes.
- A test message shows at once whether the server is reached, and a failure that lasts is a warning on the dashboard and in the mail.
- Out of scope: the access log, the changelog, attacks found by intrusion prevention and the logs of Debian; more than one server; a certificate
  of the firewall for the server; the formats CEF, LEEF and GELF; choosing what is sent, which the log option of each rule already does;
  sending what was logged before it was turned on.

## Capabilities

### New Capabilities

- `log-forwarding`: a copy of the firewall log on a log server of the network.

### Modified Capabilities

None. `monitoring` keeps writing and searching the log as today, and `mail-alerts` already tells of a service that failed.

## Impact

- Model: a settings object, `remotelog`, off by default, that older configurations and backups get by themselves.
- Service: one more task of the web process, which reads the log files as the live log does. The agent and the ruleset do not change.
- Database: the place up to which the log was sent, apart from the configuration.
- API: the settings through the existing routes, one route for the test and one for the state. Console: a page in three languages.
- No new package or dependency. Privacy: with it on, who talks to whom leaves the firewall; the page and the guide say so.
- Guides: a new `docs/remote-log.md`, and the downgrade in `docs/installation.md`.
