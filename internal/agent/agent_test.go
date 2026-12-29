package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"brickgate/internal/ips"
	"brickgate/internal/model"
	"brickgate/internal/render"
)

// machine is a System in memory that fails where it is told to.
type machine struct {
	packages         []Package
	changed, checked time.Time
	asks             int
	update           *Update
	updating         bool

	loaded    string
	files     map[string]string
	open      bool // the network changed under a ruleset that was not the closed one
	addresses map[string][]netip.Prefix
	inUse     []uint8
	forgot    []uint8
	moved     []string     // devices that got the default route
	echoes    []func()     // answers on their way
	hidden    []netip.Addr // whose translated connections were ended
	fail      string
	settings  render.Machine
	password  string

	synchronised bool
	services     render.Services
	leases       []Lease
	idle         []string
	links        []Link
	asked        string   // of the last capture
	wireguard    []string // the configurations, "" without a device
	ended        []netip.Prefix
	tunnels      map[string]string // the configurations of the connections by WireGuard, by device
	sets         int
	peers        map[string]Peer
}

var errBroken = errors.New("broken")

func (m *machine) step(name string) error {
	if m.fail == name {
		m.fail = "" // once: the way back works
		return errBroken
	}
	return nil
}
func (m *machine) Addresses() (render.Facts, error) {
	return render.Facts{Addresses: m.addresses}, m.step("addresses")
}
func (m *machine) Check(string) error { return m.step("check") }
func (m *machine) Load(r string) error {
	if err := m.step("load"); err != nil {
		return err
	}
	m.loaded = r
	return nil
}
func (m *machine) Loaded() (uint8, error) {
	if err := m.step("verify"); err != nil {
		return 0, err
	}
	for n := range 256 {
		if strings.Contains(m.loaded, "ct mark set 0x"+string("0123456789abcdef"[n>>4])+string("0123456789abcdef"[n&15])+"000000\n") {
			return uint8(n), nil
		}
	}
	return 0, nil
}
func (m *machine) InUse(n uint8) (bool, error) {
	return slices.Contains(m.inUse, n), m.step("counter")
}
func (m *machine) Files() (map[string]string, error)    { return maps.Clone(m.files), m.step("files") }
func (m *machine) Counters() (map[string]uint64, error) { return nil, nil }
func (m *machine) Links() ([]Link, error)               { return m.links, nil }
func (m *machine) Network(files map[string]string, _ []render.Link) error {
	m.open = m.open || strings.Contains(m.loaded, "dport 80 ")
	m.files = files // as the real one, it can fail when a part is already done
	return m.step("network")
}
func (m *machine) OpenVPN(ctx context.Context, _ string) error { <-ctx.Done(); return nil }
func (m *machine) IPsec(ctx context.Context, _ string) error   { <-ctx.Done(); return nil }
func (m *machine) Synchronised() (bool, error)                 { return m.synchronised, nil }
func (m *machine) Shell() (ShellStatus, error) {
	return ShellStatus{Installed: true, Users: []ShellUser{{Name: "ana"}}}, nil
}
func (m *machine) SetShellPassword(user, password string) error {
	m.password = user + " " + password
	return nil
}
func (m *machine) Settings(s render.Machine) error {
	m.settings = s
	return m.step("settings")
}
func (m *machine) Services(s render.Services) error {
	m.services = s
	return m.step("services")
}
func (m *machine) Capture(ctx context.Context, device, filter string, snap int, out io.Writer) (int, error) {
	m.asked = fmt.Sprintf("%s %d %s", device, snap, filter)
	if err := m.step("capture"); err != nil {
		return 0, err
	}
	for ctx.Err() == nil {
		if _, err := out.Write(make([]byte, 100)); err != nil {
			return 0, err
		}
		time.Sleep(time.Second)
	}
	return 3, nil
}
func (m *machine) Packages() (Packages, error) {
	m.asks++
	return Packages{List: slices.Clone(m.packages), Restart: []string{"sshd"}}, nil
}
func (m *machine) PackagesChanged() (time.Time, time.Time) { return m.changed, m.checked }
func (m *machine) PlanUpdate(names []string) ([]Package, error) {
	return slices.DeleteFunc(slices.Clone(m.packages), func(p Package) bool { return len(names) > 0 && !slices.Contains(names, p.Name) }), nil
}
func (m *machine) StartUpdate(_ string, want Update) error {
	if err := m.step("update"); err != nil {
		return err
	}
	m.update, m.updating = &want, true
	return nil
}
func (m *machine) Updating() bool                           { return m.updating }
func (m *machine) Idle(s render.Services) []string          { return m.idle }
func (m *machine) ForgetNames() error                       { return nil }
func (m *machine) Leases() ([]Lease, error)                 { return m.leases, nil }
func (m *machine) Usage() (UsageService, error)             { return UsageService{}, nil }
func (m *machine) PrepareUsage(string) error                { return nil }
func (m *machine) StartUsage() error                        { return nil }
func (m *machine) EngineVersion() (string, error)           { return "", nil }
func (m *machine) Engine(int) EngineState                   { return EngineState{} }
func (m *machine) StartEngine(int, map[string]string) error { return nil }
func (m *machine) StopEngine(int) error                     { return nil }
func (m *machine) EngineEvents(int) (ips.Batch, error)      { return ips.Batch{}, nil }
func (m *machine) Queues() (map[int]Queue, error)           { return nil, nil }
func (m *machine) Generation() (uint32, error)              { return 0, nil }
func (m *machine) Inspect(string) error                     { return nil }
func (m *machine) Probes(func(int, bool, uint16)) (Probes, error) {
	return nil, errors.New("no sockets here")
}
func (m *machine) Offload(string, []int, bool) ([]int, error) { return nil, nil }
func (m *machine) ClientKey(string) (string, error)           { return "key", nil }
func (m *machine) ForgetNetwork(n netip.Prefix) error {
	m.ended = append(m.ended, n)
	return nil
}
func (m *machine) WireGuard(device string, _ int, config string, _ []netip.Prefix) error {
	if device != "wg-ga0" {
		return m.tunnelDevice(device, config)
	}
	if err := m.step("wireguard"); err != nil {
		return err
	}
	m.wireguard = append(m.wireguard, config)
	return nil
}
func (m *machine) Peers(string) (map[string]Peer, error) { return m.peers, nil }

func (m *machine) tunnelDevice(device, config string) error {
	if err := m.step("tunnel"); err != nil {
		return err
	}
	if m.tunnels == nil {
		m.tunnels = map[string]string{}
	}
	m.links = slices.DeleteFunc(m.links, func(l Link) bool { return l.Name == device })
	delete(m.tunnels, device)
	if config != "" {
		m.sets++
		m.tunnels[device], m.links = config, append(m.links, Link{Name: device})
	}
	return nil
}
func (m *machine) DefaultRoute(v6 bool, device string, gateway netip.Addr) error {
	m.moved = append(m.moved, device)
	return m.step("route")
}
func (m *machine) ForgetTranslated(a netip.Addr) error { m.hidden = append(m.hidden, a); return nil }
func (m *machine) Echoes(string, bool, func(netip.Addr, uint16)) (Echoes, error) {
	return nil, errors.New("no sockets here")
}
func (m *machine) Forget(n uint8) error { m.forgot = append(m.forgot, n); return nil }

// document is a firewall whose console is open to one network.
func document(t *testing.T, console string) *model.Document {
	t.Helper()
	d := model.NewDocument()
	d.Objects = append(d.Objects,
		model.Object{ID: "admins", Kind: "network", Name: "Admins", Data: &model.Network{IPv4: netip.MustParsePrefix(console)}},
		model.Object{ID: "group", Kind: "network_group", Name: "Group", Data: &model.NetworkGroup{Members: []model.ID{"admins"}}})
	d.Index()["console"].Data.(*model.Console).Networks = []model.ID{"group"}
	vpn := d.Index()["vpn"].Data.(*model.VPN)
	vpn.PoolIPv6 = netip.MustParsePrefix("fd00:9::/64") // random in a new document
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	return d
}

func withRule(d *model.Document) *model.Document {
	d = d.Clone()
	d.Objects = append(d.Objects, model.Object{ID: "r1", Kind: "rule", Data: &model.Rule{
		Sources: []model.ID{model.Any}, Services: []model.ID{"svc:http"}, Destinations: []model.ID{model.Any}, Action: "allow", Enabled: true}})
	return d
}

func card(id model.ID, device string) model.Object {
	return model.Object{ID: id, Kind: "interface", Name: string(id), Data: &model.Interface{Device: device, Enabled: true,
		IPv4: model.Addressing{Mode: model.ModeDHCP}}}
}

// The first configuration of a machine fails: it is again as it was.
func TestFirstFailure(t *testing.T) {
	for _, step := range []string{"network", "load", "verify"} {
		m := &machine{}
		a := start(t, m, t.TempDir())
		m.fail = step
		d := document(t, "192.0.2.0/24")
		d.Objects = append(d.Objects, card("lan", "eth0"))
		if st, err := a.Apply(1, d); err == nil || st.Revision != 0 || m.loaded != render.None || len(m.files) != 0 {
			t.Errorf("%s: %+v, %v, %d files", step, st, err, len(m.files))
		}
	}
}

// The first configuration may wait too: without a confirmation, or when the agent stops, the machine is again as it was.
func TestFirstHeld(t *testing.T) {
	m, dir := &machine{}, t.TempDir()
	a := start(t, m, dir)
	d := document(t, "192.0.2.0/24")
	d.Objects = append(d.Objects, card("lan", "eth0"))
	held := func() {
		t.Helper()
		if st, err := a.ApplyHeld(1, d); err != nil || !st.Waiting || len(m.files) != 1 {
			t.Fatalf("%+v, %v", st, err)
		}
	}
	clean := func(what string) {
		t.Helper()
		if st := a.Status(); st.Revision != 0 || m.loaded != render.None || len(m.files) != 0 {
			t.Errorf("%s: %+v, files %v", what, st, m.files)
		}
	}
	held()
	if _, err := a.Undo(1); err != nil {
		t.Fatal(err)
	}
	clean("undone")
	held()
	a = start(t, m, dir)
	clean("restarted")
	held()
	if _, err := a.Confirm(1); err != nil {
		t.Fatal(err)
	}
	if again := start(t, m, dir); again.good.Files["10-brickgate-eth0.network"] == "" {
		t.Error("the boot has no files of the network")
	}
}

// An address that DHCP gives later reaches the rules, without a new revision.
func TestRefresh(t *testing.T) {
	m := &machine{}
	a := start(t, m, t.TempDir())
	d := withRule(document(t, "192.0.2.0/24"))
	d.Objects = append(d.Objects, card("wan", "eth0"))
	d.Index()["r1"].Data.(*model.Rule).Destinations = []model.ID{"wan:network"}
	if _, err := a.Apply(1, d); err != nil {
		t.Fatal(err)
	}
	m.addresses = map[string][]netip.Prefix{"eth0": {netip.MustParsePrefix("198.51.100.7/24")}}
	m.fail = "load"
	if err := a.Refresh(); err == nil {
		t.Error("a failure is told")
	}
	if err := a.Refresh(); err != nil || !strings.Contains(m.loaded, "198.51.100.0-198.51.100.255") || a.Status().Revision != 1 {
		t.Errorf("tried again: %v\n%s", err, m.loaded)
	}
	m.fail = "load"
	if err := a.Refresh(); err != nil {
		t.Error("nothing changed, and it loaded again")
	}
}

func TestPeriods(t *testing.T) {
	m := &machine{}
	a := start(t, m, t.TempDir())
	now := time.Date(2026, 12, 28, 15, 0, 0, 0, time.UTC)
	a.now = func() time.Time { return now }
	d := withRule(document(t, "192.0.2.0/24"))
	d.Objects = append(d.Objects, model.Object{ID: "work", Kind: "time_period", Name: "Work", Data: &model.TimePeriod{Type: model.PeriodRecurring, Weekdays: model.Weekdays, From: "08:00", To: "18:00"}})
	d.Index()["r1"].Data.(*model.Rule).Period = "work"
	d.Index()["system"].Data.(*model.System).TimeZone = "America/Sao_Paulo"
	at := func(day, hour int) string {
		return fmt.Sprint(time.Date(2026, 12, day, hour, 0, 0, 0, time.UTC).Unix(), "-", time.Date(2026, 12, day, hour+10, 0, 0, 0, time.UTC).Unix())
	}
	if _, err := a.Apply(1, d); err != nil || !strings.Contains(m.loaded, "meta time { "+at(27, 11)) {
		t.Fatalf("%v\n%s", err, m.loaded)
	}
	m.loaded = strings.ReplaceAll(m.loaded, "meta time", "same") // a ruleset that is loaded again has it back
	now = now.Add(11*time.Hour + 59*time.Minute)                 // of the same day in the zone, though not in UTC
	if err := a.Refresh(); err != nil || strings.Contains(m.loaded, "meta time") {
		t.Errorf("loaded again on the same day: %v", err)
	}
	now = now.Add(time.Minute)
	if err := a.Refresh(); err != nil || !strings.Contains(m.loaded, "meta time { "+at(28, 11)) || a.Status().Revision != 1 {
		t.Errorf("the next day: %v\n%s", err, m.loaded)
	}
	d = d.Clone()
	d.Index()["system"].Data.(*model.System).TimeZone = "Europe/Berlin"
	if _, err := a.Apply(2, d); err != nil || !strings.Contains(m.loaded, "meta time { "+at(28, 7)) {
		t.Errorf("another zone: %v\n%s", err, m.loaded)
	}
	d = d.Clone()
	d.Index()["system"].Data.(*model.System).TimeZone = "Mars/Base"
	var is model.Issues
	if _, err := a.Apply(3, d); !errors.As(err, &is) || is[0].Field != "time_zone" {
		t.Errorf("a zone that does not exist: %v", err)
	}
	m.idle = []string{"unbound"}
	if a.askServices(); len(a.Traffic().Idle) != 1 {
		t.Error("nobody says that the resolver does not run")
	}
	if a.askClock(); !a.Traffic().Adrift {
		t.Error("the clock is not kept right")
	}
	m.synchronised = true
	if a.askClock(); a.Traffic().Adrift {
		t.Error("the clock is right")
	}
}

func start(t *testing.T, m *machine, dir string) *Agent {
	t.Helper()
	a, err := New(m, dir, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestFailures(t *testing.T) {
	for _, step := range []string{"addresses", "counter", "check", "files", "settings", "network", "load", "verify", "save"} {
		m := &machine{}
		a := start(t, m, t.TempDir())
		base := withRule(document(t, "192.0.2.0/24"))
		base.Objects = append(base.Objects, card("wan", "eth1"))
		if _, err := a.Apply(1, base); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(m.loaded, "dport 80 ") || len(m.files) != 1 {
			t.Fatal("this test looks for a rule and a file that are not there")
		}
		before, files, stored := m.loaded, m.files, a.file()
		disk, _ := os.ReadFile(stored)
		m.fail = step
		if step == "save" {
			a.dir = filepath.Join(a.dir, "gone")
		}
		next := base.Clone()
		next.Index()["r1"].Data.(*model.Rule).Action = "drop"
		if step != "save" { // that a risky change does only when it is confirmed
			next.Objects = append(next.Objects, card("lan", "eth0"))
		}
		st, err := a.Apply(2, next)
		if err == nil || st.Revision != 1 || st.Waiting {
			t.Errorf("%s: %+v, %v", step, st, err)
		}
		if after, _ := os.ReadFile(stored); m.loaded != before || !maps.Equal(m.files, files) || string(after) != string(disk) || m.open {
			t.Errorf("%s: the state is not the one from before", step)
		}
	}
}

func TestShell(t *testing.T) {
	m := &machine{}
	a := start(t, m, t.TempDir())
	base := document(t, "192.0.2.0/24")
	if _, err := a.Apply(1, base); err != nil {
		t.Fatal(err)
	}
	next := base.Clone()
	*next.Index()["shell"].Data.(*model.Shell) = model.Shell{Port: 22, Root: "no", Keys: true}
	if st, err := a.Apply(2, next); err != nil || !st.Waiting || !strings.Contains(m.settings.SSH, "PasswordAuthentication no") {
		t.Errorf("another way to sign in waits for a confirmation: %+v %v", st, err)
	}
	if _, err := a.Undo(2); err != nil || m.settings.SSH != "" {
		t.Errorf("undone, the SSH server has what it had: %v %q", err, m.settings.SSH)
	}
	for _, x := range [][2]string{{"ana", "short"}, {"ana", "two lines\nroot:owned by me"}, {"daemon", "long enough 1"}} {
		if err := a.setShellPassword(x[0], x[1]); err == nil || m.password != "" {
			t.Errorf("%q was accepted", x)
		}
	}
	if err := a.setShellPassword("ana", "long enough 1"); err != nil || m.password != "ana long enough 1" {
		t.Error(err)
	}
	got := shellUsers("root:x:0:0:root:/root:/bin/bash\ndaemon:x:1:1::/:/usr/sbin/nologin\nbackup:x:34:34::/:/bin/sh\nana:x:1000:1000::/home/ana:/bin/bash\nnobody:x:65534:65534::/:/bin/sh\nloginuser:x:1001:1001::/home/loginuser:/bin/bash\n",
		"root:*:1::::::\nana:$y$abc:1::::::\nloginuser:!:1::::::\n")
	if want := []ShellUser{{"loginuser", false}, {"root", false}, {"ana", true}}; !slices.Equal(got, want) {
		t.Errorf("shell users: %v", got)
	}
}

func TestConfirmation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m, dir := &machine{}, t.TempDir()
		a := start(t, m, dir)
		apply := func(revision uint64, d *model.Document, waiting bool) {
			t.Helper()
			if st, err := a.Apply(revision, d); err != nil || st.Revision != revision || st.Waiting != waiting {
				t.Fatalf("revision %d: %+v, %v", revision, st, err)
			}
		}
		revision := func(want uint64) {
			t.Helper()
			if st := a.Status(); st.Revision != want || st.Waiting {
				t.Fatalf("in use: %+v, want %d", st, want)
			}
		}
		base := document(t, "192.0.2.0/24")
		apply(1, base, false) // there is nothing to return to
		apply(2, withRule(base), false)
		good := m.loaded

		// a network inside a group that the console uses
		other := document(t, "198.51.100.0/24")
		apply(3, other, true)
		if _, err := a.Apply(4, base); !errors.Is(err, ErrWaiting) {
			t.Errorf("a second change: %v", err)
		}
		if _, err := a.Confirm(2); !errors.Is(err, ErrNotWaiting) {
			t.Errorf("confirmation of another revision: %v", err)
		}
		time.Sleep(59 * time.Second)
		if st := a.Status(); !st.Waiting || st.Remaining != 1 {
			t.Errorf("%+v", st)
		}
		time.Sleep(2 * time.Second)
		synctest.Wait()
		revision(2)
		if m.loaded != good || len(m.forgot) != 1 {
			t.Errorf("after the time: forgot %v", m.forgot)
		}

		// a restore waits even if it changes nothing here, and longer
		if st, err := a.ApplyHeld(3, base); err != nil || !st.Waiting || st.Remaining != 180 {
			t.Errorf("%+v, %v", st, err)
		}
		if _, err := a.Undo(3); err != nil {
			t.Error(err)
		}
		if _, err := a.Confirm(3); !errors.Is(err, ErrNotWaiting) {
			t.Errorf("a late confirmation: %v", err)
		}

		apply(5, other, true)
		if _, err := a.Undo(5); err != nil {
			t.Fatal(err)
		}
		revision(2)

		// the agent stops while a change waits
		apply(6, other, true)
		undone, _ := m.Loaded()
		a.timer.Stop()
		m.forgot = nil
		a = start(t, m, dir)
		revision(2)
		if m.loaded != good || !slices.Equal(m.forgot, []uint8{undone}) {
			t.Errorf("after a restart: forgot %v, want %d", m.forgot, undone)
		}

		apply(7, other, true)
		if _, err := a.Confirm(7); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Minute)
		revision(7)
		a = start(t, m, dir)
		revision(7)
	})
}

// The administrator may be connected through the VPN: what can close its port waits, and nothing else does.
func TestVPNEntrance(t *testing.T) {
	a := start(t, &machine{}, t.TempDir())
	base := document(t, "192.0.2.0/24")
	vpn := base.Index()["vpn"].Data.(*model.VPN)
	vpn.Enabled, vpn.PublicHost, vpn.Protocol, vpn.Port = true, "vpn.example", "udp", 1194
	base.Objects = append(base.Objects, card("wan", "eth0"),
		model.Object{ID: "inside", Kind: "host", Name: "Inside", Data: &model.Host{IPv4: netip.MustParseAddr("10.0.0.9")}},
		model.Object{ID: "u1194", Kind: "service", Name: "u1194", Data: &model.Service{Protocol: "udp", Destination: model.Ports{From: 1000, To: 2000}}},
		model.Object{ID: "t1194", Kind: "service", Name: "t1194", Data: &model.Service{Protocol: "tcp", Destination: model.Ports{From: 1194, To: 1194}}},
		model.Object{ID: "blocked", Kind: "network_group", Name: "Blocked", Data: &model.NetworkGroup{Members: []model.ID{"inside"}}},
		model.Object{ID: "r0", Kind: "rule", Data: &model.Rule{Sources: []model.ID{"blocked"}, Services: []model.ID{model.AnyService}, Destinations: []model.ID{model.Any}, Action: "drop", Enabled: true}})
	m := a.sys.(*machine)
	m.addresses = map[string][]netip.Prefix{"eth0": {netip.MustParsePrefix("198.51.100.7/24")}}
	if _, err := a.Apply(1, base); err != nil {
		t.Fatal(err)
	}
	rule := func(action string, service, to model.ID) func(*model.Document) {
		return func(d *model.Document) {
			d.Objects = append(d.Objects, model.Object{ID: "r1", Kind: "rule", Data: &model.Rule{
				Sources: []model.ID{model.Any}, Services: []model.ID{service}, Destinations: []model.ID{to}, Action: action, Enabled: true}})
		}
	}
	nat := func(service model.ID) func(*model.Document) {
		return func(d *model.Document) {
			d.Objects = append(d.Objects, model.Object{ID: "n1", Kind: "nat", Data: &model.NAT{Type: "dnat", Source: model.Any,
				Service: service, Destination: "wan:address", NewDestination: "inside", Enabled: true}})
		}
	}
	// limits: the server on TCP, a rule for its port, and a translation from another port that leads to it
	limits := base.Clone()
	limits.Index()["vpn"].Data.(*model.VPN).Protocol = "tcp"
	entry := func(id model.ID, services []model.ID) model.Object {
		return model.Object{ID: id, Kind: "rule", Data: &model.Rule{Sources: []model.ID{model.Any}, Services: services, Destinations: []model.ID{"wan:address"}, Action: "allow", Limit: 100, Enabled: true}}
	}
	limits.Objects = append(limits.Objects, entry("open", []model.ID{"t1194"}), entry("other", []model.ID{"svc:https"}),
		model.Object{ID: "p8443", Kind: "service", Name: "p8443", Data: &model.Service{Protocol: "tcp", Destination: model.Ports{From: 8443, To: 8443}}},
		model.Object{ID: "to", Kind: "nat", Data: &model.NAT{Type: "dnat", Source: model.Any, Service: "p8443", Destination: "wan:address", NewDestination: "wan:address", NewService: "t1194", AutoRule: true, Limit: 100, Enabled: true}},
		model.Object{ID: "same", Kind: "nat", Data: &model.NAT{Type: "dnat", Source: "inside", Service: "t1194", Destination: "wan:address", NewDestination: "wan:address", AutoRule: true, Limit: 100, Enabled: true}})
	b := start(t, &machine{addresses: m.addresses}, t.TempDir())
	if _, err := b.Apply(1, limits); err != nil {
		t.Fatal(err)
	}
	limit := func(id model.ID, n uint16) func(*model.Document) {
		return func(d *model.Document) {
			switch x := d.Index()[id].Data.(type) {
			case *model.Rule:
				x.Limit = n
			case *model.NAT:
				x.Limit = n
			}
		}
	}
	for _, x := range []struct {
		what  string
		edit  func(*model.Document)
		waits bool
	}{
		{"a lower limit", limit("open", 1), true},
		{"no limit any more", limit("open", 0), true},
		{"a limit of another port", limit("other", 1), false},
		{"a lower limit of a translation of the port", limit("same", 1), true},
		{"a lower limit of a translation that leads to the port", limit("to", 1), true},
		{"no limit of a translation that leads to the port", limit("to", 0), true},
		{"that translation off", func(d *model.Document) { d.Index()["to"].Data.(*model.NAT).Enabled = false }, true},
	} {
		d := limits.Clone()
		x.edit(d)
		st, err := b.Apply(2, d)
		if err != nil || st.Waiting != x.waits {
			t.Errorf("%s: %+v, %v", x.what, st, err)
		}
		if st.Waiting {
			_, err = b.Undo(2)
		} else {
			_, err = b.Apply(1, limits)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	// and one that gets its first limit
	if err := func() error {
		_, err := b.Apply(2, func() *model.Document { d := limits.Clone(); limit("open", 0)(d); return d }())
		if err == nil {
			_, err = b.Confirm(2)
		}
		return err
	}(); err != nil {
		t.Fatal(err)
	}
	if st, err := b.Apply(3, limits); err != nil || !st.Waiting {
		t.Errorf("a first limit: %+v, %v", st, err)
	}

	for _, x := range []struct {
		what  string
		edit  func(*model.Document)
		waits bool
	}{
		{"drop everything", rule("drop", model.AnyService, model.Any), true},
		{"reject its port", rule("reject", "u1194", "wan:address"), true},
		{"drop the port of the other protocol", rule("drop", "t1194", model.Any), false},
		{"drop what goes to a host inside", rule("drop", model.AnyService, "inside"), false},
		{"allow", rule("allow", model.AnyService, model.Any), false},
		{"its port translated away", nat("u1194"), true},
		{"another port translated", nat("t1194"), false},
		{"a group of a rule that drops", func(d *model.Document) {
			d.Index()["blocked"].Data.(*model.NetworkGroup).Members = []model.ID{model.Any}
		}, true},
	} {
		d := base.Clone()
		x.edit(d)
		st, err := a.Apply(2, d)
		if err != nil || st.Waiting != x.waits {
			t.Errorf("%s: %+v, %v", x.what, st, err)
		}
		if st.Waiting {
			_, err = a.Undo(2)
		} else {
			_, err = a.Apply(1, base)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestCounter(t *testing.T) {
	m := &machine{inUse: []uint8{2, 3}}
	a := start(t, m, t.TempDir())
	base := document(t, "192.0.2.0/24")
	for i, want := range []uint8{1, 4} {
		if _, err := a.Apply(uint64(i+1), base); err != nil {
			t.Fatal(err)
		}
		if n, _ := m.Loaded(); n != want {
			t.Errorf("counter %d, want %d", n, want)
		}
	}
	for n := range 255 {
		m.inUse = append(m.inUse, uint8(n+1))
	}
	if st, err := a.Apply(3, base); err == nil || st.Revision != 2 {
		t.Errorf("without a free counter: %+v, %v", st, err)
	}
}

func TestSocket(t *testing.T) {
	serve := func(users ...uint32) string {
		a := start(t, &machine{}, t.TempDir())
		socket := filepath.Join(t.TempDir(), "s")
		ctx, stop := context.WithCancel(t.Context())
		done := make(chan error)
		go func() { done <- a.Serve(ctx, socket, os.Getgid(), users...) }()
		t.Cleanup(func() {
			stop()
			if err := <-done; err != nil {
				t.Error(err)
			}
		})
		for range 100 {
			if st, err := os.Stat(socket); err == nil && st.Mode().Perm() == 0o660 {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		return socket
	}
	me := uint32(os.Getuid())
	socket := serve(me)
	c := NewClient(socket)
	base := document(t, "192.0.2.0/24")
	if st, err := c.Apply(1, base); err != nil || st.Revision != 1 {
		t.Fatalf("%+v, %v", st, err)
	}
	if st, err := c.Apply(2, document(t, "198.51.100.0/24")); err != nil || !st.Waiting || st.Remaining < 50 {
		t.Fatalf("%+v, %v", st, err)
	}
	if _, err := c.Apply(3, base); !errors.Is(err, ErrWaiting) {
		t.Error(err)
	}
	if st, err := c.Undo(2); err != nil || st.Revision != 1 {
		t.Errorf("%+v, %v", st, err)
	}
	if _, err := c.Confirm(2); !errors.Is(err, ErrNotWaiting) {
		t.Error(err)
	}

	// the agent judges by itself what reaches it
	bad := document(t, "192.0.2.0/24")
	bad.Index()["console"].Data.(*model.Console).Networks = nil
	var issues model.Issues
	if _, err := c.Apply(4, bad); !errors.As(err, &issues) || issues[0].Field != "networks" {
		t.Errorf("an invalid configuration: %v", err)
	}
	raw := http.Client{Transport: &http.Transport{DialContext: func(context.Context, string, string) (net.Conn, error) { return net.Dial("unix", socket) }}}
	for path, want := range map[string]int{"/run": 404, "/apply": 400} {
		r, err := raw.Post("http://agent"+path, "application/json", strings.NewReader(`{"command":"id"}`))
		if err != nil {
			t.Fatal(err)
		}
		if r.StatusCode != want || !json.Valid([]byte(read(t, r))) {
			t.Errorf("%s: %d", path, r.StatusCode)
		}
	}

	if _, err := NewClient(serve(me + 1)).Status(); !errors.Is(err, ErrLost) {
		t.Errorf("another user: %v", err)
	}
	if _, err := NewClient(filepath.Join(t.TempDir(), "none")).Status(); !errors.Is(err, ErrAbsent) {
		t.Errorf("no agent: %v", err)
	}
}

func read(t *testing.T, r *http.Response) string {
	t.Helper()
	defer r.Body.Close()
	b := make([]byte, 4096)
	n, _ := r.Body.Read(b)
	return string(b[:n])
}

// A damaged file of the last configuration opens nothing and does not stop the agent: the server sends it again.
func TestDamaged(t *testing.T) {
	for _, damaged := range []string{"", "{\"revision\": 1, \"docu", "{}"} {
		dir, m := t.TempDir(), &machine{}
		a := start(t, m, dir)
		if _, err := a.Apply(1, document(t, "192.0.2.0/24")); err != nil {
			t.Fatal(err)
		}
		before := m.loaded
		if err := os.WriteFile(filepath.Join(dir, "last-good.json"), []byte(damaged), 0o600); err != nil {
			t.Fatal(err)
		}
		a = start(t, m, dir)
		if m.loaded != before || a.Status().Revision != 0 {
			t.Errorf("%q: the ruleset changed, or %+v", damaged, a.Status())
		}
		if st, err := a.Apply(1, document(t, "192.0.2.0/24")); err != nil || st.Waiting || st.Revision != 1 {
			t.Errorf("%q: %+v %v", damaged, st, err)
		}
	}
}
