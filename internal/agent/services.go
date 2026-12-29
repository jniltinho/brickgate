package agent

import (
	"bufio"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"brickgate/internal/clock"
	"brickgate/internal/model"
	"brickgate/internal/render"
)

// program is a service of Debian that runs with a file of BrickGate. The file is where the AppArmor profile of the
// program lets it read.
type program struct {
	unit, file, start string
	check             []string
}

var (
	resolver = program{"unbound", "/etc/unbound/brickgate.conf",
		"/usr/sbin/unbound -d -p -c ",
		[]string{"unbound-checkconf"}}
	// Kea names its PID file after this one, and AppArmor lets it write only the one of Debian
	leaser = program{"kea-dhcp4-server", "/etc/kea/brickgate/kea-dhcp4.conf",
		"/usr/sbin/kea-dhcp4 -c ",
		// as its user: under AppArmor not even root enters the directory
		[]string{"setpriv", "--reuid=_kea", "--regid=_kea", "--clear-groups", "kea-dhcp4", "-t"}}
	timer = program{"chrony", "/etc/chrony/brickgate.conf",
		"!/usr/sbin/chronyd -F 1 -f ",
		[]string{"chronyd", "-p", "-f"}}
)

// At a start, what waits for the network (Kea among others) would wait two minutes and leave a failed service: no
// interface of the firewall is required, because one without a cable must not hold the others. Kea looks for its
// addresses by itself.
const (
	onlineFile = "/etc/systemd/system/systemd-networkd-wait-online.service.d/brickgate.conf"
	onlineText = "# Written by brickgate: a change made here is lost.\n[Service]\nExecStart=\nExecStart=/usr/lib/systemd/systemd-networkd-wait-online --any --timeout=5\nSuccessExitStatus=1\n"
)

func (p program) dropIn() string {
	return "/etc/systemd/system/" + p.unit + ".service.d/brickgate.conf"
}

// Services implements System.
func (l Linux) Services(s render.Services) error {
	if len(l.Prefix) > 0 {
		return nil // a test in a network namespace: systemd belongs to the whole machine
	}
	own := s != render.Services{}
	programs := []struct {
		program
		text string
	}{{resolver, s.DNS}, {leaser, s.DHCP}, {timer, s.Time}}
	online := onlineText
	if !own {
		online = ""
	}
	waits, err := file(onlineFile, online)
	if err != nil {
		return err
	}
	reload := waits
	for _, p := range programs {
		text := ""
		if own {
			text = fmt.Sprintf("# Written by brickgate: a change made here is lost.\n[Unit]\nConditionPathExists=%s\nStartLimitIntervalSec=0\n[Service]\nExecStart=\nExecStart=%s%s\nRestart=on-failure\nRestartSec=5\n", p.file, p.start, p.file)
		}
		changed, err := file(p.dropIn(), text)
		if err != nil {
			return err
		}
		reload = reload || changed
	}
	if reload {
		if _, err := l.run("", "systemctl", "daemon-reload"); err != nil {
			return err
		}
	}
	if waits && own { // it may wait since the package was installed, or have failed: once more, in our way
		if _, err := l.run("", "systemctl", "restart", "--no-block", "systemd-networkd-wait-online.service"); err != nil {
			return err
		}
	}
	var problem error
	for _, p := range programs {
		problem = errors.Join(problem, l.runs(p.program, p.text, reload, own))
	}
	return problem
}

// runs gives a program its file, and starts it, or stops it when there is none.
func (l Linux) runs(p program, text string, again, own bool) error {
	changed, err := file(p.file, text)
	if err != nil {
		return err
	}
	if text == "" && filepath.Base(filepath.Dir(p.file)) == "brickgate" {
		_ = os.Remove(filepath.Dir(p.file)) // a directory of ours, empty now
	}
	if text != "" && changed {
		if out, err := l.run("", p.check[0], append(slices.Clone(p.check[1:]), p.file)...); err != nil {
			return fmt.Errorf("%s refuses its configuration: %w %s", p.unit, err, out)
		}
	}
	switch on := l.active(p.unit); {
	case text != "" && (changed || again || !on), text == "" && again && !own: // or as Debian runs it, when nothing is ours
		_, err = l.run("", "systemctl", "restart", p.unit+".service")
		if err != nil && !own { // ours is gone, which is what was asked: what Debian itself cannot start holds nothing up
			slog.Warn("a service of the system, given back", "err", err)
			err = nil
		}
	case text == "" && own: // also one that failed as Debian started it, or is about to be tried again
		if _, err = l.run("", "systemctl", "stop", p.unit+".service"); !on {
			err = nil
		}
		_, _ = l.run("", "systemctl", "reset-failed", p.unit+".service")
	}
	return err
}

// Idle implements System: which of the services should run and do not.
func (l Linux) Idle(s render.Services) (idle []string) {
	for unit, text := range map[string]string{resolver.unit: s.DNS, leaser.unit: s.DHCP, timer.unit: s.Time} {
		if text != "" && !l.active(unit) {
			idle = append(idle, unit)
		}
	}
	slices.Sort(idle)
	return idle
}

// ForgetNames implements System: the resolver starts again, without its cache.
func (l Linux) ForgetNames() error {
	_, err := l.run("", "systemctl", "try-restart", resolver.unit+".service")
	return err
}

// Lease is an address that the DHCP server gave to a host.
type Lease struct {
	Address netip.Addr `json:"address"`
	MAC     string     `json:"mac"`
	Name    string     `json:"name,omitempty"` // as the host calls itself
	Until   time.Time  `json:"until"`
}

// Leases implements System.
func (Linux) Leases() ([]Lease, error) { return leases(render.LeasesFile, time.Now()) }

// leases reads the files of Kea: what it writes now, and what it is cleaning up. A later line wins.
func leases(name string, now time.Time) ([]Lease, error) {
	known := map[netip.Addr]Lease{}
	files, err := leaseFiles(name)
	if err != nil {
		return nil, err
	}
	for _, h := range files {
		column := map[string]int{}
		for s := bufio.NewScanner(h); s.Scan(); {
			f := strings.Split(s.Text(), ",") // Kea writes a comma inside a name as &#x2c
			if len(column) == 0 {
				for i, c := range f {
					column[c] = i
				}
				continue
			}
			if len(f) < len(column) {
				continue // half a line: Kea is writing it
			}
			get := func(c string) string {
				if i, ok := column[c]; ok {
					return f[i]
				}
				return ""
			}
			a, err := netip.ParseAddr(get("address"))
			until, wrong := strconv.ParseInt(get("expire"), 10, 64)
			if err != nil || wrong != nil {
				continue
			}
			if get("state") != "0" || get("valid_lifetime") == "0" || !time.Unix(until, 0).After(now) { // declined or given back
				delete(known, a)
				continue
			}
			known[a] = Lease{a, get("hwaddr"), strings.TrimSuffix(get("hostname"), "."), time.Unix(until, 0).UTC()}
		}
		h.Close()
	}
	out := make([]Lease, 0, len(known))
	for _, l := range known {
		out = append(out, l)
	}
	slices.SortFunc(out, func(a, b Lease) int { return a.Address.Compare(b.Address) })
	return out, nil
}

// leaseFiles opens what there is, the oldest first. Kea renames them while it cleans up: they are of one moment only when
// the names still lead to the same files after all were opened.
func leaseFiles(name string) ([]*os.File, error) {
	ends := []string{".completed", ".2", ".1", ""}
	look := func() (list [4]os.FileInfo) {
		for i, end := range ends {
			list[i], _ = os.Stat(name + end)
		}
		return
	}
	for range 50 {
		before, files := look(), []*os.File{}
		which := []int{1, 2, 3}
		if before[0] != nil {
			which = []int{0, 3}
		}
		var failed error
		same := true
		for _, i := range which {
			h, err := os.Open(name + ends[i])
			if err == nil {
				files = append(files, h)
				x, _ := h.Stat() // what is open keeps its number, which a new file cannot get then
				same = same && x != nil && before[i] != nil && os.SameFile(x, before[i])
			} else if errors.Is(err, fs.ErrNotExist) {
				same = same && before[i] == nil
			} else {
				failed = err
			}
		}
		for i, x := range look() {
			same = same && (x == nil) == (before[i] == nil) && (x == nil || os.SameFile(x, before[i]))
		}
		if same && failed == nil {
			return files, nil
		}
		for _, h := range files {
			h.Close()
		}
		if failed != nil {
			return nil, failed
		}
		time.Sleep(20 * time.Millisecond)
	}
	return nil, errors.New("the leases of the DHCP server change too fast to be read")
}

// leased refuses a new static address that another host holds now: Kea would not take it back.
func (a *Agent) leased(d *model.Document) error {
	var now []Lease
	var issues model.Issues
	before := model.Index{}
	if a.good != nil {
		before = a.good.Document.Index()
	}
	for _, o := range d.Objects {
		x, ok := o.Data.(*model.Host)
		if !ok || x.DHCP == "" {
			continue
		}
		if old := before[o.ID]; old != nil {
			if y, ok := old.Data.(*model.Host); ok && y.DHCP == x.DHCP && y.IPv4 == x.IPv4 && slices.Equal(y.MACs, x.MACs) {
				continue
			}
		}
		if now == nil {
			var err error
			if now, err = a.sys.Leases(); err != nil {
				return err
			}
		}
		for _, l := range now {
			if l.Address == x.IPv4 && !slices.Contains(x.MACs, l.MAC) {
				zone, err := clock.Zone(d.Index()["system"].Data.(*model.System).TimeZone)
				if err != nil {
					zone = time.UTC
				}
				issues = append(issues, model.Issue{Object: o.ID, Name: o.Name, Field: "ipv4",
					Message: fmt.Sprintf("%s has this address until %s", cmp.Or(l.Name, l.MAC), l.Until.In(zone).Format("2006-01-02 15:04"))})
			}
		}
	}
	if issues != nil {
		return issues
	}
	return nil
}
