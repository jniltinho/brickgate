package service

import (
	"testing"
	"time"

	"brickgate/internal/agent"
	"brickgate/internal/model"
	"brickgate/internal/store"
)

func TestIPSBlocksByItself(t *testing.T) {
	b := newUsageBench(t)
	s, active := b.s, agent.IPSStatus{State: agent.IPSActive}
	edit := func(change func(*model.IPS)) {
		t.Helper()
		if _, err := s.Change("ana", "", func(d *model.Document) error {
			x := d.Index()["ips"].Data.(*model.IPS)
			x.Enabled, x.Networks = true, []model.ID{"pc"}
			change(x)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	hours := func(n int, st agent.IPSStatus) {
		t.Helper()
		for range n {
			b.now = b.now.Add(time.Hour)
			x, err := s.ipsSettings()
			if err == nil {
				err = s.quietIPS(x, st)
			}
			if err != nil {
				t.Fatal(err)
			}
		}
	}
	number := uint64(0)
	alarm := func(group string) {
		t.Helper()
		number++
		if _, err := s.Store.AddIPSEvents([]store.IPSEvent{{At: b.now.UnixMilli(), SID: uint32(number), RuleGroup: group, Outcome: "warned"}}, number, 10); err != nil {
			t.Fatal(err)
		}
	}
	want := func(what string, blocks ...string) {
		t.Helper()
		x, err := s.ipsSettings()
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, a := range x.Groups {
			if a == model.IPSBlock {
				n++
			}
		}
		for _, g := range blocks {
			if x.Groups[g] != model.IPSBlock {
				t.Errorf("%s: %s does not block", what, g)
			}
		}
		if n != len(blocks) {
			t.Errorf("%s: %v", what, x.Groups)
		}
	}
	const week = 7 * 24

	edit(func(x *model.IPS) { x.Groups["clients"] = model.IPSOff })
	hours(2*week, active)
	want("nobody asked for it")

	edit(func(x *model.IPS) { x.BlockAfter, x.Networks = 7, []model.ID{"internal:network"} }) // other networks: from the beginning
	hours(week-1, active)
	want("not a week yet")
	alarm("servers")
	hours(1, agent.IPSStatus{State: agent.IPSFailed}) // does not count
	want("not inspected")
	hours(4, active)
	want("a week, one group had an alarm and one is off", "os", "protocols", "malware")
	_, r, err := s.Store.Current()
	if err != nil || r.Author != "system" {
		t.Error(r.Author, err)
	}
	quiet, err := s.Store.IPSQuiet()
	if err != nil || quiet["os"].Blocked == 0 || quiet["servers"].Blocked != 0 {
		t.Errorf("%+v %v", quiet, err)
	}

	alarm("os")
	hours(1, active)
	want("an alarm does not open the way again", "os", "protocols", "malware")

	edit(func(x *model.IPS) { x.Groups["os"] = model.IPSWarn })
	alarm("servers")
	hours(week-1, active)
	want("the administrator sets one back: it counts from the beginning", "protocols", "malware")
	lost := active
	lost.Lost = 5
	hours(1, lost)
	want("events were lost, and one may be of any group", "protocols", "malware")
	hours(week+1, lost)
	want("another week", "os", "servers", "protocols", "malware")
}
