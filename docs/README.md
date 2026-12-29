# Documentation

New here? Install with [the guide with pictures](install-guide.md), follow [First steps](first-steps.md), and keep [Recovery](recovery.md) at hand.

## Use it

| Read | To |
|---|---|
| [Which machine to use](hardware.md) | choose processor, memory, disk and network cards |
| [Installing, with pictures](install-guide.md) | go from an empty machine to a working firewall, in the browser or at its screen; also [in Portuguese](pt-BR/install-guide.md) |
| [Installer image](iso.md) | make the image, and know how it is tried |
| [Installation](installation.md) | install on a Debian 13 that is there; upgrade, remove, MariaDB |
| [First steps](first-steps.md) | let the inside out, publish a server, connect a person |
| [The firewall of an office](office-firewall.md) | let the internal network use the Internet behind NAT, with guests and the usual rules; also [in Portuguese](pt-BR/office-firewall.md) |
| [How it decides](how-it-decides.md) | know in which order rules, NAT and VPN are looked at |
| [Connecting to the VPN](vpn-client.md) | set up OpenVPN and WireGuard on a computer or telephone |
| [Joining two offices with OpenVPN](site-to-site-openvpn.md) | join two BrickGate step by step, with pictures, rules and NAT; also [in Portuguese](pt-BR/site-to-site-openvpn.md) |
| [Joining two offices with IPsec](site-to-site-ipsec.md) | the same with IPsec; also [in Portuguese](pt-BR/site-to-site-ipsec.md) |
| [Joining two offices with WireGuard](site-to-site-wireguard.md) | the same with WireGuard; also [in Portuguese](pt-BR/site-to-site-wireguard.md) |
| [Network usage](network-usage.md) | see who uses the network, with ntopng |
| [Two links to the Internet](uplinks.md) | go on when a provider fails |
| [Intrusion prevention](intrusion-prevention.md) | recognise and block known attacks, with Snort |
| [Address lists](address-lists.md) | block by a published list, or by country |
| [Messages by mail](notifications.md) | be told when a service, a cable or a tunnel fails |
| [A limit of connections for each source](connection-limits.md) | slow down who tries passwords at a published server; also [in Portuguese](pt-BR/connection-limits.md) |
| [The firewall log on another server](remote-log.md) | send the log to rsyslog, Graylog or another collector; also [in Portuguese](pt-BR/remote-log.md) |
| [Metrics for Prometheus](prometheus.md) | watch the firewall with Prometheus and Grafana; also [in Portuguese](pt-BR/prometheus.md) |
| [Recovery](recovery.md) | get back in, restore, start again |

## Come from UTM 9

| Read | To |
|---|---|
| [Moving from UTM 9](import-from-utm.md) | import the backup of an Astaro / UTM 9 |
| [The console for who knows UTM 9](console.md) | find each page, and see what is different |
| [The backup file of UTM 9](utm-backup.md) | know what the importer reads |

## Programs and code

| Read | To |
|---|---|
| [API](api.md) | read and change the firewall with a program |
| [Architecture](architecture.md) | understand how it works inside |
| [Lab](lab.md) | test it with real packets |

The diagrams are drawn by [diagrams/make.py](diagrams/make.py): change the text there and run `make diagrams`.
