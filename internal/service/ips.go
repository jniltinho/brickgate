package service

import (
	"archive/tar"
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"brickgate/internal/agent"
	"brickgate/internal/ips"
	"brickgate/internal/model"
	"brickgate/internal/store"
)

const (
	ipsEvery   = 5 * time.Second
	ipsLines   = 500 // of events in that time
	ipsList    = 500 // that a page gets
	ipsArchive = 50 << 20
	ipsText    = 80 << 20
	ipsOld     = 7 * 24 * time.Hour
	ipsRetry   = time.Hour

	community     = "community"
	communityFrom = "https://www.snort.org/downloads/community/snort3-community-rules.tar.gz"
	communityFile = "snort3-community-rules/snort3-community.rules"
)

// ipsHosts are snort.org and its storage. Nobody else is asked, also when they send there.
var ipsHosts = []string{"www.snort.org", "snort-org-site.s3.amazonaws.com"}

// ErrIPSOff refuses to fetch rules that nobody uses.
var ErrIPSOff = errors.New("intrusion prevention is off, or its engine is not installed")

// IPSFailure is what went wrong at the server of the rules.
type IPSFailure struct{ error }

type intrusion struct {
	one sync.Mutex // fetch at a time

	mu     sync.Mutex
	last   *agent.IPSStatus
	loaded bool // the file was read
	set    *agent.IPSFile
	rules  []ips.Rule
	try    listTry
	sent   time.Time
	left   uint64 // events that were not stored
	trim   time.Time
	minute time.Duration // of the day, so that not every firewall asks at once
}

// IPSState is how intrusion prevention is.
type IPSState struct {
	agent.IPSStatus
	Events       *struct{}  `json:"events,omitempty"` // they have a question of their own
	FetchProblem string     `json:"fetch_problem,omitempty"`
	FetchFailed  *time.Time `json:"fetch_failed,omitempty"` // since when
	FetchNext    *time.Time `json:"fetch_next,omitempty"`
	Newer        string     `json:"newer,omitempty"` // version of the engine
}

func (s *Service) ipsSettings() (*model.IPS, error) {
	d, _, err := s.Store.Current()
	if err != nil {
		return nil, err
	}
	return d.Index()["ips"].Data.(*model.IPS), nil
}

// IPS tells how it is.
func (s *Service) IPS() (IPSState, error) {
	if s.Agent == nil {
		return IPSState{IPSStatus: agent.IPSStatus{State: agent.IPSOff}}, nil
	}
	seen, err := s.Store.IPSSeen()
	if err != nil {
		return IPSState{}, err
	}
	st, err := s.Agent.IPS(seen)
	if err != nil {
		return IPSState{}, err
	}
	out := IPSState{IPSStatus: st}
	x := &s.ips
	x.mu.Lock()
	out.Lost += x.left
	if since := x.try.since; x.try.problem != "" {
		out.FetchProblem, out.FetchFailed = x.try.problem, &since
	}
	x.mu.Unlock()
	if ipsRuns(st) {
		next := s.ipsNext()
		out.FetchNext = &next
	}
	if up, err := s.Agent.Updates(); err == nil {
		for _, p := range up.Packages {
			if p.Name == "brickgate-snort" {
				out.Newer = p.To
			}
		}
	}
	return out, nil
}

func ipsRuns(st agent.IPSStatus) bool {
	return st.State != agent.IPSOff && st.State != agent.IPSMissing
}

func (s *Service) ipsFile() string { return filepath.Join(s.Machine.DataDir, "ips-rules.json") }

// ipsRules are those that were fetched last: the agent has them too, and chooses by itself which ones it uses.
func (s *Service) ipsRules() (*agent.IPSFile, []ips.Rule) {
	x := &s.ips
	x.mu.Lock()
	defer x.mu.Unlock()
	if !x.loaded {
		x.loaded = true
		b, err := os.ReadFile(s.ipsFile())
		f := &agent.IPSFile{}
		if err == nil {
			err = json.Unmarshal(b, f)
		}
		if err == nil {
			x.set = f
			x.rules, _ = ips.Read(f.Text)
		} else if !errors.Is(err, os.ErrNotExist) {
			slog.Error("the rules of the intrusion prevention cannot be read, and are fetched again", "err", err)
		}
	}
	return x.set, x.rules
}

func (s *Service) ipsNext() time.Time {
	set, _ := s.ipsRules()
	x := &s.ips
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.minute == 0 {
		x.minute = time.Duration(1+rand.IntN(60)) * time.Minute
	}
	switch {
	case x.try.problem != "":
		return x.try.at.Add(ipsRetry)
	case set == nil:
		return time.Time{}
	}
	return set.Fetched.Add(24*time.Hour + x.minute)
}

// unpack reads the file of rules from an archive, by its name. Whatever else is in it is not looked at.
func unpack(b []byte, name string) (string, error) {
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return "", errors.New("it is not an archive of rules")
	}
	all := &io.LimitedReader{R: z, N: ipsText + 1}
	for t := tar.NewReader(all); ; {
		h, err := t.Next()
		if all.N <= 0 {
			return "", errors.New("the archive is too large when it is unpacked")
		}
		if errors.Is(err, io.EOF) {
			return "", errors.New("the archive has no rules")
		}
		if err != nil {
			return "", errors.New("the archive is damaged")
		}
		if h.Typeflag != tar.TypeReg || h.Name != name {
			continue
		}
		text, err := io.ReadAll(t)
		if all.N <= 0 {
			return "", errors.New("the archive is too large when it is unpacked")
		}
		if err != nil {
			return "", errors.New("the archive is damaged")
		}
		return string(text), nil
	}
}

// FetchIPSRules gets the rules now, and gives them to the agent.
func (s *Service) FetchIPSRules(ctx context.Context) error {
	x := &s.ips
	x.one.Lock()
	defer x.one.Unlock()
	if s.Agent == nil {
		return ErrNoAgent
	}
	now := s.Now()
	f := &agent.IPSFile{Source: community, Fetched: now}
	err := func() error {
		c := s.Fetcher
		c.Timeout = time.Minute
		if c.Hosts == nil {
			c.Hosts = ipsHosts
		}
		b, err := c.Get(ctx, cmp.Or(s.IPSAddress, communityFrom), ipsArchive)
		if err != nil {
			return IPSFailure{err}
		}
		if f.Text, err = unpack(b, communityFile); err != nil {
			return IPSFailure{err}
		}
		return s.Agent.SetIPSRules(*f) // it looks at each rule again, and trusts nothing of this
	}()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err == nil {
		var b []byte
		if b, err = json.Marshal(f); err == nil {
			err = replaceFile(s.ipsFile(), b)
		}
	}
	x.mu.Lock()
	was := x.try
	x.try = listTry{at: now}
	if err != nil {
		x.try.problem, x.try.since = err.Error(), now
		if was.problem != "" {
			x.try.since = was.since
		}
	} else {
		x.loaded, x.set, x.sent = true, f, now
		x.rules, _ = ips.Read(f.Text)
	}
	x.mu.Unlock()
	switch {
	case err != nil && was.problem != err.Error():
		s.Record("system", "", "fetch the rules of the intrusion prevention", "failed: "+err.Error())
	case err == nil && was.problem != "":
		s.Record("system", "", "fetch the rules of the intrusion prevention", "fetched again")
	}
	return err
}

func replaceFile(path string, b []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".new-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // gone after the rename
	_, err = f.Write(b)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// FollowIPS stores the events and fetches the rules each day, until the context ends.
func (s *Service) FollowIPS(ctx context.Context) {
	said := ""
	for tick := time.NewTicker(ipsEvery); ; {
		text := ""
		if err := s.followIPS(ctx); err != nil && ctx.Err() == nil {
			text = err.Error()
		}
		if text != "" && text != said {
			slog.Error("intrusion prevention", "err", text)
		}
		said = text
		select {
		case <-ctx.Done():
			tick.Stop()
			return
		case <-tick.C:
		}
	}
}

func (s *Service) followIPS(ctx context.Context) error {
	if s.Agent == nil {
		return nil
	}
	x := &s.ips
	settings, err := s.ipsSettings()
	if err != nil {
		return err
	}
	seen, err := s.Store.IPSSeen()
	if err != nil {
		return err
	}
	st, err := s.Agent.IPS(seen)
	x.mu.Lock()
	x.last = &st
	if err != nil {
		x.last = nil // the dashboard tells that the agent does not answer
	}
	x.mu.Unlock()
	if err != nil {
		return nil
	}
	var list []store.IPSEvent
	last := seen
	for _, e := range st.Events {
		if e.ID <= seen {
			continue
		}
		last = max(last, e.ID)
		list = append(list, store.IPSEvent{At: e.At.UnixMilli(), SID: e.SID, Rev: e.Rev, Message: e.Message[:min(len(e.Message), 500)], RuleGroup: e.Group, Class: e.Class[:min(len(e.Class), 100)],
			Protocol: e.Protocol, Source: e.Source.String(), SourcePort: e.SourcePort, Destination: e.Destination.String(), DestinationPort: e.DestinationPort, Outcome: e.Outcome, Reason: e.Reason})
	}
	if len(list) > 0 {
		left, err := s.Store.AddIPSEvents(list, last, ipsLines)
		if err != nil {
			return err
		}
		x.mu.Lock()
		x.left += left
		x.mu.Unlock()
	}
	if now := s.Now(); now.Sub(x.trim) > time.Hour { // only this loop uses it
		if err := s.Store.TrimIPSEvents(now.AddDate(0, 0, -settings.KeepDays).UnixMilli()); err != nil {
			return err
		}
		x.trim = now
	}
	if !settings.Enabled || !ipsRuns(st) {
		return nil
	}
	if now := s.Now(); !now.Before(s.ipsNext()) {
		return s.FetchIPSRules(ctx)
	} else if set, _ := s.ipsRules(); set != nil && st.State == agent.IPSNoRules && st.Held == nil && now.Sub(x.sent) > 10*time.Minute { // the agent lost them
		x.sent = now
		return s.Agent.SetIPSRules(*set)
	}
	return nil
}

// AskIPSRules fetches the rules for who asks for it.
func (s *Service) AskIPSRules(ctx context.Context) error {
	st, err := s.IPS()
	if err != nil {
		return err
	}
	if !ipsRuns(st.IPSStatus) {
		return ErrIPSOff
	}
	return s.FetchIPSRules(ctx)
}

// IPSEvents lists what was recognised.
func (s *Service) IPSEvents(q store.IPSQuery) ([]store.IPSEvent, error) {
	return s.Store.IPSEvents(q, ipsList)
}

// IPSRule is one of the set, for who changes it.
type IPSRule struct {
	SID     uint32 `json:"sid"`
	Message string `json:"message"`
	Group   string `json:"group"`
	Class   string `json:"class,omitempty"`
	Usual   bool   `json:"usual"` // it is in use when its group is, without being changed
}

// IPSRules finds rules by numbers with commas between them, or by a part of the message.
func (s *Service) IPSRules(text string) []IPSRule {
	_, rules := s.ipsRules()
	out := []IPSRule{}
	text = strings.ToLower(strings.TrimSpace(text))
	if text == "" {
		return out
	}
	numbers := map[uint32]bool{}
	for part := range strings.SplitSeq(text, ",") {
		n, err := strconv.ParseUint(strings.TrimSpace(part), 10, 32)
		if err != nil {
			numbers = nil
			break
		}
		numbers[uint32(n)] = true
	}
	for _, r := range rules {
		if r.Group != "" && (numbers[r.SID] || numbers == nil && strings.Contains(strings.ToLower(r.Message), text)) {
			if out = append(out, IPSRule{r.SID, r.Message, r.Group, r.Class, r.Balanced}); len(out) == 1000 {
				break
			}
		}
	}
	slices.SortFunc(out, func(a, b IPSRule) int { return cmp.Compare(a.SID, b.SID) })
	return out
}

// measureIPS tells what FollowIPS found, so that nothing holds the monitor back.
func (s *Service) measureIPS(l *Load, now time.Time, warn warner) {
	s.ips.mu.Lock()
	last, try := s.ips.last, s.ips.try
	s.ips.mu.Unlock()
	if last == nil {
		return
	}
	st := *last
	const page = "/protection/ips"
	f := Feature{Name: "Intrusion prevention", State: "failed", Problem: st.Problem}
	if st.Stopped {
		w := warn(page, "the traffic of the protected networks is stopped: intrusion prevention does not work")
		w.Urgent, w.Event = true, "services ips stopped"
	}
	switch st.State {
	case agent.IPSOff, agent.IPSStarting:
		f.State = "off"
	case agent.IPSMissing:
		f.Problem = "brickgate-snort is not installed"
		warn(page, "intrusion prevention does not run: brickgate-snort is not installed").Event = "services ips"
	case agent.IPSNoRules:
		f.Problem = cmp.Or(try.problem, "the rules are not here yet")
		if try.problem != "" {
			warn(page, "intrusion prevention does not run, it has no rules: %s", try.problem).Event = "services ips"
		}
	case agent.IPSFailed:
		warn(page, "intrusion prevention does not run: %s", st.Problem).Event = "services ips"
	case agent.IPSGivenUp:
		warn(page, "intrusion prevention failed too often, and waits for you to try again: %s", st.Problem).Event = "services ips"
	case agent.IPSActive:
		f.State = "active"
		if st.Problem != "" {
			warn(page, "intrusion prevention runs as before: %s", st.Problem).Event = "services ips change"
		}
		if !st.Rules.Fetched.IsZero() && now.Sub(st.Rules.Fetched) > ipsOld {
			warn(page, "the rules of the intrusion prevention are %d days old", int(now.Sub(st.Rules.Fetched).Hours()/24)).Event = "services ips rules"
		}
	}
	if st.Held != nil {
		warn(page, "the new rules of the intrusion prevention are far fewer than those of before, and wait for you")
	}
	if !st.Full.IsZero() && now.Sub(st.Full) < time.Hour {
		warn(page, "there was more traffic than the intrusion prevention could read: packets were lost")
	}
	l.Features = append(l.Features, f)
}

// AcceptIPSRules lets a much smaller set come into use.
func (s *Service) AcceptIPSRules() error {
	if s.Agent == nil {
		return ErrNoAgent
	}
	return s.Agent.AcceptIPSRules()
}

// RetryIPS starts the engine again after it failed too often.
func (s *Service) RetryIPS() error {
	if s.Agent == nil {
		return ErrNoAgent
	}
	return s.Agent.RetryIPS()
}
