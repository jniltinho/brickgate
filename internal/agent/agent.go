// Package agent is the privileged process: it takes a whole typed configuration, renders every file by itself, puts it
// in use and, when the change could cut the administrator off, takes it back unless it is confirmed in time.
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"maps"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"brickgate/internal/clock"
	"brickgate/internal/fwlog"
	"brickgate/internal/ips"
	"brickgate/internal/model"
	"brickgate/internal/render"
)

var (
	// ErrWaiting refuses a change while another waits for its confirmation.
	ErrWaiting = errors.New("another change is waiting for confirmation")
	// ErrNotWaiting is a confirmation, or an undo, of a revision that does not wait for one.
	ErrNotWaiting = errors.New("this change is not waiting for confirmation: it was undone or confirmed before")
)

// System is what the agent does to the machine.
type System interface {
	Addresses() (render.Facts, error)     // facts without the counter
	Check(ruleset string) error           // changes nothing
	Load(ruleset string) error            // in one transaction
	Loaded() (counter uint8, _ error)     // of the ruleset in the kernel; 0 when there is none
	Counters() (map[string]uint64, error) // packets, by name, since the ruleset was loaded
	InUse(counter uint8) (bool, error)    // by a connection
	Forget(counter uint8) error           // ends the connections that an apply let in
	ForgetNetwork(netip.Prefix) error     // ends the connections of a network that is no longer behind a tunnel
	ForgetTranslated(to netip.Addr) error // ends the connections whose source was hidden behind an address

	DefaultRoute(v6 bool, device string, gateway netip.Addr) error                              // of the uplink in use, better than the others; no device: takes it away
	Echoes(device string, v6 bool, answer func(from netip.Addr, number uint16)) (Echoes, error) // pings that leave only through a device

	Files() (map[string]string, error)                          // of networkd, only those of BrickGate
	Network(files map[string]string, links []render.Link) error // replaces them, and waits for the fixed addresses
	Links() ([]Link, error)                                     // every device, for the console

	Settings(render.Machine) error                // name, clock and SSH server of the machine; nothing when they are already so
	Services(render.Services) error               // for names, addresses and time: checked, and running; all empty gives them back
	Idle(render.Services) []string                // which of the services do not run
	ForgetNames() error                           // the cache of the resolver
	Leases() ([]Lease, error)                     // of the DHCP server
	Synchronised() (bool, error)                  // the clock, with a time server
	Shell() (ShellStatus, error)                  // the SSH server now, and who may use it
	SetShellPassword(user, password string) error // of a user of the machine

	// WireGuard makes a device, or changes it; without a configuration takes it away
	WireGuard(device string, mtu int, config string, addresses []netip.Prefix) error
	Peers(device string) (map[string]Peer, error)     // that a device of WireGuard knows, by key
	OpenVPN(ctx context.Context, config string) error // runs the server until it ends or the context does
	IPsec(ctx context.Context, config string) error   // runs strongSwan until it ends or the context does
	Usage() (UsageService, error)                     // ntopng: its package, and whether its service runs
	PrepareUsage(options string) error                // stops it and forgets all it knew; with options its Redis starts again, empty
	StartUsage() error
	EngineVersion() (string, error)                                          // of brickgate-snort; empty: not installed; an error: not known now
	Engine(first int) EngineState                                            // that has the queues from this one
	StartEngine(first int, files map[string]string) error                    // does not wait until it is ready
	StopEngine(first int) error                                              // at once, and its files go away
	EngineEvents(first int) (ips.Batch, error)                               // those since the last time
	Queues() (map[int]Queue, error)                                          // that have an owner
	Generation() (uint32, error)                                             // of nftables: another one after each change of any table
	Inspect(ruleset string) error                                            // loads only this
	Probes(arrived func(queue int, bad bool, number uint16)) (Probes, error) // over the loopback
	// Offload turns on or off what joins packets of a device (0, 1, 2: TSO, GSO, GRO), and gives those that it changed
	Offload(device string, which []int, on bool) ([]int, error)
	Packages() (Packages, error)                                                                          // that have a newer version, as the lists of the machine say
	PackagesChanged() (changed, checked time.Time)                                                        // the lists or what is installed; and the daily check of Debian
	PlanUpdate(names []string) ([]Package, error)                                                         // what installing them would install; none: all
	StartUpdate(dir string, want Update) error                                                            // in a unit of its own, which writes its files there
	Updating() bool                                                                                       // that unit runs
	Capture(ctx context.Context, device, filter string, snap int, out io.Writer) (dropped int, err error) // until the context ends
	ClientKey(server string) (string, error)                                                              // a new key of tls-crypt-v2, wrapped with the file of the server
}

// saved is a configuration with what was rendered from it.
type saved struct {
	Revision   uint64            `json:"revision"`
	Counter    uint8             `json:"counter"`
	Document   *model.Document   `json:"document"`
	Ruleset    string            `json:"ruleset"`
	Files      map[string]string `json:"files"`                // of networkd, for the next boot
	Inspection string            `json:"inspection,omitempty"` // while the engine starts
}

// Status is what the agent has in use.
type Status struct {
	Revision  uint64    `json:"revision"`
	Waiting   bool      `json:"waiting"`   // for confirmation
	Since     time.Time `json:"since"`     // it waits; a confirmation comes over a connection made after it
	Remaining float64   `json:"remaining"` // seconds until it is undone
}

// Agent applies one configuration at a time.
type Agent struct {
	sys        System
	dir        string
	window     time.Duration
	accounts   *accounts // of the VPN
	vpns       []vpn     // all the kinds; those below are the ones that something asks by name
	openvpn    *openvpn
	wireguard  *wireguard
	names      *names
	lists      *lists
	sites      *sites
	ipsec      *ipsec
	wgSites    *wgSites
	tunneled   []netip.Prefix // the networks behind the tunnels in use
	usage      *usage
	captures   *captures
	updates    *updates
	uplinks    *uplinks
	inspection *inspection
	counts     counts
	now        func() time.Time
	adrift     atomic.Bool
	idle       atomic.Pointer[[]string]
	served     render.Services // what the programs were given last
	Log        *fwlog.Writer   // set before Serve; nil: no firewall log

	mu      sync.Mutex
	good    *saved // the last confirmed one, also on disk
	waiting *saved
	since   time.Time
	limit   time.Duration // for the confirmation of the waiting one
	timer   *time.Timer
}

// New restores the last confirmed configuration. A change that was waiting when the agent stopped is gone with it.
func New(sys System, dir string, window time.Duration) (*Agent, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	list, err := openAccounts(sys, dir)
	if err != nil {
		return nil, err
	}
	a := &Agent{sys: sys, dir: dir, window: window, accounts: list, openvpn: newOpenVPN(sys, dir, list), wireguard: newWireGuard(sys, dir, list), names: newNames(dir), lists: openLists(dir), sites: newSites(sys, dir), ipsec: newIPsec(sys, dir), usage: newUsage(sys), captures: newCaptures(sys, dir), updates: newUpdates(sys, dir), uplinks: newUplinks(sys, dir), inspection: newInspection(sys, dir), now: time.Now}
	a.wgSites = newWGSites(sys, dir, a.names)
	a.vpns = []vpn{a.openvpn, a.wireguard, a.sites, a.ipsec, a.wgSites}
	b, err := os.ReadFile(a.file())
	if errors.Is(err, os.ErrNotExist) {
		// a new firewall: the first configuration comes from the server. One that waited when the agent stopped is gone
		files, err := sys.Files()
		if err != nil {
			return nil, err
		}
		if n, err := sys.Loaded(); err != nil || n != 0 || len(files) > 0 {
			return a, a.empty()
		}
		return a, nil
	}
	if err != nil {
		return nil, err
	}
	s := &saved{}
	if err := json.Unmarshal(b, s); err != nil || s.Document == nil {
		// what is loaded stays, open to nobody new: the server has the configuration too, and sends it
		slog.Error("the last good configuration cannot be read", "file", a.file(), "err", err)
		return a, nil
	}
	was, err := sys.Loaded()
	if err != nil {
		return nil, err
	}
	a.good = s
	if err := a.restore(was, true); err != nil {
		return nil, err
	}
	return a, nil
}

func (a *Agent) file() string { return filepath.Join(a.dir, "last-good.json") }

// Status tells what is in use.
func (a *Agent) Status() Status {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.status()
}

func (a *Agent) status() Status {
	switch {
	case a.waiting != nil:
		return Status{a.waiting.Revision, true, a.since, max(0, (a.limit - time.Since(a.since)).Seconds())}
	case a.good != nil:
		return Status{Revision: a.good.Revision}
	}
	return Status{}
}

// Apply puts a configuration in use, or leaves everything as it was.
func (a *Agent) Apply(revision uint64, d *model.Document) (Status, error) {
	return a.apply(revision, d, false)
}

// ApplyHeld always waits for a confirmation, and longer: after a restore the administrator signs in again first.
func (a *Agent) ApplyHeld(revision uint64, d *model.Document) (Status, error) {
	return a.apply(revision, d, true)
}

func (a *Agent) apply(revision uint64, d *model.Document, held bool) (Status, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.waiting != nil {
		return a.status(), ErrWaiting
	}
	if err := d.Validate(); err != nil {
		return a.status(), err
	}
	if err := a.leased(d); err != nil {
		return a.status(), err
	}
	if err := a.wgSites.check(d); err != nil {
		return a.status(), err
	}
	facts, err := a.facts(d)
	if err != nil {
		return a.status(), err
	}
	if facts.Counter, err = a.counter(); err != nil {
		return a.status(), err
	}
	next := &saved{Revision: revision, Counter: facts.Counter, Document: d, Ruleset: render.Ruleset(d, facts, false)}
	if err := a.sys.Check(next.Ruleset); err != nil {
		return a.status(), err
	}
	risky := held || a.good != nil && a.risky(d, facts)
	err = a.enter(next, facts, false)
	if err == nil && !risky {
		err = a.save(next)
	}
	if err != nil {
		if a.good != nil {
			err = errors.Join(err, a.restore(next.Counter, false))
		} else { // a new firewall is again without a configuration
			err = errors.Join(err, a.empty())
		}
		return a.status(), err
	}
	if !risky {
		a.good = next
		return a.status(), nil
	}
	a.waiting, a.since, a.limit = next, time.Now(), a.window
	if held {
		a.limit *= 3
	}
	a.timer = time.AfterFunc(a.limit, func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.waiting == next {
			slog.Warn("the change was not confirmed in time", "revision", revision)
			a.undo()
		}
	})
	return a.status(), nil
}

// risky tells whether a change could cut the administrator off. The closed ruleset is what reaches the console and
// nothing else, so it differs exactly when access, anti-spoofing or an address that they use does. Who comes through the
// VPN also needs its port, and who comes by SSH a way to sign in.
func (a *Agent) risky(d *model.Document, f render.Facts) bool {
	vpn := func(d *model.Document) (out []any) {
		for _, o := range d.Objects {
			switch x := o.Data.(type) {
			case model.RemoteAccess, *model.VPNProfile, *model.Shell:
				out = append(out, o.ID, o.Data)
			case model.Tunnel: // it may be the way of whoever changes it, and a wrong key changes no rule
				if x.On() {
					out = append(out, o.ID, o.Data)
					var gateway model.ID
					switch x := x.(type) {
					case *model.IPsec:
						gateway = x.Gateway
					case *model.WireGuardSite:
						gateway = x.Gateway
					}
					if g := d.Index()[gateway]; g != nil { // its address is in another object
						out = append(out, g.Data)
					}
				}
			}
		}
		return
	}
	stops := func(d *model.Document) bool { // traffic, when the engine does not work
		x := d.Index()["ips"].Data.(*model.IPS)
		return x.Enabled && x.Failure == model.IPSStop
	}
	return stops(d) && !stops(a.good.Document) || render.Ruleset(d, f, true) != render.Ruleset(a.good.Document, f, true) ||
		render.VPNEntrance(d, f) != render.VPNEntrance(a.good.Document, f) ||
		!maps.Equal(render.Network(d, f), render.Network(a.good.Document, f)) ||
		!reflect.DeepEqual(vpn(d), vpn(a.good.Document))
}

// enter puts a configuration in use. While the network changes the ruleset is closed, so that no packet crosses a
// mixture of two configurations; again tells networkd to read files that did not change.
func (a *Agent) enter(s *saved, f render.Facts, again bool) error {
	settings := a.sys.Settings(render.Settings(s.Document))
	if settings != nil && s != a.good {
		return settings
	}
	a.lists.use(render.GuardOf(s.Document, f))
	files := render.Network(s.Document, f)
	have, err := a.sys.Files()
	if err != nil {
		return err
	}
	changed := !maps.Equal(files, have)
	if changed {
		if err := a.swap(render.Ruleset(s.Document, f, true)); err != nil {
			return err
		}
		// now nothing passes, so what was open to a network that no longer has a tunnel cannot go on in clear
		if err := a.leave(s.Document); err != nil {
			return err
		}
	}
	var problem error
	if changed || again {
		problem = a.sys.Network(files, render.Links(s.Document))
		if problem != nil && s != a.good {
			return problem
		}
		if now, err := a.facts(s.Document); err == nil {
			now.Counter = f.Counter
			f = now
			a.lists.use(render.GuardOf(s.Document, f))
		}
	}
	s.Files = files
	old := s.Ruleset
	s.Ruleset, s.Inspection = render.Ruleset(s.Document, f, false), ""
	if s.Document.Index()["ips"].Data.(*model.IPS).Enabled {
		s.Inspection = render.Inspection(s.Document, f, render.Queues{})
	}
	if err := a.load(s); err != nil {
		s.Ruleset = old // it is not in use, and will be tried again
		return err
	}
	a.served = render.ServicesOf(s.Document, f)
	if err := a.sys.Services(a.served); err != nil {
		if s != a.good {
			return err
		}
		slog.Error("a service of the last good configuration does not run", "err", err)
	}
	if settings != nil {
		slog.Error("the settings of the machine are not complete", "err", settings)
	}
	if problem != nil { // a card that does not answer must not close the firewall that was good
		slog.Error("the network of the last good configuration is not complete", "err", problem)
	}
	return nil
}

// leave ends the connections to the networks that are no longer behind a tunnel.
func (a *Agent) leave(d *model.Document) error {
	stay := render.Tunneled(d)
	for _, n := range a.tunneled {
		if !slices.Contains(stay, n) {
			if err := a.sys.ForgetNetwork(n); err != nil {
				return err
			}
		}
	}
	return nil
}

// facts are what the machine and the list of VPN accounts add to a configuration.
func (a *Agent) facts(d *model.Document) (render.Facts, error) {
	f, err := a.sys.Addresses()
	f.Accounts, f.Names = a.accounts.all().Addresses(d), a.names.addresses()
	if d.HasPeriods() {
		zone, bad := clock.Zone(d.Index()["system"].Data.(*model.System).TimeZone)
		if bad != nil {
			return f, unknownZone
		}
		f.Now = a.now().In(zone)
	}
	return f, err
}

// SetMembers replaces the VPN accounts, and renders the rules that name them.
func (a *Agent) SetMembers(in Members) error {
	if err := a.accounts.replace(in); err != nil {
		return err
	}
	for _, v := range a.vpns {
		if x, ok := v.(remoteAccess); ok {
			x.review()
		}
	}
	return a.Refresh()
}

// Close stops the VPN; the packet filter and the intrusion prevention stay.
func (a *Agent) Close() {
	for _, v := range a.vpns {
		v.use(nil, render.Facts{})
	}
	a.usage.close()
	a.uplinks.close()
	a.inspection.close()
}

// load puts a ruleset in the kernel and reads it back.
func (a *Agent) load(s *saved) error {
	if err := a.swap(s.Ruleset); err != nil {
		return err
	}
	if n, err := a.sys.Loaded(); err != nil {
		return err
	} else if n != s.Counter {
		return errors.New("the ruleset in the kernel is not the one that was loaded")
	}
	a.tunneled = render.Tunneled(s.Document)
	a.accounts.use(s.Document)
	facts, err := a.facts(s.Document)
	if err != nil {
		slog.Warn("the addresses for the IPsec connections and the network usage", "err", err)
	}
	for _, v := range a.vpns {
		v.use(s.Document, facts)
	}
	a.usage.use(s.Document, facts)
	a.uplinks.use(s.Document)
	a.inspection.use(s.Document, facts)
	return nil
}

// restore returns to the last confirmed configuration and ends the connections that the other one let in.
func (a *Agent) restore(undone uint8, again bool) error {
	facts, err := a.facts(a.good.Document) // of now
	if err == nil {
		facts.Counter = a.good.Counter
		err = a.enter(a.good, facts, again)
	}
	if err != nil {
		if err := a.load(a.good); err != nil {
			slog.Error("the last good configuration could not be restored", "revision", a.good.Revision, "err", err)
			return err
		}
	}
	return a.forget(undone)
}

// Refresh renders again when an address that another machine gives has changed, and each day for the periods of rules. It is not a new revision.
func (a *Agent) Refresh() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.good
	if a.waiting != nil {
		now = a.waiting
	}
	if now == nil {
		return nil
	}
	facts, err := a.facts(now.Document)
	if err != nil {
		return err
	}
	facts.Counter = now.Counter
	files, err := a.sys.Files()
	guarded := err == nil && a.lists.use(render.GuardOf(now.Document, facts)) && a.lists.fill(now.Ruleset) != ""
	if err != nil || !guarded && render.Ruleset(now.Document, facts, false) == now.Ruleset && render.ServicesOf(now.Document, facts) == a.served && inspectionKey(now.Document, facts) == a.inspection.inUse() && maps.Equal(files, render.Network(now.Document, facts)) {
		return err
	}
	slog.Info("the addresses or the date changed: rendering again", "revision", now.Revision)
	if err := a.enter(now, facts, false); err != nil || now != a.good {
		if err != nil {
			a.lists.use(nil) // so that the next time tries again
		}
		return err
	}
	return a.save(now) // for the next boot
}

// Watch refreshes until the context ends.
//
// shortcut: asks every 2 seconds instead of listening to netlink, change it when the delay matters
func (a *Agent) Watch(ctx context.Context) {
	last := ""
	tick := time.NewTicker(2 * time.Second)
	for n := 0; ; n++ {
		if n%30 == 0 {
			a.askClock()
		}
		if n%5 == 4 {
			a.askServices()
			a.wireguard.again()
			a.wgSites.again()
		}
		select {
		case <-ctx.Done():
			tick.Stop()
			return
		case <-tick.C:
		}
		text := ""
		if err := a.Refresh(); err != nil {
			text = err.Error()
		}
		if text != "" && text != last {
			slog.Error("a change of address could not be applied", "err", text)
		}
		last = text
	}
}

// askClock notes whether nothing keeps the clock right. When that is not known there is no warning.
func (a *Agent) askClock() {
	a.mu.Lock()
	matters := a.good != nil
	a.mu.Unlock()
	right := true
	if matters {
		if ok, err := a.sys.Synchronised(); err == nil {
			right = ok
		}
	}
	a.adrift.Store(!right)
}

// askServices finds the programs that ended by themselves: systemd starts them again, and that may not help.
func (a *Agent) askServices() {
	a.mu.Lock()
	served := a.served
	a.mu.Unlock()
	idle := a.sys.Idle(served)
	a.idle.Store(&idle)
}

func (a *Agent) forget(counter uint8) error {
	if counter == 0 || counter == a.good.Counter {
		return nil
	}
	return a.sys.Forget(counter)
}

// counter gives a number that no connection has, so that an undo ends only what its own apply let in.
func (a *Agent) counter() (uint8, error) {
	last := uint8(0)
	if a.good != nil {
		last = a.good.Counter
	}
	for i := 1; i <= 255; i++ {
		n := uint8((int(last)+i-1)%255 + 1)
		if a.good != nil && n == a.good.Counter {
			continue
		}
		used, err := a.sys.InUse(n)
		if err != nil {
			return 0, err
		}
		if !used {
			return n, nil
		}
	}
	return 0, errors.New("open connections hold every apply counter: try again when some of them end")
}

// Confirm makes a waiting change final.
func (a *Agent) Confirm(revision uint64) (Status, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.waiting == nil || a.waiting.Revision != revision {
		return a.status(), ErrNotWaiting
	}
	if err := a.save(a.waiting); err != nil {
		return a.status(), err // the time still runs
	}
	a.timer.Stop()
	a.good, a.waiting = a.waiting, nil
	return a.status(), nil
}

// Undo takes back a waiting change without waiting for the end of its time.
func (a *Agent) Undo(revision uint64) (Status, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.waiting == nil || a.waiting.Revision != revision {
		return a.status(), ErrNotWaiting
	}
	a.timer.Stop()
	err := a.undo()
	return a.status(), err
}

func (a *Agent) undo() error {
	counter := a.waiting.Counter
	a.waiting = nil
	if a.good == nil {
		return errors.Join(a.empty(), a.sys.Forget(counter))
	}
	return a.restore(counter, false)
}

// empty leaves the machine without a configuration.
func (a *Agent) empty() error {
	files, err := a.sys.Files()
	if err != nil || len(files) > 0 {
		err = errors.Join(err, a.sys.Network(map[string]string{}, nil))
	}
	a.uplinks.use(nil)
	a.inspection.use(nil, render.Facts{})
	a.Close()
	return errors.Join(err, a.sys.Settings(render.Machine{}), a.sys.Services(render.Services{}), a.swap(render.None))
}

// save writes the last good configuration: complete, or not at all.
func (a *Agent) save(s *saved) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err := replace(a.file(), b, 0o600); err != nil {
		return err
	}
	a.sites.forget(s.Document)
	return nil
}
