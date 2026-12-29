package render

import (
	"os"
	"strings"
	"testing"

	"brickgate/internal/ips"
	"brickgate/internal/model"
)

// protected is the office with the intrusion prevention on, two exceptions and rules of our own.
func protected(t *testing.T) (*model.Document, Facts, *model.IPS, []ips.Used) {
	t.Helper()
	d, f := office(t)
	x := d.Index()["ips"].Data.(*model.IPS)
	x.Enabled, x.Networks = true, []model.ID{"lan:network", "guests:network", "web"}
	x.Groups["servers"] = model.IPSBlock
	d.Objects = append(d.Objects,
		model.Object{ID: "e1", Kind: "ips_exception", Data: &model.IPSException{Sources: []model.ID{"branch"}, Services: []model.ID{"sip", "svc:ping", "svc:esp"}, Destinations: []model.ID{"web"}, Enabled: true}},
		model.Object{ID: "e2", Kind: "ips_exception", Data: &model.IPSException{Sources: []model.ID{model.Internet}, Services: []model.ID{"svc:https"}, Destinations: []model.ID{"web"}, Enabled: true}},
		model.Object{ID: "e3", Kind: "ips_exception", Data: &model.IPSException{Sources: []model.ID{model.Any}, Services: []model.ID{model.AnyService}, Destinations: []model.ID{"phones"}}},
		model.Object{ID: "e4", Kind: "ips_exception", Data: &model.IPSException{Sources: []model.ID{"never"}, Services: []model.ID{model.AnyService}, Destinations: []model.ID{model.Any}, Enabled: true}})
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	rules, left := ips.Read(`alert tcp $EXTERNAL_NET any -> $HOME_NET any ( msg:"SERVER-OTHER test"; flow:to_server,established; content:"BRICKGATE-TEST"; metadata:policy balanced-ips drop; classtype:attempted-user; sid:9000001; rev:1; )
alert http ( msg:"MALWARE-OTHER test"; http_uri; content:"/brickgate-test"; metadata:policy balanced-ips drop; sid:9000002; rev:1; )
alert tcp any any -> any any ( msg:"SERVER-OTHER other"; content:"x"; sid:9000003; rev:1; )`)
	used, _ := ips.Choose(rules, x)
	if len(left) != 0 || len(used) != 2 {
		t.Fatal(left, used)
	}
	return d, f, x, used
}

func TestInspection(t *testing.T) {
	d, f, x, used := protected(t)
	golden := func(file, got string) {
		t.Helper()
		if *update {
			if err := os.WriteFile(file, []byte(got), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if want, err := os.ReadFile(file); err != nil || got != string(want) {
			t.Errorf("%s differs (%v); got:\n%s", file, err, got)
		}
	}
	working := Inspection(d, f, Queues{4, 4})
	golden("testdata/ips.nft", working)
	config, rules := Snort(d, f, used, "/etc/ips.rules")
	golden("testdata/snort.lua", config)
	if strings.Count(rules, "\n") != 3 || strings.Contains(config, "BRICKGATE") {
		t.Errorf("rules:\n%s", rules)
	}

	const bypass = "queue flags bypass to 4-7"
	for _, c := range []struct {
		failure string
		queues  Queues
		want    string
	}{
		{model.IPSPass, Queues{}, NoInspection},
		{model.IPSPass, Queues{4, 4}, working},
		{model.IPSPass, Queues{0, 1}, strings.ReplaceAll(working, bypass, "queue flags bypass to 0")},
		{model.IPSStop, Queues{}, strings.ReplaceAll(working, bypass, "drop")},
		{model.IPSStop, Queues{4, 4}, strings.ReplaceAll(working, bypass, "queue to 4-7")},
	} {
		if x.Failure = c.failure; Inspection(d, f, c.queues) != c.want {
			t.Errorf("%s %v: got\n%s", c.failure, c.queues, Inspection(d, f, c.queues))
		}
	}
	x.Enabled = false
	if config, rules := Snort(d, f, used, "x"); Inspection(d, f, Queues{0, 4}) != NoInspection || config != "" || rules != "" {
		t.Error("something is left when it is off")
	}
	x.Enabled, x.Networks = true, []model.ID{"never"}
	if config, _ := Snort(d, f, used, "x"); config != "" {
		t.Error("a configuration without a network")
	}
}
