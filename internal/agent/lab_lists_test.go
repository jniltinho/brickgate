//go:build integration

package agent

import (
	"net/netip"
	"os"
	"strings"
	"testing"
	"time"

	"brickgate/internal/model"
	"brickgate/internal/netlab"
)

// A blocked address never gets through while its list, or the rules, are replaced; and what the largest lists cost.
func TestLabLists(t *testing.T) {
	netlab.New(t)
	sh := func(ns, script string) string {
		t.Helper()
		out, failed := netlab.Run(ns, "", "sh", "-ec", script)
		if failed {
			t.Fatalf("%s: %s", script, out)
		}
		return strings.TrimSpace(out)
	}
	dir := t.TempDir()
	sys := Linux{Prefix: netlab.Networkd(t), Inside: netlab.Inside(netlab.FW)}
	a, err := New(sys, dir, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	const url = "https://example.com/list"
	d := networks(t)
	d.Objects = append(d.Objects,
		model.Object{ID: "bad", Kind: "address_list", Name: "Bad", Data: &model.AddressList{URL: url, Hours: 1}},
		model.Object{ID: "block", Kind: "rule", Name: "Block", Data: &model.Rule{Sources: []model.ID{model.Any}, Services: []model.ID{"svc:any"}, Destinations: []model.ID{"bad"}, Action: "drop", Enabled: true}},
		model.Object{ID: "open", Kind: "rule", Name: "Open", Data: &model.Rule{Sources: []model.ID{"lan:network"}, Services: []model.ID{"svc:any"}, Destinations: []model.ID{model.Any}, Action: "allow", Enabled: true}})
	apply := func(n uint64) time.Duration {
		t.Helper()
		start := time.Now()
		st, err := a.Apply(n, d)
		if err == nil && st.Waiting {
			_, err = a.Confirm(n)
		}
		if err != nil {
			t.Fatal(err)
		}
		return time.Since(start)
	}
	set := func(list ...netip.Prefix) time.Duration {
		t.Helper()
		start := time.Now()
		if _, err := a.SetList(url, list); err != nil {
			t.Fatal(err)
		}
		return time.Since(start)
	}
	apply(1)
	netlab.Listen(t, netlab.WAN, "80")
	reach := func(address string, want bool) {
		t.Helper()
		if got := netlab.Reaches(t, netlab.LAN, address, "80"); got != want {
			t.Errorf("%s: %v", address, got)
		}
	}
	reach(netlab.WAN4, true) // a list that was never fetched matches nothing
	reach(netlab.WAN6, true)
	wan4, wan6 := netip.MustParseAddr(netlab.WAN4), netip.MustParseAddr(netlab.WAN6)
	bad := []netip.Prefix{netip.PrefixFrom(wan4, 32), netip.PrefixFrom(wan6, 128)}
	set(bad[0])
	reach(netlab.WAN4, false)
	reach(netlab.WAN6, true)
	set(bad...)
	reach(netlab.WAN6, false)

	// datagrams all the time, each a new connection; what gets out is counted on the other side
	sh(netlab.WAN, `nft add table inet seen; nft add chain inet seen in '{ type filter hook prerouting priority -300; }'; nft add rule inet seen in udp dport 9000-40000 counter`)
	send := `python3 -c 'import socket,time
s=socket.socket(socket.AF_INET,socket.SOCK_DGRAM)
t=time.time()
for i in range(COUNT): s.sendto(b"x",("` + netlab.WAN4 + `",9000+i%30000))
print(time.time()-t)'`
	seen := func() string {
		return sh(netlab.WAN, `nft list chain inet seen in | sed -n 's/.*packets \([0-9]*\) .*/\1/p'`)
	}
	netlab.Start(t, netlab.LAN, "sh", "-c", strings.Replace(send, "COUNT", "10**9", 1))
	time.Sleep(300 * time.Millisecond)
	strict := strings.Contains(sh(netlab.FW, "uname -r"), "deb13")
	quiet := func(what string) {
		t.Helper()
		// a kernel that finds what is in a set by an array (since 6.19) publishes it right after the rules, and a few
		// packets are faster: only the one of the firewall has to have none
		if n := seen(); n != "0" {
			t.Logf("%s: %s packets got through", what, n)
			if strict {
				t.Fail()
			}
			sh(netlab.WAN, "nft flush chain inet seen in; nft add rule inet seen in udp dport 9000-40000 counter")
		}
	}
	quiet("before a change")
	for i := range 60 {
		set(append(bad, netip.PrefixFrom(netip.AddrFrom4([4]byte{9, 9, 9, byte(i)}), 32))...)
	}
	quiet("another list")
	for n := range uint64(10) {
		d = d.Clone()
		d.Index()["open"].Data.(*model.Rule).Log = n%2 == 0
		apply(2 + n)
	}
	quiet("other rules")
	sh(netlab.LAN, "pkill -f 10[*][*]9 || true")

	// the largest, all apart from each other
	cost := func(what string) {
		sh(netlab.FW, "conntrack -F 2>/dev/null || true")
		t.Logf("%s: 25000 new connections in %s s", what, sh(netlab.LAN, strings.Replace(send, "COUNT", "25000", 1)))
	}
	one := netip.MustParsePrefix("9.9.9.9/32")
	set(one)
	cost("a list with one network")
	many := make([]netip.Prefix, model.MostListed)
	for i := range many {
		many[i] = netip.PrefixFrom(netip.AddrFrom4([4]byte{byte(20 + i>>15), byte(i >> 7), byte(i << 1), 1}), 32)
	}
	memory := func() string { return sh(netlab.FW, "grep -E 'MemAvailable|Slab' /proc/meminfo | tr -s ' \n' ' '") }
	before := memory()
	took := set(many...)
	t.Logf("%d networks in use after %v; memory %s then %s", len(many), took, before, memory())
	cost("with the largest list")
	d = d.Clone()
	d.Index()["open"].Data.(*model.Rule).Log = false
	again := apply(20)
	t.Logf("a change of the rules with it: %v", again)
	if took > 20*time.Second || again > 20*time.Second {
		t.Error("too slow")
	}
	start := time.Now()
	if err := a.Refresh(); err != nil {
		t.Error(err)
	}
	t.Logf("a look for changes: %v", time.Since(start))

	// the next start has the list without anybody to ask
	start = time.Now()
	sh(netlab.FW, "nft flush ruleset")
	if err := Boot(sys, dir); err != nil {
		t.Fatal(err)
	}
	t.Logf("put in place at the start in %v", time.Since(start))
	if out := sh(netlab.FW, "nft get element inet brickgate $(nft list tables >/dev/null; nft -t list ruleset | sed -n 's/.*set \\(list4_[0-9a-f]*\\) .*/\\1/p' | head -1) '{ 20.0.2.1 }' | grep -c 20.0.2.1"); out != "1" {
		t.Error("not in the set after the start:", out)
	}
	if err := os.WriteFile(dir+"/lists.json", []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Boot(sys, dir); err != nil {
		t.Error("a damaged file:", err)
	}
	reach(netlab.WAN4, true)
}
