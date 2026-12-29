package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	"brickgate/internal/agent"
	"brickgate/internal/clock"
	"brickgate/internal/config"
	"brickgate/internal/model"
	"brickgate/internal/store"
)

type usageAgent struct {
	Agent
	st agent.UsageStatus
}

func (a *usageAgent) Usage() (agent.UsageStatus, error) { return a.st, nil }

// fake is an ntopng with the devices eth1 (0) and eth2 (1).
type fake struct {
	hosts [2]map[string]map[string]any
	bytes uint64
	mute  bool
	asked []string
}

func (f *fake) host(inter int, ip string, first int64, app string, sent, rcvd uint64) {
	f.hosts[inter][ip] = map[string]any{"ip": ip, "name": ip, "localhost": strings.HasPrefix(ip, "10."), "seen.first": first, "bytes.sent": sent, "bytes.rcvd": rcvd,
		"ndpi": map[string]any{app: map[string]any{"bytes.sent": sent, "bytes.rcvd": rcvd}}}
}

func (f *fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/lua/rest/v2/get/"), ".lua")
	f.asked = append(f.asked, path)
	i := 0
	if r.FormValue("ifid") == "1" {
		i = 1
	}
	var rsp any = []any{}
	switch path {
	case "ntopng/interfaces":
		rsp = []any{map[string]any{"ifid": 0, "ifname": "eth1"}, map[string]any{"ifid": 1, "ifname": "eth2"}}
	case "interface/data":
		rsp = map[string]any{"bytes": f.bytes, "num_hosts": 3, "num_flows": 4, "drops": 0}
	case "interface/l7/stats":
		rsp = []any{map[string]any{"label": "TLS", "value": f.bytes}, map[string]any{"label": "DNS", "value": 7}}
	case "host/custom_data":
		list := []any{}
		for _, h := range f.hosts[i] {
			list = append(list, h)
		}
		rsp = list
	}
	if f.mute {
		rsp = "?"
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"rc": 0, "rc_str": "OK", "rsp": rsp})
}

type usageBench struct {
	*testing.T
	s   *Service
	f   *fake
	a   *usageAgent
	now time.Time
}

func newUsageBench(t *testing.T) *usageBench {
	st, err := store.Open(config.Config{DBDriver: "sqlite", DataDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	b := &usageBench{T: t, f: &fake{hosts: [2]map[string]map[string]any{{}, {}}}, a: &usageAgent{st: agent.UsageStatus{State: agent.UsageActive, Token: "one"}}}
	web := httptest.NewServer(b.f)
	t.Cleanup(web.Close)
	zone, _ := clock.Zone("")
	b.now = time.Date(2026, 12, 28, 10, 10, 0, 0, zone)
	b.start(st, web.Listener.Addr().String())
	if _, err := b.s.Change("setup", "", func(d *model.Document) error {
		x := d.Index()
		x["console"].Data.(*model.Console).Networks, x["console"].Data.(*model.Console).AllowAny = []model.ID{model.Any}, true
		for i, name := range []string{"Internal", "Guests"} {
			if err := d.Put(model.Object{ID: model.ID(strings.ToLower(name)), Kind: "interface", Name: name, Data: &model.Interface{Enabled: true, Device: fmt.Sprint("eth", i+1),
				IPv4: model.Addressing{Mode: model.ModeStatic, Address: netip.MustParsePrefix(fmt.Sprintf("10.%d.0.1/24", i))}}}); err != nil {
				return err
			}
		}
		if err := d.Put(model.Object{ID: "pc", Kind: "host", Name: "PC of Ana", Data: &model.Host{IPv4: netip.MustParseAddr("10.0.0.10")}}); err != nil {
			return err
		}
		u := d.Index()["usage"].Data.(*model.Usage)
		u.Enabled, u.Interfaces = true, []model.ID{"internal", "guests"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return b
}

// start is another console process on the same database.
func (b *usageBench) start(st *store.Store, address string) {
	b.s = New(st, time.Hour)
	b.s.UsageAddress = address
	b.s.Now = func() time.Time { return b.now }
	b.s.Machine.DataDir = b.TempDir()
}

func (b *usageBench) after(d time.Duration) {
	b.Helper()
	b.s.Agent = b.a // none while the configuration of the test is saved
	b.now = b.now.Add(d)
	if err := b.s.usageStep(b.Context(), b.now); err != nil {
		b.Fatal(err)
	}
}

func (b *usageBench) total(inter model.ID, host string) (sent, received uint64) {
	b.Helper()
	a, _ := netip.ParseAddr(host)
	h, err := b.s.UsageHistory(inter, "2026-12-28", "2026-12-28", a, "")
	if err != nil {
		b.Fatal(err)
	}
	points := uint64(0)
	for _, x := range h.Hosts {
		sent, received = sent+x.Sent, received+x.Received
	}
	for _, x := range h.Points {
		points += x.Sent
	}
	if points != sent || len(h.Points) < 23 {
		b.Errorf("the chart has %d of %d in %d hours", points, sent, len(h.Points))
	}
	return
}

func TestUsageHistory(t *testing.T) {
	b := newUsageBench(t)
	want := func(what string, sent uint64) {
		t.Helper()
		if got, _ := b.total("internal", ""); got != sent {
			t.Errorf("%s: %d, want %d", what, got, sent)
		}
	}
	b.f.host(0, "10.0.0.10", 1, "TLS", 5000, 1)
	b.f.host(0, "203.0.113.7", 1, "TLS", 9999, 1)
	b.after(0)
	b.after(time.Minute)
	want("what was before the console started", 0)
	b.f.host(0, "10.0.0.10", 1, "TLS", 5300, 1)
	b.f.host(0, "10.0.0.11", 2, "DNS", 40, 1)
	b.f.host(1, "10.1.0.5", 2, "DNS", 7, 1)
	b.f.host(0, "203.0.113.7", 1, "TLS", 99999, 1) // of the Internet
	b.after(time.Minute)
	want("growth and a new host", 340)
	if got, _ := b.total("guests", ""); got != 7 {
		t.Error("a flow between two interfaces counts in each one, never together:", got)
	}
	b.after(10 * time.Second)
	want("nothing new", 340)

	// the console starts again: what it wrote is there, the rest is lost and nothing counts twice
	b.after(5 * time.Minute)
	b.start(b.s.Store, b.s.UsageAddress)
	b.f.host(0, "10.0.0.10", 1, "TLS", 6000, 1)
	b.after(time.Second)
	want("after a restart of the console", 340)
	b.f.host(0, "10.0.0.10", 1, "TLS", 6010, 1)
	b.after(time.Minute)
	want("and on from there", 350)

	delete(b.f.hosts[0], "10.0.0.11")
	b.after(time.Minute)
	b.f.host(0, "10.0.0.11", 900, "DNS", 60, 1)
	b.after(time.Minute)
	want("a host that was forgotten and came back", 410)
	b.f.host(0, "10.0.0.11", 950, "DNS", 61, 1)
	b.after(time.Minute)
	want("the same between two readings", 471)

	// ntopng starts again: seen stopped, or not seen
	b.a.st.State = agent.UsageFailed
	b.after(time.Minute)
	b.a.st.State = agent.UsageActive // it had only been slow
	b.after(time.Minute)
	want("the same ntopng", 471)
	b.a.st.Token = "two"
	b.f.hosts[0] = map[string]map[string]any{}
	b.f.host(0, "10.0.0.10", 1, "TLS", 29, 1)
	b.after(time.Minute)
	want("another ntopng", 500)

	h, err := b.s.UsageHistory("internal", "2026-12-28", "2026-12-28", netip.Addr{}, "DNS")
	if err != nil || h.Hosts[0].Sent != 161 || len(h.Hosts) != 1 || len(h.Applications) != 1 || h.Step != "hour" {
		t.Errorf("%+v %v", h, err)
	}
	if err := b.s.ForgetUsage(netip.MustParseAddr("10.0.0.11")); err != nil {
		t.Fatal(err)
	}
	want("without the deleted host", 339)
	b.after(time.Hour)
	want("it does not come back with the writing", 339)
	if h, err := b.s.UsageHistory("internal", "2026-12-20", "2026-12-28", netip.Addr{}, ""); err != nil || h.Step != "day" || len(h.Points) != 9 || h.Points[8].Sent != 339 || h.Hosts[0].Name != "PC of Ana" {
		t.Errorf("%+v %v", h, err)
	}
	for _, days := range [][2]string{{"2026-12-28", "2026-12-27"}, {"2026-11-01", "2026-12-28"}, {"", ""}, {"x", "2026-12-28"}} {
		if _, err := b.s.UsageHistory("internal", days[0], days[1], netip.Addr{}, ""); !errors.Is(err, ErrUsagePeriod) {
			t.Error(days, err)
		}
	}
	b.now = b.now.AddDate(0, 0, 31)
	b.a.st = agent.UsageStatus{State: agent.UsageOff} // retention also while it is off
	b.after(0)
	want("after the retention", 0)
}

func TestUsageLargest(t *testing.T) {
	b := newUsageBench(t)
	b.after(0)
	b.after(time.Minute)
	for i := range 250 {
		b.f.host(0, fmt.Sprintf("10.0.1.%d", i), 5, "TLS", uint64(1000+i), 1)
	}
	apps := b.f.hosts[0]["10.0.1.249"]["ndpi"].(map[string]any)
	for i := range 25 {
		apps[fmt.Sprint("App", i)] = map[string]any{"bytes.sent": 10 + i, "bytes.rcvd": 0}
	}
	full := true
	diskOf = func(string) (uint64, uint64) {
		if full {
			return 95, 100
		}
		return 50, 100
	}
	defer func() { diskOf = disk }()
	b.after(6 * time.Minute)
	b.after(6 * time.Minute)
	rows := 0
	count := func() int {
		rows = 0
		_ = b.s.Store.EachUsage(0, 1<<60, "", "", func(store.Usage) { rows++ })
		return rows
	}
	if st, _ := b.s.Usage(); count() != 0 || !st.DiskFull {
		t.Error("written with a full disk:", rows, st)
	}
	full = false
	b.after(6 * time.Minute)
	if count() != 201 {
		t.Error(rows)
	}
	h, err := b.s.UsageHistory("internal", "2026-12-28", "2026-12-28", netip.Addr{}, "")
	sum := uint64(0)
	for _, x := range h.Hosts {
		sum += x.Sent
	}
	if last := h.Hosts[len(h.Hosts)-1]; err != nil || sum != 250*1000+249*250/2 || last.Address != "" || last.Sent != 50*1000+49*50/2 {
		t.Errorf("%d %+v %v", sum, last, err)
	}
	one, _ := b.s.UsageHistory("internal", "2026-12-28", "2026-12-28", netip.MustParseAddr("10.0.1.249"), "")
	if n := len(one.Applications); n != 21 || one.Applications[20].Name != "" || one.Applications[20].Sent != 10+11+12+13+14+15 {
		t.Errorf("%d %+v", n, one.Applications)
	}
}

func TestUsageNow(t *testing.T) {
	b := newUsageBench(t)
	b.f.bytes = 1000
	b.after(0)
	b.f.asked = nil
	b.after(5 * time.Second)
	if len(b.f.asked) != 0 {
		t.Error("nobody looks:", b.f.asked)
	}
	now := func() UsageNow {
		t.Helper()
		n, err := b.s.UsageNow("internal")
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	now()
	b.after(time.Second)
	if n := now(); n.At == 0 || n.Rate != 0 || n.Flows != 4 {
		t.Errorf("one reading gives no rate: %+v", n)
	}
	b.f.bytes = 6000
	b.after(5 * time.Second)
	if n := now(); n.Rate != 8000 || len(n.Applications) != 1 || n.Applications[0] != (UsageRate{"TLS", 8000}) {
		t.Errorf("%+v", n)
	}
	b.f.bytes = 500 // it began again
	b.after(5 * time.Second)
	if n := now(); n.Rate != 800 {
		t.Errorf("%+v", n)
	}
	if _, err := b.s.UsageNow("elsewhere"); !errors.Is(err, store.ErrNotFound) {
		t.Error(err)
	}
	b.f.mute = true
	b.now = b.now.Add(5 * time.Second)
	if err := b.s.usageStep(t.Context(), b.now); err == nil {
		t.Error("an answer that is not understood")
	}
	if st, _ := b.s.Usage(); st.State != agent.UsageFailed || !strings.Contains(st.Problem, "not understood") || now().At != 0 {
		t.Errorf("no old number is shown: %+v", st)
	}
	b.a.st = agent.UsageStatus{State: agent.UsageMissing}
	b.after(5 * time.Second)
	if _, err := b.s.UsageNow("internal"); !errors.Is(err, ErrUsage) {
		t.Error(err)
	}
	l := Load{}
	b.s.measureUsage(&l, func(page, f string, a ...any) *Warning {
		l.Warnings = append(l.Warnings, Warning{Message: fmt.Sprintf(f, a...), Page: page})
		return &l.Warnings[len(l.Warnings)-1]
	})
	if l.Features[0].State != "failed" || !strings.Contains(l.Warnings[0].Message, "not installed") {
		t.Errorf("%+v", l)
	}
}

func TestStartOfHour(t *testing.T) {
	zone, err := clock.Zone("Asia/Kolkata")
	if err != nil {
		t.Skip(err)
	}
	at := time.Date(2026, 3, 1, 10, 20, 5, 9, time.UTC) // 15:50 there
	if got := startOfHour(at, zone); !got.Equal(time.Date(2026, 3, 1, 9, 30, 0, 0, time.UTC)) {
		t.Error(got)
	}
}
