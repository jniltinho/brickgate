# The backup of UTM 9

What `internal/utmimport` knows of the file, for who changes it. The guide for administrators is
[import-from-utm.md](import-from-utm.md).

An unencrypted backup (`.abf`) is one value of the Perl module Storable, in the form of memory (`freeze`) and in the
order of bytes of the machine. `internal/storable` reads it as data. An encrypted one (`.ebf`) starts with `Salted__`.

| Part | Content |
|---|---|
| `objects` | reference → `class`, `type`, `hidden`, `data` |
| `main` | settings, with the order: `packetfilter.rules`, `nat.rules`, `masq.rules`, `routes.static`, `interfaces.interfaces` |
| `snapshot` | `version`, `timestamp` |

The kinds and fields that are read are the table `fields` in `backup.go`. After the bar are the fields that mean
nothing here; any other filled field makes the object incomplete.

## Seen, and not seen yet

Seen in real backups of 9.509: definitions, services, groups, recurring time periods, Ethernet and VLAN interfaces,
packet filter rules and their order.

Only from the public description of the API, never seen in a backup: `packetfilter/nat`, `packetfilter/1to1nat`,
`packetfilter/masq`, `route/static`, `itfparams/secondary`, dynamic addresses of interfaces, `itfparams` of IPv6. A
backup that has them may show other names or values. Then the object is reported as incomplete or unsupported, and never
imported as something else.

## Test data

`internal/utmimport/testdata/make.pl` makes an invented backup. Never commit a real one, nor a part of it.
