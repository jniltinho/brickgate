package agent

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"

	"brickgate/internal/model"
	"brickgate/internal/render"
)

// UsageService is ntopng as the machine sees it.
type UsageService struct {
	Version string // of the package; empty: not installed
	Running bool
	Problem string // why it ended
}

// The states of UsageStatus.
const (
	UsageOff      = "off"
	UsageMissing  = "missing" // ntopng is not installed
	UsageStarting = "starting"
	UsageActive   = "active"
	UsageFailed   = "failed"
)

// UsageStatus is what the console gets. Token is a secret between it, the agent and ntopng: it lives in memory only.
type UsageStatus struct {
	State   string    `json:"state"`
	Problem string    `json:"problem,omitempty"`
	Version string    `json:"version,omitempty"`
	Since   time.Time `json:"since"`
	Token   string    `json:"token,omitempty"`
}

const (
	usageTick  = 10 * time.Second
	usageLeast = 5 * time.Minute // between two restarts of one that does not answer, and the longest wait after a failure
	usageDeaf  = 3               // questions without an answer
)

// usage keeps ntopng as the configuration wants it. Nothing here holds a change back or refuses it.
type usage struct {
	sys    System
	socket string // of its Redis
	url    string
	dir    string // where it writes
	client *http.Client
	wake   chan struct{}

	mu   sync.Mutex
	want string   // the options; empty: off
	devs []string // that are watched, with the cards of the VLANs
	st   UsageStatus
	stop func()

	// only of the loop
	running string // the options it was started with
	next    time.Time
	started time.Time
	tries   int
	silent  int
	apart   map[string][]int // by device: what joined its packets before
}

func newUsage(sys System) *usage {
	return &usage{sys: sys, socket: render.UsageSocket, dir: render.UsageDir,
		url:  "http://" + render.UsageAddress + "/lua/rest/v2/get/ntopng/interfaces.lua",
		wake: make(chan struct{}, 1), st: UsageStatus{State: UsageOff}, apart: map[string][]int{},
		client: &http.Client{Timeout: usageTick, Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (u *usage) status() UsageStatus {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.st
}

// use follows the configuration in use. It only wakes the loop, so that a change never waits for ntopng.
func (u *usage) use(d *model.Document, f render.Facts) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.want, u.devs = render.Usage(d, f, memory()), nil
	if u.want != "" {
		i := d.Index()
		for _, id := range i["usage"].Data.(*model.Usage).Interfaces {
			n := i[id].Data.(*model.Interface)
			for _, name := range []string{n.Link(), n.Device} {
				if !slices.Contains(u.devs, name) {
					u.devs = append(u.devs, name)
				}
			}
		}
	}
	if u.stop == nil && u.want != "" {
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		u.stop = func() { cancel(); <-done }
		go func() {
			defer close(done)
			u.run(ctx)
		}()
	}
	select {
	case u.wake <- struct{}{}:
	default: // it will look anyway
	}
}

// close stops ntopng and waits for it.
func (u *usage) close() {
	u.mu.Lock()
	stop := u.stop
	u.stop, u.want = nil, ""
	u.mu.Unlock()
	if stop != nil {
		stop()
	}
}

func (u *usage) run(ctx context.Context) {
	tick := time.NewTicker(usageTick)
	defer tick.Stop()
	for ctx.Err() == nil {
		u.step(ctx)
		select {
		case <-ctx.Done():
		case <-u.wake:
		case <-tick.C:
		}
	}
	u.off()
}

func (u *usage) off() {
	if err := u.sys.PrepareUsage(""); err != nil {
		slog.Error("ntopng was not stopped", "err", err)
	}
	u.separate(nil)
	u.running, u.next, u.tries = "", time.Time{}, 0
	u.set(UsageStatus{State: UsageOff})
}

// separate sees that ntopng gets the packets of these devices as they were on the wire. The kernel joins packets of one
// connection, and ntopng drops what is larger than the MTU: a thousandth of a download would count. The others get back
// what they had. shortcut: after a crash of the agent it stays off until the machine starts again; it only costs speed.
func (u *usage) separate(devices []string) {
	for name, had := range u.apart {
		if !slices.Contains(devices, name) {
			if _, err := u.sys.Offload(name, had, true); err != nil && !errors.Is(err, unix.ENODEV) {
				slog.Warn("the offload of a card was not returned", "card", name, "err", err)
			}
			delete(u.apart, name)
		}
	}
	for _, name := range devices {
		changed, err := u.sys.Offload(name, []int{0, 1, 2}, false) // again and again: a VLAN may be a new device
		if err != nil && !errors.Is(err, unix.ENODEV) {
			slog.Warn("network usage may be incomplete: packets of a card are joined", "card", name, "err", err)
		}
		if _, known := u.apart[name]; !known || len(changed) > 0 {
			u.apart[name] = changed
		}
	}
}

func (u *usage) set(st UsageStatus) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.st.State != st.State && st.State != UsageOff {
		slog.Info("ntopng", "state", st.State, "problem", st.Problem)
	}
	u.st = st
}

// step looks once, and does what is missing.
func (u *usage) step(ctx context.Context) {
	u.mu.Lock()
	want, devs, st := u.want, u.devs, u.st
	u.mu.Unlock()
	if want == "" {
		if st.State != UsageOff {
			u.off()
		}
		return
	}
	now, err := u.sys.Usage()
	if now.Version == "" {
		devs = nil
	}
	u.separate(devs)
	switch {
	case err != nil:
		st.State, st.Problem = UsageFailed, err.Error()
	case now.Version == "":
		u.running = ""
		st = UsageStatus{State: UsageMissing}
	case u.running == want && now.Running:
		st = u.watch(ctx, st)
	default:
		if u.running == want { // it ended by itself, or never began
			if st.State != UsageFailed {
				st.State, st.Problem = UsageFailed, now.Problem
			}
			if time.Now().Before(u.next) {
				break
			}
		}
		st = u.start(want, st)
	}
	st.Version = now.Version
	if ctx.Err() == nil {
		u.set(st)
	}
}

// watch asks one that runs whether it still answers.
func (u *usage) watch(ctx context.Context, st UsageStatus) UsageStatus {
	if u.keeps() {
		if err := u.sys.PrepareUsage(""); err != nil {
			slog.Error("ntopng was not stopped", "err", err)
		}
		u.later()
		return UsageStatus{State: UsageFailed, Problem: "ntopng wrote a history of hosts to the disk, which it was told not to: it was stopped, and the history deleted"}
	}
	err := u.ask(ctx, st.Token)
	if err == nil {
		u.silent = 0
		if time.Since(u.started) > usageLeast {
			u.tries = 0
		}
		if st.State != UsageActive {
			st.State, st.Problem, st.Since = UsageActive, "", time.Now()
		}
		return st
	}
	if u.silent++; u.silent < usageDeaf {
		return st
	}
	st.State, st.Problem = UsageFailed, "ntopng does not answer: "+err.Error()
	if time.Since(u.started) >= usageLeast {
		problem := st.Problem
		if st = u.start(u.running, st); st.State == UsageStarting {
			st.State, st.Problem = UsageFailed, problem
		}
	}
	return st
}

// ask is the smallest question. A wrong token gets a redirect and not an error.
func (u *usage) ask(ctx context.Context, token string) error {
	r, err := http.NewRequestWithContext(ctx, "GET", u.url, nil)
	if err != nil {
		return err
	}
	r.Header.Set("Authorization", "Token "+token)
	res, err := u.client.Do(r)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var out struct {
		RC *int `json:"rc"`
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("it answers with the status %d", res.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&out); err != nil || out.RC == nil || *out.RC != 0 {
		return errors.New("its answer is not understood")
	}
	return nil
}

// keeps tells whether a series of a host is on the disk. Those of an interface lie directly in N/rrd.
func (u *usage) keeps() bool {
	found := errors.New("found")
	err := filepath.WalkDir(u.dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return nil // it comes and goes
		}
		if rel, _ := filepath.Rel(u.dir, path); strings.HasSuffix(path, ".rrd") && strings.Count(rel, "/") > 2 {
			return found
		}
		return nil
	})
	return errors.Is(err, found)
}

func (u *usage) later() {
	u.next = time.Now().Add(min(usageTick<<min(u.tries, 10), usageLeast))
	u.tries++
}

// start begins with an empty Redis and a new token.
func (u *usage) start(want string, st UsageStatus) UsageStatus {
	u.running, u.started, u.silent = want, time.Now(), 0
	u.later()
	b := make([]byte, 48)
	_, _ = rand.Read(b) // never fails (crypto/rand)
	token, admin, own := hex.EncodeToString(b[:16]), hex.EncodeToString(b[16:32]), hex.EncodeToString(b[32:])
	err := u.sys.PrepareUsage(want)
	if err == nil {
		err = u.seed(token, admin, own)
	}
	if err == nil {
		err = u.sys.StartUsage()
	}
	if err != nil {
		return UsageStatus{State: UsageFailed, Problem: err.Error()}
	}
	if st.State == UsageFailed {
		return UsageStatus{State: UsageFailed, Problem: st.Problem, Token: token} // until it answers
	}
	return UsageStatus{State: UsageStarting, Token: token}
}

// seed writes what ntopng reads when it starts: an administrator whose password nobody knows, the user of the console
// with its token, and no series on the disk. Without it the first one to come would sign in with a known password.
func (u *usage) seed(token, admin, own string) error {
	var c net.Conn
	for start := time.Now(); ; time.Sleep(50 * time.Millisecond) {
		var err error
		if c, err = net.Dial("unix", u.socket); err == nil {
			break
		}
		if time.Since(start) > 5*time.Second {
			return fmt.Errorf("the Redis of ntopng does not answer: %w", err)
		}
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	const everywhere = "0.0.0.0/0,::/0" // the address of the question; it only listens on this machine
	set := func(prefix string, pairs ...string) (out [][]string) {
		for i := 0; i < len(pairs); i += 2 {
			out = append(out, []string{"SET", prefix + pairs[i], pairs[i+1]})
		}
		return
	}
	commands := append(set("ntopng.user.admin.", "password", admin, "full_name", "admin", "group", "administrator", "allowed_nets", everywhere),
		set("ntopng.user.brickgate.", "password", own, "full_name", "brickgate", "group", "unprivileged", "allowed_nets", everywhere, "allow_alerts", "1", "api_token", token)...)
	commands = append(commands, set("ntopng.prefs.", "admin_password_changed", "1", "hosts_ts_creation", "off", "interface_rrd_creation", "0",
		"host_ndpi_timeseries_creation", "none", "interface_ndpi_timeseries_creation", "none", "l2_device_rrd_creation", "0",
		"internals_rrd_creation", "0", "system_probes_timeseries", "0")...)
	commands = append(commands, []string{"HSET", "ntopng.api_tokens", token, "brickgate"})
	answers := bufio.NewReader(c)
	for _, words := range commands {
		var b strings.Builder
		fmt.Fprintf(&b, "*%d\r\n", len(words))
		for _, w := range words {
			fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(w), w)
		}
		if _, err := io.WriteString(c, b.String()); err != nil {
			return err
		}
		if line, err := answers.ReadString('\n'); err != nil {
			return err
		} else if line[0] != '+' && line[0] != ':' {
			return fmt.Errorf("the Redis of ntopng refused a setting: %s", strings.TrimSpace(line)) // never what was set
		}
	}
	return nil
}

// memory is that of the machine, in bytes.
func memory() uint64 {
	b, _ := os.ReadFile("/proc/meminfo")
	var kB uint64
	_, _ = fmt.Sscanf(string(b), "MemTotal: %d kB", &kB)
	return kB * 1024
}

const (
	usageUnit    = "brickgate-usage.service"
	usageRedis   = "brickgate-usage-redis.service"
	usageOptions = "/run/brickgate/ntopng.conf"
)

// Usage asks the package system and systemd.
func (l Linux) Usage() (UsageService, error) {
	out, err := l.run("", "dpkg-query", "-W", "-f", "${db:Status-Status} ${Version}", "ntopng")
	version, ok := strings.CutPrefix(strings.TrimSpace(out), "installed ")
	if err != nil || !ok {
		return UsageService{}, nil // dpkg-query fails for a package that it does not know
	}
	out, err = l.run("", "systemctl", "show", "-p", "ActiveState,Result", usageUnit)
	if err != nil {
		return UsageService{}, err
	}
	s := UsageService{Version: version, Running: strings.Contains(out, "ActiveState=active")}
	switch {
	case s.Running:
	case strings.Contains(out, "Result=oom-kill"):
		s.Problem = "the memory for ntopng is not enough"
	default:
		last, _ := l.run("", "journalctl", "-u", usageUnit, "-n", "1", "-o", "cat", "--no-pager", "SYSLOG_IDENTIFIER=ntopng")
		s.Problem = strings.TrimSpace("ntopng ended. " + strings.ToValidUTF8(last, "?"))
	}
	return s, nil
}

// PrepareUsage stops ntopng and forgets what it wrote; with options it also starts its Redis, which is then empty.
func (l Linux) PrepareUsage(options string) error {
	if _, err := l.run("", "systemctl", "stop", usageUnit, usageRedis); err != nil {
		return err
	}
	files, err := os.ReadDir(render.UsageDir)
	if errors.Is(err, fs.ErrNotExist) {
		err = nil
	}
	for _, f := range files {
		err = errors.Join(err, os.RemoveAll(filepath.Join(render.UsageDir, f.Name())))
	}
	if options == "" || err != nil {
		return err
	}
	if _, err := file(usageOptions, options); err != nil {
		return err
	}
	_, err = l.run("", "systemctl", "start", usageRedis)
	return err
}

// StartUsage starts ntopng.
func (l Linux) StartUsage() error {
	_, err := l.run("", "systemctl", "start", usageUnit)
	return err
}
