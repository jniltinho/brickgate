# Design

## Context

The web process has no privilege and runs no command; the agent, as root, receives typed requests only. Programs that
decode packets read what an attacker sent: Wireshark publishes security corrections for its dissectors all the time.

## Decisions

### 1. tcpdump captures, and drops root

The agent starts `tcpdump -i <device> -U -w -` with `-Z tcpdump`, the user that the package of Debian makes: root only
opens the device. The agent copies its output to the file without looking at it. The filter is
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
and executes it as the user who called, never as root: a live capture goes through the file that the agent writes, and termshark reads it from a pipe. For root without sudo it is
the user of tcpdump. The ports of the console and of SSH are left out: the picture of termshark itself would fill the list. A
terminal in the browser was rejected: it would be a shell behind the password of the console.

### 4. Limits

One capture at a time; at most 10 minutes, 100 MB and 10 % of the free space of the disk, whichever comes first; 128 bytes of each packet
unless the whole one is asked. Only the last capture is kept, in a file of the agent alone: the console reads it over the
socket. A new capture takes its place; after 24 hours, or when the agent starts, it is deleted.

## Risks / Trade-offs

- [A capture on a busy link loses packets] → the number that tcpdump dropped is shown.
- [The traffic of the console itself fills the list] → left out unless asked.
- [IPsec and VPN: the same packet is seen inside and outside] → the page says on which interface each one is seen.
- [termshark is no longer developed] → optional, and nothing else depends on it.
