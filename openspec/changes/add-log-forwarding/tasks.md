# Tasks

## 1. Model and message

- [x] 1.1 Add the settings `remotelog` with their validation; tests cover on without a server, each protocol, a port of zero, a certificate that cannot be read, one that is not of an authority, one with TCP, and a configuration and a backup of before
- [x] 1.2 Write an entry as a message of RFC 5424; tests cover allowed, dropped, rejected, IPv6, a protocol without ports, suppressed entries, a deleted rule, a translation, the default rule, and names with quotes, a backslash and control characters

## 2. Sending

- [x] 2.1 Keep the place and its server in the database, outside backups, for SQLite and MariaDB
- [x] 2.2 Send by TCP, UDP and TLS from the place; tests with a server on the machine cover the framing of each one, a server that is away and returns, one that closes in the middle, one that stops reading, a restart, a file that was removed, a new server, and turning it off
- [x] 2.3 Verify the certificate; tests cover another name, one past its end, an unknown authority, a pasted authority, and a public one when another was pasted
- [x] 2.4 Add the part and the warning to the monitor; tests drive the clock over a short and a long failure

## 3. API and console

- [x] 3.1 Add the routes for the state and the test, and describe them and the settings in `openapi.yaml` in the same commit; tests cover each role and a token
- [x] 3.2 Add the page with its state and the test, in three languages; browser tests cover turning it on, a refused field, a failed and a good test, and the text about sending in clear

## 4. Real collectors and guide

- [x] 4.1 Send to `rsyslog` with TLS, TCP and UDP and to one of Graylog or Wazuh, in containers, and verify that the fields are found; write down the versions (rsyslog 8.2504.0 and Graylog 6.3.15)
- [x] 4.2 In the lab, stop the server for ten minutes during traffic, and verify that every entry arrives, that the packets of the firewall are not delayed, and that memory does not grow (12,100 entries logged and 12,100 arrived, in order, 100 of them twice; the ping stayed at 0.03 ms and the console process between 124 and 145 MB)
- [x] 4.3 Write `docs/remote-log.md`: what is in a message, an `rsyslog` that receives by TLS, what arrives twice or is lost, and privacy; and the downgrade in `docs/installation.md`

## 5. Integration

- [x] 5.1 Run `make check test test-integration test-browser`
