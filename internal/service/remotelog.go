package service

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"brickgate/internal/fwlog"
	"brickgate/internal/model"
	"brickgate/internal/store"
)

const remoteLogTimeout = 10 * time.Second // to connect, and to write a page of entries

// ErrLogServer refuses a test before the settings are complete.
var ErrLogServer = errors.New("fill in the log server and apply it first")

// LogFailure is why the log server was not reached.
type LogFailure struct{ error }

// RemoteLogState is how the sending of the firewall log goes. Times are milliseconds since 1970.
type RemoteLogState struct {
	Problem string `json:"problem,omitempty"`
	Since   int64  `json:"since,omitempty"`   // the problem
	Sent    int64  `json:"sent,omitempty"`    // the last entry
	Waiting int64  `json:"waiting,omitempty"` // the time of the oldest entry that waits
}

type remoteLog struct {
	mu    sync.Mutex
	state RemoteLogState
}

// RemoteLog is the state of now.
func (s *Service) RemoteLog() RemoteLogState {
	s.remoteLog.mu.Lock()
	defer s.remoteLog.mu.Unlock()
	return s.remoteLog.state
}

func remoteLogOf(d *model.Document) *model.RemoteLog {
	return d.Index()["remotelog"].Data.(*model.RemoteLog)
}

// TestRemoteLog sends one message with the settings in use. With UDP only the server knows whether it arrived.
func (s *Service) TestRemoteLog(ctx context.Context) error {
	d, _, err := s.Store.Current()
	if err != nil {
		return err
	}
	x := *remoteLogOf(d)
	if x.Server == "" {
		return ErrLogServer
	}
	conn, err := s.dialLog(ctx, x)
	if err == nil {
		defer conn.Close()
		host := d.Index()["system"].Data.(*model.System).Hostname
		err = writeLog(conn, x.Protocol, []string{syslogLine(5, s.Now(), host, "test", `message="this is a test: the firewall log of this machine arrives"`)})
	}
	if err != nil {
		return LogFailure{err}
	}
	return nil
}

func (s *Service) dialLog(ctx context.Context, x model.RemoteLog) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, remoteLogTimeout)
	defer cancel()
	network, address := "tcp", net.JoinHostPort(x.Server, strconv.Itoa(int(x.Port)))
	if x.Protocol == model.LogUDP {
		network = "udp"
	}
	conn, err := (&net.Dialer{}).DialContext(ctx, network, address)
	if err == nil && x.Protocol == model.LogTLS {
		conf := &tls.Config{}
		if s.logTLS != nil {
			conf = s.logTLS.Clone()
		}
		conf.ServerName, conf.MinVersion = x.Server, tls.VersionTLS12
		if x.CA != "" {
			if conf.RootCAs, err = x.Authorities(); err != nil {
				conn.Close()
				return nil, err
			}
		}
		c := tls.Client(conn, conf)
		if err = c.HandshakeContext(ctx); err != nil {
			conn.Close()
			if _, ok := errors.AsType[tls.RecordHeaderError](err); ok {
				err = errors.New("the log server does not begin with TLS on this port")
			}
		}
		conn = c
	}
	if err != nil {
		if ctx.Err() != nil {
			err = errors.New("the log server does not answer")
		}
		return nil, err
	}
	return conn, nil
}

// writeLog sends messages as each way asks: a datagram each, a line each, or each after its length.
func writeLog(conn net.Conn, protocol string, messages []string) error {
	_ = conn.SetWriteDeadline(time.Now().Add(remoteLogTimeout))
	var all strings.Builder
	for _, m := range messages {
		switch protocol {
		case model.LogUDP:
			if _, err := conn.Write([]byte(m)); err != nil {
				return err
			}
		case model.LogTLS:
			fmt.Fprintf(&all, "%d %s", len(m), m)
		default:
			all.WriteString(m + "\n")
		}
	}
	if all.Len() == 0 {
		return nil
	}
	_, err := io.WriteString(conn, all.String())
	if n, ok := errors.AsType[net.Error](err); ok && n.Timeout() {
		return errors.New("the log server stopped reading")
	}
	return err
}

// logValue is a value of key=value. What is not plain is one quoted word, on one line: a name cannot make another field.
func logValue(s string, quoted bool) string {
	plain := !quoted && s != "" && !strings.ContainsFunc(s, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("._:@-", r))
	})
	if plain {
		return s
	}
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return ' '
		}
		return r
	}, strings.ToValidUTF8(s, "?"))
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// syslogLine is a message of RFC 5424, of the facility local0.
func syslogLine(severity int, at time.Time, host, kind, text string) string {
	if host == "" {
		host = "-"
	}
	return fmt.Sprintf("<%d>1 %s %s brickgate - %s - %s", 16*8+severity, at.UTC().Format("2006-01-02T15:04:05.000Z"), host, kind, text)
}

// syslogEntry is an entry of the firewall log, with the rule by the name that the console shows now.
func syslogEntry(e fwlog.Entry, d *model.Document, objects map[model.ID]*model.Object) string {
	var f []string
	add := func(key, value string) {
		if value != "" && value != "0" {
			f = append(f, key+"="+logValue(value, key == "rule"))
		}
	}
	severity := map[string]int{"drop": 4, "reject": 4, "allow": 6}[e.Action]
	if severity == 0 {
		severity = 5
	}
	add("action", e.Action)
	if o := objects[model.ID(e.Rule)]; o != nil {
		add("rule", d.Label(*o))
	}
	add("rule_id", e.Rule)
	add("in", e.In)
	add("out", e.Out)
	add("protocol", e.Protocol)
	add("source", e.Source)
	add("source_port", strconv.Itoa(int(e.SourcePort)))
	add("target", e.Target)
	add("target_port", strconv.Itoa(int(e.TargetPort)))
	add("length", strconv.Itoa(e.Length))
	add("suppressed", strconv.FormatUint(e.Suppressed, 10))
	return syslogLine(severity, time.UnixMilli(e.At), objects["system"].Data.(*model.System).Hostname, "firewall", strings.Join(f, " "))
}

// logPump sends the firewall log from its files, which are the queue: while the server is away only the place stays
// behind. Only its loop uses it.
type logPump struct {
	s       *Service
	settled time.Duration // an entry sent this long ago has arrived
	retry   time.Duration // after the first failure; it doubles up to a minute

	d       *model.Document
	objects map[model.ID]*model.Object
	read    time.Time // the document
	x       model.RemoteLog
	begun   bool // the place is that of x

	conn   net.Conn
	closed chan struct{} // by the server
	opened time.Time
	next   time.Time // no connection before
	wait   time.Duration

	marks []logMark // the first is where to go on after a break, the last is where to read
	saved string
}

type logMark struct {
	at    time.Time
	place string
}

// FollowRemoteLog sends the firewall log to the chosen server until the context ends.
func (s *Service) FollowRemoteLog(ctx context.Context) {
	p := &logPump{s: s, settled: 10 * time.Second, retry: 5 * time.Second}
	said := ""
	for tick := time.NewTicker(time.Second); ; {
		text := ""
		if err := p.step(ctx); err != nil && ctx.Err() == nil {
			text = err.Error()
		}
		if text != "" && text != said {
			slog.Error("remote log", "err", text)
		}
		said = text
		select {
		case <-ctx.Done():
			tick.Stop()
			p.hangUp()
			if err := p.save(); err != nil {
				slog.Error("remote log", "err", err)
			}
			return
		case <-tick.C:
		}
	}
}

func target(x model.RemoteLog) string {
	return x.Protocol + " " + net.JoinHostPort(x.Server, strconv.Itoa(int(x.Port)))
}

// step does what there is to do now. Its error is of this machine; that of the server goes into the state.
func (p *logPump) step(ctx context.Context) error {
	now := time.Now()
	if p.d == nil || now.Sub(p.read) >= 3*time.Second || now.Before(p.read) {
		d, _, err := p.s.Store.Current()
		if err != nil {
			return err
		}
		p.d, p.objects, p.read = d, d.Index(), now
	}
	if err := p.follow(*remoteLogOf(p.d)); err != nil || !p.x.Enabled {
		return err
	}
	for len(p.marks) > 1 && now.Sub(p.marks[1].at) >= p.settled {
		p.marks = p.marks[1:]
	}
	if p.conn != nil {
		select {
		case <-p.closed:
			p.fail(errors.New("the log server closed the connection"))
		default:
			if now.Sub(p.opened) >= p.settled {
				p.wait = 0
				p.tell(func(st *RemoteLogState) { st.Problem, st.Since = "", 0 })
			}
		}
	}
	if p.conn == nil {
		if now.Before(p.next) {
			return nil
		}
		conn, err := p.s.dialLog(ctx, p.x)
		if err != nil {
			p.fail(err)
			return nil
		}
		p.conn, p.closed, p.opened = conn, make(chan struct{}), time.Now()
		if p.x.Protocol != model.LogUDP { // nothing is expected; the end of the reading is that of the connection
			go func(c net.Conn, closed chan struct{}) {
				_, _ = io.Copy(io.Discard, c)
				close(closed)
			}(conn, p.closed)
		}
	}
	for ctx.Err() == nil {
		page, err := fwlog.Follow(p.s.Machine.LogDir, p.marks[len(p.marks)-1].place)
		if err != nil {
			return err
		}
		if len(page.Entries) > 0 {
			messages := make([]string, len(page.Entries))
			for i, e := range page.Entries {
				messages[i] = syslogEntry(e, p.d, p.objects)
			}
			if err := writeLog(p.conn, p.x.Protocol, messages); err != nil {
				p.fail(err)
				return nil
			}
			at := time.Now()
			p.marks = append(p.marks, logMark{at, page.Next})
			p.tell(func(st *RemoteLogState) { st.Sent, st.Waiting = at.UnixMilli(), 0 })
		} else if page.Next != "" {
			p.marks[len(p.marks)-1].place = page.Next // over the end of a file
		}
		if len(page.Entries) < fwlog.PageSize {
			break
		}
	}
	return p.save()
}

// follow takes settings into use. Another server gets only what is logged from now on.
func (p *logPump) follow(x model.RemoteLog) error {
	if p.begun && p.x == x {
		return nil
	}
	p.hangUp()
	if !x.Enabled {
		if err := p.s.Store.PutLogPlace(store.LogPlace{}); err != nil {
			return err
		}
	} else if !p.begun || !p.x.Enabled || target(p.x) != target(x) {
		kept, err := p.s.Store.LogPlace()
		if err != nil {
			return err
		}
		if kept.Target != target(x) {
			page, err := fwlog.Follow(p.s.Machine.LogDir, "")
			if err != nil {
				return err
			}
			kept.Place = page.Next
			if kept.Place == "" { // nothing was logged ever
				kept.Place = fwlog.Beginning
			}
		}
		p.marks, p.saved = []logMark{{time.Now(), kept.Place}}, ""
	}
	p.x, p.begun, p.next, p.wait = x, true, time.Time{}, 0
	p.tell(func(st *RemoteLogState) { *st = RemoteLogState{} })
	if !x.Enabled {
		p.marks, p.saved = nil, ""
		return nil
	}
	return p.save()
}

// save keeps the place from which nothing is lost.
func (p *logPump) save() error {
	if !p.x.Enabled || len(p.marks) == 0 || p.marks[0].place == p.saved {
		return nil
	}
	err := p.s.Store.PutLogPlace(store.LogPlace{Target: target(p.x), Place: p.marks[0].place})
	if err == nil {
		p.saved = p.marks[0].place
	}
	return err
}

func (p *logPump) hangUp() {
	if p.conn != nil {
		_ = p.conn.Close()
		p.conn = nil
	}
}

// fail goes back to what surely arrived, and tries again later.
func (p *logPump) fail(err error) {
	p.hangUp()
	p.marks = p.marks[:1]
	p.wait = min(max(2*p.wait, p.retry), time.Minute)
	p.next = time.Now().Add(p.wait)
	waiting := int64(0)
	if page, err := fwlog.Follow(p.s.Machine.LogDir, p.marks[0].place); err == nil && len(page.Entries) > 0 {
		waiting = page.Entries[0].At
	}
	p.tell(func(st *RemoteLogState) {
		if st.Problem == "" {
			st.Since = time.Now().UnixMilli()
		}
		st.Problem, st.Waiting = err.Error(), waiting
	})
}

func (p *logPump) tell(change func(*RemoteLogState)) {
	p.s.remoteLog.mu.Lock()
	defer p.s.remoteLog.mu.Unlock()
	change(&p.s.remoteLog.state)
}

// measureRemoteLog tells a failure once it lasted for a minute. What is off takes no line of the dashboard.
func (s *Service) measureRemoteLog(l *Load, d *model.Document, now time.Time, warn warner) {
	if !remoteLogOf(d).Enabled {
		return
	}
	f, st := Feature{Name: "Remote log", State: "active"}, s.RemoteLog()
	if st.Problem != "" {
		f.State, f.Problem = "failed", st.Problem
		if now.Sub(time.UnixMilli(st.Since)) >= time.Minute {
			warn("/logs/remote", "the firewall log is not sent to the log server: %s", st.Problem).Event = "services remote log"
		}
	}
	l.Features = append(l.Features, f)
}
