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

Only from the description of the API that a UTM 9.720 gives of itself (`/api/definitions`), never seen in a backup:
`packetfilter/nat` (`mode`: `none`, `snat`, `dnat`, `full`), `packetfilter/1to1nat` (`mapsrc`, `mapdst`),
`packetfilter/masq`, `route/static` (`type`: `itf`, `host`, `blackhole`), `itfparams/secondary`, `time/single`, dynamic
addresses of interfaces (`dynamic`), `itfparams` of IPv6. The names and values that are read are those of that description. A
backup may still show others: then the object is reported as incomplete or unsupported, and never imported as something else.

The API of a UTM 9.720 with one invented object of each of these kinds answered with these names and values, and they were brought in
completely; a date is written `2026-12-28`. Its backup was not seen yet.

Known, and not brought in: `mac_list/mac_list` (`address_list`, `host_list`), which a rule names in `source_mac_addresses`;
`time/group`; `route/policy`; interfaces that are not Ethernet or VLAN.

## Test data

`internal/utmimport/testdata/make.pl` makes an invented backup. Never commit a real one, nor a part of it.
