package agent

import (
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/dns/dnsmessage"

	"go-astaro/internal/model"
)

// nameServer answers with what the function gives; nil: with silence.
func nameServer(t *testing.T, answer func(dnsmessage.Question) *dnsmessage.Message) uint16 {
	t.Helper()
	c, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	go func() {
		b := make([]byte, 1500)
		for {
			n, from, err := c.ReadFrom(b)
			if err != nil {
				return
			}
			var q dnsmessage.Message
			if q.Unpack(b[:n]) != nil {
				continue
			}
			if m := answer(q.Questions[0]); m != nil {
				m.ID, m.Response, m.Questions = q.ID+1, true, q.Questions
				forged, _ := m.Pack() // of another question: it must be ignored
				_, _ = c.WriteTo(forged, from)
				m.ID = q.ID
				real, _ := m.Pack()
				_, _ = c.WriteTo(real, from)
			}
		}
	}()
	return uint16(c.LocalAddr().(*net.UDPAddr).Port)
}

func TestNames(t *testing.T) {
	var asked atomic.Int32
	var state atomic.Value
	var lost atomic.Bool
	state.Store("first")
	port := nameServer(t, func(q dnsmessage.Question) *dnsmessage.Message {
		asked.Add(1)
		if lost.CompareAndSwap(true, false) {
			return nil
		}
		m := &dnsmessage.Message{}
		if state.Load() == "gone" {
			m.RCode = dnsmessage.RCodeNameError
			return m
		}
		if q.Type != dnsmessage.TypeA {
			return m
		}
		last := byte(9)
		if state.Load() == "second" {
			last = 7
		}
		for _, x := range []byte{last, 8} { // not in order
			m.Answers = append(m.Answers, dnsmessage.Resource{Header: dnsmessage.ResourceHeader{Name: q.Name, Class: q.Class, TTL: 300},
				Body: &dnsmessage.AResource{A: [4]byte{192, 0, 2, x}}})
		}
		return m
	})
	m, dir := &machine{}, t.TempDir()
	a := start(t, m, dir)
	a.names.port = port
	d := document(t, "192.0.2.0/24")
	d.Index()["system"].Data.(*model.System).NameServers = []netip.Addr{netip.MustParseAddr("127.0.0.1")}
	d.Objects = append(d.Objects, model.Object{ID: "cdn", Kind: "dns_group", Name: "CDN", Data: &model.DNSGroup{Hostname: "cdn.example.com"}},
		model.Object{ID: "r1", Kind: "rule", Data: &model.Rule{Sources: []model.ID{model.Any}, Services: []model.ID{"svc:http"}, Destinations: []model.ID{"cdn"}, Action: "allow", Enabled: true}})
	if _, err := a.Apply(1, d); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(m.loaded, "192.0.2.9") {
		t.Fatal("an address before any answer")
	}
	now := time.Now()
	has := func(what string, addresses ...string) {
		t.Helper()
		var got []string
		for _, x := range a.Names()["cdn.example.com"].Addresses {
			got = append(got, x.String())
		}
		if !slices.Equal(got, addresses) {
			t.Errorf("%s: %v", what, got)
		}
		for _, x := range addresses {
			if !strings.Contains(m.loaded, x) && !strings.Contains(m.loaded, "192.0.2.7-192.0.2.8") && !strings.Contains(m.loaded, "192.0.2.8-192.0.2.9") {
				t.Errorf("%s: %s is not in the rules", what, x)
			}
		}
	}
	a.resolve(t.Context(), now)
	has("first", "192.0.2.8", "192.0.2.9")
	n := asked.Load()
	state.Store("second")
	lost.Store(true) // one question gets no answer: it is asked again
	a.resolve(t.Context(), now.Add(4*time.Minute))
	if asked.Load() != n {
		t.Error("asked again before the record expired")
	}
	a.resolve(t.Context(), now.Add(6*time.Minute))
	has("changed", "192.0.2.7", "192.0.2.8")
	if x := a.Names()["cdn.example.com"]; x.Problem != "" || !x.Since.IsZero() {
		t.Errorf("a lost datagram is no problem: %+v", x)
	}
	if st := a.Status(); st.Revision != 1 {
		t.Error("a new revision", st)
	}

	state.Store("gone")
	a.resolve(t.Context(), now.Add(12*time.Minute))
	has("failed", "192.0.2.7", "192.0.2.8")
	if x := a.Names()["cdn.example.com"]; !strings.Contains(x.Problem, "does not exist") || !x.Since.Equal(now.Add(12*time.Minute)) {
		t.Errorf("%+v", x)
	}
	// the answer and the ruleset are there for a restart
	a = start(t, m, dir)
	a.names.port = port
	has("restarted", "192.0.2.7", "192.0.2.8")
	if !strings.Contains(a.good.Ruleset, "192.0.2.7") {
		t.Error("the boot would load the old address")
	}
}
