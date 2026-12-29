//go:build integration

package agent

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"brickgate/internal/fwlog"
	"brickgate/internal/model"
	"brickgate/internal/netlab"
)

// The firewall log on a real kernel: what a rule logs, what was decided, and a flood.
func TestLabLog(t *testing.T) {
	netlab.New(t)
	a, err := New(Linux{Prefix: netlab.Networkd(t)}, t.TempDir(), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	ns, err := os.Open("/run/netns/" + netlab.FW)
	if err != nil {
		t.Fatal(err)
	}
	defer ns.Close()
	dir := filepath.Join(t.TempDir(), "log")
	a.Log = &fwlog.Writer{Dir: dir, Group: 0, Days: 30, Size: 10 << 20}
	d := networks(t)
	d.Objects = append(d.Objects, model.Object{ID: "r1", Kind: "rule", Data: &model.Rule{Sources: []model.ID{"lan:network"},
		Services: []model.ID{"svc:http"}, Destinations: []model.ID{model.Any}, Action: "allow", Log: true, Enabled: true}},
		model.Object{ID: "r2", Kind: "rule", Data: &model.Rule{Sources: []model.ID{"lan:network"}, Services: []model.ID{"p81"},
			Destinations: []model.ID{model.Any}, Action: "allow", Limit: 1, Enabled: true}})
	if _, err := a.Apply(1, d); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	go func() {
		if err := a.FollowLog(ctx, int(ns.Fd())); err != nil {
			t.Error(err)
		}
	}()
	time.Sleep(500 * time.Millisecond)
	netlab.Listen(t, netlab.WAN, "80")
	before := a.Traffic()
	if !netlab.Reaches(t, netlab.LAN, netlab.WAN4, "80") || !netlab.Reaches(t, netlab.LAN, netlab.WAN6, "80") || netlab.Reaches(t, netlab.WAN, netlab.LAN4, "81") {
		t.Fatal("the rule does not work")
	}
	time.Sleep(time.Second)
	find := func(f fwlog.Filter) []fwlog.Entry {
		p, err := fwlog.Search(dir, f, "", 1000)
		if err != nil {
			t.Fatal(err)
		}
		return p.Entries
	}
	allowed := find(fwlog.Filter{Rule: "r1"})
	if len(allowed) != 2 {
		t.Fatalf("%+v", allowed)
	}
	for _, e := range allowed {
		if e.Action != "allow" || e.Protocol != "TCP" || e.TargetPort != 80 || e.Source == "" || e.Length < 40 {
			t.Errorf("%+v", e)
		}
	}
	if blocked := find(fwlog.Filter{Action: "drop", Port: 81}); len(blocked) == 0 || blocked[0].Rule != "default" || blocked[0].Source != netlab.WAN4 {
		t.Errorf("%+v", blocked)
	}

	// what a limit drops is logged under its rule, which does not log what it allows
	netlab.Listen(t, netlab.WAN, "81")
	if !netlab.Reaches(t, netlab.LAN, netlab.WAN4, "81") || netlab.Reaches(t, netlab.LAN, netlab.WAN4, "81") {
		t.Error("the limit does not work")
	}
	time.Sleep(time.Second)
	if over := find(fwlog.Filter{Rule: "r2"}); len(over) != 1 || over[0].Action != "drop" || over[0].Source != netlab.LAN4 {
		t.Errorf("%+v", over)
	}

	// the counters go on over a new ruleset
	after := a.Traffic()
	if after.Allowed < before.Allowed+8 || after.Blocked <= before.Blocked {
		t.Errorf("%+v, then %+v", before, after)
	}
	d = d.Clone()
	d.Index()["r1"].Data.(*model.Rule).Log = false
	if _, err := a.Apply(2, d); err != nil {
		t.Fatal(err)
	}
	if now := a.Traffic(); now.Allowed < after.Allowed || now.Blocked < after.Blocked {
		t.Errorf("the counters went back: %+v, then %+v", after, now)
	}

	// a flood: the log is limited, says so, and the counters have it all
	start := a.Traffic().Blocked
	sent, out := 0, netlab.Conn(t, netlab.WAN, func() (net.Conn, error) { return net.Dial("udp", netlab.LAN4+":9") })
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); {
		if _, err := out.Write([]byte("x")); err == nil {
			sent++
		}
	}
	time.Sleep(11 * time.Second)
	entries, lost := 0, uint64(0)
	for _, e := range find(fwlog.Filter{Port: 9}) {
		if lost += e.Suppressed; e.Suppressed == 0 {
			entries++
		}
	}
	t.Logf("%d sent, %d counted, %d in the log, %d said to be suppressed", sent, a.Traffic().Blocked-start, entries, lost)
	if lost == 0 || entries == 0 {
		t.Error("the flood is not in the log")
	}
	if a.Log.Problem() != nil {
		t.Error(a.Log.Problem())
	}
}
