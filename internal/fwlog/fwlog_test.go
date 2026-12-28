package fwlog

import (
	"encoding/hex"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	packet := func(s string) []byte {
		b, err := hex.DecodeString(s)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	v4 := "4500003c000040004006" + "0000" + "0a000002" + "c6336407" + "c35001bb"
	if e := Parse("drop rule r1\x00", packet(v4)); e != (Entry{Action: "drop", Rule: "r1", Protocol: "TCP", Source: "10.0.0.2", SourcePort: 50000, Target: "198.51.100.7", TargetPort: 443, Length: 60}) {
		t.Errorf("%+v", e)
	}
	fragment := "4500003c000000104011" + "0000" + "0a000002" + "c6336407" + "c35001bb"
	if e := Parse("drop default", packet(fragment)); e.Rule != "default" || e.Protocol != "UDP" || e.SourcePort != 0 {
		t.Errorf("a later fragment has no ports: %+v", e)
	}
	a6, b6 := "20010db8000000000000000000000001", "20010db8000000000000000000000002"
	extended := "60000000001000" + "40" + a6 + b6 + "1100000000000000" + "00350036"
	if e := Parse("allow rule x", packet(extended)); e.Protocol != "UDP" || e.SourcePort != 53 || e.TargetPort != 54 || e.Source != "2001:db8::1" || e.Length != 56 {
		t.Errorf("%+v", e)
	}
	whole := packet(extended)
	for n := range whole { // whatever is cut must not panic
		Parse("drop default", whole[:n])
		Parse("", whole[n:])
	}
}

func TestLog(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "log")
	day := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	w := &Writer{Dir: dir, Group: -1, Days: 30, Size: 200_000}
	if p, err := Follow(dir, ""); err != nil || p.Next != "" {
		t.Fatal(p, err)
	}
	add := func(at time.Time, n int, action string) {
		w.Add(Entry{At: at.UnixMilli(), Action: action, Rule: "r1", Source: "10.0.0.2", SourcePort: uint16(n), Target: "192.0.2.1", TargetPort: 443})
	}
	add(day, 1, "drop")
	from, err := Follow(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	for i := 2; i <= 900; i++ {
		add(day.Add(time.Duration(i)*time.Minute*2), i, map[bool]string{true: "drop", false: "allow"}[i%2 == 0])
	}
	w.Add(Entry{At: day.Add(31 * time.Hour).UnixMilli(), Suppressed: 7})
	if w.Problem() != nil {
		t.Fatal(w.Problem())
	}
	if len(files(dir)) < 3 {
		t.Fatal("neither the day nor the size began another file")
	}

	// live: everything after the place, in order, once
	last := 1
	for {
		p, err := Follow(dir, from.Next)
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Entries) == 0 {
			break
		}
		for _, e := range p.Entries {
			if e.Suppressed == 0 && int(e.SourcePort) != last+1 {
				t.Fatalf("%d after %d", e.SourcePort, last)
			}
			last++
		}
		from = p
	}
	if last != 901 {
		t.Fatalf("live gave up to %d", last)
	}

	// search, in pages, the newest first
	count := func(f Filter) (n int) {
		before, at := "", int64(1<<62)
		for {
			p, err := Search(dir, f, before, 70)
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range p.Entries {
				if e.At > at {
					t.Fatal("not in order")
				}
				if at = e.At; e.Suppressed == 0 {
					n++
				}
			}
			if before = p.Next; before == "" {
				return
			}
		}
	}
	for want, f := range map[int]Filter{
		900: {},
		451: {Action: "drop"},
		0:   {Rule: "other"},
		899: {Address: netip.MustParsePrefix("10.0.0.0/24"), From: day.Add(time.Minute).UnixMilli()},
		1:   {Port: 77},
		10:  {From: day.Add(20 * time.Minute).UnixMilli(), To: day.Add(38 * time.Minute).UnixMilli()},
		449: {Words: []string{"192.0.2", "-drop"}},
	} {
		if got := count(f); got != want {
			t.Errorf("%+v: %d, not %d", f, got, want)
		}
	}
	for _, bad := range []string{"../../etc/passwd:0", "firewall-1.log:-1", "x", "firewall-/../x.log:1"} {
		if _, err := Search(dir, Filter{}, bad, 1); err != ErrPlace {
			t.Errorf("%s: %v", bad, err)
		}
	}

	// limits: the oldest go first, by size and by age
	first := files(dir)[0]
	for i := range 4000 {
		add(day.Add(48*time.Hour+time.Duration(i)*time.Second), i, "drop")
	}
	total := int64(0)
	for _, f := range files(dir) {
		st, _ := os.Stat(f)
		total += st.Size()
	}
	if _, err := os.Stat(first); err == nil || total > w.Size {
		t.Errorf("the log has %d bytes", total)
	}
	add(day.AddDate(0, 3, 0), 1, "drop")
	if n := len(files(dir)); n != 1 {
		t.Errorf("%d files after three months", n)
	}

	// a full or missing disk is told
	w.Dir = "/proc/nothing"
	add(day.AddDate(0, 4, 0), 1, "drop")
	if w.Problem() == nil {
		t.Error("the problem was not told")
	}
}
