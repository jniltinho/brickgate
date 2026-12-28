# Design


## Context

`internal/service/monitor.go` already makes a list of warnings every five seconds, each with a stable text and a page.
It lives in the process without privileges, which may open connections.

## Decisions

### 1. The warnings are the events

A message follows from a warning that appeared or went away, held for a minute first. So the console and the mail never
disagree, and a new warning only needs a name to be chosen by. Restart, undone change and refused sign-ins are moments and
not states; they are added as such. Alternative: a hundred separate events as in UTM, which nobody reads.

### 2. Sent with the standard library

`net/smtp` with STARTTLS or TLS, 30 seconds at most. A mail server on the machine was rejected: one more service to
protect. The queue is a table with at most 200 messages; the oldest leaves first, and the message says how many are
missing.

### 3. Password

A secret like the shared key of a tunnel (`model.Secret`): kept in the configuration, never given back, in the backup
only when it is encrypted.

### 4. Text

Plain text, in the language chosen on the page, with the name of the machine, the time in its zone and the address of the
page that says more. Nothing that a stranger can write goes into the subject; line breaks are taken out everywhere.

## Risks / Trade-offs

- [The mail needs the link that failed] → the queue; a second uplink solves it.
- [Mail is not private] → only what happened to the firewall, never who did what on the network.
