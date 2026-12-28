# Design

## Context

An unencrypted UTM 9 backup is one Perl Storable value, a public and documented serialisation, without compression.
Two real backups of version 9.509 (1.2 MB, about 1400 objects each) were read completely, to the last byte, with a
data-only reader of about 60 lines, and the number of active rules matched the dashboard of the UTM. In a trial, 96 of
102 rules had every reference supported; five had an empty group and one had the firewall itself as source. The shape:

- `objects`: reference → `{class, type, data, hidden, lock, …}`. Of interest: `network/*` (host, network, group,
  dns_host, dns_group, availability_group, interface_address, interface_network, interface_broadcast, any),
  `service/*` (tcp, udp, tcpudp, icmp, ip, group, any), `interface/ethernet`, `interface/vlan`, `itfparams/primary`,
  `itfhw/ethernet`, `packetfilter/packetfilter`.
- `main`: settings, with the ordered lists of references `packetfilter.rules`, `masq.rules`, `nat.rules`,
  `routes.static` and `interfaces.interfaces`.
- `snapshot`: version, date, author and comment.
- A rule has `sources`, `services`, `destinations`, `action`, `status`, `log`, `group`, `comment`, `time`,
  `source_mac_addresses`, `interface`, `direction`.

Those backups had no NAT, masquerading, static routes or additional addresses. Their field names were taken from the
public description of the API of UTM 9, and are still to be confirmed with a backup that has them (task 1.1): a value
that is not one of the expected ones makes the object unsupported. Binding definitions to an interface was common in it.

## Goals / Non-Goals

**Goals:** nothing wider than before; nothing lost in silence; no secret kept.

**Non-Goals:** identical behaviour where BrickGate decided otherwise (allow rules to Any and the firewall itself).

## Decisions

- **Backup file, not the REST API.** The API would need to be enabled, a token, and a UTM that is on and reachable.
  The file needs none of that and has the order of the rules.
- **Reader** in `internal/storable`: integers, strings, lists, maps and references become Go values; a class name is
  skipped, and an unknown code is an error. Limits: 20 MB, depth 100, one million elements, lengths checked against
  the bytes left before allocating. It has a fuzz test.
- **Allow list right after reading.** Only the types above and the fields the translator uses are copied; the rest is
  dropped, which keeps secrets out without having to recognise them. The server keeps
  neither the file nor the copy: the page sends the file with each preview and with the import, as the restore of a
  backup does, together with the revision it looked at. A changed configuration is refused and looked at again.
- **Translation is a pure function** in `internal/utmimport`: backup → document changes and report. Each object ends
  as imported, incomplete, unsupported or not needed. Incomplete spreads through references: a group with an
  unsupported member is incomplete, and so is every rule that uses it.
- **Unknown fields count.** A rule with a filled field the translator does not know is incomplete: one more condition
  in some version of UTM must not produce a wider rule.
- **What is missing leaves an empty group** with the name of the UTM's object, so that the disabled rule shows what it
  lost. It never becomes Any.
- **Always confirmed.** An import waits for the confirmation in any case, also as the first configuration.
- **Validation decides last.** A rule that the validation refuses is disabled with its message; if that is not enough,
  it is unsupported.
- **Order** comes from the lists in `main`. A rule absent from them is reported and not imported.
- **Hidden and automatic objects** (Any, addresses of interfaces, predefined services) are linked to those of
  BrickGate by meaning, not by name.
- Names and comments are data and are shown as text.

## Risks / Trade-offs

- [Field names differ between UTM versions] → the version is shown, and unknown filled fields make a rule incomplete.
- [A disabled drop rule leaves later allow rules wider in effect] → the preview lists the rules after it.
- [Behaviour of Any differs] → explained in the preview, with the rules it affects.
- [The file on the administrator's computer has keys] → the page says so and recommends deleting it.
