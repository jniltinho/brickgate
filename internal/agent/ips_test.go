package agent

import (
	"errors"
	"fmt"
	"maps"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"brickgate/internal/ips"
	"brickgate/internal/model"
	"brickgate/internal/render"
)

// engine is one of the double.
type engine struct {
	EngineState
	files  map[string]string
	hung   bool
	busy   bool // works, and has no time for the test packets
	weak   bool // blocks nothing
	queues int
	ready  time.Time
	batch  ips.Batch
}

// guarded is a machine with brickgate-snort.
type guarded struct {
	machine
	version string
	updated bool // dpkg is in the middle of it
	engines map[int]*engine
	table   string
	arrived func(int, bool, uint16)
	done    int // packets
	spoil   func(*engine)
	starts  int
	changes bool // somebody loads a table each second
	loads   uint32
}

func (m *guarded) EngineVersion() (string, error) {
	if m.updated {
		return "", errBroken
	}
	return m.version, nil
}
func (m *guarded) Engine(first int) EngineState {
	e := m.engines[first]
	if e == nil {
		return EngineState{}
	}
	if e.Starting && !time.Now().Before(e.ready) {
		e.Starting, e.Active = false, true
	}
	return e.EngineState
}
func (m *guarded) StartEngine(first int, files map[string]string) error {
	if err := m.step("start"); err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	if err := os.WriteFile(filepath.Join(dir, ips.PlanFile), []byte(files[ips.PlanFile]), 0o600); err != nil {
		return err
	}
	p, err := ips.ReadPlan(dir)
	if err != nil {
		return err
	}
	m.starts++
	e := &engine{EngineState: EngineState{Plan: p, Starting: true}, files: files, queues: p.Count, ready: time.Now().Add(1500 * time.Millisecond)}
	m.engines[first] = e
	if m.spoil != nil {
		m.spoil(e)
	}
	return nil
}
func (m *guarded) StopEngine(first int) error { delete(m.engines, first); return nil }
func (m *guarded) EngineEvents(first int) (b ips.Batch, _ error) {
	if e := m.engines[first]; e != nil {
		b, e.batch = e.batch, ips.Batch{}
	}
	return b, nil
}
func (m *guarded) Queues() (map[int]Queue, error) {
	out := map[int]Queue{}
	for first := range m.engines {
		e := m.engines[first]
		for i := range e.queues {
			if m.Engine(first).Active {
				q := Queue{Last: uint32(m.done), Refused: 3}
				if e.hung {
					q = Queue{Last: uint32(m.done), Waiting: uint32(m.done)}
					if m.changes {
						q.Waiting = 0
					}
				}
				m.done += 7
				out[first+i] = q
			}
		}
	}
	return out, nil
}
func (m *guarded) Generation() (uint32, error) {
	if m.changes {
		m.loads = uint32(time.Now().Unix())
	}
	return m.loads, nil
}
func (m *guarded) Inspect(text string) error {
	if i := strings.Index(text, "add table inet brickgate_ips_probes"); i >= 0 {
		text = text[:i]
	}
	m.table = text
	return m.step("inspect")
}
func (m *guarded) Probes(arrived func(int, bool, uint16)) (Probes, error) {
	m.arrived = arrived
	return m, nil
}
func (m *guarded) Close() error { return nil }
func (m *guarded) Send(queue int, bad bool, number uint16) error {
	e := m.engines[queue/4*4]
	if e == nil || !m.Engine(queue/4*4).Active || e.hung || e.busy || bad && !e.weak {
		return nil
	}
	m.arrived(queue, bad, number)
	return nil
}

func rulesOf(n int, word string) IPSFile {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "alert tcp $EXTERNAL_NET any -> $HOME_NET 80 ( msg:\"SERVER-WEBAPP %s\"; content:\"x%d\"; metadata:policy balanced-ips drop; classtype:attempted-admin; sid:%d; rev:1; )\n", word, i, i+1)
	}
	return IPSFile{Source: "community", Fetched: time.Now(), Text: b.String()}
}

func guard(t *testing.T) (*guarded, *inspection, *model.Document, func(seconds int)) {
	m := &guarded{version: "3.1", engines: map[int]*engine{}}
	x := newInspection(m, t.TempDir())
	d := document(t, "192.0.2.0/24")
	s := d.Index()["ips"].Data.(*model.IPS)
	s.Enabled, s.Networks = true, []model.ID{"admins"}
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	if err := x.setRules(rulesOf(10, "one")); err != nil {
		t.Fatal(err)
	}
	x.follows(d)
	return m, x, d, func(seconds int) {
		for range seconds {
			x.step()
			time.Sleep(time.Second)
		}
	}
}

func (x *inspection) follows(d *model.Document) { // without the loop: the test makes each step
	x.mu.Lock()
	x.stop = func() {}
	x.mu.Unlock()
	x.use(d, render.Facts{})
}

func (m *guarded) verdict() string {
	for _, v := range []string{"queue flags bypass to 0", "queue flags bypass to 4", "queue to 0", "queue to 4", "drop"} {
		if strings.Contains(m.table, v) {
			return v
		}
	}
	return ""
}

func TestIPSStates(t *testing.T) {
	for failure, want := range map[string]struct{ starting, ready, given string }{
		model.IPSPass: {"", "queue flags bypass to 0", ""},
		model.IPSStop: {"drop", "queue to 0", "drop"},
	} {
		synctest.Test(t, func(t *testing.T) {
			m, x, d, pass := guard(t)
			d = d.Clone()
			d.Index()["ips"].Data.(*model.IPS).Failure = failure
			x.follows(d)
			is := func(what, state, verdict string) {
				t.Helper()
				if st := x.status(0); st.State != state || m.verdict() != verdict || st.Stopped != (verdict == "drop") {
					t.Errorf("%s, %s: %+v, %q; want %s, %q", failure, what, st, m.verdict(), state, verdict)
				}
			}
			pass(1)
			is("starting", IPSStarting, want.starting)
			pass(6)
			is("ready", IPSActive, want.ready)
			m.updated = true
			pass(15)
			m.updated = false
			is("the package is being updated", IPSActive, want.ready)
			m.engines[0].busy = true
			pass(20)
			is("busy", IPSActive, want.ready)
			m.engines[0].busy = false

			m.engines[0].queues = 0
			pass(1)
			is("ended", IPSFailed, want.starting)
			pass(6)
			is("ended, and back", IPSActive, want.ready)

			m.engines[0].hung = true
			starts, start := m.starts, time.Now()
			for m.starts == starts && time.Since(start) < time.Minute {
				pass(1)
			}
			if took := time.Since(start); took > 10*time.Second || took < ipsHung {
				t.Errorf("ended after %v", took)
			}
			is("hung", IPSFailed, want.starting)
			pass(7)
			is("hung, and back", IPSActive, want.ready)

			x.retry()
			m.changes, m.engines[0].hung = true, true
			starts, start = m.starts, time.Now()
			for m.starts == starts && time.Since(start) < time.Minute {
				pass(1)
			}
			if took := time.Since(start); took > 10*time.Second {
				t.Errorf("with a change of the filter each second: ended after %v", took)
			}
			pass(7)
			m.changes = false
			for range 2 {
				m.engines[0].queues = 0
				pass(8)
			}
			starts = m.starts
			pass(60)
			is("three times", IPSGivenUp, want.given)
			if m.starts != starts || len(m.engines) != 0 {
				t.Error("started a fourth time")
			}
			m.version = "3.1.1"
			pass(17)
			is("another version", IPSActive, want.ready)
			for range 3 {
				m.engines[0].queues = 0
				pass(8)
			}
			is("three times more", IPSGivenUp, want.given)
			x.retry()
			pass(7)
			is("again", IPSActive, want.ready)

			// the agent ends: the engine goes on, and is found
			old := m.engines[0]
			x.close()
			x = newInspection(m, filepath.Dir(x.dir))
			x.follows(d)
			pass = func(seconds int) {
				for range seconds {
					x.step()
					time.Sleep(time.Second)
				}
			}
			pass(1)
			if m.engines[0] != old {
				t.Error("the engine did not go on")
			}
			is("the agent is back", IPSActive, want.ready)

			m.version = ""
			pass(11)
			is("removed", IPSMissing, "")
			if len(m.engines) != 0 {
				t.Error("it still runs")
			}
			m.version = "3.2"
			pass(8)
			is("installed", IPSActive, want.ready)
			off := d.Clone()
			off.Index()["ips"].Data.(*model.IPS).Enabled = false
			x.use(off, render.Facts{})
			is("off", IPSOff, "")
			if len(m.engines) != 0 {
				t.Error("off, and it still runs")
			}
		})
	}
}

// Each step of a change of engines fails, and the one of before goes on with all its files.
func TestIPSChange(t *testing.T) {
	for what, spoil := range map[string]func(*engine){
		"its files are refused":  func(e *engine) { e.Starting, e.Problem = false, "Snort read 9 of 10 rules" },
		"it has not every queue": func(e *engine) { e.queues = 0 },
		"it answers nothing":     func(e *engine) { e.hung = true },
		"it blocks nothing":      func(e *engine) { e.weak = true },
	} {
		synctest.Test(t, func(t *testing.T) {
			m, x, d, pass := guard(t)
			pass(7)
			old, files := m.engines[0], maps.Clone(m.engines[0].files)
			m.spoil = spoil
			if err := x.setRules(rulesOf(12, "two")); err != nil {
				t.Fatal(err)
			}
			pass(150)
			st := x.status(0)
			if m.engines[0] != old || len(m.engines) != 1 || st.State != IPSActive || !strings.Contains(st.Problem, "the new rules are not used") || st.Rules.Total != 10 || m.verdict() != "queue flags bypass to 0" {
				t.Errorf("%s: %+v, %q", what, st, m.verdict())
			}
			if starts := m.starts; starts != 2 {
				t.Errorf("%s: %d starts", what, starts)
			}
			if again := newInspection(m, filepath.Dir(x.dir)); again.good.Total != 10 || again.next != nil {
				t.Errorf("%s: the rules on the disk are not those in use", what)
			}
			// a setting too; and it is not tried without end
			d = d.Clone()
			d.Index()["ips"].Data.(*model.IPS).Groups["servers"] = model.IPSBlock
			x.follows(d)
			pass(150)
			if st := x.status(0); m.starts != 3 || !strings.Contains(st.Problem, "the last change is not used") || m.verdict() != "queue flags bypass to 0" {
				t.Errorf("%s: %+v, %d starts", what, st, m.starts)
			}
			if !maps.Equal(files, old.files) {
				t.Error("the files of the old one changed")
			}
			m.spoil = nil
			if err := x.setRules(rulesOf(13, "three")); err != nil {
				t.Fatal(err)
			}
			pass(8)
			if st := x.status(0); st.Problem != "" || st.Rules.Total != 13 || m.verdict() != "queue flags bypass to 4" || m.engines[0] != nil || strings.Count(m.engines[4].files[ips.ConfigFile], "block (") != 14 {
				t.Errorf("%s, then a good one: %+v, %q", what, st, m.verdict())
			}
		})
	}
}

func TestIPSRules(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, x, _, pass := guard(t)
		pass(7)
		if err := x.setRules(rulesOf(4, "few")); err != nil {
			t.Fatal(err)
		}
		pass(10)
		if st := x.status(0); st.Held == nil || st.Held.Total != 4 || st.Rules.Total != 10 {
			t.Errorf("a set that is much smaller: %+v", st)
		}
		if err := x.accept(); err != nil {
			t.Fatal(err)
		}
		pass(8)
		if st := x.status(0); st.Held != nil || st.Rules.Total != 4 {
			t.Errorf("accepted: %+v", st)
		}
		if err := x.accept(); !errors.Is(err, ErrNoHeld) {
			t.Error(err)
		}
		bad := rulesOf(8, "bad")
		bad.Text += "alert tcp any any -> any any ( msg:\"SERVER-OTHER x\"; content:\"y\"; metadata:policy balanced-ips drop; sid:50; rev:1; replace:\"z\"; )\n" + "include /etc/shadow\n"
		if err := x.setRules(bad); err != nil {
			t.Fatal(err)
		}
		pass(8)
		for name, text := range m.engines[0].files {
			if strings.Contains(text, "replace") || strings.Contains(text, "shadow") {
				t.Error("what was refused is in", name)
			}
		}
		if st := x.status(0); st.Rules.Total != 8 || len(st.Rules.Left) != 2 {
			t.Errorf("%+v", st.Rules)
		}
		var is model.Issues
		if err := x.setRules(IPSFile{Source: "x", Text: "<html>"}); !errors.As(err, &is) {
			t.Error(err)
		}
	})
}

func TestIPSEvents(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, x, _, pass := guard(t)
		pass(7)
		line := func(action string, sid int, src string) string {
			return fmt.Sprintf(`{ "seconds" : %d, "action" : %q, "gid" : 1, "sid" : %d, "rev" : 1, "msg" : "<b>lie</b>", "class" : "none", "proto" : "TCP", "src_addr" : %q, "src_port" : 1000, "dst_addr" : "192.0.2.7", "dst_port" : 80 }`, time.Now().Unix(), action, sid, src)
		}
		m.engines[0].batch = ips.Batch{Lost: 5, Events: []string{line("allow", 1, "198.51.100.1"), line("block", 2, "2001:db8::1"), line("would_drop", 3, "198.51.100.1"),
			line("block", ips.TestSID, "127.0.0.1"), `{"broken`, line("block", 77, "198.51.100.1"), line("block", 1, "nobody")}}
		pass(1)
		st := x.status(0)
		if len(st.Events) != 3 || st.Lost != 8 {
			t.Fatalf("%+v", st)
		}
		for i, want := range []string{"warned ", "blocked ", "missed would_drop"} {
			if e := st.Events[i]; e.Outcome+" "+e.Reason != want || e.Message != "SERVER-WEBAPP one" || e.Group != "servers" || e.Protocol != "tcp" || e.DestinationPort != 80 {
				t.Errorf("%+v", e)
			}
		}
		if st = x.status(st.Events[1].ID); len(st.Events) != 1 || st.Events[0].SID != 3 {
			t.Errorf("seen, and still there: %+v", st.Events)
		}
		for range 3 { // a flood that nobody takes
			for range ips.MaxEvents / 2 {
				m.engines[0].batch.Events = append(m.engines[0].batch.Events, line("block", 1, "198.51.100.1"))
			}
			pass(1)
		}
		if st = x.status(0); len(st.Events) != ips.MaxEvents || st.Lost != 8+ips.MaxEvents/2+1 {
			t.Errorf("%d events, %d lost", len(st.Events), st.Lost)
		}
	})
}

// What the console refuses is refused at the socket too; and blocking when the engine fails asks for a confirmation.
func TestIPSSocket(t *testing.T) {
	m := &guarded{engines: map[int]*engine{}}
	a, err := New(m, t.TempDir(), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	d := document(t, "192.0.2.0/24")
	if _, err := a.Apply(1, d); err != nil {
		t.Fatal(err)
	}
	for body, code := range map[string]int{`{"rules":{"text":"alert tcp any any -> any any ( sid:1; )"}}`: 422, `{}`: 422, `{"path":"/etc"}`: 400} {
		w := httptest.NewRecorder()
		a.Handler().ServeHTTP(w, httptest.NewRequest("POST", "/ips/rules", strings.NewReader(body)))
		if w.Code != code {
			t.Errorf("%s: %d %s", body, w.Code, w.Body)
		}
	}
	bad := d.Clone()
	bad.Index()["ips"].Data.(*model.IPS).Enabled = true // protects nothing
	var is model.Issues
	if _, err := a.Apply(2, bad); !errors.As(err, &is) {
		t.Error(err)
	}
	pass := d.Clone()
	*pass.Index()["ips"].Data.(*model.IPS) = model.IPS{Enabled: true, Networks: []model.ID{"admins"}, Failure: model.IPSPass, Groups: d.Index()["ips"].Data.(*model.IPS).Groups, KeepDays: 30}
	if st, err := a.Apply(3, pass); err != nil || st.Waiting {
		t.Fatalf("%+v, %v", st, err)
	}
	stop := pass.Clone()
	stop.Index()["ips"].Data.(*model.IPS).Failure = model.IPSStop
	st, err := a.Apply(4, stop)
	if err != nil || !st.Waiting {
		t.Fatalf("%+v, %v", st, err)
	}
	if _, err := a.Confirm(4); err != nil || !strings.Contains(a.good.Inspection, "drop") {
		t.Errorf("%v, the next boot loads %q", err, a.good.Inspection)
	}
}

func TestQueues(t *testing.T) {
	q, err := readQueues("    0  20977     2 2 65535     5     6     4294967295  1\n    4  20978     0 2 65535     0     0        9  1\n")
	if err != nil || len(q) != 2 || q[0] != (Queue{Last: 4294967295, Waiting: 2, Refused: 6, Full: 5}) {
		t.Errorf("%+v, %v", q, err)
	}
	if _, err := readQueues("nothing\n"); err == nil {
		t.Error("read")
	}
}
