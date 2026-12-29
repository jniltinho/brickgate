# Intrusion prevention

The firewall decides **who** may talk to whom. Intrusion prevention looks at **what** they say: it compares the traffic that
your rules allow with the patterns of known attacks, warns, and blocks where you say so. The engine is
[Snort 3](https://www.snort.org), in a package of its own. Without the package, or with the feature off, the firewall works as
it always did.

## Turn it on

1. On the firewall, as root:

   ```bash
   apt install brickgate-snort
   ```

   It comes from the same repository as BrickGate, and *System updates* brings its new versions.
2. *Network Protection › Intrusion prevention*: turn on **Inspect the traffic** and put your inside networks, such as
   *LAN (Network)*, in **Protected networks**.
3. Within a minute the page says **The traffic is inspected**. It fetched the community rules of snort.org by itself, and
   does it again each day.

**Leave every group on *Only warn* for the first weeks.** Nothing is blocked, and *Events* shows what would have been. An alarm
about something that you know is harmless gets an exception, or its rule is turned off: both are among the actions of the event.
When a group has been quiet for some weeks, set it to *Block* in *Attack patterns*. *Malware* is a good one to begin with.

## What each page does

| Page | |
|---|---|
| **Global** | Turns it on, says how it is and which rules it uses |
| **Attack patterns** | Five groups of rules, each *Off*, *Only warn* or *Block* |
| **Changed rules** | One rule, by its number, that does something else than its group. When the group is off, so is the rule |
| **Exceptions** | Traffic that is not inspected: from whom, with which service, to whom |
| **Events** | What was recognised, with search. *Not blocked* means that it should have been blocked and was not |

An exception counts from who **opened** the connection, and names the real server, also behind a port forwarding. It counts at
once, for open connections too.

Equal events of one minute are one line. Events stay 30 days, or as many as you say, and at most 200,000 lines.

## What it does not see

- **What is encrypted.** Of HTTPS only the start of the connection is not. Most of today's traffic is encrypted, so
  this is one more layer. Updates of your systems and an antivirus on them protect more.
- Traffic that a rule of the firewall blocks, and connections **to the firewall itself**: the console, SSH, the VPN server.
  What comes out of a VPN tunnel for a protected network is inspected.
- Traffic between two computers of one network: it does not pass through the firewall.
- An attack cut into pieces in a protocol that Snort does not know. In HTTP it puts the pieces together.
- An attack that no rule in use describes. The community rules are few: about 500 of some 4000 are in use, the ones that Snort's
  authors put into their *balanced* policy.
- After a change of the rules, the rest of a connection that was blocked before, unless it matches again.

## Which machine

**4 processors and 4 GB of memory**; with 2 processors, links up to 300 Mbit/s. Measured in a virtual machine with packets of 1500 bytes:

| | 4 processors | 2 processors |
|---|---|---|
| Eight computers at the same time | 2.8 Gbit/s | 0.7 Gbit/s |
| Between two computers | 1 Gbit/s | not measured |
| Delay of a new connection at 500 Mbit/s | 0.07 ms | 0.12 ms |
| Memory | 110 to 560 MB, twice that for seconds when the rules change | |

These numbers say that the engine keeps up, not what your machine does: a real one has real cards and other work. Try it before
you count on it.

## When it does not work

*While it does not work* on the page decides:

- **Let pass** (as it comes): the network goes on, without inspection.
- **Block**: the traffic of the protected networks stops until it works again. Choose it only when no traffic is better than
  traffic that nobody inspected. This change waits for your confirmation.

An engine that ends is started again at once; one that hangs is noticed in some seconds, and until then **nothing passes to or from the
protected networks, also with *Let pass***. In the lab that took up to 7.2 seconds with *Let pass* and 9.9 with *Block*. After three failures
in ten minutes it stays down until you press **Try again**.

New rules or a new version start beside the engine in use, and take its place only after a test. If they do not work, the old engine
goes on and the page says why. The dashboard warns, and so do [messages by mail](notifications.md), under *Services*.

After an update of the package that does not work, go back to the version of before, before the machine restarts:

```bash
apt list -a brickgate-snort
apt install --allow-downgrades brickgate-snort=VERSION
```

## Turn it off without the console

At the machine, in its [menu](recovery.md#the-menu-at-the-machine):

- **13** returns to a configuration of before it was turned on, or before it was set to block.
- **8** gives the shell, and this takes the engine and its hold on the traffic away within seconds, whatever the configuration says:

  ```bash
  apt remove brickgate-snort
  ```

The console is never inspected, so it is reached as before in every state of the engine.

## Risks to know

- **False alarms.** A rule that blocks may stop something that you need. Hence the weeks of *Only warn*.
- **More code that reads what strangers send.** Snort runs as a user of its own, sees no files and has no other network, but it needs a right
  with which it could also change the filter. Who takes it over could open the firewall. Keep it up to date.
- **The rules come from outside** and carry no signature. Each one is checked, and what may read files or run code is left out; the
  page counts it. A set in which more than half of the rules in use went missing waits for **Use it**. Rules older than 7 days are
  warned about.
