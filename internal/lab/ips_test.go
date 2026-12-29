//go:build lab

package lab

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"brickgate/internal/agent"
	"brickgate/internal/model"
	"brickgate/internal/service"
	"brickgate/internal/store"
)

// copy puts a file of this computer on a machine.
func (l *lab) copy(machine, from, to string) {
	l.Helper()
	f, err := os.Open(from)
	if err != nil {
		l.Fatal(err)
	}
	defer f.Close()
	c := exec.Command("ssh", "-q", "-F", l.ssh, machine, "cat >"+to)
	c.Stdin = f
	if out, err := c.CombinedOutput(); err != nil {
		l.Fatalf("%v: %s", err, out)
	}
}

const ourRules = `alert tcp $EXTERNAL_NET any -> $HOME_NET any ( msg:"SERVER-WEBAPP lab attack"; flow:to_server,established; http_uri; content:"/brickgate-attack"; metadata:policy balanced-ips drop; classtype:web-application-attack; service:http; sid:1000001; rev:1; )
alert tcp $EXTERNAL_NET any -> $HOME_NET any ( msg:"SERVER-WEBAPP lab flood"; flow:to_server; content:"brickgate-flood"; metadata:policy balanced-ips drop; classtype:web-application-attack; sid:1000002; rev:1; )
`

// ipsAsk calls the agent as the console does.
func (l *lab) ipsAsk(path string, body any) string {
	l.Helper()
	b, _ := json.Marshal(body)
	return l.run("gate", "curl -s --unix-socket /run/brickgate/agent.sock -d @- http://agent/"+path+" <<'EOF'\n"+string(b)+"\nEOF")
}

func (l *lab) ipsStatus() agent.IPSStatus {
	l.Helper()
	var out struct{ IPS agent.IPSStatus }
	if text := l.ipsAsk("ips", struct{}{}); json.Unmarshal([]byte(text), &out) != nil {
		l.Fatal(text)
	}
	return out.IPS
}

func (l *lab) ipsState(want string, limit time.Duration) (st agent.IPSStatus) {
	l.Helper()
	for start := time.Now(); ; time.Sleep(500 * time.Millisecond) {
		if st = l.ipsStatus(); st.State == want {
			return st
		}
		if time.Since(start) > limit {
			l.Fatalf("not %s within %v: %+v\n%s", want, limit, st, l.run("gate", "journalctl -u 'brickgate-ips@*' -u brickgate-agent -n 40 --no-pager -o cat"))
		}
	}
}

// setIPS changes the settings, and confirms the change when it waits.
func (l *lab) setIPS(change func(*model.IPS)) {
	l.Helper()
	var config struct {
		Objects []model.Object
		Waiting *struct{ Revision int }
	}
	if err := json.Unmarshal(l.want("GET", "/api/config", nil), &config); err != nil {
		l.Fatal(err)
	}
	for _, o := range config.Objects {
		if x, ok := o.Data.(*model.IPS); ok {
			change(x)
			l.want("PUT", "/api/objects/ips", o)
		}
	}
	config.Waiting = nil
	if err := json.Unmarshal(l.want("GET", "/api/config", nil), &config); err != nil {
		l.Fatal(err)
	}
	if config.Waiting != nil {
		l.want("POST", fmt.Sprintf("/api/revisions/%d/confirm", config.Waiting.Revision), struct{}{})
	}
}

// outage starts a new connection each tenth of a second from the Internet, does something, and gives the longest time
// without an answer.
func (l *lab) outage(seconds int, do func()) time.Duration {
	l.Helper()
	done := make(chan string)
	go func() {
		out, _ := l.try("wan", fmt.Sprintf(`cat >/tmp/gap.py <<'EOF'
import socket, threading, time
end, good = time.time() + %d, []
def one():
    t = time.time()
    try:
        with socket.create_connection(("%s", 80), 1) as s:
            s.sendall(b"GET / HTTP/1.0\r\n\r\n")
            if s.recv(100): good.append(t)
    except OSError: pass
start = time.time()
while time.time() < end:
    threading.Thread(target=one).start(); time.sleep(0.1)
time.sleep(1.2)
good = [start] + sorted(good) + [end]
print(max(b - a for a, b in zip(good, good[1:])))
EOF
python3 /tmp/gap.py`, seconds, published))
		done <- out
	}()
	time.Sleep(2 * time.Second)
	do()
	d, err := time.ParseDuration(<-done + "s")
	if err != nil {
		l.Fatal(err)
	}
	return d
}

// repository makes one of apt with versions of brickgate-snort: as it is built, the same with another number, and one
// that does not start. A key of the test signs it.
func (l *lab) repository() (versions [3]string) {
	l.Helper()
	dir := l.TempDir()
	out, err := exec.Command("sh", "-ec", `
cd "$1"; deb=$2; make=$3
export GNUPGHOME=$1/gpg; mkdir -m 700 gpg
gpg --batch --quiet --passphrase "" --quick-gen-key lab@example.org ed25519 sign never
first=$(dpkg-deb -f "$deb" Version)
for n in 1 2; do
	dpkg-deb -R "$deb" $n
	sed -i "s/^Version: .*/Version: $first+lab$n/" $n/DEBIAN/control
	[ $n = 1 ] || printf '#!/bin/sh\nexit 0\n' >$n/usr/lib/brickgate-snort/bin/snort
	dpkg-deb --root-owner-group -Zgzip -b $n $n.deb >/dev/null
	rm -r $n
done
sh "$make" "$1/repo" "$deb" 1.deb 2.deb >&2
gpg --armor --export >repo/key.asc
gpgconf --kill all
tar cf repo.tar -C repo .
echo "$first"`, "sh", dir, abs(l, "../../dist/brickgate-snort_amd64.deb"), abs(l, "../../packaging/apt/make.sh")).Output()
	if err != nil {
		l.Fatal(err)
	}
	l.copy("gate", dir+"/repo.tar", "/var/tmp/repo.tar")
	l.run("gate", `rm -rf /var/tmp/repo; mkdir /var/tmp/repo; tar xf /var/tmp/repo.tar -C /var/tmp/repo; mv /var/tmp/repo/key.asc /usr/share/keyrings/lab.asc; chmod -R a+rX /var/tmp/repo /usr/share/keyrings/lab.asc
echo 'deb [signed-by=/usr/share/keyrings/lab.asc] file:/var/tmp/repo ./' >/etc/apt/sources.list.d/lab.list
# the firewall may be looking for updates
for i in $(seq 45); do apt-get update -q -o Dir::Etc::sourcelist=sources.list.d/lab.list -o Dir::Etc::sourceparts=- -o APT::Get::List-Cleanup=0 2>&1 && exit; sleep 2; done; exit 1`)
	first := strings.TrimSpace(string(out))
	return [3]string{first, first + "+lab1", first + "+lab2"}
}

func abs(l *lab, path string) string {
	path, err := filepath.Abs(path)
	if err != nil {
		l.Fatal(err)
	}
	return path
}

// engine installs Snort on gate, with what it needs by the card of VirtualBox: the Internet of the lab leads nowhere.
func (l *lab) engine() {
	l.Helper()
	l.copy("gate", "../../dist/brickgate-snort_amd64.deb", "/var/tmp/snort.deb")
	l.run("gate", "dpkg --purge brickgate-snort 2>&1; for half in 0.0.0.0/1 128.0.0.0/1; do ip route replace $half via 10.0.2.2 dev eth0; done; apt-get update -q; DEBIAN_FRONTEND=noninteractive apt-get -o DPkg::Lock::Timeout=60 install -qy /var/tmp/snort.deb; e=$?; ip route del 0.0.0.0/1; ip route del 128.0.0.0/1; exit $e")
}

// inspect has the engine between the machines while another test runs, and sees that it was there until the end.
func (l *lab) inspect() {
	l.Helper()
	l.engine()
	if st := l.ipsAsk("ips/rules", map[string]any{"rules": agent.IPSFile{Source: "lab", Fetched: time.Now(), Text: ourRules}}); strings.Contains(st, `"error"`) {
		l.Fatal(st)
	}
	l.ipsState(agent.IPSActive, 60*time.Second)
	l.Cleanup(func() {
		l.ipsState(agent.IPSActive, 60*time.Second)
		l.Log("inspected: ", l.run("gate", "cat /proc/net/netfilter/nfnetlink_queue"))
		l.run("gate", "dpkg --purge brickgate-snort 2>&1")
	})
}

// TestIPS has the firewall, with Snort, between a host of the LAN and one of the Internet.
func TestIPS(t *testing.T) {
	l := newLab(t, 4446, "gate", "lan", "wan")
	l.host("lan", lan4, lan6, "10.0.0.1", "fd00:1::1")
	l.host("wan", wan4, wan6, gate4, gate6)
	l.run("gate", "dpkg --purge brickgate-snort 2>&1 || true")
	l.purge("gate")
	l.engine()
	l.run("gate", "dpkg --purge brickgate-snort 2>&1")
	l.install("gate", document())
	l.signIn()
	defer func() {
		l.T = t
		l.run("gate", "dpkg --purge brickgate-snort 2>&1 || true")
	}()

	l.setIPS(func(x *model.IPS) { x.Enabled, x.Networks = true, []model.ID{"lan:network"} })
	l.ipsState(agent.IPSMissing, 15*time.Second)
	time.Sleep(3 * time.Second)
	l.reach("on, and not installed")
	if st := l.ipsAsk("ips/rules", map[string]any{"rules": agent.IPSFile{Source: "lab", Fetched: time.Now(), Text: ourRules}}); strings.Contains(st, `"error"`) {
		t.Fatal(st)
	}
	l.run("gate", "dpkg -i /var/tmp/snort.deb 2>&1")
	st := l.ipsState(agent.IPSActive, 60*time.Second)
	t.Logf("%+v", st)
	l.reach("with the engine")
	if out := l.run("gate", "ps -o user:20= -C snort3; grep -h CapEff /proc/$(systemctl show -P MainPID brickgate-ips@"+fmt.Sprint(l.first())+")/status; ls -ln /run/brickgate-ips/*"); !strings.HasPrefix(out, "brickgate-ips") || !strings.Contains(out, "CapEff:\t0000000000000000") {
		t.Error("the rights of the service: ", out)
	}

	// the same harmless request each way that traffic comes in: it passes with a warning, does not arrive, or is left alone
	t.Run("traffic", func(t *testing.T) {
		l := l.of(t)
		type way struct{ name, url, from, to string }
		outside := []way{
			{"IPv4, through a port forwarding", "http://" + published, wan4, lan4},
			{"IPv6, without NAT", "http://[" + lan6 + "]", wan6, lan6},
		}
		tunnel := []way{
			{"IPv4, through a tunnel", "http://" + lan4, "10.242.2.", lan4},
			{"IPv6, through a tunnel", "http://[" + lan6 + "]", "fd", lan6},
		}
		count := func(w way, outcome string) (n uint64) {
			t.Helper()
			var list []store.IPSEvent
			if err := json.Unmarshal(l.want("GET", "/api/ips/events?search=1000001&outcome="+outcome, nil), &list); err != nil {
				t.Fatal(err)
			}
			for _, e := range list {
				if strings.HasPrefix(e.Source, w.from) && e.Destination == w.to && e.DestinationPort == 80 {
					n += e.Count
				}
			}
			return n
		}
		try := func(ways []way, arrives bool, outcome string) {
			t.Helper()
			for _, w := range ways {
				warned, blocked := count(w, "warned"), count(w, "blocked")
				out, _ := l.try("wan", "curl -gs -m 3 '"+w.url+"/brickgate-attack'")
				if strings.HasPrefix(out, "lan ") != arrives {
					t.Errorf("%s, %q: arrives is not %v: %q", w.name, outcome, arrives, out)
				}
				if outcome != "" {
					l.until(w.name+": "+outcome, 15*time.Second, func() bool {
						return count(w, outcome) > map[string]uint64{"warned": warned, "blocked": blocked}[outcome]
					})
				} else if time.Sleep(7 * time.Second); count(w, "warned") != warned || count(w, "blocked") != blocked {
					t.Errorf("%s: an event of what is not inspected", w.name)
				}
				if out, _ := l.try("wan", "curl -gs -m 3 '"+w.url+"/'"); !strings.HasPrefix(out, "lan ") {
					t.Errorf("%s: what is no attack does not arrive", w.name)
				}
			}
		}
		block := func(action string) {
			t.Helper()
			first := l.first()
			l.setIPS(func(x *model.IPS) { x.Groups["servers"] = action })
			l.until("the other queues are used", 60*time.Second, func() bool { return l.first() != first })
			time.Sleep(time.Second)
		}
		connect := func() func() {
			t.Helper()
			client := string(l.want("POST", "/api/accounts/2/vpn-file", struct{}{}))
			l.run("wan", "umask 077; cat >/tmp/client.ovpn <<'EOF'\n"+client+"\nEOF\nprintf 'bia\\n"+l.password+"\\n' >/tmp/client.pass\n"+
				"systemd-run -q --unit lab-vpn openvpn --config /tmp/client.ovpn --auth-user-pass /tmp/client.pass")
			l.until("the client reaches the LAN", 40*time.Second, func() bool {
				out, _ := l.try("wan", "curl -s -m 2 http://"+lan4+"/ ; echo; curl -gs -m 2 http://["+lan6+"]/")
				a, b, _ := strings.Cut(out, "\n")
				return strings.HasPrefix(a, "lan 10.242.2.") && strings.HasPrefix(b, "lan fd")
			})
			return func() { l.run("wan", "systemctl stop lab-vpn; rm -f /tmp/client.ovpn /tmp/client.pass") }
		}
		for _, x := range []struct {
			ways []way
			with func() func()
		}{{outside, func() func() { return func() {} }}, {tunnel, connect}} {
			func() {
				defer x.with()()
				try(x.ways, true, "warned")
				block(model.IPSBlock)
				try(x.ways, false, "blocked")
				id := l.add("ips_exception", "", &model.IPSException{Sources: []model.ID{model.Any}, Services: []model.ID{"svc:https"}, Destinations: []model.ID{"pc"}, Enabled: true})
				try(x.ways, false, "blocked")
				l.remove(id)
				id = l.add("ips_exception", "", &model.IPSException{Sources: []model.ID{model.Any}, Services: []model.ID{"svc:http"}, Destinations: []model.ID{"pc"}, Enabled: true})
				try(x.ways, true, "")
				l.remove(id)
				try(x.ways, false, "blocked")
				block(model.IPSWarn)
			}()
		}
		block(model.IPSBlock)
		l.reach("blocking")
	})

	stop := func(signal string) string { return "pkill -" + signal + " -x snort3" }
	hang := map[string]func(l *lab){
		"stopped": func(l *lab) { l.run("gate", stop("STOP")) },
		"right after a test packet": func(l *lab) {
			l.run("gate", "timeout 5 tcpdump -qni lo -c 1 'udp and greater 40' >/dev/null 2>&1; "+stop("STOP"))
		},
		"with a full socket": func(l *lab) {
			l.run("gate", stop("STOP"))
			_, _ = l.try("wan", "timeout 4 hping3 -q --udp --flood -d 1000 -p 80 "+published+" >/dev/null 2>&1")
			_, _ = l.try("wan", "timeout 4 hping3 -q -S --flood -p 80 "+published+" >/dev/null 2>&1")
		},
		"with a change of the filter every second": func(l *lab) {
			l.run("gate", stop("STOP")+"; for i in 1 2 3 4 5 6 7 8 9; do nft 'add table inet lab; delete table inet lab; add table inet lab { chain x { type filter hook forward priority 9; }; }'; sleep 1; done; nft delete table inet lab")
		},
	}
	for _, failure := range []string{model.IPSPass, model.IPSStop} {
		t.Run(failure, func(t *testing.T) {
			l := l.of(t)
			l.setIPS(func(x *model.IPS) { x.Failure = failure })
			l.ipsState(agent.IPSActive, 30*time.Second)
			gap := l.outage(15, func() { l.run("gate", stop("KILL")) })
			t.Logf("killed: %v without the network", gap)
			if failure == model.IPSPass && gap > 2*time.Second || gap > 12*time.Second {
				t.Error("too long")
			}
			for name, do := range hang {
				l.ipsAsk("ips/retry", struct{}{})
				l.ipsState(agent.IPSActive, 30*time.Second)
				gap := l.outage(32, func() { do(l) })
				t.Logf("%s: %v without the network", name, gap)
				if failure == model.IPSPass && gap > 11*time.Second || gap > 22*time.Second {
					t.Errorf("%s: too long", name)
				}
				l.ipsState(agent.IPSActive, 30*time.Second)
			}
		})
	}

	t.Run("without the agent", func(t *testing.T) {
		l := l.of(t)
		l.ipsAsk("ips/retry", struct{}{})
		first, changed := l.first(), false
		l.setIPS(func(x *model.IPS) { // a blocked connection has only one event
			changed = x.Groups["servers"] != model.IPSWarn
			x.Groups["servers"] = model.IPSWarn
		})
		l.until("the other queues are used", 60*time.Second, func() bool { return !changed || l.first() != first })
		time.Sleep(2 * time.Second) // the old one ends
		engine := l.run("gate", "pgrep -x snort3")
		l.run("gate", "systemctl stop brickgate.service brickgate-agent.service")
		gap := l.outage(14, func() {
			_, _ = l.try("wan", `python3 - <<'EOF'
import socket, time
end = time.time() + 10
s = [socket.create_connection(("`+published+`", 80), 3) for _ in range(20)]
n = 0
while time.time() < end:
    for i in range(20):
        try: s[i].sendall(b"brickgate-flood" * 50 + b"\n"); n += 1
        except OSError:
            s[i].close()
            try: s[i] = socket.create_connection(("`+published+`", 80), 1)
            except OSError: pass
EOF`)
		})
		if gap > 2*time.Second {
			t.Errorf("%v without the network", gap)
		}
		l.run("gate", "systemctl start brickgate.service")
		l.signIn()
		st := l.ipsState(agent.IPSActive, 30*time.Second)
		if t.Logf("%d events, %d lost", len(st.Events), st.Lost); st.Lost == 0 {
			t.Error("not a flood")
		}
		if now := l.run("gate", "pgrep -x snort3"); now != engine {
			t.Error("the engine started again: ", engine, now)
		}
	})

	t.Run("boot", func(t *testing.T) { // blocking was chosen
		l := l.of(t)
		l.run("gate", "systemctl disable -q brickgate-agent.service brickgate.service")
		l.reboot()
		if out := l.run("gate", "nft list table inet brickgate_ips"); !strings.Contains(out, "drop") {
			t.Error(out)
		}
		l.run("gate", "systemctl enable -q --now brickgate-agent.service brickgate.service")
		l.signIn()
		l.ipsState(agent.IPSActive, 60*time.Second)
		l.reach("after the boot")
	})

	// from a repository of apt: another version, one that does not start, a restart of the machine, and the way back
	t.Run("versions", func(t *testing.T) {
		l := l.of(t)
		l.setIPS(func(x *model.IPS) { x.Failure = model.IPSPass })
		v := l.repository()
		defer l.run("gate", "rm -rf /etc/apt/sources.list.d/lab.list /usr/share/keyrings/lab.asc /var/tmp/repo /var/tmp/repo.tar; apt-get clean || true")
		install := func(version string) string {
			return "DEBIAN_FRONTEND=noninteractive apt-get -o DPkg::Lock::Timeout=60 install -qy --allow-downgrades brickgate-snort=" + version + " 2>&1"
		}
		l.run("gate", "dpkg --purge brickgate-snort 2>&1")
		l.ipsState(agent.IPSMissing, 20*time.Second)
		l.run("gate", install(v[0]))
		l.ipsState(agent.IPSActive, 60*time.Second)
		uses := func(version, problem string) {
			t.Helper()
			l.until("the version "+version+" with the problem "+problem, 60*time.Second, func() bool {
				st := l.ipsStatus()
				return st.State == agent.IPSActive && st.Version == version && strings.Contains(st.Problem, problem) && (problem != "") == (st.Problem != "")
			})
		}
		first := l.first()
		if gap := l.outage(30, func() { l.run("gate", install(v[1])); uses(v[1], "") }); gap > 2*time.Second || l.first() == first {
			t.Errorf("an update: %v without the network", gap)
		}
		if gap := l.outage(30, func() { l.run("gate", install(v[2])); uses(v[2], "the last change is not used") }); gap > 2*time.Second {
			t.Errorf("an update that does not work: %v without the network", gap)
		}
		l.reach("with the engine of before")
		l.reboot()
		l.signIn()
		st := l.ipsState(agent.IPSGivenUp, 60*time.Second)
		t.Logf("after the restart: %s", st.Problem)
		l.reach("after the restart, without an engine")
		l.run("gate", install(v[1]))
		uses(v[1], "")
		l.reach("after the way back")
	})

	// what the console gets from snort.org by itself, by the card of VirtualBox
	t.Run("fetched", func(t *testing.T) {
		l := l.of(t)
		l.run("gate", "for half in 0.0.0.0/1 128.0.0.0/1; do ip route replace $half via 10.0.2.2 dev eth0; done")
		defer l.run("gate", "ip route del 0.0.0.0/1; ip route del 128.0.0.0/1")
		id := l.add("address_list", "A country", &model.AddressList{Country: "pt", Hours: 24})
		l.until("the networks of the country are there", 60*time.Second, func() bool {
			var lists []service.ListState
			if err := json.Unmarshal(l.want("GET", "/api/lists", nil), &lists); err != nil {
				t.Fatal(err)
			}
			if len(lists) != 1 || lists[0].Count < 100 {
				return false
			}
			t.Logf("%d networks", lists[0].Count)
			return true
		})
		l.remove(id)
		l.want("POST", "/api/ips/rules/fetch", struct{}{})
		l.until("the community rules are in use", 60*time.Second, func() bool {
			st := l.ipsStatus()
			return st.State == agent.IPSActive && st.Rules.Source == "community" && st.Used["malware"] > 100
		})
		st := l.ipsStatus()
		t.Logf("%d rules, in use %v, left out %v", st.Rules.Total, st.Used, st.Rules.Left)
		l.reach("with the community rules")
	})

	t.Run("removed", func(t *testing.T) {
		l := l.of(t)
		l.run("gate", "dpkg --purge brickgate-snort 2>&1")
		l.ipsState(agent.IPSMissing, 20*time.Second)
		l.reach("without the engine")
		l.run("gate", "dpkg -i /var/tmp/snort.deb 2>&1")
		l.ipsState(agent.IPSActive, 60*time.Second)
		l.run("gate", "dpkg --remove brickgate 2>&1")
		if out := l.run("gate", "nft list tables; pgrep -x snort3; ls -d /run/brickgate-ips/* 2>/dev/null; true"); out != "" {
			t.Error("left behind: ", out)
		}
		l.run("gate", "dpkg --purge brickgate 2>&1; ! getent passwd brickgate-ips")
	})
}

// first is the queue from which the engine in use has its own.
func (l *lab) first() int {
	l.Helper()
	if strings.Contains(l.run("gate", "nft list table inet brickgate_ips"), " to 4") {
		return 4
	}
	return 0
}
