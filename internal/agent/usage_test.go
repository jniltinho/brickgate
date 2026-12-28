package agent

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"brickgate/internal/model"
)

// watched is a machine with ntopng and its Redis.
type watched struct {
	machine
	mu       sync.Mutex
	service  UsageService
	redis    map[string]string
	done     []string // prepare, start, stop
	options  string
	dir      string
	socket   string
	broken   error
	answer   string // of ntopng; empty: the good one
	listener net.Listener
	apart    map[string]bool // devices and what does not join their packets
}

func (m *watched) Usage() (UsageService, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.service, nil
}

func (m *watched) PrepareUsage(options string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.service.Running = false
	if m.listener != nil {
		m.listener.Close()
		m.listener = nil
	}
	_ = os.RemoveAll(m.dir)
	if options == "" {
		m.done = append(m.done, "stop")
		return nil
	}
	m.done, m.options, m.redis = append(m.done, "prepare"), options, map[string]string{}
	l, err := net.Listen("unix", m.socket)
	if err != nil {
		return err
	}
	m.listener = l
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		r := bufio.NewReader(c)
		for {
			var n int
			if _, err := fmt.Fscanf(r, "*%d\r\n", &n); err != nil {
				return
			}
			words := make([]string, n)
			for i := range words {
				var size int
				_, _ = fmt.Fscanf(r, "$%d\r\n", &size)
				b := make([]byte, size+2)
				_, _ = io.ReadFull(r, b)
				words[i] = string(b[:size])
			}
			m.mu.Lock()
			m.redis[strings.Join(words[1:n-1], " ")] = words[n-1]
			m.mu.Unlock()
			fmt.Fprint(c, "+OK\r\n")
		}
	}()
	return nil
}

func (m *watched) StartUsage() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.done = append(m.done, "start")
	if m.broken != nil {
		return m.broken
	}
	m.service.Running = true
	return nil
}

func (m *watched) Offload(device string, which []int, on bool) (changed []int, _ error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, i := range which {
		if key := fmt.Sprint(device, i); m.apart[key] == on {
			m.apart[key] = !on
			changed = append(changed, i)
		}
	}
	return
}

func (m *watched) told() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	defer func() { m.done = nil }()
	return strings.Join(m.done, " ")
}

func watching(t *testing.T) (*watched, *usage, *model.Document, func(state, done string)) {
	dir := t.TempDir()
	m := &watched{dir: filepath.Join(dir, "data"), socket: filepath.Join(dir, "redis"), service: UsageService{Version: "7.0"}, apart: map[string]bool{"eth02": true}}
	web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.mu.Lock()
		defer m.mu.Unlock()
		switch {
		case r.Header.Get("Authorization") != "Token "+m.redis["ntopng.user.brickgate.api_token"]:
			http.Redirect(w, r, "/lua/login.lua", http.StatusFound)
		case m.answer != "":
			fmt.Fprint(w, m.answer)
		default:
			fmt.Fprint(w, `{"rc":0,"rc_str":"OK","rsp":[]}`)
		}
	}))
	t.Cleanup(web.Close)
	u := newUsage(m)
	u.socket, u.dir, u.url = m.socket, m.dir, web.URL
	d := document(t, "192.0.2.0/24")
	d.Objects = append(d.Objects, card("lan", "eth0"))
	*d.Index()["usage"].Data.(*model.Usage) = model.Usage{Enabled: true, Interfaces: []model.ID{"lan"}, KeepDays: 30}
	return m, u, d, func(state, done string) {
		t.Helper()
		u.step(t.Context())
		if st, did := u.status(), m.told(); st.State != state || did != done {
			t.Errorf("%s, did %q; want %s, %q (%+v)", st.State, did, state, done, st)
		}
	}
}

func (u *usage) follow(d *model.Document, m *watched) { // without the loop: the test makes each step
	f, _ := m.Addresses()
	u.stop = func() {}
	u.use(d, f)
}

func TestUsageLife(t *testing.T) {
	m, u, d, step := watching(t)
	off := d.Clone()
	off.Index()["usage"].Data.(*model.Usage).Enabled = false
	u.follow(off, m)
	step(UsageOff, "")
	u.follow(d, m)
	m.service.Version = ""
	step(UsageMissing, "")
	m.service.Version = "7.0"
	step(UsageStarting, "prepare start")
	step(UsageActive, "")
	if want := map[string]bool{"eth00": true, "eth01": true, "eth02": true}; !maps.Equal(m.apart, want) {
		t.Errorf("packets are joined: %v", m.apart)
	}
	st := u.status()
	m.mu.Lock()
	seeds := maps.Clone(m.redis)
	m.mu.Unlock()
	if len(st.Token) != 32 || seeds["ntopng.api_tokens "+st.Token] != "brickgate" || seeds["ntopng.user.brickgate.group"] != "unprivileged" ||
		len(seeds["ntopng.user.admin.password"]) != 32 || seeds["ntopng.prefs.hosts_ts_creation"] != "off" {
		t.Errorf("%v", seeds)
	}
	if strings.Contains(m.options, st.Token) || strings.Contains(m.options, seeds["ntopng.user.admin.password"]) {
		t.Error("a secret in the options")
	}
	// another change does not touch it, a new address does
	u.follow(withRule(d), m)
	step(UsageActive, "")
	m.addresses = nil
	d.Objects[len(d.Objects)-1].Data.(*model.Interface).Device = "eth9"
	u.follow(d, m)
	step(UsageStarting, "prepare start")
	step(UsageActive, "")
	if u.status().Token == st.Token {
		t.Error("the token of before")
	}
	if m.apart["eth00"] || m.apart["eth01"] || !m.apart["eth02"] || !m.apart["eth90"] {
		t.Errorf("only what was changed is returned: %v", m.apart)
	}
	u.follow(off, m)
	step(UsageOff, "stop")
	if m.apart["eth90"] {
		t.Error("not returned")
	}
	step(UsageOff, "")
	if st := u.status(); st.Token != "" {
		t.Error("a token of what is off")
	}
}

func TestUsageEnds(t *testing.T) {
	m, u, d, step := watching(t)
	u.follow(d, m)
	step(UsageStarting, "prepare start")
	step(UsageActive, "")
	m.service.Running, m.service.Problem = false, "the memory for ntopng is not enough"
	step(UsageFailed, "") // not at once again
	if st := u.status(); st.Problem != "the memory for ntopng is not enough" {
		t.Errorf("%+v", st)
	}
	u.next = time.Now()
	step(UsageFailed, "prepare start") // until it answers
	step(UsageActive, "")
	// one that never starts is tried less and less, at most each five minutes
	m.service.Running, m.broken = false, errors.New("port in use")
	for range 12 {
		u.next = time.Now()
		step(UsageFailed, "prepare start")
	}
	if wait := time.Until(u.next); wait > usageLeast || wait < usageLeast-time.Minute {
		t.Errorf("the next try in %v", wait)
	}
}

func TestUsageDeaf(t *testing.T) {
	m, u, d, step := watching(t)
	u.follow(d, m)
	step(UsageStarting, "prepare start")
	step(UsageActive, "")
	m.answer = "<html>"
	step(UsageActive, "")
	step(UsageActive, "")
	step(UsageFailed, "") // the last start was less than five minutes ago
	u.started = time.Now().Add(-usageLeast)
	step(UsageFailed, "prepare start")
	m.answer = ""
	step(UsageActive, "")
}

func TestUsageKeepsNothing(t *testing.T) {
	m, u, d, step := watching(t)
	u.follow(d, m)
	step(UsageStarting, "prepare start")
	put := func(path string) {
		p := filepath.Join(m.dir, path)
		if err := errors.Join(os.MkdirAll(filepath.Dir(p), 0o700), os.WriteFile(p, nil, 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	put("0/rrd/ts_queue_drops.rrd") // of the interface
	step(UsageActive, "")
	put("0/rrd/10/0/0/7/bytes.rrd")
	step(UsageFailed, "stop")
	if _, err := os.Stat(m.dir); err == nil || !strings.Contains(u.status().Problem, "history") {
		t.Errorf("%+v", u.status())
	}
	step(UsageFailed, "")
}

// The feature never refuses a change, and its token is in no file and no line of the log.
func TestUsageInTheAgent(t *testing.T) {
	m, u, d, _ := watching(t)
	m.broken = errors.New("port in use")
	var log strings.Builder
	var mu sync.Mutex
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(writerFunc(func(b []byte) (int, error) { mu.Lock(); defer mu.Unlock(); return log.Write(b) }), nil)))
	defer slog.SetDefault(before)
	dir := t.TempDir()
	a, err := New(m, dir, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	a.usage = u
	if st, err := a.Apply(1, d); err != nil || st.Revision != 1 {
		t.Fatal(st, err)
	}
	token := ""
	for i := 0; i < 100 && token == ""; i++ {
		time.Sleep(20 * time.Millisecond)
		m.mu.Lock()
		token = m.redis["ntopng.user.brickgate.api_token"]
		m.mu.Unlock()
	}
	a.Close()
	b, err := os.ReadFile(a.file())
	mu.Lock()
	defer mu.Unlock()
	if token == "" || err != nil || strings.Contains(string(b)+log.String(), token) {
		t.Errorf("%v %q\n%s", err, token, log.String())
	}
	if m.service.Running || u.status().State != UsageOff {
		t.Error("it runs without the agent")
	}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(b []byte) (int, error) { return f(b) }
