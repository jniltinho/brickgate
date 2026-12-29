package store

import (
	"fmt"
	"testing"
)

func intrusions(t *testing.T, s *Store) {
	t.Helper()
	const minute = 60_000
	e := IPSEvent{At: 10 * minute, SID: 1000001, Message: "MALWARE 100% <b>x</b>", RuleGroup: "malware", Protocol: "tcp", Source: "198.51.100.7", SourcePort: 40000, Destination: "10.0.0.5", DestinationPort: 80, Outcome: "blocked"}
	add := func(seen uint64, most int, list ...IPSEvent) uint64 {
		t.Helper()
		left, err := s.AddIPSEvents(list, seen, most)
		if err != nil {
			t.Fatal(err)
		}
		if n, err := s.IPSSeen(); n != seen || err != nil {
			t.Fatal(n, err)
		}
		return left
	}
	find := func(q IPSQuery, want int) []IPSEvent {
		t.Helper()
		list, err := s.IPSEvents(q, 1000)
		if err != nil || len(list) != want {
			t.Fatalf("%+v: %d lines, not %d: %v", q, len(list), want, err)
		}
		return list
	}
	find(IPSQuery{}, 0)
	// a flood is one line, also when it comes in two parts and from other ports
	var flood []IPSEvent
	for i := range 3000 {
		x := e
		x.At += int64(i)
		x.SourcePort += uint16(i)
		flood = append(flood, x)
	}
	add(3000, 500, flood[:1000]...)
	add(3001, 500, flood[1000:]...)
	if x := find(IPSQuery{}, 1)[0]; x.Count != 3000 || x.At != 10*minute || x.Last != 10*minute+2999 {
		t.Errorf("%+v", x)
	}
	// what differs stays apart
	warned, later, other, answer := e, e, e, e
	warned.Outcome = "warned"
	later.At += minute
	other.DestinationPort = 443
	answer.SourcePort, answer.DestinationPort = 80, 40000
	add(3002, 500, warned, later, other, answer)
	find(IPSQuery{}, 5)
	find(IPSQuery{Outcome: "warned"}, 1)
	find(IPSQuery{Group: "os"}, 0)
	for text, want := range map[string]int{"1000001": 5, "198.51.100": 5, "10.0.0.5": 5, "0.0.5": 0, "100% <b>": 5, "1%x": 0, "MALWARE_100": 0, "malware": 5, "' OR 1=1 --": 0} {
		find(IPSQuery{Text: text}, want)
	}
	if all := find(IPSQuery{}, 5); all[0].ID < all[1].ID || len(find(IPSQuery{Before: all[1].ID}, 3)) != 3 {
		t.Error("not the newest first")
	}
	var many []IPSEvent
	for i := range 30 {
		x := e
		x.Destination = fmt.Sprintf("2001:db8:aaaa:bbbb:cccc:dddd:eeee:%x", i)
		many = append(many, x)
	}
	if left := add(3003, 20, many...); left != 10 {
		t.Error("left out:", left)
	}
	if err := s.TrimIPSEvents(11 * minute); err != nil {
		t.Fatal(err)
	}
	find(IPSQuery{}, 1)
	if err := s.TrimIPSEvents(12 * minute); err != nil {
		t.Fatal(err)
	}
}
