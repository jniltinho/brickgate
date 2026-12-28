package agent

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	mathrand "math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/strongswan/govici/vici"

	"go-astaro/internal/model"
	"go-astaro/internal/render"
)

// keyLength is the least of a preshared key: who records a handshake of IKEv1 can try short ones at home.
const keyLength = 20

// strongswan is the configuration of the program itself. The connections and the keys go over its socket and are in
// none of its files. A gateway that does not answer is given up after 40 seconds.
const strongswan = `charon-systemd {
  load_modular = no
  load = random nonce x509 constraints pubkey pkcs1 pkcs8 pem openssl kernel-netlink socket-default vici
  install_routes = no
  install_virtual_ip = no
  retransmit_tries = 4
  retransmit_timeout = 3
  retransmit_base = 1.5
  journal {
    default = -1
  }
  filelog {
    stderr {
      default = 1
      enc = 0
      net = 0
    }
  }
  plugins {
    vici {
      socket = unix://%s
    }
  }
}
`

// wanted is a connection that should be in strongSwan.
type wanted struct {
	render.Connection
	key      string // the preshared one, or that of the certificate
	cert     string // of this end; empty with a preshared key
	initiate bool
	sum      string // of all that strongSwan gets: another one is another connection
}

type ike struct {
	SiteStatus
	sum        string
	link       string
	connecting bool
	installed  []string
	next       time.Time // to try again
}

// ipsec runs strongSwan while there is a connection for it.
type ipsec struct {
	sys  System
	dir  string // the keys of each connection
	home string // the files of strongSwan
	wake chan struct{}

	mu    sync.Mutex
	doc   *model.Document
	facts render.Facts
	want  map[model.ID]wanted
	have  map[model.ID]*ike
	stop  func()
}

func newIPsec(sys System, state string) *ipsec {
	return &ipsec{sys: sys, dir: filepath.Join(state, "sites"), home: filepath.Join(state, "ipsec"), wake: make(chan struct{}, 1), have: map[model.ID]*ike{}}
}

func (s *ipsec) keyFile(id model.ID) string { return filepath.Join(s.dir, string(id), "psk") }

// use follows the configuration in use.
func (s *ipsec) use(d *model.Document, f render.Facts) {
	want := map[model.ID]wanted{}
	if d != nil {
		for _, o := range d.Objects {
			x, ok := o.Data.(*model.IPsec)
			if !ok {
				continue
			}
			var key, cert []byte
			var err error
			if x.ByCertificate() {
				if key, cert, err = s.own(o.ID); err != nil {
					slog.Error("the certificate of an IPsec connection", "connection", o.ID, "err", err)
				}
			} else {
				key, err = os.ReadFile(s.keyFile(o.ID))
			}
			if err != nil || !x.Enabled || x.ByCertificate() && x.Certificate == "" {
				continue // shown as missing
			}
			w := wanted{Connection: render.IPsecConnection(x, d, f), key: string(key), cert: string(cert), initiate: x.Initiate}
			if w.cert != "" {
				w.Config["local"].(map[string]any)["certs"] = []string{w.cert}
			}
			b, _ := json.Marshal([]any{w.Config, w.Owners, w.key, x.Link()})
			w.sum = string(b)
			want[o.ID] = w
		}
	}
	s.mu.Lock()
	s.doc, s.facts, s.want = d, f, want
	stop := s.stop
	switch {
	case len(want) == 0:
		s.stop = nil
	case stop == nil:
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		s.stop = func() { cancel(); <-done }
		go func() {
			defer close(done)
			s.run(ctx)
		}()
	}
	s.mu.Unlock()
	if len(want) == 0 && stop != nil {
		stop()
	}
	s.again()
}

func (s *ipsec) again() {
	select {
	case s.wake <- struct{}{}:
	default: // it will look anyway
	}
}

func (s *ipsec) run(ctx context.Context) {
	for ctx.Err() == nil {
		err := s.serve(ctx)
		s.mu.Lock()
		s.have = map[model.ID]*ike{}
		if err != nil && ctx.Err() == nil {
			slog.Error("strongSwan", "err", err)
			for id := range s.want {
				s.have[id] = &ike{SiteStatus: SiteStatus{ID: id, State: "down", Problem: err.Error()}}
			}
		}
		s.mu.Unlock()
		select {
		case <-ctx.Done():
		case <-time.After(3 * time.Second):
		}
	}
}

// serve runs the program and keeps its connections as they are wanted, until it ends.
func (s *ipsec) serve(ctx context.Context) error {
	conf, socket := filepath.Join(s.home, "strongswan.conf"), filepath.Join(s.home, "vici")
	if err := os.MkdirAll(s.home, 0o700); err != nil {
		return err
	}
	if err := replace(conf, fmt.Appendf(nil, strongswan, socket), 0o600); err != nil {
		return err
	}
	if err := os.Remove(socket); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ended := make(chan error, 1)
	go func() { ended <- s.sys.IPsec(ctx, conf) }()
	var c *vici.Session
	for start := time.Now(); c == nil; {
		var err error
		if c, err = vici.NewSession(vici.WithAddr("unix", socket)); err == nil {
			break
		}
		select {
		case err := <-ended:
			return err
		case <-time.After(100 * time.Millisecond):
		}
		if time.Since(start) > 15*time.Second {
			cancel()
			return errors.Join(errors.New("strongSwan does not answer"), <-ended)
		}
	}
	defer c.Close()
	events := make(chan vici.Event, 256)
	c.NotifyEvents(events)
	if err := c.Subscribe("log"); err != nil {
		cancel()
		return errors.Join(err, <-ended)
	}
	s.mu.Lock()
	s.have = map[model.ID]*ike{}
	s.mu.Unlock()
	hosts := map[string]string{} // of the negotiations that have no connection yet, by number
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		s.sync(ctx, c)
		if err := s.look(ctx, c); err != nil && ctx.Err() == nil {
			slog.Warn("strongSwan", "err", err)
		}
		for wait := true; wait; {
			select {
			case err := <-ended:
				return err
			case e, ok := <-events:
				if !ok {
					cancel()
					return <-ended
				}
				s.log(e.Message, hosts)
			case <-s.wake:
				wait = false
			case <-tick.C:
				wait = false
			}
		}
	}
}

func call(ctx context.Context, c *vici.Session, command string, in map[string]any) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	m, err := vici.MarshalMessage(in)
	if err == nil {
		_, err = c.Call(ctx, command, m)
	}
	return err
}

// sync loads what is new or has changed, and removes what is no longer wanted; the others are not touched.
func (s *ipsec) sync(ctx context.Context, c *vici.Session) {
	s.mu.Lock()
	want, links := s.want, map[model.ID]string{}
	if s.doc != nil {
		for _, o := range s.doc.Objects {
			if x, ok := o.Data.(*model.IPsec); ok {
				links[o.ID] = x.Link()
			}
		}
	}
	var old []model.ID
	for id, x := range s.have {
		if want[id].sum != x.sum {
			old = append(old, id)
			delete(s.have, id)
		}
	}
	var fresh []model.ID
	for id := range want {
		if s.have[id] == nil {
			fresh = append(fresh, id)
		}
	}
	s.mu.Unlock()
	for _, id := range old {
		name := string(id)
		_ = call(ctx, c, "unload-conn", map[string]any{"name": name}) // it may never have been loaded
		_ = call(ctx, c, "terminate", map[string]any{"ike": name, "timeout": "2000", "force": "yes"})
		_ = call(ctx, c, "unload-shared", map[string]any{"id": name})
	}
	for _, id := range fresh {
		w, name := want[id], string(id)
		var err error
		if w.cert != "" {
			err = call(ctx, c, "load-key", map[string]any{"type": "any", "data": w.key})
		} else {
			err = call(ctx, c, "load-shared", map[string]any{"id": name, "type": "IKE", "data": w.key, "owners": w.Owners})
		}
		if err == nil {
			err = call(ctx, c, "load-conn", map[string]any{name: w.Config})
		}
		x := &ike{SiteStatus: SiteStatus{ID: id, State: "down"}, sum: w.sum, link: links[id]}
		if err != nil {
			x.Problem = err.Error()
			slog.Error("an IPsec connection was not loaded", "connection", id, "err", err)
		}
		s.mu.Lock()
		s.have[id] = x
		s.mu.Unlock()
	}
}

func text(m *vici.Message, key string) string {
	v, _ := m.Get(key).(string)
	return v
}

// look reads the state of every connection, and starts those that this end has to start.
func (s *ipsec) look(ctx context.Context, c *vici.Session) error {
	type state struct {
		peer       string
		since      time.Time
		connecting bool
		installed  []string
	}
	now := map[model.ID]*state{}
	limit, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	for m, err := range c.CallStreaming(limit, "list-sas", "list-sa", nil) {
		if err != nil {
			return err
		}
		for _, name := range m.Keys() {
			sa, ok := m.Get(name).(*vici.Message)
			if !ok {
				continue
			}
			x := now[model.ID(name)]
			if x == nil {
				x = &state{}
				now[model.ID(name)] = x
			}
			if text(sa, "state") == "CONNECTING" {
				x.connecting = true
			}
			if seconds, err := strconv.Atoi(text(sa, "established")); err == nil {
				if t := time.Now().Add(-time.Duration(seconds) * time.Second); x.since.IsZero() || t.Before(x.since) {
					x.since = t
				}
				x.peer = text(sa, "remote-host")
			}
			children, _ := sa.Get("child-sas").(*vici.Message)
			if children == nil {
				continue
			}
			for _, k := range children.Keys() {
				if child, ok := children.Get(k).(*vici.Message); ok && slices.Contains([]string{"INSTALLED", "REKEYING", "REKEYED"}, text(child, "state")) {
					x.installed = append(x.installed, text(child, "name"))
				}
			}
		}
	}
	start := map[model.ID][]string{}
	s.mu.Lock()
	for id, x := range s.have {
		n := now[id]
		if n == nil {
			n = &state{}
		}
		was := x.State
		x.State, x.Missing = "down", nil
		for _, child := range s.want[id].Children {
			if !slices.Contains(n.installed, child) {
				x.Missing = append(x.Missing, child)
			}
		}
		if len(n.installed) > 0 {
			x.State = "partial"
			if x.Missing == nil {
				x.State, x.Problem = "up", ""
			}
			// the age of the keys is not that of the tunnel
			if x.Since.IsZero() {
				x.Since = n.since
			}
			x.Peer = n.peer
		} else {
			x.Since, x.Peer = time.Time{}, ""
		}
		if was != x.State {
			slog.Info("IPsec", "connection", id, "state", x.State)
		}
		if s.want[id].initiate && x.Missing != nil && !n.connecting && time.Now().After(x.next) {
			x.next = time.Now().Add(10*time.Second + mathrand.N(10*time.Second)) // two ends that both start must not do it together
			start[id] = slices.Clone(x.Missing)
		}
	}
	s.mu.Unlock()
	for id, children := range start {
		for _, child := range children {
			if err := call(ctx, c, "initiate", map[string]any{"ike": string(id), "child": child, "timeout": "-1"}); err != nil {
				return fmt.Errorf("%s: %w", id, err)
			}
		}
	}
	return nil
}

var initiating = regexp.MustCompile(`^(\S+) is initiating`)

// reasons are the messages of strongSwan that say why there is no tunnel.
var reasons = []struct{ text, problem string }{
	{"no trusted ", "the authentication failed: the certificate is not that of the other end, or has expired"},
	{"constraint check failed", "the authentication failed: the certificate is not that of the other end, or has expired"},
	{"selected peer config", "the authentication failed: the certificate is not that of the other end, or has expired"},
	{"AUTHENTICATION_FAILED", "the authentication failed: the keys, the certificates or the identities of the two ends differ"},
	{"AUTH_FAILED", "the authentication failed: the keys, the certificates or the identities of the two ends differ"},
	{"MAC mismatched", "the authentication failed: the keys, the certificates or the identities of the two ends differ"},
	{"no shared key found", "the authentication failed: the keys, the certificates or the identities of the two ends differ"},
	{"could not decrypt payloads", "the authentication failed: the keys, the certificates or the identities of the two ends differ"},
	{"no matching peer config found", "the other end has another identity"},
	{"NO_PROPOSAL_CHOSEN", "the two ends have no cipher in common"},
	{"NO_PROP", "the two ends have no cipher in common"},
	{"no acceptable proposal found", "the two ends have no cipher in common"},
	{"no matching proposal found", "the two ends have no cipher in common"},
	{"TS_UNACCEPTABLE", "the two ends do not have the same networks"},
	{"unacceptable", "the two ends do not have the same networks"},
	{"INVALID_ID_INFORMATION", "the two ends do not have the same networks"},
	{"INVAL_ID", "the two ends do not have the same networks"},
	{"no matching CHILD_SA config found", "the two ends do not have the same networks"},
	{"giving up after", "the gateway does not answer"},
}

// log finds in what strongSwan says why a tunnel is not up.
func (s *ipsec) log(m *vici.Message, hosts map[string]string) {
	if m == nil {
		return
	}
	line, name, number := text(m, "msg"), text(m, "ikesa-name"), text(m, "ikesa-uniqueid")
	if f := initiating.FindStringSubmatch(line); f != nil {
		if len(hosts) > 1000 { // anybody can start one
			clear(hosts)
		}
		hosts[number] = f[1]
	}
	proposals, offered := strings.CutPrefix(line, "received proposals: ")
	i := slices.IndexFunc(reasons, func(r struct{ text, problem string }) bool { return strings.Contains(line, r.text) })
	if i < 0 && !offered {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	x := s.have[model.ID(name)]
	for id, w := range s.want { // before it is known which connection it is, the address tells
		if x == nil && w.Address != "" && w.Address == hosts[number] {
			x = s.have[id]
		}
	}
	if x == nil || x.State == "up" {
		return
	}
	if offered {
		x.Offered = proposals[:min(len(proposals), 300)]
	} else {
		x.Problem = reasons[i].problem
	}
}

func (s *ipsec) status() []SiteStatus {
	links, err := s.sys.Links()
	if err != nil {
		slog.Warn("the counters of the tunnels", "err", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []SiteStatus{}
	if s.doc == nil {
		return out
	}
	for _, o := range s.doc.Objects {
		x, ok := o.Data.(*model.IPsec)
		if !ok {
			continue
		}
		st := SiteStatus{ID: o.ID, State: "off"}
		if h := s.have[o.ID]; h != nil && x.Enabled {
			st = h.SiteStatus
			st.Missing = slices.Clone(h.Missing)
			if st.State != "partial" {
				st.Missing = nil
			}
			if i := slices.IndexFunc(links, func(l Link) bool { return l.Name == x.Link() }); i >= 0 {
				st.Received, st.Sent = links[i].Received, links[i].Sent
			}
		} else if _, err := os.Stat(s.keyFile(o.ID)); !x.ByCertificate() && err != nil || x.ByCertificate() && x.Certificate == "" {
			st.State = "missing"
		} else if x.Enabled {
			st.State = "down" // it starts
		}
		if x.ByCertificate() {
			b, _ := os.ReadFile(filepath.Join(s.dir, string(o.ID), "ipsec.crt"))
			st.Certificate = string(b)
		}
		out = append(out, st)
	}
	return out
}

// own gives the key and the certificate of this end, and makes them the first time. It is signed by itself: the other
// end accepts exactly this one, so an authority would add nothing. RSA, because IKEv1 of other makers has nothing else.
func (s *ipsec) own(id model.ID) (key, cert []byte, err error) {
	dir := filepath.Join(s.dir, string(id))
	key, err1 := os.ReadFile(filepath.Join(dir, "ipsec.key"))
	cert, err2 := os.ReadFile(filepath.Join(dir, "ipsec.crt"))
	if !errors.Is(err2, os.ErrNotExist) {
		return key, cert, errors.Join(err1, err2)
	}
	k, err := rsa.GenerateKey(rand.Reader, 3072)
	if err != nil {
		return nil, nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return nil, nil, err
	}
	now := time.Now()
	c := &x509.Certificate{SerialNumber: serial.Add(serial, big.NewInt(1)), Subject: pkix.Name{CommonName: fmt.Sprintf("go-astaro IPsec %x", serial)},
		NotBefore: now.AddDate(0, 0, -1), NotAfter: now.AddDate(serverYears, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, c, c, &k.PublicKey, k)
	if err != nil {
		return nil, nil, err
	}
	key = pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)})
	cert = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	// the certificate last: with it the pair is complete
	return key, cert, errors.Join(os.MkdirAll(dir, 0o700), replace(filepath.Join(dir, "ipsec.key"), key, 0o600), replace(filepath.Join(dir, "ipsec.crt"), cert, 0o600))
}

func (s *ipsec) has(id model.ID) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.doc == nil {
		return false
	}
	o := s.doc.Index()[id]
	return o != nil && o.Kind == "ipsec_connection"
}

// setKey stores the preshared key of a connection. It is never read back by the console.
func (s *ipsec) setKey(id model.ID, key string) error {
	if !s.has(id) {
		return ErrNoSite
	}
	if len(key) < keyLength || len(key) > 200 || strings.ContainsFunc(key, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return model.Issues{{Object: id, Field: "key", Message: "the key has 20 to 200 letters, digits and signs, without spaces"}}
	}
	if err := os.MkdirAll(filepath.Dir(s.keyFile(id)), 0o700); err != nil {
		return err
	}
	if err := replace(s.keyFile(id), []byte(key), 0o600); err != nil {
		return err
	}
	s.mu.Lock()
	d, f := s.doc, s.facts
	s.mu.Unlock()
	s.use(d, f)
	return nil
}

// restart ends a tunnel; it comes back by itself.
func (s *ipsec) restart(id model.ID) error {
	s.mu.Lock()
	x := s.have[id]
	if x != nil {
		x.sum = "" // loaded again as if it had changed
	}
	s.mu.Unlock()
	if x == nil {
		return ErrNoSite
	}
	s.again()
	return nil
}
