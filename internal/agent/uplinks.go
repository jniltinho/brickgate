package agent

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"brickgate/internal/model"
)

const (
	uplinkTick   = time.Second
	uplinkCalm   = 30 * time.Second // between two switches
	uplinkWindow = 60               // the last questions, for delay and loss
	uplinkLoss   = 20               // percent that an uplink may lose to be used again
	uplinkKept   = 100              // switches in the list
)

// The reasons of a Switch.
const (
	SwitchSilent  = "silent"  // no monitored address answered
	SwitchCable   = "cable"   // the card has no link
	SwitchGateway = "gateway" // the network offers no gateway
	SwitchReturn  = "return"  // a better one works again
)

// Target is a monitored address, as seen through one uplink.
type Target struct {
	Address netip.Addr `json:"address"`
	Answers bool       `json:"answers"`
	Delay   float64    `json:"delay"` // milliseconds, of the last answer
	Loss    int        `json:"loss"`  // percent of the last minute
}

// UplinkFamily is one uplink in one family.
type UplinkFamily struct {
	Gateway netip.Addr `json:"gateway"`
	Used    bool       `json:"used"`
	Works   bool       `json:"works"`             // false without a problem: it answers again, but not for long enough
	Problem string     `json:"problem,omitempty"` // one of the reasons
	Since   time.Time  `json:"since"`             // it works, or does not
	Targets []Target   `json:"targets"`
}

// Uplink is what the console shows of one. A family without a default gateway is nil.
type Uplink struct {
	ID     model.ID      `json:"id"`
	Device string        `json:"device"`
	IPv4   *UplinkFamily `json:"ipv4,omitempty"`
	IPv6   *UplinkFamily `json:"ipv6,omitempty"`
}

// Switch is one change of the uplink in use.
type Switch struct {
	At     time.Time    `json:"at"`
	IPv6   bool         `json:"ipv6"`
	From   model.ID     `json:"from"`
	To     model.ID     `json:"to"`
	Reason string       `json:"reason"`
	Asked  []netip.Addr `json:"asked,omitempty"` // those that did not answer
}

// UplinksStatus is the state of all; without a watch there is none.
type UplinksStatus struct {
	Uplinks  []Uplink `json:"uplinks"`
	Switches []Switch `json:"switches"` // the newest first
}

// Echoes asks through one device, whatever the routes say. Answers come to the function that it was opened with.
type Echoes interface {
	Send(to netip.Addr, number uint16) error
	Close() error
}

// target is one address asked through one uplink: which of the last questions it answered.
type target struct {
	address  netip.Addr
	sent     [uplinkWindow]time.Time // by number
	answered [uplinkWindow]bool
	last     time.Time // answer
	delay    time.Duration
}

func (t *target) ask(number uint16, now time.Time) {
	t.sent[number%uplinkWindow], t.answered[number%uplinkWindow] = now, false
}

func (t *target) answer(number uint16, now time.Time) {
	i := number % uplinkWindow
	if d := now.Sub(t.sent[i]); !t.sent[i].IsZero() && !t.answered[i] && d >= 0 && d < uplinkWindow*uplinkTick/2 {
		t.answered[i], t.last, t.delay = true, now, d
	}
}

// loss counts only questions that had a second for their answer.
func (t *target) loss(now time.Time) int {
	asked, lost := 0, 0
	for i, at := range t.sent {
		if at.IsZero() || !t.answered[i] && now.Sub(at) < uplinkTick {
			continue
		}
		asked++
		if !t.answered[i] {
			lost++
		}
	}
	if asked == 0 {
		return 0
	}
	return lost * 100 / asked
}

// way is one uplink in one family.
type way struct {
	id       model.ID
	device   string
	carrier  bool
	gateway  netip.Addr
	own      []netip.Addr // of the device; kept when they go, to forget what was translated to them
	targets  []*target
	works    bool
	problem  string
	since    time.Time
	heard    time.Time // the beginning of the answers without a break; zero: none
	reach    time.Time // the last answer of any
	routed   time.Time // it had a gateway
	echoes   Echoes
	complain string // of the socket, told once
}

// judge decides whether the uplink works now.
func (w *way) judge(now time.Time, failed, back time.Duration) {
	least := 100
	for _, t := range w.targets {
		if t.last.After(w.reach) {
			w.reach = t.last
		}
		least = min(least, t.loss(now))
	}
	if w.gateway.IsValid() {
		w.routed = now
	}
	problem := ""
	switch {
	case !w.carrier:
		problem = SwitchCable
	case !w.gateway.IsValid() && now.Sub(w.routed) >= failed: // networkd takes the route away for a moment when it reads its files
		problem = SwitchGateway
	case now.Sub(w.reach) >= failed:
		problem = SwitchSilent
	}
	if problem != "" {
		w.heard = time.Time{}
		if w.works || w.since.IsZero() {
			w.works, w.since = false, now
		}
		w.problem = problem
		return
	}
	if w.heard.IsZero() {
		w.heard = now
	}
	w.problem = ""
	if !w.works && now.Sub(w.heard) >= back && least < uplinkLoss {
		w.works, w.since = true, now
	}
}

// choose gives the uplink to use. It never leaves one that works for a worse one. With nothing that works it takes one
// that answers again, however short, and with nothing that answers the first one with a cable.
func choose(ways []*way, now int, last, at time.Time, stay bool) int {
	best := slices.IndexFunc(ways, func(w *way) bool { return w.works })
	if answers := func(w *way) bool { return !w.heard.IsZero() }; best < 0 && now >= 0 && answers(ways[now]) {
		best = now
	} else if best < 0 {
		best = slices.IndexFunc(ways, answers)
	}
	if best < 0 {
		best = slices.IndexFunc(ways, func(w *way) bool { return w.carrier && w.gateway.IsValid() })
	}
	switch {
	case best < 0 || best == now:
		return now
	case now < 0:
		return best
	case stay && ways[now].works && best < now:
		return now
	case !last.IsZero() && at.Sub(last) < uplinkCalm:
		return now
	}
	return best
}

// side is one family: its uplinks in their order, and which one is in use.
type side struct {
	v6   bool
	ways []*way
	used int // -1: not decided yet
	last time.Time
}

// uplinks watches the ways to the Internet and moves the default route to the first one that works.
type uplinks struct {
	sys  System
	file string
	wake chan struct{}
	now  func() time.Time

	mu       sync.Mutex
	want     model.Uplinks
	sides    []*side
	switches []Switch
	stop     func()
	clean    bool // there is no route of ours
	number   uint16
}

func newUplinks(sys System, dir string) *uplinks {
	u := &uplinks{sys: sys, file: filepath.Join(dir, "uplinks.json"), wake: make(chan struct{}, 1), now: time.Now}
	b, err := os.ReadFile(u.file)
	if err == nil {
		err = json.Unmarshal(b, &u.switches)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		slog.Warn("the list of the uplink switches cannot be read", "err", err)
	}
	return u
}

// use follows the configuration in use. An uplink that stays in the list keeps what is known about it.
func (u *uplinks) use(d *model.Document) {
	u.mu.Lock()
	var want model.Uplinks
	sides := []*side{{v6: false, used: -1}, {v6: true, used: -1}}
	if d != nil {
		i := d.Index()
		want = *i["uplinks"].Data.(*model.Uplinks)
		v6on := i["system"].Data.(*model.System).IPv6
		for n, s := range sides {
			for _, id := range want.Interfaces {
				if x := i[id].Data.(*model.Interface); want.Enabled && x.Leads(s.v6) && (v6on || !s.v6) {
					s.ways = append(s.ways, u.keep(n, id, x.Link(), want.Addresses, s.v6))
				}
			}
		}
	}
	for n, old := range u.sides {
		if old.used >= 0 {
			w := old.ways[old.used]
			sides[n].used = slices.Index(sides[n].ways, w)
			sides[n].last = old.last
		}
		for _, w := range old.ways {
			if !slices.Contains(sides[n].ways, w) && w.echoes != nil {
				w.echoes.Close()
			}
		}
	}
	u.want, u.sides = want, sides
	on := slices.ContainsFunc(sides, func(s *side) bool { return len(s.ways) > 0 })
	stop := u.stop
	if on {
		u.clean = false
		if stop == nil {
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan struct{})
			u.stop = func() { cancel(); <-done }
			go func() {
				defer close(done)
				u.run(ctx)
			}()
		}
	} else {
		u.stop = nil
	}
	clean := u.clean || on
	u.mu.Unlock()
	if !on && stop != nil {
		stop()
	}
	if !clean {
		u.clean = u.drop(false) && u.drop(true)
	}
	select {
	case u.wake <- struct{}{}:
	default:
	}
}

func (u *uplinks) drop(v6 bool) bool {
	err := u.sys.DefaultRoute(v6, "", netip.Addr{})
	if err != nil {
		slog.Error("the route of the last uplink was not taken away", "err", err)
	}
	return err == nil
}

// keep gives the way of an uplink, the one that is there when nothing about it changed.
func (u *uplinks) keep(side int, id model.ID, device string, addresses []netip.Addr, v6 bool) *way {
	var asked []netip.Addr
	for _, a := range addresses {
		if a.Is6() == v6 {
			asked = append(asked, a)
		}
	}
	w := &way{id: id, device: device, works: true, carrier: true, since: u.now(), reach: u.now(), routed: u.now()}
	if len(u.sides) > side {
		if i := slices.IndexFunc(u.sides[side].ways, func(w *way) bool { return w.id == id && w.device == device }); i >= 0 {
			w = u.sides[side].ways[i]
		}
	}
	if len(asked) > 0 {
		w.ask(asked)
	} else if w.gateway.IsValid() {
		w.ask([]netip.Addr{w.gateway})
	}
	return w
}

// ask changes the monitored addresses, and keeps those that stay.
func (w *way) ask(addresses []netip.Addr) {
	var out []*target
	for _, a := range addresses {
		i := slices.IndexFunc(w.targets, func(t *target) bool { return t.address == a })
		if i >= 0 {
			out = append(out, w.targets[i])
		} else {
			out = append(out, &target{address: a})
		}
	}
	w.targets = out
}

// close ends the watch. The routes stay as they are.
func (u *uplinks) close() {
	u.mu.Lock()
	stop := u.stop
	u.stop = nil
	u.mu.Unlock()
	if stop != nil {
		stop()
	}
}

func (u *uplinks) run(ctx context.Context) {
	tick := time.NewTicker(uplinkTick)
	defer tick.Stop()
	for ctx.Err() == nil {
		u.step()
		select {
		case <-ctx.Done():
		case <-u.wake:
		case <-tick.C:
		}
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	for _, s := range u.sides {
		for _, w := range s.ways {
			if w.echoes != nil {
				w.echoes.Close()
				w.echoes = nil
			}
		}
	}
}

// step looks at the devices, judges, moves the routes that are not where they should be, and asks again.
func (u *uplinks) step() {
	links, err := u.sys.Links()
	if err != nil {
		slog.Warn("the uplinks cannot be judged", "err", err)
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	now := u.now()
	u.number++
	for _, s := range u.sides {
		var real Default // the route of ours that is in the kernel
		for _, l := range links {
			for _, r := range l.Defaults {
				if r.Ours && r.Gateway.Is6() == s.v6 {
					real = Default{Device: l.Name, Gateway: r.Gateway}
				}
			}
		}
		if len(s.ways) == 0 {
			if real.Device != "" {
				u.drop(s.v6)
			}
			continue
		}
		if s.used < 0 && real.Device != "" { // this program started again: what is in use was the choice, and better ones failed
			s.used = slices.IndexFunc(s.ways, func(w *way) bool { return w.device == real.Device })
			for i := range s.used {
				s.ways[i].works, s.ways[i].problem = false, SwitchSilent
			}
		}
		for _, w := range s.ways {
			w.see(links, s.v6, u.want.Addresses)
			w.judge(now, time.Duration(u.want.Failed)*time.Second, time.Duration(u.want.Return)*time.Second)
		}
		if next := choose(s.ways, s.used, s.last, now, u.want.Stay); next != s.used {
			if s.used >= 0 {
				u.record(s, next, now)
				s.last = now
			}
			s.used = next
		}
		if s.used >= 0 {
			u.route(s, real)
		}
		for _, w := range s.ways {
			u.ask(w, s.v6)
		}
	}
}

// see takes what the machine says about the device.
func (w *way) see(links []Link, v6 bool, addresses []netip.Addr) {
	w.carrier, w.gateway = false, netip.Addr{}
	i := slices.IndexFunc(links, func(l Link) bool { return l.Name == w.device })
	if i < 0 {
		return
	}
	w.carrier = links[i].Carrier
	for _, r := range links[i].Defaults {
		if !r.Ours && r.Gateway.Is6() == v6 {
			w.gateway = r.Gateway
			break
		}
	}
	var own []netip.Addr
	for _, p := range links[i].usable {
		if a := p.Addr(); a.Is6() == v6 && !a.IsLinkLocalUnicast() {
			own = append(own, a)
		}
	}
	if own != nil {
		w.own = own
	}
	if w.gateway.IsValid() && !slices.ContainsFunc(addresses, func(a netip.Addr) bool { return a.Is6() == v6 }) {
		w.ask([]netip.Addr{w.gateway})
	}
}

// route puts the default route on the uplink in use, when it is not there, and ends what was translated to the others.
func (u *uplinks) route(s *side, real Default) {
	w := s.ways[s.used]
	if !w.gateway.IsValid() || real.Device == w.device && real.Gateway == w.gateway {
		return
	}
	if err := u.sys.DefaultRoute(s.v6, w.device, w.gateway); err != nil {
		slog.Error("the default route was not moved", "device", w.device, "err", err)
		return // the next step tries again
	}
	for _, other := range s.ways {
		if other == w || real.Device != "" && other.device != real.Device {
			continue
		}
		for _, a := range other.own {
			if err := u.sys.ForgetTranslated(a); err != nil {
				slog.Warn("connections of the last uplink were not ended", "err", err)
			}
		}
	}
}

func (u *uplinks) record(s *side, next int, now time.Time) {
	from, to := s.ways[s.used], s.ways[next]
	x := Switch{At: now, IPv6: s.v6, From: from.id, To: to.id, Reason: from.problem}
	if from.problem == "" {
		x.Reason = SwitchReturn
	}
	if x.Reason == SwitchSilent {
		for _, t := range from.targets {
			x.Asked = append(x.Asked, t.address)
		}
	}
	slog.Info("another uplink is in use", "from", from.device, "to", to.device, "ipv6", s.v6, "reason", x.Reason)
	u.switches = append([]Switch{x}, u.switches[:min(len(u.switches), uplinkKept-1)]...)
	b, err := json.Marshal(u.switches)
	if err == nil {
		err = replace(u.file, b, 0o600)
	}
	if err != nil {
		slog.Error("the list of the uplink switches cannot be written", "err", err)
	}
}

// ask sends the questions of this second.
func (u *uplinks) ask(w *way, v6 bool) {
	fail := func(err error) {
		if err.Error() != w.complain {
			w.complain = err.Error()
			slog.Warn("an uplink cannot be asked", "device", w.device, "err", err)
		}
		if w.echoes != nil {
			w.echoes.Close()
			w.echoes = nil
		}
	}
	number := u.number
	for _, t := range w.targets {
		t.ask(number, u.now()) // one that cannot be sent is lost too
	}
	if !w.carrier || !w.gateway.IsValid() {
		if w.echoes != nil { // the device may be another one when it is back
			w.echoes.Close()
			w.echoes = nil
		}
		return
	}
	if w.echoes == nil {
		e, err := u.sys.Echoes(w.device, v6, func(from netip.Addr, number uint16) {
			u.mu.Lock()
			defer u.mu.Unlock()
			for _, t := range w.targets {
				if t.address == from {
					t.answer(number, u.now())
				}
			}
		})
		if err != nil {
			fail(err)
			return
		}
		w.echoes = e
	}
	var problem error
	for _, t := range w.targets {
		problem = errors.Join(problem, w.echoes.Send(t.address, number))
	}
	if problem != nil {
		fail(problem)
		return
	}
	w.complain = ""
}

func (u *uplinks) status() UplinksStatus {
	u.mu.Lock()
	defer u.mu.Unlock()
	st := UplinksStatus{Uplinks: []Uplink{}, Switches: slices.Clone(u.switches)}
	if st.Switches == nil {
		st.Switches = []Switch{}
	}
	if !u.want.Enabled {
		return st
	}
	now := u.now()
	for _, s := range u.sides {
		for n, w := range s.ways {
			f := &UplinkFamily{Gateway: w.gateway, Used: n == s.used, Works: w.works, Problem: w.problem, Since: w.since, Targets: []Target{}}
			for _, t := range w.targets {
				f.Targets = append(f.Targets, Target{t.address, now.Sub(t.last) < time.Duration(u.want.Failed)*time.Second, float64(t.delay.Microseconds()) / 1000, t.loss(now)})
			}
			i := slices.IndexFunc(st.Uplinks, func(x Uplink) bool { return x.ID == w.id })
			if i < 0 {
				i = len(st.Uplinks)
				st.Uplinks = append(st.Uplinks, Uplink{ID: w.id, Device: w.device})
			}
			if s.v6 {
				st.Uplinks[i].IPv6 = f
			} else {
				st.Uplinks[i].IPv4 = f
			}
		}
	}
	slices.SortStableFunc(st.Uplinks, func(a, b Uplink) int {
		return slices.Index(u.want.Interfaces, a.ID) - slices.Index(u.want.Interfaces, b.ID)
	})
	return st
}
