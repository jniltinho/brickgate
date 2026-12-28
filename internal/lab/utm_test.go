//go:build lab

package lab

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"brickgate/internal/model"
	"brickgate/internal/utmimport"
)

// beside are the hosts around the firewall. Inside is also the default gateway of the UTM, with the office behind it;
// outside is also the router of the branch.
var beside = map[string]struct {
	machine, mac, gateway string // always the same MAC, because the UTM remembers it from one run to the next
	addresses             []string
}{
	"inside":  {"lan", "02:00:00:00:be:01", "10.0.2.15", []string{"10.0.2.2/24", "10.0.2.50/24", "198.51.100.80/32", "198.51.100.7/32"}},
	"outside": {"server", "02:00:00:00:be:02", "203.0.113.1", []string{"203.0.113.2/24", "203.0.113.50/24", "192.0.2.2/32"}},
}

// explained says why an answer differs, or nothing when no reason is known.
func explained(from string, x try, utm, here string) string {
	itself := x.address == "10.0.2.15" || x.address == "203.0.113.1" || x.address == "203.0.113.10"
	switch {
	case !itself || x.protocol != "tcp" || utm != "open" || here != "silent": // only what the UTM opens of itself, and is closed here
	case x.port == 4444:
		return "who reaches the console is not imported"
	case x.port == 53 && from == "inside":
		return "who asks the DNS of the firewall is not imported, and a rule to Any does not open the firewall itself"
	}
	return ""
}

// TestSideBySide sends the same connections through a UTM 9 and through the package with the backup of that UTM: every
// difference has to be explained. Nothing of the UTM is changed; its first card leaves the NAT of VirtualBox meanwhile.
func TestSideBySide(t *testing.T) {
	name := os.Getenv("UTM_BACKUP")
	if name == "" {
		t.Skip("UTM_BACKUP is not set: it needs a UTM 9 and its backup")
	}
	file, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	box := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("VBoxManage", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		return string(out)
	}
	restart := func(network string) { // of the card by which the lab is reached: the one of always is a network of the UTM
		t.Helper()
		box("controlvm", "brickgate-gate", "acpipowerbutton")
		for i := 0; !strings.Contains(box("showvminfo", "brickgate-gate", "--machinereadable"), `VMState="poweroff"`); i++ {
			if i == 60 {
				t.Fatal("gate does not go off")
			}
			time.Sleep(time.Second)
		}
		time.Sleep(2 * time.Second)
		box("modifyvm", "brickgate-gate", "--natnet1", network)
		box("startvm", "brickgate-gate", "--type", "headless")
	}
	l := newLab(t, 4446, "gate", "lan", "server")
	t.Cleanup(func() {
		for _, h := range beside {
			_, _ = l.try(h.machine, "systemctl stop lab-beside; ip netns del beside; sysctl -qw net.ipv4.conf.eth1.arp_ignore=0; ip link set eth1 promisc off")
		}
		box("controlvm", "utm-reference", "nic1", "nat")
		box("controlvm", "brickgate-lan", "nic2", "intnet", "brickgate-lab-lan")
		box("controlvm", "brickgate-server", "nic2", "intnet", "brickgate-lab-server")
		_, _ = l.try("gate", "dpkg --purge brickgate") // it lets in only from the network that goes away
		restart("default")
		box("controlvm", "brickgate-gate", "nic2", "intnet", "brickgate-lab-lan")
		box("controlvm", "brickgate-gate", "nic3", "intnet", "brickgate-lab-wan")
		for i := 0; i < 60; i++ { // the next test begins at once
			if _, err := l.try("gate", "true"); err == nil {
				break
			}
			time.Sleep(time.Second)
		}
	})
	awake := func() {
		l.Helper()
		l.until("gate is up", 2*time.Minute, func() bool { _, err := l.try("gate", "true"); return err == nil })
	}
	awake()
	l.purge("gate")
	restart("10.0.99.0/24")
	awake()
	box("controlvm", "brickgate-gate", "nic2", "intnet", "brickgate-beside-in")
	box("controlvm", "brickgate-gate", "nic3", "intnet", "brickgate-beside-out")

	b, err := utmimport.Read(file)
	if err != nil {
		t.Fatal(err)
	}
	d := model.NewDocument()
	static := func(address, gateway string) (a model.Addressing) {
		a.Mode, a.Address = model.ModeStatic, netip.MustParsePrefix(address)
		if gateway != "" {
			a.Gateway = netip.MustParseAddr(gateway)
		}
		return
	}
	// a backup without the unique site data has no addresses: the interfaces are made first, as docs/import-from-utm.md says
	d.Objects = append(d.Objects,
		model.Object{ID: "lan", Kind: "interface", Name: "Internal", Data: &model.Interface{Device: "lan0", Enabled: true, IPv4: static("10.0.2.15/24", "10.0.2.2")}},
		model.Object{ID: "wan", Kind: "interface", Name: "External", Data: &model.Interface{Device: "wan0", Enabled: true, IPv4: static("203.0.113.1/24", ""),
			Additional: []model.ExtraAddress{{ID: "web", Name: "Web", Address: netip.MustParsePrefix("203.0.113.10/24")}}}},
		model.Object{ID: "nat", Kind: "interface", Name: "Outside of the lab", Data: &model.Interface{Device: "eth0", Enabled: true, IPv4: model.Addressing{Mode: model.ModeDHCP}}},
		model.Object{ID: "here", Kind: "network", Name: "This computer", Data: &model.Network{IPv4: netip.MustParsePrefix("10.0.99.0/24")}})
	d.Index()["console"].Data.(*model.Console).Networks = []model.ID{"here"}
	d.Index()["shell"].Data.(*model.Shell).Networks = []model.ID{"here"}
	o := utmimport.Options{Links: map[string]model.ID{}, Choices: map[string]utmimport.Choice{}}
	plan := utmimport.Translate(b, d, o)
	for _, x := range plan.Interfaces {
		if id := map[string]model.ID{"Internal": "lan", "External": "wan"}[x.Name]; id != "" {
			o.Links[x.Ref] = id
		}
	}
	for plan = utmimport.Translate(b, d, o); len(o.Choices) < len(plan.Conflicts); plan = utmimport.Translate(b, d, o) {
		for _, c := range plan.Conflicts {
			o.Choices[c.Ref] = c.Suggest
		}
	}
	if plan.Issues != nil || !plan.Ready() {
		t.Fatalf("the plan: %v %+v", plan.Issues, plan.Conflicts)
	}
	for _, x := range plan.Items {
		if strings.HasPrefix(x.Kind, "packetfilter") || strings.HasPrefix(x.Kind, "interface/") {
			t.Logf("%s %q: %s, on: %v %v", x.Kind, x.Name, x.State, x.Enabled, x.Notes)
		}
	}
	d = plan.Document()
	named := map[string]model.ID{}
	for _, x := range d.Objects {
		named[x.Name] = x.ID
	}
	d.Objects = append(d.Objects, model.Object{ID: "branch-route", Kind: "route", Data: &model.Route{Type: "gateway", Network: named["Branch net"], Gateway: named["Branch router"], Enabled: true}})
	l.install("gate", d)

	list := append([]int{21, 69, 123, 1024, 3128, 33434, 60000}, ports...)
	for name, h := range beside {
		var numbers []string
		for _, p := range list {
			numbers = append(numbers, fmt.Sprint(p))
		}
		script := "cat >/tmp/probe.py <<'EOF'\n" + probe + "EOF\n" + `systemctl stop lab-beside 2>/dev/null; systemctl reset-failed lab-beside 2>/dev/null; ip netns del beside 2>/dev/null; set -e
sysctl -qw net.ipv4.conf.eth1.arp_ignore=1 # the machine has an address of the UTM on its other card
ip netns add beside; ip link set eth1 up promisc on; ip link add link eth1 name side address ` + h.mac + ` type macvlan mode bridge; ip link set side netns beside
in="ip netns exec beside"
$in ip link set lo up; $in ip link set side up; $in sysctl -qw net.ipv4.icmp_ratelimit=0
`
		for _, a := range h.addresses {
			card := "side"
			if strings.HasSuffix(a, "/32") {
				card = "lo"
			}
			script += "$in ip addr add " + a + " dev " + card + "\n"
		}
		l.run(h.machine, script+"$in ip route add default via "+h.gateway+"\nsystemd-run -q --unit lab-beside -p LimitNOFILE=65536 $in python3 /tmp/probe.py serve "+name+" "+strings.Join(numbers, ","))
	}

	type key struct {
		from string
		try
	}
	ask := func(in, out string) map[key]string {
		t.Helper()
		box("controlvm", "brickgate-lan", "nic2", "intnet", in)
		box("controlvm", "brickgate-server", "nic2", "intnet", out)
		for _, h := range beside {
			// after much traffic the card of VirtualBox stays deaf in another network, until it is reset
			l.run(h.machine, "sleep 5; ip link set eth1 down; ip link set eth1 up; ip netns exec beside ip link set side up; ip netns exec beside ip route replace default via "+h.gateway+"; ip netns exec beside ip neigh flush all")
			for _, a := range h.addresses {
				a, _, _ = strings.Cut(a, "/")
				l.until(a+" and the firewall of "+in+" find each other", time.Minute, func() bool {
					_, err := l.try(h.machine, "ip netns exec beside ping -c 1 -W 1 -I "+a+" "+h.gateway)
					return err == nil
				})
			}
		}
		got := map[key]string{}
		for from, targets := range map[string][]string{
			"inside":  {"203.0.113.2", "192.0.2.2", "203.0.113.1", "203.0.113.10", "10.0.2.15"},
			"outside": {"10.0.2.50", "198.51.100.80", "203.0.113.1", "203.0.113.10", "10.0.2.15"},
		} {
			h := beside[from]
			var tries []try
			pings := ""
			for _, source := range h.addresses[1:] {
				source, _, _ = strings.Cut(source, "/")
				for _, to := range targets {
					for _, p := range list {
						tries = append(tries, try{source, to, p, "tcp"}, try{source, to, p, "udp"})
					}
					pings += fmt.Sprintf("(ip netns exec beside ping -c 2 -W 1 -I %s %s >/dev/null 2>&1 && echo %[1]s %[2]s answers || echo %[1]s %[2]s silent) &\n", source, to)
				}
			}
			b, _ := json.Marshal(tries)
			var answers []string
			if out := l.run(h.machine, "ip netns exec beside python3 /tmp/probe.py ask <<'EOF'\n"+string(b)+"\nEOF"); json.Unmarshal([]byte(out), &answers) != nil || len(answers) != len(tries) {
				t.Fatal(out)
			}
			for i, a := range answers {
				got[key{from, tries[i]}] = a
			}
			for _, row := range strings.Split(l.run(h.machine, pings+"wait"), "\n") {
				f := strings.Fields(row)
				got[key{from, try{f[0], f[1], 0, "ping"}}] = f[2]
			}
		}
		return got
	}

	box("controlvm", "utm-reference", "nic1", "intnet", "brickgate-utm-in")
	utm := ask("brickgate-utm-in", "utm-reference")
	here := ask("brickgate-beside-in", "brickgate-beside-out")
	reached, same := 0, 0
	for k, a := range utm {
		if a != "silent" && a != "refused" {
			reached++
			t.Logf("through the UTM, %s: %+v: %s", k.from, k.try, a)
		}
		if a == here[k] {
			same++
		} else if why := explained(k.from, k.try, a, here[k]); why != "" {
			t.Logf("%s: %+v: %q in the UTM, %q here: %s", k.from, k.try, a, here[k], why)
		} else {
			t.Errorf("%s: %+v: %q in the UTM, %q here", k.from, k.try, a, here[k])
		}
	}
	t.Logf("%d questions, %d of them got through the UTM; %d with the same answer", len(utm), reached, same)
	if reached == 0 {
		t.Error("nothing got through: the test proves nothing")
	}
}
