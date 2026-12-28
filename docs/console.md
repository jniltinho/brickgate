# The console, for who knows UTM 9

The console follows the way of working of UTM 9 from its public manual. Logo, icons, images and texts are our own.

**Not done yet:** a comparison of each page, side by side with an installed UTM, at the three resolutions. It needs a machine
with the licence of its owner ([lab.md](lab.md) says how to make one) and belongs to the change
[refine-console-parity](../openspec/changes/refine-console-parity/tasks.md), which also brings the icons, the scrolling
lists and the form beside the list.

## Where things are

| UTM 9 | Here |
|---|---|
| Dashboard | Dashboard |
| Management › System Settings › Hostname | Management › System settings › System |
| Management › System Settings › Shell Access | Management › System settings › Shell access: networks and port |
| Management › WebAdmin Settings › General | Management › System settings › Console access |
| Management › WebAdmin Settings › HTTPS Certificate | Management › Certificate |
| Management › Backup/Restore | Management › Backup and restore |
| WebAdmin changelog | Management › Changelog, and Access log |
| Definitions & Users › Network Definitions, Service Definitions, Users & Groups | Definitions and users, the same pages; no user groups |
| Interfaces & Routing › Interfaces, Static Routing | Interfaces and routing, the same pages |
| Network Protection › Firewall › Rules, ICMP, Advanced | Network protection › Firewall, the same tabs |
| Network Protection › NAT › Masquerading, NAT | Network protection › NAT, the same tabs |
| Site-to-site VPN › IPsec, SSL | Site-to-site VPN › IPsec, OpenVPN |
| Remote Access › SSL | Remote access › OpenVPN |
| Logging & Reporting › Network Protection, View Log Files | Logging and reporting › Firewall log |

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
