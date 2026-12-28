package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/netip"
	"slices"
	"sync"
	"time"

	"brickgate/internal/agent"
	"brickgate/internal/clock"
	"brickgate/internal/model"
	"brickgate/internal/ntopng"
	"brickgate/internal/render"
	"brickgate/internal/store"
)

const (
	usageEvery  = 5 * time.Second
	usageRead   = time.Minute     // between two readings for the history
	usageWrite  = 5 * time.Minute // between two writings of it: what a power cut takes
	usageHosts  = 200             // that an hour keeps one by one, by interface
	usageApps   = 20              // that a host keeps one by one, by hour
	usageMost   = 20000           // hosts of one hour in memory, or strangers could fill it with addresses
	usageList   = 500             // lines that a page gets
	usageDays   = 31              // that one question covers
	usageAlerts = 50
	lookAgain   = 10 * time.Minute // a page that refreshes is one look
)

var (
	// ErrUsage means that ntopng does not run, or not yet.
	ErrUsage = errors.New("network usage is not running")
	// ErrUsagePeriod refuses a question about the history.
	ErrUsagePeriod = fmt.Errorf("choose from one to %d days, the first one before the last", usageDays)
)

var diskOf = disk // another one in tests

// usage is what the console knows of ntopng.
type usage struct {
	mu      sync.Mutex
	st      agent.UsageStatus
	problem string // of the last questions
	client  *ntopng.Client
	ids     map[string]int // of ntopng, by device
	looked  time.Time      // somebody had a page of now open
	now     map[model.ID]UsageNow
	full    bool // the disk

	looks map[string]time.Time // by account and host

	asking sync.Mutex // one question about the history at a time

	// The hour of now. The lock is also held while it is written and while a host is deleted.
	hour struct {
		sync.Mutex
		start int64
		sum   map[model.ID]map[string]*store.Usage
	}

	// only of the loop
	before          map[model.ID]map[netip.Addr]ntopng.Counters
	token           string // of the last one that ran, to know the next from it
	down            bool   // it was seen not running
	fresh           bool
	totals          map[model.ID]usageTotals
	read, wrote     time.Time
	trimmed         time.Time
	said            string
	wake            chan struct{}
	restored, dirty bool
}

type usageTotals struct {
	at    time.Time
	total ntopng.Total
	apps  map[string]uint64
}

// UsageState is the state of the feature.
type UsageState struct {
	State      string           `json:"state"`
	Problem    string           `json:"problem,omitempty"`
	Version    string           `json:"version,omitempty"`
	Most       int              `json:"most"`      // hosts that it can hold
	DiskFull   bool             `json:"disk_full"` // no history is written
	Zone       string           `json:"zone"`
	Interfaces []UsageInterface `json:"interfaces"`
}

// UsageInterface is one that is measured.
type UsageInterface struct {
	ID     model.ID `json:"id"`
	Name   string   `json:"name"`
	Device string   `json:"device"`
}

// UsageNow is an interface now; rates in bits per second.
type UsageNow struct {
	At           int64       `json:"at"`
	Rate         float64     `json:"rate"`
	Hosts        int         `json:"hosts"`
	Flows        int         `json:"flows"`
	Dropped      uint64      `json:"dropped"` // packets that were not counted since the last reading
	Full         bool        `json:"full"`    // no room for more hosts
	Applications []UsageRate `json:"applications"`
	List         []UsageHost `json:"list"` // those with most traffic
}

// UsageRate is an application now.
type UsageRate struct {
	Name string  `json:"name"`
	Rate float64 `json:"rate"`
}

// UsageHost is a host now.
type UsageHost struct {
	Address  netip.Addr `json:"address"`
	Name     string     `json:"name"`
	Local    bool       `json:"local"`
	Rate     float64    `json:"rate"`
	Sent     uint64     `json:"sent"`
	Received uint64     `json:"received"`
	Flows    int        `json:"flows"`
	Country  string     `json:"country,omitempty"` // two letters, of an address outside
}

// UsageEnd is a side of a flow.
type UsageEnd struct {
	Address netip.Addr `json:"address"`
	Name    string     `json:"name"`
	Port    uint16     `json:"port"`
	Country string     `json:"country,omitempty"`
}

// UsageFlow is an open flow.
type UsageFlow struct {
	Client      UsageEnd `json:"client"`
	Server      UsageEnd `json:"server"`
	Protocol    string   `json:"protocol"`
	Application string   `json:"application"`
	Rate        float64  `json:"rate"`
	Bytes       uint64   `json:"bytes"`
	Sent        float64  `json:"sent"` // the part of the client
	First       int64    `json:"first"`
	Last        int64    `json:"last"`
}

// UsageFlows are those with most traffic, and how many there are.
type UsageFlows struct {
	Total int         `json:"total"`
	List  []UsageFlow `json:"list"`
}

// UsageLine is a sum of bytes.
type UsageLine struct {
	Address  string `json:"address,omitempty"`
	Name     string `json:"name"`
	Sent     uint64 `json:"sent"`
	Received uint64 `json:"received"`
}

// UsageAlert is what ntopng found worth telling of a host.
type UsageAlert struct {
	At          int64  `json:"at"`
	Name        string `json:"name"`
	Text        string `json:"text"`
	Severity    string `json:"severity"`
	Application string `json:"application"`
	With        string `json:"with,omitempty"` // the other end
	Count       int    `json:"count"`
}

// UsageOne is one host now. Without traffic it is not active, and only its name is known.
type UsageOne struct {
	Address      netip.Addr   `json:"address"`
	Name         string       `json:"name"`
	Defined      bool         `json:"defined"`
	Active       bool         `json:"active"`
	Country      string       `json:"country,omitempty"`
	Local        bool         `json:"local"`
	Sent         uint64       `json:"sent"`
	Received     uint64       `json:"received"`
	Applications []UsageLine  `json:"applications"`
	Alerts       []UsageAlert `json:"alerts"`
}

// UsagePoint is an hour or a day.
type UsagePoint struct {
	At       int64  `json:"at"`
	Sent     uint64 `json:"sent"`
	Received uint64 `json:"received"`
}

// UsageHistory is a sum over days. The line without an address, or without a name, is of what was not kept one by one.
type UsageHistory struct {
	Zone         string       `json:"zone"`
	Step         string       `json:"step"` // hour or day
	Points       []UsagePoint `json:"points"`
	Hosts        []UsageLine  `json:"hosts"`
	Applications []UsageLine  `json:"applications"`
}

// FollowUsage reads ntopng until the context ends.
func (s *Service) FollowUsage(ctx context.Context) {
	u := &s.usage
	for {
		err := s.usageStep(ctx, s.Now())
		text := ""
		if err != nil && ctx.Err() == nil {
			text = err.Error()
		}
		if text != "" && text != u.said {
			slog.Error("network usage", "err", text)
		}
		u.said = text
		select {
		case <-ctx.Done():
			return
		case <-u.wake:
		case <-time.After(usageEvery):
		}
	}
}

func (s *Service) usageStep(ctx context.Context, now time.Time) error {
	u := &s.usage
	if s.Agent == nil {
		return nil
	}
	d, _, err := s.Store.Current()
	if err != nil {
		return err
	}
	if d == nil || d.Index()["usage"] == nil {
		return nil
	}
	x := d.Index()["usage"].Data.(*model.Usage)
	if now.Sub(u.trimmed) >= time.Hour { // also while it is off
		if err := s.Store.TrimUsage(now.AddDate(0, 0, -x.KeepDays).UnixMilli()); err != nil {
			return err
		}
		u.trimmed = now
	}
	st, err := s.Agent.Usage()
	if err != nil {
		st = agent.UsageStatus{State: agent.UsageFailed, Problem: err.Error()}
	}
	u.mu.Lock()
	switch {
	case st.State != agent.UsageActive:
		u.client, u.now, u.problem, u.down = nil, nil, "", u.down || err == nil
	default:
		if st.Token != u.token {
			// one that began under our eyes: all that it counted is new
			u.fresh, u.before = u.token != "" || u.down, nil
			u.token, u.client = st.Token, nil
		}
		if u.client == nil {
			u.client, u.ids, u.totals = ntopng.New(cmp.Or(s.UsageAddress, render.UsageAddress), st.Token), nil, nil
		}
	}
	u.st = st
	client, ids, looked := u.client, u.ids, now.Sub(u.looked) < 3*usageEvery
	u.mu.Unlock()

	problem := s.keepHour(now, u.wrote.IsZero() || now.Sub(u.wrote) >= usageWrite)
	if client == nil {
		return problem
	}
	list := s.usageInterfaces(d, x)
	if slices.ContainsFunc(list, func(i UsageInterface) bool { _, ok := ids[i.Device]; return !ok }) {
		all, err := client.Interfaces(ctx)
		if err != nil {
			return errors.Join(problem, s.usageAsked(err))
		}
		ids = map[string]int{}
		for _, i := range all {
			ids[i.Name] = i.ID
		}
		u.mu.Lock()
		u.ids = ids
		u.mu.Unlock()
	}
	history := now.Sub(u.read) >= usageRead
	for _, i := range list {
		id, ok := ids[i.Device]
		if !ok {
			continue // ntopng is about to be started again with it
		}
		if looked {
			if err := s.usageLive(ctx, client, i.ID, id, now, d); err != nil {
				return errors.Join(problem, s.usageAsked(err))
			}
		}
		if history {
			all, err := client.Counters(ctx, id)
			if err != nil {
				return errors.Join(problem, s.usageAsked(err))
			}
			s.addUsage(i.ID, all, now)
		}
	}
	if history {
		u.read, u.fresh = now, false
	}
	return errors.Join(problem, s.usageAsked(nil))
}

// usageAsked remembers how the last question ended.
func (s *Service) usageAsked(err error) error {
	u := &s.usage
	u.mu.Lock()
	defer u.mu.Unlock()
	u.problem = ""
	if err != nil {
		u.problem, u.now = err.Error(), nil // no old number as if it was of now
	}
	return err
}

func (s *Service) usageLive(ctx context.Context, c *ntopng.Client, inter model.ID, id int, now time.Time, d *model.Document) error {
	u := &s.usage
	total, err := c.Total(ctx, id)
	if err != nil {
		return err
	}
	apps, err := c.Applications(ctx, id)
	if err != nil {
		return err
	}
	local, err := c.Hosts(ctx, id, true, ntopng.Page{Number: 1, Size: usageList})
	if err != nil {
		return err
	}
	all, err := c.Hosts(ctx, id, false, ntopng.Page{Number: 1, Size: usageList})
	if err != nil {
		return err
	}
	most, _ := render.UsageSize(memory()[1])
	n := UsageNow{At: now.UnixMilli(), Hosts: total.Hosts, Flows: total.Flows, Full: total.Hosts >= most, Applications: []UsageRate{}, List: []UsageHost{}}
	last, ok := u.totals[inter]
	if u.totals == nil {
		u.totals = map[model.ID]usageTotals{}
	}
	u.totals[inter] = usageTotals{now, total, apps}
	if seconds := now.Sub(last.at).Seconds(); ok && seconds > 0 && seconds < 60 {
		n.Rate, n.Dropped = 8*float64(since(total.Bytes, last.total.Bytes))/seconds, since(total.Dropped, last.total.Dropped)
		for name, bytes := range apps {
			if x := since(bytes, last.apps[name]); x > 0 {
				n.Applications = append(n.Applications, UsageRate{name, 8 * float64(x) / seconds})
			}
		}
		slices.SortFunc(n.Applications, func(a, b UsageRate) int { return cmp.Or(cmp.Compare(b.Rate, a.Rate), cmp.Compare(a.Name, b.Name)) })
	}
	names, seen := hostNames(d), map[netip.Addr]bool{}
	for _, h := range append(local, all...) {
		if !seen[h.Address] {
			seen[h.Address] = true
			n.List = append(n.List, UsageHost{h.Address, cmp.Or(names[h.Address], h.Name), h.Local, h.Rate, h.Bytes[0], h.Bytes[1], h.Flows, h.Country})
		}
	}
	slices.SortStableFunc(n.List, func(a, b UsageHost) int { return cmp.Compare(b.Rate, a.Rate) })
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.client == c {
		if u.now == nil {
			u.now = map[model.ID]UsageNow{}
		}
		u.now[inter] = n
	}
	return nil
}

// addUsage adds what the local hosts of an interface did since the last reading to the hour of now.
func (s *Service) addUsage(inter model.ID, all []ntopng.Counters, now time.Time) {
	u := &s.usage
	last, known := u.before[inter]
	if u.before == nil {
		u.before = map[model.ID]map[netip.Addr]ntopng.Counters{}
	}
	next := map[netip.Addr]ntopng.Counters{}
	u.hour.Lock()
	defer u.hour.Unlock()
	for _, c := range all {
		if !c.Local {
			continue
		}
		next[c.Address] = c
		if !known && !u.fresh {
			continue // it may have been counted before this process started
		}
		// one that was not there, or that was forgotten and came back, is new with all that it has
		old := last[c.Address]
		if old.First != c.First {
			old = ntopng.Counters{}
		}
		add := store.Usage{Sent: since(c.Bytes[0], old.Bytes[0]), Received: since(c.Bytes[1], old.Bytes[1]), Applications: map[string][2]uint64{}}
		if add.Sent+add.Received == 0 {
			continue
		}
		for name, b := range c.Applications {
			if x := [2]uint64{since(b[0], old.Applications[name][0]), since(b[1], old.Applications[name][1])}; x[0]+x[1] > 0 {
				add.Applications[name] = x
			}
		}
		u.sum(inter, c.Address.String(), add)
	}
	u.before[inter] = next
}

// sum adds to the hour of now, whose lock is held.
func (u *usage) sum(inter model.ID, host string, x store.Usage) {
	hosts := u.hour.sum[inter]
	if hosts == nil {
		hosts = map[string]*store.Usage{}
		u.hour.sum[inter] = hosts
	}
	if hosts[host] == nil && len(hosts) >= usageMost {
		host = ""
	}
	if hosts[host] == nil {
		hosts[host] = &store.Usage{Host: host, Applications: map[string][2]uint64{}}
	}
	merge(hosts[host], x)
	u.dirty = true
}

func merge(to *store.Usage, x store.Usage) {
	to.Sent, to.Received = to.Sent+x.Sent, to.Received+x.Received
	for name, b := range x.Applications {
		to.Applications[name] = [2]uint64{to.Applications[name][0] + b[0], to.Applications[name][1] + b[1]}
	}
}

// startOfHour is that of the clocks of a zone, also where they differ by half an hour.
func startOfHour(t time.Time, zone *time.Location) time.Time {
	t = t.In(zone)
	return t.Add(-time.Duration(t.Minute())*time.Minute - time.Duration(t.Second())*time.Second - time.Duration(t.Nanosecond()))
}

// keepHour writes the hour of now from time to time, and always when it ended. The first time it reads it back.
func (s *Service) keepHour(now time.Time, write bool) error {
	u := &s.usage
	zone, err := clock.Zone("")
	if err != nil {
		zone = time.UTC
	}
	start := startOfHour(now, zone).UnixMilli()
	u.hour.Lock()
	defer u.hour.Unlock()
	if !u.restored {
		u.hour.start, u.hour.sum = start, map[model.ID]map[string]*store.Usage{}
		if err := s.Store.EachUsage(start, start+1, "", "", func(x store.Usage) { u.sum(model.ID(x.Interface), x.Host, x) }); err != nil {
			return err
		}
		u.restored, u.dirty, u.wrote = true, false, now
		return nil
	}
	if !write && start == u.hour.start {
		return nil
	}
	used, size := diskOf(s.Machine.DataDir)
	full := size > 0 && size-used < size/10
	u.mu.Lock()
	u.full = full
	u.mu.Unlock()
	if u.dirty && !full {
		if err := s.Store.SetUsage(u.hour.start, u.rows()); err != nil {
			return err // the next try has all of it
		}
		u.dirty = false
	}
	u.wrote = now
	if start != u.hour.start {
		u.hour.start, u.hour.sum, u.dirty = start, map[model.ID]map[string]*store.Usage{}, false
	}
	return nil
}

// rows are what is kept of the hour of now, whose lock is held.
func (u *usage) rows() (out []store.Usage) {
	for inter, hosts := range u.hour.sum {
		list := slices.SortedFunc(maps.Values(hosts), func(a, b *store.Usage) int {
			return cmp.Or(cmp.Compare(b.Sent+b.Received, a.Sent+a.Received), cmp.Compare(a.Host, b.Host))
		})
		rest, kept := store.Usage{Applications: map[string][2]uint64{}}, 0
		for _, x := range list {
			if x.Host == "" || kept == usageHosts {
				merge(&rest, *x)
				continue
			}
			kept++
			out = append(out, shorten(*x))
		}
		if rest.Sent+rest.Received > 0 {
			out = append(out, shorten(rest))
		}
		for i := range out {
			if out[i].Interface == "" {
				out[i].Hour, out[i].Interface = u.hour.start, string(inter)
			}
		}
	}
	return out
}

// shorten keeps the largest applications of a row, and adds up the others.
func shorten(x store.Usage) store.Usage {
	names := slices.SortedFunc(maps.Keys(x.Applications), func(a, b string) int {
		m, n := x.Applications[a], x.Applications[b]
		return cmp.Or(cmp.Compare(n[0]+n[1], m[0]+m[1]), cmp.Compare(a, b))
	})
	apps, kept := map[string][2]uint64{}, 0
	for _, name := range names {
		b := x.Applications[name]
		if name == "" || kept == usageApps {
			apps[""] = [2]uint64{apps[""][0] + b[0], apps[""][1] + b[1]}
			continue
		}
		kept++
		apps[name] = b
	}
	x.Applications = apps
	return x
}

func hostNames(d *model.Document) map[netip.Addr]string {
	out := map[netip.Addr]string{}
	for _, o := range d.Objects {
		if x, ok := o.Data.(*model.Host); ok {
			for _, a := range []netip.Addr{x.IPv4, x.IPv6} {
				if a.IsValid() && out[a] == "" {
					out[a] = o.Name
				}
			}
		}
	}
	return out
}

func (s *Service) usageInterfaces(d *model.Document, x *model.Usage) []UsageInterface {
	out := []UsageInterface{}
	for _, id := range x.Interfaces {
		o := d.Index()[id]
		out = append(out, UsageInterface{id, o.Name, o.Data.(*model.Interface).Link()})
	}
	return out
}

func (s *Service) usageConfig() (*model.Document, *model.Usage, error) {
	d, _, err := s.Store.Current()
	if err != nil {
		return nil, nil, err
	}
	return d, d.Index()["usage"].Data.(*model.Usage), nil
}

// Usage gives the state of the feature.
func (s *Service) Usage() (UsageState, error) {
	d, x, err := s.usageConfig()
	if err != nil {
		return UsageState{}, err
	}
	u := &s.usage
	u.mu.Lock()
	defer u.mu.Unlock()
	st := UsageState{State: cmp.Or(u.st.State, agent.UsageOff), Problem: u.st.Problem, Version: u.st.Version, DiskFull: u.full, Interfaces: s.usageInterfaces(d, x)}
	if st.State == agent.UsageActive && u.problem != "" {
		st.State, st.Problem = agent.UsageFailed, u.problem
	}
	if zone, err := clock.Zone(""); err == nil {
		st.Zone = zone.String()
	}
	st.Most, _ = render.UsageSize(memory()[1])
	return st, nil
}

// usageOf gives what is needed to ask about an interface.
func (s *Service) usageOf(inter model.ID) (*ntopng.Client, int, *model.Document, error) {
	d, x, err := s.usageConfig()
	if err != nil {
		return nil, 0, nil, err
	}
	i := slices.IndexFunc(s.usageInterfaces(d, x), func(i UsageInterface) bool { return i.ID == inter })
	if i < 0 {
		return nil, 0, nil, store.ErrNotFound
	}
	u := &s.usage
	u.mu.Lock()
	defer u.mu.Unlock()
	id, ok := u.ids[s.usageInterfaces(d, x)[i].Device]
	if u.client == nil || !ok {
		return nil, 0, nil, ErrUsage
	}
	return u.client, id, d, nil
}

// UsageNow gives an interface now, and keeps it measured while somebody asks. The first answer may have no rates yet.
func (s *Service) UsageNow(inter model.ID) (UsageNow, error) {
	if _, _, _, err := s.usageOf(inter); err != nil {
		return UsageNow{}, err
	}
	u := &s.usage
	u.mu.Lock()
	defer u.mu.Unlock()
	if now := s.Now(); now.Sub(u.looked) >= 3*usageEvery {
		select {
		case u.wake <- struct{}{}:
		default:
		}
		u.looked = now
	} else {
		u.looked = now
	}
	n, ok := u.now[inter]
	if !ok {
		return UsageNow{Applications: []UsageRate{}, List: []UsageHost{}}, nil
	}
	return n, nil
}

// UsageFlows gives the open flows with most traffic.
func (s *Service) UsageFlows(ctx context.Context, inter model.ID, f ntopng.Filter) (UsageFlows, error) {
	c, id, d, err := s.usageOf(inter)
	if err != nil {
		return UsageFlows{}, err
	}
	list, total, err := c.Flows(ctx, id, f, ntopng.Page{Number: 1, Size: usageList})
	if err != nil {
		return UsageFlows{}, err
	}
	names, out := hostNames(d), UsageFlows{Total: total, List: []UsageFlow{}}
	end := func(e ntopng.End) UsageEnd {
		return UsageEnd{e.Address, cmp.Or(names[e.Address], e.Name), e.Port, e.Country}
	}
	for _, x := range list {
		out.List = append(out.List, UsageFlow{end(x.Client), end(x.Server), x.Protocol, x.Application, x.Rate, x.Bytes, x.Sent, x.First, x.Last})
	}
	return out, nil
}

// UsageOne gives one host now.
func (s *Service) UsageOne(ctx context.Context, inter model.ID, a netip.Addr) (UsageOne, error) {
	c, id, d, err := s.usageOf(inter)
	if err != nil {
		return UsageOne{}, err
	}
	names := hostNames(d)
	out := UsageOne{Address: a, Name: names[a], Defined: names[a] != "", Applications: []UsageLine{}, Alerts: []UsageAlert{}}
	h, err := c.Host(ctx, id, a)
	switch {
	case err == nil:
		out.Active, out.Local, out.Sent, out.Received, out.Name = true, h.Local, h.Bytes[0], h.Bytes[1], cmp.Or(out.Name, h.Name)
		out.Country = h.Country
		out.Applications = lines(h.Applications)
	case !errors.Is(err, ntopng.ErrNotFound):
		return UsageOne{}, err
	}
	s.usage.mu.Lock()
	from := s.usage.st.Since
	s.usage.mu.Unlock()
	alerts, err := c.Alerts(ctx, id, a, from, s.Now(), usageAlerts)
	if err != nil {
		return UsageOne{}, err
	}
	for _, x := range alerts {
		with := x.Server
		if with == a {
			with = x.Client
		}
		n := UsageAlert{At: x.At, Name: x.Name, Text: x.Text, Severity: x.Severity, Application: x.Application, Count: x.Count}
		if with.IsValid() {
			n.With = with.String()
		}
		out.Alerts = append(out.Alerts, n)
	}
	slices.SortStableFunc(out.Alerts, func(a, b UsageAlert) int { return cmp.Compare(b.At, a.At) })
	return out, nil
}

// lines sorts sums by application, the rest at the end.
func lines(apps map[string][2]uint64) []UsageLine {
	out := []UsageLine{}
	for name, b := range apps {
		out = append(out, UsageLine{Name: name, Sent: b[0], Received: b[1]})
	}
	sortLines(out)
	return out
}

func sortLines(l []UsageLine) {
	rest := func(x UsageLine) int {
		if x.Address+x.Name == "" {
			return 1
		}
		return 0
	}
	slices.SortFunc(l, func(a, b UsageLine) int {
		return cmp.Or(rest(a)-rest(b), cmp.Compare(b.Sent+b.Received, a.Sent+a.Received), cmp.Compare(a.Address+a.Name, b.Address+b.Name))
	})
}

// UsageHistory adds up days of the zone of the firewall, both included. Empty: every host, every application.
func (s *Service) UsageHistory(inter model.ID, from, to string, host netip.Addr, application string) (UsageHistory, error) {
	d, x, err := s.usageConfig()
	if err != nil {
		return UsageHistory{}, err
	}
	// also of an interface that is no longer measured
	if o := d.Index()[inter]; o == nil && !slices.Contains(x.Interfaces, inter) {
		return UsageHistory{}, store.ErrNotFound
	}
	zone, err := clock.Zone("")
	if err != nil {
		return UsageHistory{}, err
	}
	first, err1 := time.ParseInLocation(time.DateOnly, from, zone)
	last, err2 := time.ParseInLocation(time.DateOnly, to, zone)
	if err1 != nil || err2 != nil || last.Before(first) || !last.Before(first.AddDate(0, 0, usageDays)) {
		return UsageHistory{}, ErrUsagePeriod
	}
	u := &s.usage
	u.asking.Lock()
	defer u.asking.Unlock()

	end := last.AddDate(0, 0, 1)
	out := UsageHistory{Zone: zone.String(), Step: "day", Points: []UsagePoint{}, Hosts: []UsageLine{}}
	place := map[int64]int{}
	next := func(t time.Time) time.Time { return t.AddDate(0, 0, 1) }
	start := func(t time.Time) time.Time {
		y, m, d := t.In(zone).Date()
		return time.Date(y, m, d, 0, 0, 0, 0, zone)
	}
	if !end.After(first.AddDate(0, 0, 2)) {
		out.Step = "hour"
		next = func(t time.Time) time.Time { return t.Add(time.Hour) }
		start = func(t time.Time) time.Time { return startOfHour(t, zone) }
	}
	for t := first; t.Before(end); t = next(t) {
		place[t.UnixMilli()] = len(out.Points)
		out.Points = append(out.Points, UsagePoint{At: t.UnixMilli()})
	}
	hosts, apps := map[string][2]uint64{}, map[string][2]uint64{}
	add := func(x store.Usage) {
		if application != "" {
			b, ok := x.Applications[application]
			if !ok {
				return
			}
			x.Sent, x.Received, x.Applications = b[0], b[1], map[string][2]uint64{application: b}
		}
		if i, ok := place[start(time.UnixMilli(x.Hour)).UnixMilli()]; ok {
			out.Points[i].Sent, out.Points[i].Received = out.Points[i].Sent+x.Sent, out.Points[i].Received+x.Received
		}
		hosts[x.Host] = [2]uint64{hosts[x.Host][0] + x.Sent, hosts[x.Host][1] + x.Received}
		for name, b := range x.Applications {
			apps[name] = [2]uint64{apps[name][0] + b[0], apps[name][1] + b[1]}
		}
	}
	// the hour of now is in memory, and newer there
	u.hour.Lock()
	now := u.hour.start
	if now >= first.UnixMilli() && now < end.UnixMilli() {
		for _, x := range u.rows() {
			if x.Interface == string(inter) && (!host.IsValid() || x.Host == host.String()) {
				add(x)
			}
		}
	}
	u.hour.Unlock()
	by := ""
	if host.IsValid() {
		by = host.String()
	}
	err = s.Store.EachUsage(first.UnixMilli(), end.UnixMilli(), string(inter), by, func(x store.Usage) {
		if x.Hour != now {
			add(x)
		}
	})
	if err != nil {
		return UsageHistory{}, err
	}
	names := hostNames(d)
	for a, b := range hosts {
		ip, _ := netip.ParseAddr(a)
		out.Hosts = append(out.Hosts, UsageLine{a, names[ip], b[0], b[1]})
	}
	sortLines(out.Hosts)
	if len(out.Hosts) > usageList {
		rest := UsageLine{}
		for _, x := range out.Hosts[usageList:] {
			rest.Sent, rest.Received = rest.Sent+x.Sent, rest.Received+x.Received
		}
		out.Hosts = append(out.Hosts[:usageList], rest)
	}
	out.Applications = lines(apps)
	return out, nil
}

// ForgetUsage deletes the history of a host.
func (s *Service) ForgetUsage(a netip.Addr) error {
	u := &s.usage
	u.hour.Lock()
	defer u.hour.Unlock()
	for _, hosts := range u.hour.sum {
		delete(hosts, a.String())
	}
	return s.Store.ForgetUsage(a.String())
}

// LookAt writes in the access log that somebody looks at one host, once in ten minutes. Without the line, no look.
func (s *Service) LookAt(username, source string, a netip.Addr) error {
	u, now, key := &s.usage, s.Now(), username+" "+a.String()
	u.mu.Lock()
	defer u.mu.Unlock()
	maps.DeleteFunc(u.looks, func(_ string, at time.Time) bool { return now.Sub(at) >= lookAgain })
	if _, ok := u.looks[key]; ok {
		return nil
	}
	if err := s.Store.AddEvent(event(now, username, source, "look at the network usage of "+a.String(), "accepted")); err != nil {
		return err
	}
	if u.looks == nil {
		u.looks = map[string]time.Time{}
	}
	u.looks[key] = now
	return nil
}
