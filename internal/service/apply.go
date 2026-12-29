package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/netip"
	"slices"
	"time"

	"brickgate/internal/agent"
	"brickgate/internal/model"
	"brickgate/internal/render"
	"brickgate/internal/store"
)

// Agent is the privileged process, or its double in a test.
type Agent interface {
	Status() (agent.Status, error)
	Apply(revision uint64, d *model.Document) (agent.Status, error)
	ApplyHeld(revision uint64, d *model.Document) (agent.Status, error)
	Confirm(revision uint64) (agent.Status, error)
	Undo(revision uint64) (agent.Status, error)
	Links() ([]agent.Link, error)
	Traffic() (agent.Traffic, error)
	Names() (map[string]agent.Name, error)
	Leases() ([]agent.Lease, error)
	ForgetNames() error
	Captured() (agent.CaptureStatus, error)
	StartCapture(agent.Capture) (agent.CaptureStatus, error)
	StopCapture() (agent.CaptureStatus, error)
	Updates() (agent.UpdateStatus, error)
	StartUpdate(agent.Update) (agent.UpdateStatus, error)
	UpdateOutput(after int64) (string, error)
	CaptureFile(from, to int64) (io.ReadCloser, int64, error)
	SetMembers(agent.Members) error
	VPN(seen uint64) (agent.VPNStatus, error)
	WireGuard() (agent.WireGuardStatus, error)
	EndConnection(id uint64) error
	Sites() ([]agent.SiteStatus, error)
	Usage() (agent.UsageStatus, error)
	Uplinks() (agent.UplinksStatus, error)
	Lists() (map[string]agent.List, error)
	SetList(url string, networks []netip.Prefix) (agent.List, error)
	IPS(seen uint64) (agent.IPSStatus, error)
	SetIPSRules(agent.IPSFile) error
	AcceptIPSRules() error
	RetryIPS() error
	IssueSite(id model.ID) (string, error)
	InstallSite(id model.ID, text string) error
	SetSiteKey(id model.ID, key string) error
	RestartSite(id model.ID) error
	Shell() (agent.ShellStatus, error)
	SetShellPassword(user, password string) error
	IssueClientFile(account model.ID) (*agent.ClientFile, error)
}

// ErrOldConnection refuses a confirmation that proves nothing: its connection was open before the change.
var ErrOldConnection = errors.New("this connection is older than the change: confirm over a new one")

// Waiting is a change that is undone unless it is confirmed.
type Waiting struct {
	Revision  uint64  `json:"revision"`
	Author    string  `json:"author"`
	Remaining float64 `json:"remaining"` // seconds, so that the clocks may differ
	since     time.Time
}

// busy is store.ErrPending with who and how long.
type busy struct{ w Waiting }

func (b busy) Error() string {
	return fmt.Sprintf("a change of %s is waiting for confirmation: %d seconds left", b.w.Author, int(math.Ceil(b.w.Remaining)))
}
func (busy) Is(target error) bool { return target == store.ErrPending }

// Join does Start until the agent answers. At a boot both begin at once, and an agent that lost its files keeps the whole
// firewall closed until the configuration comes from here.
func (s *Service) Join(ctx context.Context) {
	for first := true; ; first = false {
		err := s.Start()
		absent := errors.Is(err, agent.ErrAbsent) || errors.Is(err, agent.ErrLost)
		if err != nil && (first || !absent) {
			slog.Error("the agent and the database could not be brought together", "err", err) // the console shows it at the first change
		}
		if !absent {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

// Start brings database and agent together after a start of either.
func (s *Service) Start() error {
	if s.Agent == nil {
		return nil
	}
	s.changing.Lock()
	defer s.changing.Unlock()
	if _, err := s.reconcile(); err != nil {
		return err
	}
	if err := s.sendMembers(); err != nil {
		return err
	}
	d, r, err := s.Store.Current()
	if err != nil || r.Number == 0 || r.State != store.Active {
		return err
	}
	st, err := s.Agent.Status()
	if err != nil || st.Revision == r.Number {
		return err
	}
	if st.Revision == 0 { // a new agent, or one that lost its files
		_, err = s.Agent.Apply(r.Number, d)
		return err
	}
	slog.Warn("the agent has another revision in use than the database: save any change to bring them together", "agent", st.Revision, "database", r.Number)
	return nil
}

// reconcile records what became of a pending revision. The agent knows it, and its answer wins.
func (s *Service) reconcile() (*Waiting, error) {
	_, r, err := s.Store.Current()
	if err != nil || r.State != store.Pending {
		return nil, err
	}
	if s.Agent == nil { // the settings no longer name one
		return nil, s.Store.Finish(r.Number, store.Undone)
	}
	st, err := s.Agent.Status()
	switch {
	case err != nil:
		return nil, err
	case st.Revision != r.Number:
		if err := s.Store.Finish(r.Number, store.Undone); err != nil {
			return nil, err
		}
		s.happened("undone", "/management/changelog", undoneText)
		return nil, nil
	case !st.Waiting:
		return nil, s.Store.Finish(r.Number, store.Active)
	}
	return &Waiting{r.Number, r.Author, st.Remaining, st.Since}, nil
}

// Current is the configuration with the change that waits, if one does.
func (s *Service) Current() (*model.Document, store.Revision, *Waiting, error) {
	s.changing.Lock()
	defer s.changing.Unlock()
	w, err := s.reconcile()
	if errors.Is(err, agent.ErrAbsent) || errors.Is(err, agent.ErrLost) {
		err = nil // without the agent the configuration can still be read
	}
	if err != nil {
		return nil, store.Revision{}, nil, err
	}
	d, r, err := s.Store.Current()
	return d, r, w, err
}

// Change edits the configuration and puts it in use. A risky change comes back pending: Confirm makes it final.
func (s *Service) Change(author, source string, edit func(*model.Document) error) (store.Revision, error) {
	return s.change(false, author, source, edit)
}

// ChangeHeld waits for a confirmation in any case, also as the first configuration of a machine.
func (s *Service) ChangeHeld(author, source string, edit func(*model.Document) error) (store.Revision, error) {
	return s.change(true, author, source, edit)
}

func (s *Service) change(held bool, author, source string, edit func(*model.Document) error) (store.Revision, error) {
	return s.apply(held, func() (store.Revision, error) {
		return s.Store.Change(author, source, func(d *model.Document) error {
			from := d.Index()["ips"].Data.(*model.IPS).From()
			if err := edit(d); err != nil {
				return err
			}
			return errors.Join(s.accountsExist(d), s.codeExists(from, d))
		})
	})
}

// Restore returns to an earlier revision.
func (s *Service) Restore(author, source string, number uint64) (store.Revision, error) {
	return s.apply(false, func() (store.Revision, error) {
		d, err := s.Store.Document(number)
		if err != nil {
			return store.Revision{}, err
		}
		if err := s.accountsExist(d); err != nil {
			return store.Revision{}, err
		}
		return s.Store.Restore(author, source, number)
	})
}

func (s *Service) apply(held bool, write func() (store.Revision, error)) (store.Revision, error) {
	s.changing.Lock()
	defer s.changing.Unlock()
	if w, err := s.reconcile(); err != nil {
		return store.Revision{}, err
	} else if w != nil {
		return store.Revision{}, busy{*w}
	}
	r, err := write()
	if err != nil || r.State != store.Pending {
		return r, err
	}
	if s.Agent != nil {
		d, err := s.Store.Document(r.Number)
		if err != nil {
			return r, err
		}
		apply := s.Agent.Apply
		if held {
			apply = s.Agent.ApplyHeld
		}
		st, err := apply(r.Number, d)
		if errors.Is(err, agent.ErrLost) {
			return r, err // stays pending until the agent tells
		}
		if err != nil {
			return r, errors.Join(err, s.Store.Finish(r.Number, store.Undone))
		}
		if st.Waiting {
			return r, nil
		}
	}
	r.State = store.Active
	return r, s.Store.Finish(r.Number, store.Active)
}

// Confirm makes a waiting change final. The time is when the connection of the request was accepted.
func (s *Service) Confirm(number uint64, accepted time.Time) error {
	s.changing.Lock()
	defer s.changing.Unlock()
	w, err := s.reconcile()
	if err != nil {
		return err
	}
	if w == nil || w.Revision != number {
		return agent.ErrNotWaiting
	}
	if !accepted.After(w.since) {
		return ErrOldConnection
	}
	if _, err := s.Agent.Confirm(number); err != nil {
		return err
	}
	return s.Store.Finish(number, store.Active)
}

// Undo takes back a waiting change at once.
func (s *Service) Undo(number uint64) error {
	s.changing.Lock()
	defer s.changing.Unlock()
	if w, err := s.reconcile(); err != nil {
		return err
	} else if w == nil || w.Revision != number {
		return agent.ErrNotWaiting
	}
	if _, err := s.Agent.Undo(number); err != nil {
		return err
	}
	return s.Store.Finish(number, store.Undone)
}

// Links lists the network devices of the firewall; none without an agent.
func (s *Service) Links() ([]agent.Link, error) {
	if s.Agent == nil {
		return []agent.Link{}, nil
	}
	return s.Agent.Links()
}

// Allowed says whether an address may use the console. The machine itself always may.
func (s *Service) Allowed(a netip.Addr) (bool, error) {
	if a = a.Unmap(); a.IsLoopback() {
		return true, nil
	}
	d, _, err := s.Store.Current()
	if err != nil {
		return false, err
	}
	return s.AllowedBy(d, a)
}

// AllowedBy says it for a configuration that may not be in use yet.
func (s *Service) AllowedBy(d *model.Document, a netip.Addr) (bool, error) {
	if a = a.Unmap(); a.IsLoopback() {
		return true, nil
	}
	networks := d.Index()["console"].Data.(*model.Console).Networks
	accounts, err := s.accessAddresses(d)
	if err != nil {
		return false, err
	}
	if render.Within(d, render.Facts{Accounts: accounts}, a, networks...) {
		return true, nil
	}
	if s.Agent == nil || !slices.ContainsFunc(networks, func(id model.ID) bool { _, _, _, own := id.Own(); return own }) {
		return false, nil
	}
	f, err := s.linkFacts() // the network of an interface may come from a lease
	return err == nil && render.Within(d, f, a, networks...), err
}

func (s *Service) linkFacts() (render.Facts, error) {
	links, err := s.Agent.Links()
	f := render.Facts{Addresses: map[string][]netip.Prefix{}}
	for _, l := range links {
		f.Addresses[l.Name] = l.Addresses
	}
	return f, err
}
