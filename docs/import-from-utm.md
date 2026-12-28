# Moving from Astaro / Sophos UTM 9

The console reads the backup of the UTM and brings in definitions, services, time periods, interfaces, static routes,
firewall rules and NAT. The UTM is not contacted.

## 1. Get the file

In the UTM, open **Management › Backup/Restore**. Create a backup with *Unique site data* **not** marked for
removal, because it takes the addresses of the interfaces too, and download it **without** encryption (`.abf`).

The file has passwords and private keys of the UTM. BrickGate does not read them and keeps nothing of the file. Delete
it from your computer when you are done.

## 2. Look at it

Open **Management › Import from UTM** as an administrator and choose the file. Nothing changes yet. Each object has one
of these states:

| State | Meaning |
|---|---|
| Imported | the same as in the UTM |
| Already here | the one that is here is used, such as a predefined service |
| Incomplete | something was lost: a rule arrives **disabled**, with the reason in its comment |
| Not supported | it does not exist here |
| Not needed | it did nothing there, or you left it out |

## 3. Decide

- **Import interfaces and routes**: choose which card replaces each card of the UTM. On a firewall that already has its
  interfaces leave this off, and choose which interface replaces each one of the UTM. Definitions and rules that were
  bound to an interface without a choice are incomplete.
- **Import every rule disabled**: to turn them on by yourself.
- **To be decided**: a name that something else here already has. Keep, replace, or import with another name.

**Use these decisions** looks at the result again. **Download the report** gives the whole list as a file.

## 4. Import

It is one change. Keep it within the time shown, or everything returns to how it was. The administrators' networks of
the console are not touched.

## What is different here

- A rule to *Any* does not open the services of the firewall itself. Give access to the console, SSH, DNS and VPN in their
  own pages.
- Traffic of the firewall itself is not filtered, so rules whose source is the firewall are not needed.
- Rules by MAC address, availability groups, policy routes, web and mail protection, users and certificates are not
  imported. VPNs have to be made again.
- If a rule that blocks arrives disabled, the page names the rules after it that may now let more through.

## Afterwards

Filter the firewall rules by *UTM import* to see the disabled ones. Importing the same file again creates nothing
twice.
