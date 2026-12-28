package cmd

import (
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"brickgate/internal/config"
	"brickgate/internal/model"
	"brickgate/internal/render"
	"brickgate/internal/service"
	"brickgate/internal/store"
)

func TestAnswers(t *testing.T) {
	cards := []model.Object{{ID: "card-lo", Kind: "interface", Name: "External", Data: &model.Interface{Device: "lo", Enabled: true, IPv4: model.Addressing{Mode: model.ModeDHCP, DefaultRoute: true}}}}
	for want, in := range map[string]service.Answers{
		"allow:":         {},
		"ssh:":           {Allow: "192.0.2.0/24", SSH: "x"},
		"no card":        {Allow: "192.0.2.0/24", Internal: "none0", Address: "192.0.2.1/24"},
		"address:":       {Allow: "192.0.2.0/24", Internal: "lo", Address: "192.0.2.1"},
		"kept as it is":  {Allow: "192.0.2.0/24", Internal: "lo", Address: "192.0.2.1/24", KeepNetwork: true},
		"has no card \"": {Allow: "192.0.2.0/24", Internal: "../net/lo", Address: "192.0.2.1/24"},
	} {
		if _, err := in.Configuration(cards); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", want, err)
		}
	}

	// the internal card replaces what was found on it, and SSH stays closed without an answer
	in := answers{Answers: service.Answers{User: "admin", Allow: "192.0.2.0/24", SSH: "-", Internal: "lo", Address: "192.0.2.1/24"}}
	edit, err := in.Configuration(cards)
	if err != nil {
		t.Fatal(err)
	}
	d := model.NewDocument()
	if err := edit(d); err != nil {
		t.Fatal(err)
	}
	x := d.Index()["card-internal"].Data.(*model.Interface)
	if d.Index()["card-lo"] != nil || x.IPv4.Address != netip.MustParsePrefix("192.0.2.1/24") {
		t.Errorf("%+v", x)
	}
	if n := d.Index()["shell"].Data.(*model.Shell).Networks; len(n) != 0 {
		t.Error("SSH is open for", n)
	}
	if s := in.summary(d); !strings.Contains(s, "nobody") || !strings.Contains(s, "192.0.2.1/24") {
		t.Error(s)
	}
}

func TestAnswersOfTwoCards(t *testing.T) {
	cards, err := os.ReadDir(netDevices)
	if err != nil || len(cards) < 2 {
		t.Skip("needs two network devices")
	}
	// any two devices do: nothing is applied
	good := answers{Answers: service.Answers{User: "admin", Allow: "192.0.2.0/24", Internal: cards[0].Name(), Address: "192.0.2.1/24", External: cards[1].Name(), ExternalAddress: "dhcp", Rules: "web"}}
	with := func(edit func(*answers)) answers {
		x := good
		edit(&x)
		return x
	}
	for want, in := range map[string]answers{
		"cannot also be":     with(func(x *answers) { x.External = x.Internal }),
		"no card":            with(func(x *answers) { x.External = "none0" }),
		"overlaps":           with(func(x *answers) { x.ExternalAddress = "192.0.2.130/25" }),
		"external_address:":  with(func(x *answers) { x.ExternalAddress = "203.0.113.2" }),
		"another address of": with(func(x *answers) { x.ExternalAddress, x.Gateway = "203.0.113.2/24", "203.0.112.1" }),
		"\"203.0.113.2\"":    with(func(x *answers) { x.ExternalAddress, x.Gateway = "203.0.113.2/24", "203.0.113.2" }),
		"\"203.0.113.1\"":    with(func(x *answers) { x.Gateway = "203.0.113.1" }), // DHCP gives it
		"name_servers:":      with(func(x *answers) { x.NameServers = "192.0.2.5, x" }),
		"is not web":         with(func(x *answers) { x.Rules = "some" }),
		"they need":          with(func(x *answers) { x.External = "" }),
	} {
		if _, err := in.Configuration(nil); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", want, err)
		}
	}

	facts := render.Facts{Addresses: map[string][]netip.Prefix{good.External: {netip.MustParsePrefix("203.0.113.2/24"), netip.MustParsePrefix("2001:db8::2/64")}}}
	for rules, want := range map[string][]string{"web": {"rule", "masquerading"}, "all": {"rule", "masquerading"}, "none": {"masquerading"}, "": nil} {
		in := with(func(x *answers) { x.Rules = rules })
		edit, err := in.Configuration(nil)
		if err != nil {
			t.Fatal(err)
		}
		d := model.NewDocument()
		if err := errors.Join(edit(d), d.Validate()); err != nil {
			t.Fatalf("%s: %v", rules, err)
		}
		var got []string
		for _, o := range d.Objects {
			if o.Kind == "rule" || o.Kind == "masquerading" {
				got = append(got, string(o.Kind))
			}
		}
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("%s: %v", rules, got)
		}
		text := render.Ruleset(d, facts, false)
		// both families, only from inside to outside, and ports only for the choice of ports
		forward := text[strings.Index(text, "chain c_forward"):]
		forward = forward[:strings.Index(forward, "\n\t}")]
		if n := strings.Count(forward, "dport"); (n > 0) != (rules == "web") {
			t.Errorf("%s:\n%s", rules, forward)
		}
		if strings.Contains(text, "masquerade") != (rules != "") {
			t.Errorf("%s: translation\n%s", rules, text)
		}
		if s := in.summary(d); strings.Contains(s, "with the address of the firewall") != (rules != "") {
			t.Error(s)
		}
	}

	// a fixed address outside, and no question to a server when there is none
	in := with(func(x *answers) {
		x.ExternalAddress, x.Gateway, x.NameServers = "203.0.113.2/24", "203.0.113.1", "203.0.113.53, 2001:db8::53"
	})
	edit, err := in.Configuration([]model.Object{{ID: "card-x", Kind: "interface", Name: "External", Data: &model.Interface{Device: "other0"}}})
	if err != nil {
		t.Fatal(err)
	}
	d := model.NewDocument()
	if err := errors.Join(edit(d), d.Validate()); err != nil {
		t.Fatal(err)
	}
	x := d.Index()[service.ExternalID].Data.(*model.Interface)
	if x.IPv4.Gateway.String() != "203.0.113.1" || x.IPv6.Mode != model.ModeAuto || len(d.Index()["system"].Data.(*model.System).NameServers) != 2 {
		t.Errorf("%+v", x)
	}
	if o := d.Index()["card-x"]; o.Name != "other0" {
		t.Error("two interfaces of one name:", o.Name)
	}
}

func TestLease(t *testing.T) {
	got := leaseDNS("# This is private data. Do not parse.\nADDRESS=203.0.113.9\nDNS=203.0.113.53 203.0.113.54\nDOMAINNAME=example.com\n")
	if len(got) != 2 || got[1].String() != "203.0.113.54" || leaseDNS("ADDRESS=203.0.113.9\n") != nil {
		t.Error(got)
	}
}

func TestCards(t *testing.T) {
	dir := t.TempDir()
	add := func(name string, files map[string]string, hardware bool) {
		if hardware {
			files["device/x"] = ""
		}
		for f, text := range files {
			p := filepath.Join(dir, name, f)
			if err := errors.Join(os.MkdirAll(filepath.Dir(p), 0o700), os.WriteFile(p, []byte(text+"\n"), 0o600)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if got, err := cardNames(dir); err != nil || len(got) != 0 {
		t.Error("none:", got, err)
	}
	add("lo", map[string]string{"type": "772"}, false)
	add("br0", map[string]string{"type": "1"}, false)
	add("wlan0", map[string]string{"type": "1", "wireless/x": ""}, true)
	add("eth10", map[string]string{"type": "1", "address": "02:00:00:00:00:10", "carrier": "0", "speed": "-1"}, true)
	add("eth2", map[string]string{"type": "1", "address": "02:00:00:00:00:02", "carrier": "1", "speed": "1000"}, true)
	got, err := cardNames(dir)
	if err != nil || !slices.Equal(got, []string{"eth2", "eth10"}) {
		t.Fatal(got, err)
	}
	if s := readCard(filepath.Join(dir, "eth2"), "eth2").String(); !strings.Contains(s, "02:00:00:00:00:02  cable connected  1000 Mbit/s") {
		t.Error(s)
	}
	if s := readCard(filepath.Join(dir, "eth10"), "eth10").String(); !strings.HasSuffix(s, "no cable") {
		t.Error(s)
	}
}

func TestRootOnly(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("runs as root")
	}
	for _, line := range []string{"status", "confirm", "rollback", "access reset --allow 192.0.2.0/24", "user list", "user password admin",
		"setup --allow 192.0.2.0/24", "backup x", "restore x", "give-back"} {
		root.SetArgs(strings.Fields(line))
		root.SilenceErrors, root.SilenceUsage = true, true
		if err := root.Execute(); err == nil || !strings.Contains(err.Error(), "root") {
			t.Errorf("%s: %v", line, err)
		}
	}
}

func TestUnfinished(t *testing.T) {
	st, err := store.Open(config.Config{DBDriver: "sqlite", DataDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	s, state := service.New(st, time.Minute), t.TempDir()
	is := func(when string, want bool) {
		t.Helper()
		if got, err := unfinished(s, state); err != nil || got != want {
			t.Errorf("%s: %v, %v", when, got, err)
		}
	}
	is("nothing done", false)
	r, err := st.Change("setup", "test", func(d *model.Document) error {
		d.Index()["console"].Data.(*model.Console).Networks = []model.ID{"h1"}
		return d.Put(model.Object{ID: "h1", Kind: "host", Name: "h", Data: &model.Host{IPv4: netip.MustParseAddr("192.0.2.1")}})
	})
	if err != nil {
		t.Fatal(err)
	}
	is("waiting for the confirmation", false)
	if err := os.WriteFile(filepath.Join(state, "last-good.json"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := st.Finish(r.Number, store.Active); err != nil {
		t.Fatal(err)
	}
	is("the power was cut before the administrator", true)
	if _, err := s.SaveAccount(0, service.AccountInput{Username: "ana", Password: "long-enough-for-a-test", Role: store.Admin, Enabled: true}, ""); err != nil {
		t.Fatal(err)
	}
	is("done", false)
}
