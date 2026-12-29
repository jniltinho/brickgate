package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"brickgate/internal/model"
	"brickgate/internal/render"
)

// ErrNoList refuses the networks of a list that no definition has.
var ErrNoList = errors.New("no address list of the configuration in use has this address")

// ErrListed refuses more networks than all the lists may have.
var ErrListed = fmt.Errorf("all the address lists together have more than %d networks", model.MostListed)

const showRefused = 50

// List is what the agent has of a published address list; the networks themselves stay here.
type List struct {
	At      time.Time      `json:"at"` // of the last fetch that was good
	Count   int            `json:"count"`
	Refused int            `json:"refused"` // networks that would hit the firewall, a private network or who reaches the console
	Some    []netip.Prefix `json:"some"`    // of the refused
	Added   int            `json:"added"`   // by the last fetch
	Removed int            `json:"removed"`
}

type stored struct {
	At             time.Time
	Networks       []netip.Prefix // sorted, each once
	Added, Removed int
}

// lists keeps the last good content of each list, by its address, for the next start.
type lists struct {
	file string

	mu    sync.Mutex
	known map[string]stored
	guard render.Guard
}

func openLists(dir string) *lists {
	l := &lists{file: filepath.Join(dir, "lists.json"), known: map[string]stored{}}
	b, err := os.ReadFile(l.file)
	if errors.Is(err, os.ErrNotExist) {
		return l
	}
	n := 0
	if err == nil {
		err = json.Unmarshal(b, &l.known)
	}
	for _, x := range l.known {
		n += len(x.Networks)
		if slices.ContainsFunc(x.Networks, func(p netip.Prefix) bool { return !p.IsValid() || p != p.Masked() }) {
			err = errors.Join(err, errors.New("a network that is none"))
		}
	}
	if err != nil || n > model.MostListed {
		slog.Error("the stored address lists cannot be used: they are empty until they are fetched again", "err", err, "networks", n)
		l.known = map[string]stored{}
	}
	return l
}

// use sets what no list may touch, and tells whether that changed.
func (l *lists) use(g render.Guard) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if slices.Equal(g, l.guard) {
		return false
	}
	l.guard = g
	return true
}

// fill is the content of the sets that a ruleset declares, to be loaded in one transaction with it.
func (l *lists) fill(ruleset string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	var b strings.Builder
	for url, x := range l.known {
		text, _ := render.Elements(ruleset, url, x.Networks, l.guard)
		b.WriteString(text)
	}
	return b.String()
}

func (l *lists) status() map[string]List {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := map[string]List{}
	for url, x := range l.known {
		_, left := render.Elements("", url, x.Networks, l.guard)
		out[url] = List{At: x.At, Count: len(x.Networks), Refused: len(left), Some: slices.Clone(left[:min(len(left), showRefused)]), Added: x.Added, Removed: x.Removed}
	}
	return out
}

// published are the addresses of the lists of a configuration.
func published(d *model.Document) map[string]bool {
	out := map[string]bool{}
	for _, o := range d.Objects {
		if x, ok := o.Data.(*model.AddressList); ok && x.Source() != "" {
			out[x.Source()] = true
		}
	}
	return out
}

// Lists tells what each published list has.
func (a *Agent) Lists() map[string]List { return a.lists.status() }

// SetList replaces the networks of a published list, without touching the rules. When it fails those of before stay.
func (a *Agent) SetList(url string, in []netip.Prefix) (List, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.good
	wanted := map[string]bool{}
	if a.good != nil {
		wanted = published(a.good.Document)
	}
	if a.waiting != nil { // it may be undone: the lists of both stay
		now = a.waiting
		for u := range published(a.waiting.Document) {
			wanted[u] = true
		}
	}
	if !wanted[url] {
		return List{}, ErrNoList
	}
	next := slices.Clone(in)
	for i, p := range next {
		if !p.IsValid() || p.Addr().Is4In6() || p.Addr().Zone() != "" {
			return List{}, model.Issues{{Message: "not an address"}}
		}
		next[i] = p.Masked()
	}
	slices.SortFunc(next, netip.Prefix.Compare)
	next = slices.Compact(next)
	if len(next) == 0 {
		return List{}, model.Issues{{Message: "at least one is needed"}}
	}

	l := a.lists
	l.mu.Lock()
	known := map[string]stored{}
	n := len(next)
	for u, x := range l.known {
		if wanted[u] && u != url {
			known[u] = x
			n += len(x.Networks)
		}
	}
	if n > model.MostListed {
		l.mu.Unlock()
		return List{}, ErrListed
	}
	before := l.known
	x := stored{At: a.now(), Networks: next}
	x.Added, x.Removed = differ(before[url].Networks, next)
	known[url] = x
	l.known = known
	l.mu.Unlock()

	if x.Added+x.Removed > 0 && strings.Contains(now.Ruleset, "@"+render.SetName(url, false)+" ") {
		if err := a.swap(now.Ruleset); err != nil {
			l.mu.Lock()
			l.known = before
			l.mu.Unlock()
			return List{}, err
		}
	}
	l.mu.Lock()
	b, err := json.Marshal(known)
	l.mu.Unlock()
	if err == nil {
		err = replace(l.file, b, 0o600)
	}
	if err != nil {
		slog.Error("the address lists are in use, but not kept for the next start", "err", err)
	}
	return l.status()[url], nil
}

// differ counts what came and what went between two sorted lists.
func differ(was, now []netip.Prefix) (added, removed int) {
	for len(was) > 0 && len(now) > 0 {
		switch c := was[0].Compare(now[0]); {
		case c == 0:
			was, now = was[1:], now[1:]
		case c < 0:
			removed, was = removed+1, was[1:]
		default:
			added, now = added+1, now[1:]
		}
	}
	return added + len(now), removed + len(was)
}
