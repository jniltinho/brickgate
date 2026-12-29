package ips

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Home is where brickgate-snort is installed.
const Home = "/usr/lib/brickgate-snort"

// The files of an engine, in a directory of its own that only the agent writes.
const (
	PlanFile   = "engine.json"
	ConfigFile = "snort.lua"
	RulesFile  = "ips.rules"
)

// TestSID and TestText are of the rule that shows that an engine blocks. No other rule may have the number.
const (
	TestSID  = 1999999999
	TestText = "brickgate-ips-test"
)

// Plan is how an engine is started.
type Plan struct {
	First int    `json:"first"` // queue; also the name of the engine
	Count int    `json:"count"` // queues, each with a thread
	Rules int    `json:"rules"` // that it must load
	Hash  string `json:"hash"`  // of all that it was made of
	Set   string `json:"set"`   // of the rules that it came from
}

func (p Plan) snort(dir string, args ...string) *exec.Cmd {
	args = append(args, "-c", filepath.Join(dir, ConfigFile), "--daq-dir", Home+"/lib/daq", "--daq", "nfq", "--daq-var", "queue_maxlen=4096", "-Q", "-s", "65535", "-z", strconv.Itoa(p.Count))
	for i := range p.Count {
		args = append(args, "-i", strconv.Itoa(p.First+i))
	}
	return exec.Command(Home+"/bin/snort", args...)
}

// ReadPlan reads the plan of a directory.
func ReadPlan(dir string) (p Plan, err error) {
	b, err := os.ReadFile(filepath.Join(dir, PlanFile))
	if err == nil {
		err = json.Unmarshal(b, &p)
	}
	if err == nil && (p.Count < 1 || p.Count > 4 || p.First < 0 || p.First > 4) {
		err = errors.New("not the plan of an engine")
	}
	return p, err
}

// Test has the engine read its files. Fewer rules than were written is a failure, also when it is content.
func Test(dir string) error {
	p, err := ReadPlan(dir)
	if err != nil {
		return err
	}
	out, err := p.snort(dir, "-T").CombinedOutput()
	loaded, problem := 0, ""
	for line := range strings.Lines(string(out)) {
		line = strings.TrimSpace(line)
		if n, ok := strings.CutPrefix(line, "text rules:"); ok {
			loaded, _ = strconv.Atoi(strings.TrimSpace(n))
		}
		if problem == "" && (strings.HasPrefix(line, "ERROR") || strings.HasPrefix(line, "FATAL")) {
			problem = line[:min(len(line), 300)]
		}
	}
	switch {
	case problem != "":
		return errors.New("Snort refuses the configuration: " + problem)
	case err != nil:
		return fmt.Errorf("Snort did not read the configuration: %w", err)
	case loaded != p.Rules:
		return fmt.Errorf("Snort read %d of %d rules", loaded, p.Rules)
	}
	return nil
}

// MaxEvents is how many wait for the agent, and then for the console.
const MaxEvents = 10000

// Batch is what the agent gets: the lines that Snort wrote since the last time.
type Batch struct {
	Lost   int      `json:"lost"` // the oldest are thrown away when nobody takes them
	Events []string `json:"events"`
}

type events struct {
	mu sync.Mutex
	Batch
}

func (e *events) add(line string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.Events) >= MaxEvents {
		e.Events = append(e.Events[:0], e.Events[MaxEvents/10:]...)
		e.Lost += MaxEvents / 10
	}
	e.Events = append(e.Events, line)
}

func (e *events) take() Batch {
	e.mu.Lock()
	defer e.mu.Unlock()
	b := e.Batch
	e.Batch = Batch{}
	return b
}

// fill reads until the other end is closed. It never waits for anybody: an engine whose log is not read stands still,
// and the network with it.
func (e *events) fill(from io.Reader) {
	r := bufio.NewReaderSize(from, 8<<10)
	for long := false; ; {
		line, err := r.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			long = true
			continue
		}
		if !long && bytes.HasPrefix(line, []byte("{")) && err == nil {
			e.add(string(bytes.TrimSpace(line)))
		}
		long = false
		if err != nil {
			return
		}
	}
}

func (e *events) serve(l net.Listener) {
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		_ = c.SetDeadline(time.Now().Add(5 * time.Second))
		_ = json.NewEncoder(c).Encode(e.take())
		c.Close()
	}
}

// Run starts the engine, gives up its own rights with drop, and keeps the events for who connects to the socket. It
// ends with the engine.
func Run(dir, socket string, drop func() error) error {
	p, err := ReadPlan(dir)
	if err != nil {
		return err
	}
	c := p.snort(dir, "-q", "-l", filepath.Dir(socket))
	// into a pipe the C library writes only when it has 4 kB: an event would wait for the next ones
	c = exec.Command("stdbuf", append([]string{"-oL"}, c.Args...)...)
	return run(c, socket, drop)
}

func run(c *exec.Cmd, socket string, drop func() error) error {
	l, err := net.Listen("unix", socket)
	if err != nil {
		return err
	}
	defer l.Close()
	out, err := c.StdoutPipe()
	if err != nil {
		return err
	}
	c.Stderr = os.Stderr
	if err := c.Start(); err != nil {
		return err
	}
	if err := drop(); err != nil {
		_ = c.Process.Kill()
		_ = c.Wait()
		return fmt.Errorf("the rights were not given up: %w", err)
	}
	e := &events{}
	go e.serve(l)
	e.fill(out)
	return errors.Join(errors.New("Snort ended"), c.Wait()) // its success says nothing: it has it without its queues too
}
