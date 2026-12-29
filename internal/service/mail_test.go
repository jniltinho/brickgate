package service

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"mime/quotedprintable"
	"net"
	"net/http/httptest"
	"net/mail"
	"strings"
	"sync"
	"testing"
	"time"

	"brickgate/internal/config"
	"brickgate/internal/model"
	"brickgate/internal/store"
)

// postOffice is a mail server that says what it is told to.
type postOffice struct {
	mu       sync.Mutex
	starttls bool
	hangs    bool
	refuses  string // a recipient, or "all"
	cert     *tls.Config
	auth     []string
	letters  []string
}

func (p *postOffice) serve(l net.Listener) {
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		go p.talk(c)
	}
}

func (p *postOffice) talk(c net.Conn) {
	defer func() { c.Close() }()
	p.mu.Lock()
	starttls, hangs, refuses := p.starttls, p.hangs, p.refuses
	p.mu.Unlock()
	if hangs {
		_, _ = io.Copy(io.Discard, c)
		return
	}
	r := bufio.NewReader(c)
	say := func(s string) { fmt.Fprint(c, s+"\r\n") }
	say("220 post office")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		switch line = strings.TrimSpace(line); {
		case strings.HasPrefix(line, "EHLO"):
			say("250-post office")
			if starttls {
				say("250-STARTTLS")
			}
			say("250 AUTH PLAIN")
		case line == "STARTTLS":
			say("220 go on")
			c = tls.Server(c, p.cert)
			r = bufio.NewReader(c)
			starttls = false
		case strings.HasPrefix(line, "AUTH"):
			p.mu.Lock()
			p.auth = append(p.auth, line)
			p.mu.Unlock()
			say("235 welcome")
		case strings.HasPrefix(line, "RCPT") && (refuses == "all" || refuses != "" && strings.Contains(line, refuses)):
			say("550 nobody of this name")
		case line == "DATA":
			say("354 go on")
			var b strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" {
					break
				}
				b.WriteString(l)
			}
			p.mu.Lock()
			p.letters = append(p.letters, b.String())
			p.mu.Unlock()
			say("250 taken")
		case line == "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}

// office starts one, and a service with messages turned on that uses it.
func office(t *testing.T) (*postOffice, *Service, func(func(*model.Notifications))) {
	t.Helper()
	web := httptest.NewTLSServer(nil) // for its certificate, which is of 127.0.0.1
	t.Cleanup(web.Close)
	p := &postOffice{starttls: true, cert: &tls.Config{Certificates: web.TLS.Certificates}}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go p.serve(l)
	st, err := store.Open(config.Config{DBDriver: "sqlite", DataDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	s := New(st, time.Hour)
	roots := x509.NewCertPool()
	roots.AddCert(web.Certificate())
	s.mailTLS = &tls.Config{RootCAs: roots}
	set := func(edit func(*model.Notifications)) {
		t.Helper()
		if _, err := s.Change("ana", "", func(d *model.Document) error {
			i := d.Index()
			i["console"].Data.(*model.Console).Networks, i["console"].Data.(*model.Console).AllowAny = []model.ID{model.Any}, true
			edit(i["notifications"].Data.(*model.Notifications))
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	set(func(x *model.Notifications) {
		x.Enabled, x.Server, x.Port, x.Username = true, "127.0.0.1", uint16(l.Addr().(*net.TCPAddr).Port), "fw"
		x.From, x.To = "fw@example.com", []string{"ana@example.com", "bia@example.com"}
	})
	return p, s, set
}

func TestMail(t *testing.T) {
	p, s, set := office(t)
	try := func(want string) {
		t.Helper()
		err := s.TestMail(t.Context())
		if want == "" && err != nil || want != "" && (err == nil || !strings.Contains(err.Error(), want)) {
			t.Errorf("%v, not %q", err, want)
		}
	}
	try(ErrMailPassword.Error())
	if err := s.SetMailPassword("a secret"); err != nil {
		t.Fatal(err)
	}
	try("")
	if len(p.letters) != 1 || len(p.auth) != 1 {
		t.Fatalf("%q %q", p.letters, p.auth)
	}
	m, err := mail.ReadMessage(strings.NewReader(p.letters[0]))
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(quotedprintable.NewReader(m.Body))
	if err != nil || !strings.Contains(string(body), "messages of this firewall arrive") || m.Header.Get("To") != "ana@example.com, bia@example.com" {
		t.Errorf("%v %s %v", err, body, m.Header)
	}
	if st, err := s.Notifications(); err != nil || !st.Password || st.Sent == 0 || st.Problem != "" {
		t.Errorf("%v %+v", err, st)
	}

	p.refuses = "bia"
	try("bia@example.com: 550")
	if len(p.letters) != 2 {
		t.Error("the other recipient got nothing")
	}
	p.refuses = "all"
	try("ana@example.com: 550")
	p.refuses = ""

	p.starttls = false
	try(ErrMailTLS.Error())
	p.starttls = true
	known := s.mailTLS
	s.mailTLS = nil // a certificate that nobody knows
	try("certificate")
	if len(p.auth) != 3 {
		t.Errorf("the password went out without a protected connection: %d", len(p.auth))
	}

	// TLS from the start
	set(func(x *model.Notifications) { x.Security = model.MailTLS })
	try(ErrMailPlain.Error()) // on the port of STARTTLS
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	go p.serve(tls.NewListener(l, p.cert))
	port := uint16(l.Addr().(*net.TCPAddr).Port)
	set(func(x *model.Notifications) { port, x.Port = x.Port, port })
	try("certificate")
	s.mailTLS = known
	try("")
	if len(p.auth) != 4 {
		t.Errorf("no password with TLS from the start: %d", len(p.auth))
	}
	set(func(x *model.Notifications) { x.Port, x.Security = port, model.MailSTARTTLS })

	// the password is for one server and one user
	set(func(x *model.Notifications) { x.Username = "other" })
	try(ErrMailPassword.Error())
	set(func(x *model.Notifications) { x.Username, x.Security = "", model.MailPlain })
	p.starttls = false
	try("")
	if len(p.auth) != 4 {
		t.Error("a password without a user")
	}
}

func TestMailHangs(t *testing.T) {
	p, s, _ := office(t)
	if err := s.SetMailPassword("a secret"); err != nil {
		t.Fatal(err)
	}
	p.hangs = true
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	begin := time.Now()
	if err := s.TestMail(ctx); err == nil || !strings.Contains(err.Error(), "does not answer") || time.Since(begin) > 5*time.Second {
		t.Errorf("%v after %s", err, time.Since(begin))
	}
}

// A link that is lost for an hour: the message waits, and has the time of the failure.
func TestQueue(t *testing.T) {
	p, s, _ := office(t)
	if err := s.SetMailPassword("a secret"); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Truncate(time.Second)
	begin := now
	s.Now = func() time.Time { return now }
	run := func(d time.Duration, list ...Warning) {
		t.Helper()
		for end := now.Add(d); now.Before(end); now = now.Add(10 * time.Second) {
			s.monitor.load = Load{At: now.UnixMilli(), Warnings: list}
			if err := s.notify(t.Context(), now); err != nil {
				t.Fatal(err)
			}
		}
	}
	p.refuses = "all"
	run(time.Hour, Warning{Message: "the interface WAN is disconnected", Event: "links WAN"})
	if st, _ := s.Notifications(); st.Waiting != 1 || !strings.Contains(st.Problem, "550") || len(p.letters) != 0 {
		t.Fatalf("%+v", st)
	}
	p.refuses = ""
	s.alerts = alerts{} // the console started again
	run(time.Minute + 20*time.Second)
	if len(p.letters) != 2 {
		t.Fatalf("%q", p.letters)
	}
	if !strings.Contains(p.letters[0], begin.UTC().Format("04:05")) || !strings.Contains(p.letters[1], "Over") {
		t.Errorf("%q", p.letters)
	}

	// what nobody takes for a day is dropped, and the next one tells
	p.refuses = "all"
	run(26*time.Hour, Warning{Message: "full", Event: "disk /"})
	if st, _ := s.Notifications(); st.Waiting != 0 {
		t.Errorf("%+v", st)
	}
	p.refuses = ""
	run(20 * time.Minute)
	if len(p.letters) != 3 || !strings.Contains(p.letters[2], "could not be delivered: 1") {
		t.Errorf("%q", p.letters[2:])
	}

	// moments: the machine started again since the last look, and somebody guesses passwords
	state, err := s.Store.Alerts()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Store.SaveAlerts(strings.Replace(state, `"Boot":"`, `"Boot":"another`, 1), nil); err != nil {
		t.Fatal(err)
	}
	run(time.Minute)
	for range 6 {
		_, _, _ = s.SignIn("nobody", "wrong", "", "192.0.2.7")
	}
	run(time.Minute)
	if len(p.letters) != 5 || !strings.Contains(p.letters[3], restartText) || !strings.Contains(p.letters[4], guessText) || strings.Contains(p.letters[4], "192.0.2.7") {
		t.Errorf("%q", p.letters[3:])
	}
}
