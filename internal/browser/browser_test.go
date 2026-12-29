//go:build browser

// Package browser serves the real console and the real agent over a machine that exists only in memory, and runs the
// browser tests of frontend/browser against it: make test-browser. Nothing of this computer is changed.
package browser

import (
	"archive/tar"
	"bufio"
	"cmp"
	"compress/gzip"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"brickgate/internal/agent"
	"brickgate/internal/config"
	"brickgate/internal/fetch"
	"brickgate/internal/fwlog"
	"brickgate/internal/ips"
	"brickgate/internal/model"
	"brickgate/internal/render"
	"brickgate/internal/sample"
	"brickgate/internal/server"
	"brickgate/internal/service"
	"brickgate/internal/store"
)

const password = "browser tests"

// machine is an agent.System in memory.
type machine struct {
	mu     sync.Mutex
	loaded string
	files  map[string]string
	store  *store.Store
	start  time.Time

	settings render.Machine
	outside  string // address of wan0; "-" for none
	uplink   string // with the default route of the agent

	installed map[string]bool // of the updates
	updating  bool
}

var newer = []agent.Package{
	{Name: "brickgate", Summary: "BrickGate, a network firewall with a web console", From: "0.4.0", To: "0.5.0", Origin: "BrickGate", Size: 17100000},
	{Name: "bash", Summary: "GNU Bourne Again SHell", From: "5.2.37-2+b5", To: "5.2.37-2+b7", Origin: "Debian", Size: 1500000},
	{Name: "libssl3t64", Summary: "Secure Sockets Layer toolkit - shared libraries", From: "3.5.9-1~deb13u1", To: "3.5.10-1~deb13u1", Origin: "Debian-Security", Security: true, Size: 2472404},
	{Name: "openssl", Summary: "Secure Sockets Layer toolkit - cryptographic utility", From: "3.5.9-1~deb13u1", To: "3.5.10-1~deb13u1", Origin: "Debian-Security", Security: true, Size: 1524276},
	{Name: "tzdata", Summary: "time zone and daylight-saving time data", From: "2026e-0+deb13u1", To: "2026f-0+deb13u1", Origin: "Debian", Size: 260000},
}

func (m *machine) Packages() (agent.Packages, error) {
	list, _ := m.PlanUpdate(nil)
	m.mu.Lock()
	defer m.mu.Unlock()
	p := agent.Packages{List: list, Held: 1}
	if m.installed["libssl3t64"] {
		p.Restart = []string{"kernel", "sshd"}
	}
	return p, nil
}
func (m *machine) PackagesChanged() (time.Time, time.Time) {
	return m.start, time.Now().Add(-time.Hour)
}
func (m *machine) PlanUpdate(names []string) (out []agent.Package, _ error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, p := range newer {
		if !m.installed[p.Name] && (len(names) == 0 || slices.Contains(names, p.Name)) {
			out = append(out, p)
		}
	}
	return out, nil
}
func (m *machine) Updating() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.updating
}

// StartUpdate writes what apt does, a little faster than it.
func (m *machine) StartUpdate(dir string, want agent.Update) error {
	list, _ := m.PlanUpdate(want.Names)
	m.mu.Lock()
	m.updating = true
	m.mu.Unlock()
	add := func(file, format string, args ...any) {
		f, err := os.OpenFile(filepath.Join(dir, "update."+file), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err == nil {
			fmt.Fprintf(f, format+"\n", args...)
			f.Close()
		}
	}
	go func() {
		pause := func() { time.Sleep(400 * time.Millisecond) }
		if want.Check {
			add("progress", "dlstatus:1:40.0000:Retrieving file 1 of 2")
			add("log", "Hit:1 http://security.debian.org/debian-security trixie-security InRelease")
			time.Sleep(time.Second)
		} else {
			add("log", "%d upgraded, 0 newly installed, 0 to remove and 1 not upgraded.", len(list))
			add("progress", "dlstatus:1:60.0000:Retrieving file 1 of 1")
			pause()
			for i, p := range list {
				at := func(part float64) float64 { return 100 * (float64(i) + part) / float64(len(list)) }
				add("progress", "pmstatus:%s:%.4f:Unpacking %s (amd64)", p.Name, at(0.3), p.Name)
				add("log", "Unpacking %s (%s) over (%s) ...", p.Name, p.To, p.From)
				pause()
				add("progress", "pmstatus:%s:%.4f:Configuring %s (amd64)", p.Name, at(0.6), p.Name)
				add("log", "Setting up %s (%s) ...", p.Name, p.To)
				pause()
				add("progress", "pmstatus:%s:%.4f:Installed %s (amd64)", p.Name, at(1), p.Name)
			}
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		if !want.Check {
			for _, p := range list {
				if m.installed == nil {
					m.installed = map[string]bool{}
				}
				m.installed[p.Name] = true
			}
		}
		add("result", "0")
		m.updating = false
	}()
	return nil
}

func (m *machine) Addresses() (render.Facts, error) { return render.Facts{}, nil }
func (m *machine) Check(string) error               { return nil }
func (m *machine) Load(r string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.loaded = r
	return nil
}
func (m *machine) Loaded() (n uint8, _ error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, mark, ok := strings.Cut(m.loaded, "ct mark 0 ct mark set 0x"); ok {
		_, err := fmt.Sscanf(mark[:2], "%x", &n)
		return n, err
	}
	return 0, nil
}
func (m *machine) Counters() (map[string]uint64, error) {
	n := uint64(time.Since(m.start).Milliseconds())
	return map[string]uint64{render.CountAllowed: 10 * n, render.CountBlocked: n}, nil
}
func (m *machine) InUse(uint8) (bool, error)        { return false, nil }
func (m *machine) Forget(uint8) error               { return nil }
func (m *machine) ForgetNetwork(netip.Prefix) error { return nil }
func (m *machine) Files() (map[string]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.files, nil
}
func (m *machine) Network(files map[string]string, _ []render.Link) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.files = files
	return nil
}
func (m *machine) Links() ([]agent.Link, error) {
	n := uint64(time.Since(m.start).Milliseconds())
	link := func(name, mac, address string) agent.Link {
		return agent.Link{Name: name, MAC: mac, Up: true, Carrier: true, Addresses: []netip.Prefix{netip.MustParsePrefix(address)}, Received: n * 900, Sent: n * 200}
	}
	m.mu.Lock()
	outside, uplink := m.outside, m.uplink
	_, second := m.files[render.NetworkPrefix+"spare0.network"]
	m.mu.Unlock()
	wan := link("wan0", "02:00:00:00:00:02", cmp.Or(strings.TrimPrefix(outside, "-"), "203.0.113.1/24"))
	if outside == "-" {
		wan.Addresses = nil
	}
	wan.Gateways = []netip.Addr{netip.MustParseAddr("203.0.113.2")}
	wan.Defaults = []agent.Default{{Device: "wan0", Gateway: wan.Gateways[0], Ours: uplink == "wan0"}, {Device: "wan0", Gateway: wan.Gateways[0]}}
	spare := agent.Link{Name: "spare0", MAC: "02:00:00:00:00:03", Addresses: []netip.Prefix{}}
	if second {
		spare = link("spare0", spare.MAC, "192.0.2.1/24")
		spare.Gateways = []netip.Addr{netip.MustParseAddr("192.0.2.2")}
		spare.Defaults = []agent.Default{{Device: "spare0", Gateway: spare.Gateways[0], Ours: uplink == "spare0"}, {Device: "spare0", Gateway: spare.Gateways[0]}}
	}
	return []agent.Link{link("lan0", "02:00:00:00:00:01", "10.0.0.1/24"), wan, spare}, nil
}

// Echoes reaches everything through each card, but 198.51.100.66 through the first one.
func (m *machine) Echoes(device string, _ bool, answer func(netip.Addr, uint16)) (agent.Echoes, error) {
	return echoes{device, answer}, nil
}
func (m *machine) DefaultRoute(_ bool, device string, _ netip.Addr) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.uplink = device
	return nil
}
func (m *machine) ForgetTranslated(netip.Addr) error { return nil }

type echoes struct {
	device string
	answer func(netip.Addr, uint16)
}

func (e echoes) Close() error { return nil }
func (e echoes) Send(to netip.Addr, number uint16) error {
	if e.device != "wan0" || to != netip.MustParseAddr("198.51.100.66") {
		time.AfterFunc(12*time.Millisecond, func() { e.answer(to, number) })
	}
	return nil
}
func (m *machine) Synchronised() (bool, error)               { return true, nil }
func (m *machine) IPsec(ctx context.Context, _ string) error { <-ctx.Done(); return nil }
func (m *machine) Settings(s render.Machine) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.settings = s
	return nil
}
func (m *machine) Shell() (agent.ShellStatus, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return agent.ShellStatus{Installed: true, Running: !m.settings.SSHOff, Passwords: true, Keys: true, Root: "keys",
		Users: []agent.ShellUser{{Name: "root"}, {Name: "ana", Password: true}}}, nil
}
func (m *machine) SetShellPassword(string, string) error { return nil }
func (m *machine) Services(render.Services) error        { return nil }
func (m *machine) Idle(render.Services) []string         { return nil }
func (m *machine) ForgetNames() error                    { return nil }

// Capture sees a client that opens a connection, again and again.
func (m *machine) Capture(ctx context.Context, _, _ string, _ int, out io.Writer) (int, error) {
	b := binary.LittleEndian.AppendUint32(nil, 0xa1b2c3d4)
	b = binary.LittleEndian.AppendUint32(append(b, make([]byte, 16)...), 101) // packets without an Ethernet header
	for tick := time.Tick(200 * time.Millisecond); ; {
		if _, err := out.Write(b); err != nil {
			return 0, err
		}
		b = binary.LittleEndian.AppendUint32(nil, uint32(time.Now().Unix()))
		for _, n := range []uint32{0, 40, 60} {
			b = binary.LittleEndian.AppendUint32(b, n)
		}
		b = append(b, 0x45, 0, 0, 60, 0, 0, 0, 0, 64, 6, 0, 0, 10, 0, 0, 5, 203, 0, 113, 2, 0xc0, 0, 1, 187, 0, 0, 0, 1, 0, 0, 0, 0, 0x50, 2, 0, 0, 0, 0, 0, 0)
		select {
		case <-ctx.Done():
			return 0, nil
		case <-tick:
		}
	}
}
func (m *machine) Leases() ([]agent.Lease, error) {
	return []agent.Lease{{Address: netip.MustParseAddr("10.0.0.150"), MAC: "02:00:00:00:01:50", Name: "printer", Until: time.Now().Add(20 * time.Hour)}}, nil
}
func (m *machine) WireGuard(string, int, string, []netip.Prefix) error { return nil }

// Peers has heard every device.
func (m *machine) Peers(string) (map[string]agent.Peer, error) {
	list, err := m.store.Devices()
	out := map[string]agent.Peer{}
	for _, d := range list {
		out[d.PublicKey] = agent.Peer{Source: "198.51.100.77:40000", Heard: time.Now(), Received: 52000, Sent: 810000}
	}
	return out, err
}
func (m *machine) Usage() (agent.UsageService, error)       { return agent.UsageService{}, nil }
func (m *machine) PrepareUsage(string) error                { return nil }
func (m *machine) StartUsage() error                        { return nil }
func (m *machine) EngineVersion() (string, error)           { return "", nil }
func (m *machine) Engine(int) agent.EngineState             { return agent.EngineState{} }
func (m *machine) StartEngine(int, map[string]string) error { return nil }
func (m *machine) StopEngine(int) error                     { return nil }
func (m *machine) EngineEvents(int) (ips.Batch, error)      { return ips.Batch{}, nil }
func (m *machine) Queues() (map[int]agent.Queue, error)     { return nil, nil }
func (m *machine) Generation() (uint32, error)              { return 0, nil }
func (m *machine) Inspect(string) error                     { return nil }
func (m *machine) Probes(func(int, bool, uint16)) (agent.Probes, error) {
	return nil, errors.New("no sockets here")
}
func (m *machine) Offload(string, []int, bool) ([]int, error) { return nil, nil }
func (m *machine) ClientKey(string) (string, error)           { return "a key", nil }

// OpenVPN is a server to which the first account with a client file connects at once.
func (m *machine) OpenVPN(ctx context.Context, conf string) error {
	b, err := os.ReadFile(conf)
	if err != nil {
		return err
	}
	_, path, _ := strings.Cut(string(b), "management ")
	path, _, _ = strings.Cut(path, " ")
	c, err := net.Dial("unix", path)
	if err != nil {
		return err
	}
	defer c.Close()
	go func() { <-ctx.Done(); c.Close() }()
	var mu sync.Mutex
	say := func(lines ...string) {
		mu.Lock()
		defer mu.Unlock()
		fmt.Fprint(c, strings.Join(lines, "\r\n")+"\r\n")
	}
	say(">STATE:1,CONNECTED,SUCCESS,10.242.2.1,,,,")
	if filepath.Base(conf) == "server.conf" {
		go func() {
			for ; ctx.Err() == nil; time.Sleep(200 * time.Millisecond) {
				_, list, _ := m.store.VPNAccounts()
				for _, a := range list {
					if a.VPNSerial != "" {
						time.Sleep(300 * time.Millisecond) // the agent learns the serial
						say(">CLIENT:CONNECT,1,1", ">CLIENT:ENV,username="+a.Username, ">CLIENT:ENV,password="+password,
							fmt.Sprintf(">CLIENT:ENV,common_name=account-%d", a.ID), ">CLIENT:ENV,tls_serial_0="+a.VPNSerial, ">CLIENT:ENV,untrusted_ip=198.51.100.44", ">CLIENT:ENV,END",
							">CLIENT:ESTABLISHED,1", ">CLIENT:ENV,END", ">BYTECOUNT_CLI:1,52000,810000")
						return
					}
				}
			}
		}()
	}
	for in := bufio.NewScanner(c); in.Scan(); {
		if in.Text() == "client-kill 1" {
			say("SUCCESS: killed", ">CLIENT:DISCONNECT,1", ">CLIENT:ENV,END")
		}
	}
	return nil
}

// measured is the agent on a machine with ntopng, which answers as the real one did when it was recorded.
type measured struct {
	*agent.Client
	store *store.Store
}

func (m measured) Usage() (agent.UsageStatus, error) {
	st := agent.UsageStatus{State: agent.UsageOff, Version: "7.0.261221"}
	if d, _, err := m.store.Current(); err == nil && d.Index()["usage"].Data.(*model.Usage).Enabled {
		st.State, st.Token = agent.UsageActive, "test"
	}
	return st, nil
}

// snort is the intrusion prevention of a machine that has it, which recognised something just before it is asked.
type snort struct {
	measured
	mu     sync.Mutex
	rules  *agent.IPSFile
	events []agent.IPSEvent
}

func (m *snort) IPS(seen uint64) (agent.IPSStatus, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st := agent.IPSStatus{State: agent.IPSOff, Version: "3.13.3.0", Events: []agent.IPSEvent{}}
	for _, e := range m.events {
		if e.ID > seen {
			st.Events = append(st.Events, e)
		}
	}
	d, _, err := m.store.Current()
	if err != nil || !d.Index()["ips"].Data.(*model.IPS).Enabled {
		return st, err
	}
	if st.State = agent.IPSNoRules; m.rules != nil {
		st.State = agent.IPSActive
		st.Rules = agent.IPSRules{Source: m.rules.Source, Fetched: m.rules.Fetched, Total: 3, Left: map[string]int{ips.ErrCompiled.Error(): 1}}
		st.Used = map[string]int{"malware": 1, "servers": 1}
	}
	return st, nil
}

func (m *snort) SetIPSRules(f agent.IPSFile) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rules = &f
	return nil
}

func attacks() (out []agent.IPSEvent) {
	e := agent.IPSEvent{At: time.Now(), Protocol: "tcp", Destination: netip.MustParseAddr("10.10.0.80"), DestinationPort: 8088, SourcePort: 40000}
	for i, x := range []struct {
		sid                     uint32
		group, message, outcome string
		source                  string
	}{
		{1000001, "malware", "MALWARE-CNC <img src=x onerror=alert(1)> outbound", "blocked", "198.51.100.7"},
		{1000002, "servers", "SERVER-WEBAPP example traversal attempt", "warned", "2001:db8:66::7"},
		{1000002, "servers", "SERVER-WEBAPP example traversal attempt", "warned", "2001:db8:66::7"},
		{1000003, "protocols", "PROTOCOL-DNS example query", "missed", "198.51.100.9"},
	} {
		e.ID, e.SID, e.Rev, e.Group, e.Message, e.Outcome, e.Source = uint64(i+1), x.sid, 1, x.group, x.message, x.outcome, netip.MustParseAddr(x.source)
		out = append(out, e)
	}
	return out
}

func ntopng(t *testing.T) string {
	start := time.Now()
	files := map[string]string{"ntopng/interfaces": "interfaces", "interface/data": "interface", "interface/l7/stats": "l7", "host/active": "hosts", "host/data": "host",
		"host/custom_data": "counters", "flow/active": "flows", "host/alert/list": "alerts-host", "flow/alert/list": "alerts-flow"}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/lua/rest/v2/get/"), ".lua")
		if h := r.FormValue("host"); h != "" && h != "10.10.0.10" {
			path = "notfound"
			files[path] = path
		}
		b, _ := os.ReadFile("../ntopng/testdata/" + files[path] + ".json")
		text := strings.ReplaceAll(string(b), `"name":"203.0.113.2"`, `"name":"<img src=x onerror=alert(1)>"`)
		if path == "interface/l7/stats" { // TLS goes on
			text = strings.Replace(text, "147099", fmt.Sprint(147099+time.Since(start).Milliseconds()*1000), 1)
		}
		fmt.Fprint(w, text)
	}))
	t.Cleanup(s.Close)
	return s.Listener.Addr().String()
}

// console serves a configuration, or without one a new machine that waits for its setup, and returns its address.
func console(t *testing.T, d *model.Document) string {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open(config.Config{DBDriver: "sqlite", DataDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	m := &machine{store: st, start: time.Now().Add(-time.Hour)}
	a, err := agent.New(m, filepath.Join(dir, "agent"), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	logs := filepath.Join(dir, "log")
	a.Log = &fwlog.Writer{Dir: logs, Group: os.Getgid(), Days: 30, Size: 10 << 20}
	ctx, stop := context.WithCancel(t.Context())
	served := make(chan error, 1)
	socket := filepath.Join(dir, "agent.sock")
	go func() { served <- a.Serve(ctx, socket, os.Getgid(), uint32(os.Getuid())) }()
	t.Cleanup(func() {
		stop()
		a.Close()
		if err := <-served; err != nil {
			t.Error(err)
		}
	})
	client := agent.NewClient(socket)
	if err := client.WaitSocket(5 * time.Second); err != nil {
		t.Fatal(err)
	}
	s := service.New(st, 30*time.Minute)
	s.Fetcher = fetch.Client{Transport: published.Client().Transport.(*http.Transport), Inside: true, Hosts: []string{published.Listener.Addr().String()}}
	s.IPSAddress = published.URL + "/rules.tar.gz"
	s.UsageAddress = ntopng(t)
	s.Agent, s.Machine.DataDir, s.Machine.LogDir, s.Machine.Version = &snort{measured: measured{client, st}, events: attacks()}, dir, logs, "test"
	if d == nil {
		return newMachine(t, s, m)
	}
	for _, in := range []service.AccountInput{{Username: "ana", FullName: "Ana Example", Role: store.Admin}, {Username: "aldo", FullName: "Aldo Example", Role: store.Auditor},
		{Username: "bia", FullName: "Bia Example", Role: store.NoRole, VPN: true}} {
		in.Enabled, in.Password = true, password
		if _, err := s.SaveAccount(0, in, ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.Change("setup", "", func(now *model.Document) error { now.Objects = d.Objects; return nil }); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Truncate(time.Minute)
	for i := range 7 * 24 * 60 / 5 { // a week, and each minute of the last hour
		for _, at := range []time.Time{now.Add(-time.Duration(i) * 5 * time.Minute), now.Add(-time.Duration(i%60) * time.Minute)} {
			x := uint64(i%97) * 1000
			if err := st.AddSample(store.Sample{At: at.UnixMilli(), Seconds: 60, CPU: float64(i % 40), Memory: 40, Allowed: x, Blocked: x / 9, Clients: i % 5,
				Traffic: map[string][2]uint64{"wan0": {x * 900, x * 100}, "lan0": {x * 100, x * 900}}}, 0); err != nil {
				t.Fatal(err)
			}
		}
	}
	hour := now.Truncate(time.Hour)
	for i := range 40 * 24 {
		x := uint64(1+i%24) * 1e6
		at := hour.Add(-time.Duration(i) * time.Hour).UnixMilli()
		if err := st.SetUsage(at, []store.Usage{
			{Hour: at, Interface: "lan", Host: "10.10.0.10", Sent: x / 10, Received: x, Applications: map[string][2]uint64{"TLS": {x / 20, x / 2}, "HTTP": {x / 20, x / 2}}},
			{Hour: at, Interface: "lan", Host: "", Sent: x / 100, Received: x / 50, Applications: map[string][2]uint64{"": {x / 100, x / 50}}}}); err != nil {
			t.Fatal(err)
		}
	}
	go a.FollowUpdates(ctx)
	go s.Monitor(ctx)
	go s.FollowUsage(ctx)
	go s.FollowLists(ctx)
	go s.FollowIPS(ctx)
	go s.FollowRemoteLog(ctx)
	go func() {
		for i := 0; ctx.Err() == nil; i++ {
			e := fwlog.Entry{At: time.Now().UnixMilli(), Action: "allow", Rule: "web", In: "lan0", Out: "wan0", Protocol: "TCP", Source: "10.0.0.5", SourcePort: 40000, Target: "198.51.100.80", TargetPort: 443, Length: 60}
			if i%2 == 1 {
				e.Action, e.Rule, e.In, e.Out, e.Source, e.Target, e.TargetPort = "drop", "default", "wan0", "", "198.51.100.66", "203.0.113.1", 23
			}
			a.Log.Add(e)
			time.Sleep(300 * time.Millisecond)
		}
	}()
	return serve(t, s)
}

func serve(t *testing.T, s *service.Service) string {
	srv := httptest.NewUnstartedServer(server.New(s))
	if err := server.NoteAccepted(srv.Config); err != nil {
		t.Fatal(err)
	}
	srv.EnableHTTP2 = true
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return srv.URL
}

// newMachine serves the wizard, and beside it what the test does at the machine: a new code, and the cable outside.
func newMachine(t *testing.T, s *service.Service, m *machine) string {
	t.Helper()
	edit, err := service.Provisional("lo", "10.0.0.1/24", true)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Store.StartSetup(""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Change("setup", "", func(d *model.Document) error {
		err := edit(d)
		d.Index()[service.InternalID].Data.(*model.Interface).Device = "lan0"
		d.Index()["system"].Data.(*model.System).Hostname = "firewall"
		return err
	}); err != nil {
		t.Fatal(err)
	}
	at := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if address := r.FormValue("outside"); address != "" {
			m.mu.Lock()
			m.outside = address
			m.mu.Unlock()
			return
		}
		code, err := s.NewSetupCode()
		if err != nil {
			w.WriteHeader(500)
		}
		fmt.Fprint(w, code)
	}))
	t.Cleanup(at.Close)
	return serve(t, s) + " " + at.URL
}

// published is where the address lists and the rules of the intrusion prevention come from.
var published = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/rules.tar.gz" {
		name := "snort3-community-rules/snort3-community.rules"
		if r.URL.RawQuery != "" {
			if name = "rules/snort3-server-webapp.rules"; r.URL.Query().Get("oinkcode") != strings.Repeat("0a", 20) {
				w.WriteHeader(422)
				return
			}
		}
		text := `alert tcp any any -> any 80 ( msg:"MALWARE-CNC example outbound"; content:"one",fast_pattern,nocase; metadata:policy balanced-ips drop; sid:1000001; rev:1; )
alert tcp any any -> any 80 ( msg:"SERVER-WEBAPP example traversal attempt"; content:"two",fast_pattern,nocase; metadata:policy balanced-ips drop; sid:1000002; rev:1; )
alert udp any any -> any 53 ( msg:"PROTOCOL-DNS example query"; content:"three",fast_pattern,nocase; sid:1000003; rev:1; )
`
		z := gzip.NewWriter(w)
		f := tar.NewWriter(z)
		_ = f.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(text))})
		_, _ = f.Write([]byte(text))
		_ = f.Close()
		_ = z.Close()
		return
	}
	if r.URL.Path != "/bad.txt" {
		http.NotFound(w, r)
		return
	}
	_, _ = w.Write([]byte("# bad networks\n198.51.100.0/24 ; one\n2001:db8:bad::/48\n10.0.0.0/8\n"))
}))

func TestBrowser(t *testing.T) {
	big := model.NewDocument()
	for i := range 5000 {
		big.Objects = append(big.Objects, model.Object{ID: model.ID(fmt.Sprintf("h%d", i)), Kind: "host", Name: fmt.Sprintf("Host %04d", i),
			Data: &model.Host{IPv4: netip.AddrFrom4([4]byte{10, 1, byte(i >> 8), byte(i)})}})
	}
	big.Index()["console"].Data.(*model.Console).Networks = []model.ID{"h1"}
	logs, err := net.Listen("tcp", "127.0.0.1:0") // a log server; what it gets is tested in internal/service
	if err != nil {
		t.Fatal(err)
	}
	defer logs.Close()
	go func() {
		for {
			c, err := logs.Accept()
			if err != nil {
				return
			}
			go func() { _, _ = io.Copy(io.Discard, c) }()
		}
	}()
	_, logPort, _ := net.SplitHostPort(logs.Addr().String())
	parts, err := filepath.Glob("../../frontend/browser/*.spec.js")
	if err != nil || len(parts) == 0 {
		t.Fatal(parts, err)
	}
	run := func(t *testing.T, part, one, other string) {
		c := exec.Command("npx", append([]string{"playwright", "test"}, strings.Fields(os.Getenv("ARGS"))...)...)
		c.Dir = "../../frontend"
		c.Env = append(os.Environ(), "PART="+part, "RESULTS=browser-results/"+part, "CONSOLE="+one, "BIG_CONSOLE="+other, "MACHINE="+other, "PASSWORD="+password, "LISTS="+published.URL, "LOG_PORT="+logPort)
		out, err := c.CombinedOutput()
		t.Logf("%s", out)
		if err != nil {
			t.Error(err)
		}
	}
	const alone = "speed" // it measures time
	t.Run("parts", func(t *testing.T) {
		for _, path := range parts { // each part has a console of its own, so they run at the same time
			part := strings.TrimSuffix(filepath.Base(path), ".spec.js")
			if part == alone {
				continue
			}
			// made one after the other: an agent changes the umask of the whole process while it opens its socket
			d := sample.Document()
			if part == "setup" {
				d = nil
			}
			one, machine, _ := strings.Cut(console(t, d), " ")
			t.Run(part, func(t *testing.T) {
				t.Parallel()
				run(t, part, one, machine)
			})
		}
	})
	t.Run(alone, func(t *testing.T) { run(t, alone, console(t, sample.Document()), console(t, big)) })
}
