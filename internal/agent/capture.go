package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"go-astaro/internal/model"
)

const (
	captureTime = 10 * time.Minute
	captureSize = 100 << 20
	captureKept = 24 * time.Hour
	headersOnly = 128 // bytes of each packet
)

var (
	// ErrCapturing means that somebody captures already.
	ErrCapturing = errors.New("a capture is running already")
	// ErrNoCapture means that there is none to stop or to read.
	ErrNoCapture = errors.New("there is no capture")
)

// Capture says which packets to keep. It has no text that reaches a program: the filter is made from its values.
type Capture struct {
	Device   string         `json:"device"`
	Hosts    []netip.Prefix `json:"hosts"`    // up to two: both ends of a packet
	Protocol string         `json:"protocol"` // tcp, udp, icmp, esp; empty is any
	Port     uint16         `json:"port"`
	Except   []uint16       `json:"except"` // TCP ports to leave out: that of the console
	Whole    bool           `json:"whole"`  // packets, and not only their headers
	Seconds  int            `json:"seconds"`
}

// CaptureStatus is the last capture.
type CaptureStatus struct {
	ID      int64     `json:"id"` // 0: none
	Capture Capture   `json:"capture"`
	Started time.Time `json:"started"`
	Ended   time.Time `json:"ended,omitzero"`
	Running bool      `json:"running"`
	Size    int64     `json:"size"`
	Dropped int       `json:"dropped"` // packets that tcpdump lost
	Reason  string    `json:"reason,omitempty"`
	Problem string    `json:"problem,omitempty"`
}

// filter is the expression of tcpdump. A card that carries VLANs shows their packets too.
func (c Capture) filter(carries bool) string {
	var parts []string
	for _, p := range c.Hosts {
		parts = append(parts, "net "+p.Masked().String())
	}
	switch c.Protocol {
	case "":
	case "icmp":
		parts = append(parts, "(icmp or icmp6)")
	default:
		parts = append(parts, c.Protocol)
	}
	if c.Port != 0 {
		parts = append(parts, fmt.Sprintf("port %d", c.Port))
	}
	for _, port := range c.Except {
		parts = append(parts, fmt.Sprintf("not tcp port %d", port))
	}
	all := strings.Join(parts, " and ")
	if carries && all != "" {
		return "(" + all + ") or (vlan and (" + all + "))"
	}
	return all
}

func (c Capture) validate(links []Link) error {
	var issues model.Issues
	bad := func(field, message string) { issues = append(issues, model.Issue{Field: field, Message: message}) }
	if !slices.ContainsFunc(links, func(l Link) bool { return l.Name == c.Device }) {
		bad("device", "there is no such network device")
	}
	if len(c.Hosts) > 2 || slices.ContainsFunc(c.Hosts, func(p netip.Prefix) bool { return !p.IsValid() }) {
		bad("hosts", "at most two addresses or networks")
	}
	if !slices.Contains([]string{"", "tcp", "udp", "icmp", "esp"}, c.Protocol) {
		bad("protocol", "not a known protocol")
	}
	if c.Port != 0 && c.Protocol != "" && c.Protocol != "tcp" && c.Protocol != "udp" {
		bad("port", "only TCP and UDP have ports")
	}
	if c.Seconds < 1 || c.Seconds > int(captureTime/time.Second) {
		bad("seconds", "from 1 second to 10 minutes")
	}
	if issues != nil {
		return issues
	}
	return nil
}

// captures runs one at a time and keeps the last.
type captures struct {
	sys  System
	file string
	most int64 // bytes

	mu    sync.Mutex
	now   CaptureStatus
	stop  context.CancelFunc
	done  chan struct{}
	clean *time.Timer
}

func newCaptures(sys System, dir string) *captures {
	c := &captures{sys: sys, file: filepath.Join(dir, "capture.pcap"), most: captureSize}
	_ = os.Remove(c.file) // of an agent that ended: nobody knows what it was
	return c
}

func (c *captures) status() CaptureStatus {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *captures) start(want Capture) (CaptureStatus, error) {
	links, err := c.sys.Links()
	if err != nil {
		return c.status(), err
	}
	if err := want.validate(links); err != nil {
		return c.status(), err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.now.Running {
		return c.now, ErrCapturing
	}
	var disk unix.Statfs_t
	if err := unix.Statfs(filepath.Dir(c.file), &disk); err != nil {
		return c.now, err
	}
	c.forget()
	f, err := os.OpenFile(c.file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return c.now, err
	}
	ctx, stop := context.WithTimeout(context.Background(), time.Duration(want.Seconds)*time.Second)
	started := time.Now()
	c.stop, c.done = stop, make(chan struct{})
	c.now = CaptureStatus{ID: started.UnixMilli(), Capture: want, Started: started, Running: true}
	carries := slices.ContainsFunc(links, func(l Link) bool { return l.Card == want.Device })
	snap := headersOnly
	if want.Whole {
		snap = 0
	}
	to := &counted{c: c, f: f, most: min(c.most, int64(disk.Bavail)*disk.Bsize/10), full: stop}
	go func() {
		dropped, err := c.sys.Capture(ctx, want.Device, want.filter(carries), snap, to)
		err = errors.Join(err, f.Close())
		c.mu.Lock()
		defer c.mu.Unlock()
		defer close(c.done)
		s := &c.now
		s.Running, s.Ended, s.Dropped = false, time.Now(), dropped
		switch {
		case err != nil:
			slog.Error("the capture failed", "device", want.Device, "err", err)
			s.Reason, s.Problem = "failed", err.Error()
		case s.Size >= to.most:
			s.Reason = "size"
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			s.Reason = "time"
		default:
			s.Reason = "stopped"
		}
		stop()
		id := s.ID
		c.clean = time.AfterFunc(captureKept, func() {
			c.mu.Lock()
			defer c.mu.Unlock()
			if c.now.ID == id {
				c.forget()
			}
		})
	}()
	return c.now, nil
}

// forget deletes the last one; the caller has the lock.
func (c *captures) forget() {
	if c.clean != nil {
		c.clean.Stop()
	}
	_ = os.Remove(c.file)
	c.now = CaptureStatus{}
}

func (c *captures) end() (CaptureStatus, error) {
	c.mu.Lock()
	if !c.now.Running {
		defer c.mu.Unlock()
		return c.now, ErrNoCapture
	}
	stop, done := c.stop, c.done
	c.mu.Unlock()
	stop()
	<-done
	return c.status(), nil
}

// serve gives the file, or a part of it, as it is.
func (c *captures) serve(w http.ResponseWriter, r *http.Request) {
	f, err := os.Open(c.file)
	if err != nil {
		write(w, answer{Error: ErrNoCapture.Error()}, http.StatusConflict)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/vnd.tcpdump.pcap")
	http.ServeContent(w, r, "", time.Time{}, f)
}

// counted writes the file and ends the capture when it is large enough. What tcpdump still says is written too: a
// packet cut in the middle would be an error for who opens the file.
type counted struct {
	c    *captures
	f    *os.File
	most int64
	full func()
}

func (t *counted) Write(b []byte) (int, error) {
	n, err := t.f.Write(b)
	t.c.mu.Lock()
	defer t.c.mu.Unlock()
	if t.c.now.Size += int64(n); t.c.now.Size >= t.most {
		t.full()
	}
	return n, err
}

var lost = regexp.MustCompile(`(\d+) packets? dropped by kernel`)

// Capture implements System. tcpdump opens the device as root and is a user of its own from then on; it writes to this
// process, which never looks at the packets.
func (l Linux) Capture(ctx context.Context, device, filter string, snap int, out io.Writer) (dropped int, _ error) {
	command := append(slices.Clone(l.Prefix), "tcpdump", "-Z", "tcpdump", "-p", "-n", "-U", "-B", "4096", "-s", strconv.Itoa(snap), "-i", device, "-w", "-")
	if filter != "" {
		command = append(command, filter)
	}
	c := exec.CommandContext(ctx, command[0], command[1:]...)
	c.Cancel = func() error { return c.Process.Signal(syscall.SIGINT) } // it says what it lost
	c.WaitDelay = 5 * time.Second
	var said strings.Builder
	c.Stdout, c.Stderr = out, &said
	err := c.Run()
	if m := lost.FindStringSubmatch(said.String()); m != nil {
		dropped, _ = strconv.Atoi(m[1])
	}
	if ctx.Err() != nil && (c.ProcessState == nil || c.ProcessState.Success() || errors.Is(err, ctx.Err())) {
		return dropped, nil
	}
	if err != nil {
		lines := strings.Split(strings.TrimSpace(said.String()), "\n")
		last := lines[len(lines)-1]
		return dropped, fmt.Errorf("tcpdump: %w: %s", err, last[:min(len(last), 300)])
	}
	return dropped, nil
}
