package agent

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/netip"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"brickgate/internal/ips"
	"brickgate/internal/model"
	"brickgate/internal/render"
)

// EngineState is an engine as systemd sees it, with the plan that it was started with.
type EngineState struct {
	ips.Plan
	Active   bool
	Starting bool // its configuration is being tested
	Problem  string
}

// Queue is one of the kernel: what was given to it, what waits, and what it refused.
type Queue struct {
	Last    uint32 // number of the last packet
	Waiting uint32
	Refused uint32 // the program did not take it
	Full    uint32 // there was no place
}

// Probes sends test packets to queues. One that is bad must not come back.
type Probes interface {
	Send(queue int, bad bool, number uint16) error
	Close() error
}

// The states of IPSStatus.
const (
	IPSOff      = "off"
	IPSMissing  = "missing"  // brickgate-snort is not installed
	IPSNoRules  = "no_rules" // none came yet
	IPSStarting = "starting"
	IPSActive   = "active"
	IPSFailed   = "failed"    // it will be tried again
	IPSGivenUp  = "abandoned" // until somebody asks for it
)

type (
	// IPSStatus is what the console gets.
	IPSStatus struct {
		State   string    `json:"state"`
		Stopped bool      `json:"stopped"` // the traffic of the protected networks does not pass
		Problem string    `json:"problem,omitempty"`
		Version string    `json:"version,omitempty"`
		Since   time.Time `json:"since"`   // of the state
		Watched time.Time `json:"watched"` // since when somebody sees that it does not hang

		Rules   IPSRules       `json:"rules"`             // in use, or that will be
		Held    *IPSRules      `json:"held,omitempty"`    // much smaller, waiting for somebody who agrees
		Used    map[string]int `json:"used,omitempty"`    // rules by group
		Waiting int            `json:"waiting,omitempty"` // for another rule that is off

		Full    time.Time  `json:"full"` // when a queue had no place the last time
		Dropped uint64     `json:"dropped,omitempty"`
		Lost    uint64     `json:"lost,omitempty"` // events
		Events  []IPSEvent `json:"events"`
	}
	// IPSRules is a set of rules without its text.
	IPSRules struct {
		Source  string         `json:"source,omitempty"`
		Fetched time.Time      `json:"fetched"`
		Dated   time.Time      `json:"dated,omitzero"` // the files, by snort.org
		Hash    string         `json:"hash,omitempty"`
		Total   int            `json:"total"`
		Left    map[string]int `json:"left,omitempty"` // out, by reason
	}
	// IPSFile is a new set as the console sends it.
	IPSFile struct {
		Source  string    `json:"source"`
		Fetched time.Time `json:"fetched"`
		Dated   time.Time `json:"dated,omitzero"`
		Text    string    `json:"text"`
	}
	// IPSEvent is one time that a rule matched.
	IPSEvent struct {
		ID              uint64     `json:"id"`
		At              time.Time  `json:"at"`
		SID             uint32     `json:"sid"`
		Rev             uint32     `json:"rev"`
		Message         string     `json:"message"`
		Group           string     `json:"group"`
		Class           string     `json:"class,omitempty"`
		Protocol        string     `json:"protocol"`
		Source          netip.Addr `json:"source"`
		SourcePort      uint16     `json:"source_port,omitempty"`
		Destination     netip.Addr `json:"destination"`
		DestinationPort uint16     `json:"destination_port,omitempty"`
		Outcome         string     `json:"outcome"` // blocked, warned, missed
		Reason          string     `json:"reason,omitempty"`
	}
)

// ruleSet is a set on the disk: only the rules that passed.
type ruleSet struct {
	IPSRules
	Text string `json:"text"`
	Held bool   `json:"held,omitempty"`

	rules []ips.Rule
}

const (
	ipsTick     = time.Second
	ipsHung     = 5 * time.Second   // without an answer and without work done
	ipsPause    = 3 * time.Second   // between two looks, after which nothing is concluded
	ipsReady    = 100 * time.Second // to read the rules and take the queues
	ipsAnswer   = 15 * time.Second  // to the first test packets
	ipsWindow   = 10 * time.Minute
	ipsFailures = 3 // in that time
)

// inspection keeps the engine as the configuration wants it. Nothing here holds another change back or refuses it.
type inspection struct {
	sys  System
	dir  string
	wake chan struct{}

	mu         sync.Mutex
	doc        *model.Document
	facts      render.Facts
	key        string
	good, next *ruleSet
	st         IPSStatus
	again      bool
	stop       func()
	last       uint64
	answers    map[probe]bool

	// only of the loop
	run, trial *running
	probes     Probes
	adopted    bool
	asked      time.Time // for the version
	version    string
	looked     time.Time
	generation uint32 // of nftables when it looked
	number     uint16
	problem    string // of what was refused while another one goes on
	refused    string // hash of it
	failed     []time.Time
	wait       time.Time
	table      string // that is loaded
	made       recipe // the last one
	full       map[int]uint32
}

type probe struct {
	queue  int
	bad    bool
	number uint16
}

// running is an engine that works, or is tried.
type running struct {
	ips.Plan
	set    *ruleSet
	since  time.Time
	first  uint16      // number of its first test packets
	alive  []time.Time // each queue
	worked []uint32    // packets that each one was done with
	files  map[string]string
}

// recipe is what an engine would be made of now.
type recipe struct {
	key     string
	set     *ruleSet
	hash    string
	config  string
	rules   string
	count   int
	used    map[string]int
	waiting int
}

func newInspection(sys System, dir string) *inspection {
	x := &inspection{sys: sys, dir: filepath.Join(dir, "ips"), wake: make(chan struct{}, 1), answers: map[probe]bool{}, full: map[int]uint32{},
		st: IPSStatus{State: IPSOff}, last: uint64(time.Now().UnixMicro())} // the console compares the numbers after a restart too
	x.good, x.next = x.read("rules"), x.read("rules.new")
	return x
}

func (x *inspection) read(name string) *ruleSet {
	b, err := os.ReadFile(filepath.Join(x.dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	s := &ruleSet{}
	if err == nil {
		err = json.Unmarshal(b, s)
	}
	if err == nil {
		if s.rules, _ = ips.Read(s.Text); len(s.rules) == 0 {
			err = errors.New("no rule in it")
		}
	}
	if err != nil {
		slog.Error("the rules of the intrusion prevention cannot be read", "file", name, "err", err)
		return nil
	}
	return s
}

func (x *inspection) write(name string, s *ruleSet) error {
	b, err := json.Marshal(s)
	if err == nil {
		err = os.MkdirAll(x.dir, 0o700)
	}
	if err != nil {
		return err
	}
	return replace(filepath.Join(x.dir, name), b, 0o600)
}

// useful is how many rules of a set a group would turn on.
func useful(rules []ips.Rule) (n int) {
	for _, r := range rules {
		if r.Balanced && r.Group != "" {
			n++
		}
	}
	return n
}

// ErrNoHeld answers who agrees to a set that is not there any more.
var ErrNoHeld = errors.New("no set of rules is waiting")

// setRules takes a new set from the console. It is checked here again, and comes into use when an engine works with it.
func (x *inspection) setRules(in IPSFile) error {
	rules, left := ips.Read(in.Text)
	if len(in.Source) > 50 || useful(rules) == 0 {
		return model.Issues{{Message: "this is not a set of rules"}}
	}
	s := &ruleSet{IPSRules: IPSRules{Source: in.Source, Fetched: in.Fetched, Dated: in.Dated, Total: len(rules), Left: map[string]int{}}, rules: rules}
	for why, n := range left {
		s.Left[why.Error()] = n
	}
	var b strings.Builder
	for _, r := range rules {
		b.WriteString(r.Text + "\n")
	}
	s.Text = b.String()
	sum := sha256.Sum256([]byte(s.Text))
	s.Hash = hex.EncodeToString(sum[:])

	x.mu.Lock()
	defer x.mu.Unlock()
	if x.good != nil && x.good.Source == s.Source {
		if x.good.Hash == s.Hash {
			x.next = nil
			x.good.Fetched, x.good.Dated = s.Fetched, s.Dated
			_ = os.Remove(filepath.Join(x.dir, "rules.new"))
			return x.write("rules", x.good)
		}
		s.Held = useful(rules)*2 < useful(x.good.rules)
	}
	if err := x.write("rules.new", s); err != nil {
		return err
	}
	x.next = s
	x.poke()
	return nil
}

// accept lets a much smaller set come into use.
func (x *inspection) accept() error {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.next == nil || !x.next.Held {
		return ErrNoHeld
	}
	x.next.Held = false
	x.poke()
	return x.write("rules.new", x.next)
}

// retry forgets the failures.
func (x *inspection) retry() {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.again = true
	x.poke()
}

func (x *inspection) poke() {
	select {
	case x.wake <- struct{}{}:
	default: // it will look anyway
	}
}

// status tells what happens. Events up to seen are already stored, and are forgotten.
func (x *inspection) status(seen uint64) IPSStatus {
	x.mu.Lock()
	defer x.mu.Unlock()
	if seen > x.last { // of an agent before this one, and the clock went back: none of these was seen
		for i := range x.st.Events {
			x.st.Events[i].ID = seen + 1 + uint64(i)
		}
		x.last = seen + uint64(len(x.st.Events))
	}
	x.st.Events = slices.DeleteFunc(x.st.Events, func(e IPSEvent) bool { return e.ID <= seen })
	st := x.st
	st.Events = slices.Clone(st.Events)
	for _, s := range []*ruleSet{x.good, x.next} {
		if s != nil && (st.Rules.Hash == "" || st.State == IPSOff && !s.Held) {
			st.Rules = s.IPSRules
		}
	}
	if x.next != nil && x.next.Held {
		st.Held = &x.next.IPSRules
	}
	return st
}

// inspectionKey is all that a configuration says about the intrusion prevention; empty: it is off.
func inspectionKey(d *model.Document, f render.Facts) string {
	if d == nil {
		return ""
	}
	s := d.Index()["ips"].Data.(*model.IPS)
	if !s.Enabled {
		return ""
	}
	config, _ := render.Snort(d, f, nil, "")
	return fmt.Sprint(config, s.Groups, s.Changed, render.Inspection(d, f, render.Queues{}), render.Inspection(d, f, render.Queues{Count: 1}))
}

func (x *inspection) inUse() string {
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.key
}

// use follows the configuration in use. It only wakes the loop, so that a change never waits for the engine.
func (x *inspection) use(d *model.Document, f render.Facts) {
	key := inspectionKey(d, f)
	x.mu.Lock()
	first := x.doc == nil
	was := x.key
	x.doc, x.facts, x.key = d, f, key
	stop := x.stop
	switch {
	case key == "":
		x.stop = nil
	case stop == nil:
		quit, done := make(chan struct{}), make(chan struct{})
		x.stop = func() { close(quit); <-done }
		go func() {
			defer close(done)
			x.loop(quit)
		}()
	case key != was:
		x.poke()
	}
	x.mu.Unlock()
	if key != "" {
		return
	}
	if stop != nil {
		stop()
	}
	if stop != nil || first && (x.sys.Engine(0).Count > 0 || x.sys.Engine(4).Count > 0) { // left by an agent that was killed
		x.off(IPSOff, "")
	}
}

// close stops looking. The engine goes on without the agent.
func (x *inspection) close() {
	x.mu.Lock()
	stop := x.stop
	x.stop = nil
	x.mu.Unlock()
	if stop != nil {
		stop()
	}
}

func (x *inspection) loop(quit chan struct{}) {
	tick := time.NewTicker(ipsTick)
	defer tick.Stop()
	defer func() {
		if x.probes != nil {
			x.probes.Close()
			x.probes = nil
		}
	}()
	for {
		x.step()
		select {
		case <-quit:
			return
		case <-x.wake:
		case <-tick.C:
		}
	}
}

// off leaves the network as if the engine was never there.
func (x *inspection) off(state, problem string) {
	if err := x.sys.Inspect(render.NoInspection + render.NoProbes); err != nil {
		slog.Error("the table of the intrusion prevention was not removed", "err", err)
		problem = err.Error()
	}
	for _, first := range []int{0, 4} {
		if err := x.sys.StopEngine(first); err != nil {
			slog.Error("the engine of the intrusion prevention was not stopped", "err", err)
		}
	}
	if x.probes != nil {
		x.probes.Close()
	}
	x.run, x.trial, x.probes, x.adopted, x.table = nil, nil, nil, false, ""
	x.problem, x.refused, x.failed, x.wait = "", "", nil, time.Time{}
	x.set(state, problem)
}

func (x *inspection) set(state, problem string) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.st.State != state {
		x.st.Since = time.Now()
		if state != IPSOff {
			slog.Info("intrusion prevention", "state", state, "problem", problem)
		}
	}
	x.st.State, x.st.Problem, x.st.Version = state, problem, x.version
	x.st.Stopped = false
	if state == IPSOff || state == IPSMissing {
		x.st.Watched, x.st.Used, x.st.Waiting = time.Time{}, nil, 0
	}
}

// step looks once, and does what is missing.
func (x *inspection) step() {
	now := time.Now()
	x.mu.Lock()
	doc, facts, key, good, next, again := x.doc, x.facts, x.key, x.good, x.next, x.again
	x.again = false
	x.mu.Unlock()
	if key == "" {
		return
	}
	if x.version == "" || now.Sub(x.asked) >= 10*time.Second {
		if v, err := x.sys.EngineVersion(); err == nil { // else it is being updated: the one of before still works
			again = again || v != x.version // another one may do what the last could not
			x.version = v
		}
		x.asked = now
	}
	if x.version == "" {
		if x.adopted || x.st.State != IPSMissing || x.st.Problem != "" {
			x.off(IPSMissing, "")
		}
		return
	}
	if again {
		x.failed, x.wait, x.refused, x.problem = nil, time.Time{}, "", ""
	}
	if !x.adopted {
		x.adopt(now, good, next)
	}
	sure := now.Sub(x.looked) < ipsPause // or this machine stood still, and not the engine
	x.looked = now
	x.follow(now, sure)

	set := good
	if next != nil && !next.Held {
		set = next
	}
	want := x.recipe(doc, facts, key, set)
	if x.trial != nil && x.trial.Hash != want.hash { // the configuration changed meanwhile
		x.end(x.trial)
		x.trial = nil
	}
	tried := x.trial != nil
	if tried {
		x.try(now, next)
	}
	abandoned := len(x.failed) >= ipsFailures
	if !tried && want.hash != "" && (x.run == nil && !abandoned && !now.Before(x.wait) || x.run != nil && x.run.Hash != want.hash && x.refused != want.hash) {
		x.begin(now, want)
	}
	x.load(doc, facts)
	x.probe(now)
	x.report(doc, want, abandoned)
}

// recipe is made again only when something of it changed: thousands of rules are chosen.
func (x *inspection) recipe(d *model.Document, f render.Facts, key string, set *ruleSet) recipe {
	if set == nil {
		return recipe{}
	}
	key += x.version + set.Hash
	if x.made.key == key && x.made.set == set {
		return x.made
	}
	used, waiting := ips.Choose(set.rules, d.Index()["ips"].Data.(*model.IPS))
	config, rules := render.Snort(d, f, used, ips.RulesFile)
	t := recipe{key: key, set: set, config: config, rules: rules, count: min(runtime.NumCPU(), 4), used: map[string]int{}, waiting: waiting}
	for _, u := range used {
		t.used[u.Group]++
	}
	if config != "" {
		sum := sha256.Sum256([]byte(fmt.Sprint(x.version, "\n", t.count, "\n", config, rules)))
		t.hash = hex.EncodeToString(sum[:])
	}
	x.made = t
	return t
}

// adopt finds the engine that went on while there was no agent.
func (x *inspection) adopt(now time.Time, sets ...*ruleSet) {
	x.adopted = true
	queues, _ := x.sys.Queues()
	for _, first := range []int{0, 4} {
		st := x.sys.Engine(first)
		if st.Count == 0 {
			continue
		}
		r := &running{Plan: st.Plan, since: now}
		if x.run == nil && st.Active && owned(queues, st.Plan) {
			for _, s := range sets {
				if s != nil && s.Hash == st.Set {
					r.set = s
				}
			}
			x.run = r
			x.fresh(r, now)
			continue
		}
		x.end(r)
	}
	x.mu.Lock()
	x.st.Watched = now
	x.mu.Unlock()
}

func owned(queues map[int]Queue, p ips.Plan) bool {
	for q := p.First; q < p.First+p.Count; q++ {
		if _, ok := queues[q]; !ok {
			return false
		}
	}
	return true
}

func (x *inspection) fresh(r *running, now time.Time) {
	r.alive, r.worked = make([]time.Time, r.Count), make([]uint32, r.Count)
	for i := range r.alive {
		r.alive[i] = now
	}
}

func (x *inspection) end(r *running) {
	x.collect(r)
	if err := x.sys.StopEngine(r.First); err != nil {
		slog.Error("the engine of the intrusion prevention was not stopped", "err", err)
	}
}

// fail counts an engine that worked, or should have, when there is no other one.
func (x *inspection) fail(now time.Time, problem string) {
	x.failed = append(slices.DeleteFunc(x.failed, func(t time.Time) bool { return now.Sub(t) > ipsWindow }), now)
	x.wait = now.Add(time.Duration(len(x.failed)-1) * 2 * time.Second)
	x.problem = problem
	slog.Error("the engine of the intrusion prevention failed", "problem", problem, "times", len(x.failed))
}

// follow sees whether the engine in use still works. It hangs when a queue gave nothing back and did no work: one that
// has too much to do still works.
func (x *inspection) follow(now time.Time, sure bool) {
	if x.run == nil {
		return
	}
	// loading a table, whoever does it, empties the queues, which looks like work
	before, err1 := x.sys.Generation()
	queues, err2 := x.sys.Queues()
	after, err3 := x.sys.Generation()
	same := after == x.generation
	x.generation = before
	if err := errors.Join(err1, err2, err3); err != nil {
		slog.Warn("the queues of the kernel", "err", err)
		x.fresh(x.run, now)
		return
	}
	if !owned(queues, x.run.Plan) {
		problem := cmp.Or(x.sys.Engine(x.run.First).Problem, "it ended by itself")
		x.end(x.run)
		x.run = nil
		x.fail(now, problem)
		return
	}
	x.collect(x.run)
	hung := false
	for i := range x.run.alive {
		n := x.run.First + i
		q := queues[n]
		done := q.Last - q.Waiting - q.Refused // these turn over together
		grew := int32(done-x.run.worked[i]) > 0
		x.run.worked[i] = done
		if grew && same || !sure || x.answered(n) {
			x.run.alive[i] = now
		}
		hung = hung || now.Sub(x.run.alive[i]) >= ipsHung
		if more := q.Full - x.full[n]; int32(more) > 0 {
			x.mu.Lock()
			x.st.Full = now
			x.st.Dropped += uint64(more)
			x.mu.Unlock()
		}
		x.full[n] = q.Full
	}
	if hung {
		x.end(x.run)
		x.run = nil
		x.fail(now, "it did not answer, and was ended")
	}
}

// answered tells whether the last test packets of a queue came back, and forgets them.
func (x *inspection) answered(queue int) (ok bool) {
	x.mu.Lock()
	defer x.mu.Unlock()
	for p := range x.answers {
		if p.queue == queue && !p.bad {
			ok = true
			delete(x.answers, p)
		}
	}
	return ok
}

// begin starts another engine on the queues that are free.
func (x *inspection) begin(now time.Time, want recipe) {
	first := 0
	if x.run != nil && x.run.First == 0 {
		first = 4
	}
	r := &running{Plan: ips.Plan{First: first, Count: want.count, Rules: strings.Count(want.rules, "\n"), Hash: want.hash, Set: want.set.Hash}, set: want.set, since: now}
	x.trial = r
	plan, _ := json.Marshal(r.Plan)
	err := x.sys.StopEngine(first)
	if err == nil {
		err = x.sys.StartEngine(first, map[string]string{ips.PlanFile: string(plan), ips.ConfigFile: want.config, ips.RulesFile: want.rules})
	}
	if err != nil {
		x.reject(now, err.Error())
	}
}

// try follows a new engine until it was seen to let pass what is good and to stop what is not, on each of its queues.
func (x *inspection) try(now time.Time, next *ruleSet) {
	r := x.trial
	if r.alive == nil {
		st := x.sys.Engine(r.First)
		queues, _ := x.sys.Queues()
		switch {
		case st.Active && owned(queues, r.Plan):
			x.fresh(r, now)
			r.first = x.number + 1
			x.mu.Lock()
			clear(x.answers)
			x.mu.Unlock()
		case !st.Active && !st.Starting:
			x.reject(now, cmp.Or(st.Problem, "it does not start"))
		case now.Sub(r.since) > ipsReady:
			x.reject(now, "it was not ready in time")
		}
		return
	}
	works := true
	x.mu.Lock()
	for q := r.First; q < r.First+r.Count; q++ {
		passed := false
		for n := r.first; n != x.number+1; n++ {
			if x.answers[probe{q, true, n}] {
				x.mu.Unlock()
				x.reject(now, "it let a test packet pass that it had to stop")
				return
			}
			passed = passed || n != x.number && x.answers[probe{q, false, n}] // the last one may still be on its way
		}
		works = works && passed
	}
	x.mu.Unlock()
	switch {
	case !works && now.Sub(r.alive[0]) > ipsAnswer:
		x.reject(now, "it does not answer to test packets")
	case works:
		old := x.run
		x.fresh(r, now)
		x.run, x.trial, x.problem, x.refused = r, nil, "", ""
		if r.set == next && next != nil {
			x.mu.Lock()
			if x.next == next {
				if err := x.write("rules", next); err != nil {
					slog.Error("the rules in use were not stored: after a restart the ones of before are used", "err", err)
				}
				_ = os.Remove(filepath.Join(x.dir, "rules.new"))
				x.good, x.next = next, nil
			}
			x.mu.Unlock()
		}
		if old != nil {
			x.mu.Lock()
			doc, facts := x.doc, x.facts
			x.mu.Unlock()
			x.load(doc, facts) // first the traffic, then the end
			x.end(old)
		}
	}
}

// reject ends a new engine. The one of before goes on, and rules that came with it are not tried again.
func (x *inspection) reject(now time.Time, problem string) {
	r := x.trial
	x.end(r)
	x.trial = nil
	x.mu.Lock()
	fromNew := r.set == x.next && x.next != nil && x.good != nil // the first ones have nothing to go back to
	if fromNew {
		x.next = nil
		_ = os.Remove(filepath.Join(x.dir, "rules.new"))
	}
	x.mu.Unlock()
	switch {
	case fromNew:
		x.problem = "the new rules are not used: " + problem
	case x.run != nil:
		x.refused, x.problem = r.Hash, "the last change is not used: "+problem
	default:
		x.fail(now, problem)
		return
	}
	slog.Error("intrusion prevention", "problem", x.problem)
}

// load gives the traffic to the engine in use, or to nobody.
func (x *inspection) load(d *model.Document, f render.Facts) {
	q := render.Queues{}
	if x.run != nil {
		q = render.Queues{First: x.run.First, Count: x.run.Count}
	}
	want := render.Inspection(d, f, q)
	if want == x.table {
		return
	}
	text := want
	if x.table == "" {
		text += render.IPSProbes
	}
	if err := x.sys.Inspect(text); err != nil {
		x.problem = err.Error()
		slog.Error("the table of the intrusion prevention", "err", err)
		return
	}
	x.table = want
}

// probe sends the next test packets: a good one to each queue in use, and also a bad one while an engine is tried.
func (x *inspection) probe(now time.Time) {
	if x.probes == nil {
		p, err := x.sys.Probes(func(queue int, bad bool, number uint16) {
			x.mu.Lock()
			defer x.mu.Unlock()
			x.answers[probe{queue, bad, number}] = true
		})
		if err != nil {
			slog.Error("no test packets for the intrusion prevention", "err", err)
			if x.run != nil {
				x.fresh(x.run, now)
			}
			return
		}
		x.probes = p
	}
	x.number++
	for _, r := range []*running{x.run, x.trial} {
		if r == nil || r.alive == nil {
			continue
		}
		for q := r.First; q < r.First+r.Count; q++ {
			var err error
			if r == x.trial {
				err = x.probes.Send(q, true, x.number)
			}
			if err = errors.Join(err, x.probes.Send(q, false, x.number)); err != nil {
				r.alive[q-r.First] = now // this machine does not send: nothing is known of the engine
				slog.Warn("a test packet for the intrusion prevention was not sent", "err", err)
			}
		}
	}
}

func (x *inspection) report(d *model.Document, want recipe, abandoned bool) {
	state := IPSStarting
	switch {
	case x.run != nil:
		state = IPSActive
	case want.set == nil:
		state = IPSNoRules
	case want.hash == "":
		x.problem = "no protected network has an address now"
	case abandoned:
		state = IPSGivenUp
	case len(x.failed) > 0:
		state = IPSFailed
	}
	x.set(state, x.problem)
	x.mu.Lock()
	defer x.mu.Unlock()
	x.st.Stopped = x.run == nil && d.Index()["ips"].Data.(*model.IPS).Failure == model.IPSStop
	x.st.Used, x.st.Waiting = want.used, want.waiting
	x.st.Rules = IPSRules{}
	if x.run != nil && x.run.set != nil {
		x.st.Rules = x.run.set.IPSRules
	}
}

// outcomes of what Snort writes in "action".
var outcomes = map[string]string{"allow": "warned", "alert": "warned", "block": "blocked", "drop": "blocked"}

// collect takes the events of an engine. The engine reads what strangers send, so its words are not trusted: what a rule
// says is taken from the rule.
func (x *inspection) collect(r *running) {
	b, err := x.sys.EngineEvents(r.First)
	if err != nil {
		return // it ended, which others see
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	x.st.Lost += uint64(max(0, b.Lost))
	for _, line := range b.Events[:min(len(b.Events), ips.MaxEvents+1)] {
		var in struct {
			Seconds          int64
			Action, Proto    string
			GID, SID         uint32
			Rev              uint32
			SrcAddr, DstAddr netip.Addr `json:"-"`
			Src              string     `json:"src_addr"`
			Dst              string     `json:"dst_addr"`
			SrcPort          uint16     `json:"src_port"`
			DstPort          uint16     `json:"dst_port"`
		}
		err := json.Unmarshal([]byte(line), &in)
		if err == nil && in.SID == ips.TestSID {
			continue
		}
		if err == nil {
			in.SrcAddr, err = netip.ParseAddr(in.Src)
		}
		if err == nil {
			in.DstAddr, err = netip.ParseAddr(in.Dst)
		}
		var rule *ips.Rule
		if r.set != nil {
			if i := slices.IndexFunc(r.set.rules, func(r ips.Rule) bool { return r.SID == in.SID }); i >= 0 {
				rule = &r.set.rules[i]
			}
		}
		if err != nil || rule == nil || in.GID != 1 {
			x.st.Lost++
			continue
		}
		e := IPSEvent{At: time.Unix(in.Seconds, 0), SID: rule.SID, Rev: rule.Rev, Message: rule.Message, Group: rule.Group, Class: rule.Class,
			Protocol: strings.ToLower(in.Proto), Source: in.SrcAddr, SourcePort: in.SrcPort, Destination: in.DstAddr, DestinationPort: in.DstPort, Outcome: outcomes[in.Action]}
		if !slices.Contains([]string{"tcp", "udp", "icmp", "ip"}, e.Protocol) {
			e.Protocol = "ip"
		}
		if e.Outcome == "" {
			e.Outcome, e.Reason = "missed", "other"
			for _, known := range []string{"would_block", "would_drop", "cant_block", "cant_drop"} {
				if in.Action == known {
					e.Reason = known
				}
			}
		}
		if e.At.After(time.Now().Add(time.Minute)) || e.At.Before(time.Now().Add(-24*time.Hour)) {
			e.At = time.Now()
		}
		x.last = max(x.last+1, uint64(time.Now().UnixMicro())) // larger than those of an agent before this one
		e.ID = x.last
		x.st.Events = append(x.st.Events, e)
	}
	if over := len(x.st.Events) - ips.MaxEvents; over > 0 {
		x.st.Lost += uint64(over)
		x.st.Events = slices.Delete(x.st.Events, 0, over)
	}
}
