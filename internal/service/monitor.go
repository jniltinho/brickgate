package service

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"

	"brickgate/internal/agent"
	"brickgate/internal/model"
	"brickgate/internal/store"
)

const (
	every    = 5 * time.Second
	keepDays = 8
	soon     = 30 * 24 * time.Hour // a certificate that ends is announced
	soonMail = 14 * 24 * time.Hour // and told by mail
)

// Load is the state of the machine and of what it filters.
type Load struct {
	At       int64          `json:"at"`
	Hostname string         `json:"hostname"`
	System   string         `json:"system"` // Debian GNU/Linux 13.8 (trixie)
	Uptime   float64        `json:"uptime"` // seconds
	CPU      float64        `json:"cpu"`    // percent
	Memory   [2]uint64      `json:"memory"` // bytes used, and in all
	Disk     [2]uint64      `json:"disk"`
	Links    []Rate         `json:"links"`
	Uplinks  []agent.Uplink `json:"uplinks,omitempty"` // to the Internet, when they are watched
	Features []Feature      `json:"features"`
	Allowed  uint64         `json:"allowed"` // packets today
	Blocked  uint64         `json:"blocked"`
	Clients  int            `json:"clients"` // of the VPN
	Warnings []Warning      `json:"warnings"`

	Agent *FromAgent `json:"-"` // nil when it did not answer

	partial bool // something could not be asked: a warning that is not here may still be true
}

// FromAgent is what only the metrics need of the agent.
type FromAgent struct {
	Allowed, Blocked uint64 // packets since the agent started: they go on at midnight and with a new ruleset
	Tunnels          []TunnelState
}

// TunnelState is a tunnel to another office that is on.
type TunnelState struct {
	ID   model.ID
	Name string
	Up   bool // all its networks
}

// Rate is a network device with its traffic now, in bits per second.
type Rate struct {
	agent.Link
	In  float64 `json:"in"`
	Out float64 `json:"out"`
}

// Feature is a part of the firewall: off, active or failed.
type Feature struct {
	Name    string `json:"name"`
	State   string `json:"state"`
	Problem string `json:"problem,omitempty"`
}

// Warning is something that needs attention.
type Warning struct {
	Message string `json:"message"`
	Page    string `json:"page,omitempty"` // of the console, where it is solved
	Urgent  bool   `json:"urgent,omitempty"`
	// Event is its name for the messages by mail: a topic, and what of it. Without one it is told only here.
	Event string `json:"-"`
}

// warner adds a warning to the list.
type warner func(page, format string, args ...any) *Warning

// Machine is what the monitor needs to know of the process.
type Machine struct {
	DataDir, LogDir string
	Version         string
	Certificate     *tls.Certificate // of the settings, or the self-signed one
	CertificateFile bool             // the settings name it, and it wins over an uploaded one
}

type monitor struct {
	mu   sync.Mutex
	load Load

	// only the loop uses what follows
	at           time.Time
	busy, total  float64 // of the CPU
	traffic      *agent.Traffic
	links        map[string][2]uint64
	minute       store.Sample
	day          string
	allowed, blk uint64 // of the minutes of today that are stored
}

// Load is the last measure.
func (s *Service) Load() Load {
	s.monitor.mu.Lock()
	defer s.monitor.mu.Unlock()
	return s.monitor.load
}

// Monitor measures until the context ends, and stores each minute.
func (s *Service) Monitor(ctx context.Context) {
	said := ""
	for tick := time.NewTicker(every); ; {
		text := ""
		if err := s.measure(time.Now()); err != nil {
			text = err.Error()
		}
		if text != "" && text != said {
			slog.Error("monitor", "err", text)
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

// since is how much a counter grew; one that is smaller began again.
func since(now, before uint64) uint64 {
	if now < before {
		return now
	}
	return now - before
}

func (s *Service) measure(now time.Time) error {
	m := &s.monitor
	l := Load{At: now.UnixMilli(), System: system(read("/etc/os-release")), Links: []Rate{}, Features: []Feature{}, Warnings: []Warning{}}
	warn := func(page, format string, args ...any) *Warning {
		l.Warnings = append(l.Warnings, Warning{Message: fmt.Sprintf(format, args...), Page: page})
		return &l.Warnings[len(l.Warnings)-1]
	}
	seconds := now.Sub(m.at).Seconds()
	first := m.at.IsZero() || seconds > 60 || seconds <= 0 // or the machine slept: nothing to compare with
	m.at = now

	d, r, problem := s.Store.Current()
	// nobody may be looking when a change is undone. The time spares one that another process is only now putting in use
	if problem == nil && r.State == store.Pending && now.Sub(time.UnixMilli(r.At)) > 5*time.Minute && s.changing.TryLock() {
		_, _ = s.reconcile() // the agent tells it later
		s.changing.Unlock()
	}
	if problem == nil {
		l.Hostname = d.Index()["system"].Data.(*model.System).Hostname
		if d.Index()["console"].Data.(*model.Console).Opened() {
			l.Warnings = append(l.Warnings, Warning{Message: "the console is open to every address, also from the Internet: return to the restriction", Page: "/management/console", Urgent: true})
		}
	}
	busy, total := cpu()
	if !first && total > m.total {
		l.CPU = 100 * (busy - m.busy) / (total - m.total)
	}
	m.busy, m.total = busy, total
	l.Memory, l.Uptime = memory(), uptime()
	for i, dir := range []string{s.Machine.DataDir, s.Machine.LogDir} {
		used, size := disk(dir)
		if i == 0 {
			l.Disk = [2]uint64{used, size}
		}
		if size > 0 && size-used < size/10 {
			warn("", "less than 10%% of the disk of %s is free", dir).Event = "disk " + dir
		}
	}

	// the minute that ended is stored
	if start := now.Truncate(time.Minute).UnixMilli(); start != m.minute.At {
		if m.minute.Seconds > 0 {
			if err := s.Store.AddSample(m.minute, now.AddDate(0, 0, -keepDays).UnixMilli()); err != nil {
				problem = errors.Join(problem, err)
			}
			m.allowed, m.blk = m.allowed+m.minute.Allowed, m.blk+m.minute.Blocked
		}
		m.minute = store.Sample{At: start, Traffic: map[string][2]uint64{}}
	}
	if day := now.Format(time.DateOnly); day != m.day {
		y, mo, dd := now.Date()
		list, err := s.Store.Samples(time.Date(y, mo, dd, 0, 0, 0, 0, now.Location()).UnixMilli())
		if err == nil {
			m.day, m.allowed, m.blk = day, 0, 0
			for _, x := range list {
				if x.At == m.minute.At { // a restart within this minute: go on with it
					m.minute = x
					continue
				}
				m.allowed, m.blk = m.allowed+x.Allowed, m.blk+x.Blocked
			}
		}
		problem = errors.Join(problem, err)
	}

	if s.Agent != nil {
		if err := s.measureAgent(&l, d, first, seconds, warn); err != nil {
			m.traffic, m.links = nil, nil
			l.Features = append(l.Features, Feature{"Packet filter", "failed", err.Error()})
			warn("", "%s", err).Event = "services agent"
			l.partial = true
		}
	}
	if err := s.daily(now); err != nil {
		problem = errors.Join(problem, err)
	}
	if s.Agent != nil {
		s.measureUsage(&l, warn)
		s.measureIPS(&l, now, warn)
		s.warnUpdates(&l, now, warn)
	}
	if d != nil {
		s.measureRemoteLog(&l, d, now, warn)
		s.warnCertificates(now, warn)
	}
	if !first {
		x, all := &m.minute, m.minute.Seconds+seconds
		x.CPU = (x.CPU*x.Seconds + l.CPU*seconds) / all
		if l.Memory[1] > 0 {
			x.Memory = (x.Memory*x.Seconds + 100*float64(l.Memory[0])/float64(l.Memory[1])*seconds) / all
		}
		x.Seconds, x.Clients = all, max(x.Clients, l.Clients)
	}
	l.Allowed, l.Blocked = m.allowed+m.minute.Allowed, m.blk+m.minute.Blocked
	l.partial = l.partial || problem != nil
	m.mu.Lock()
	m.load = l
	m.mu.Unlock()
	return problem
}

func (s *Service) measureAgent(l *Load, d *model.Document, first bool, seconds float64, warn warner) error {
	m := &s.monitor
	traffic, err := s.Agent.Traffic()
	if err != nil {
		return err
	}
	links, err := s.Agent.Links()
	if err != nil {
		return err
	}
	vpn, err := s.Agent.VPN(0)
	if err != nil {
		return err
	}
	if m.traffic != nil && !first {
		m.minute.Allowed += since(traffic.Allowed, m.traffic.Allowed)
		m.minute.Blocked += since(traffic.Blocked, m.traffic.Blocked)
	}
	m.traffic = &traffic
	before := m.links
	m.links = map[string][2]uint64{}
	for _, x := range links {
		r := Rate{Link: x}
		m.links[x.Name] = [2]uint64{x.Received, x.Sent}
		if last, ok := before[x.Name]; ok && !first {
			in, out := since(x.Received, last[0]), since(x.Sent, last[1])
			r.In, r.Out = float64(in)*8/seconds, float64(out)*8/seconds
			sum := m.minute.Traffic[x.Name]
			m.minute.Traffic[x.Name] = [2]uint64{sum[0] + in, sum[1] + out}
		}
		l.Links = append(l.Links, r)
	}
	if d != nil {
		for _, w := range append(linkWarnings(d, links), overlapWarnings(d, links)...) {
			l.Warnings = append(l.Warnings, Warning{Message: w, Page: "/interfaces/interfaces", Event: "links " + w})
		}
	}
	uplinks, err := s.Agent.Uplinks()
	if err != nil {
		return err
	}
	if d != nil {
		l.Uplinks = uplinks.Uplinks
		uplinkWarnings(d, l.Uplinks, warn)
		if err := s.listWarnings(d, warn); err != nil {
			return err
		}
	}
	l.Clients = len(vpn.Connections)
	tunnels, err := s.Agent.Sites()
	if err != nil {
		return err
	}
	all := FromAgent{Allowed: traffic.Allowed, Blocked: traffic.Blocked}
	site := Feature{Name: "Site-to-site VPN", State: "off"}
	for _, x := range tunnels {
		if x.State == "off" || d == nil || d.Index()[x.ID] == nil {
			continue
		}
		if site.State == "off" {
			site.State = "active"
		}
		o := d.Index()[x.ID]
		if o.Data.(model.Tunnel).On() {
			all.Tunnels = append(all.Tunnels, TunnelState{x.ID, o.Name, x.State == "up"})
		}
		page := "/site-to-site/openvpn"
		switch o.Kind {
		case "ipsec_connection":
			page = "/site-to-site/ipsec"
		case "wireguard_site":
			page = "/site-to-site/wireguard"
		}
		switch {
		case !o.Data.(model.Tunnel).On():
		case x.State == "missing" && o.Kind != "vpn_site":
			site.State = "failed"
			warn(page, "the tunnel %s waits for its key", o.Name).Event = "services " + string(x.ID)
		case x.State == "missing":
			site.State = "failed"
			warn(page, "the tunnel %s waits for its file", o.Name).Event = "services " + string(x.ID)
		case x.State == "down":
			site.State = "failed"
			warn(page, "the tunnel %s is down", o.Name).Event = "services " + string(x.ID)
		case x.State == "partial":
			site.State = "failed"
			warn(page, "only some networks of the tunnel %s are up", o.Name).Event = "services " + string(x.ID)
		}
	}
	names, err := s.Agent.Names()
	if err != nil {
		return err
	}
	if d != nil {
		for _, w := range nameWarnings(d, names, time.Now()) {
			if o := d.Index()[w.Object]; o != nil && w.Field == "hostname" {
				l.Warnings = append(l.Warnings, Warning{Message: o.Name + ": " + w.Message, Page: "/definitions/networks"})
			}
		}
	}

	l.Features = append(l.Features, Feature{Name: "Packet filter", State: "active"})
	log := Feature{Name: "Firewall log", State: "active", Problem: traffic.LogProblem}
	for _, unit := range traffic.Idle {
		switch unit {
		case "unbound":
			warn("/services/dns", "the DNS resolver is not running").Event = "services dns"
		case "kea-dhcp4-server":
			warn("/services/dhcp", "the DHCP server is not running").Event = "services dhcp"
		case "chrony":
			warn("/management/time", "chrony, which keeps the clock, is not running").Event = "services clock"
		}
	}
	if traffic.Adrift {
		text := "the clock is not synchronised with a time server"
		if d != nil && d.HasPeriods() {
			text = "the clock is not synchronised: rules with a time period may start and end at the wrong time"
		}
		warn("/management/time", text)
	}
	if log.Problem != "" {
		log.State = "failed"
		warn("", "the firewall log cannot be written: %s", log.Problem).Event = "services log"
	}
	l.Features = append(l.Features, log)
	server := Feature{Name: "OpenVPN", State: "off"}
	switch on := d != nil && d.Index()["vpn"].Data.(*model.VPN).Enabled; {
	case vpn.Running:
		server.State = "active"
	case on:
		server.State, server.Problem = "failed", vpn.Problem
		warn("/remote-access/settings", "the VPN server is not running: %s", vpn.Problem).Event = "services vpn"
	}
	l.Features = append(l.Features, server, s.wireGuardFeature(d, warn), site)
	l.Agent = &all
	return nil
}

// measureUsage tells what FollowUsage found, so that ntopng never holds the monitor back.
func (s *Service) measureUsage(l *Load, warn warner) {
	st, err := s.Usage()
	if err != nil {
		return
	}
	f := Feature{Name: "Network usage", State: st.State, Problem: st.Problem}
	switch st.State {
	case agent.UsageStarting:
		f.State = "off"
	case agent.UsageMissing:
		f.State, f.Problem = "failed", "ntopng is not installed"
		warn("/reporting/usage-settings", "network usage does not run: ntopng is not installed").Event = "services usage"
	case agent.UsageFailed:
		warn("/reporting/usage-settings", "network usage does not run: %s", st.Problem).Event = "services usage"
	}
	if st.DiskFull && st.State != agent.UsageOff {
		warn("/reporting/usage-settings", "the disk is nearly full: the history of the network usage is not written")
	}
	l.Features = append(l.Features, f)
}

// Warnings are those of the configuration, and of the names that the name servers do not answer.
func (s *Service) Warnings(d *model.Document) model.Issues {
	out := d.Warnings()
	if s.Agent != nil {
		if names, err := s.Agent.Names(); err == nil { // without the agent the dashboard says so
			out = append(out, nameWarnings(d, names, time.Now())...)
		}
	}
	_, periods := s.Periods(d)
	for _, o := range d.Objects {
		if x, ok := o.Data.(*model.Rule); ok && x.Enabled {
			if p, known := periods[x.Period]; known && p.ChangesIn == 0 && !p.Holds {
				out = append(out, model.Issue{Object: o.ID, Field: "period", Message: "its time period is over: the rule will not match again"})
			}
		}
	}
	return out
}

// linkWarnings are the enabled interfaces that carry nothing: without their card, or without a cable. A VLAN is told
// by its card, unless the card is no interface itself.
func linkWarnings(d *model.Document, links []agent.Link) (out []string) {
	told := map[string]bool{}
	for _, vlan := range []bool{false, true} {
		for _, o := range d.Objects {
			x, ok := o.Data.(*model.Interface)
			if !ok || !x.Enabled || x.VLAN != 0 != vlan || told[x.Device] {
				continue
			}
			i := slices.IndexFunc(links, func(l agent.Link) bool { return l.Name == x.Device })
			switch {
			case i < 0:
				out = append(out, fmt.Sprintf("the interface %s has no card: this machine has no %s", o.Name, x.Device))
			case !links[i].Carrier:
				out = append(out, fmt.Sprintf("the interface %s is disconnected: %s has no cable, or the other end is off", o.Name, x.Device))
			default:
				continue
			}
			told[x.Device] = true
		}
	}
	return out
}

// overlapWarnings are the interfaces that got by DHCP an address of the network of another one: replies go the wrong way.
func overlapWarnings(d *model.Document, links []agent.Link) (out []string) {
	for _, o := range d.Objects {
		x, ok := o.Data.(*model.Interface)
		if !ok || !x.Enabled || x.VLAN != 0 || x.IPv4.Mode != model.ModeDHCP {
			continue
		}
		i := slices.IndexFunc(links, func(l agent.Link) bool { return l.Name == x.Device })
		if i < 0 {
			continue
		}
		for _, p := range d.Objects {
			y, ok := p.Data.(*model.Interface)
			if !ok || !y.Enabled || y.IPv4.Mode != model.ModeStatic {
				continue
			}
			for _, a := range links[i].Addresses {
				if a.Overlaps(y.IPv4.Address) {
					out = append(out, fmt.Sprintf("the interface %s got the address %s, which is in the network of %s: change one of them", o.Name, a, p.Name))
				}
			}
		}
	}
	return out
}

// staleNames is how long a name may go without an answer before somebody is told: its last addresses are in use.
const staleNames = 15 * time.Minute

func nameWarnings(d *model.Document, names map[string]agent.Name, now time.Time) (out model.Issues) {
	for _, o := range d.Objects {
		name := ""
		switch x := o.Data.(type) {
		case *model.DNSHost:
			name = x.Hostname
		case *model.DNSGroup:
			name = x.Hostname
		}
		n := names[name]
		if n.Problem == "" { // also one that was not asked yet
			continue
		}
		if len(n.Addresses) > 0 {
			if now.Sub(n.Since) < staleNames {
				continue
			}
			out = append(out, model.Issue{Object: o.ID, Field: "hostname", Message: "the last addresses are in use, for the name is not answered: " + n.Problem})
			continue
		}
		out = append(out, model.Issue{Object: o.ID, Field: "hostname", Message: "no rule matches through this name, it was never resolved: " + n.Problem})
		for _, u := range d.Reach(o.ID) {
			out = append(out, model.Issue{Object: u.ID, Message: fmt.Sprintf("it does not match through %s, whose name was never resolved", o.Name)})
		}
	}
	return out
}

func (s *Service) warnCertificates(now time.Time, warn warner) {
	days := func(end time.Time) int { return int(math.Ceil(end.Sub(now).Hours() / 24)) }
	tell := func(w *Warning, end time.Time, what string) {
		if end.Sub(now) < soonMail {
			w.Event = "certificates " + what
		}
	}
	if c, _ := s.Certificate(); c != nil && c.Leaf.NotAfter.Sub(now) < soon {
		end := c.Leaf.NotAfter
		tell(warn("/management/certificate", "the certificate of the console ends in %d days", days(end)), end, "console")
	}
	list, err := s.Store.Accounts()
	if err != nil {
		return
	}
	for _, a := range list {
		if end := time.UnixMilli(a.VPNExpires); a.VPN && a.Enabled && a.VPNExpires > 0 && end.Sub(now) < soon {
			tell(warn("/definitions/users", "the VPN client file of %s ends in %d days", a.Username, days(end)), end, a.Username)
		}
	}
}

// Point is a part of a chart, as averages. A part where the firewall did not measure is absent.
type Point struct {
	At      int64                 `json:"at"`
	CPU     float64               `json:"cpu"`
	Memory  float64               `json:"memory"`
	Allowed float64               `json:"allowed"` // packets per second
	Blocked float64               `json:"blocked"`
	Clients int                   `json:"clients"` // the most
	Traffic map[string][2]float64 `json:"traffic"` // bits per second received and sent
}

// Chart is a period in equal parts.
type Chart struct {
	From   int64   `json:"from"`
	Step   int64   `json:"step"`
	Points []Point `json:"points"`
}

var periods = map[string][2]time.Duration{"hour": {time.Hour, time.Minute}, "day": {24 * time.Hour, 5 * time.Minute}, "week": {7 * 24 * time.Hour, 30 * time.Minute}}

// Chart gives the last hour, day or week.
func (s *Service) Chart(period string) (Chart, error) {
	p, ok := periods[period]
	if !ok {
		return Chart{}, store.ErrNotFound
	}
	step := p[1].Milliseconds()
	from := (s.Now().Add(-p[0]).UnixMilli()/step + 1) * step
	c := Chart{From: from, Step: step, Points: []Point{}}
	list, err := s.Store.Samples(from)
	for len(list) > 0 {
		n := slices.IndexFunc(list, func(x store.Sample) bool { return x.At/step != list[0].At/step })
		if n < 0 {
			n = len(list)
		}
		part := list[:n]
		list = list[n:]
		x, seconds := Point{At: part[0].At / step * step, Traffic: map[string][2]float64{}}, 0.0
		for _, s := range part {
			seconds += s.Seconds
			x.CPU, x.Memory = x.CPU+s.CPU*s.Seconds, x.Memory+s.Memory*s.Seconds
			x.Allowed, x.Blocked, x.Clients = x.Allowed+float64(s.Allowed), x.Blocked+float64(s.Blocked), max(x.Clients, s.Clients)
			for name, n := range s.Traffic {
				sum := x.Traffic[name]
				x.Traffic[name] = [2]float64{sum[0] + 8*float64(n[0]), sum[1] + 8*float64(n[1])}
			}
		}
		if seconds == 0 {
			continue
		}
		x.CPU, x.Memory, x.Allowed, x.Blocked = x.CPU/seconds, x.Memory/seconds, x.Allowed/seconds, x.Blocked/seconds
		for name, n := range x.Traffic {
			x.Traffic[name] = [2]float64{n[0] / seconds, n[1] / seconds}
		}
		c.Points = append(c.Points, x)
	}
	return c, err
}

func read(file string) string {
	b, _ := os.ReadFile(file) // a machine without /proc shows zeros
	return string(b)
}

func cpu() (busy, total float64) {
	line, _, _ := strings.Cut(read("/proc/stat"), "\n")
	for i, f := range strings.Fields(line) {
		n, err := strconv.ParseFloat(f, 64)
		if err != nil || i > 8 { // after the eighth they are already in the first ones
			continue
		}
		total += n
		if i != 4 && i != 5 { // idle, and waiting for the disk
			busy += n
		}
	}
	return
}

func memory() (out [2]uint64) {
	values := map[string]uint64{}
	for line := range strings.Lines(read("/proc/meminfo")) {
		if f := strings.Fields(line); len(f) > 1 {
			n, _ := strconv.ParseUint(f[1], 10, 64)
			values[f[0]] = n << 10
		}
	}
	total := values["MemTotal:"]
	return [2]uint64{total - min(total, values["MemAvailable:"]), total}
}

func uptime() float64 {
	first, _, _ := strings.Cut(read("/proc/uptime"), " ")
	n, _ := strconv.ParseFloat(first, 64)
	return n
}

// system is the name in an os-release, with the point release that Debian writes apart.
func system(release string) string {
	values := map[string]string{}
	for line := range strings.Lines(release) {
		key, value, _ := strings.Cut(strings.TrimSpace(line), "=")
		values[key] = strings.Trim(value, `"`)
	}
	if full := values["DEBIAN_VERSION_FULL"]; full != "" {
		return strings.Replace(values["PRETTY_NAME"], " "+values["VERSION_ID"]+" ", " "+full+" ", 1)
	}
	return values["PRETTY_NAME"]
}

func disk(dir string) (used, size uint64) {
	var st unix.Statfs_t
	if unix.Statfs(dir, &st) != nil {
		return 0, 0
	}
	b := uint64(st.Bsize)
	return (st.Blocks - st.Bfree) * b, (st.Blocks - st.Bfree + st.Bavail) * b
}
