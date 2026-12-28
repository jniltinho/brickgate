# The console, for who knows UTM 9

The console follows the way of working of UTM 9 from its public manual. Logo, icons, images and texts are our own.

The pages were compared with a running UTM 9.5. **Not compared yet:** the Advanced tab of the firewall, and the forms of
IPsec and SSL VPN, which its licence had turned off
([refine-console-parity](../openspec/changes/refine-console-parity/tasks.md), task 3.3).

What UTM has on the same pages, and is not here: source MAC addresses in a rule, country blocking,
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
| Management › Backup/Restore | Management › Backup/Restore |
| WebAdmin changelog | Management › Changelog, and Access log |
| Definitions & Users › Network Definitions, Service Definitions, Time Period Definitions, Users & Groups | Definitions & Users, the same pages; no user groups |
| Interfaces & Routing › Interfaces, Static Routing | Interfaces & Routing, the same pages |
| Network Protection › Firewall › Rules, ICMP, Advanced | Network Protection › Firewall, the same tabs |
| Network Protection › NAT › Masquerading, NAT | Network Protection › NAT, the same tabs |
| Site-to-site VPN › IPsec, SSL | Site-to-site VPN › IPsec, OpenVPN |
| Remote Access › SSL | Remote Access › OpenVPN |
| Logging & Reporting › Network Protection, View Log Files | Logging & Reporting › Firewall log |
| Logging & Reporting › Network Usage | Logging & Reporting › Network usage, with ntopng: see [network-usage.md](network-usage.md) |

Country blocking, DNS, DHCP, NTP, web, mail, wireless and web server protection, RED, high availability and the other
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
- The kernel starts and ends the periods, also while go-astaro is stopped. The dashboard warns when rules have periods and no time server
  keeps the clock right.

## Shell access

*Management › System settings › Shell access* is about the SSH server of the machine:

- The switch stops the server and closes its port. Who is signed in stays.
- **Sign-in of root** starts as *As this machine has it*: go-astaro then writes nothing to the SSH server, except the
  authorized keys. Any other choice also makes the port and the two kinds of authentication those of the page. They go to
  `/etc/ssh/sshd_config.d/00-go-astaro.conf`, and the agent asks the server whether it follows them.
- **loginuser** is made by the package for signing in without being root, as in UTM. It has no password until you give it
  one, here, or a key, and no privilege: `su -` with the password of root, given here too, makes it root. With that, *Sign-in
  of root* can be *Never*. It stays when the package is removed.
- Authorized keys are in `/etc/ssh/go-astaro/`, besides `~/.ssh/authorized_keys`.
- A change here is undone unless it is confirmed: try a new sign-in before that.
- A password goes to the machine at once. It is not in the configuration, the backups, the changelog or the logs.

Removing the package takes these files away. The host name, the time zone and the passwords stay. The host name of the
configuration is also that of the machine, from this version on.

For whoever changes the console: `npx vp dev` in `frontend/` has at `/components` every piece in every state.
