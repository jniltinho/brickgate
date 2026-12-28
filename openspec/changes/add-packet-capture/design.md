# Design

## Context

The web process has no privilege and runs no command; the agent, as root, receives typed requests only. Programs that
decode packets read what an attacker sent: Wireshark publishes security corrections for its dissectors all the time.

## Decisions

### 1. tcpdump captures, and drops root

The agent starts `tcpdump -i <device> -U -w` with `-Z` to a user of its own, after opening the device. The filter is
built by the agent from the typed request (device of a known interface, addresses, protocol, ports), never from text of
the user. It is an argument list, without a shell.

Alternatives: a capture library in Go inside the agent, which would parse packets as root; `dumpcap`, which brings
the libraries of Wireshark.

### 2. The console shows headers only

The list has time, addresses, ports, protocol, flags and length. The web process decodes those headers from the file
in Go, with the bounds checked and a fuzz test. For more, the file goes to Wireshark or termshark. tshark in the
console was rejected: a large attack surface, 200 MB of packages, and a command run for the web process.

### 3. termshark at the terminal

`go-astaro capture` resolves the name of the interface, checks that termshark is installed (and says how to install it)
and executes it as the user who called, never as root: a live capture goes through the file that the agent writes. A
terminal in the browser was rejected: it would be a shell behind the password of the console.

### 4. Limits

One capture at a time; at most 10 minutes, 100 MB and 10 % of the free space of the disk, whichever comes first; 128 bytes of each packet
unless the whole one is asked. Files belong to the agent, readable by the group of the console, and are deleted
after 24 hours.

## Risks / Trade-offs

- [A capture on a busy link loses packets] → the number that tcpdump dropped is shown.
- [The traffic of the console itself fills the list] → left out unless asked.
- [IPsec and VPN: the same packet is seen inside and outside] → the page says on which interface each one is seen.
- [termshark is no longer developed] → optional, and nothing else depends on it.
