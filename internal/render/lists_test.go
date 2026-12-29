package render

import (
	"net/netip"
	"strings"
	"testing"

	"brickgate/internal/model"
)

func TestLists(t *testing.T) {
	d := model.NewDocument()
	p := netip.MustParsePrefix
	const url = "https://example.com/list"
	d.Objects = append(d.Objects,
		model.Object{ID: "admins", Kind: "network", Name: "Admins", Data: &model.Network{IPv4: p("192.0.2.0/24")}},
		model.Object{ID: "wan", Kind: "interface", Name: "WAN", Data: &model.Interface{Device: "eth0", Enabled: true, IPv4: model.Addressing{Mode: model.ModeDHCP}}},
		model.Object{ID: "bad", Kind: "address_list", Name: "Bad", Data: &model.AddressList{URL: url, Hours: 1}},
		model.Object{ID: "typed", Kind: "address_list", Name: "Typed", Data: &model.AddressList{Networks: model.Listed{p("8.8.8.8/32"), p("10.1.0.0/16"), p("192.0.2.7/32")}}},
		model.Object{ID: "r1", Kind: "rule", Name: "R", Data: &model.Rule{Sources: []model.ID{"bad", "typed"}, Services: []model.ID{"svc:any"}, Destinations: []model.ID{model.Any}, Action: "drop", Enabled: true}})
	d.Index()["console"].Data.(*model.Console).Networks = []model.ID{"admins"}
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	f := Facts{Counter: 1, Addresses: map[string][]netip.Prefix{"eth0": {p("198.51.100.9/24")}}}
	rules := Ruleset(d, f, false)
	four, six := SetName(url, false), SetName(url, true)
	for _, want := range []string{"ip saddr @" + four + " ", "ip6 saddr @" + six + " ", "ip saddr 8.8.8.8 ", "set " + four + " {\n\t\ttype ipv4_addr\n"} {
		if !strings.Contains(rules, want) {
			t.Errorf("without %q:\n%s", want, rules)
		}
	}
	for _, never := range []string{"10.1.0.0", "192.0.2.7"} { // private, and who reaches the console
		if strings.Contains(rules, never) {
			t.Errorf("%s is in a rule", never)
		}
	}
	list := []netip.Prefix{p("1.0.0.0/24"), p("1.0.1.0/24"), p("1.0.0.128/25"), p("9.9.9.9/32"), p("2001:db8::/32"),
		p("0.0.0.0/0"), p("198.51.100.0/24"), p("198.51.100.8/32"), p("fe80::/10"), p("127.0.0.1/32"), p("192.0.0.0/8"), p("::/0")}
	text, refused := Elements(rules, url, list, GuardOf(d, f))
	want := "add element inet brickgate " + four + " { 1.0.0.0-1.0.1.255, 9.9.9.9, 198.51.100.8 }\n" +
		"add element inet brickgate " + six + " { 2001:db8::-2001:db8:ffff:ffff:ffff:ffff:ffff:ffff }\n"
	if text != want || len(refused) != 6 {
		t.Errorf("%s\n%v", text, refused)
	}
	if text, _ := Elements(Ruleset(d, f, true), url, list, nil); text != "" {
		t.Error("the closed ruleset has no such set:", text)
	}
	// a console that is open to everybody protects nobody
	console := d.Index()["console"].Data.(*model.Console)
	console.Networks, console.AllowAny = []model.ID{model.Any}, true
	if text, _ := Elements(rules, url, list[:1], GuardOf(d, f)); !strings.Contains(text, "1.0.0.0") {
		t.Error("everything was refused")
	}
}
