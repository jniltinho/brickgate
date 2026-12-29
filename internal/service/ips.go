package service

import (
	"archive/tar"
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"brickgate/internal/agent"
	"brickgate/internal/fetch"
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

	communityFrom = "https://www.snort.org/downloads/community/snort3-community-rules.tar.gz"
	// shortcut: the last set for a version of Snort that snort.org has, which our newer one reads; change it when they publish another
	accountFrom = "https://www.snort.org/rules/snortrules-snapshot-3900.tar.gz"
)

// The files of rules in an archive. The compiled ones, in so_rules, are never used.
var (
	communityFile = regexp.MustCompile(`^snort3-community-rules/snort3-community\.rules$`)
	accountFiles  = regexp.MustCompile(`^rules/snort3-[a-z-]+\.rules$`)
	codePattern   = regexp.MustCompile(`^[0-9a-fA-F]{40}$`)
)

// ipsHosts are snort.org and its storage. Nobody else is asked, also when they send there.
var ipsHosts = []string{"www.snort.org", "snort-org-site.s3.amazonaws.com"}

// ErrIPSOff refuses to fetch rules that nobody uses.
var ErrIPSOff = errors.New("intrusion prevention is off, or its engine is not installed")

// ErrIPSCode refuses to forget a code that is in use.
var ErrIPSCode = errors.New("the rules of the account are in use: choose the community rules first")

var (
	errNoCode    = errors.New("the code of the account at snort.org is missing")
	errCode      = errors.New("snort.org does not take the code of the account")
	errTooOften  = errors.New("snort.org was asked too often with this code")
	codeMissing  = model.Issues{{Object: "ips", Field: "source", Message: "save the code of the account at snort.org first"}}
	codeNotKnown = model.Issues{{Object: "ips", Field: "code", Message: "a code has 40 characters, 0 to 9 and a to f"}}
)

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
	tried  string // the source of try
	sent   time.Time
	left   uint64 // events that were not stored
	trim   time.Time
	minute time.Duration // of the day, so that not every firewall asks at once
	since  time.Time     // the traffic is inspected without a break, up to the last count of the quiet time
	lost   uint64        // events that were not stored, at that count
}

// IPSState is how intrusion prevention is.
type IPSState struct {
	agent.IPSStatus
	Events       *struct{}  `json:"events,omitempty"` // they have a question of their own
	FetchProblem string     `json:"fetch_problem,omitempty"`
	FetchFailed  *time.Time `json:"fetch_failed,omitempty"` // since when
	FetchNext    *time.Time `json:"fetch_next,omitempty"`
	Code         bool       `json:"code"`            // there is one of an account; nothing gives it back
	Newer        string     `json:"newer,omitempty"` // version of the engine
	// Quiet are the groups that only warn, and those that block by themselves
	Quiet []store.IPSQuiet `json:"quiet,omitempty"`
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
	account, err := s.Store.IPSAccount()
	if err != nil {
		return IPSState{}, err
	}
	if s.Agent == nil {
		return IPSState{IPSStatus: agent.IPSStatus{State: agent.IPSOff}, Code: account.Code != ""}, nil
	}
	settings, err := s.ipsSettings()
	if err != nil {
		return IPSState{}, err
	}
	seen, err := s.Store.IPSSeen()
	if err != nil {
		return IPSState{}, err
	}
	st, err := s.Agent.IPS(seen)
	if err != nil {
		return IPSState{}, err
	}
	out := IPSState{IPSStatus: st, Code: account.Code != ""}
	quiet, err := s.Store.IPSQuiet()
	if err != nil {
		return IPSState{}, err
	}
	for _, g := range model.IPSGroups {
		if q := quiet[g]; q.Of == quietOf(settings, g) && (settings.Groups[g] == model.IPSWarn || q.Blocked > 0) {
			out.Quiet = append(out.Quiet, q)
		}
	}
	x := &s.ips
	x.mu.Lock()
	out.Lost += x.left
	if since := x.try.since; x.try.problem != "" && x.tried == settings.From() {
		out.FetchProblem, out.FetchFailed = x.try.problem, &since
	}
	x.mu.Unlock()
	if ipsRuns(st) {
		next := s.ipsNext(settings.From())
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

func (s *Service) ipsNext(from string) time.Time {
	set, _ := s.ipsRules()
	x := &s.ips
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.minute == 0 {
		x.minute = time.Duration(1+rand.IntN(60)) * time.Minute
	}
	switch {
	case x.try.problem != "" && x.tried == from:
		return x.try.at.Add(ipsRetry)
	case set == nil || set.Source != from:
		return time.Time{}
	}
	return set.Fetched.Add(24*time.Hour + x.minute)
}

// unpack reads the files of rules from an archive, by their names, and the newest date of them. Whatever else is in it is
// not looked at.
func unpack(b []byte, names *regexp.Regexp) (string, time.Time, error) {
	var text strings.Builder
	var dated time.Time
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return "", dated, errors.New("it is not an archive of rules")
	}
	all := &io.LimitedReader{R: z, N: ipsText + 1}
	for t := tar.NewReader(all); ; {
		h, err := t.Next()
		if err == nil && h.Typeflag == tar.TypeReg && names.MatchString(h.Name) {
			if text.Len() > 0 {
				text.WriteByte('\n')
			}
			_, err = io.Copy(&text, t)
			if h.ModTime.After(dated) {
				dated = h.ModTime
			}
		}
		switch {
		case all.N <= 0:
			return "", dated, errors.New("the archive is too large when it is unpacked")
		case errors.Is(err, io.EOF) && text.Len() == 0:
			return "", dated, errors.New("the archive has no rules")
		case errors.Is(err, io.EOF):
			return text.String(), dated, nil
		case err != nil:
			return "", dated, errors.New("the archive is damaged")
		}
	}
}

// codeExists refuses to choose the rules of an account without its code. What an earlier revision or a backup brings back is
// not refused: then the page tells that the code is missing.
func (s *Service) codeExists(from string, d *model.Document) error {
	if to := d.Index()["ips"].Data.(*model.IPS).From(); to == from || to != model.IPSAccount {
		return nil
	}
	if a, err := s.Store.IPSAccount(); err != nil || a.Code != "" {
		return err
	}
	return codeMissing
}

// SetIPSCode keeps the code of an account at snort.org; an empty one removes it.
func (s *Service) SetIPSCode(code string) error {
	if code = strings.TrimSpace(code); code != "" && !codePattern.MatchString(code) {
		return codeNotKnown
	}
	s.changing.Lock()
	defer s.changing.Unlock()
	if settings, err := s.ipsSettings(); err != nil {
		return err
	} else if code == "" && settings.From() == model.IPSAccount {
		return ErrIPSCode
	}
	if err := s.Store.PutIPSAccount(store.IPSAccount{Code: code}); err != nil {
		return err
	}
	s.ips.mu.Lock()
	defer s.ips.mu.Unlock()
	s.ips.try.at = time.Time{} // after a failure the next one is now
	return nil
}

// download gets the rules of a source. No error has the address, which may have the code.
func (s *Service) download(ctx context.Context, from string) (text string, dated time.Time, err error) {
	c := s.Fetcher
	c.Timeout = 2 * time.Minute
	if c.Hosts == nil {
		c.Hosts = ipsHosts
	}
	address, names := cmp.Or(s.IPSAddress, communityFrom), communityFile
	if from == model.IPSAccount {
		a, err := s.Store.IPSAccount()
		if err != nil {
			return "", dated, err
		}
		if a.Code == "" {
			return "", dated, errNoCode
		}
		address, names = cmp.Or(s.IPSAddress, accountFrom)+"?oinkcode="+a.Code, accountFiles
	}
	b, err := c.Get(ctx, address, ipsArchive)
	var status fetch.Status
	if from == model.IPSAccount && errors.As(err, &status) {
		switch status {
		case http.StatusUnauthorized, http.StatusForbidden, http.StatusUnprocessableEntity:
			err = errCode
		case http.StatusTooManyRequests:
			err = errTooOften
		}
	}
	if err != nil {
		return "", dated, err
	}
	return unpack(b, names)
}

// FetchIPSRules gets the rules now, and gives them to the agent.
func (s *Service) FetchIPSRules(ctx context.Context) error {
	x := &s.ips
	x.one.Lock()
	defer x.one.Unlock()
	if s.Agent == nil {
		return ErrNoAgent
	}
	settings, err := s.ipsSettings()
	if err != nil {
		return err
	}
	now := s.Now()
	f := &agent.IPSFile{Source: settings.From(), Fetched: now}
	if f.Text, f.Dated, err = s.download(ctx, f.Source); err != nil {
		err = IPSFailure{err}
	} else {
		err = s.Agent.SetIPSRules(*f) // it looks at each rule again, and trusts nothing of this
	}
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
	if x.tried != f.Source {
		was = listTry{}
	}
	x.try, x.tried = listTry{at: now}, f.Source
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
	if err := s.quietIPS(settings, st); err != nil {
		return err
	}
	if !settings.Enabled || !ipsRuns(st) {
		return nil
	}
	if now := s.Now(); !now.Before(s.ipsNext(settings.From())) {
		return s.FetchIPSRules(ctx)
	} else if set, _ := s.ipsRules(); set != nil && st.State == agent.IPSNoRules && st.Held == nil && now.Sub(x.sent) > 10*time.Minute { // the agent lost them
		x.sent = now
		return s.Agent.SetIPSRules(*set)
	}
	return nil
}

// quietOf is a digest of what the time without an alarm belongs to: it counts again when one of these changes. A rule that
// was changed is not among them, or each correction of a false alarm would set every group back.
func quietOf(x *model.IPS, group string) string {
	b := sha256.Sum256(fmt.Appendf(nil, "%q %q %q", x.Groups[group], x.From(), x.Networks))
	return hex.EncodeToString(b[:])
}

// quietIPS counts, each hour, for how long the groups that only warn had no alarm, and lets those block that were quiet for
// long enough. Only time in which the traffic was inspected counts. An alarm of a group that blocks already changes nothing:
// else an attack could open the way for itself.
// shortcut: a network without traffic is quiet too; count the packets of the engine when its state has them
func (s *Service) quietIPS(settings *model.IPS, st agent.IPSStatus) error {
	x := &s.ips // since and lost: only this loop uses them
	now := s.Now()
	x.mu.Lock()
	lost := st.Lost + x.left
	x.mu.Unlock()
	switch {
	case !settings.Enabled || st.State != agent.IPSActive:
		x.since = time.Time{}
		return nil
	case x.since.IsZero():
		x.since, x.lost = now, lost
		return nil
	case now.Sub(x.since) < time.Hour:
		return nil
	}
	passed, unknown := min(now.Sub(x.since), 2*time.Hour), lost != x.lost // a clock that was set is not a quiet month
	x.since, x.lost = now, lost
	quiet, err := s.Store.IPSQuiet()
	if err != nil {
		return err
	}
	var ready []string
	for _, g := range model.IPSGroups {
		q, of := quiet[g], quietOf(settings, g)
		if settings.Groups[g] != model.IPSWarn {
			if q.Of != of { // when it only warns again it begins again
				if err := s.Store.PutIPSQuiet(store.IPSQuiet{RuleGroup: g, Of: of}); err != nil {
					return err
				}
			}
			continue
		}
		heard, err := s.Store.IPSHeard(g, q.At-time.Minute.Milliseconds()) // one that was stored late counts too
		if err != nil {
			return err
		}
		if q.Of != of || heard || unknown {
			q = store.IPSQuiet{RuleGroup: g, Of: of}
		} else {
			q.Seconds += int64(passed.Seconds())
		}
		q.At = now.UnixMilli()
		if err := s.Store.PutIPSQuiet(q); err != nil {
			return err
		}
		if settings.BlockAfter > 0 && q.Seconds >= int64(settings.BlockAfter)*86400 {
			ready = append(ready, g)
		}
	}
	if len(ready) == 0 {
		return nil
	}
	var after *model.IPS
	if _, err := s.Change("system", "", func(d *model.Document) error {
		o := d.Index()["ips"]
		after = o.Data.(*model.IPS)
		for _, g := range ready { // it may have been changed in between
			if after.BlockAfter > 0 && quietOf(after, g) == quietOf(settings, g) {
				after.Groups[g] = model.IPSBlock
			}
		}
		return d.Put(*o)
	}); err != nil {
		return err // tried again in an hour
	}
	for _, g := range ready {
		if after.Groups[g] == model.IPSBlock {
			if err := s.Store.PutIPSQuiet(store.IPSQuiet{RuleGroup: g, Of: quietOf(after, g), Blocked: now.UnixMilli()}); err != nil {
				return err
			}
		}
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
	if quiet, err := s.Store.IPSQuiet(); err == nil && slices.ContainsFunc(model.IPSGroups, func(g string) bool {
		return now.Sub(time.UnixMilli(quiet[g].Blocked)) < ipsOld
	}) {
		warn(page+"/patterns", "after a quiet time a group of attack patterns began to block by itself: look at the events")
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
