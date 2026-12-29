package service

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"strings"
	"sync"
	"time"

	"brickgate/internal/agent"
	"brickgate/internal/fetch"
	"brickgate/internal/model"
)

const (
	largestList = 20 << 20
	listRetry   = 15 * time.Minute // after a failure, unless the list is fetched more often
)

// ErrNoList is an address list that is not there, or whose networks were typed.
var ErrNoList = errors.New("this address list does not exist, or is not fetched")

// ListFailure is what went wrong at the server of a list.
type ListFailure struct{ error }

type listTry struct {
	at      time.Time
	problem string
	since   time.Time // when it began to fail
}

type listFetch struct {
	one sync.Mutex // fetch at a time

	mu    sync.Mutex
	tries map[string]listTry // by address
}

// ListState is a published address list as it is now.
type ListState struct {
	ID model.ID `json:"id"`
	agent.List
	Problem string     `json:"problem,omitempty"`
	Since   *time.Time `json:"since,omitempty"`
	Next    time.Time  `json:"next"`
}

// parseList reads one address or network of each line, with a comment after # or ;. Bad are the lines with something else.
func parseList(b []byte) (list []netip.Prefix, bad int, err error) {
	lines := bufio.NewScanner(bytes.NewReader(b))
	for lines.Scan() {
		text := lines.Text()
		if i := strings.IndexAny(text, "#;"); i >= 0 {
			text = text[:i]
		}
		if text = strings.TrimSpace(strings.TrimPrefix(text, "\ufeff")); text == "" {
			continue
		}
		if p, ok := model.ParseListed(text); !ok {
			bad++
		} else if len(list) == model.MostListed {
			return nil, 0, fmt.Errorf("it has more than %d lines", model.MostListed)
		} else {
			list = append(list, p)
		}
	}
	switch {
	case lines.Err() != nil:
		return nil, bad, errors.New("it is not a text with an address in each line")
	case len(list) == 0:
		return nil, bad, errors.New("it has no address")
	case bad > len(list):
		return nil, bad, errors.New("most of its lines are no addresses")
	}
	return list, bad, nil
}

// next is when a list is fetched again.
func (f *listFetch) next(x *model.AddressList, known agent.List) time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	every, last := time.Duration(x.Hours)*time.Hour, f.tries[x.Source()]
	if last.problem != "" {
		return last.at.Add(min(every, listRetry))
	}
	return known.At.Add(every)
}

// Lists tells how the published address lists are.
func (s *Service) Lists() ([]ListState, error) {
	d, _, err := s.Store.Current()
	if err != nil {
		return nil, err
	}
	return s.listStates(d)
}

func (s *Service) listStates(d *model.Document) ([]ListState, error) {
	out := []ListState{}
	if s.Agent == nil {
		return out, nil
	}
	var known map[string]agent.List
	for _, o := range d.Objects {
		x, ok := o.Data.(*model.AddressList)
		if !ok || x.Source() == "" {
			continue
		}
		if known == nil {
			var err error
			if known, err = s.Agent.Lists(); err != nil {
				return nil, err
			}
		}
		st := ListState{ID: o.ID, List: known[x.Source()], Next: s.lists.next(x, known[x.Source()])}
		if st.Some == nil {
			st.Some = []netip.Prefix{}
		}
		s.lists.mu.Lock()
		if t := s.lists.tries[x.Source()]; t.problem != "" {
			st.Problem, st.Since = t.problem, &t.since
		}
		s.lists.mu.Unlock()
		out = append(out, st)
	}
	return out, nil
}

// FetchList fetches one list now, for who asks for it.
func (s *Service) FetchList(ctx context.Context, id model.ID) error {
	d, _, err := s.Store.Current()
	if err != nil {
		return err
	}
	o := d.Index()[id]
	if o == nil {
		return ErrNoList
	}
	x, ok := o.Data.(*model.AddressList)
	if !ok || x.Source() == "" {
		return ErrNoList
	}
	if s.Agent == nil {
		return ErrNoAgent
	}
	return s.fetchList(ctx, o.Name, x)
}

func (s *Service) fetchList(ctx context.Context, name string, x *model.AddressList) error {
	url := x.Source()
	f := &s.lists
	f.one.Lock()
	defer f.one.Unlock()
	list, err := func() ([]netip.Prefix, error) {
		var all []byte
		for i, file := range x.Files() {
			b, err := s.Fetcher.Get(ctx, file, largestList)
			if i > 0 && errors.Is(err, fetch.ErrMissing) {
				continue
			}
			if err != nil {
				return nil, ListFailure{err}
			}
			all = append(append(all, b...), '\n')
		}
		list, _, err := parseList(all)
		if err != nil {
			return nil, ListFailure{err}
		}
		return list, nil
	}()
	var st agent.List
	if err == nil {
		st, err = s.Agent.SetList(url, list)
	}
	if ctx.Err() != nil {
		return ctx.Err() // nobody waits any more: not a fault of the list
	}
	now := s.Now()
	f.mu.Lock()
	was := f.tries[url]
	try := listTry{at: now}
	if err != nil {
		try.problem, try.since = err.Error(), now
		if was.problem != "" {
			try.since = was.since
		}
	}
	if f.tries == nil {
		f.tries = map[string]listTry{}
	}
	f.tries[url] = try
	f.mu.Unlock()
	switch {
	case err != nil && was.problem != err.Error():
		s.Record("system", "", "fetch the address list "+name, "failed: "+err.Error())
	case err == nil && (st.Added+st.Removed > 0 || was.problem != ""):
		s.Record("system", "", "fetch the address list "+name, fmt.Sprintf("%d networks: %d added, %d removed", st.Count, st.Added, st.Removed))
	}
	return err
}

// FollowLists fetches each published list when its time comes.
func (s *Service) FollowLists(ctx context.Context) {
	for tick := time.NewTicker(5 * time.Second); ; {
		s.dueLists(ctx)
		select {
		case <-ctx.Done():
			tick.Stop()
			return
		case <-tick.C:
		}
	}
}

func (s *Service) dueLists(ctx context.Context) {
	d, r, err := s.Store.Current()
	if err != nil || s.Agent == nil {
		return
	}
	states, err := s.listStates(d)
	if err != nil {
		return // the dashboard tells that the agent does not answer
	}
	if st, err := s.Agent.Status(); err != nil || len(states) > 0 && st.Revision != r.Number {
		return // the agent does not know them yet
	}
	index, done := d.Index(), map[string]bool{}
	for _, x := range states {
		def := index[x.ID].Data.(*model.AddressList)
		url := def.Source()
		if done[url] || s.Now().Before(x.Next) {
			continue
		}
		done[url] = true
		if err := s.fetchList(ctx, index[x.ID].Name, def); err != nil {
			slog.Warn("address list", "id", x.ID, "err", err)
		}
	}
}

// listWarnings tells which lists are not fetched, and which changed so much that somebody should look.
func (s *Service) listWarnings(d *model.Document, warn warner) error {
	states, err := s.listStates(d)
	if err != nil {
		return err
	}
	page := "/definitions/networks"
	for _, x := range states {
		name := d.Index()[x.ID].Name
		switch was := x.Count - x.Added + x.Removed; {
		case x.Problem != "" && x.Count == 0:
			warn(page, "the address list %s is empty, it was never fetched: %s", name, x.Problem).Event = "services list " + string(x.ID)
		case x.Problem != "":
			warn(page, "the address list %s is not fetched, the one of before counts: %s", name, x.Problem).Event = "services list " + string(x.ID)
		case was > 0 && x.Added+x.Removed > was/2:
			warn(page, "the address list %s changed by more than half: look whether it is right", name).Event = "services change " + string(x.ID)
		}
	}
	return nil
}
