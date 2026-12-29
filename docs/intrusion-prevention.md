# Intrusion prevention

The firewall decides **who** may talk to whom. Intrusion prevention looks at **what** they say: it compares the traffic that
your rules allow with the patterns of known attacks, warns, and blocks where you say so. The engine is
[Snort 3](https://www.snort.org), in a package of its own. Without the package, or with the feature off, the firewall works as
it always did.

## Turn it on

1. A machine from the installer image of v0.6.1 or later has the engine already. On any other, as root:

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

**Or let the firewall do that.** Turn on *Block by itself* in *Attack patterns*, and say after how many days without an alarm: 7 to
90, 21 at first. The page shows how far each group is.

- Only a group on *Only warn* is changed, and only to *Block*. One that is off stays off.
- Each alarm begins the count of its group again. So do events that were lost, other protected networks and another source of the rules.
- Only hours in which the traffic was inspected count.
- When a group begins to block, the change is in the changelog under *system*, and the dashboard tells it for a week. Set the
  group back to *Only warn* there and the count begins again.
- The firewall never goes back to *Only warn* by itself: an attack could open the way that way.

A network where little happens is quiet too. Begin the count when people work there as usual, and look at the events once before
the days are over: the firewall cannot know that an alarm was a false one.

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

## Use the rules of an account

The community rules are free and need nothing. With an account at snort.org the firewall gets many more:

| | Community | Free account | Paid subscription |
|---|---|---|---|
| Rules in use, with every group on | about 500 | about 9,700 | not measured |
| New rules arrive | each day | 30 days after the paid ones | at once |
| Price | none | none | [by snort.org](https://www.snort.org/products): one for homes and students, one for each sensor of a company |

The numbers are of December 2026. One source is in use at a time: the rules of the account take the place of the community rules.

1. **Create the account.** Open [snort.org/users/sign_up](https://www.snort.org/users/sign_up), type your address of mail and a password,
   read the [licence](https://www.snort.org/snort_license) and agree to it if it allows what you want to do. Open the message that they
   send you and confirm the address.
2. **Find the code.** Sign in at snort.org, click on your address of mail at the top right, and on **Oinkcode** at the left. The code has 40
   characters, 0 to 9 and a to f. It is like a password: whoever has it fetches rules in your name.
3. **Save it on the firewall.** *Network Protection › Intrusion prevention › Global*, in the box **Account at snort.org**: paste the code
   and press **Save the code**. The page says *A code is saved*, and never shows it again.
4. **Choose the account.** In the box **Source of the rules**, set **Rules from** to *My account*, mark **Licence** and press **Apply**.
5. **See that the rules came.** Within a minute, *Rules* says **Rules of your account at snort.org**, when they were fetched and when snort.org
   packed them. Until they were seen to work the rules of before stay in use. **Fetch now** asks at once, and says what is wrong if something is.

The groups keep what you chose for them. There are twenty times more rules, so set them back to *Only warn* for some weeks.

A paid subscription needs no other setting: snort.org knows by the code which rules you get. The date on the page is
the one on which snort.org packed them, so it may be of this week with a free account too, whose rules are 30 days late.

**When it does not come:**

| The page says | |
|---|---|
| *snort.org does not take the code of the account* | The code was mistyped, or changed at snort.org. Save it again |
| *snort.org was asked too often with this code* | Wait. The firewall tries again after an hour. Other machines may use the same code |
| *it sends to …, which is not fetched* | snort.org moved its files. Please open an issue with the name that it shows, and never with your code |

The rules of before stay in use, and are never changed for the community rules by themselves.

**When somebody else has seen the code**, get a new one on the same page of snort.org and save it here: it takes the place of the old one.

**To stop using it**, set **Rules from** to *Community* and press **Apply**. When the page says *Community rules of snort.org*, press **Remove the code**.

**What to know:**

- **The licence.** It is between you and Cisco, and forbids passing the rules on. Read whether it allows your use: BrickGate cannot answer that for a
  company.
- **What is left out.** The compiled rules of the account, about 4,700, are programs that would run in the firewall: BrickGate does not use them. Of the 48,000 in text,
  about 200 are left out too, and the page counts them.
- **Memory.** One engine takes about 230 MB before traffic, and two, for seconds, 440 MB. The traffic adds to that, as below.
- **Where the code is.** In the database and in the encrypted backup. It is in no revision, log or answer of the API, and goes only to snort.org.

## What it does not see

- **What is encrypted.** Of HTTPS only the start of the connection is not. Most of today's traffic is encrypted, so
  this is one more layer. Updates of your systems and an antivirus on them protect more.
- Traffic that a rule of the firewall blocks, and connections **to the firewall itself**: the console, SSH, the VPN server.
  What comes out of a VPN tunnel for a protected network is inspected.
- Traffic between two computers of one network: it does not pass through the firewall.
- An attack cut into pieces in a protocol that Snort does not know. In HTTP it puts the pieces together.
- An attack that no rule in use describes. The community rules are few: about 500 of some 4000 are in use, the ones that Snort's
  authors put into their *balanced* policy. [An account](#use-the-rules-of-an-account) has more.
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
protected networks, also with *Let pass***. In the lab that took up to 8 seconds with *Let pass* and 11 with *Block*. After three failures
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
