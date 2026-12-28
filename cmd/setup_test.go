package cmd

import (
	"net/netip"
	"os"
	"strings"
	"testing"

	"go-astaro/internal/model"
)

func TestAnswers(t *testing.T) {
	cards := []model.Object{{ID: "card-lo", Kind: "interface", Name: "External", Data: &model.Interface{Device: "lo", Enabled: true, IPv4: model.Addressing{Mode: model.ModeDHCP, DefaultRoute: true}}}}
	for want, in := range map[string]answers{
		"allow:":         {},
		"ssh:":           {Allow: "192.0.2.0/24", SSH: "x"},
		"no card":        {Allow: "192.0.2.0/24", Internal: "none0", Address: "192.0.2.1/24"},
		"address:":       {Allow: "192.0.2.0/24", Internal: "lo", Address: "192.0.2.1"},
		"kept as it is":  {Allow: "192.0.2.0/24", Internal: "lo", Address: "192.0.2.1/24", KeepNetwork: true},
		"has no card \"": {Allow: "192.0.2.0/24", Internal: "../net/lo", Address: "192.0.2.1/24"},
	} {
		if _, err := in.configuration(cards); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", want, err)
		}
	}

	// the internal card replaces what was found on it, and SSH stays closed without an answer
	in := answers{User: "admin", Allow: "192.0.2.0/24", SSH: "-", Internal: "lo", Address: "192.0.2.1/24"}
	edit, err := in.configuration(cards)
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
