package store

import (
	"fmt"
	"testing"
)

func usage(t *testing.T, s *Store) {
	t.Helper()
	const hour = 3600 * 1000
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	count := func(from, to int64, inter, host string) (n int, sent uint64) {
		t.Helper()
		must(s.EachUsage(from, to, inter, host, func(x Usage) {
			n, sent = n+1, sent+x.Sent
			if x.Applications["TLS"] != [2]uint64{x.Sent, x.Received} {
				t.Errorf("%+v", x)
			}
		}))
		return
	}
	row := func(at int64, inter, host string, sent uint64) Usage {
		return Usage{Hour: at * hour, Interface: inter, Host: host, Sent: sent, Received: 1, Applications: map[string][2]uint64{"TLS": {sent, 1}}}
	}
	for at := range int64(60) {
		must(s.SetUsage(at*hour, []Usage{row(at, "in", "10.0.0.1", 10), row(at, "in", "", 5), row(at, "dmz", "10.0.0.1", 1)}))
	}
	must(s.SetUsage(3*hour, []Usage{row(3, "in", "10.0.0.1", 20)})) // instead of what it had
	if n, sent := count(0, 60*hour, "in", ""); n != 119 || sent != 59*15+20 {
		t.Error(n, sent)
	}
	if n, _ := count(3*hour, 5*hour, "in", "10.0.0.1"); n != 2 {
		t.Error(n)
	}
	must(s.ForgetUsage("10.0.0.1"))
	if n, sent := count(0, 60*hour, "", ""); n != 59 || sent != 59*5 {
		t.Error("only the sums of the others stay:", n, sent)
	}
	must(s.TrimUsage(58 * hour))
	if n, _ := count(0, 60*hour, "", ""); n != 2 {
		t.Error(n)
	}
	// as large as an hour gets
	var all []Usage
	for i := range 1608 {
		all = append(all, row(100, fmt.Sprint("i", i%8), fmt.Sprintf("2001:db8::%x", i), 1))
	}
	must(s.SetUsage(100*hour, all))
	if n, _ := count(100*hour, 101*hour, "i3", ""); n != 201 {
		t.Error(n)
	}
	must(s.TrimUsage(101 * hour))
}
