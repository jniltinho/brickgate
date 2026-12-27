// Package agent is the privileged process: it takes a whole typed configuration, renders every file by itself, puts it
// in use and, when the change could cut the administrator off, takes it back unless it is confirmed in time.
package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"time"

	"go-astaro/internal/model"
	"go-astaro/internal/render"
)

var (
	// ErrWaiting refuses a change while another waits for its confirmation.
	ErrWaiting = errors.New("another change is waiting for confirmation")
	// ErrNotWaiting is a confirmation, or an undo, of a revision that does not wait for one.
	ErrNotWaiting = errors.New("this change is not waiting for confirmation: it was undone or confirmed before")
)

// System is what the agent does to the machine.
type System interface {
	Addresses() (render.Facts, error)  // facts without the counter
	Check(ruleset string) error        // changes nothing
	Load(ruleset string) error         // in one transaction
	Loaded() (counter uint8, _ error)  // of the ruleset in the kernel; 0 when there is none
	InUse(counter uint8) (bool, error) // by a connection
	Forget(counter uint8) error        // ends the connections that an apply let in
}

// saved is a configuration with what was rendered from it.
type saved struct {
	Revision uint64          `json:"revision"`
	Counter  uint8           `json:"counter"`
	Document *model.Document `json:"document"`
	Ruleset  string          `json:"ruleset"`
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
	sys    System
	dir    string
	window time.Duration

	mu      sync.Mutex
	good    *saved // the last confirmed one, also on disk
	waiting *saved
	since   time.Time
	timer   *time.Timer
}

// New restores the last confirmed configuration. A change that was waiting when the agent stopped is gone with it.
func New(sys System, dir string, window time.Duration) (*Agent, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	a := &Agent{sys: sys, dir: dir, window: window}
	b, err := os.ReadFile(a.file())
	if errors.Is(err, os.ErrNotExist) {
		return a, nil // a new firewall: the first configuration comes from the server
	}
	if err != nil {
		return nil, err
	}
	s := &saved{}
	if err := json.Unmarshal(b, s); err != nil {
		return nil, fmt.Errorf("%s: %w", a.file(), err)
	}
	was, err := sys.Loaded()
	if err != nil {
		return nil, err
	}
	a.good = s
	if err := a.restore(was); err != nil {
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
		return Status{a.waiting.Revision, true, a.since, max(0, (a.window - time.Since(a.since)).Seconds())}
	case a.good != nil:
		return Status{Revision: a.good.Revision}
	}
	return Status{}
}

// Apply puts a configuration in use, or leaves everything as it was.
//
// shortcut: only the ruleset is applied; interfaces and routes are stored and waited for, and get to the system with the
// networkd files (tasks 5.1 and 5.2).
func (a *Agent) Apply(revision uint64, d *model.Document) (Status, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.waiting != nil {
		return a.status(), ErrWaiting
	}
	if err := d.Validate(); err != nil {
		return a.status(), err
	}
	facts, err := a.sys.Addresses()
	if err != nil {
		return a.status(), err
	}
	if facts.Counter, err = a.counter(); err != nil {
		return a.status(), err
	}
	next := &saved{revision, facts.Counter, d, render.Ruleset(d, facts, false)}
	if err := a.sys.Check(next.Ruleset); err != nil {
		return a.status(), err
	}
	err = a.load(next)
	risky := a.good != nil && a.risky(d, facts)
	if err == nil && !risky {
		err = a.save(next)
	}
	if err != nil {
		if a.good != nil {
			err = errors.Join(err, a.restore(next.Counter))
		}
		return a.status(), err
	}
	if !risky {
		a.good = next
		return a.status(), nil
	}
	a.waiting, a.since = next, time.Now()
	a.timer = time.AfterFunc(a.window, func() {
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
// nothing else, so it differs exactly when access, anti-spoofing or an address that they use does.
func (a *Agent) risky(d *model.Document, f render.Facts) bool {
	network := func(d *model.Document) (out []any) {
		for _, o := range d.Objects {
			switch o.Data.(type) {
			case *model.Interface, *model.Route, *model.VPN, *model.VPNProfile:
				out = append(out, o.ID, o.Data)
			}
		}
		return
	}
	return render.Ruleset(d, f, true) != render.Ruleset(a.good.Document, f, true) || !reflect.DeepEqual(network(d), network(a.good.Document))
}

// load puts a ruleset in the kernel and reads it back.
func (a *Agent) load(s *saved) error {
	if err := a.sys.Load(s.Ruleset); err != nil {
		return err
	}
	if n, err := a.sys.Loaded(); err != nil {
		return err
	} else if n != s.Counter {
		return errors.New("the ruleset in the kernel is not the one that was loaded")
	}
	return nil
}

// restore returns to the last confirmed configuration and ends the connections that the other one let in.
func (a *Agent) restore(undone uint8) error {
	// with the addresses of now; as it was saved, if that fails
	if facts, err := a.sys.Addresses(); err == nil {
		facts.Counter = a.good.Counter
		fresh := *a.good
		fresh.Ruleset = render.Ruleset(a.good.Document, facts, false)
		if a.load(&fresh) == nil {
			return a.forget(undone)
		}
	}
	if err := a.load(a.good); err != nil {
		slog.Error("the last good configuration could not be restored", "revision", a.good.Revision, "err", err)
		return err
	}
	return a.forget(undone)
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
	return a.restore(counter)
}

// save writes the last good configuration: complete, or not at all.
func (a *Agent) save(s *saved) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(a.dir, "last-good-*.tmp") // 0600
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // gone after the rename
	_, err = f.Write(b)
	err = errors.Join(err, f.Sync(), f.Close())
	if err == nil {
		err = os.Rename(f.Name(), a.file())
	}
	if err != nil {
		return err
	}
	dir, err := os.Open(a.dir)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}
