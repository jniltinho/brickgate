//go:build lab

// Package lab sets up the package on a machine of its own, between a host of the LAN and one of the Internet, and
// checks who reaches whom, also after what goes wrong: make lab. The machines are in vagrant/Vagrantfile.
package lab

import (
	"bytes"
	"crypto/rand"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"brickgate/internal/backup"
	"brickgate/internal/config"
	"brickgate/internal/model"
	"brickgate/internal/sample"
	"brickgate/internal/service"
	"brickgate/internal/store"
	"brickgate/internal/utmimport"
)

type lab struct {
	*testing.T
	ssh, password string
	http          *http.Client
	port          int // of the console, on this computer
}

// of is the same laboratory for a part of the test.
func (l *lab) of(t *testing.T) *lab {
	x := *l
	x.T = t
	return &x
}

func newLab(t *testing.T, port int, machines ...string) *lab {
	jar, _ := cookiejar.New(nil)
	l := &lab{T: t, port: port, ssh: filepath.Join(t.TempDir(), "ssh"), password: rand.Text(), http: &http.Client{Jar: jar, Timeout: 90 * time.Second,
		Transport: &http.Transport{DisableKeepAlives: true, TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}}} // a machine of a minute, on the loopback
	c := exec.Command("vagrant", append([]string{"ssh-config"}, machines...)...)
	c.Dir = "../../vagrant"
	out, err := c.Output()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(l.ssh, out, 0o600); err != nil {
		t.Fatal(err)
	}
	return l
}

// purge takes away the package of before.
func (l *lab) purge(machine string) {
	l.Helper()
	l.run(machine, "systemctl unmask -q brickgate-agent.service; rm -f /var/lib/full /var/lib/full2; dpkg --purge brickgate 2>&1 || true; userdel -r loginuser 2>/dev/null || true; systemctl daemon-reload; systemctl start strongswan; for c in eth1 eth2 eth3; do ip link set $c mtu 1500 2>/dev/null; done; systemctl is-active ssh") // as apt leaves it
}

// install puts the package on a machine, with a configuration that arrives as the backup of another one.
func (l *lab) install(machine string, d *model.Document) {
	l.Helper()
	inspected := os.Getenv("LAB_IPS") != "" && machine == "gate" && !strings.HasPrefix(l.Name(), "TestIPS")
	if inspected {
		x := d.Index()["ips"].Data.(*model.IPS)
		x.Enabled, x.Networks = true, []model.ID{"lan:network"}
		for group := range x.Groups {
			x.Groups[group] = model.IPSBlock
		}
	}
	st, err := store.Open(config.Config{DBDriver: "sqlite", DataDir: l.TempDir()})
	if err != nil {
		l.Fatal(err)
	}
	defer st.Close()
	s := service.New(st, time.Hour)
	for _, in := range []service.AccountInput{{Username: "ana", Role: store.Admin}, {Username: "bia", Role: store.NoRole, VPN: true}, {Username: "caio", Role: store.NoRole, VPN: true}} {
		in.Enabled, in.Password = true, l.password
		if _, err := s.SaveAccount(0, in, ""); err != nil {
			l.Fatal(err)
		}
	}
	if _, err := s.Change("lab", "", func(now *model.Document) error { now.Objects = d.Objects; return nil }); err != nil {
		l.Fatal(err)
	}
	content, err := s.BackupContent("lab", "")
	if err != nil {
		l.Fatal(err)
	}
	packed, err := backup.Pack(content)
	if err != nil {
		l.Fatal(err)
	}
	file, err := backup.Seal(packed, l.password)
	if err != nil {
		l.Fatal(err)
	}
	path := os.Getenv("LAB_DEB") // another package than the one of make deb
	if path == "" {
		path = "../../dist/brickgate_amd64.deb"
	}
	deb, err := os.ReadFile(path)
	if err != nil {
		l.Fatal(err)
	}
	for name, b := range map[string][]byte{"brickgate.deb": deb, "lab.backup": file} {
		c := exec.Command("ssh", "-q", "-F", l.ssh, machine, "cat >/tmp/"+name)
		c.Stdin = bytes.NewReader(b)
		if out, err := c.CombinedOutput(); err != nil {
			l.Fatalf("%v: %s", err, out)
		}
	}
	start := time.Now()
	l.Log(l.run(machine, "dpkg -i /tmp/brickgate.deb >/dev/null && echo '"+l.password+"' | brickgate restore /tmp/lab.backup --card lan0=eth1 --card wan0=eth2; e=$?; rm -f /tmp/lab.backup; exit $e"))
	l.Logf("%s restored in %v", machine, time.Since(start).Round(time.Second))
	if inspected {
		l.inspect()
	}
}

// try runs a script as root on a machine.
func (l *lab) try(machine, script string) (string, error) {
	c := exec.Command("ssh", "-q", "-F", l.ssh, "-o", "ConnectTimeout=5", "-o", "ControlMaster=no", machine, "sudo sh -s")
	c.Stdin = strings.NewReader(script)
	out, err := c.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (l *lab) run(machine, script string) string {
	l.Helper()
	out, err := l.try(machine, script)
	if err != nil {
		l.Fatalf("%s: %s\n%v\n%s", machine, script, err, out)
	}
	return out
}

// until waits for what takes a while.
func (l *lab) until(what string, limit time.Duration, ok func() bool) {
	l.Helper()
	for start := time.Now(); !ok(); time.Sleep(500 * time.Millisecond) {
		if time.Since(start) > limit {
			l.Fatalf("not within %v: %s", limit, what)
		}
	}
}

func (l *lab) call(method, path string, body any) ([]byte, int) {
	b, _ := json.Marshal(body)
	r, err := http.NewRequest(method, fmt.Sprintf("https://127.0.0.1:%d%s", l.port, path), bytes.NewReader(b))
	if err != nil {
		l.Fatal(err)
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Requested-With", "lab")
	w, err := l.http.Do(r)
	if err != nil {
		return []byte(err.Error()), 0
	}
	defer w.Body.Close()
	out, _ := io.ReadAll(w.Body)
	return out, w.StatusCode
}

func (l *lab) want(method, path string, body any) []byte {
	l.Helper()
	out, code := l.call(method, path, body)
	if code/100 != 2 {
		l.Fatalf("%s %s: %d %s", method, path, code, out)
	}
	return out
}

func (l *lab) signIn() {
	l.Helper()
	l.until("the console answers", time.Minute, func() bool { _, code := l.call("GET", "/api/session", nil); return code != 0 })
	l.want("POST", "/api/session", map[string]string{"username": "ana", "password": l.password})
}

const (
	lan4, lan6   = "10.0.0.2", "fd00:1::2"
	wan4, wan6   = "203.0.113.2", "2001:db8:1::2"
	gate4, gate6 = "203.0.113.1", "2001:db8:1::1"
	published    = "203.0.113.10"
)

// reach is the check of who reaches whom. The web server of each host answers with its name and who asked.
func (l *lab) reach(when string) {
	l.Helper()
	probe := func(machine string, tries [][3]string) {
		var script strings.Builder
		// who missed the firewall for a moment goes by the card of VirtualBox instead, and looks again after up to a minute
		script.WriteString("ping -c 1 -W 1 " + map[string]string{"lan": "fd00:1::1", "wan": gate6}[machine] + " >/dev/null || true\n")
		for _, x := range tries {
			fmt.Fprintf(&script, "curl -gs -m 2 http://%s/ || echo none; echo\n", x[0])
		}
		got := strings.Split(strings.ReplaceAll(l.run(machine, script.String()), "\n\n", "\n"), "\n")
		if len(got) != len(tries) {
			l.Fatalf("%s: %q", machine, got)
		}
		for i, x := range tries {
			if got[i] != x[1] {
				l.Errorf("%s: from %s to %s (%s): %q, want %q", when, machine, x[0], x[2], got[i], x[1])
			}
		}
	}
	var wait sync.WaitGroup
	wait.Go(func() {
		probe("lan", [][3]string{
			{wan4, "wan " + gate4, "allowed, with the address of the firewall"}, {"[" + wan6 + "]", "wan " + lan6, "allowed"},
			{wan4 + ":81", "none", "no rule"}, {"[" + wan6 + "]:81", "none", "no rule"}})
	})
	wait.Go(func() {
		probe("wan", [][3]string{
			{published, "lan " + wan4, "translated"}, {"[" + lan6 + "]", "lan " + wan6, "a rule"},
			{lan4, "none", "no rule"}, {published + ":81", "none", "no rule"}, {"[" + lan6 + "]:81", "none", "no rule"},
			{gate4 + ":22", "none", "the shell"}, {gate4 + ":4444", "none", "the console"}, {"[" + gate6 + "]:4444", "none", "the console"}})
	})
	wait.Wait()
}

// reboot cuts the power: nothing is written on the way down.
func (l *lab) reboot() { l.Helper(); l.powerCut("gate") }

func (l *lab) powerCut(machine string) {
	l.Helper()
	id := l.run(machine, "cat /proc/sys/kernel/random/boot_id")
	if out, err := exec.Command("VBoxManage", "controlvm", "brickgate-"+machine, "reset").CombinedOutput(); err != nil {
		l.Fatalf("%v: %s", err, out)
	}
	l.until(machine+" starts again", 90*time.Second, func() bool {
		now, err := l.try(machine, "cat /proc/sys/kernel/random/boot_id")
		return err == nil && now != id
	})
}

const web = `
import http.server, socket, sys, threading
class S(http.server.ThreadingHTTPServer):
    address_family = socket.AF_INET6
    def server_bind(self):
        self.socket.setsockopt(socket.IPPROTO_IPV6, socket.IPV6_V6ONLY, 0)
        super().server_bind()
class H(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200); self.end_headers()
        if self.path == "/large":
            for i in range(400): self.wfile.write(bytes(100000)) # 40 MB
            return
        self.wfile.write((sys.argv[1] + " " + self.client_address[0].replace("::ffff:", "")).encode())
    def log_message(self, *a): pass
threading.Thread(target=S(("::", 81), H).serve_forever).start()
S(("::", 80), H).serve_forever()
`

// host gives a machine its addresses and starts its web server.
func (l *lab) host(name, v4, v6, gateway4, gateway6 string) {
	l.run(name, fmt.Sprintf(`set -e
ip link set eth1 down; ip addr flush dev eth1; ip link set eth1 up
ip addr add %s/24 dev eth1; ip addr add %s/64 dev eth1 nodad
for net in 203.0.113.0/24 10.242.2.0/24 10.0.0.0/24; do ip route add $net via %s dev eth1 2>/dev/null || true; done # not its own
ip -6 route replace default via %s dev eth1 metric 1
cat >/tmp/web.py <<'EOF'%sEOF
systemctl stop 'lab-*' iso-web 2>/dev/null || true
pkill -f 'http.serve[r]' || true # of the test of the image
systemctl reset-failed 'lab-*' 2>/dev/null || true
systemd-run -q --unit lab-web python3 /tmp/web.py %s`, v4, v6, gateway4, gateway6, web, name))
}

// document is the reference configuration, with what the three machines need.
func document() *model.Document {
	d := sample.Document()
	add := func(id string, kind model.Kind, name string, data any) {
		d.Objects = append(d.Objects, model.Object{ID: model.ID(id), Kind: kind, Name: name, Data: data})
	}
	// how this computer reaches the machine
	add("nat", "interface", "Outside of the lab", &model.Interface{Device: "eth0", Enabled: true, IPv4: model.Addressing{Mode: model.ModeDHCP}})
	// by its address: with an unusable ruleset and no agent, nobody knows what DHCP gave
	add("here", "network", "This computer", &model.Network{IPv4: netip.MustParsePrefix("10.0.2.0/24")})
	i := d.Index()
	i["console"].Data.(*model.Console).Networks = []model.ID{"lan:network", "here"}
	i["shell"].Data.(*model.Shell).Networks = []model.ID{"here"}
	add("pc", "host", "PC", &model.Host{IPv4: netip.MustParseAddr(lan4), IPv6: netip.MustParseAddr(lan6)})
	add("publish", "nat", "", &model.NAT{Type: "dnat", Source: model.Internet, Service: "svc:http", Destination: "wan:address:web", NewDestination: "pc", AutoRule: true, Enabled: true})
	add("pc6", "host", "PC, IPv6", &model.Host{IPv6: netip.MustParseAddr(lan6)})
	add("always", "time_period", "Always", &model.TimePeriod{Type: model.PeriodRecurring, Weekdays: model.Weekdays, From: "00:00", To: "00:00"})
	add("over", "time_period", "Over", &model.TimePeriod{Type: model.PeriodSingle, Start: "2020-01-01T00:00", End: "2020-01-02T00:00"})
	add("closed", "rule", "", &model.Rule{Sources: []model.ID{model.Internet}, Services: []model.ID{"svc:http"}, Destinations: []model.ID{"pc6"}, Action: "drop", Enabled: true, Period: "over"})
	add("inbound", "rule", "", &model.Rule{Sources: []model.ID{model.Internet}, Services: []model.ID{"svc:http"}, Destinations: []model.ID{"pc6"}, Action: "allow", Enabled: true, Period: "always"})
	vpn := i["vpn"].Data.(*model.VPN)
	vpn.Enabled, vpn.PublicHost = true, gate4
	add("home", "vpn_profile", "Home office", &model.VPNProfile{Accounts: []model.ID{model.Account(2)}, Networks: []model.ID{"lan:network"}, AutoRule: true, Enabled: true})
	return d
}

func TestLab(t *testing.T) {
	l := newLab(t, 4446, "gate", "lan", "wan")
	var wait sync.WaitGroup
	wait.Go(func() { l.host("lan", lan4, lan6, "10.0.0.1", "fd00:1::1") })
	wait.Go(func() { l.host("wan", wan4, wan6, gate4, gate6) })
	// the package of before leaves the machine as it was, and this one starts from nothing
	l.purge("gate")
	if out := l.run("gate", "getent passwd brickgate brickgate-usage; ls -d /var/lib/brickgate* /usr/lib/systemd/system/*brickgate* /etc/unbound/*brickgate* /etc/kea/*brickgate* /etc/chrony/*brickgate* /etc/systemd/system/*/*brickgate* /usr/lib/systemd/system/ntopng.service.d/* 2>/dev/null; pgrep -a 'ntopng|redis'; true"); out != "" {
		t.Error("the package of before left: ", out)
	}
	if out := l.run("gate", "systemctl is-active chrony; pgrep -a chronyd"); !strings.HasPrefix(out, "active") || strings.Contains(out, "brickgate") {
		t.Error("the clock of the machine without the package: ", out)
	}

	l.install("gate", document())
	wait.Wait()
	l.signIn()
	// the addresses of the tentative period of IPv6
	time.Sleep(3 * time.Second)
	l.reach("after the setup")

	t.Run("vpn", func(t *testing.T) {
		l := l.of(t)
		client := string(l.want("POST", "/api/accounts/2/vpn-file", struct{}{}))
		l.run("wan", "umask 077; cat >/tmp/client.ovpn <<'EOF'\n"+client+"\nEOF\nprintf 'bia\\n"+l.password+"\\n' >/tmp/client.pass\n"+
			"systemd-run -q --unit lab-vpn openvpn --config /tmp/client.ovpn --auth-user-pass /tmp/client.pass")
		defer l.run("wan", "systemctl stop lab-vpn; rm -f /tmp/client.ovpn /tmp/client.pass")
		l.until("the client reaches the LAN over IPv4 and IPv6", 40*time.Second, func() bool {
			out, _ := l.try("wan", "curl -s -m 2 http://"+lan4+"/ ; echo; curl -gs -m 2 http://["+lan6+"]/")
			a, b, _ := strings.Cut(out, "\n")
			return strings.HasPrefix(a, "lan 10.242.2.") && strings.HasPrefix(b, "lan fd")
		})
		if out := string(l.want("GET", "/api/vpn", nil)); !strings.Contains(out, `"username":"bia"`) {
			t.Error(out)
		}
	})

	t.Run("killed", func(t *testing.T) {
		l := l.of(t)
		l.run("gate", "systemctl kill -s KILL brickgate.service brickgate-agent.service; systemctl stop brickgate.service brickgate-agent.service")
		l.reach("with both processes dead")
		l.run("gate", "systemctl start brickgate.service")
		l.signIn()
		l.run("gate", "systemctl kill -s KILL brickgate.service brickgate-agent.service")
		time.Sleep(3 * time.Second)
		l.signIn()
		l.reach("after both were killed and came back")
	})

	t.Run("pending", func(t *testing.T) {
		l := l.of(t)
		var config struct{ Objects []model.Object }
		if err := json.Unmarshal(l.want("GET", "/api/config", nil), &config); err != nil {
			t.Fatal(err)
		}
		for _, o := range config.Objects {
			if n, ok := o.Data.(*model.Interface); ok && o.ID == "lan" {
				n.IPv4.Address = netip.MustParsePrefix("10.0.0.254/24")
				l.want("PUT", "/api/objects/lan", o)
			}
		}
		if out := l.run("gate", "ip -4 -br addr show eth1"); !strings.Contains(out, "10.0.0.254/24") {
			t.Fatal("not applied: ", out)
		}
		// the screen of the machine says where the console is now, and with which certificate
		if out := l.run("gate", "for i in $(seq 30); do grep -s 10.0.0.254 /run/issue.d/brickgate.issue && break; sleep 1; done; cat /run/issue.d/brickgate.issue"); !strings.Contains(out, "https://10.0.0.254:4444") || strings.Contains(out, "https://10.0.0.1:") || !strings.Contains(out, "SHA-256") {
			t.Error("above the login: ", out)
		}
		l.reboot()
		if out := l.run("gate", "ip -4 -br addr show eth1; nft list table inet brickgate | grep -c 10.0.0.254 || true"); !strings.Contains(out, "10.0.0.1/24") || !strings.HasSuffix(out, "\n0") {
			t.Error("the network and the ruleset are not of the confirmed configuration: ", out)
		}
		l.signIn()
		l.reach("after a power cut with a change waiting")
	})

	// how people sign in by SSH: the LAN is let in, and each option is tried by who it is for
	t.Run("shell", func(t *testing.T) {
		l := l.of(t)
		put := func(id string, change func(any)) ([]byte, int) {
			t.Helper()
			var config struct{ Objects []model.Object }
			if err := json.Unmarshal(l.want("GET", "/api/config", nil), &config); err != nil {
				t.Fatal(err)
			}
			i := slices.IndexFunc(config.Objects, func(o model.Object) bool { return string(o.ID) == id })
			change(config.Objects[i].Data)
			return l.call("PUT", "/api/objects/"+id, config.Objects[i])
		}
		answer := func(verb string) {
			t.Helper()
			var config struct {
				Waiting *struct{ Revision int }
			}
			if err := json.Unmarshal(l.want("GET", "/api/config", nil), &config); err != nil || config.Waiting == nil {
				t.Fatal("no change waits for a confirmation: ", err)
			}
			l.want("POST", fmt.Sprintf("/api/revisions/%d/%s", config.Waiting.Revision, verb), struct{}{})
		}
		set := func(verb string, change func(*model.Shell)) {
			t.Helper()
			if out, code := put("shell", func(x any) { change(x.(*model.Shell)) }); code/100 != 2 {
				t.Fatalf("%d %s", code, out)
			}
			if verb != "" {
				answer(verb)
			}
		}
		l.run("gate", "getent shadow loginuser | cut -d: -f2 | grep -qx '!'") // no way in until it is given one
		l.run("lan", "command -v sshpass >/dev/null || DEBIAN_FRONTEND=noninteractive apt-get install -qy sshpass >/dev/null; rm -f /tmp/key*; ssh-keygen -q -t ed25519 -N '' -f /tmp/key; ssh-keygen -q -t ed25519 -N '' -f /tmp/key2")
		public := l.run("lan", "cat /tmp/key.pub")
		password := rand.Text()
		if out, code := l.call("PUT", "/api/shell/users/loginuser/password", map[string]string{"password": password}); code != 204 {
			t.Fatalf("%d %s", code, out)
		}
		if _, code := l.call("PUT", "/api/shell/users/daemon/password", map[string]string{"password": password}); code/100 != 4 {
			t.Error("a user without a shell got a password: ", code)
		}
		port := 22
		signs := func(what, user, with string, want bool) {
			t.Helper()
			options := fmt.Sprintf("-p %d -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o ConnectTimeout=4 -o LogLevel=ERROR ", port)
			command := "ssh -o BatchMode=yes -o IdentitiesOnly=yes -i " + with + " " + options
			if with == "password" {
				command = "SSHPASS='" + password + "' sshpass -e ssh -o PubkeyAuthentication=no " + options
			}
			if out, _ := l.try("lan", command+user+"@10.0.0.1 id -un"); (out == user) != want {
				t.Errorf("%s: %s with %s: %q", what, user, with, out)
			}
		}

		set("confirm", func(x *model.Shell) { x.Networks = append(x.Networks, "lan:network") })
		signs("as the machine has it", "loginuser", "password", true)
		if out, _ := l.try("lan", "SSHPASS='"+password+"' sshpass -e ssh -o PubkeyAuthentication=no -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR loginuser@10.0.0.1 'id -nG; cat /etc/shadow 2>&1; sudo -n id 2>&1'"); !strings.HasPrefix(out, "loginuser\n") || strings.Contains(out, "root:") || strings.Contains(out, "uid=0") {
			t.Error("loginuser has more than it should: ", out)
		}
		set("confirm", func(x *model.Shell) {
			x.Root, x.Keys = "no", true
			x.Authorized = []model.AuthorizedKey{{User: "loginuser", Key: public}, {User: "root", Key: public}}
		})
		signs("only keys", "loginuser", "/tmp/key", true)
		signs("only keys", "loginuser", "/tmp/key2", false)
		signs("only keys", "loginuser", "password", false)
		signs("root never", "root", "/tmp/key", false)
		set("undo", func(x *model.Shell) { x.Root, x.Passwords, x.Keys = "keys", true, false })
		signs("undone", "loginuser", "/tmp/key", true)
		signs("undone", "loginuser", "password", false)
		set("confirm", func(x *model.Shell) { x.Root = "keys" })
		signs("root with a key", "root", "/tmp/key", true)
		if out, code := put("shell", func(x any) { x.(*model.Shell).Keys = false }); code != 422 || !strings.Contains(string(out), "nobody could sign in") {
			t.Errorf("no way in: %d %s", code, out)
		}

		// another port, for this computer too: it comes back before the end
		set("confirm", func(x *model.Shell) { x.Authorized = x.Authorized[:1]; x.Passwords, x.Keys = true, false })
		signs("only passwords", "loginuser", "password", true)
		signs("only passwords", "loginuser", "/tmp/key", false)
		set("", func(x *model.Shell) { x.Port, x.Keys = 2222, true })
		port = 2222
		signs("the other port", "loginuser", "/tmp/key", true)
		port = 22
		signs("the other port", "loginuser", "/tmp/key", false)
		answer("undo")
		signs("undone", "loginuser", "password", true)

		// off: nobody comes in, until the change is undone
		set("", func(x *model.Shell) { x.Off = true })
		signs("off", "loginuser", "password", false)
		if out := string(l.want("GET", "/api/shell", nil)); !strings.Contains(out, `"running":false`) {
			t.Error("the server still runs: ", out)
		}
		answer("undo")
		signs("on again", "loginuser", "password", true)

		// as the machine has it again, which this computer needs for its key
		set("confirm", func(x *model.Shell) {
			x.Networks, x.Root, x.Passwords, x.Keys, x.Authorized = x.Networks[:1], "", false, false, nil
		})
		if out := l.run("gate", "ls -R /etc/ssh | grep brickgate || true"); out != "" {
			t.Error("left behind: ", out)
		}

		if out, code := put("system", func(x any) {
			s := x.(*model.System)
			s.Hostname, s.TimeZone, s.TimeServers = "gate.example.com", "America/Sao_Paulo", []string{"192.0.2.123"}
		}); code/100 != 2 {
			t.Fatalf("%d %s", code, out)
		}
		if out := l.run("gate", "hostname; date +%Z; getent hosts gate.example.com; cat /etc/hostname /etc/chrony/brickgate.conf"); !strings.HasPrefix(out, "gate.example.com\n-03\n127.0.1.1") || !strings.Contains(out, "server 192.0.2.123 iburst") {
			t.Error(out)
		}
		if out, code := put("system", func(x any) { x.(*model.System).TimeZone = "Europe/Nowhere" }); code != 422 {
			t.Errorf("an unknown zone: %d %s", code, out)
		}
		if out := l.run("gate", "journalctl -b --no-pager | grep -cF '"+password+"' || true; ls /var/lib/brickgate* -R >/dev/null; grep -rlF '"+password+"' /var/lib/brickgate /var/lib/brickgate-agent || true"); out != "0" {
			t.Error("the password was written: ", out)
		}
	})

	// names, addresses and time for the LAN, from the programs of Debian under systemd and AppArmor
	t.Run("services", func(t *testing.T) {
		l := l.of(t)
		l.run("wan", `printf 'local stratum 5\nallow all\ncmdport 0\nbindcmdaddress /\npidfile /run/chrony/lab.pid\n' >/etc/chrony/lab.conf
systemctl stop chrony lab-time 2>/dev/null; mkdir -p /run/chrony; systemctl reset-failed lab-time 2>/dev/null; systemd-run -q --unit lab-time chronyd -x -d -u root -f /etc/chrony/lab.conf`)
		object := func(id, kind, name string, data any) model.Object {
			var config struct{ Objects []model.Object }
			if err := json.Unmarshal(l.want("GET", "/api/config", nil), &config); err != nil {
				t.Fatal(err)
			}
			o := model.Object{ID: model.ID(id), Kind: model.Kind(kind), Name: name, Data: data}
			if i := slices.IndexFunc(config.Objects, func(x model.Object) bool { return x.ID == o.ID }); i >= 0 {
				o.Version = config.Objects[i].Version
				if data == nil {
					o = config.Objects[i]
				}
			}
			return o
		}
		put := func(o model.Object) {
			t.Helper()
			l.want("PUT", "/api/objects/"+string(o.ID), o)
		}
		lan := []model.ID{"lan:network"}
		system := object("system", "system", "System", nil)
		system.Data.(*model.System).TimeServers = []string{wan4}
		put(system)
		put(object("dns", "dns", "DNS", &model.DNS{Networks: lan}))
		put(object("ntp", "ntp", "NTP", &model.NTP{Networks: lan}))
		var made struct{ ID model.ID }
		_ = json.Unmarshal(l.want("POST", "/api/objects", map[string]any{"kind": "dhcp_server", "name": "Lab", "data": &model.DHCPServer{Interface: "lan",
			From: netip.MustParseAddr("10.0.0.100"), To: netip.MustParseAddr("10.0.0.120"), Lease: 3600, Enabled: true}}), &made)
		l.want("POST", "/api/objects", map[string]any{"kind": "host", "name": "Reserved", "data": &model.Host{IPv4: netip.MustParseAddr("10.0.0.110"),
			DHCP: made.ID, MACs: []string{"02:00:00:00:00:77"}, Names: []string{"printer.lab.example"}, Reverse: true}})

		// a machine of its own at the wire of the LAN, that knows nothing
		client := func(mac string) string {
			return l.run("lan", `ip netns del c 2>/dev/null; ip netns add c; ip link add mv0 link eth1 type macvlan mode bridge; ip link set mv0 address `+mac+` netns c; ip -n c link set mv0 up; ip link set eth1 promisc on
cat >/tmp/said <<'EOF'
#!/bin/sh
[ "$1" = bound ] || exit 0
ip addr add $ip/$mask dev $interface; ip route add default via $router
echo "$ip $router $dns" >/tmp/got
EOF
chmod +x /tmp/said; rm -f /tmp/got
ip netns exec c udhcpc -i mv0 -n -q -t 5 -T 1 -s /tmp/said >/dev/null 2>&1; cat /tmp/got
server=$(cut -d' ' -f3 /tmp/got)
ip netns exec c host -W 2 printer.lab.example $server | grep address
ip netns exec c host -W 2 10.0.0.110 $server | grep pointer
ip netns exec c python3 -c '
import socket, sys
s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM); s.settimeout(2)
s.sendto(b"\x23" + 47 * b"\0", (sys.argv[1], 123)); b = s.recv(100)
print("time", b[0] >> 6, b[1])' $server 2>&1 | tail -n 1
ip netns del c`)
		}
		complete := func(when string) {
			t.Helper()
			l.until("the clock of the firewall is right "+when, time.Minute, func() bool {
				return strings.Contains(l.run("gate", "timedatectl show --property=NTPSynchronized"), "yes")
			})
			for mac, address := range map[string]string{"02:00:00:00:00:77": "10.0.0.110", "02:00:00:00:00:78": "10.0.0.1"} {
				out := client(mac)
				for _, part := range []string{address, " 10.0.0.1 10.0.0.1\n", "printer.lab.example has address 10.0.0.110", "pointer printer.lab.example.", "time 0 6"} {
					if !strings.Contains(out, part) {
						t.Errorf("%s, %s: %q is not in %s", when, mac, part, out)
					}
				}
			}
			if out := l.run("wan", "host -W 1 -R 1 printer.lab.example "+gate4+" 2>&1; true"); !strings.Contains(out, "timed out") {
				t.Errorf("%s, from outside: %s", when, out)
			}
		}
		complete("after the change")
		if out := string(l.want("GET", "/api/dhcp/leases", nil)); !strings.Contains(out, `"10.0.0.110"`) {
			t.Error("leases: ", out)
		}
		l.want("DELETE", "/api/dns/cache", nil)

		// each program refuses once: nothing of the change stays
		for program, change := range map[string]model.Object{
			"unbound-checkconf": object("dns", "dns", "DNS", &model.DNS{Networks: lan, DNSSEC: true}),
			"kea-dhcp4": object(string(made.ID), "dhcp_server", "Lab", &model.DHCPServer{Interface: "lan", From: netip.MustParseAddr("10.0.0.101"),
				To: netip.MustParseAddr("10.0.0.119"), Lease: 7200, Enabled: true}),
			"chronyd": object("ntp", "ntp", "NTP", &model.NTP{Networks: []model.ID{"lan:network", "wan:network"}}),
		} {
			files := "cat /etc/unbound/brickgate.conf /etc/kea/brickgate/kea-dhcp4.conf /etc/chrony/brickgate.conf"
			before := l.run("gate", files+"; mount --bind /bin/false $(command -v "+program+")")
			if out, code := l.call("PUT", "/api/objects/"+string(change.ID), change); code/100 == 2 {
				t.Errorf("%s refuses, and the change was accepted: %s", program, out)
			}
			l.run("gate", "umount $(command -v "+program+")")
			if now := l.run("gate", files); now != before {
				t.Errorf("%s refused, and its file changed:\n%s\n%s", program, before, now)
			}
		}
		complete("after three refused changes")
		l.reboot()
		l.signIn()
		complete("after a start")
		if out := l.run("gate", "systemctl --failed --no-legend --plain | grep -v vboxadd; journalctl -b --no-pager | grep 'apparmor=\"DENIED\"' | grep -E 'unbound|kea|chronyd' || true"); out != "" {
			t.Error("failed or denied: ", out)
		}
		// off again: the programs stop
		put(object("dns", "dns", "DNS", &model.DNS{}))
		l.want("PUT", "/api/objects/"+string(made.ID), object(string(made.ID), "dhcp_server", "Lab", &model.DHCPServer{Interface: "lan",
			From: netip.MustParseAddr("10.0.0.100"), To: netip.MustParseAddr("10.0.0.120"), Lease: 3600}))
		if out := l.run("gate", "systemctl is-active unbound kea-dhcp4-server chrony; true"); out != "inactive\ninactive\nactive" {
			t.Error("after they were turned off: ", out)
		}
	})

	// a capture runs without privileges and does not outlive the agent
	// the examples of docs/api.md, as they are written there
	t.Run("api", func(t *testing.T) {
		l := l.of(t)
		guide, err := os.ReadFile("../../docs/api.md")
		if err != nil {
			t.Fatal(err)
		}
		var accounts []struct {
			ID       uint
			Username string
		}
		if err := json.Unmarshal(l.want("GET", "/api/accounts", nil), &accounts); err != nil {
			t.Fatal(err)
		}
		at := slices.IndexFunc(accounts, func(a struct {
			ID       uint
			Username string
		}) bool {
			return a.Username == "ana"
		})
		var made struct{ Secret string }
		if err := json.Unmarshal(l.want("POST", "/api/tokens", map[string]any{"name": "guide", "account_id": accounts[at].ID, "change": true, "enabled": true, "networks": []string{"10.0.0.0/24"}}), &made); err != nil {
			t.Fatal(err)
		}
		script := "set -e -o pipefail; cd $(mktemp -d); export HOME=$PWD\n"
		for _, block := range strings.Split(string(guide), "```bash\n")[1:] {
			code, _, _ := strings.Cut(block, "```")
			code = strings.Replace(code, `read -rsp "Token: " token`, "token="+made.Secret, 1)
			script += strings.Replace(code, "192.0.2.1", "10.0.0.1", 1)
		}
		l.run("lan", "apt-get -qq install -y jq curl openssl >/dev/null 2>&1; command -v jq curl openssl")
		out, err := l.try("lan", "bash <<'GUIDE'\n"+script+"\necho; echo all of it\nGUIDE")
		if err != nil || !strings.Contains(out, "console\tConsole access") || !strings.HasSuffix(out, "all of it") || strings.Contains(out, `"status":4`) {
			t.Fatalf("%v\n%s", err, out)
		}
		// another key than the one that was compared is refused before the token is sent
		if out := l.run("lan", "curl -sSk --pinnedpubkey sha256//AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA= https://10.0.0.1:4444/ 2>&1 || true"); !strings.Contains(out, "public key") {
			t.Error("a wrong key: ", out)
		}
		if out := l.run("gate", "cat /sys/class/net/eth*/mtu; journalctl -b --no-pager | grep -c '"+made.Secret+"' || true"); !strings.Contains(out, "1400") || !strings.HasSuffix(out, "\n0") {
			t.Error("the change that was confirmed, and the secret in the journal: ", out)
		}
		if list := string(l.want("GET", "/api/revisions", nil)); !strings.Contains(list, "ana (token guide)") {
			t.Error("the changelog does not name the token")
		}
		// the card gets its size back
		var config struct{ Objects []model.Object }
		if err := json.Unmarshal(l.want("GET", "/api/config", nil), &config); err != nil {
			t.Fatal(err)
		}
		for _, o := range config.Objects {
			if n, ok := o.Data.(*model.Interface); ok && n.MTU == 1400 {
				n.MTU = 0
				var r struct{ Revision struct{ Number uint64 } }
				if err := json.Unmarshal(l.want("PUT", "/api/objects/"+string(o.ID), o), &r); err != nil {
					t.Fatal(err)
				}
				l.http.CloseIdleConnections()
				l.want("POST", fmt.Sprintf("/api/revisions/%d/confirm", r.Revision.Number), nil)
			}
			if o.Name == "Printer" {
				t.Error("the host is still there")
			}
		}
	})
	t.Run("capture", func(t *testing.T) {
		l := l.of(t)
		body := map[string]any{"device": "eth1", "minutes": 5, "hosts": []string{lan4}, "protocol": "tcp", "port": 80}
		l.want("POST", "/api/capture", body)
		seen := func() string {
			b, _ := l.call("GET", "/api/capture/packets", nil)
			return string(b)
		}
		time.Sleep(time.Second)
		l.run("lan", "curl -gs -m 2 http://"+wan4+"/ >/dev/null; true")
		l.until("the packets of the client", 3*time.Second, func() bool { return strings.Contains(seen(), `"info":"SYN"`) })
		if out := seen(); !strings.Contains(out, wan4) || strings.Contains(out, `"source_port":4444`) {
			t.Error(out)
		}
		if out := l.run("gate", "ps -C tcpdump -o user= | sort -u"); out != "tcpdump" {
			t.Errorf("tcpdump runs as %q", out)
		}
		l.run("gate", "systemctl kill -s KILL --kill-whom=main brickgate-agent.service; sleep 5")
		if out := l.run("gate", "pgrep -a tcpdump; ls /var/lib/brickgate-agent/capture.pcap 2>/dev/null; true"); out != "" {
			t.Error("left behind: ", out)
		}
		l.reach("after the agent was killed during a capture")
		if out, err := l.try("gate", "command -v termshark >/dev/null && exit 0; brickgate capture eth1"); err == nil && out != "" || err != nil && !strings.Contains(out, "sudo apt install termshark") {
			t.Error("without termshark: ", out, err)
		}
	})

	t.Run("unusable", func(t *testing.T) {
		l := l.of(t)
		spoil := `sed -i -E 's/"ruleset": ?"/&unusable /' /var/lib/brickgate-agent/last-good.json && grep -q '"unusable ' /var/lib/brickgate-agent/last-good.json && sync`
		l.run("gate", spoil+" && systemctl mask -q brickgate-agent.service && sync")
		l.reboot()
		l.signIn() // the console runs and is reached
		for machine, targets := range map[string]string{"lan": wan4 + " [" + wan6 + "]", "wan": published + " [" + lan6 + "] " + gate4 + ":4444"} {
			if out := l.run(machine, "for x in "+targets+"; do curl -gs -m 2 http://$x/ && echo open; done; true"); out != "" {
				t.Errorf("open from %s with an unusable ruleset: %s", machine, out)
			}
		}
		l.run("gate", "systemctl unmask -q brickgate-agent.service && systemctl start brickgate-agent.service")
		time.Sleep(4 * time.Second)
		l.reach("after the agent started again")
		l.run("gate", spoil)
		l.reboot()
		l.signIn()
		time.Sleep(3 * time.Second)
		l.reach("after a boot with an unusable ruleset and the agent")
		l.run("gate", "truncate -s 100 /var/lib/brickgate-agent/last-good.json && sync")
		l.reboot()
		l.signIn()
		time.Sleep(3 * time.Second)
		l.reach("after a boot with the last configuration damaged")
	})

	// who uses the network, with ntopng itself: vagrant provision gate --provision-with ntopng
	t.Run("usage", func(t *testing.T) {
		l := l.of(t)
		state := func() (x struct{ State, Problem string }) {
			b, _ := l.call("GET", "/api/usage", nil)
			_ = json.Unmarshal(b, &x)
			return
		}
		is := func(want string, limit time.Duration) {
			t.Helper()
			l.until(want, limit, func() bool { return state().State == want })
		}
		offload := func() string {
			return l.run("gate", "command -v ethtool >/dev/null || exit 0; ethtool -k eth1 | grep -E '^(tcp-segmentation|generic-segmentation|generic-receive)-offload'")
		}
		measure := func(on bool) {
			t.Helper()
			var now struct{ Objects []model.Object }
			if err := json.Unmarshal(l.want("GET", "/api/config", nil), &now); err != nil {
				t.Fatal(err)
			}
			for _, o := range now.Objects {
				if o.ID == "usage" {
					o.Data = &model.Usage{Enabled: on, Interfaces: []model.ID{"lan"}, KeepDays: 30}
					l.want("PUT", "/api/objects/usage", o)
				}
			}
		}
		had := offload()
		measure(true)
		if l.run("gate", "command -v ntopng || true") == "" {
			is("missing", 15*time.Second)
			l.reach("without ntopng")
			t.Skip("ntopng is not installed on gate")
		}
		is("active", time.Minute)
		l.until("it captures", time.Minute, func() bool {
			l.run("lan", "ping -c 1 -W 1 "+wan4+" >/dev/null || true")
			return strings.Contains(string(l.want("GET", "/api/usage/lan/now", nil)), `"`+lan4+`"`)
		})
		l.run("lan", "curl -s --limit-rate 20M -o /dev/null http://"+wan4+"/large")
		said := []byte{}
		defer func() {
			if t.Failed() {
				t.Logf("the last answer: %.1000s", said)
			}
		}()
		l.until("the download is seen", 30*time.Second, func() bool {
			var now struct {
				List []struct {
					Address  string
					Received uint64
				}
			}
			l.run("lan", "ping -c 3 -i 0.3 -W 1 "+wan4+" >/dev/null || true") // ntopng counts the end of a flow when another packet passes
			said = l.want("GET", "/api/usage/lan/now", nil)
			_ = json.Unmarshal(said, &now)
			return slices.ContainsFunc(now.List, func(h struct {
				Address  string
				Received uint64
			}) bool {
				return h.Address == lan4 && h.Received > 38e6
			})
		})
		// at a gigabit it may not see every packet, and says so
		l.run("lan", "curl -s -o /dev/null http://"+wan4+"/large")
		l.until("the second one is seen, or how much of it was lost", 30*time.Second, func() bool {
			var now struct {
				Dropped uint64
				List    []struct {
					Address  string
					Received uint64
				}
			}
			l.run("lan", "ping -c 3 -i 0.3 -W 1 "+wan4+" >/dev/null || true")
			said = l.want("GET", "/api/usage/lan/now", nil)
			_ = json.Unmarshal(said, &now)
			return now.Dropped > 0 || slices.ContainsFunc(now.List, func(h struct {
				Address  string
				Received uint64
			}) bool {
				return h.Address == lan4 && h.Received > 76e6
			})
		})

		l.want("POST", "/api/objects", model.Object{Kind: "rule", Comment: "everything", Data: &model.Rule{Sources: []model.ID{model.Any}, Services: []model.ID{model.AnyService}, Destinations: []model.ID{model.Any}, Action: "allow", Enabled: true}})
		for machine, addresses := range map[string]string{"lan": "10.0.0.1 [fd00:1::1]", "wan": gate4 + " [" + gate6 + "]"} {
			if out := l.run(machine, "for a in "+addresses+"; do for p in 3000 3001 6379; do curl -gs -m 2 http://$a:$p/ && echo $a $p; done; done; true"); out != "" {
				t.Errorf("open from %s: %s", machine, out)
			}
		}
		if out := l.run("gate", "ss -Hltn | grep -E ':(3000|3001|6379) ' | grep -v 127.0.0.1:3000 || true; ps -o user= -C ntopng,redis-server | sort -u"); out != "go-asta+" && out != "brickgate-usage" {
			t.Error("it listens, or runs as another user: ", out)
		}
		var config struct{ Objects []model.Object }
		if err := json.Unmarshal(l.want("GET", "/api/config", nil), &config); err != nil {
			t.Fatal(err)
		}
		for _, o := range config.Objects {
			if o.Comment == "everything" {
				l.want("DELETE", fmt.Sprintf("/api/objects/%s?version=%d", o.ID, o.Version), nil)
			}
		}

		l.run("gate", "systemctl kill -s STOP brickgate-usage.service")
		l.reach("with a stuck ntopng")
		is("failed", time.Minute)
		l.run("gate", "systemctl kill -s CONT brickgate-usage.service")
		is("active", time.Minute)
		l.run("gate", "systemctl set-property --runtime brickgate-usage.service MemoryMax=40M")
		l.until("ntopng has no memory", time.Minute, func() bool { return strings.Contains(state().Problem, "memory") })
		l.reach("with an ntopng out of memory")
		l.run("gate", "systemctl set-property --runtime brickgate-usage.service MemoryMax=50%")
		is("active", 90*time.Second)
		measure(false)
		is("off", 30*time.Second)
		if out := l.run("gate", "pgrep 'ntopng|redis' || true"); out != "" {
			t.Error("still running: ", out)
		}
		if now := offload(); now != had {
			t.Errorf("the card was %s, and is now %s", had, now)
		}
		measure(true) // the next run removes the package while it measures
	})

	t.Run("disk", func(t *testing.T) {
		l := l.of(t)
		l.run("gate", "dd if=/dev/zero of=/var/lib/full bs=1M 2>/dev/null; dd if=/dev/zero of=/var/lib/full2 bs=1k 2>/dev/null; true")
		defer l.run("gate", "rm -f /var/lib/full /var/lib/full2")
		if out := l.run("gate", "df --output=avail / | tail -1"); strings.TrimSpace(out) != "0" {
			t.Fatal("the disk is not full: ", out)
		}
		l.reach("with a full disk")
		if out, code := l.call("GET", "/api/config", nil); code != 200 {
			t.Errorf("the console with a full disk: %d %s", code, out)
		}
		host := model.Object{ID: "", Kind: "host", Name: "On a full disk", Data: &model.Host{IPv4: netip.MustParseAddr("192.0.2.9")}}
		out, code := l.call("POST", "/api/objects", host)
		if code != 507 {
			t.Errorf("a change with a full disk: %d %.200s", code, out)
		}
		l.reach("after a change with a full disk")
		l.run("gate", "systemctl kill -s KILL brickgate.service brickgate-agent.service")
		time.Sleep(5 * time.Second)
		l.reach("after a restart with a full disk")
		l.run("gate", "rm -f /var/lib/full /var/lib/full2")
		l.signIn()
		host.Name = "With space again"
		l.want("POST", "/api/objects", host)
	})

	t.Run("flood", func(t *testing.T) {
		l := l.of(t)
		size := func() (n int) {
			fmt.Sscan(l.run("gate", "du -sk /var/log/brickgate | cut -f1"), &n)
			return
		}
		before := size()
		l.run("wan", "systemd-run -q --collect --unit lab-flood timeout 15 hping3 -q --flood --udp -p ++1 "+gate4)
		time.Sleep(2 * time.Second)
		l.reach("during a flood")
		l.signIn()
		l.until("the flood ends", 30*time.Second, func() bool { _, err := l.try("wan", "systemctl is-active lab-flood"); return err != nil })
		out := l.run("gate", "nft list counter inet brickgate blocked | grep packets")
		grown := size() - before
		t.Logf("%s; the log grew %d KiB", out, grown)
		if grown > 20<<10 {
			t.Errorf("the log grew %d KiB", grown)
		}
		l.reach("after a flood")
	})
	// as docs/import-from-utm.md says; the pages themselves are tested in internal/browser
	t.Run("import", func(t *testing.T) {
		l := l.of(t)
		file, err := os.ReadFile("../utmimport/testdata/invented.abf.bin")
		if err != nil {
			t.Fatal(err)
		}
		type answer struct {
			Plan     utmimport.Plan
			Base     uint64
			Revision struct{ Number uint64 }
		}
		send := func(o utmimport.Options, base uint64, apply bool) (x answer) {
			t.Helper()
			if err := json.Unmarshal(l.want("POST", "/api/import", map[string]any{"file": file, "options": o, "base": base, "apply": apply}), &x); err != nil {
				t.Fatal(err)
			}
			return
		}
		objects := func() (list []model.Object) {
			t.Helper()
			var x struct{ Objects []model.Object }
			if err := json.Unmarshal(l.want("GET", "/api/config", nil), &x); err != nil {
				t.Fatal(err)
			}
			return x.Objects
		}
		before := len(objects())
		o := utmimport.Options{Links: map[string]model.ID{}, Choices: map[string]utmimport.Choice{}}
		look := send(o, 0, false)
		for i, x := range look.Plan.Interfaces {
			o.Links[x.Ref] = []model.ID{"wan", "lan"}[i%2]
		}
		for look = send(o, 0, false); len(o.Choices) < len(look.Plan.Conflicts); look = send(o, 0, false) {
			for _, c := range look.Plan.Conflicts {
				o.Choices[c.Ref] = c.Suggest
			}
		}
		if now := len(objects()); now != before {
			t.Fatal("looking changed something: ", before, now)
		}
		if r := send(o, look.Base, true).Revision.Number; r != 0 {
			l.call("POST", fmt.Sprintf("/api/revisions/%d/confirm", r), nil) // needed only if it waits
		}
		after := objects()
		off := 0
		for _, x := range after {
			if r, ok := x.Data.(*model.Rule); ok && !r.Enabled {
				off++
			}
		}
		if len(after) <= before || off == 0 {
			t.Errorf("%d objects before, %d after, %d rules disabled", before, len(after), off)
		}
		l.reach("with the rules of the UTM after ours")
		l.reboot()
		l.signIn()
		l.reach("with the rules of the UTM, after a boot")
		again := send(o, 0, false)
		send(o, again.Base, true)
		if now := objects(); len(now) != len(after) {
			t.Errorf("the second import made %d objects", len(now)-len(after))
		}
	})
	if out := l.run("gate", "journalctl -b -q -p err -u 'brickgate*' --no-pager | tail -5"); out != "" {
		t.Log("errors in the journal of the last boot:\n", out)
	}
}
