package agent

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"go-astaro/internal/model"
	"go-astaro/internal/render"
)

// ErrNoSite refuses a file for a connection that is not in use.
var ErrNoSite = errors.New("this connection is not in use, or is the other end of a tunnel")

// SiteStatus is the state of one tunnel to another firewall.
type SiteStatus struct {
	ID       model.ID  `json:"id"`
	State    string    `json:"state"` // off, missing (its file or key), down, partial, up
	Peer     string    `json:"peer,omitempty"`
	Since    time.Time `json:"since"`
	Received uint64    `json:"received"`
	Sent     uint64    `json:"sent"`
	Problem  string    `json:"problem,omitempty"`
	Offered  string    `json:"offered,omitempty"` // the ciphers of the other end
	Missing  []string  `json:"missing,omitempty"` // the pairs of networks that are not up

	Certificate string `json:"certificate,omitempty"` // of this end, for the other one; it is not secret
}

// siteFiles are kept for each tunnel, for root only. The last one is of the client end alone.
var siteFiles = []string{"self.crt", "self.key", "tls-crypt.key", "peer", "remote.json"}

type tunnel struct {
	SiteStatus
	conf string
	stop func()
}

// sites runs one OpenVPN for each tunnel, so that a change of one does not touch the others.
type sites struct {
	sys System
	dir string

	mu   sync.Mutex
	doc  *model.Document
	open map[model.ID]*tunnel
}

func (s *sites) of(id model.ID) string { return filepath.Join(s.dir, string(id)) }

// conf is empty when the tunnel has no files yet, or those of the other end.
func (s *sites) conf(id model.ID, x *model.Site) string {
	dir := s.of(id)
	h := sha256.New()
	for _, name := range siteFiles[:3] {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return ""
		}
		h.Write(b)
	}
	peer, err := os.ReadFile(filepath.Join(dir, "peer"))
	if err != nil {
		return ""
	}
	var to render.SiteRemote
	b, err := os.ReadFile(filepath.Join(dir, "remote.json"))
	if (err == nil) != (x.Role == model.SiteClient) || err == nil && json.Unmarshal(b, &to) != nil {
		return ""
	}
	// the files may come from a backup, which is not to be trusted with the configuration of a program of root
	if !fingerprintPattern.Match(peer) || err == nil && (!model.PublicHost(to.Host) || to.Port == 0 || to.Protocol != "udp" && to.Protocol != "tcp") {
		return ""
	}
	// new files are a new configuration
	return "# " + hex.EncodeToString(h.Sum(nil)) + "\n" + render.SiteTunnel(x, dir, string(peer), to)
}

// use follows the configuration in use.
func (s *sites) use(d *model.Document) {
	s.mu.Lock()
	s.doc = d
	want := map[model.ID]string{}
	if d != nil {
		for _, o := range d.Objects {
			if x, ok := o.Data.(*model.Site); ok && x.Enabled {
				if c := s.conf(o.ID, x); c != "" {
					want[o.ID] = c
				}
			}
		}
	}
	var stop []func()
	for id, t := range s.open {
		if want[id] != t.conf {
			stop = append(stop, t.stop)
			delete(s.open, id)
		}
	}
	s.mu.Unlock()
	for _, f := range stop {
		f()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, conf := range want {
		if s.open[id] != nil {
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		t := &tunnel{SiteStatus: SiteStatus{ID: id, State: "down"}, conf: conf, stop: func() { cancel(); <-done }}
		s.open[id] = t
		go func() {
			defer close(done)
			for ctx.Err() == nil {
				err := s.serve(ctx, t)
				s.mu.Lock()
				if t.State == "up" {
					slog.Info("tunnel down", "connection", id)
				}
				t.State, t.Since, t.Received, t.Sent = "down", time.Time{}, 0, 0
				if err != nil && ctx.Err() == nil {
					t.Problem = err.Error()
				}
				s.mu.Unlock()
				select {
				case <-ctx.Done():
				case <-time.After(3 * time.Second):
				}
			}
		}()
	}
}

func (s *sites) serve(ctx context.Context, t *tunnel) error {
	dir := s.of(t.ID)
	file, socket := filepath.Join(dir, "tunnel.conf"), filepath.Join(dir, "management")
	if err := replace(file, []byte(t.conf), 0o600); err != nil {
		return err
	}
	if err := os.Remove(socket); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	l, err := net.Listen("unix", socket)
	if err != nil {
		return err
	}
	defer l.Close()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ended := make(chan error, 1)
	go func() {
		ended <- s.sys.OpenVPN(ctx, file)
		l.Close()
	}()
	if c, err := l.Accept(); err == nil {
		s.follow(c, t)
		c.Close()
	}
	cancel()
	return <-ended
}

// follow reads the state of a tunnel until its program ends.
func (s *sites) follow(c net.Conn, t *tunnel) {
	_ = c.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.Write([]byte("log on\nstate on\nbytecount 5\nstate\n")); err != nil {
		return
	}
	in := bufio.NewScanner(c)
	for in.Scan() {
		line := strings.TrimRight(in.Text(), "\r")
		s.mu.Lock()
		switch {
		case strings.HasPrefix(line, ">BYTECOUNT:"):
			if n := numbers(line[len(">BYTECOUNT:"):]); len(n) == 2 {
				t.Received, t.Sent = n[0], n[1]
			}
		case strings.HasPrefix(line, ">LOG:"):
			// time, flags, text; N and F are errors
			if f := strings.SplitN(line[len(">LOG:"):], ",", 3); len(f) == 3 && strings.ContainsAny(f[1], "NF") && t.State != "up" {
				t.Problem = f[2][:min(len(f[2]), 300)]
			}
		case strings.Contains(line, ",CONNECTED,SUCCESS,"):
			// time, state, description, local address, address and port of the other end
			if f := strings.Split(line, ","); len(f) > 4 && t.State != "up" {
				t.State, t.Since, t.Problem, t.Peer = "up", time.Now(), "", strings.TrimPrefix(f[4], "::ffff:")
				slog.Info("tunnel up", "connection", t.ID, "peer", t.Peer)
			}
		}
		s.mu.Unlock()
	}
}

func (s *sites) status() []SiteStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []SiteStatus{}
	if s.doc == nil {
		return out
	}
	for _, o := range s.doc.Objects {
		x, ok := o.Data.(*model.Site)
		if !ok {
			continue
		}
		st := SiteStatus{ID: o.ID, State: "off"}
		if t := s.open[o.ID]; t != nil {
			st = t.SiteStatus
		} else if s.conf(o.ID, x) == "" {
			st.State = "missing"
		}
		out = append(out, st)
	}
	return out
}

func (s *sites) find(id model.ID, role string) (*model.Document, *model.Site, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.doc != nil {
		if o := s.doc.Index()[id]; o != nil {
			if x, ok := o.Data.(*model.Site); ok && x.Role == role {
				return s.doc, x, nil
			}
		}
	}
	return nil, nil, ErrNoSite
}

// fingerprint is how each end knows the other: there is no authority that could issue a second certificate.
func fingerprint(cert []byte) string {
	h := sha256.Sum256(decode(cert))
	out := make([]string, len(h))
	for i, b := range h {
		out[i] = fmt.Sprintf("%02X", b)
	}
	return strings.Join(out, ":")
}

// issue makes the keys of both ends, keeps those of this one and gives the file of the other. The one before stops
// working.
func (s *sites) issue(id model.ID) (string, error) {
	d, x, err := s.find(id, model.SiteServer)
	if err != nil {
		return "", err
	}
	key, cert, _, err1 := (&authority{}).issue("go-astaro site "+string(id), authorityYears, 0)
	peerKey, peerCert, _, err2 := (&authority{}).issue("go-astaro site peer "+string(id), authorityYears, 0)
	if err := errors.Join(err1, err2); err != nil {
		return "", err
	}
	b := make([]byte, 256)
	rand.Read(b)
	var static strings.Builder
	static.WriteString("-----BEGIN OpenVPN Static key V1-----\n")
	for ; len(b) > 0; b = b[16:] {
		static.WriteString(hex.EncodeToString(b[:16]) + "\n")
	}
	static.WriteString("-----END OpenVPN Static key V1-----\n")
	if err := s.keep(id, map[string][]byte{"self.crt": cert, "self.key": key, "tls-crypt.key": []byte(static.String()), "peer": []byte(fingerprint(peerCert))}); err != nil {
		return "", err
	}
	s.use(d)
	return render.SiteFile(x) + "peer-fingerprint " + fingerprint(cert) + "\n<cert>\n" + string(peerCert) + "</cert>\n<key>\n" + string(peerKey) + "</key>\n<tls-crypt>\n" + static.String() + "</tls-crypt>\n", nil
}

// restart ends a tunnel; it comes back by itself.
func (s *sites) restart(id model.ID) error {
	s.mu.Lock()
	t, d := s.open[id], s.doc
	delete(s.open, id)
	s.mu.Unlock()
	if t == nil {
		return ErrNoSite
	}
	t.stop()
	s.use(d)
	return nil
}

func (s *sites) keep(id model.ID, files map[string][]byte) error {
	dir := s.of(id)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	for _, name := range siteFiles {
		var err error
		if b, ok := files[name]; ok {
			err = replace(filepath.Join(dir, name), b, 0o600)
		} else if err = os.Remove(filepath.Join(dir, name)); errors.Is(err, os.ErrNotExist) {
			err = nil
		}
		if err != nil {
			return err
		}
	}
	return nil
}

var (
	fingerprintPattern = regexp.MustCompile(`^([0-9A-F]{2}:){31}[0-9A-F]{2}$`)
	staticPattern      = regexp.MustCompile(`^-----BEGIN OpenVPN Static key V1-----\n([0-9a-f]{32}\n){16}-----END OpenVPN Static key V1-----\n$`)
)

// install puts the file of the other end in use. Only what a tunnel needs is taken from it, and checked: it comes from
// another organization, and OpenVPN has options that run programs.
func (s *sites) install(id model.ID, text string) error {
	d, _, err := s.find(id, model.SiteClient)
	if err != nil {
		return err
	}
	files, err := readSite(text)
	if err != nil {
		return model.Issues{{Object: id, Field: "file", Message: err.Error()}}
	}
	if err := s.keep(id, files); err != nil {
		return err
	}
	s.use(d)
	return nil
}

func readSite(text string) (map[string][]byte, error) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	block := func(name string) []byte {
		_, rest, _ := strings.Cut(text, "\n<"+name+">\n")
		in, _, ok := strings.Cut(rest, "</"+name+">")
		if !ok {
			return nil
		}
		return []byte(in)
	}
	to := render.SiteRemote{Protocol: "udp"}
	peer := ""
	for line := range strings.Lines(text) {
		f := strings.Fields(line)
		switch {
		case len(f) >= 3 && f[0] == "remote" && to.Host == "":
			n, err := strconv.ParseUint(f[2], 10, 16)
			if err != nil || n == 0 {
				return nil, errors.New("the file has no valid port")
			}
			to.Host, to.Port = f[1], uint16(n)
		case len(f) == 2 && f[0] == "proto" && strings.HasPrefix(f[1], "tcp"):
			to.Protocol = "tcp"
		case len(f) == 2 && f[0] == "peer-fingerprint":
			peer = strings.ToUpper(f[1])
		}
	}
	cert, key, static := block("cert"), block("key"), block("tls-crypt")
	if to.Host == "" || peer == "" || cert == nil || key == nil || static == nil {
		return nil, errors.New("this is not the file of a site-to-site connection")
	}
	if !model.PublicHost(to.Host) || !fingerprintPattern.MatchString(peer) || !staticPattern.Match(static) {
		return nil, errors.New("the file is damaged")
	}
	c, err1 := x509.ParseCertificate(decode(cert))
	k, err2 := x509.ParseECPrivateKey(decode(key))
	if err1 != nil || err2 != nil || !k.PublicKey.Equal(c.PublicKey) {
		return nil, errors.New("the certificate and the key of the file do not belong together")
	}
	b, err := json.Marshal(to)
	return map[string][]byte{"self.crt": cert, "self.key": key, "tls-crypt.key": static, "peer": []byte(peer), "remote.json": b}, err
}

// forget deletes the keys of the connections that a confirmed configuration no longer has.
func (s *sites) forget(d *model.Document) {
	list, _ := os.ReadDir(s.dir) // absent until the first one
	for _, f := range list {
		if !slices.ContainsFunc(d.Objects, func(o model.Object) bool {
			return (o.Kind == "vpn_site" || o.Kind == "ipsec_connection") && string(o.ID) == f.Name()
		}) {
			if err := os.RemoveAll(filepath.Join(s.dir, f.Name())); err != nil {
				slog.Error("the keys of a deleted connection", "err", err)
			}
		}
	}
}
