#!/usr/bin/env python3
"""Installs the image in new VirtualBox machines and tries what comes out: make test-iso.

  test.py IMAGE [bios] [efi] [secure] [wizard] [untouched] [small] [cardless]

Each name is a machine of its own, side by side. "efi" stands between the hosts "lan" and "wan" of the lab (vagrant up
lan wan, with gate off) and gets the packets; the others see no network. "untouched" starts the image as it is and
nobody answers: the disk must stay as it was. The rest starts a copy that has the answers a person gives (disk, password
of root) and shows itself at the serial port. "wizard" is set up in the browser: its cards are networks that
VirtualBox translates, with another address server on both, and this program is the computer inside.
"""

import base64
import concurrent.futures as pool
import hashlib
import json
import os
import re
import secrets
import shutil
import socket
import subprocess
import sys
import tempfile
import threading
import time

HERE = os.path.dirname(os.path.abspath(__file__))
VAGRANT = os.path.join(HERE, "../../vagrant")
ENTER, ESC, UP, DOWN, CLEAR = "\r", "\x1b", "\x1b[A", "\x1b[B", "\x15"


def run(*a, ok=True, **k):
    p = subprocess.run(a, capture_output=True, text=True, **k)
    if ok and p.returncode:
        raise RuntimeError(f"{' '.join(a)}: {p.stdout}{p.stderr}")
    return p.stdout


def host(name, script):
    """runs a script at a host of the lab"""
    return run("vagrant", "ssh", name, "-c", "sudo bash -s", input=script, cwd=VAGRANT, ok=False)


class Machine:
    drive = threading.Lock()  # VirtualBox fails when two machines bring it the same new image

    def __init__(self, mode, image, work):
        self.mode, self.name = mode, f"brickgate-iso-{mode}"
        self.dir = os.path.join(work, mode)
        self.log = open(os.path.join(work, mode + ".log"), "w", buffering=1)
        os.makedirs(self.dir)
        self.buf, self.s = "", None
        run("VBoxManage", "controlvm", self.name, "poweroff", ok=False)
        run("VBoxManage", "unregistervm", self.name, "--delete-all", ok=False)
        nets = ("brickgate-lab-lan", "brickgate-lab-wan") if mode == "efi" else (f"brickgate-{mode}-a", f"brickgate-{mode}-b")
        run("VBoxManage", "createvm", "--name", self.name, "--ostype", "Debian_64", "--basefolder", self.dir, "--register")
        self.vm("modifyvm", "--memory", "2048", "--cpus", "2", "--graphicscontroller", "vmsvga", "--vram", "16", "--audio-enabled", "off",
                "--firmware", "bios" if mode not in ("efi", "secure") else "efi", "--boot1", "disk", "--boot2", "dvd", "--boot3", "none",
                "--nic1", "intnet", "--intnet1", nets[0], "--nictype1", "82540EM", "--nic2", "intnet", "--intnet2", nets[1], "--nictype2", "82540EM",
                "--uart1", "0x3F8", "4", "--uartmode1", "server", self.sock())
        if mode == "secure":
            for c in (["inituefivarstore"], ["enrollmssignatures"], ["enrollorclpk"], ["secureboot", "--enable"]):
                self.vm("modifynvram", *c)
        if mode == "cardless":
            self.vm("modifyvm", "--nic1", "none", "--nic2", "none")
        if mode == "wizard":
            with socket.socket() as s:
                s.bind(("127.0.0.1", 0))
                self.port = s.getsockname()[1]
            self.vm("modifyvm", "--nic1", "nat", "--natnet1", "192.168.100/24", "--natpf1", f"console,tcp,127.0.0.1,{self.port},192.168.100.1,4444", "--nic2", "nat")
        self.disk = os.path.join(self.dir, "disk.vdi")
        run("VBoxManage", "createmedium", "disk", "--filename", self.disk, "--size", "1024" if mode == "small" else "20480")
        self.vm("storagectl", "--name", "SATA", "--add", "sata", "--portcount", "2")
        self.vm("storageattach", "--storagectl", "SATA", "--port", "0", "--type", "hdd", "--medium", self.disk)
        with Machine.drive:
            self.vm("storageattach", "--storagectl", "SATA", "--port", "1", "--type", "dvddrive", "--medium", image)

    def sock(self):
        return os.path.join(tempfile.gettempdir(), f"{self.name}-{os.getpid()}.sock")

    def vm(self, what, *a, ok=True):
        return run("VBoxManage", what, self.name, *a, ok=ok)

    def start(self):
        self.vm("startvm", "--type", "headless")
        self.s = socket.socket(socket.AF_UNIX)
        self.s.connect(self.sock())
        self.s.settimeout(1)

    def cut(self, *changed):
        """the power is cut; with another cable before it comes back, if asked for"""
        self.vm("controlvm", "poweroff")
        time.sleep(2)
        if changed:
            self.vm("modifyvm", *changed)
        self.s.close()
        self.buf = ""
        self.start()

    def expect(self, what, seconds=30):
        """waits for a text and forgets what came before it"""
        end = time.time() + seconds
        while time.time() < end:
            if m := re.search(what, self.buf):
                self.buf = self.buf[m.end():]
                return m
            try:
                text = self.s.recv(65536).decode(errors="replace")
            except TimeoutError:
                continue
            text = re.sub(r"\x1b\[(\d+)C", lambda m: " " * int(m.group(1)), text)  # the pages skip over spaces
            text = re.sub(r"\x1b(\[[0-9;?<=>]*\$?[a-zA-Z]|[()][A-Z0-9]|[=>])", "", text).replace("\r", "")
            self.buf += text
            self.log.write(text)
        raise RuntimeError(f"{self.mode}: waited for {what!r}, the end is: {self.buf[-600:]!r}")

    def say(self, line):
        self.s.sendall(line.encode() + b"\r")

    def page(self, title, *keys, seconds=60):
        """waits for a page of the terminal wizard and presses keys there, as slowly as a fast person"""
        self.expect(title, seconds)
        for k in keys:
            time.sleep(0.4)
            self.s.sendall(k.encode())

    def shell(self, command, seconds=60):
        """runs a command in the session of root at the serial port"""
        mark = secrets.token_hex(4)  # written in two parts: the terminal also shows what is typed
        self.say(f"echo; echo a{mark[:4]}''{mark[4:]}; {command}; echo z{mark[:4]}''{mark[4:]}")
        return self.expect(rf"(?s)a{mark}\n(.*?)z{mark}", seconds).group(1)

    def login(self, password):
        self.say("")
        self.expect("login: ", 120)
        self.say("root")
        self.expect("Password: ")
        self.say(password)
        self.expect("Choose a number", 60)
        self.say("8")
        self.expect(r"# $", 60)
        self.shell("stty -echo cols 200; bind 'set enable-bracketed-paste off'; PS1='# '; export PAGER=cat SYSTEMD_COLORS=0")

    def remove(self):
        self.vm("controlvm", "poweroff", ok=False)
        time.sleep(2)
        self.vm("unregistervm", "--delete-all", ok=False)


def answered(image, work, password):
    """a copy of the image with the answers of a person, at the serial port"""
    x, out = os.path.join(work, "x"), os.path.join(work, "answered.iso")
    os.makedirs(x)
    files = {"/boot/grub/grub.cfg": "grub.cfg", "/isolinux/isolinux.cfg": "isolinux.cfg", "/simple-cdd/default.preseed": "p"}
    run("xorriso", "-indev", image, "-osirrox", "on", *(w for a, b in files.items() for w in ("-extract", a, os.path.join(x, b))))
    for f in files.values():
        os.chmod(os.path.join(x, f), 0o600)
    kernel = "/install.amd/vmlinuz"
    line = "preseed/file=/cdrom/simple-cdd/default.preseed simple-cdd/profiles=brickgate auto=true priority=critical --- console=ttyS0,115200n8"
    with open(os.path.join(x, "grub.cfg"), "w") as f:
        f.write(f"set timeout=1\nmenuentry test {{\n linux {kernel} {line}\n initrd /install.amd/initrd.gz\n}}\n")
    with open(os.path.join(x, "isolinux.cfg"), "w") as f:
        f.write(f"path\nprompt 0\ntimeout 10\ndefault test\nlabel test\n kernel {kernel}\n append initrd=/install.amd/initrd.gz {line}\n")
    with open(os.path.join(x, "p"), "a") as f:
        f.write(f"""
d-i debian-installer/locale string en_US.UTF-8
d-i keyboard-configuration/xkb-keymap select us
d-i time/zone string UTC
d-i passwd/root-password password {password}
d-i passwd/root-password-again password {password}
d-i partman-auto/disk string /dev/sda
d-i partman-partitioning/confirm_write_new_label boolean true
d-i partman/choose_partition select finish
d-i partman/confirm boolean true
d-i partman/confirm_nooverwrite boolean true
d-i grub-installer/bootdev string /dev/sda
""")
    run("xorriso", "-indev", image, "-outdev", out, "-boot_image", "any", "replay",
        *(w for a, b in files.items() for w in ("-update", os.path.join(x, b), a)))
    return out


def want(ok, text):
    if not ok:
        raise RuntimeError(text)


def installed(mode, image, work, root):
    m = Machine(mode, image, work)
    admin, t = secrets.token_hex(12), time.time()
    m.start()
    first = "first setup of this firewall"
    m.expect(first, 1500)
    took = time.time() - t
    if mode == "efi":  # closed: nobody answers at either card, also not to what every IPv6 machine answers
        for h in ("lan", "wan"):
            seen = host(h, "ip link set eth1 up; sleep 2; ping -c 3 -W 1 ff02::1%eth1; echo; cat /sys/class/net/eth1/address")
            want("DUP" not in seen, f"before the setup {h} sees: {seen}")  # the only answer is its own
    m.page("Where do you want to set it up", DOWN, ENTER)
    m.page("Card of the internal", ENTER, ENTER)
    m.vm("controlvm", "reset")  # the power is cut in the middle
    m.buf = ""
    m.expect(first, 240)

    def network():
        m.page("Where do you want to set it up", DOWN, ENTER)
        m.page("Card of the internal", UP, ENTER, ENTER)  # enp0s3
        m.page("Addresses for the computers", ENTER, ENTER)
        m.page("Card of the network outside", ENTER, DOWN, ENTER)
        m.page("Address of the firewall outside", "192.168.100.9/24", ENTER)
        m.page("overlaps the internal", CLEAR, "203.0.113.1/24", ENTER, "203.0.113.2", ENTER, "203.0.113.2", ENTER)
        m.page("What the internal network may do", ENTER)
        m.page("Network that reaches the console", ESC)
        m.page("What the internal network may do", ENTER)
        m.page("Network that reaches the console", ENTER, ENTER)
        m.page("Name of the administrator", ENTER, "short", ENTER)
        m.page("at least 10", CLEAR, admin, ENTER, admin, ENTER)
        m.page("Apply this", ENTER)

    if mode == "efi":
        by_lease(m, admin)
    else:
        network()
        m.expect(first, 150)  # nobody confirmed: undone, and offered again
        network()
        m.expect(r"Keep it\? \[yes\] ", 60)
        m.say("yes")
    text = m.expect(r"(?s)Console +(https://\S+).*?SHA-256 ([0-9A-F:]+)\s+([0-9A-F:]+)", 90)
    print_ = (text.group(2) + text.group(3)).replace("::", ":")
    want(text.group(1) == "https://192.168.100.1:4444", text.group(1))
    m.login(root)

    def healthy():
        state = m.shell("systemctl is-system-running --wait; systemctl --failed --no-legend --plain", 180)
        want(re.search(r"(?m)^running$", state), f"services: {state}")

    healthy()
    boot = m.shell("[ -d /sys/firmware/efi ] && echo uefi; mokutil --sb-state 2>/dev/null || od -An -tu1 /sys/firmware/efi/efivars/SecureBoot-*")
    want(("uefi" in boot) == (mode != "bios"), boot)
    if mode == "secure":
        want("enabled" in boot or re.search(r"\b1$", boot.strip()), "Secure Boot is off: " + boot)
    ids = m.shell("cat /etc/machine-id; ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub; "
                  "openssl s_client -connect 127.0.0.1:4444 </dev/null 2>/dev/null | openssl x509 -noout -fingerprint -sha256")
    want(print_ in ids, f"the screen shows {print_}, the console has {ids}")
    shadow = m.shell("awk -F: '$2 !~ /^[!*]/ {print $1}' /etc/shadow | tr '\\n' ' '")
    want(shadow.split()[:1] == ["root"] and len(shadow.split()) == 1, "accounts with a password: " + shadow)
    sources = m.shell("cat /etc/apt/sources.list /etc/apt/sources.list.d/*; systemctl is-enabled unattended-upgrades apt-daily-upgrade.timer")
    want("security.debian.org" in sources and "cdrom" not in sources and "disabled" not in sources, sources)
    engine = m.shell("/usr/lib/brickgate-snort/bin/snort -V 2>&1; modinfo -n nfnetlink_queue; pgrep -c snort")
    want("Version 3." in engine and "nfnetlink_queue.ko" in engine and re.search(r"(?m)^0$", engine), "the engine of the intrusion prevention: " + engine)
    if mode == "efi":
        packets()
    m.say("reboot")
    text = m.expect(r"(?s)^(.*?)https://192\.168\.100\.1:4444", 240).group(1)
    want(first not in text, "the setup is offered after it was done")
    m.login(root)
    healthy()
    if mode == "efi":
        packets()
    if mode == "bios":
        menu(m, admin)
    m.remove()
    return f"installed in {took:.0f} s", ids


def menu(m, admin):
    """the menu of root: another address, not confirmed and confirmed, the console open and restricted, a lost password, and everything erased"""
    def signs_in(password):
        body = json.dumps({"username": "admin", "password": password}).replace('"', '\\"')
        out = m.shell(f"b=\"{body}\"; printf 'POST /api/session HTTP/1.1\\r\\nHost: 127.0.0.1:4444\\r\\nX-Requested-With: brickgate\\r\\nContent-Type: application/json\\r\\n"
                      f"Content-Length: %d\\r\\nConnection: close\\r\\n\\r\\n%s' ${{#b}} \"$b\" | openssl s_client -quiet -connect 127.0.0.1:4444 2>/dev/null | head -1")
        return out.split()[1] if len(out.split()) > 1 else out

    def leave():
        m.say("exit")
        m.expect("Choose a number")

    def shell():
        m.say("8")
        m.expect(r"# $", 60)
        m.shell("stty -echo cols 200; bind 'set enable-bracketed-paste off'; PS1='# '; export PAGER=cat")

    def address(a):
        m.say("2")
        m.page("Which interface", ENTER)
        m.page("How does it get", ENTER)
        m.page("with the length of the network", CLEAR, a, ENTER, ENTER)
        m.expect(r"Keep it\? \[yes\] ", 60)

    want("grub-installer: 1 line corrected" in m.shell("grep 'brickgate: grub' /var/log/installer/syslog"), "the installer of GRUB was not corrected")
    missing = m.shell("for x in ping watch conntrack tail passwd apt-get usermod; do command -v $x >/dev/null || echo $x; done")
    want(not missing.strip(), "the menu needs " + missing)
    want(signs_in(admin) in ("200", "204"), "admin does not sign in")
    leave()
    address("192.168.66.1/24")
    m.expect("not confirmed: everything is as it was", 90)
    m.expect(r"Internal +enp0s3 +192\.168\.100\.1/24")
    m.expect("Choose a number")
    address("192.168.77.1/24")
    m.say("yes")
    m.expect(r"Internal +enp0s3 +192\.168\.77\.1/24", 60)
    m.expect("Choose a number")
    m.say("14")
    m.page("Who may open the web console", ENTER)
    m.expect("IS OPEN TO EVERY ADDRESS", 60)
    m.expect("Choose a number")
    shell()
    want("192.168.77.100" in m.shell("cat /etc/kea/*.conf /run/brickgate*/*kea* /var/lib/brickgate-agent/* 2>/dev/null"), "DHCP gives addresses of the old network")
    rules = m.shell("nft list ruleset | grep 'dport 4444'")
    want("192.168" not in rules, "the console is not open to everybody: " + rules)
    leave()
    m.say("14")
    m.page("Who may open the web console", ENTER)
    m.expect("Only the networks of before", 60)
    seen = m.expect(r"(?s)(.*?)Choose a number").group(1)
    want("192.168.77.1:4444" in seen and "203.0.113" not in re.sub(r"External.*", "", seen), "the menu names an address where the console does not answer: " + seen)
    new = secrets.token_hex(12)
    m.say("3")
    m.page("Whose password", ENTER)
    m.page("New password", new, ENTER)
    m.page("Again", new, ENTER)
    m.expect("Choose a number")
    shell()
    rules = m.shell("nft list ruleset")
    want("192.168.77.0/24" in rules, "the console does not answer in the new network")
    want(signs_in(admin) == "401" and signs_in(new) in ("200", "204"), "the new password is not in use")
    m.shell("truncate -s 0 /var/lib/unbound/root.key")  # as after a power cut: Debian's own unbound does not start with it
    leave()
    m.say("4")
    m.page("Type ERASE", "no", ENTER)
    m.expect("nothing was changed")
    m.expect("Choose a number")
    m.say("4")
    m.page("Type ERASE", "ERASE", ENTER)
    m.expect("Erased. The machine starts again", 90)
    m.expect("first setup of this firewall", 240)
    m.page("Where do you want to set it up")


def call(url, jar, method, path, body=None, at=None):
    """one request of the wizard over a connection of its own, from here or from a host of the lab: its status and what it says"""
    text = f"curl -sk -m 20 -b {jar} -c {jar} -H 'X-Requested-With: brickgate' -H 'Content-Type: application/json' -X {method} -w '\\n%{{http_code}}' "
    if body is None:
        text += f"{url}/api{path}"
    else:
        text += f"-d @- {url}/api{path} <<'BODY'\n{json.dumps(body)}\nBODY\n"
    out = host(at, text) if at else run("bash", "-c", text, ok=False)
    said, _, status = out.rpartition("\n")
    return int(status or 0), json.loads(said) if said.strip().startswith("{") else {}


def wizard(image, work, root):
    """the setup in the browser: closed without the code, cut in the middle, not confirmed, and done"""
    m = Machine("wizard", image, work)
    admin, jar, url = secrets.token_hex(12), os.path.join(m.dir, "jar"), f"https://127.0.0.1:{m.port}"
    first = "first setup of this firewall"

    def ask(method, path, body=None, status=200):
        seen, said = call(url, jar, method, path, body)
        want(seen == status, f"{method} {path}: {seen} {said}, and not {status}")
        return said

    def code():
        return m.expect(r"Setup code +(\w{4}-\w{4})", 60).group(1)

    def screen(*move):
        m.expect(first, 240)
        m.page("Where do you want to set it up", ENTER)
        m.page("Card where that computer is", *move, ENTER, ENTER)
        c = code()
        text = m.expect(r"(?s)SHA-256 ([0-9A-F:]{48})\s+([0-9A-F:]{47})(.*?)Enter makes a new one", 60)
        want("192.168.100.2 gives the addresses there" in text.group(3), "the other address server is not named: " + text.group(3))
        shown = run("bash", "-c", f"openssl s_client -connect 127.0.0.1:{m.port} </dev/null 2>/dev/null | openssl x509 -noout -fingerprint -sha256")
        want((text.group(1) + text.group(2)).replace("::", ":") in shown, "another certificate than on the screen: " + shown)
        return c

    m.start()
    m.expect(first, 1500)
    m.buf = first + m.buf
    old = screen(UP)
    want(ask("GET", "/session", status=401).get("need") == "setup", "the console does not say that it waits")
    ask("GET", "/setup", status=401)
    ask("POST", "/setup/session", {"code": "AAAA-AAAA"}, 401)
    ask("POST", "/setup/session", {"code": old}, 204)
    want(ask("GET", "/setup")["other"] == "192.168.100.2", "the wizard does not know the other server")
    m.cut("--natnet2", "192.168.100/24")  # and the uplink will give an address of the internal network
    new = screen()  # the card of before is offered
    ask("GET", "/setup", status=401)
    ask("POST", "/setup/session", {"code": old}, 401)
    ask("POST", "/setup/session", {"code": new}, 204)
    m.say("")  # somebody asks for another code
    new = code()
    ask("GET", "/setup", status=401)
    ask("POST", "/setup/session", {"code": new}, 204)
    st = ask("GET", "/setup")
    want([c["name"] for c in st["cards"]] == ["enp0s8"] and st["internal"] == "enp0s3", str(st))
    answers = {"user": "admin", "password": admin, "hostname": "wizard", "time_zone": "America/Sao_Paulo", "external": "enp0s8", "external_address": "dhcp",
               "gateway": "", "name_servers": "", "dhcp": "", "dns": True, "rules": "web"}
    ask("POST", "/setup/check", answers | {"external_address": "192.168.100.9/24"}, 422)
    ask("POST", "/setup/check", answers, 204)

    def follow(ready, seconds=60):
        """what the wizard says of the change, until it is so"""
        end = time.time() + seconds
        while not ready(st := call(url, jar, "GET", "/setup")[1]):
            want(time.time() < end, f"the wizard still says {st}")
            time.sleep(1)

    call(url, jar, "POST", "/setup/apply", answers)  # both cards are in one network: the answer may be lost
    follow(lambda st: "is in the internal network" in st.get("problem", "") and not st["waiting"], 90)
    ask("POST", "/session", {"username": "admin", "password": admin}, 401)
    m.cut("--natnet2", "default")
    ask("POST", "/setup/session", {"code": screen()}, 204)
    ask("POST", "/setup/apply", answers)
    follow(lambda st: st.get("waiting") and st["outside"].startswith("10."))
    m.cut()  # applied, and not confirmed
    new = screen()
    ask("POST", "/session", {"username": "admin", "password": admin}, 401)
    ask("POST", "/setup/session", {"code": new}, 204)
    want(not ask("GET", "/setup")["waiting"], "a change that nobody confirmed came back after the power cut")
    ask("POST", "/setup/apply", answers)
    end, seen = time.time() + 220, set()  # nobody confirms
    while st := call(url, jar, "GET", "/setup")[1]:
        seen.add(st["outside"])
        if not st["waiting"]:
            break
        want(time.time() < end, "the change was not undone")
        time.sleep(3)
    want(any(x.startswith("10.") for x in seen), f"the address outside is not shown: {seen}")
    ask("POST", "/session", {"username": "admin", "password": admin}, 401)
    number = ask("POST", "/setup/apply", answers)["revision"]
    for _ in range(40):
        status, said = call(url, jar, "POST", "/setup/confirm", {"revision": number})
        if status == 204:
            break
        want(status in (0, 409, 421), f"confirmation: {status} {said}")
        time.sleep(1)
    want(status == 204, f"confirmation: {status} {said}")
    m.cut()  # in the moment after the confirmation
    text = m.expect(r"(?s)^(.*?)https://192\.168\.100\.1:4444", 240).group(1)
    want(first not in text, "the setup is offered after it was confirmed and the power was cut")
    end = time.time() + 60
    while call(url, jar, "GET", "/session")[0] == 0 and time.time() < end:
        time.sleep(1)
    ask("GET", "/setup", status=404)
    ask("POST", "/setup/session", {"code": new}, 404)
    ask("POST", "/session", {"username": "admin", "password": admin})

    def ready():
        m.login(root)
        state = m.shell("systemctl is-system-running --wait; systemctl --failed --no-legend --plain", 180)
        want(re.search(r"(?m)^running$", state), f"services: {state}")
        out = m.shell("hostname; timedatectl show -p Timezone; getent hosts deb.debian.org || echo no names; ls /var/lib/brickgate-first-start; systemctl is-enabled brickgate brickgate-agent")
        want("wizard" in out and "Sao_Paulo" in out and "no names" not in out and "No such file" in out and "disabled" not in out, out)

    ready()
    m.say("reboot")
    text = m.expect(r"(?s)^(.*?)https://192\.168\.100\.1:4444", 240).group(1)
    want(first not in text, "the setup is offered after it was done")
    ready()
    ask("POST", "/session", {"username": "admin", "password": admin})
    m.remove()
    return "set up in the browser", ""


def by_lease(m, admin):
    """the host "lan" gets its address from the new firewall and sets it up in the browser, with all that is offered"""
    m.page("Where do you want to set it up", ENTER)
    m.page("Card where that computer is", UP, ENTER, ENTER)
    code = m.expect(r"Setup code +(\w{4}-\w{4})", 90).group(1)

    def lease():
        out = host("lan", "ip addr flush dev eth1; ip link set eth1 up; busybox udhcpc -i eth1 -n -q -f -t 5 -s /bin/true 2>&1; ip addr replace 192.168.100.100/24 dev eth1")
        want("obtained from 192.168.100.1" in out, "no address by DHCP: " + out)

    lease()
    get = "curl -sk -m 3 -o /dev/null -w '%{http_code}\\n' "
    out = host("wan", "ip addr replace 203.0.113.2/24 dev eth1; ip link set eth1 up; ip route replace 192.168.100.0/24 via 203.0.113.1; " +
               get + "https://203.0.113.1:4444/; " + get + "https://192.168.100.1:4444/")
    want(out.split() == ["000", "000"], "the wizard answers outside: " + out)
    out = host("lan", "rm -f /tmp/jar; ip route replace 203.0.113.0/24 via 192.168.100.1; " + get + "http://203.0.113.2/; timeout 3 bash -c '</dev/tcp/192.168.100.1/22' && echo ssh")
    want(out.split() == ["000"], "before the setup something passes: " + out)

    def ask(method, path, body=None, status=200):
        seen, said = call("https://192.168.100.1:4444", "/tmp/jar", method, path, body, "lan")
        want(seen == status, f"{method} {path}: {seen} {said}, and not {status}")
        return said

    ask("POST", "/setup/session", {"code": code}, 204)
    st = ask("GET", "/setup")
    want(st["other"] == "" and [c["name"] for c in st["cards"]] == ["enp0s8"], str(st))
    number = ask("POST", "/setup/apply", {"user": "admin", "password": admin, "hostname": "firewall", "time_zone": "UTC", "external": "enp0s8",
                                          "external_address": "203.0.113.1/24", "gateway": "203.0.113.2", "name_servers": "203.0.113.2",
                                          "dhcp": st["pool"], "dns": True, "rules": "web"})["revision"]
    ask("POST", "/setup/confirm", {"revision": number}, 204)
    m.expect("finished in the browser", 30)
    lease()


WEB = """import http.server, threading
class Who(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200); self.end_headers(); self.wfile.write(self.client_address[0].encode())
    def log_message(self, *a): pass
for port in 80, 81:
    threading.Thread(target=http.server.ThreadingHTTPServer(("0.0.0.0", port), Who).serve_forever).start()
"""


def packets():
    """what the choice "web" lets through, and that nothing comes in"""
    out = host("wan", "ip addr replace 203.0.113.2/24 dev eth1; ip link set eth1 up; ip neigh flush dev eth1; systemctl stop lab-web iso-web 2>/dev/null; "
                      f"echo {base64.b64encode(WEB.encode()).decode()} | base64 -d >/tmp/iso-web.py; systemd-run -q --collect --unit iso-web python3 /tmp/iso-web.py; sleep 2; "
                      "curl -s -m 4 http://203.0.113.2/ && curl -s -m 4 http://203.0.113.2:81/")
    want("203.0.113.2" in out, "the web server outside does not answer: " + out)  # else the closed port below proves nothing
    host("lan", "ip addr replace 192.168.100.10/24 dev eth1; ip link set eth1 up; ip neigh flush dev eth1; ip route replace 203.0.113.0/24 via 192.168.100.1; "
                "pkill -f 'http.serve[r]'; setsid python3 -m http.server 80 --directory /etc/apt >/dev/null 2>&1 </dev/null & sleep 1")
    get = "curl -sk -m 4 -o /dev/null -w '%{http_code}\\n' "
    out = host("lan", get + "https://192.168.100.1:4444/; " + get + "http://203.0.113.2/; " + get + "http://203.0.113.2:81/; timeout 3 bash -c '</dev/tcp/192.168.100.1/22' && echo ssh")
    want(out.split()[:3] == ["200", "200", "000"] and "ssh" not in out, "from inside: " + out)
    seen = host("lan", "curl -s -m 4 http://203.0.113.2/")  # it says who asked
    want(seen.split()[-1:] == ["203.0.113.1"], "the address outside is not the one of the firewall: " + seen)
    out = host("wan", "ip route replace 192.168.100.0/24 via 203.0.113.1; " + get + "https://203.0.113.1:4444/; " + get + "https://192.168.100.1:4444/; " +
               get + "http://192.168.100.10/; timeout 3 bash -c '</dev/tcp/203.0.113.1/22' && echo ssh")
    want(out.split() == ["000", "000", "000"], "from outside: " + out)


def untouched(image, work):
    m = Machine("untouched", image, work)
    raw = os.path.join(m.dir, "before")
    run("VBoxManage", "storageattach", m.name, "--storagectl", "SATA", "--port", "0", "--medium", "none")
    with open(raw, "wb") as f:
        f.write(secrets.token_bytes(1 << 20))
        f.truncate(1 << 30)
    disk = os.path.join(m.dir, "data.vdi")
    run("VBoxManage", "convertfromraw", raw, disk)
    m.vm("storageattach", "--storagectl", "SATA", "--port", "0", "--type", "hdd", "--medium", disk)
    m.vm("startvm", "--type", "headless")
    time.sleep(8)
    m.vm("controlvm", "keyboardputscancode", "1c", "9c")  # as if somebody leant on Enter at the menu
    time.sleep(60)
    m.vm("controlvm", "screenshotpng", os.path.join(work, "untouched.png"))
    m.vm("controlvm", "poweroff")
    time.sleep(2)
    after = os.path.join(m.dir, "after")
    run("VBoxManage", "clonemedium", "disk", disk, after, "--format", "RAW")
    sums = [hashlib.sha256(open(f, "rb").read()).hexdigest() for f in (raw, after)]
    m.remove()
    want(sums[0] == sums[1], "the disk was changed and nobody had confirmed it")
    return "the disk is as before", ""


def small(image, work, root):
    """a disk that is too small is said to be, and nothing is installed on it"""
    m = Machine("small", image, work)
    m.start()
    m.expect(r"(?i)too small|failed to partition", 400)
    m.remove()
    return "refused", ""


def cardless(image, work, root):
    """a machine without a card says so in place of the questions, and looks again"""
    m = Machine("cardless", image, work)
    m.start()
    m.expect("no network card", 1500)
    m.expect(r"(?s)first setup of this firewall.*no network card", 60)
    m.remove()
    return "said so", ""


def main():
    image, modes = os.path.abspath(sys.argv[1]), sys.argv[2:] or ["bios", "efi", "secure", "wizard", "untouched", "small", "cardless"]
    work = tempfile.mkdtemp(prefix="brickgate-iso-", dir=os.environ.get("WORK"))
    root = secrets.token_hex(12)
    copy = answered(image, work, root)
    seen, failed = {}, False
    with pool.ThreadPoolExecutor() as p:
        odd = {"small": small, "cardless": cardless, "wizard": wizard}
        jobs = {p.submit(untouched, image, work) if m == "untouched" else p.submit(odd[m], copy, work, root) if m in odd else p.submit(installed, m, copy, work, root): m
                for m in modes}
        for j in pool.as_completed(jobs):
            try:
                text, ids = j.result()
                seen.update({x: jobs[j] for x in re.findall(r"\b[0-9a-f]{32}\b|SHA256:\S+|(?:[0-9A-F]{2}:){31}[0-9A-F]{2}", ids)})
                print("ok  ", jobs[j], text, flush=True)
            except Exception as e:  # the machine stays, to be looked at
                failed = True
                print("FAIL", jobs[j], e, flush=True)
    good = [m for m in modes if m in ("bios", "efi", "secure")]
    if not failed and len(seen) != 3 * len(good):
        failed = True
        print("FAIL two machines share a secret:", seen)
    if failed:
        sys.exit("logs in " + work)
    for i in (image, copy):  # VirtualBox remembers them
        run("VBoxManage", "closemedium", "dvd", i, ok=False)
    shutil.rmtree(work)


main()
