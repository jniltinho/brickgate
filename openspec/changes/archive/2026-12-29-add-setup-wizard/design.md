# Design

## Context

Motivation: [proposal.md](proposal.md). What exists: `brickgate setup --first` ([cmd/setup.go](../../../../cmd/setup.go)) runs at
the login of the first terminal while `/var/lib/brickgate-first-start` is there, and holds a trial of 60 seconds. The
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
makes it and stores only its hash. A right code is consumed, in one transaction, for a session of the setup, which can only call the
routes of the setup. A key at the screen makes a new code and ends the session: for who changed browser, or when somebody else was
first. A code not used ends after an hour, and with a restart.

Wrong codes are delayed by the limiter that sign-in already has. They never replace the code: anybody on the cable could then
keep the person at the screen out. At ten tries a second an hour covers less than one code in ten million.

The code goes over HTTPS with a certificate that the browser does not know. The page says what the browser is about to warn about, and
the screen shows the fingerprint to compare. Who does not compare trusts the cable between the laptop and the
firewall; the text setup is there for who does not want to.

### 3. The setup mode is a state, not a flag

The root command records the stage in the database: *bootstrap* with the provisional configuration, *final* with the waiting
one, none when it ended. The server is in setup mode while there is a stage, and everything else of the API answers as without a
session, also if an account exists. When the stage is gone the routes answer 404 for good; deleting accounts does not bring
them back, because only the root command makes a stage.

Today `unfinished` (`cmd/first.go`) takes any confirmed configuration without an account for a setup that lacks only its administrator.
With the stage it can tell: a restart in *bootstrap* returns to the screen with the address, where another card may be chosen.

### 4. The wizard keeps its answers in the browser until the review

Each step is checked by the server as it is left (`POST /api/setup/check`, with all the answers so far), by the functions
that the text setup uses: they move from `cmd` to `internal/service`, and both call them. The builder leaves today a configuration that already has console networks as it is;
it replaces the provisional one instead. `POST /api/setup/apply` takes the whole.
The answers survive a reload of the page in `sessionStorage`, except passwords, which are asked again.

### 5. The administrator is part of the change

The internal address does not change in the wizard: it was chosen at the screen, and another address is for the browser another site,
with another certificate to accept and none of the answers. It is shown, with where to change it afterwards.

The change is held by the agent as a restore is, for three minutes. The hash of the password waits with the revision. The browser
confirms over a new connection; the server confirms to the agent, and then in one transaction makes the administrator, finishes the
revision and ends the stage. If it dies between both, its next start sees a confirmed revision in the stage *final* and does the
transaction then, so no final rules are left without an administrator. Without a confirmation the provisional configuration returns, with
the answers still in the page.

### 6. What only the cable knows

- *Uplink by DHCP.* Its network is known only when the lease arrives. The confirmation waits for it, and is refused if it overlaps the
  internal network: the agent, which sees the card, gives its addresses, and the server compares them each second and undoes the change at once, because the browser may already be cut off. Without a lease within the three minutes the page offers
  to confirm anyway. An overlap that comes later is a warning on the dashboard.
- *Another address server inside.* What the screen found goes with the stage: DHCP is then off in the wizard, and turning it on
  explains what it does to that network.

### 7. How it looks

One box in the middle of the wall of the sign-in page, of one size, so that nothing moves from step to step. On top is the **front of
the machine**, as a rack would show it: its lights (setup, working, refused, ready), a display with the name and the step, and its real
network ports, which light up as LAN and WAN when they are given their part. Before the code it shows two blank ports, because
nothing is told of the cards yet. Below it are the steps, the questions with *Back* and *Next* always in the same place, and, from 1600
pixels, the **network drawn as it is being answered**: Internet, the firewall with both cards, and the internal network, each with its
address when it is known, and the path between them when a rule opens it. The drawing has the colours of the theme; the machine is
the same in every theme.

- One subject for each step, one sentence that says what it decides, the usual answer already chosen.
- Errors beside their field, in words, when the step is left; never a page of errors at the end.
- The step that changes slides in the direction that was taken, for 200 ms, and not at all with reduced motion. While the change is
  applied the drawing shows what is happening (cards, rules, services), from the real answers of the agent.
- Entirely by keyboard, with the focus on the title of the new step; the steps are a list with the current one marked.
- Password: the generator and the meter that the form of accounts already has.
- The last page shows the address of the console, what was made, and links to what may follow: restore a backup, import from UTM 9, definitions, remote access VPN.

| Step | Asks | Offered |
|---|---|---|
| Welcome | code; language; theme | language of the browser |
| Administrator | name, password; host name, time zone | `admin`; those of the installer |
| Internet | card; DHCP, fixed or later; name servers | the other card, DHCP |
| Internal network | DHCP range; DNS | on; DHCP off if another one answers |
| Access | web and DNS, everything, nothing | web and DNS |
| Review | all of it, each with *Change* | |
| Done | | |

PPPoE and uplinks with a VLAN are not offered while the firewall does not have them in this form.

## Risks / Trade-offs

- [Somebody on the internal cable guesses the code] → 40 bits, a limiter, one hour, used once; and what they reach is a machine that forwards nothing.
- [The address server disturbs a network that exists] → it asks first whether another one answers, and the lease lasts ten minutes, the shortest that the DHCP server of the firewall has.
- [Two ways to set up drift apart] → the checks and the configuration that comes out are one function, and a test compares both.
- [Restoring needs the setup first] → about five minutes more. Restoring inside the wizard would replace accounts, cards and the address under the feet of the browser; the console does it with an administrator.
- [No second computer at hand] → the text setup, complete.

## Migration Plan

Nothing for machines that exist: they have an administrator, and the setup mode cannot start. An image made before keeps its text setup.

## Settled

- Enter chooses the browser at the screen.
- The name servers of a DHCP uplink become those of the firewall after the confirmation: the process at the screen, which is root, adopts them.
