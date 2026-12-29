//go:build integration

package agent

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"brickgate/internal/model"
	"brickgate/internal/netlab"
	"brickgate/internal/render"
)

// Two telephones on the Internet side, with the files that the console gives.
func TestLabWireGuard(t *testing.T) {
	// the test must not load a module into the kernel of whoever runs it
	if _, err := os.Stat("/sys/module/wireguard"); err != nil {
		t.Skip("the module wireguard is not loaded: modprobe wireguard, on a machine for tests")
	}
	netlab.New(t)
	dir := t.TempDir()
	sys := Linux{Prefix: netlab.Networkd(t)}
	// what an agent that was killed left behind: another address, and a device that nobody knows
	stranger, strangerPublic := pair(t)
	old := &model.WireGuard{Port: 40000, Pool: model.Pool{PoolIPv4: netip.MustParsePrefix("10.77.0.0/24"), PoolIPv6: netip.MustParsePrefix("fd00:77::/64")}}
	if err := sys.WireGuard("wg-ga0", 1420, render.WireGuardServer(old, stranger, []render.Peer{{Key: strangerPublic}}), render.ServerAddresses(old.Pool)); err != nil {
		t.Fatal(err)
	}
	a, err := New(sys, dir, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })

	d := networks(t)
	x := d.Index()["wireguard"].Data.(*model.WireGuard)
	server4 := netlab.WAN4[:len(netlab.WAN4)-1] + "1"
	x.PublicHost, x.PoolIPv4, x.PoolIPv6 = server4, netip.MustParsePrefix("10.51.0.0/24"), netip.MustParsePrefix("fd00:51::/64")
	d.Objects = append(d.Objects,
		model.Object{ID: "h4", Kind: "host", Name: "h4", Data: &model.Host{IPv4: netip.MustParseAddr(netlab.LAN4)}},
		model.Object{ID: "office", Kind: "vpn_profile", Name: "office", Data: &model.VPNProfile{Accounts: []model.ID{"account:1"}, Networks: []model.ID{"lan:network"}, AutoRule: true, Enabled: true}},
		model.Object{ID: "one", Kind: "vpn_profile", Name: "one", Data: &model.VPNProfile{Accounts: []model.ID{"account:2"}, Networks: []model.ID{"h4"}, AutoRule: true, Enabled: true}})
	revision := uint64(0)
	apply := func() {
		t.Helper()
		revision++
		st, err := a.Apply(revision, d.Clone())
		if err == nil && st.Waiting {
			_, err = a.Confirm(revision)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	fw := func(args ...string) string { out, _ := netlab.Run(netlab.FW, "", args...); return out }
	apply() // off
	if out := fw("ip", "link", "show", "wg-ga0"); !strings.Contains(out, "does not exist") {
		t.Fatalf("the leftover is still there: %s", out)
	}
	x.Enabled, x.Address = true, "wan:address"
	apply()

	members := Members{Version: 1}
	set := func(change func()) {
		t.Helper()
		members.List, members.Devices = slices.Clone(members.List), slices.Clone(members.Devices)
		change()
		members.Version++
		if err := a.SetMembers(members); err != nil {
			t.Fatal(err)
		}
	}
	st, err := a.wireguard.status()
	if err != nil || !st.Running {
		t.Fatalf("%+v %v", st, err)
	}
	public := map[int]string{}
	// connect gives the telephone n of the WAN a new key, and its routes as the file says. It is always
	// reached through the tunnel: the LAN has no other way
	connect := func(n int) string {
		t.Helper()
		private, key := pair(t)
		public[n] = key
		file, ok := render.WireGuardFile(d, render.Facts{}, model.Account(uint(n)), uint32(n-1), private, st.PublicKey)
		if !ok {
			t.Fatal("no file")
		}
		return file
	}
	phone := func(n int, file string) {
		t.Helper()
		ns := fmt.Sprint("phone", n)
		netlab.Run(netlab.WAN, "", "ip", "link", "del", ns)
		var strip []string
		var addresses, allowed string
		for line := range strings.Lines(file) {
			name, value, _ := strings.Cut(strings.TrimSpace(line), " = ")
			switch name {
			case "Address":
				addresses = value
			case "MTU", "DNS":
			case "AllowedIPs":
				allowed = value
				fallthrough
			default:
				strip = append(strip, strings.TrimSpace(line))
			}
		}
		script := fmt.Sprintf("ip link add %s mtu 1420 type wireguard; wg setconf %s /dev/stdin; ip link set %s up;", ns, ns, ns)
		for _, x := range strings.Split(addresses, ", ") {
			script += fmt.Sprintf("ip address add %s dev %s;", x, ns)
		}
		// two telephones in one namespace: a table for each, chosen by its addresses
		for _, x := range strings.Split(allowed, ", ") {
			script += fmt.Sprintf("ip route add %s dev %s table %d;", x, ns, 100+n)
		}
		for _, x := range strings.Split(addresses, ", ") {
			script += fmt.Sprintf("ip rule del from %s 2>/dev/null || true; ip rule add from %s lookup %d;", x, x, 100+n)
		}
		script = strings.ReplaceAll(script, "ip rule del from fd", "ip -6 rule del from fd")
		script = strings.ReplaceAll(script, "ip rule add from fd", "ip -6 rule add from fd")
		if out, failed := netlab.Run(netlab.WAN, strings.Join(strip, "\n")+"\n", "sh", "-ec", script); failed {
			t.Fatalf("%s: %s", script, out)
		}
	}
	files := map[int]string{1: connect(1), 2: connect(2)}
	set(func() {
		members.List = []Member{{ID: "account:1", Username: "ana", Enabled: true}, {ID: "account:2", Username: "bia", Slot: 1, Enabled: true}}
		members.Devices = []Device{{"account:1", public[1], 0}, {"account:2", public[2], 1}}
	})
	phone(1, files[1])
	phone(2, files[2])
	netlab.Listen(t, netlab.LAN, "7000")
	from := func(n int, v6 bool) string {
		if v6 {
			return fmt.Sprintf("fd00:51::%d", n+1)
		}
		return fmt.Sprintf("10.51.0.%d", n+1)
	}
	reach := func(n int, to string) bool {
		t.Helper()
		return netlab.Dial(t, netlab.WAN, from(n, strings.Contains(to, ":")), to, "7000") != ""
	}
	for _, c := range []struct {
		phone int
		to    string
		want  bool
	}{
		{1, netlab.LAN4, true}, {1, netlab.LAN6, true},
		{2, netlab.LAN4, true}, {2, netlab.LAN6, false}, // its profile has only IPv4 of one host
	} {
		if got := reach(c.phone, c.to); got != c.want {
			t.Errorf("telephone %d to %s: %v", c.phone, c.to, got)
		}
	}
	// its file has no route to that, but a person may write one: the rules decide
	if out, failed := netlab.Run(netlab.WAN, "", "sh", "-ec", "wg set phone2 peer "+st.PublicKey+" allowed-ips 0.0.0.0/0,::/0; ip -6 route replace fd00:1::/64 dev phone2 table 102"); failed {
		t.Fatal(out)
	}
	blocked := func() uint64 { n, _ := sys.Counters(); return n[render.CountBlocked] }
	was := blocked()
	if reach(2, netlab.LAN6) || blocked() == was {
		t.Errorf("telephone 2 beyond its profile, or its packets never got to the rules (%d blocked)", blocked()-was)
	}
	// with the address of the other one: WireGuard drops it before any rule
	if out, _ := netlab.Run(netlab.WAN, "", "sh", "-c", "ip address add 10.51.0.99/32 dev phone2; ip rule add from 10.51.0.99 lookup 102; ping -c2 -W1 -I 10.51.0.99 "+netlab.LAN4); !strings.Contains(out, "100% packet loss") {
		t.Errorf("an address that is not its own: %s", out)
	}
	if now, err := a.wireguard.status(); err != nil || now.Peers[public[1]].Heard.IsZero() || !strings.HasPrefix(now.Peers[public[1]].Source, netlab.WAN4+":") || now.Peers[public[1]].Received == 0 {
		t.Errorf("state: %+v %v", now, err)
	}

	// a large answer passes, with the size of the segments that fits
	if out := fw("nft", "list", "chain", "inet", "brickgate", "c_segments"); !strings.Contains(out, "wg-ga0") {
		t.Errorf("no limit for the segments: %s", out)
	}

	// a stranger gets no answer
	capture := func(what string, filter string, during func()) string {
		t.Helper()
		file := filepath.Join(t.TempDir(), "packets")
		done := make(chan string)
		go func() {
			out, _ := netlab.Run(netlab.WAN, "", "sh", "-c", "timeout 4 tcpdump -nni eth0 "+filter+" 2>"+file)
			done <- out
		}()
		for start := time.Now(); ; time.Sleep(50 * time.Millisecond) {
			if b, _ := os.ReadFile(file); strings.Contains(string(b), "listening on") {
				break
			}
			if time.Since(start) > 3*time.Second {
				t.Fatalf("tcpdump does not start: %s", what)
			}
		}
		during()
		return strings.TrimSpace(<-done)
	}
	private, _ := pair(t)
	strange, _ := render.WireGuardFile(d, render.Facts{}, "account:1", 7, private, st.PublicKey)
	out := capture("a stranger", "udp port 40003", func() {
		phone(3, strings.Replace(strange, "[Interface]\n", "[Interface]\nListenPort = 40003\n", 1))
		netlab.Dial(t, netlab.WAN, "10.51.0.9", netlab.LAN4, "7000")
	})
	if !strings.Contains(out, "> "+server4+".51820") {
		t.Errorf("the stranger sent nothing, so this proves nothing: %s", out)
	}
	if strings.Contains(out, "IP "+server4+".51820 >") {
		t.Errorf("an answer to a stranger: %s", out)
	}
	netlab.Run(netlab.WAN, "", "ip", "link", "del", "phone3")

	// a person who leaves, with a connection that is open
	stream := func(n int) (lines func() int) {
		t.Helper()
		file := filepath.Join(t.TempDir(), "stream")
		netlab.Start(t, netlab.WAN, "sh", "-c", fmt.Sprintf("exec ping -i 0.1 -W 1 -I %s %s >%s", from(n, false), netlab.LAN4, file))
		return func() int { b, _ := os.ReadFile(file); return strings.Count(string(b), "bytes from") }
	}
	count := stream(1)
	time.Sleep(time.Second)
	if count() < 5 {
		t.Fatalf("the open connection does not work: %d answers", count())
	}
	if out := fw("conntrack", "-L", "-s", from(1, false)); !strings.Contains(out, "src="+from(1, false)) {
		t.Fatalf("no connection is known: %s", out)
	}
	set(func() { members.List[0].Enabled = false })
	time.Sleep(500 * time.Millisecond)
	left := count()
	time.Sleep(1500 * time.Millisecond)
	if n := count(); n != left {
		t.Errorf("%d answers after the account was turned off", n-left)
	}
	if out := fw("conntrack", "-L", "-s", from(1, false)); strings.Contains(out, "src="+from(1, false)) {
		t.Errorf("its connections go on: %s", out)
	}
	if !reach(2, netlab.LAN4) {
		t.Error("the other telephone lost its connection")
	}
	set(func() { members.List[0].Enabled = true })
	time.Sleep(100 * time.Millisecond)

	// a new file: the one before stops working
	again := connect(1)
	set(func() { members.Devices[0].Key = public[1] })
	phone(1, files[1])
	if reach(1, netlab.LAN4) {
		t.Error("the key of before still works")
	}
	// this time with the client of Debian, and the file as it is
	conf := filepath.Join(t.TempDir(), "phone1.conf")
	if err := os.WriteFile(conf, []byte(again), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, failed := netlab.Run(netlab.WAN, "", "sh", "-ec", "ip link del phone1; wg-quick up "+conf); failed {
		t.Fatal(out)
	}
	for _, to := range []string{netlab.LAN4, netlab.LAN6} {
		if !reach(1, to) {
			t.Errorf("the new key does not work: %s", to)
		}
	}

	// an agent that was killed and starts again, with the same key of the server
	b, err := New(sys, dir, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	a = b
	if now, err := a.wireguard.status(); err != nil || now.PublicKey != st.PublicKey || !now.Running {
		t.Errorf("after a kill: %+v %v", now, err)
	}
	for start := time.Now(); !reach(1, netlab.LAN4); {
		if time.Since(start) > 25*time.Second {
			t.Fatal("the telephone does not come back after a kill of the agent")
		}
	}

	// another pool: the connections of the old one end. Without its device nothing for the devices leaves in clear
	x.PoolIPv4 = netip.MustParsePrefix("10.52.0.0/24")
	apply()
	if out := fw("conntrack", "-L", "-s", from(1, false)); strings.Contains(out, "src="+from(1, false)) {
		t.Errorf("connections of the old pool: %s", out)
	}
	if out := fw("ip", "-o", "address", "show", "dev", "wg-ga0"); !strings.Contains(out, "10.52.0.1/24") || strings.Contains(out, "10.51.0.1") {
		t.Errorf("addresses: %s", out)
	}
	leak := func() string {
		return capture("a leak", "host 10.52.0.2 or host fd00:51::2", func() {
			netlab.Run(netlab.LAN, "", "ping", "-c2", "-W1", "10.52.0.2")
			netlab.Run(netlab.LAN, "", "ping", "-c2", "-W1", "fd00:51::2")
			netlab.Run(netlab.FW, "", "ping", "-c1", "-W1", "10.52.0.2")
		})
	}
	fw("ip", "link", "del", "wg-ga0") // as if somebody took it away: the default route is all that is left
	fw("ip", "route", "replace", "default", "via", netlab.WAN4)
	fw("ip", "-6", "route", "replace", "default", "via", netlab.WAN6)
	if out := leak(); out != "" {
		t.Errorf("in clear on the Internet: %s", out)
	}
	fw("nft", "flush", "chain", "inet", "brickgate", "c_output")
	fw("nft", "flush", "chain", "inet", "brickgate", "c_forward")
	fw("nft", "add", "rule", "inet", "brickgate", "c_forward", "accept")
	if out := leak(); !strings.Contains(out, "10.52.0.2") || !strings.Contains(out, "fd00:51::2") {
		t.Errorf("without the guard nothing is seen, so the test before proves nothing: %q", out)
	}

	x.Enabled = false
	apply()
	if out := fw("ss", "-lnu"); strings.Contains(out, "51820") {
		t.Errorf("the port stays open: %s", out)
	}
}

func pair(t *testing.T) (private, public string) {
	t.Helper()
	k, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(k.Bytes()), base64.StdEncoding.EncodeToString(k.PublicKey().Bytes())
}
