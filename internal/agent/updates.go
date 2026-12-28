package agent

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	updateTick  = 5 * time.Second
	updateRead  = 10 * time.Minute // the list is read again, also when nothing seems to have changed
	updateDaily = 25 * time.Hour   // without a check that worked, the agent makes one
	updateRetry = time.Hour
	updateStep  = 64 << 10 // of the output, by question
)

var (
	// ErrUpdating means that apt runs already.
	ErrUpdating = errors.New("an update is running already")
	// ErrNoUpdate refuses a name that is not in the list.
	ErrNoUpdate = errors.New("the list of updates changed: choose again")
)

// Package is one that has a newer version.
type Package struct {
	Name     string `json:"name"`
	Summary  string `json:"summary"`
	From     string `json:"from,omitempty"` // empty: another one needs it, and it is new
	To       string `json:"to"`
	Origin   string `json:"origin"`
	Security bool   `json:"security"`
	Size     int64  `json:"size"`            // to download
	State    string `json:"state,omitempty"` // in a job: waiting, unpacking, configuring, done
}

// Packages is what the lists of the machine say.
type Packages struct {
	List    []Package
	Held    int      // newer versions that would remove something
	Restart []string // programs that run a version from before an update; "kernel" too
}

// Update is what to do: look for newer versions, or install all of them, or some.
type Update struct {
	Check bool     `json:"check"`
	All   bool     `json:"all"`
	Names []string `json:"names"`
}

// UpdateJob is the last time that apt ran for the console.
type UpdateJob struct {
	ID       int64     `json:"id"`
	Check    bool      `json:"check"`
	Packages []Package `json:"packages,omitempty"`
	Started  time.Time `json:"started"`
	Ended    time.Time `json:"ended,omitzero"`
	Running  bool      `json:"running"`
	Percent  float64   `json:"percent"`
	Step     string    `json:"step,omitempty"` // download, install
	Code     int       `json:"code"`           // of apt; -1: it was interrupted
	Problem  string    `json:"problem,omitempty"`
	Size     int64     `json:"size"` // of the output
}

// UpdateStatus is what the console gets.
type UpdateStatus struct {
	Ready    bool       `json:"ready"` // the list was read since the last job
	Packages []Package  `json:"packages"`
	Held     int        `json:"held"`
	Restart  []string   `json:"restart"`
	Checked  time.Time  `json:"checked,omitzero"` // the last check that worked
	Problem  string     `json:"problem,omitempty"`
	Job      *UpdateJob `json:"job,omitempty"`
}

// updates keeps the list, and the files of the last job: what apt runs in goes on without this process.
type updates struct {
	sys System
	dir string

	mu      sync.Mutex
	st      UpdateStatus
	job     *UpdateJob // as it was started
	changed time.Time  // of the machine, when the list was read
	read    time.Time
	tried   time.Time // the last check of the agent itself
}

func newUpdates(sys System, dir string) *updates {
	u := &updates{sys: sys, dir: dir, st: UpdateStatus{Packages: []Package{}, Restart: []string{}}}
	if b, err := os.ReadFile(u.file("job")); err == nil {
		job := &UpdateJob{}
		if json.Unmarshal(b, job) == nil {
			u.job = job
		}
	}
	return u
}

func (u *updates) file(name string) string { return filepath.Join(u.dir, "update."+name) }

func (u *updates) status() UpdateStatus {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.now()
}

// now adds what the files say of the job; the caller has the lock.
func (u *updates) now() UpdateStatus {
	st := u.st
	if u.job == nil {
		return st
	}
	job := *u.job
	job.Packages = slices.Clone(job.Packages)
	// asked before the files are read: one that ends in between has written its code by then
	running := u.sys.Updating()
	progress, _ := os.ReadFile(u.file("progress"))
	job.follow(string(progress))
	if info, err := os.Stat(u.file("log")); err == nil {
		job.Size = info.Size()
	}
	b, err := os.ReadFile(u.file("result"))
	switch {
	case err == nil:
		if job.Code, err = strconv.Atoi(strings.TrimSpace(string(b))); err != nil {
			job.Code = -1
		}
		if info, err := os.Stat(u.file("result")); err == nil {
			job.Ended = info.ModTime()
		}
	case running:
		job.Running = true
	default:
		job.Code = -1
	}
	if job.Code != 0 {
		job.Problem = u.why()
	}
	if job.Check && !job.Running && job.Code == 0 && job.Ended.After(st.Checked) {
		st.Checked = job.Ended
	}
	if job.Ended.After(u.read) {
		st.Ready = false // the list is of before
	}
	st.Job = &job
	return st
}

// why is the first error of the output.
func (u *updates) why() string {
	f, err := os.Open(u.file("log"))
	if err != nil {
		return ""
	}
	defer f.Close()
	b, _ := io.ReadAll(io.LimitReader(f, 4<<20))
	for line := range strings.Lines(string(b)) {
		if text, ok := strings.CutPrefix(line, "E: "); ok {
			text = strings.TrimSpace(text)
			return text[:min(len(text), 300)]
		}
	}
	return ""
}

var statusLine = regexp.MustCompile(`^(dl|pm)status:(.+?):(\d+(?:\.\d+)?):(.*)$`)

// follow reads what apt writes to APT::Status-Fd: the download first, then each package.
func (j *UpdateJob) follow(progress string) {
	index := map[string]int{}
	for i := range j.Packages {
		name, _, _ := strings.Cut(j.Packages[i].Name, ":")
		index[name], j.Packages[i].State = i, "waiting"
	}
	for line := range strings.Lines(progress) {
		m := statusLine.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		part, _ := strconv.ParseFloat(m[3], 64)
		if m[1] == "dl" {
			j.Step, j.Percent = "download", part
			if !j.Check {
				j.Percent *= 0.3
			}
			continue
		}
		j.Step, j.Percent = "install", 30+part*0.7
		name, _, _ := strings.Cut(m[2], ":")
		i, ok := index[name]
		if !ok {
			continue
		}
		switch what, _, _ := strings.Cut(m[4], " "); {
		case what == "Installed":
			j.Packages[i].State = "done"
		case what == "Configuring", strings.HasPrefix(m[4], "Preparing to configure"):
			j.Packages[i].State = "configuring"
		default:
			j.Packages[i].State = "unpacking"
		}
	}
}

func (u *updates) start(want Update) (UpdateStatus, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.sys.Updating() {
		return u.now(), ErrUpdating
	}
	job := &UpdateJob{Check: want.Check}
	if !want.Check {
		if !want.All && len(want.Names) == 0 {
			return u.now(), ErrNoUpdate
		}
		for _, name := range want.Names {
			// one that is new comes with who needs it
			if want.All || !slices.ContainsFunc(u.st.Packages, func(p Package) bool { return p.Name == name && p.From != "" }) {
				return u.now(), ErrNoUpdate
			}
		}
		plan, err := u.sys.PlanUpdate(want.Names)
		if err != nil { // apt says why in its output, where it is seen
			slog.Warn("the updates could not be planned", "err", err)
		}
		job.Packages = plan
	}
	job.Started = time.Now()
	job.ID = job.Started.UnixMilli()
	b, err := json.Marshal(job)
	if err != nil {
		return u.now(), err
	}
	for _, name := range []string{"result", "progress", "log"} {
		if err := os.Remove(u.file(name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return u.now(), err
		}
	}
	if err := replace(u.file("job"), b, 0o600); err != nil {
		return u.now(), err
	}
	if err := u.sys.StartUpdate(u.dir, want); err != nil {
		u.job = nil
		return u.now(), errors.Join(err, os.Remove(u.file("job")))
	}
	u.job = job
	return u.now(), nil
}

// output gives the part of what apt wrote that begins at a place.
func (u *updates) output(after int64) (string, error) {
	f, err := os.Open(u.file("log"))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer f.Close()
	b, err := io.ReadAll(io.NewSectionReader(f, max(after, 0), updateStep))
	return plain(b), err
}

// plain is text with as many bytes, for who counts them: a character that is cut at the end is left for the next time.
func plain(b []byte) string {
	for i := 1; i < utf8.UTFMax && i <= len(b); i++ {
		if c := b[len(b)-i]; utf8.RuneStart(c) {
			if !utf8.FullRune(b[len(b)-i:]) {
				b = b[:len(b)-i]
			}
			break
		}
	}
	for i := 0; i < len(b); {
		r, n := utf8.DecodeRune(b[i:])
		if r == utf8.RuneError && n == 1 {
			b[i] = '?'
		}
		i += n
	}
	return string(b)
}

// FollowUpdates keeps the list of updates as the machine has it, until the context ends.
func (a *Agent) FollowUpdates(ctx context.Context) {
	tick := time.NewTicker(updateTick)
	defer tick.Stop()
	for ctx.Err() == nil {
		a.updates.look()
		select {
		case <-ctx.Done():
		case <-tick.C:
		}
	}
}

func (u *updates) look() {
	if u.sys.Updating() {
		return
	}
	changed, checked := u.sys.PackagesChanged()
	u.mu.Lock()
	old := !changed.Equal(u.changed) || time.Since(u.read) > updateRead || !u.now().Ready
	u.mu.Unlock()
	if old {
		p, err := u.sys.Packages() // without the lock: it takes a moment
		u.mu.Lock()
		u.changed, u.read = changed, time.Now()
		u.st.Ready, u.st.Problem = true, ""
		if err != nil {
			slog.Error("the updates of the system could not be read", "err", err)
			u.st.Problem = err.Error()
		} else {
			slices.SortStableFunc(p.List, func(a, b Package) int {
				if a.Security != b.Security {
					return map[bool]int{true: -1, false: 1}[a.Security]
				}
				return cmp.Compare(a.Name, b.Name)
			})
			u.st.Packages, u.st.Held, u.st.Restart = append([]Package{}, p.List...), p.Held, append([]string{}, p.Restart...)
		}
		u.mu.Unlock()
	}
	u.mu.Lock()
	if checked.After(u.st.Checked) {
		u.st.Checked = checked
	}
	st := u.now()
	u.st.Checked = st.Checked // the next job takes the place of the one that knew it
	due := time.Since(st.Checked) > updateDaily && time.Since(u.tried) > updateRetry
	// the end of an installation is worth more than a check that nobody asked for
	if due && st.Job != nil && !st.Job.Check && time.Since(st.Job.Started) < updateDaily {
		due = false
	}
	if due {
		u.tried = time.Now()
	}
	u.mu.Unlock()
	if due {
		if _, err := u.start(Update{Check: true}); err != nil {
			slog.Error("the updates of the system could not be looked for", "err", err)
		}
	}
}

// what follows is the part of Linux

const updateUnit = "go-astaro-update.service"

var aptEnv = []string{"LC_ALL=C", "DEBIAN_FRONTEND=noninteractive", "APT_LISTCHANGES_FRONTEND=none"}

// apt asks without changing anything.
func (l Linux) apt(name string, args ...string) (string, error) {
	return l.run("", "env", append(append(slices.Clone(aptEnv), name), args...)...)
}

// planArgs are the arguments that install some packages, or all. Neither of them removes one.
func planArgs(names []string) []string {
	if len(names) == 0 {
		return []string{"--no-remove", "--with-new-pkgs", "upgrade"}
	}
	return append([]string{"--no-remove", "--only-upgrade", "install", "--"}, names...)
}

// Packages implements System.
func (l Linux) Packages() (Packages, error) {
	out, err := l.apt("apt-get", append([]string{"-s"}, planArgs(nil)...)...)
	if err != nil {
		return Packages{}, err
	}
	p := parsePlan(out)
	p.Restart = restarts("/proc", "/vmlinuz")
	return p, l.describe(p.List)
}

// PlanUpdate implements System.
func (l Linux) PlanUpdate(names []string) ([]Package, error) {
	out, err := l.apt("apt-get", append([]string{"-s"}, planArgs(names)...)...)
	if err != nil {
		return nil, err
	}
	p := parsePlan(out)
	return p.List, l.describe(p.List)
}

var (
	planLine = regexp.MustCompile(`(?m)^Inst (\S+) (?:\[(\S+)\] )?\((\S+) (.*?) ?\[\w+\]\)`)
	heldLine = regexp.MustCompile(`(?m) and (\d+) not upgraded\.$`)
)

// parsePlan reads a simulation of apt-get.
func parsePlan(out string) (p Packages) {
	for _, m := range planLine.FindAllStringSubmatch(out, -1) {
		x := Package{Name: m[1], From: m[2], To: m[3], Security: strings.Contains(m[4], "Debian-Security:")}
		x.Origin, _, _ = strings.Cut(m[4], ":")
		if x.Security {
			x.Origin = "Debian-Security"
		}
		p.List = append(p.List, x)
	}
	if m := heldLine.FindStringSubmatch(out); m != nil {
		p.Held, _ = strconv.Atoi(m[1])
	}
	return p
}

// describe adds what a package is, and its size.
func (l Linux) describe(list []Package) error {
	if len(list) == 0 {
		return nil
	}
	args := []string{"show", "--no-all-versions", "--"}
	for _, p := range list {
		args = append(args, p.Name)
	}
	out, err := l.apt("apt-cache", args...)
	if err != nil {
		return err
	}
	parseShow(out, list)
	return nil
}

func parseShow(out string, list []Package) {
	for entry := range strings.SplitSeq(out, "\n\n") {
		f := map[string]string{}
		for line := range strings.Lines(entry) {
			if key, value, ok := strings.Cut(line, ": "); ok && !strings.HasPrefix(line, " ") {
				f[key] = strings.TrimSpace(value)
			}
		}
		for i := range list {
			if name, _, _ := strings.Cut(list[i].Name, ":"); name == f["Package"] {
				list[i].Size, _ = strconv.ParseInt(f["Size"], 10, 64)
				list[i].Summary = cmp.Or(f["Description-en"], f["Description"])
			}
		}
	}
}

// restarts are the programs whose file, or a library of it, was replaced while they run, and the kernel.
func restarts(proc, newest string) []string {
	out := []string{}
	release, _ := os.ReadFile(filepath.Join(proc, "sys/kernel/osrelease"))
	if link, err := os.Readlink(newest); err == nil && len(release) > 0 && !strings.HasSuffix(link, "vmlinuz-"+strings.TrimSpace(string(release))) {
		out = append(out, "kernel")
	}
	maps, _ := filepath.Glob(filepath.Join(proc, "[0-9]*/maps"))
	for _, path := range maps {
		b, _ := os.ReadFile(path) // it may have ended
		for line := range strings.Lines(string(b)) {
			// address, rights, offset, device, inode, file
			f := strings.Fields(line)
			if len(f) == 7 && strings.Contains(f[1], "x") && strings.HasPrefix(f[5], "/usr/") && f[6] == "(deleted)" {
				name, _ := os.ReadFile(filepath.Join(filepath.Dir(path), "comm"))
				if text := strings.Trim(strings.TrimSpace(string(name)), "()"); text != "" && !slices.Contains(out, text) {
					out = append(out, text)
				}
				break
			}
		}
	}
	return out
}

// PackagesChanged implements System.
func (l Linux) PackagesChanged() (changed, checked time.Time) {
	at := func(path string) time.Time {
		if info, err := os.Stat(path); err == nil {
			return info.ModTime()
		}
		return time.Time{}
	}
	changed = at("/var/lib/apt/lists")
	if status := at("/var/lib/dpkg/status"); status.After(changed) {
		changed = status
	}
	return changed, at("/var/lib/apt/periodic/update-stamp") // of the daily timer of Debian, when it worked
}

// Updating implements System.
func (l Linux) Updating() bool {
	out, _ := l.run("", "systemctl", "is-active", updateUnit) // an error means that it is not
	state := strings.TrimSpace(out)
	return state == "active" || state == "activating" || state == "deactivating"
}

// updateScript is all that runs. $1 is the directory of the files, and the rest are the arguments of apt-get.
const updateScript = `cd "$1" && shift && exec >update.log 2>&1 3>update.progress || exit 1
[ "$1" = update ] || dpkg --force-confdef --force-confold --configure -a
apt-get -qy -o APT::Status-Fd=3 -o APT::Update::Error-Mode=any -o DPkg::Lock::Timeout=300 -o Dpkg::Use-Pty=0 \
	-o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold "$@"
code=$?
echo $code >update.result.new && mv update.result.new update.result
exit $code`

// StartUpdate implements System.
func (l Linux) StartUpdate(dir string, want Update) error {
	args := []string{"--quiet", "--collect", "--unit=" + updateUnit, "--service-type=exec", "--description=go-astaro: updates of the system"}
	for _, e := range aptEnv {
		args = append(args, "--setenv="+e)
	}
	args = append(args, "/bin/sh", "-c", updateScript, "go-astaro-update", dir)
	if want.Check {
		args = append(args, "update")
	} else {
		args = append(args, planArgs(want.Names)...)
	}
	_, err := l.run("", "systemd-run", args...)
	return err
}
