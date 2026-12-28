package agent

import (
	"bufio"
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"go-astaro/internal/model"
	"go-astaro/internal/render"
	"go-astaro/internal/throttle"
)

// serverName is the name in the certificate of the server, which every client checks.
const serverName = "go-astaro VPN server"

// maxEvents is how many events wait for the web process; the log of the system has them all.
const maxEvents = 1000

var (
	// ErrOldAccounts refuses a list of accounts that is older than the one in use: it could bring a revoked one back.
	ErrOldAccounts = errors.New("a newer list of VPN accounts is in use")
	// ErrVPNOff refuses a client file while there is nothing to connect to.
	ErrVPNOff = errors.New("the VPN server is off: configure and enable it first")
	// ErrNoConnection is the end of a connection that is not there.
	ErrNoConnection = errors.New("this connection has already ended")
)

// Member is an account of the VPN. Members are outside the configuration: undoing a change of the firewall must not
// bring a revoked certificate back.
type Member struct {
	ID           model.ID `json:"id"`
	Username     string   `json:"username"`
	PasswordHash string   `json:"password_hash"`
	Serial       string   `json:"serial"` // of its only valid certificate; none when empty
	Slot         uint32   `json:"slot"`   // its place in the pools
	Enabled      bool     `json:"enabled"`
}

// Members is the complete list, with a version that only grows.
type Members struct {
	Version uint64   `json:"version"`
	List    []Member `json:"list"`
}

// Connection is somebody who is connected.
type Connection struct {
	ID       uint64     `json:"id"`
	Account  model.ID   `json:"account"`
	Username string     `json:"username"`
	Source   string     `json:"source"`
	IPv4     netip.Addr `json:"ipv4"`
	IPv6     netip.Addr `json:"ipv6"`
	Since    time.Time  `json:"since"`
	Received uint64     `json:"received"`
	Sent     uint64     `json:"sent"`

	member Member
	push   []string
	open   bool // the client has its addresses
}

// VPNEvent is a connection, a refusal or an end, for the access log.
type VPNEvent struct {
	ID       uint64    `json:"id"`
	At       time.Time `json:"at"`
	Username string    `json:"username"`
	Source   string    `json:"source"`
	Action   string    `json:"action"`
	Result   string    `json:"result"`
}

// VPNStatus is what the console shows of the VPN.
type VPNStatus struct {
	Version     uint64       `json:"version"` // of the list of accounts
	Running     bool         `json:"running"`
	Problem     string       `json:"problem,omitempty"` // why it does not run
	Authority   string       `json:"authority"`         // fingerprint of its certificate; empty before the first one
	Connections []Connection `json:"connections"`
	Events      []VPNEvent   `json:"events"`
}

// ClientFile is a new certificate with everything the client needs. The key is nowhere else.
type ClientFile struct {
	Text    string    `json:"text"`
	Serial  string    `json:"serial"`
	Expires time.Time `json:"expires"`
}

// vpn runs OpenVPN and decides who connects. It does not depend on the web process.
type vpn struct {
	sys      System
	dir      string
	failures throttle.Throttle

	mu      sync.Mutex
	ca      *authority
	doc     *model.Document
	members Members
	conf    string
	stop    func() // ends the server and waits for it
	running bool
	problem string
	conns   map[uint64]*Connection
	send    func(string) // to the server; nil when it does not run
	events  []VPNEvent
	last    uint64 // number of the last event
}

func newVPN(sys System, dir string) (*vpn, error) {
	v := &vpn{sys: sys, dir: filepath.Join(dir, "vpn"), conns: map[uint64]*Connection{}, last: uint64(time.Now().UnixMicro())}
	b, err := os.ReadFile(filepath.Join(dir, "vpn-accounts.json"))
	if errors.Is(err, os.ErrNotExist) {
		return v, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &v.members)
	}
	if err != nil {
		return nil, fmt.Errorf("the accounts of the VPN: %w", err)
	}
	return v, nil
}

// addresses gives the fixed addresses of the accounts in the pools of a configuration.
func addresses(d *model.Document, list []Member) map[model.ID][]netip.Addr {
	x := d.Index()["vpn"].Data.(*model.VPN)
	out := map[model.ID][]netip.Addr{}
	for _, m := range list {
		if v4, v6 := render.SlotAddresses(x, m.Slot); v4.IsValid() {
			out[m.ID] = []netip.Addr{v4, v6}
		}
	}
	return out
}

func (v *vpn) accounts(d *model.Document) map[model.ID][]netip.Addr {
	v.mu.Lock()
	defer v.mu.Unlock()
	return addresses(d, v.members.List)
}

// authority opens the certificate authority at its first use.
func (v *vpn) authority() (*authority, error) {
	if v.ca == nil {
		ca, err := openAuthority(v.dir)
		if err != nil {
			return nil, err
		}
		v.ca = ca
	}
	return v.ca, nil
}

// pools are the networks of the clients; none when the VPN is off.
func pools(d *model.Document) []netip.Prefix {
	if d != nil {
		if x := d.Index()["vpn"].Data.(*model.VPN); x.Enabled {
			return []netip.Prefix{x.PoolIPv4, x.PoolIPv6}
		}
	}
	return nil
}

// use follows the configuration in use: it starts, restarts or stops the server and ends what is no longer allowed.
func (v *vpn) use(d *model.Document) {
	v.mu.Lock()
	old := pools(v.doc)
	v.doc = d
	for _, n := range old { // the rules guard only the networks of now: no connection may go on without the tunnel
		if !slices.Contains(pools(d), n) {
			if err := v.sys.ForgetNetwork(n); err != nil {
				slog.Error("the connections of the old network of the VPN go on", "network", n, "err", err)
			}
		}
	}
	conf := render.VPNServer(d, v.dir)
	if conf == v.conf {
		v.review()
		v.mu.Unlock()
		return
	}
	stop := v.stop
	v.conf, v.stop = conf, nil
	v.mu.Unlock()
	if stop != nil {
		stop()
	}
	if conf == "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	v.mu.Lock()
	v.stop = func() { cancel(); <-done }
	v.mu.Unlock()
	go func() {
		defer close(done)
		for said := ""; ; {
			err := v.serve(ctx, conf)
			if ctx.Err() != nil {
				return
			}
			if text := fmt.Sprint(err); text != said {
				slog.Error("the VPN server stopped, and is started again", "err", text)
				said = text
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
		}
	}()
}

// close stops the server, when the agent ends.
func (v *vpn) close() {
	v.mu.Lock()
	stop := v.stop
	v.stop, v.conf = nil, ""
	v.mu.Unlock()
	if stop != nil {
		stop()
	}
}

// serve runs the server once, until it ends.
func (v *vpn) serve(ctx context.Context, conf string) (err error) {
	defer func() {
		v.mu.Lock()
		defer v.mu.Unlock()
		for id := range v.conns {
			v.ended(id, "the server stopped")
		}
		v.running, v.send = false, nil
		if err != nil && ctx.Err() == nil {
			v.problem = err.Error()
		} else {
			v.problem = ""
		}
	}()
	v.mu.Lock()
	_, err = v.authority()
	v.mu.Unlock()
	if err != nil {
		return err
	}
	file, socket := filepath.Join(v.dir, "server.conf"), filepath.Join(v.dir, "management")
	if err := replace(file, []byte(conf), 0o600); err != nil {
		return err
	}
	if err := os.Remove(socket); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	l, err := net.Listen("unix", socket) // in a directory for root only, which OpenVPN reaches before it gives root up
	if err != nil {
		return err
	}
	defer l.Close()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ended := make(chan error, 1)
	go func() {
		ended <- v.sys.OpenVPN(ctx, file)
		l.Close()
	}()
	c, err := l.Accept()
	if err == nil {
		v.manage(c)
		c.Close()
	}
	cancel()
	if err := <-ended; err != nil {
		return err
	}
	return errors.New("OpenVPN ended")
}

// manage speaks with the server until the connection ends.
func (v *vpn) manage(c net.Conn) {
	v.mu.Lock()
	v.send = func(text string) {
		_ = c.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if _, err := c.Write([]byte(text + "\n")); err != nil {
			c.Close()
		}
	}
	v.send("state on\nbytecount 5\nstate")
	v.mu.Unlock()

	in := bufio.NewScanner(c)
	in.Buffer(make([]byte, 64<<10), 1<<20)
	var kind string // of the notification whose environment is being read
	var id, key uint64
	env := map[string]string{}
	for in.Scan() {
		line := strings.TrimRight(in.Text(), "\r")
		switch {
		case strings.HasPrefix(line, ">BYTECOUNT_CLI:"):
			if n := numbers(line[len(">BYTECOUNT_CLI:"):]); len(n) == 3 {
				v.mu.Lock()
				if x := v.conns[n[0]]; x != nil {
					x.Received, x.Sent = n[1], n[2]
				}
				v.mu.Unlock()
			}
		case strings.HasPrefix(line, ">STATE:"), strings.Contains(line, ",CONNECTED,SUCCESS,"):
			if strings.Contains(line, ",CONNECTED,SUCCESS,") {
				v.mu.Lock()
				v.running, v.problem = true, ""
				v.mu.Unlock()
			}
		case line == ">CLIENT:ENV,END":
			v.mu.Lock()
			v.client(kind, id, key, env)
			v.mu.Unlock()
			kind = ""
			clear(env)
		case strings.HasPrefix(line, ">CLIENT:ENV,"):
			name, value, _ := strings.Cut(line[len(">CLIENT:ENV,"):], "=")
			env[name] = value
		case strings.HasPrefix(line, ">CLIENT:"):
			name, rest, _ := strings.Cut(line[len(">CLIENT:"):], ",")
			if name == "ADDRESS" {
				continue // a line of its own
			}
			clear(env)
			kind, id, key = name, 0, 0
			if n := numbers(rest); len(n) > 0 {
				id = n[0]
				if len(n) > 1 {
					key = n[1]
				}
			}
		case strings.HasPrefix(line, "ERROR:"):
			slog.Error("the VPN server refused a command", "answer", line)
		}
	}
}

func numbers(s string) (out []uint64) {
	for _, f := range strings.Split(s, ",") {
		n, err := strconv.ParseUint(f, 10, 64)
		if err != nil {
			break
		}
		out = append(out, n)
	}
	return out
}

// client answers a notification about one client.
func (v *vpn) client(kind string, id, key uint64, env map[string]string) {
	source := env["untrusted_ip"]
	if source == "" {
		source = env["untrusted_ip6"]
	}
	source = strings.TrimPrefix(source, "::ffff:")
	switch kind {
	case "CONNECT", "REAUTH":
		member, push, reason := v.judge(env, source)
		if reason != "" {
			v.record(env["username"], source, "VPN connection", "refused: "+reason)
			// the client learns no more than from a wrong password
			v.send(fmt.Sprintf(`client-deny %d %d "refused"`, id, key))
			if kind == "REAUTH" {
				v.kill(id)
			}
			return
		}
		if kind == "REAUTH" {
			v.send(fmt.Sprintf("client-auth-nt %d %d", id, key))
			return
		}
		at := addresses(v.doc, []Member{*member})[member.ID]
		v.conns[id] = &Connection{ID: id, Account: member.ID, Username: member.Username, Source: source, IPv4: at[0], IPv6: at[1], Since: time.Now(), member: *member, push: push}
		v.send(fmt.Sprintf("client-auth %d %d\n%s\nEND", id, key, strings.Join(push, "\n")))
	case "ESTABLISHED":
		if x := v.conns[id]; x != nil {
			x.open = true
			v.record(x.Username, x.Source, "VPN connection", "accepted: "+x.IPv4.String())
		}
	case "DISCONNECT":
		v.ended(id, "")
	}
}

// judge decides who connects: the certificate, the password and a profile have to belong to the same account.
func (v *vpn) judge(env map[string]string, source string) (m *Member, push []string, reason string) {
	username := strings.ToLower(env["username"])
	if ok, _ := v.failures.Try(username, source, time.Now()); !ok {
		return nil, nil, "too many failures"
	}
	reason = func() string {
		i := slices.IndexFunc(v.members.List, func(m Member) bool { return m.Username == username })
		if i < 0 {
			return "unknown account"
		}
		m = &v.members.List[i]
		if env["common_name"] != commonName(m.ID) {
			return "the certificate belongs to another account"
		}
		if m.Serial == "" || env["tls_serial_0"] != m.Serial {
			return "the certificate was replaced or revoked"
		}
		if bcrypt.CompareHashAndPassword([]byte(m.PasswordHash), []byte(env["password"])) != nil {
			return "wrong password"
		}
		return ""
	}()
	if reason != "" {
		return nil, nil, reason
	}
	v.failures.Passed(username, source)
	if !m.Enabled {
		return nil, nil, "the account is disabled"
	}
	push, ok := render.VPNClient(v.doc, render.Facts{Accounts: addresses(v.doc, v.members.List)}, m.ID)
	if !ok {
		return nil, nil, "no enabled profile"
	}
	return m, push, ""
}

// commonName is the name in the certificate of an account. It has the number, because a user name may change.
func commonName(id model.ID) string { return strings.ReplaceAll(string(id), ":", "-") }

// review ends the connections that would not be accepted now, or would get other routes.
func (v *vpn) review() {
	facts := render.Facts{Accounts: addresses(v.doc, v.members.List)}
	for id, x := range v.conns {
		i := slices.IndexFunc(v.members.List, func(m Member) bool { return m.ID == x.Account })
		if i >= 0 && v.members.List[i] == x.member {
			if push, ok := render.VPNClient(v.doc, facts, x.Account); ok && slices.Equal(push, x.push) {
				continue
			}
		}
		v.kill(id)
	}
}

func (v *vpn) kill(id uint64) {
	if v.send != nil {
		v.send(fmt.Sprintf("client-kill %d", id))
	}
}

func (v *vpn) ended(id uint64, why string) {
	x := v.conns[id]
	if x == nil {
		return
	}
	delete(v.conns, id)
	if !x.open {
		return
	}
	result := fmt.Sprintf("ended after %s, %d bytes received, %d sent", time.Since(x.Since).Round(time.Second), x.Received, x.Sent)
	if why != "" {
		result += ": " + why
	}
	v.record(x.Username, x.Source, "VPN connection", result)
}

func (v *vpn) record(username, source, action, result string) {
	slog.Info(action, "username", username, "source", source, "result", result)
	v.last++
	v.events = append(v.events, VPNEvent{v.last, time.Now(), username, source, action, result})
	v.events = v.events[max(0, len(v.events)-maxEvents):]
}

// status tells what happens. Events up to seen are already in the access log, and are forgotten.
func (v *vpn) status(seen uint64) VPNStatus {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.events = slices.DeleteFunc(v.events, func(e VPNEvent) bool { return e.ID <= seen })
	st := VPNStatus{Version: v.members.Version, Running: v.running, Problem: v.problem, Authority: Fingerprint(v.dir), Connections: []Connection{}, Events: slices.Clone(v.events)}
	for _, x := range v.conns {
		if x.open {
			st.Connections = append(st.Connections, *x)
		}
	}
	slices.SortFunc(st.Connections, func(a, b Connection) int { return a.Since.Compare(b.Since) })
	return st
}

// end closes a connection. The client may connect again: whoever must not is disabled.
func (v *vpn) end(id uint64) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.conns[id] == nil {
		return ErrNoConnection
	}
	v.kill(id)
	return nil
}

// replaceMembers puts a list of accounts in use. The same version may come again.
func (v *vpn) replaceMembers(in Members) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if in.Version < v.members.Version {
		return ErrOldAccounts
	}
	b, err := json.Marshal(in)
	if err != nil {
		return err
	}
	if err := replace(filepath.Join(filepath.Dir(v.dir), "vpn-accounts.json"), b, 0o600); err != nil {
		return err
	}
	v.members = in
	if v.doc != nil {
		v.review()
	}
	return nil
}

// issue makes a client file. It works when its serial comes back in the list of accounts.
func (v *vpn) issue(account model.ID) (*ClientFile, error) {
	if !account.IsAccount() {
		return nil, model.Issues{{Message: "a VPN account is needed"}}
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.doc == nil || v.conf == "" {
		return nil, ErrVPNOff
	}
	ca, err := v.authority()
	if err != nil {
		return nil, err
	}
	key, cert, serial, err := ca.issue(commonName(account), clientYears, x509.ExtKeyUsageClientAuth)
	if err != nil {
		return nil, err
	}
	tls, err := v.sys.ClientKey(ca.path("tls-crypt-v2.key"))
	if err != nil {
		return nil, err
	}
	parsed, err := x509.ParseCertificate(decode(cert))
	if err != nil {
		return nil, err
	}
	text := render.VPNFile(v.doc, serverName)
	for _, part := range [][2]string{{"ca", string(ca.pem)}, {"cert", string(cert)}, {"key", string(key)}, {"tls-crypt-v2", tls}} {
		text += fmt.Sprintf("<%s>\n%s\n</%s>\n", part[0], strings.TrimSpace(part[1]), part[0])
	}
	return &ClientFile{text, serial.String(), parsed.NotAfter}, nil
}
