//go:build integration

package render

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"brickgate/internal/ips"
	"brickgate/internal/model"
	"brickgate/internal/netlab"
)

// The table alone, with "drop" in the place of the engine: what does not arrive would have been inspected.
func TestLabInspection(t *testing.T) {
	l := newLab(t)
	x := l.settings("ips").(*model.IPS)
	x.Enabled, x.Failure, x.Networks = true, model.IPSStop, []model.ID{"lan:network"}
	l.rule("allow", model.Any, model.AnyService, model.Any)
	l.nat(model.NAT{Type: "dnat", Source: model.Any, Service: "p81", Destination: "wan:address:web4", NewDestination: "lanhost", NewService: "p80", AutoRule: true})
	l.add("", "masquerading", &model.Masquerading{Network: "lan:network", Interface: "wan", IPv4: true, Enabled: true})
	l.load()
	inspect := func(q Queues) {
		t.Helper()
		if err := l.doc.Validate(); err != nil {
			t.Fatal(err)
		}
		text := Inspection(l.doc, Facts{}, q)
		if out, failed := netlab.Run(netlab.FW, text, "nft", "-f", "-"); failed {
			t.Fatalf("%s\n%s", out, text)
		}
	}
	seen4, seen6 := "wan "+fwWAN4, "wan "+netlab.LAN6 // masqueraded, and not
	each := func(what string, out80, out81, in80, forwarded string) {
		t.Helper()
		pick := func(want, text string) string {
			if want == "" {
				return ""
			}
			return text
		}
		l.see(what, netlab.LAN, netlab.WAN4, "80", pick(out80, seen4))
		l.see(what, netlab.LAN, netlab.WAN6, "80", pick(out80, seen6))
		l.see(what, netlab.LAN, netlab.WAN4, "81", pick(out81, seen4))
		l.see(what, netlab.LAN, netlab.WAN6, "81", pick(out81, seen6))
		l.see(what, netlab.WAN, netlab.LAN4, "80", pick(in80, "lan "+netlab.WAN4))
		l.see(what, netlab.WAN, netlab.LAN6, "80", pick(in80, "lan "+netlab.WAN6))
		l.see(what, netlab.WAN, web4, "81", pick(forwarded, "lan "+netlab.WAN4))
		l.see(what, netlab.LAN, fwLAN4, "4444", "fw "+netlab.LAN4) // the console is not forwarded
	}
	pings := func(what string, want bool) {
		t.Helper()
		for _, a := range []string{netlab.WAN4, netlab.WAN6} {
			if netlab.Pings(netlab.LAN, a) != want {
				t.Errorf("%s: ping to %s, want %v", what, a, want)
			}
		}
	}
	const yes = "yes"
	inspect(Queues{})
	each("everything", "", "", "", "")
	pings("everything", false)

	e := &model.IPSException{Sources: []model.ID{"lanhost"}, Services: []model.ID{"p80"}, Destinations: []model.ID{"wanhost"}, Enabled: true}
	l.doc.Objects = append(l.doc.Objects, model.Object{ID: "e1", Kind: "ips_exception", Data: e})
	inspect(Queues{})
	each("exception from inside", yes, "", "", "")
	pings("exception from inside", false)

	e.Sources, e.Destinations = []model.ID{model.Internet}, []model.ID{"lanhost"} // bound to the interface outside
	inspect(Queues{})
	each("exception behind the port forwarding", "", "", yes, yes)

	e.Sources, e.Destinations = []model.ID{"wanhost"}, []model.ID{"lanhost"}
	e.Services = []model.ID{"p81"} // the port outside is not the one of the server
	inspect(Queues{})
	each("port of the outside", "", "", "", "")

	e.Sources, e.Services, e.Destinations = []model.ID{model.Any}, []model.ID{"svc:ping"}, []model.ID{model.Any}
	inspect(Queues{})
	each("exception of ping", "", "", "", "")
	pings("exception of ping", true)

	l.add("many", "network_group", &model.NetworkGroup{})
	for _, a := range []string{"3", "5", "7", "9", "11", "13", "15", "17", "19", "2"} {
		id := model.ID("m" + a)
		l.host(id, "203.0.113."+a, "2001:db8:1::"+a)
		g := l.settings("many").(*model.NetworkGroup)
		g.Members = append(g.Members, id)
	}
	e.Services, e.Destinations = []model.ID{"p81", "svc:ping"}, []model.ID{"many"} // a named set
	inspect(Queues{})
	each("exception with many", "", yes, "", "")
	pings("exception with many", true)

	e.Enabled = false
	inspect(Queues{4, 4}) // nobody reads them
	each("no engine, stop", "", "", "", "")
	x.Failure = model.IPSPass
	inspect(Queues{4, 4})
	each("no engine, pass", yes, yes, yes, yes)
	x.Failure = model.IPSStop
	inspect(Queues{0, 1})
	each("one queue, stop", "", "", "", "")
	x.Failure = model.IPSPass
	inspect(Queues{})
	each("not ready, pass", yes, yes, yes, yes)
	if out, failed := netlab.Run(netlab.FW, "", "nft", "list", "table", "inet", IPSTable); !failed {
		t.Error("the table is still there:", out)
	}
}

// The real engine reads what we write. BRICKGATE_RULES is the path of another file of rules, as the community one.
func TestLabSnort(t *testing.T) {
	const snort = ips.Home + "/bin/snort"
	if _, err := os.Stat(snort); err != nil {
		if os.Getenv("BRICKGATE_SNORT") != "" {
			t.Fatal(err)
		}
		t.Skip("brickgate-snort is not installed")
	}
	d, f, x, used := protected(t)
	read := func(what string, used []ips.Used, want bool) string {
		t.Helper()
		dir := t.TempDir()
		config, rules := Snort(d, f, used, filepath.Join(dir, "ips.rules"))
		for name, text := range map[string]string{"snort.lua": config, "ips.rules": rules} {
			if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		b, err := exec.Command(snort, "-T", "--warn-all", "-c", filepath.Join(dir, "snort.lua"), "--daq-dir", ips.Home+"/lib/daq", "--daq", "nfq", "-Q", "-i", "0", "-z", "1").CombinedOutput()
		out := string(b)
		loaded := ""
		for line := range strings.Lines(out) {
			if name, n, ok := strings.Cut(strings.TrimSpace(line), ":"); ok && name == "text rules" {
				loaded = strings.TrimSpace(n)
			}
		}
		if ok := err == nil && loaded == strconv.Itoa(len(used)+1); ok != want {
			t.Errorf("%s: %s of %d rules\n%s", what, loaded, len(used), out)
		}
		return out
	}
	if out := read("our rules", used, true); strings.Contains(out, "WARNING") { // of others they are about speed
		t.Error(out)
	}
	bad := used[0]
	bad.Text = strings.Replace(bad.Text, `"BRICKGATE-TEST"`, `"|4"`, 1) // reads well as text
	read("a damaged rule", []ips.Used{bad}, false)
	if path := os.Getenv("BRICKGATE_RULES"); path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		rules, left := ips.Read(string(b))
		if len(left) != 0 {
			t.Error("left out:", left)
		}
		for i := range rules {
			rules[i].Balanced = true // every rule of the groups
		}
		x.Changed = nil
		used, waiting := ips.Choose(rules, x)
		t.Logf("%d rules, %d wait for another", len(used), waiting)
		read("the whole file", used, true)
	}
}
