//go:build integration

package agent

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"brickgate/internal/model"
	"brickgate/internal/netlab"
)

const vpnPassword = `cedilha ç "quotes" \ $1`

// A real OpenVPN client on the Internet side, with the files that the agent issues.
func TestLabVPN(t *testing.T) {
	netlab.New(t)
	dir := t.TempDir()
	a, err := New(Linux{Prefix: netlab.Networkd(t)}, dir, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	work := t.TempDir()

	d := networks(t)
	x := d.Index()["vpn"].Data.(*model.VPN)
	x.Enabled, x.PublicHost, x.Address = true, netlab.WAN4[:len(netlab.WAN4)-1]+"1", "wan:address"
	profile := func(id model.ID, networks []model.ID, auto bool, accounts ...model.ID) model.Object {
		return model.Object{ID: id, Kind: "vpn_profile", Name: string(id), Data: &model.VPNProfile{Accounts: accounts, Networks: networks, AutoRule: auto, Enabled: true}}
	}
	d.Objects = append(d.Objects,
		profile("office", []model.ID{"lan:network"}, true, "account:1"),
		profile("silent", []model.ID{"lan:network"}, false, "account:2"),
		profile("everything", []model.ID{model.Any}, true, "account:4"))
	revision := uint64(0)
	apply := func(d *model.Document) {
		t.Helper()
		revision++
		st, err := a.Apply(revision, d)
		if err == nil && st.Waiting {
			_, err = a.Confirm(revision)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	apply(d)

	hash, _ := bcrypt.GenerateFromPassword([]byte(vpnPassword), bcrypt.MinCost)
	members := Members{Version: 1}
	files := map[string]string{}
	for i, name := range []string{"ana", "bia", "caio", "davi"} { // caio has no profile
		f, err := a.openvpn.issue(model.Account(uint(i + 1)))
		if err != nil {
			t.Fatal(err)
		}
		files[name] = f.Text
		members.List = append(members.List, Member{ID: model.Account(uint(i + 1)), Username: name, PasswordHash: string(hash), Serial: f.Serial, Slot: uint32(i), Enabled: true})
	}
	set := func(change func(*Members)) {
		t.Helper()
		members.List = append([]Member{}, members.List...)
		change(&members)
		members.Version++
		if err := a.SetMembers(members); err != nil {
			t.Fatal(err)
		}
	}
	set(func(*Members) {})
	eventually := func(what string, ok func() bool) {
		t.Helper()
		for start := time.Now(); !ok(); time.Sleep(100 * time.Millisecond) {
			if time.Since(start) > 10*time.Second {
				t.Fatalf("not within ten seconds: %s (%+v)", what, a.openvpn.status(0))
			}
		}
	}
	eventually("the server runs", func() bool { return a.openvpn.status(0).Running })

	// connect starts a client and waits for its result: "up" or what its log says
	attempt := 0
	connect := func(file, username, password string) (result string, stop func()) {
		t.Helper()
		attempt++
		base := filepath.Join(work, fmt.Sprint(attempt))
		text := strings.Replace(file, "auth-user-pass\n", "auth-user-pass "+base+".pass\nconnect-retry 1 1\nconnect-retry-max 2\nserver-poll-timeout 4\nhand-window 5\n", 1)
		if err := errors.Join(os.WriteFile(base+".ovpn", []byte(text), 0o600), os.WriteFile(base+".pass", []byte(username+"\n"+password+"\n"), 0o600)); err != nil {
			t.Fatal(err)
		}
		c := exec.Command("nsenter", "--net=/run/netns/"+netlab.WAN, "openvpn", "--config", base+".ovpn", "--log", base+".log")
		if err := c.Start(); err != nil {
			t.Fatal(err)
		}
		ended := make(chan struct{})
		go func() { _ = c.Wait(); close(ended) }()
		stop = func() { _ = c.Process.Kill(); <-ended }
		t.Cleanup(stop)
		for {
			b, _ := os.ReadFile(base + ".log")
			if strings.Contains(string(b), "Initialization Sequence Completed") {
				return "up", stop
			}
			select {
			case <-ended:
				b, _ = os.ReadFile(base + ".log")
				if strings.Contains(string(b), "AUTH_FAILED") {
					return "refused", stop
				}
				return string(b), stop
			case <-time.After(50 * time.Millisecond):
			}
		}
	}
	want := func(what, file, username, password, result string) func() {
		t.Helper()
		got, stop := connect(file, username, password)
		if got != result {
			t.Fatalf("%s: %s, want %s", what, got, result)
		}
		return stop
	}
	wan := func(script string) string {
		t.Helper()
		out, failed := netlab.Run(netlab.WAN, "", "sh", "-ec", script)
		if failed {
			t.Fatalf("%s: %s", script, out)
		}
		return out
	}
	connections := func() int { return len(a.openvpn.status(0).Connections) }
	listed := func(result string) bool {
		for _, e := range a.openvpn.status(0).Events {
			if strings.Contains(e.Result, result) {
				return e.Source == netlab.WAN4
			}
		}
		return false
	}

	// a stranger gets no answer at all, not even to the first packet of a handshake
	probe := netlab.Conn(t, netlab.WAN, func() (net.Conn, error) { return net.Dial("udp", x.PublicHost+":1194") })
	for _, p := range []string{"hello", "\x38\x01\x02\x03\x04\x05\x06\x07\x08\x00\x00\x00\x00\x00"} {
		_, _ = probe.Write([]byte(p))
	}
	_ = probe.SetReadDeadline(time.Now().Add(700 * time.Millisecond))
	if n, err := probe.Read(make([]byte, 100)); err == nil {
		t.Errorf("a probe got %d bytes", n)
	}

	want("wrong password", files["ana"], "ana", "wrong", "refused")
	want("the certificate of another account", files["bia"], "ana", vpnPassword, "refused")
	want("no profile", files["caio"], "caio", vpnPassword, "refused")
	if got, stop := connect(strings.Replace(files["ana"], "data-ciphers AES-256-GCM:AES-128-GCM:CHACHA20-POLY1305", "data-ciphers AES-256-CBC", 1), "ana", vpnPassword); got == "up" {
		t.Error("a CBC cipher was accepted")
	} else {
		stop()
	}
	for _, r := range []string{"wrong password", "another account", "no enabled profile"} {
		if !listed(r) {
			t.Errorf("no event for: %s", r)
		}
	}

	// ana reaches the internal network, over both families, with her own addresses and only the way to it
	if netlab.Reaches(t, netlab.WAN, netlab.LAN4, "80") {
		t.Fatal("the internal network is open without the VPN")
	}
	netlab.Listen(t, netlab.LAN, "80")
	stop := want("ana", files["ana"], "ana", vpnPassword, "up")
	for _, addr := range []string{netlab.LAN4, netlab.LAN6} {
		if !netlab.Reaches(t, netlab.WAN, addr, "80") {
			t.Errorf("ana does not reach %s", addr)
		}
	}
	routes := wan("ip route; ip -6 route; ip -br addr show tun0")
	for _, w := range []string{"10.0.0.0/24 via 10.242.2.1", "fd00:1::/64", "10.242.2.2/24", "fd00:9::2/64"} {
		if !strings.Contains(routes, w) {
			t.Errorf("no %q in\n%s", w, routes)
		}
	}
	if strings.Contains(routes, "0.0.0.0/1") {
		t.Errorf("not only the way to her network:\n%s", routes)
	}
	// with the address of bia nothing comes through
	wan("ip addr add 10.242.2.3/32 dev tun0")
	if _, failed := netlab.Run(netlab.WAN, "", "ping", "-n", "-c2", "-W1", "-I", "10.242.2.3", "10.242.2.1"); !failed {
		t.Error("a forged address was answered")
	}
	wan("ip addr del 10.242.2.3/32 dev tun0")

	// a second connection replaces the first
	first := a.openvpn.status(0).Connections[0].ID
	again := want("ana again", files["ana"], "ana", vpnPassword, "up")
	eventually("one connection, the new one", func() bool {
		c := a.openvpn.status(0).Connections
		return len(c) == 1 && c[0].ID != first && c[0].Username == "ana" && c[0].IPv4 == netip.MustParseAddr("10.242.2.2")
	})
	stop()
	again()

	// disabled: out within ten seconds, and it stays out
	stop = want("ana", files["ana"], "ana", vpnPassword, "up")
	set(func(m *Members) { m.List[0].Enabled = false })
	eventually("a disabled account is out", func() bool { return connections() == 0 })
	stop()
	want("disabled", files["ana"], "ana", vpnPassword, "refused")
	set(func(m *Members) { m.List[0].Enabled = true })
	if err := a.SetMembers(Members{Version: 1}); !errors.Is(err, ErrOldAccounts) {
		t.Errorf("an older list: %v", err)
	}

	// a new file: the one before is over
	f, err := a.openvpn.issue("account:1")
	if err != nil {
		t.Fatal(err)
	}
	set(func(m *Members) { m.List[0].Serial = f.Serial })
	want("the file before", files["ana"], "ana", vpnPassword, "refused")
	stop = want("the new file", f.Text, "ana", vpnPassword, "up")
	if err := a.openvpn.end(a.openvpn.status(0).Connections[0].ID); err != nil {
		t.Error(err)
	}
	stop()
	eventually("the connection ended", func() bool { return connections() == 0 })

	// bia has no automatic rule: she connects, and reaches nothing until a rule names her
	stop = want("bia", files["bia"], "bia", vpnPassword, "up")
	if netlab.Reaches(t, netlab.WAN, netlab.LAN4, "80") {
		t.Error("a profile without the automatic rule opened its network")
	}
	d = d.Clone()
	d.Objects = append(d.Objects, model.Object{ID: "r1", Kind: "rule", Data: &model.Rule{
		Sources: []model.ID{"account:2"}, Services: []model.ID{"svc:http"}, Destinations: []model.ID{"lan:network"}, Action: "allow", Enabled: true}})
	apply(d)
	if !netlab.Reaches(t, netlab.WAN, netlab.LAN4, "80") {
		t.Error("the rule for bia does not work, or the change ended her connection")
	}
	// without her profile she is out
	d = d.Clone()
	d.Index()["silent"].Data.(*model.VPNProfile).Enabled = false
	apply(d)
	eventually("no profile any more", func() bool { return connections() == 0 })
	stop()

	// davi sends everything through the tunnel: on his own card only the tunnel itself is seen
	wan(`nft add table inet leak; nft add chain inet leak out '{ type filter hook output priority 0; }'
		nft add set inet leak seen '{ typeof meta nfproto . meta l4proto . @th,0,16; flags dynamic; size 64; }'
		nft add rule inet leak out oifname eth0 ip daddr 203.0.113.1 icmp type destination-unreachable counter accept comment answer-to-the-server
		nft add rule inet leak out oifname eth0 meta l4proto != udp update @seen '{ meta nfproto . meta l4proto . @th,0,16 }'
		nft add rule inet leak out oifname eth0 meta l4proto != '{ udp, ipv6-icmp }' counter
		nft add rule inet leak out oifname eth0 udp dport != 1194 counter
		nft add rule inet leak out oifname eth0 icmpv6 type echo-request counter`)
	want("davi", files["davi"], "davi", vpnPassword, "up")
	wan("ping -n -c1 -W1 198.51.100.9 || true; ping -n -c1 -W1 2001:db8:77::9 || true; echo x | timeout 1 openssl s_client -connect '[2001:db8:77::9]:443' >/dev/null 2>&1 || true")
	// apart: the answer to what the server still sent to the closed port of the client before
	out := wan("nft list table inet leak")
	t.Log(out)
	if _, rest, _ := strings.Cut(out, "answer-to-the-server"); strings.Count(rest, "packets 0") != 3 {
		t.Errorf("something left beside the tunnel:\n%s", out)
	}

	// the control channel is for root
	for name, mode := range map[string]os.FileMode{"vpn": 0o700, "vpn/server.conf": 0o600, "vpn/ca.key": 0o600, "vpn-accounts.json": 0o600} {
		if st, err := os.Stat(filepath.Join(dir, name)); err != nil || st.Mode().Perm() != mode {
			t.Errorf("%s: %v %v", name, st, err)
		}
	}
	if out, err := exec.Command("ps", "-o", "user=", "-C", "openvpn").Output(); err == nil && !strings.Contains(string(out), "nobody") {
		t.Errorf("the server still is %s", out)
	}

	// off: nothing runs, and no connection of a client is left to go on in clear
	netlab.Run(netlab.FW, "", "sh", "-ec", `for n in "10.242.2.77 10.0.0.2" "10.0.0.2 10.242.2.77" "10.0.0.2 192.0.2.77"; do
		set -- $n; conntrack -I -p tcp -s $1 -d $2 --sport 4000 --dport 80 --state ESTABLISHED -t 300; done`)
	known := func(addr string) bool {
		out, _ := netlab.Run(netlab.FW, "", "conntrack", "-L")
		return strings.Contains(out, addr)
	}
	if !known("10.242.2.77") || !known("192.0.2.77") {
		t.Fatal("the connections of the test were not made")
	}
	d = d.Clone()
	d.Index()["vpn"].Data.(*model.VPN).Enabled = false
	apply(d)
	if st := a.openvpn.status(0); st.Running || len(st.Connections) != 0 {
		t.Errorf("off: %+v", st)
	}
	if _, failed := netlab.Run(netlab.FW, "", "ip", "link", "show", "tun-ga0"); !failed {
		t.Error("the device of the VPN is still there")
	}
	if known("10.242.2.77") || !known("192.0.2.77") {
		t.Error("the connections of the clients, and only those, had to end")
	}
}

// Every kind of server that can be configured starts.
func TestLabVPNServer(t *testing.T) {
	netlab.New(t)
	a, err := New(Linux{Prefix: netlab.Networkd(t)}, t.TempDir(), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	for i, change := range []func(*model.VPN){
		func(x *model.VPN) {},
		func(x *model.VPN) { x.Protocol, x.Port = "tcp", 443 },
		func(x *model.VPN) { x.PoolIPv4, x.Port = netip.MustParsePrefix("10.99.0.0/16"), 1195 },
		func(x *model.VPN) { x.PoolIPv4 = netip.MustParsePrefix("10.99.0.8/29") },
	} {
		d := networks(t)
		x := d.Index()["vpn"].Data.(*model.VPN)
		x.Enabled, x.PublicHost = true, "vpn.example"
		change(x)
		if _, err := a.Apply(uint64(i+1), d); err != nil {
			t.Fatal(err)
		}
		for start := time.Now(); !a.openvpn.status(0).Running; time.Sleep(50 * time.Millisecond) {
			if time.Since(start) > 8*time.Second {
				t.Fatalf("%+v does not start: %+v", x, a.openvpn.status(0))
			}
		}
		if i > 0 {
			if _, err := a.Confirm(uint64(i + 1)); err != nil {
				t.Fatal(err)
			}
		}
	}
}
