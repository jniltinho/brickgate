# The console, for who knows UTM 9

The console follows the way of working of UTM 9 from its public manual. Logo, icons, images and texts are our own.

The pages were compared with a running UTM 9.5, and the Advanced tab of the firewall and the forms of IPsec and SSL VPN
with a UTM 9.720. Its page has the same fixed width on every screen.

What UTM has on the same pages, and is not here: source MAC addresses in a rule,
policy routes, link aggregation, uplink balancing and multipath rules, proxy ARP, the default route metric, roles of
administrators, and groups of users.

## Where things are

| UTM 9 | Here |
|---|---|
| Dashboard | Dashboard |
| Management › System Settings › Hostname | Management › System settings › System |
| Management › System Settings › Shell Access | Management › System settings › Shell access: networks and port |
| Management › WebAdmin Settings › General | Management › Console settings › Console access |
| Management › WebAdmin Settings › HTTPS Certificate | Management › Console settings › HTTPS certificate |
| Management › WebAdmin Settings › RESTful API | Management › Console settings › API: tokens; the API itself is another one, see [api.md](api.md) |
| Management › Backup/Restore | Management › Backup/Restore |
| Management › Notifications | Management › Notifications: by mail, for seven kinds of events; see [notifications.md](notifications.md) |
| WebAdmin changelog | Management › Changelog, and Access log |
| Definitions & Users › Network Definitions, Service Definitions, Time Period Definitions, Users & Groups | Definitions & Users, the same pages; no user groups |
| Interfaces & Routing › Interfaces, Static Routing | Interfaces & Routing, the same pages |
| Network Services › DNS, DHCP, NTP | Network Services, the same pages |
| Network Protection › Firewall › Rules, ICMP, Advanced | Network Protection › Firewall, the same tabs |
| Network Protection › Firewall › Country Blocking | A network definition of the type *Country*, used in a rule: see [address-lists.md](address-lists.md) |
| Network Protection › NAT › Masquerading, NAT | Network Protection › NAT, the same tabs |
| Site-to-site VPN › IPsec, SSL | Site-to-site VPN › IPsec, OpenVPN, and WireGuard, which UTM 9 does not have |
| Remote Access › SSL | Remote Access › OpenVPN |
| — | Remote Access › WireGuard |
| Logging & Reporting › Network Protection, View Log Files | Logging & Reporting › Firewall log |
| Logging & Reporting › Network Usage | Logging & Reporting › Network usage, with ntopng: see [network-usage.md](network-usage.md) |
| Management › Backup/Restore, of a UTM 9 | Management › Import from UTM: see [import-from-utm.md](import-from-utm.md) |
| Support › Tools, and `tcpdump` in the shell | Support › Packet capture |

DHCP relay, DHCP for IPv6, dynamic DNS, web, mail, wireless and web server protection, RED, high availability and the other
kinds of VPN do not exist here.

## What is different, and why

| Here | Why |
|---|---|
| The page fills the width of the screen; sizes grow up to 4K | UTM has a fixed page of about 980 pixels |
| A risky change is undone after a minute without a confirmation, over a new connection | UTM applies at once, and a mistake over the network locks you out |
| "Any" as destination does not open the firewall itself; a rule has to name one of its addresses | UTM does not say what it does; an open rule must not open the console |
| A change of any kind is a revision, to which you can return | In UTM only a backup brings the past back |
| Opening the console or SSH to everyone needs an acknowledgement | They are what is attacked first |
| The console says before saving when your own address, or the address of the console, goes away | |
| A VPN client file is delivered once; a new one makes the old one stop | The firewall keeps no private key of a user |
| Actions of a line are in one menu | Fewer buttons in long lists |

## Firewall › Advanced, IPsec and SSL VPN

| UTM 9 | Here |
|---|---|
| Connection tracking helpers: FTP, IRC, PPTP, TFTP; the first three on | FTP and TFTP, both off. IRC and PPTP do not exist |
| TCP window scaling, strict TCP sessions, packet length | No setting: Linux decides |
| Block invalid packets, off at first; log them in another box | *Block invalid packets*, on at first; what it drops is logged |
| Spoof protection: a list, off at first | *Anti-spoofing*, on at first |
| Log FTP data connections and unique DNS requests | Do not exist; a rule can log |
| IPsec: a remote gateway and a policy are objects of their own | They are part of the connection. A policy that several connections use is chosen in each |
| IPsec: the key is typed in the form of the gateway | It is set after saving, and never shown again |
| IPsec: strict routing, bind to interface, compression, RSA key | Do not exist. A certificate takes the place of the RSA key |
| IPsec: IKEv1 only | IKEv2, or IKEv1 |
| IPsec: dead peer detection and NAT traversal can be turned off | Always on |
| SSL site-to-site: one port, protocol and cipher for all | Each connection has its port and protocol; the ciphers are fixed, without compression |
| SSL: the server listens on every address, or one | On one, as WireGuard does, chosen in *Listen on*. A server from before that has none goes on, with a warning, until it is changed |
| SSL remote access: users and groups | Users |

The policies that UTM brings use MD5, which is refused here. For a tunnel with a UTM 9 make a policy there that is equal
to *Compatible*: AES 256, SHA2 256, group 14 and 28800 seconds for IKE; AES 256, SHA2 256 (not the one of 96 bit), group
14 and 3600 seconds for IPsec. Here choose *IKEv1* and *Compatible*, with the same key in both. *Strict policy* and
*Compression* stay off there, and the VPN ID empty. Checked with a UTM 9.720 (`TestUTM`): IPv4 in both directions, made by
either end. IPv6 inside such a tunnel was not tried.

## Lists and forms

- A form that adds or edits opens in a dialog over the list, not beside it as in UTM. Leaving it with changes asks first. What is seldom needed is under **Advanced**.
- A new rule is the last one, or goes to the **Position** chosen in its form, in the same change.
- The search, the type, the order and the page of a list are in its address: Back and a copied address bring them. The
  lines per page (10 to 250) are remembered by the browser. Rules are always in their order.
- The **i** of a line opens its details: content, who uses it with a link and the place in the menu, what it uses, and
  when, by whom and from where it was changed last.
- Every list has pages, also the changelog, the access log (its last 5000 lines), the backups, the connections and the
  search in the firewall log. The live log has none: it shows what arrives.
- Settings are in boxes, each with its own **Apply**: what was typed in another box stays there, not saved.
- Several lines can be chosen and turned on, turned off or deleted in one change. When one is in use, none is deleted.

## Time periods

A rule can hold only in a time period, chosen under **Advanced** in its form. The list shows it with *Holds now*, *Not
now* or *Over*, by the clock and the time zone of the firewall, not those of the browser.

- An end that is not after the start is on the next day, and belongs to the day it starts on: Friday from 22:00 to 06:00
  ends on Saturday. From 00:00 to 00:00 is the whole day.
- Outside its period a rule is as if it were off: the rules after it decide.
- When a period ends, connections that are open go on; only new ones are refused.
- Summer time counts. An hour that the clocks skip begins or ends at the moment of the change.
- The kernel starts and ends the periods, also while BrickGate is stopped. The dashboard warns when rules have periods and no time server
  keeps the clock right.

## DNS, DHCP and time

All three are off until you name a network or make a server. The firewall opens their ports by itself, only for those
networks and only where they are; "Any" is refused.

- **DNS**: the firewall asks from the root servers on, or its forwarders. A request route sends one domain to other
  servers, such as those of a company. With **DNSSEC** on, forwarders and servers of request routes have to pass the
  signatures on; mark the route *Not signed* when they do not.
- While the resolver is on, the firewall asks itself too, and not the name servers of *Organizational*.
- **DHCP** is for IPv4. A static address is part of the host: *DHCP server* and *MAC addresses* in its definition. It may
  be inside the range or not. *Leases* shows who has an address, and makes a definition from it.
- Who gets an address is decided there and not by the rules, which never see those packets.
- An address that another client has now is refused for a host, with the time until which it is taken.
- **NTP**: the firewall answers once its own clock is right. chrony keeps it, in place of systemd-timesyncd.

## IPsec with certificates

Save the connection with *Certificate* as its authentication, download *Certificate of this end* from its actions, and
give that file to the administrator of the other firewall. Then paste theirs in *Certificate of the other end*. Neither
is secret, but make sure that the one you get is really theirs: exactly that one is accepted, whoever signed it. It lasts
ten years; to replace that of this end, make the connection again. Another maker's gateway must accept a certificate
that is signed by itself, and call this end by the name in it.

## Packet capture

*Support › Packet capture* shows the headers of the packets of one interface while they come, and gives the file for
Wireshark. Only administrators see it, and the access log says who captured what and who downloaded it.

- It ends after the minutes you gave (at most 10), at 100 MB, or at a tenth of the free disk.
- Without *Whole packets* it keeps 128 bytes of each one: enough for the headers.
- The icon at the end of a line of the firewall log opens the page with its interface, addresses and port.
- On a card with VLANs, the packets of the VLANs are seen too. Those of a tunnel are seen inside it on its own
  interface, and encrypted on the outer one.

At the terminal, `sudo brickgate capture` opens the last one in termshark: see [recovery.md](recovery.md).

## Shell access

*Management › System settings › Shell access* is about the SSH server of the machine:

- The switch stops the server and closes its port. Who is signed in stays.
- **Sign-in of root** starts as *As this machine has it*: BrickGate then writes nothing to the SSH server, except the
  authorized keys. Any other choice also makes the port and the two kinds of authentication those of the page. They go to
  `/etc/ssh/sshd_config.d/00-brickgate.conf`, and the agent asks the server whether it follows them.
- **loginuser** is made by the package for signing in without being root, as in UTM. It has no password until you give it
  one, here, or a key, and no privilege: `su -` with the password of root, given here too, makes it root. With that, *Sign-in
  of root* can be *Never*. It stays when the package is removed.
- Authorized keys are in `/etc/ssh/brickgate/`, besides `~/.ssh/authorized_keys`.
- A change here is undone unless it is confirmed: try a new sign-in before that.
- A password goes to the machine at once. It is not in the configuration, the backups, the changelog or the logs.

Removing the package takes these files away. The host name, the time zone and the passwords stay. The host name of the
configuration is also that of the machine, from this version on.

For whoever changes the console: `npx vp dev` in `frontend/` has at `/components` every piece in every state.

## Second factor

Click your name at the top to turn yours on: read the picture with an application for codes, type a code, and keep the ten recovery
codes. From then on the sign-in asks for a code after the password; each code and each recovery code works once.

- *Management › Console settings › Console access › Demand a second factor* asks it from everybody. Who has none can do nothing
  before setting it up, so yours has to come first. Until then who knows the password of such an account could set it up: the
  list of users shows who has none.
- An administrator removes the one of somebody else in the list of users. For the last administrator there is
  [the command at the machine](recovery.md#i-lost-the-password).
- The codes depend on the time: keep *Time* right. The recovery codes do not.
- Tokens of the API are not asked for a code. The VPN does not ask for one yet.
