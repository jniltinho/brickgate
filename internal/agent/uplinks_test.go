package agent

import (
	"net/netip"
	"slices"
	"testing"
	"time"

	"brickgate/internal/model"
)

// providers are two links to the Internet with a clock of their own.
type providers struct {
	*machine
	t      *testing.T
	u      *uplinks
	at     time.Time
	second int
	// what is dead now: a device, "device address", or a "device%n" that loses one question of n
	dead  map[string]bool
	every map[string]int
	used  map[bool]string
	defs  map[string][]Default
	plug  map[string]bool // without a cable
}

func newProviders(t *testing.T, want model.Uplinks) (*providers, *model.Document) {
	p := &providers{machine: &machine{}, t: t, at: time.Unix(1e9, 0), dead: map[string]bool{}, every: map[string]int{}, used: map[bool]string{}, plug: map[string]bool{},
		defs: map[string][]Default{
			"one": {{Device: "one", Gateway: netip.MustParseAddr("192.0.2.1")}, {Device: "one", Gateway: netip.MustParseAddr("fe80::1")}},
			"two": {{Device: "two", Gateway: netip.MustParseAddr("198.51.100.1")}, {Device: "two", Gateway: netip.MustParseAddr("fe80::1")}}}}
	d := document(t, "10.0.0.0/24")
	outside := model.Addressing{Mode: model.ModeDHCP, DefaultRoute: true}
	for _, name := range []string{"one", "two"} {
		o := card(model.ID(name), name)
		x := o.Data.(*model.Interface)
		x.Enabled, x.IPv4, x.IPv6 = true, outside, outside
		d.Objects = append(d.Objects, o)
	}
	*d.Index()["uplinks"].Data.(*model.Uplinks) = want
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	p.start(t.TempDir(), d)
	return p, d
}

// start is a new agent; the watch is driven by the test and not by its own loop.
func (p *providers) start(dir string, d *model.Document) {
	p.u = newUplinks(p, dir)
	p.u.now = func() time.Time { return p.at }
	p.u.stop = func() {}
	p.u.use(d)
}

func (p *providers) Links() (out []Link, _ error) {
	for i, name := range []string{"one", "two"} {
		l := Link{Name: name, Carrier: !p.plug[name], Defaults: slices.Clone(p.defs[name]),
			usable: []netip.Prefix{netip.MustParsePrefix([]string{"192.0.2.9/24", "198.51.100.9/24"}[i])}}
		for v6, device := range p.used {
			if device == name {
				g := netip.MustParseAddr([]string{"192.0.2.1", "198.51.100.1"}[i])
				if v6 {
					g = netip.MustParseAddr("fe80::1")
				}
				l.Defaults = append([]Default{{name, g, true}}, l.Defaults...)
			}
		}
		out = append(out, l)
	}
	return out, nil
}

func (p *providers) DefaultRoute(v6 bool, device string, _ netip.Addr) error {
	p.used[v6] = device
	return nil
}

type wire struct {
	p      *providers
	device string
	answer func(netip.Addr, uint16)
}

func (p *providers) Echoes(device string, _ bool, answer func(netip.Addr, uint16)) (Echoes, error) {
	return wire{p, device, answer}, nil
}
func (w wire) Close() error { return nil }
func (w wire) Send(to netip.Addr, number uint16) error {
	n := w.p.every[w.device]
	if w.p.dead[w.device] || w.p.dead[w.device+" "+to.String()] || n > 0 && int(number)%n == 0 {
		return nil
	}
	w.p.echoes = append(w.p.echoes, func() { w.answer(to, number) })
	return nil
}

// pass lets seconds go by, and tells after how many the IPv4 route was on a device; -1: never.
func (p *providers) pass(seconds int, device string) int {
	found := -1
	for i := range seconds {
		p.u.step()
		if p.used[false] == device && found < 0 {
			found = i
		}
		p.at = p.at.Add(10 * time.Millisecond)
		for _, f := range p.echoes {
			f()
		}
		p.echoes = nil
		p.at = p.at.Add(990 * time.Millisecond)
	}
	return found
}

func hosts(list ...string) (out []netip.Addr) {
	for _, a := range list {
		out = append(out, netip.MustParseAddr(a))
	}
	return
}

func TestUplinkSwitch(t *testing.T) {
	asked := hosts("203.0.113.1", "203.0.113.2", "2001:db8::1")
	want := model.Uplinks{Enabled: true, Interfaces: []model.ID{"one", "two"}, Addresses: asked, Failed: 5, Return: 60}
	p, d := newProviders(t, want)

	if p.pass(100, "two") >= 0 || p.used[false] != "one" || p.used[true] != "one" {
		t.Fatalf("the first one works, and is in use: %v", p.used)
	}
	st := p.u.status()
	if f := st.Uplinks[0].IPv4; len(st.Uplinks) != 2 || !f.Used || !f.Works || len(f.Targets) != 2 || f.Targets[0].Delay != 10 || f.Targets[0].Loss != 0 || st.Uplinks[1].IPv4.Used {
		t.Errorf("status: %+v, %+v", st.Uplinks, f)
	}

	p.dead["one 203.0.113.1"] = true
	if p.pass(30, "two") >= 0 {
		t.Fatal("one of two addresses is away: nothing changes")
	}
	if x := p.u.status().Uplinks[0].IPv4.Targets[0]; x.Answers || x.Loss < 40 || x.Loss > 60 {
		t.Errorf("the address that is away: %+v", x)
	}
	p.hidden = nil
	p.dead["one 203.0.113.2"] = true
	if n := p.pass(20, "two"); n < 4 || n > 6 {
		t.Fatalf("it switched after %d seconds", n)
	}
	if p.used[true] != "one" {
		t.Error("IPv6 works and stays")
	}
	if !slices.Equal(p.hidden, hosts("192.0.2.9")) {
		t.Errorf("ended were those of %v", p.hidden)
	}
	s := p.u.status().Switches
	if len(s) != 1 || s[0].From != "one" || s[0].To != "two" || s[0].IPv6 || s[0].Reason != SwitchSilent || !slices.Equal(s[0].Asked, asked[:2]) {
		t.Errorf("the list: %+v", s)
	}

	// a break starts the time of the return again
	clear(p.dead)
	if p.pass(40, "one") >= 0 {
		t.Fatal("it returned too early")
	}
	p.dead["one 203.0.113.1"], p.dead["one 203.0.113.2"] = true, true
	p.pass(8, "")
	clear(p.dead)
	if n := p.pass(90, "one"); n < 58 || n > 63 {
		t.Fatalf("it returned after %d seconds", n)
	}
	if s := p.u.status().Switches; len(s) != 2 || s[0].Reason != SwitchReturn {
		t.Errorf("the list: %+v", s)
	}

	// the cable is known at once, but two switches have 30 seconds between them
	p.pass(10, "")
	p.plug["one"] = true
	if n := p.pass(40, "two"); n != 0 {
		t.Fatalf("without a cable it switched after %d seconds", n)
	}
	p.plug["one"], p.every["one"] = false, 3
	if p.pass(200, "one") >= 0 {
		t.Fatal("it returned to an uplink that loses a third")
	}

	// a new agent finds the choice, and the list
	dir := t.TempDir()
	p.u.file = dir + "/uplinks.json"
	clear(p.every)
	p.dead["one"], p.dead["two"] = true, false
	p.pass(3, "")
	p.u.record(p.u.sides[0], 0, p.at)
	p.start(dir, d)
	if p.pass(20, "one") >= 0 {
		t.Fatal("a new agent went back to an uplink that is dead")
	}
	if s := p.u.status().Switches; len(s) != 5 {
		t.Errorf("the list after a start: %+v", s)
	}

	// nothing answers anywhere: the first with a cable. Then the one that answers, however short
	p.dead["two"] = true
	if n := p.pass(40, "one"); n < 0 {
		t.Fatal("with nothing that works the first one is used")
	}
	delete(p.dead, "two")
	if n := p.pass(20, "two"); n < 0 || n > 3 {
		t.Fatalf("the only one that answers is used after %d seconds", n)
	}

	// without the watch there is no route of ours
	d.Index()["uplinks"].Data.(*model.Uplinks).Enabled = false
	p.u.use(d)
	if p.used[false] != "" || p.used[true] != "" || len(p.u.status().Uplinks) != 0 {
		t.Errorf("routes that stay: %v", p.used)
	}
}

func TestUplinkCalm(t *testing.T) {
	p, _ := newProviders(t, model.Uplinks{Enabled: true, Interfaces: []model.ID{"one", "two"}, Failed: 2, Return: 10})
	p.pass(5, "")
	if x := p.u.status().Uplinks[1].IPv4.Targets; len(x) != 1 || x[0].Address != netip.MustParseAddr("198.51.100.1") {
		t.Fatalf("without an address its gateway is asked: %+v", x)
	}
	// each goes away and comes back, all the time
	for i := range 60 {
		p.dead["one"], p.dead["two"] = i%2 == 0, i%2 == 1
		p.pass(12, "")
	}
	s := p.u.status().Switches
	for i, x := range s[:len(s)-1] {
		if x.IPv6 == s[i+1].IPv6 && x.At.Sub(s[i+1].At) < uplinkCalm {
			t.Fatalf("two switches in %v", x.At.Sub(s[i+1].At))
		}
	}
	if len(s) < 10 {
		t.Errorf("only %d switches", len(s))
	}
}

func TestUplinkStay(t *testing.T) {
	p, _ := newProviders(t, model.Uplinks{Enabled: true, Interfaces: []model.ID{"one", "two"}, Failed: 5, Return: 60, Stay: true})
	p.pass(40, "")
	// networkd takes the route away for a moment
	routes := p.defs["one"]
	p.defs["one"] = nil
	p.used = map[bool]string{}
	p.pass(2, "")
	p.defs["one"] = routes
	if p.pass(2, "one") < 0 || len(p.u.status().Switches) != 0 {
		t.Fatal("a route that is away for a moment is no failure")
	}
	p.defs["one"] = nil
	p.used = map[bool]string{}
	if p.pass(10, "two") < 0 || p.u.status().Switches[0].Reason != SwitchGateway {
		t.Fatalf("without a gateway: %+v", p.u.status().Switches)
	}
	p.defs["one"] = routes
	if p.pass(200, "one") >= 0 {
		t.Error("it stays while the second one works")
	}
	p.dead["two"] = true
	if p.pass(10, "one") < 0 {
		t.Error("the second one failed")
	}
}
