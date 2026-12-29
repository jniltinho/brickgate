package service

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"brickgate/internal/config"
	"brickgate/internal/fwlog"
	"brickgate/internal/model"
	"brickgate/internal/store"
)

func TestSyslogEntry(t *testing.T) {
	d := model.NewDocument()
	d.Index()["system"].Data.(*model.System).Hostname = "fw.example"
	d.Objects = append(d.Objects,
		model.Object{ID: "r1", Kind: "rule", Data: &model.Rule{}},
		model.Object{ID: "n1", Kind: "rule", Name: "a\" source=1.2.3.4 \\\n<13>1 \u2028x\x00é", Data: &model.Rule{}})
	const at = 1798556645123
	for _, x := range []struct {
		e    fwlog.Entry
		want string
	}{
		{fwlog.Entry{At: at, Action: "drop", Rule: "r1", In: "lan0", Out: "wan0", Protocol: "TCP", Source: "10.0.0.5", SourcePort: 40000, Target: "198.51.100.80", TargetPort: 443, Length: 60},
			`<132>1 2026-12-29T15:04:05.123Z fw.example brickgate - firewall - action=drop rule="Rule 1" rule_id=r1 in=lan0 out=wan0 protocol=TCP source=10.0.0.5 source_port=40000 target=198.51.100.80 target_port=443 length=60`},
		{fwlog.Entry{At: at, Action: "allow", Rule: "gone", Protocol: "ICMPv6", Source: "fd00::1", Target: "2001:db8::1", Length: 104},
			`<134>1 2026-12-29T15:04:05.123Z fw.example brickgate - firewall - action=allow rule_id=gone protocol=ICMPv6 source=fd00::1 target=2001:db8::1 length=104`},
		{fwlog.Entry{At: at, Action: "reject", Rule: "default", In: `we"ird`}, `<132>1 2026-12-29T15:04:05.123Z fw.example brickgate - firewall - action=reject rule_id=default in="we\"ird"`},
		{fwlog.Entry{At: at, Suppressed: 1234}, `<133>1 2026-12-29T15:04:05.123Z fw.example brickgate - firewall - suppressed=1234`},
		{fwlog.Entry{At: at, Action: "nat", Rule: "n1"}, `<133>1 2026-12-29T15:04:05.123Z fw.example brickgate - firewall - action=nat rule="a\" source=1.2.3.4 \\ <13>1  x é" rule_id=n1`},
	} {
		if got := syslogEntry(x.e, d, d.Index()); got != x.want {
			t.Errorf("%s\nwant\n%s", got, x.want)
		}
	}
}

// collector is a log server that says what it got.
type collector struct {
	t        *testing.T
	protocol string
	address  string
	tls      *tls.Config
	deaf     bool // takes connections and reads nothing

	mu     sync.Mutex
	got    []string
	closer func()
	conns  []net.Conn
}

func (c *collector) start() {
	c.t.Helper()
	if c.address == "" {
		c.address = "127.0.0.1:0"
	}
	take := func(m string) {
		c.mu.Lock()
		c.got = append(c.got, m)
		c.mu.Unlock()
	}
	if c.protocol == model.LogUDP {
		p, err := net.ListenPacket("udp", c.address)
		if err != nil {
			c.t.Fatal(err)
		}
		c.address, c.closer = p.LocalAddr().String(), func() { p.Close() }
		go func() {
			b := make([]byte, 4096)
			for {
				n, _, err := p.ReadFrom(b)
				if err != nil {
					return
				}
				take(string(b[:n]))
			}
		}()
		return
	}
	l, err := net.Listen("tcp", c.address)
	if err != nil {
		c.t.Fatal(err)
	}
	c.address, c.closer = l.Addr().String(), func() { l.Close(); c.drop() }
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			if c.protocol == model.LogTLS {
				conn = tls.Server(conn, c.tls)
			}
			c.mu.Lock()
			c.conns = append(c.conns, conn)
			c.mu.Unlock()
			if c.deaf {
				continue
			}
			go func() {
				r := bufio.NewReader(conn)
				for {
					if c.protocol == model.LogTLS {
						size, err := r.ReadString(' ')
						n, _ := strconv.Atoi(strings.TrimSpace(size))
						b := make([]byte, n)
						if _, e := io.ReadFull(r, b); err != nil || e != nil {
							return
						}
						take(string(b))
						continue
					}
					line, err := r.ReadString('\n')
					if err != nil {
						return
					}
					take(strings.TrimSuffix(line, "\n"))
				}
			}()
		}
	}()
}

// drop ends every connection, and leaves the port open.
func (c *collector) drop() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, x := range c.conns {
		x.Close()
	}
	c.conns = nil
}

// ports are the source ports of what arrived, in their order, each once.
func (c *collector) ports() (out []int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, m := range c.got {
		_, rest, _ := strings.Cut(m, "source_port=")
		n, _ := strconv.Atoi(strings.Fields(rest + " 0")[0])
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return
}

type logLab struct {
	*testing.T
	s    *Service
	p    *logPump
	w    *fwlog.Writer
	last int
}

func newLogLab(t *testing.T) *logLab {
	st, err := store.Open(config.Config{DBDriver: "sqlite", DataDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	l := &logLab{T: t, s: New(st, time.Hour)}
	l.s.Machine.LogDir = filepath.Join(t.TempDir(), "log")
	l.w = &fwlog.Writer{Dir: l.s.Machine.LogDir, Group: -1, Days: 30, Size: 1 << 20}
	l.restart()
	return l
}

func (l *logLab) restart() {
	l.p = &logPump{s: l.s, settled: 300 * time.Millisecond, retry: 50 * time.Millisecond}
}

func (l *logLab) use(x model.RemoteLog) {
	l.Helper()
	if _, err := l.s.Change("ana", "", func(d *model.Document) error {
		console := d.Index()["console"].Data.(*model.Console)
		console.Networks, console.AllowAny = []model.ID{model.Any}, true
		*remoteLogOf(d) = x
		return nil
	}); err != nil {
		l.Fatal(err)
	}
	l.p.read = time.Time{}
	l.step()
}

func (l *logLab) step() {
	l.Helper()
	if err := l.p.step(context.Background()); err != nil {
		l.Fatal(err)
	}
}

func (l *logLab) log(n int) {
	for range n {
		l.last++
		l.w.Add(fwlog.Entry{At: time.Now().UnixMilli(), Action: "drop", Rule: "default", SourcePort: uint16(l.last)})
	}
}

// arrives steps until the collector has exactly these, in order.
func (l *logLab) arrives(c *collector, from, to int) {
	l.Helper()
	var want []int
	for i := from; i <= to; i++ {
		want = append(want, i)
	}
	for end := time.Now().Add(8 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		l.step()
		if slices.Equal(c.ports(), want) {
			return
		}
		if time.Now().After(end) {
			l.Fatalf("got %v, want %d to %d; %+v", c.ports(), from, to, l.s.RemoteLog())
		}
	}
}

func settings(c *collector) model.RemoteLog {
	host, port, _ := net.SplitHostPort(c.address)
	n, _ := strconv.Atoi(port)
	return model.RemoteLog{Enabled: true, Server: host, Port: uint16(n), Protocol: c.protocol}
}

func TestRemoteLog(t *testing.T) {
	ca, pair := authority(t, "127.0.0.1", time.Hour)
	for _, protocol := range []string{model.LogTCP, model.LogTLS, model.LogUDP} {
		t.Run(protocol, func(t *testing.T) {
			t.Parallel()
			l := newLogLab(t)
			c := &collector{t: t, protocol: protocol, tls: &tls.Config{Certificates: []tls.Certificate{pair}}}
			c.start()
			defer func() { c.closer() }()
			x := settings(c)
			if protocol == model.LogTLS {
				x.CA = ca
			}
			// there is no log yet: the first entry ever is not lost
			l.use(x)
			l.log(3)
			l.arrives(c, 1, 3)
			if st := l.s.RemoteLog(); st.Problem != "" || st.Sent == 0 || st.Waiting != 0 {
				t.Errorf("%+v", st)
			}
			// more than one page at once; with UDP not even this machine promises so many
			if protocol != model.LogUDP {
				l.log(2500)
				l.arrives(c, 1, 2503)
			}
			// turned off nothing is sent, and turned on again only what is new
			last := l.last
			l.use(model.RemoteLog{Port: 1, Protocol: protocol})
			if p, err := l.s.Store.LogPlace(); err != nil || p.Place != "" || l.p.conn != nil {
				t.Errorf("%+v %v", p, err)
			}
			l.log(5)
			l.use(x)
			l.log(1)
			c.mu.Lock()
			c.got = nil
			c.mu.Unlock()
			l.arrives(c, last+6, last+6)
		})
	}
}

func TestRemoteLogOutage(t *testing.T) {
	t.Parallel()
	l := newLogLab(t)
	c := &collector{t: t, protocol: model.LogTCP}
	c.start()
	l.use(settings(c))
	l.log(5)
	l.arrives(c, 1, 5)

	// closed in the middle: what may have been lost comes again
	l.log(1)
	l.step()
	c.drop()
	l.log(5)
	l.arrives(c, 1, 11)

	// away, while the console starts again
	c.closer()
	l.log(4)
	for range 20 {
		l.step()
		time.Sleep(10 * time.Millisecond)
	}
	if st := l.s.RemoteLog(); !strings.Contains(st.Problem, "refused") || st.Since == 0 || st.Waiting == 0 {
		t.Errorf("%+v", st)
	}
	l.p.hangUp()
	l.restart()
	l.log(4)
	l.step()
	c.start()
	l.arrives(c, 1, 19)
	time.Sleep(350 * time.Millisecond)
	if l.step(); l.s.RemoteLog().Problem != "" {
		t.Errorf("%+v", l.s.RemoteLog())
	}

	// the log removed the file of the place meanwhile
	c.closer()
	l.w.Size = 4096
	l.log(300)
	l.step()
	c.mu.Lock()
	c.got = nil
	c.mu.Unlock()
	page, err := fwlog.Follow(l.s.Machine.LogDir, fwlog.Beginning)
	if err != nil || len(page.Entries) == 0 || page.Entries[0].SourcePort < 25 {
		t.Fatalf("nothing was removed: %d %v", len(page.Entries), err)
	}
	c.start()
	l.arrives(c, int(page.Entries[0].SourcePort), l.last)

	// another server gets only what comes from now on
	other := &collector{t: t, protocol: model.LogTCP}
	other.start()
	defer func() { other.closer() }()
	c.closer()
	l.log(5)
	l.step()
	l.use(settings(other))
	l.log(2)
	l.arrives(other, l.last-1, l.last)
}

// One that takes the connection and reads nothing holds only the sending, and one that closes at once is not flooded.
func TestRemoteLogBadServers(t *testing.T) {
	t.Parallel()
	l := newLogLab(t)
	c := &collector{t: t, protocol: model.LogTCP, deaf: true}
	c.start()
	defer func() { c.closer() }()
	conn, err := net.Dial("tcp", c.address)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	begin := time.Now()
	err = writeLog(conn, model.LogTCP, slices.Repeat([]string{strings.Repeat("x", 1<<20)}, 64))
	if err == nil || err.Error() != "the log server stopped reading" || time.Since(begin) > 12*time.Second {
		t.Errorf("%v after %s", err, time.Since(begin))
	}

	l.use(settings(c))
	l.log(1)
	for end := time.Now().Add(400 * time.Millisecond); time.Now().Before(end); time.Sleep(time.Millisecond) {
		c.drop()
		l.step()
	}
	if l.p.wait < 200*time.Millisecond || l.s.RemoteLog().Problem == "" {
		t.Errorf("tried again after %s: %+v", l.p.wait, l.s.RemoteLog())
	}
}

// authority makes one, and a certificate that it signed for a name or an address.
func authority(t *testing.T, host string, valid time.Duration) (string, tls.Certificate) {
	t.Helper()
	key := func() *ecdsa.PrivateKey {
		k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	top, k := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Authority " + rand.Text()}, NotBefore: time.Now().Add(-48 * time.Hour), NotAfter: time.Now().Add(48 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}, key()
	der, err := x509.CreateCertificate(rand.Reader, top, top, &k.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	leaf, own := &x509.Certificate{SerialNumber: big.NewInt(2), NotBefore: time.Now().Add(-24 * time.Hour), NotAfter: time.Now().Add(valid), ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}, key()
	if ip := net.ParseIP(host); ip != nil {
		leaf.IPAddresses = []net.IP{ip}
	} else {
		leaf.DNSNames = []string{host}
	}
	signed, err := x509.CreateCertificate(rand.Reader, leaf, top, &own.PublicKey, k)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})), tls.Certificate{Certificate: [][]byte{signed}, PrivateKey: own}
}

func TestRemoteLogCertificates(t *testing.T) {
	t.Parallel()
	good, pair := authority(t, "127.0.0.1", time.Hour)
	foreign, _ := authority(t, "127.0.0.1", time.Hour)
	nameCA, name := authority(t, "log.example", time.Hour)
	oldCA, old := authority(t, "127.0.0.1", -time.Hour)
	public := x509.NewCertPool()
	public.AppendCertsFromPEM([]byte(good))
	for _, x := range []struct {
		what   string
		pair   tls.Certificate
		ca     string
		public bool
		want   string
	}{
		{"pasted authority", pair, good, false, ""},
		{"public authority", pair, "", true, ""},
		{"unknown authority", pair, "", false, "unknown authority"},
		{"public, when another was pasted", pair, foreign, true, "unknown authority"},
		{"another name", name, nameCA, false, "127.0.0.1"},
		{"past its end", old, oldCA, false, "expired"},
	} {
		l := newLogLab(t)
		if x.public {
			l.s.logTLS = &tls.Config{RootCAs: public}
		}
		c := &collector{t: t, protocol: model.LogTLS, tls: &tls.Config{Certificates: []tls.Certificate{x.pair}}}
		c.start()
		conf := settings(c)
		conf.CA = x.ca
		l.use(conf)
		l.log(1)
		if x.want == "" {
			l.arrives(c, 1, 1)
			if err := l.s.TestRemoteLog(t.Context()); err != nil {
				t.Errorf("%s: %v", x.what, err)
			}
		} else {
			for range 5 {
				l.step()
				time.Sleep(60 * time.Millisecond)
			}
			err := l.s.TestRemoteLog(t.Context())
			if st := l.s.RemoteLog(); !strings.Contains(st.Problem, x.want) || len(c.ports()) != 0 || err == nil || err.Error() != st.Problem {
				t.Errorf("%s: %+v, %v, test: %v", x.what, st, c.ports(), err)
			}
		}
		c.closer()
	}
}

func TestRemoteLogWarning(t *testing.T) {
	s := &Service{}
	d := model.NewDocument()
	now := time.Now()
	for _, x := range []struct {
		on      bool
		problem string
		since   time.Duration
		state   string
		warns   int
	}{{false, "", 0, "", 0}, {true, "", 0, "active", 0}, {true, "refused", 59 * time.Second, "failed", 0}, {true, "refused", time.Minute, "failed", 1}} {
		remoteLogOf(d).Enabled = x.on
		s.remoteLog.state = RemoteLogState{Problem: x.problem, Since: now.Add(-x.since).UnixMilli()}
		l := Load{}
		s.measureRemoteLog(&l, d, now.Add(time.Millisecond), func(page, format string, args ...any) *Warning {
			l.Warnings = append(l.Warnings, Warning{Message: fmt.Sprintf(format, args...), Page: page})
			return &l.Warnings[len(l.Warnings)-1]
		})
		state := ""
		if len(l.Features) > 0 {
			state = l.Features[0].State
		}
		if state != x.state || len(l.Warnings) != x.warns || x.warns == 1 && l.Warnings[0].Event != "services remote log" {
			t.Errorf("%+v: %+v", x, l)
		}
	}
}
