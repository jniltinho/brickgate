"""The diagrams of the documentation: python3 docs/diagrams/make.py [name...] writes a PNG for each function below.

Those of the guides that are in Portuguese too are drawn again with the texts of pt-BR.json, into pt-BR/.
Needs Pillow, to measure the texts, rsvg-convert, and the font Noto Sans. The addresses are those reserved for examples.
"""
import functools, json, os, subprocess, sys
from html import escape

from PIL import ImageFont

HERE = os.path.dirname(os.path.abspath(__file__))
INK, SOFT, LINE, PAPER = "#1c2733", "#5a6978", "#8b9aa9", "#f6f8fa"
# fill, border: what a box is
KINDS = {
    "plain": ("#ffffff", "#c3ced8"),
    "web": ("#e8f1fc", "#3b7dc4"),
    "root": ("#fdeceb", "#d0342c"),
    "good": ("#e9f6ee", "#2f8f57"),
    "warn": ("#fdf4e0", "#c98a12"),
    "vpn": ("#f1ecfb", "#7a55c0"),
}
WORDS, FOLDER = {}, "" # of the language that is drawn


def say(text):
    return WORDS.get(text, text)


@functools.cache
def font(size, bold):
    path = subprocess.run(["fc-match", "-f", "%{file}", "Noto Sans" + ":bold" * bold], capture_output=True, text=True, check=True).stdout
    return ImageFont.truetype(path, size)


def width(text, size, bold=False):
    return font(size, bold).getlength(text)


class Picture:
    def __init__(self, w, h, title, about):
        self.w, self.h, self.under, self.over = w, h, [], []
        self.text(48, 62, title, 34, bold=True)
        self.text(48, 98, about, 20, color=SOFT)
        self.over.append(f'<rect x="0" y="0" width="{w}" height="8" fill="#c8202a"/>')

    def text(self, x, y, text, size=18, bold=False, color=INK, middle=False):
        text = say(text)
        long = width(text, size, bold)
        left = x - long / 2 if middle else x
        assert left >= 0 and left + long <= self.w, f"outside the picture: {text}"
        self.over.append(f'<text x="{x}" y="{y}" font-size="{size}" font-weight="{700 if bold else 400}" fill="{color}" text-anchor="{"middle" if middle else "start"}">{escape(text)}</text>')

    def box(self, x, y, w, h, title, *lines, kind="plain", number=None, size=21, small=17):
        fill, border = KINDS[kind]
        title, lines = say(title), [say(t) for t in lines]
        self.over.append(f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="8" fill="{fill}" stroke="{border}" stroke-width="2"/>')
        step = small + 7
        top = y + (h - size - step * len(lines)) / 2 + size * 0.86
        for i, (text, s, bold) in enumerate([(title, size, True)] + [(t, small, False) for t in lines]):
            assert width(text, s, bold) <= w - 20, f"does not fit in {w - 20}: {text} ({width(text, s, bold):.0f})"
            self.text(x + w / 2, top + (i * step + 3 if i else 0), text, s, bold, INK if not i else SOFT, middle=True)
        assert size + step * len(lines) <= h - 12, f"too many lines: {title}"
        if number:
            self.over.append(f'<circle cx="{x}" cy="{y}" r="17" fill="{SOFT if kind == "plain" else border}"/>')
            self.text(x, y + 6, str(number), 18, True, "#fff", middle=True)

    def group(self, x, y, w, h, label, kind="plain", note=""):
        border = KINDS[kind][1]
        label = say(label)
        self.under.append(f'<rect x="{x}" y="{y}" width="{w}" height="{h}" rx="12" fill="#fff" stroke="{border}" stroke-width="2" stroke-dasharray="7 5"/>')
        self.text(x + 18, y + 32, label, 20, True, border if kind != "plain" else INK)
        if note:
            self.text(x + 18 + width(label, 20, True) + 12, y + 32, note, 17, color=SOFT)

    def arrow(self, *points, label="", at=None, color=LINE, both=False, dash=False, middle=True):
        """at is the place of the label; without it, the middle of the first stretch"""
        ends = f'marker-end="url(#{color[1:]})"' + (f' marker-start="url(#{color[1:]})"' if both else "")
        self.under.append(f'<polyline points="{" ".join(f"{a},{b}" for a, b in points)}" fill="none" stroke="{color}" stroke-width="3" stroke-linejoin="round" {ends}{" stroke-dasharray=" + chr(34) + "8 6" + chr(34) if dash else ""}/>')
        if label:
            (a, b), (c, d) = points[:2]
            x, y = at or ((a + c) / 2, (b + d) / 2 - 10)
            for i, line in enumerate(label.split("\n")):
                self.text(x, y + i * 22, line, 17, color=SOFT, middle=middle)

    def save(self, name):
        colors = {LINE} | {b for _, b in KINDS.values()}
        marks = "".join(f'<marker id="{c[1:]}" viewBox="0 0 10 10" refX="8.500" refY="5" markerWidth="5" markerHeight="5" orient="auto-start-reverse"><path d="M0 0 10 5 0 10z" fill="{c}"/></marker>' for c in sorted(colors))
        svg = (f'<svg xmlns="http://www.w3.org/2000/svg" width="{self.w}" height="{self.h}" font-family="Noto Sans, sans-serif"><defs>{marks}</defs>'
               f'<rect width="100%" height="100%" fill="{PAPER}"/>{"".join(self.under)}{"".join(self.over)}</svg>')
        subprocess.run(["rsvg-convert", "-z", "1.500", "-o", os.path.join(HERE, FOLDER, name + ".png")], input=svg.encode(), check=True)


def architecture():
    p = Picture(1400, 980, "Architecture", "Two processes: the one that listens to the network has no rights, and the one with rights does not listen to it")
    p.box(60, 180, 230, 100, "Browser", "the console, in Vue 3")
    p.box(60, 320, 230, 100, "Program", "a token of the API")
    p.group(410, 140, 930, 800, "The firewall", note="Debian 13, one binary: BrickGate")
    p.box(450, 210, 380, 180, "brickgate server", "user brickgate, without capabilities", "pages, API, sessions, who may do what", "checks each configuration", kind="web", size=24)
    p.box(980, 210, 320, 180, "Database", "SQLite, or MariaDB", "revisions, accounts, sessions,", "changelog, measures")
    p.box(450, 510, 380, 180, "brickgate agent", "root; not on the network", "checks it again, applies, confirms, undoes", "keeps the last good one and the VPN keys", kind="root", size=24)
    p.arrow((290, 230), (450, 230), label="HTTPS 4444", at=(350, 218))
    p.arrow((290, 370), (450, 370), label="HTTPS 4444", at=(350, 358))
    p.arrow((830, 300), (980, 300), both=True)
    p.arrow((640, 390), (640, 510), color=KINDS["root"][1], label="unix socket: a typed configuration,\nnever a command, a path or a file", at=(660, 442), middle=False)
    p.box(980, 430, 320, 100, "nftables, in the kernel", "one table, replaced at once", kind="good")
    p.box(980, 550, 320, 100, "systemd-networkd", "addresses, VLANs, routes", kind="good")
    p.box(980, 670, 320, 100, "Firewall log", "the server only reads it", kind="good")
    p.arrow((830, 560), (905, 560), (905, 480), (980, 480))
    p.arrow((830, 600), (980, 600))
    p.arrow((830, 640), (905, 640), (905, 720), (980, 720))
    p.arrow((640, 690), (640, 820))
    p.box(450, 820, 200, 90, "VPN", "OpenVPN, strongSwan,", "WireGuard", kind="vpn", small=16)
    p.box(670, 820, 200, 90, "Services", "unbound, Kea,", "chrony", kind="good", small=16)
    p.box(890, 820, 200, 90, "Capture", "tcpdump, with", "a user of its own", small=16)
    p.box(1110, 820, 190, 90, "Usage", "ntopng, Redis;", "optional", small=16)
    p.arrow((640, 790), (770, 790), (770, 820))
    p.arrow((770, 790), (990, 790), (990, 820))
    p.arrow((990, 790), (1205, 790), (1205, 820))
    p.box(60, 560, 290, 160, "If both processes stop", "the rules stay in the kernel,", "and are in place before the", "network when it starts", kind="warn", size=20)
    p.save("architecture")


def network():
    p = Picture(1400, 800, "Where the firewall stands", "Each network has a card or a VLAN of its own, and what goes from one to another passes through the rules")
    p.box(560, 150, 280, 90, "Internet", "IPv4 and IPv6")
    p.box(500, 340, 400, 150, "BrickGate", "firewall, NAT, VPN", "DNS, DHCP and time for the inside", "closed until a rule opens", kind="root", size=26)
    p.arrow((700, 240), (700, 340), both=True, label="External: 203.0.113.2/24", at=(716, 296), middle=False)
    for x, name, card, address, who, kind in (
        (60, "Internal", "eth1", "10.0.0.1/24", "computers; go out by masquerading", "good"),
        (500, "Servers", "eth2", "198.51.100.1/24", "published with DNAT, or without NAT", "web"),
        (940, "Guests", "eth1, VLAN 20", "10.0.20.1/24", "only web and DNS", "warn"),
    ):
        p.box(x, 620, 400, 120, name, f"{card}: {address}", who, kind=kind)
    p.arrow((560, 490), (560, 555), (260, 555), (260, 620), both=True)
    p.arrow((700, 490), (700, 620), both=True)
    p.arrow((840, 490), (840, 555), (1140, 555), (1140, 620), both=True)
    p.box(60, 350, 280, 130, "Person at home", "OpenVPN or WireGuard", "reaches what the", "profile allows", kind="vpn")
    p.arrow((340, 415), (500, 415), both=True, color=KINDS["vpn"][1], dash=True)
    p.box(1060, 350, 280, 130, "Another office", "OpenVPN or IPsec", "both networks see", "each other", kind="vpn")
    p.arrow((900, 415), (1060, 415), both=True, color=KINDS["vpn"][1], dash=True)
    p.save("network")


def packet():
    p = Picture(1400, 1060, "The way of a packet", "In which order the firewall decides. The first match ends the search")
    p.box(60, 150, 300, 100, "A packet arrives", "on a card, a VLAN or a VPN")
    p.box(440, 150, 380, 100, "Is the source possible here?", "anti-spoofing", number=1)
    p.box(900, 150, 440, 100, "Destination NAT", "DNAT, full NAT and 1:1 change where it goes", number=2)
    p.arrow((360, 200), (440, 200))
    p.arrow((820, 200), (900, 200))
    p.box(1090, 330, 250, 80, "For whom is it?", number=3)
    p.arrow((1215, 250), (1215, 330))
    p.group(60, 330, 460, 610, "The firewall itself", "web")
    p.group(580, 450, 760, 490, "Another machine", "root")
    p.arrow((1090, 370), (520, 370), label="an address of the firewall", at=(800, 358))
    p.arrow((1215, 410), (1215, 450))
    p.text(1075, 436, "another address", 17, color=SOFT)
    for i, (a, b, k) in enumerate((("Known connection", "passes", "good"), ("Invalid", "dropped", "root"), ("Console, SSH and ping", "for the networks and answers that you chose", "good"),
                                   ("Your rules", "that name an address of the firewall", "plain"), ("DNS, DHCP, time and VPN ports", "opened by their own pages", "good"), ("Everything else", "dropped and logged", "root"))):
        p.box(90, 385 + i * 90, 400, 74, a, b, kind=k, size=19, small=16)
    for i, (a, b, k) in enumerate((("Known connection", "passes", "good"), ("Invalid", "dropped", "root"), ("Automatic rules of the NAT", "of what you published", "good"))):
        p.box(610, 505 + i * 105, 330, 84, a, b, kind=k, size=19, small=16)
    for i, (a, b, k) in enumerate((("Your rules, in their order", "allow, drop or reject", "warn"), ("Automatic rules of the VPN", "of profiles and connections", "vpn"), ("Everything else", "dropped and logged", "root"))):
        p.box(980, 505 + i * 105, 330, 84, a, b, kind=k, size=19, small=16)
    for i in range(5):
        p.arrow((290, 459 + i * 90), (290, 475 + i * 90))
    for y in (589, 694):
        p.arrow((775, y), (775, y + 21))
        p.arrow((1145, y), (1145, y + 21))
    p.arrow((940, 757), (960, 757), (960, 547), (980, 547))
    p.box(610, 840, 700, 76, "Source NAT", "of what was allowed: masquerading, SNAT, and none for who has public addresses", number=4, size=19, small=16)
    p.text(60, 990, "A drop of yours stops what an automatic rule of the VPN would allow, and not what the automatic rule of a NAT allows:", 19, bold=True)
    p.text(60, 1020, "for that, turn off the automatic rule of that NAT and write yours.", 19)
    p.save("packet")


def change():
    p = Picture(1400, 900, "The life of a change", "A mistake does not lock you out: what could do it is undone unless you confirm it")
    y = 160
    for i, (t, a, b, k) in enumerate((("You save", "in the console, or", "with the API", "plain"), ("The server checks", "and stores a revision", "as pending", "web"), ("The agent checks", "again, and asks", "nft -c about the rules", "root"), ("It is applied", "all rules at once; closed", "while the network changes", "root"))):
        p.box(60 + i * 335, y, 275, 130, t, a, b, kind=k, number=i + 1)
        if i:
            p.arrow((60 + i * 335 - 60, y + 65), (60 + i * 335, y + 65))
    p.box(440, 410, 520, 110, "Could it cut you off?", "access to the console, addresses, routes, VPN, SSH", kind="warn", number=5)
    p.arrow((1202, 290), (1202, 465), (960, 465))
    p.box(60, 410, 260, 110, "Active", "it is the last good one", kind="good")
    p.arrow((440, 465), (320, 465), label="no")
    p.box(440, 640, 520, 110, "The console asks to keep it", "over a new connection, which proves that you get in", kind="warn", number=6)
    p.arrow((700, 520), (700, 640), label="yes", at=(716, 586), middle=False)
    p.arrow((440, 695), (190, 695), (190, 520), label="you confirm in time", at=(312, 683), color=KINDS["good"][1])
    p.box(1060, 620, 280, 150, "Undone", "the last good one is back:", "rules, addresses, routes", "and VPN", kind="root")
    p.arrow((960, 695), (1060, 695), color=KINDS["root"][1])
    p.text(60, 830, "No answer in the time shown, an error, or a process that stops: the last good one is back. After a power cut the machine starts with it.", 19)
    p.save("change")


def vpn():
    p = Picture(1400, 950, "The four VPNs", "Two for people, two between offices. None opens a port to everything: OpenVPN and WireGuard on one address, IPsec to the other gateway")
    p.group(60, 140, 420, 330, "People", "vpn", "remote access")
    p.box(90, 195, 360, 115, "OpenVPN", "file, user and password", "UDP or TCP; one port for all", kind="vpn")
    p.box(90, 330, 360, 115, "WireGuard", "a key and a file, or QR code, per device", "UDP; faster and simpler on a telephone", kind="vpn")
    p.group(60, 530, 420, 330, "Offices", "web", "site to site")
    p.box(90, 585, 360, 115, "OpenVPN", "with another BrickGate", "each connection has its own port", kind="web")
    p.box(90, 720, 360, 115, "IPsec", "with other makers too, as UTM 9", "by key or by certificate", kind="web")
    p.box(590, 380, 270, 240, "BrickGate", "Listen on:", "the only address where", "OpenVPN and WireGuard", "open their port", kind="root", size=25)
    p.arrow((480, 305), (725, 305), (725, 380), color=KINDS["vpn"][1], label="the port opens by itself", at=(605, 293))
    p.arrow((480, 695), (725, 695), (725, 620), color=KINDS["web"][1], label="the port opens by itself", at=(605, 722))
    p.box(970, 195, 370, 220, "Profile", "which users, which networks", "Automatic firewall rule: on,", "they reach those networks;", "off, your own rules say what", kind="vpn")
    p.box(970, 585, 370, 220, "Connection", "networks here, networks there", "Automatic firewall rule: on,", "both sides reach each other;", "off, your own rules say what", kind="web")
    p.arrow((860, 430), (915, 430), (915, 305), (970, 305), color=KINDS["vpn"][1])
    p.arrow((860, 570), (915, 570), (915, 695), (970, 695), color=KINDS["web"][1])
    p.box(970, 450, 370, 100, "Your networks", "a drop rule of yours comes first", kind="good")
    p.arrow((1155, 415), (1155, 450))
    p.arrow((1155, 585), (1155, 550))
    p.text(60, 915, "Traffic for a VPN never leaves outside its tunnel, not even while the VPN starts again.", 19)
    p.save("vpn")


def setup():
    p = Picture(1400, 700, "From an empty machine to a firewall", "With the installer image. Nothing is open to the outside before the last step")
    steps = (("Write the image", "to a USB stick", "or a DVD", "plain"), ("Install", "Debian 13 and BrickGate,", "without a network", "plain"), ("At the screen", "say which card is inside,", "and its address", "warn"),
             ("Read the code", "address, fingerprint", "and a code good once", "warn"), ("In the browser", "administrator, Internet,", "internal network, access", "web"), ("Confirm", "or it is undone", "after three minutes", "good"))
    for i, (t, a, b, k) in enumerate(steps):
        row, col = divmod(i, 3)
        x, y = 60 + col * 460, 160 + row * 220
        p.box(x, y, 360, 130, t, a, b, kind=k, number=i + 1)
        if col:
            p.arrow((x - 100, y + 65), (x, y + 65))
    p.arrow((1160, 290), (1160, 335), (240, 335), (240, 380))
    p.group(60, 560, 1280, 90, "Already have a Debian 13?")
    p.text(78, 627, "apt install ./brickgate_amd64.deb, and then brickgate setup: the same questions in the terminal, undone after a minute without a confirmation.", 17, color=SOFT)
    p.save("setup")


def two_offices(name, waits, connects, tunnel):
    p = Picture(1500, 900, "Two offices, one network", "Each office keeps its own Internet and its own NAT. Only what goes to the other office enters the tunnel")
    V, G = KINDS["vpn"][1], KINDS["good"][1]
    for x, office in ((50, "Head office"), (1050, "Branch office")):
        p.group(x, 140, 400, 700, office, "web")
    p.box(80, 200, 340, 130, "BrickGate", waits, "External: 203.0.113.1", "Internal: 10.0.0.1", kind="root", number=1)
    p.box(1080, 200, 340, 130, "BrickGate", connects, "External: 192.168.77.2", "Internal: 10.9.0.1", kind="root", number=2)
    p.box(80, 470, 340, 90, "Internal network", "10.0.0.0/24", kind="good")
    p.box(1080, 470, 340, 90, "Internal network", "10.9.0.0/24", kind="good")
    p.box(80, 690, 160, 100, "Server", "10.0.0.20")
    p.box(260, 690, 160, 100, "Computers", "by DHCP")
    p.box(1080, 690, 160, 100, "Computers", "by DHCP")
    p.box(1260, 690, 160, 100, "Printer", "10.9.0.30")
    for x in (250, 1250):
        p.arrow((x, 330), (x, 470), both=True)
        for d in (-90, 90):
            p.arrow((x, 560), (x, 625), (x + d, 625), (x + d, 690), both=True)
    p.arrow((420, 235), (1080, 235), color=V, both=True)
    p.text(750, 222, tunnel, 19, True, V, middle=True)
    p.box(490, 330, 250, 110, "Internet", "sees only the tunnel", "and the two addresses")
    p.box(810, 330, 210, 110, "Router", "of the provider, with", "NAT: 198.51.100.7", kind="warn")
    p.arrow((420, 300), (455, 300), (455, 385), (490, 385), both=True)
    p.arrow((740, 385), (810, 385), both=True)
    p.arrow((1020, 385), (1050, 385), (1050, 300), (1080, 300), both=True)
    p.box(490, 520, 530, 130, "To the other office", "10.9.0.0/24 or 10.0.0.0/24: into the tunnel", "with its own address, no NAT", kind="vpn")
    p.box(490, 690, 530, 130, "To the Internet", "everything else: out by its own provider", "masquerading, as before", kind="good")
    p.save(name)


def site_to_site():
    two_offices("site-to-site", "the server end: waits", "the client end: connects", "the tunnel: OpenVPN, UDP 1195, encrypted")


def site_to_site_ipsec():
    two_offices("site-to-site-ipsec", "respond only: waits", "initiates: connects", "the tunnel: IPsec, UDP 500 and 4500, encrypted")


def two_columns(name, subtitle, heads, columns, link, foot, both=False):
    p = Picture(1500, 960, "The order of the work", subtitle)
    kinds = ("plain", "plain", "warn", "good", "vpn")
    for x, head, steps in zip((50, 820), heads, columns):
        p.group(x, 140, 630, 710, head, "web")
        for i, (n, title, line) in enumerate(steps):
            y = 200 + 130 * i
            p.box(x + 50, y, 530, 96, title, line, kind=kinds[i], number=n)
            if i:
                p.arrow((x + 315, y - 34), (x + 315, y))
    p.arrow((630, 508), (870, 508), color=KINDS["warn"][1], both=both)
    for y, line in zip((458, 484, 538), link):
        p.text(750, y, line, 17, color=SOFT, middle=True)
    p.text(50, 910, foot, 19, True)
    p.save(name)


UP = (7, "The tunnel says Up", "try it from a computer, not from the firewall")
RULES = ((6, "Rules", "what the branch may do here"), (6, "Rules", "what the head office may do here"))


def site_to_site_steps():
    two_columns("site-to-site-steps", "Two people, or one with both consoles open. The file is what joins the two ends",
        ("Head office: the server end", "Branch office: the client end"),
        (((1, "Name the other network", "Definitions: Branch office, 10.9.0.0/24"),
          (2, "New connection, Server", "public address, port, both networks; turn it on"),
          (4, "File for the other end", "Make and download: Branch.ovpn"), RULES[0], UP),
         ((1, "Name the other network", "Definitions: Head office, 10.0.0.0/24"),
          (3, "New connection, Client", "only both networks; turn it on"),
          (5, "Import the file", "Actions: Import the file"), RULES[1], UP)),
        ("has a key:", "send it", "by a safe way"),
        "The port of the tunnel opens by itself at the head office. No NAT rule and no route is needed in either BrickGate.")


def site_to_site_ipsec_steps():
    two_columns("site-to-site-ipsec-steps", "Two people, or one with both consoles open. The same key and the same policy at both ends",
        ("Head office: waits", "Branch office: connects"),
        (((1, "Name the other end", "its network, and the address of its firewall"),
          (2, "New connection, Respond only", "gateway, networks, identities; turn it on"),
          (4, "Set the key: Generate", "copy it now, it is not shown again"), RULES[0], UP),
         ((1, "Name the other end", "its network, and the address of its firewall"),
          (3, "New connection, Initiate", "the same, identities exchanged; turn it on"),
          (5, "Set the key", "the one of the head office"), RULES[1], UP)),
        ("the key:", "send it", "by a safe way"),
        "UDP 500 and 4500 and ESP open by themselves, only for the gateway of the connection. No NAT rule and no route is needed.")


def site_to_site_wireguard():
    two_offices("site-to-site-wireguard", "listens: waits", "has a gateway: connects", "the tunnel: WireGuard, UDP 51821, encrypted")


def site_to_site_wireguard_steps():
    two_columns("site-to-site-wireguard-steps", "Two people, or one with both consoles open. Each end makes its own key, and only the public one travels",
        ("Head office: waits", "Branch office: connects"),
        (((1, "Name the other network", "Definitions: Branch office, 10.9.0.0/24"),
          (2, "New connection, Listen on", "its address, port, both networks; turn it on"),
          (4, "Key of the branch", "copy it there, paste it here"), RULES[0], UP),
         ((1, "Name the other end", "its network, and the address of its firewall"),
          (3, "New connection, Remote gateway", "the head office, both networks; turn it on"),
          (5, "Key of the head office", "copy it there, paste it here"), RULES[1], UP)),
        ("public keys", "travel:", "compare them"),
        "UDP 51821 opens by itself at the head office, on one address only. No NAT rule and no route is needed.", both=True)


def site_to_site_packet():
    p = Picture(1500, 880, "One packet, two firewalls", "A computer of the branch opens a page of the server of the head office. Both firewalls look at it")
    V = KINDS["vpn"][1]
    p.group(50, 140, 660, 480, "Branch office", "web")
    p.group(790, 140, 660, 480, "Head office", "web")
    p.box(90, 200, 270, 100, "Computer", "10.9.0.50")
    p.box(90, 370, 270, 110, "Rules of the branch", "Internal to Head office:", "may it leave?", kind="warn", number=1)
    p.box(400, 370, 270, 110, "No NAT", "masquerading is only for", "what leaves by External", kind="good", number=2)
    p.box(400, 520, 270, 80, "Into the tunnel", "encrypted", kind="vpn", number=3)
    p.box(830, 520, 270, 80, "Out of the tunnel", "is the source of the branch?", kind="vpn", number=4)
    p.box(830, 370, 270, 110, "Rules of the head office", "Branch office to the server:", "may it come in?", kind="warn", number=5)
    p.box(1140, 370, 270, 110, "Server", "10.0.0.20, sees", "10.9.0.50 as the source")
    p.arrow((225, 300), (225, 370))
    p.arrow((360, 425), (400, 425))
    p.arrow((535, 480), (535, 520))
    p.arrow((670, 560), (830, 560), color=V)
    p.text(750, 545, "tunnel", 17, True, V, middle=True)
    p.arrow((965, 520), (965, 480))
    p.arrow((1100, 425), (1140, 425))
    p.text(1140, 250, "The answer goes back the same way", 17, color=SOFT)
    p.text(1140, 274, "and needs no rule of its own.", 17, color=SOFT)
    p.box(50, 670, 680, 150, "Automatic firewall rule: on", "both firewalls allow everything between the two networks;", "a drop rule of yours still comes first", kind="good", size=22)
    p.box(770, 670, 680, 150, "Automatic firewall rule: off", "nothing passes without a rule of yours, in both firewalls:", "in the one it leaves, and in the one it enters", kind="warn", size=22)
    p.save("site-to-site-packet")


def behind_routers(name, good, other, rows, foot):
    p = Picture(1500, 800, "When a firewall is behind the router of the provider", "The end that connects needs nothing there. The end that waits needs its port forwarded")
    p.group(50, 140, 1400, 270, good, "good")
    p.group(50, 440, 1400, 270, other, "warn")
    for y, kind, boxes in zip((220, 520), ("good", "warn"), rows):
        for x, box, k in zip((90, 570, 1050), boxes, ("root", kind, "root")):
            p.box(x, y, 370, 130, *box, kind=k)
        for x in (460, 940): # the arrow goes to the end that waits
            p.arrow(*((x + 110, y + 65), (x, y + 65))[::1 if kind == "good" else -1], color=KINDS["vpn"][1])
    p.text(50, 760, foot, 19, True)
    p.save(name)


BOTH = "Both behind a router that you cannot change: the tunnel cannot start. Ask one provider for a public address or for the port."


def site_to_site_nat():
    behind_routers("site-to-site-nat", "Good: the end behind the router is the client", "Also possible: the server is behind a router", (
        (("Server end", "public address 203.0.113.1", "on its own card"), ("Router with NAT", "nothing to change", "any address, also a changing one"), ("Client end", "192.168.77.2", "connects outwards")),
        (("Client end", "anywhere", "connects outwards"), ("Router with NAT", "forward UDP 1195", "to 192.168.77.2"), ("Server end", "192.168.77.2", "Public address: of the router")),
    ), BOTH)


def site_to_site_ipsec_nat():
    behind_routers("site-to-site-ipsec-nat", "Good: the end behind the router initiates", "Also possible: the end that waits is behind a router", (
        (("Respond only", "gateway: 198.51.100.7, the router", "local identity: office.example.com"), ("Router with NAT", "nothing to change", "outside it is 198.51.100.7"), ("Initiate connection", "gateway: 203.0.113.1", "local identity: branch.example.com")),
        (("Initiate connection", "gateway: 198.51.100.7, the router", "local identity: branch.example.com"), ("Router with NAT", "forward UDP 500 and UDP 4500", "to 192.168.77.2"), ("Respond only", "192.168.77.2", "local identity: office.example.com")),
    ), BOTH)


def site_to_site_wireguard_nat():
    behind_routers("site-to-site-wireguard-nat", "Good: the end behind the router connects", "Also possible: the end that waits is behind a router", (
        (("Listens", "Listen on: External (Address)", "Remote gateway: empty"), ("Router with NAT", "nothing to change", "any address, also a changing one"), ("Connects", "Remote gateway: 203.0.113.1", "Listen on: empty")),
        (("Connects", "gateway: 198.51.100.7, the router", "Listen on: empty"), ("Router with NAT", "forward UDP 51821", "to 192.168.77.2"), ("Listens", "Listen on: 192.168.77.2", "Remote gateway: empty")),
    ), BOTH)


def office_network():
    p = Picture(1400, 900, "The firewall of an office", "One card outside, one inside. Everybody leaves by the same public address, and nobody comes in")
    p.box(550, 140, 300, 90, "Internet", "sees only 203.0.113.2")
    p.box(450, 340, 500, 170, "BrickGate", "firewall: only what a rule allows goes out", "masquerading: many computers, one address", "gives addresses (DHCP), names (DNS) and time (NTP)", kind="root", size=26)
    p.arrow((700, 230), (700, 340), both=True, label="External: 203.0.113.2, of the provider", at=(716, 292), middle=False)
    p.group(60, 610, 780, 230, "Internal network", "good", "10.0.0.0/24")
    p.group(900, 610, 440, 230, "Guests", "warn", "10.0.20.0/24, VLAN 20")
    p.arrow((600, 510), (600, 560), (450, 560), (450, 610), both=True, label="Internal: 10.0.0.1", at=(436, 552), middle=False)
    p.arrow((800, 510), (800, 560), (1120, 560), (1120, 610), both=True, label="Guests: 10.0.20.1", at=(900, 548), middle=False)
    for x, name, a in ((90, "Computers", "by DHCP"), (340, "Server", "10.0.0.20"), (590, "Printer", "10.0.0.30")):
        p.box(x, 690, 220, 110, name, a, kind="plain")
    p.box(930, 690, 380, 110, "Telephones and visitors", "only web pages; not the internal network")
    p.box(60, 340, 310, 170, "From outside", "nothing gets in by itself:", "only answers to what", "somebody inside asked for", kind="warn")
    p.arrow((370, 425), (450, 425))
    p.save("office-network")


def office_masquerading():
    p = Picture(1400, 640, "What masquerading does", "The addresses inside do not exist in the Internet. The firewall lends its own, and remembers who asked")
    G, W = KINDS["good"][1], KINDS["web"][1]
    p.box(60, 230, 300, 200, "Computer", "10.0.0.50", "its gateway is", "10.0.0.1", kind="good")
    p.box(530, 190, 340, 280, "BrickGate", "1. does a rule allow it?", "2. puts its own address", "3. notes who asked", "4. gives the answer back", kind="root", size=25)
    p.box(1040, 230, 300, 200, "Web site", "198.51.100.80", "answers to", "203.0.113.2", kind="web")
    p.arrow((360, 280), (530, 280), color=G, label="from 10.0.0.50", at=(445, 266))
    p.arrow((870, 280), (1040, 280), color=G, label="from 203.0.113.2", at=(955, 266))
    p.arrow((1040, 390), (870, 390), color=W, label="to 203.0.113.2", at=(955, 416))
    p.arrow((530, 390), (360, 390), color=W, label="to 10.0.0.50", at=(445, 416))
    p.text(60, 540, "Masquerading only translates. Without a firewall rule that allows it, nothing goes out.", 19, True)
    p.text(60, 575, "The rule sees the computer, 10.0.0.50, and not the address of the firewall.", 19, color=SOFT)
    p.save("office-masquerading")


def office_rules():
    p = Picture(1400, 800, "Who may do what", "Read from the top; the first rule that matches decides. What no rule allows is dropped, and is in the log")
    for x, w, t in ((60, 340, "From"), (420, 430, "Service"), (870, 250, "To"), (1140, 200, "")):
        p.text(x + 4, 160, t, 19, True, SOFT)
    rows = (("Computer of the IT", "any service", "Internet", "allowed", "good"), ("Internal network", "web pages", "Internet", "allowed", "good"),
            ("Internal network", "mail program: IMAPS, submission", "Internet", "allowed", "good"), ("Guests", "web pages", "Internet", "allowed", "good"),
            ("Guests", "anything", "Internal network", "dropped", "root"), ("Internal network", "anything else", "Internet", "dropped", "root"),
            ("Internet", "anything", "any network inside", "dropped", "root"))
    for i, (a, b, c, d, k) in enumerate(rows):
        y = 180 + i * 78
        for x, w, t in ((60, 340, a), (420, 430, b), (870, 250, c), (1140, 200, d)):
            p.box(x, y, w, 62, t, kind=k if x == 1140 else "plain", number=i + 1 if x == 60 and i < 4 else None, size=19)
    p.text(60, 765, "The four with a number are rules that you write. The other three need none: it is how the firewall is made.", 19, True)
    p.save("office-rules")


if __name__ == "__main__":
    names = sys.argv[1:] or ["architecture", "network", "packet", "change", "vpn", "setup", "site-to-site", "site-to-site-steps", "site-to-site-packet", "site-to-site-nat", "site-to-site-ipsec", "site-to-site-ipsec-steps", "site-to-site-ipsec-nat", "site-to-site-wireguard", "site-to-site-wireguard-steps", "site-to-site-wireguard-nat", "office-network", "office-masquerading", "office-rules"]
    for name in names:
        globals()[name.replace("-", "_")]()
    WORDS, FOLDER = json.load(open(os.path.join(HERE, "pt-BR.json"))), "pt-BR"
    os.makedirs(os.path.join(HERE, FOLDER), exist_ok=True)
    for name in names:
        if name.startswith(("setup", "site-to-site", "office")):
            globals()[name.replace("-", "_")]()
