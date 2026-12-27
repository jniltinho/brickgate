//go:build integration

package agent

import (
	"io"
	"net"
	"net/netip"
	"testing"
	"time"

	"go-astaro/internal/model"
	"go-astaro/internal/netlab"
)

// The agent on a real kernel: what an undone change let in ends with it, and nothing else does.
func TestLabAgent(t *testing.T) {
	netlab.New(t)
	sys := Linux{Prefix: []string{"ip", "netns", "exec", netlab.FW}}
	dir := t.TempDir()
	a, err := New(sys, dir, 1500*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	static := func(a string) model.Addressing {
		return model.Addressing{Mode: model.ModeStatic, Address: netip.MustParsePrefix(a)}
	}
	base := document(t, "10.0.0.0/24")
	base.Objects = append(base.Objects,
		model.Object{ID: "lan", Kind: "interface", Name: "LAN", Data: &model.Interface{Device: "lan0", Enabled: true, IPv4: static("10.0.0.1/24"), IPv6: static("fd00:1::1/64")}},
		model.Object{ID: "wan", Kind: "interface", Name: "WAN", Data: &model.Interface{Device: "wan0", Enabled: true, IPv4: static("203.0.113.1/24"), IPv6: static("2001:db8:1::1/64")}},
		model.Object{ID: "p81", Kind: "service", Name: "81", Data: &model.Service{Protocol: "tcp", Destination: model.Ports{From: 81, To: 81}}})
	allow := func(d *model.Document, id, service model.ID) *model.Document {
		d = d.Clone()
		d.Objects = append(d.Objects, model.Object{ID: id, Kind: "rule", Data: &model.Rule{
			Sources: []model.ID{"lan:network"}, Services: []model.ID{service}, Destinations: []model.ID{model.Any}, Action: "allow", Enabled: true}})
		return d
	}
	apply := func(revision uint64, d *model.Document, waiting bool) {
		t.Helper()
		if st, err := a.Apply(revision, d); err != nil || st.Waiting != waiting {
			t.Fatalf("revision %d: %+v, %v", revision, st, err)
		}
	}
	// open makes a connection that stays, and returns whether it still carries data
	open := func(server net.Listener, addr string) func() bool {
		t.Helper()
		near := netlab.Conn(t, netlab.LAN, func() (net.Conn, error) { return net.DialTimeout("tcp", addr, 2*time.Second) })
		far, err := server.Accept()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { far.Close() })
		return func() bool {
			_ = far.SetReadDeadline(time.Now().Add(400 * time.Millisecond))
			_, _ = near.Write([]byte("x"))
			_, err := io.ReadFull(far, make([]byte, 1))
			return err == nil
		}
	}
	web, other := netlab.Listener(t, netlab.WAN, ":80"), netlab.Listener(t, netlab.WAN, ":81")

	first := allow(base, "r1", "svc:http")
	apply(1, first, false)
	old := open(web, netlab.WAN4+":80")

	// a risky change that also opens another port
	risky := allow(first, "r2", "p81")
	risky.Index()["admins"].Data.(*model.Network).IPv4 = netip.MustParsePrefix("10.0.0.0/25")
	for _, addr := range []string{netlab.WAN4, netlab.WAN6} {
		apply(2, risky, true)
		new := open(other, net.JoinHostPort(addr, "81"))
		if !new() || !old() {
			t.Fatal("both connections work while the change waits")
		}
		time.Sleep(1700 * time.Millisecond)
		if st := a.Status(); st.Revision != 1 || st.Waiting {
			t.Fatalf("not confirmed: %+v", st)
		}
		if new() {
			t.Error("a connection outlived the change that let it in")
		}
		if !old() {
			t.Error("an older connection ended with the undone change")
		}
	}
	if netlab.Reaches(t, netlab.LAN, netlab.WAN4, "81") {
		t.Error("the undone rule still opens its port")
	}

	apply(3, risky, true)
	if _, err := a.Confirm(3); err != nil {
		t.Fatal(err)
	}
	kept := open(other, netlab.WAN4+":81")
	time.Sleep(1700 * time.Millisecond)
	if st := a.Status(); st.Revision != 3 || !kept() {
		t.Errorf("confirmed: %+v", st)
	}

	// the ruleset does not need the agent, and a new agent finds it
	b, err := New(sys, dir, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if st := b.Status(); st.Revision != 3 || !kept() || !old() {
		t.Errorf("after a restart: %+v", st)
	}
}
