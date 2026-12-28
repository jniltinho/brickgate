package agent

import (
	"bufio"
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"brickgate/internal/model"
	"brickgate/internal/render"
	"brickgate/internal/throttle"
)

// serverName is the name in the certificate of the server, which every client checks.
const serverName = "brickgate VPN server"

// maxEvents is how many events wait for the web process; the log of the system has them all.
const maxEvents = 1000

var (
	// ErrVPNOff refuses a client file while there is nothing to connect to.
	ErrVPNOff = errors.New("the VPN server is off: configure and enable it first")
	// ErrNoConnection is the end of a connection that is not there.
	ErrNoConnection = errors.New("this connection has already ended")
)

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

// openvpn runs the server and decides who connects. It does not depend on the web process.
type openvpn struct {
	sys      System
	dir      string
	accounts *accounts
	failures throttle.Throttle

	mu      sync.Mutex
	ca      *authority
	doc     *model.Document
	conf    string
	stop    func() // ends the server and waits for it
	running bool
	problem string
	conns   map[uint64]*Connection
	send    func(string) // to the server; nil when it does not run
	events  []VPNEvent
	last    uint64 // number of the last event
}

func newOpenVPN(sys System, dir string, list *accounts) *openvpn {
	return &openvpn{sys: sys, dir: filepath.Join(dir, "vpn"), accounts: list, conns: map[uint64]*Connection{}, last: uint64(time.Now().UnixMicro())}
}

// authority opens the certificate authority at its first use.
func (v *openvpn) authority() (*authority, error) {
	if v.ca == nil {
		ca, err := openAuthority(v.dir)
		if err != nil {
			return nil, err
		}
		v.ca = ca
	}
	return v.ca, nil
}

// use follows the configuration in use: it starts, restarts or stops the server and ends what is no longer allowed.
func (v *openvpn) use(d *model.Document, _ render.Facts) {
	conf := ""
	if d != nil {
		conf = render.VPNServer(d, v.dir)
	}
	v.mu.Lock()
	v.doc = d
	if conf == v.conf {
		v.mu.Unlock()
		v.review()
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
	said := ""
	v.mu.Lock()
	defer v.mu.Unlock()
	v.stop = keep(2*time.Second, func(ctx context.Context) {
		err := v.serve(ctx, conf)
		if text := fmt.Sprint(err); ctx.Err() == nil && text != said {
			slog.Error("the VPN server stopped, and is started again", "err", text)
			said = text
		}
	})
}

// serve runs the server once, until it ends.
func (v *openvpn) serve(ctx context.Context, conf string) (err error) {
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
	if err := manageOpenVPN(ctx, v.sys, v.dir, "server.conf", conf, v.manage); err != nil {
		return err
	}
	return errors.New("OpenVPN ended")
}

// manage speaks with the server until the connection ends.
func (v *openvpn) manage(c net.Conn) {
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

// client answers a notification about one client.
func (v *openvpn) client(kind string, id, key uint64, env map[string]string) {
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
func (v *openvpn) judge(env map[string]string, source string) (m *Member, push []string, reason string) {
	username := strings.ToLower(env["username"])
	if ok, _ := v.failures.Try(username, source, time.Now()); !ok {
		return nil, nil, "too many failures"
	}
	list := v.accounts.list()
	reason = func() string {
		i := slices.IndexFunc(list, func(m Member) bool { return m.Username == username })
		if i < 0 {
			return "unknown account"
		}
		m = &list[i]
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
	push, ok := render.VPNClient(v.doc, render.Facts{Accounts: addresses(v.doc, list)}, m.ID)
	if !ok {
		return nil, nil, "no enabled profile"
	}
	return m, push, ""
}

// commonName is the name in the certificate of an account. It has the number, because a user name may change.
func commonName(id model.ID) string { return strings.ReplaceAll(string(id), ":", "-") }

// review ends the connections that would not be accepted now, or would get other routes.
func (v *openvpn) review() {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.doc == nil {
		return
	}
	list := v.accounts.list()
	facts := render.Facts{Accounts: addresses(v.doc, list)}
	for id, x := range v.conns {
		i := slices.IndexFunc(list, func(m Member) bool { return m.ID == x.Account })
		if i >= 0 && list[i] == x.member {
			if push, ok := render.VPNClient(v.doc, facts, x.Account); ok && slices.Equal(push, x.push) {
				continue
			}
		}
		v.kill(id)
	}
}

func (v *openvpn) kill(id uint64) {
	if v.send != nil {
		v.send(fmt.Sprintf("client-kill %d", id))
	}
}

func (v *openvpn) ended(id uint64, why string) {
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

func (v *openvpn) record(username, source, action, result string) {
	slog.Info(action, "username", username, "source", source, "result", result)
	v.last++
	v.events = append(v.events, VPNEvent{v.last, time.Now(), username, source, action, result})
	v.events = v.events[max(0, len(v.events)-maxEvents):]
}

// status tells what happens. Events up to seen are already in the access log, and are forgotten.
func (v *openvpn) status(seen uint64) VPNStatus {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.events = slices.DeleteFunc(v.events, func(e VPNEvent) bool { return e.ID <= seen })
	st := VPNStatus{Version: v.accounts.all().Version, Running: v.running, Problem: v.problem, Authority: Fingerprint(v.dir), Connections: []Connection{}, Events: slices.Clone(v.events)}
	for _, x := range v.conns {
		if x.open {
			st.Connections = append(st.Connections, *x)
		}
	}
	slices.SortFunc(st.Connections, func(a, b Connection) int { return a.Since.Compare(b.Since) })
	return st
}

// end closes a connection. The client may connect again: whoever must not is disabled.
func (v *openvpn) end(id uint64) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.conns[id] == nil {
		return ErrNoConnection
	}
	v.kill(id)
	return nil
}

// issue makes a client file. It works when its serial comes back in the list of accounts.
func (v *openvpn) issue(account model.ID) (*ClientFile, error) {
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
