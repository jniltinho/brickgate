# Proposal

## Why

Whoever leaves UTM 9 has hundreds of definitions and rules built over years. Typing them again takes days and brings
mistakes, and a mistake in a firewall rule is an exposure. UTM already exports everything in its backup file, which can
be read without access to the machine, even after it is turned off.

## What Changes

- Page Management > Import from UTM: upload of an unencrypted backup (`.abf`), preview, card mapping, conflicts, and
  application as one revision that can be undone.
- A reader of the file format (Perl Storable) that treats it only as data.
- Translation of network and service definitions, groups, Ethernet and VLAN interfaces, additional addresses, static
  routes, firewall rules, masquerading and NAT rules. A rule that cannot be translated completely arrives disabled.
- DNS, DHCP and host mappings are translated when `add-network-services` is present, and only reported otherwise.
- Depends on `add-firewall-platform`.
- Out of scope: encrypted backups (`.ebf`), since the same backup can be downloaded without encryption; users,
  passwords, certificates and VPN profiles; every feature BrickGate does not have; writing a file for UTM.

## Capabilities

### New Capabilities

- `utm-import`: reading of the backup, preview, translation, conflicts, application and report.

### Modified Capabilities

None. The import creates ordinary objects through the existing rules.

## Impact

- One API group and one page. No new dependency.
- A UTM backup holds private keys and password hashes: it is ignored by git and never used as a test fixture.
