# Design

## Context

Motivation: [proposal.md](proposal.md). What exists: `go-astaro setup --first` ([cmd/setup.go](../../../cmd/setup.go)) runs at
the login of the first terminal while `/var/lib/go-astaro-first-start` is there, and holds a trial of 60 seconds. The
account of the administrator comes last and is what marks the setup as done. The web server has no privilege and sends a
typed configuration to the agent, which undoes what is not confirmed. `add-installer-iso` refused a wizard in the browser because
it is "open to the first who connects unless the screen shows a code"; this change is that code.

## Goals / Non-Goals

**Goals:** a new machine is ready in about five minutes by somebody who knows their network and not Linux; whoever is not at
the screen cannot take the machine; every answer can be corrected before anything changes; one implementation of the rules
behind the text and the browser.

**Non-Goals:** a second console; every option of the firewall; replacing the installer of Debian.

## Decisions

### 1. The screen asks for the internal card, and nothing else

The browser needs a card with an address, and only a person at the machine knows which cable goes where. The screen
lists the cards with speed and cable, proposes one and `192.168.100.1/24`, and Enter accepts both. Choosing *Text* instead goes
on with the setup of today.

The provisional configuration is an ordinary one, applied by the agent: the internal card with its address, the console
allowed from that network only, an address server for it so that a laptop plugged in gets an address, no external card, no
rule, no SSH. It forwards nothing. The address server does not start if another one answers on that cable; the screen then says
which address to set by hand.

*Alternative:* a fixed address on every card, as UTM does. It opens the wizard also towards the Internet, and may collide.

### 2. A code from the screen opens the wizard

Eight characters without those that look alike (about 40 bits), shown at the screen with the address and the fingerprint. The root command
makes it and stores only its hash. The server compares it, with the limiter that sign-in already has: five wrong ones
wait, and after twenty the code is replaced by a new one at the screen. A right code gives a session of the setup, which can
only call the routes of the setup; one at a time, so a second browser with the same code ends the first. The code ends with
the setup, with a restart, and after an hour, when the screen shows a new one.

The code goes over HTTPS with a certificate that the browser does not know. The page says what the browser is about to warn about, and
the screen shows the fingerprint to compare. Who does not compare trusts the cable between the laptop and the
firewall; the text setup is there for who does not want to.

### 3. The setup mode is a state, not a flag

The server is in setup mode exactly while there is no account and there is a valid hash. Everything else of the API answers as
without a session. When the administrator exists the routes answer 404 for good, and deleting accounts does not
bring them back, because only the root command makes a code.

### 4. The wizard keeps its answers in the browser until the review

Each step is checked by the server as it is left (`POST /api/setup/check`, with all the answers so far), by the functions
that the text setup uses: they move from `cmd` to `internal/service`, and both call them. `POST /api/setup/apply` takes the whole.
The answers survive a reload of the page in `sessionStorage`, except passwords, which are asked again.

### 5. Applying may move the console under the feet of the browser

The internal address may change in the wizard. The change is held as any other: the page says the new address before it
applies, and tries the old and the new one; the browser confirms from whichever answers. Without a
confirmation in 60 seconds the provisional configuration returns, with the answers still in the page. The administrator is created with the
confirmation, by the server, and the code is erased in the same transaction. A power cut between both is mended as today: the next start asks only for the administrator.

### 6. Backups are a way in

*Start* offers a backup of go-astaro or of a UTM 9. Both go to the pages that exist (restore; import with its list and choice
of cards), shown inside the wizard, and then skip the steps that they answer. A backup of go-astaro has its own administrators, so
that step is skipped too.

### 7. How it looks

One column of about 640 px in the middle of the wall of the sign-in page, with the progress as a line of steps above and *Back* and *Next*
always in the same place. Beside it, from Full HD, the **network drawn as it is being answered**: Internet, the firewall with both
cards, and the internal network, each filled with its address when it is known, and the path between them drawn when a rule opens it. It is SVG with the colours of the theme.

- One subject for each step, one sentence that says what it decides, the usual answer already chosen.
- Errors beside their field, in words, when the step is left; never a page of errors at the end.
- The step that changes slides in the direction that was taken, for 200 ms, and not at all with reduced motion. While the change is
  applied the drawing shows what is happening (cards, rules, services), from the real answers of the agent.
- Entirely by keyboard, with the focus on the title of the new step; the steps are a list with the current one marked.
- Password: the generator and the meter that the form of accounts already has.
- The last page shows the address of the console, what was made, and three links: update definitions, remote access VPN, backup.

| Step | Asks | Offered |
|---|---|---|
| Welcome | code; language; theme | language of the browser |
| Start | new, backup, UTM 9 | new |
| Administrator | name, password; host name, time zone | `admin`; those of the installer |
| Internet | card; DHCP, fixed or later; name servers | the other card, DHCP |
| Internal network | address; DHCP range; DNS | the provisional ones, on |
| Access | web and DNS, everything, nothing | web and DNS |
| Review | all of it, each with *Change* | |
| Done | | |

PPPoE and uplinks with a VLAN are not offered while the firewall does not have them in this form.

## Risks / Trade-offs

- [Somebody on the internal cable guesses the code] → 40 bits, a limiter, one hour; and what they reach is a machine that forwards nothing.
- [The address server disturbs a network that exists] → it asks first whether another one answers, and the lease lasts five minutes.
- [Two ways to set up drift apart] → the checks and the configuration that comes out are one function, and a test compares both.
- [Browser on the wrong side when the address changes] → the trial undoes it, and the page explains how to renew the address of the computer.
- [No second computer at hand] → the text setup, complete.

## Migration Plan

Nothing for machines that exist: they have an administrator, and the setup mode cannot start. An image made before keeps its text setup.

## Open Questions

- Whether the text setup or the browser is the one that Enter chooses at the screen. Proposed: the browser.
