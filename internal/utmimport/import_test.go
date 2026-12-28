package utmimport

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/netip"
	"os"
	"slices"
	"strings"
	"testing"

	"go-astaro/internal/model"
	"go-astaro/internal/storable"
)

func invented(t *testing.T) *Backup {
	t.Helper()
	raw, err := os.ReadFile("testdata/invented.abf.bin")
	if err != nil {
		t.Fatal(err)
	}
	b, err := Read(raw)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// here is a new firewall, whose console is reached from a network of its own.
func here() *model.Document {
	d := model.NewDocument()
	d.Objects = append(d.Objects, model.Object{ID: "admins", Kind: "network", Name: "Administrators", Data: &model.Network{IPv4: netip.MustParsePrefix("10.99.0.0/24")}})
	d.Index()["console"].Data.(*model.Console).Networks = []model.ID{"admins"}
	return d
}

var cards = map[string]string{"REF_Hw0": "lan0", "REF_Hw1": "wan0"}

func item(t *testing.T, p *Plan, ref string) Item {
	t.Helper()
	i := slices.IndexFunc(p.Items, func(x Item) bool { return x.Ref == "REF_"+ref })
	if i < 0 {
		t.Fatalf("%s is not in the report", ref)
	}
	return p.Items[i]
}

func rename(p *Plan) map[string]Choice {
	c := map[string]Choice{}
	for _, x := range p.Conflicts {
		c[x.Ref] = x.Suggest
	}
	return c
}

func TestTranslate(t *testing.T) {
	b := invented(t)
	before := here()
	p := Translate(b, before, Options{Interfaces: true, Cards: cards})
	if p.Ready() || len(p.Issues) > 0 || len(p.Conflicts) != 2 || !p.Tested || p.Taken != 1700000000000 { // PRINTER twice, and SIP
		t.Fatalf("%+v %+v", p.Conflicts, p.Issues)
	}
	if len(before.Objects) != len(here().Objects) {
		t.Error("the configuration of before was changed")
	}
	p = Translate(b, before, Options{Interfaces: true, Cards: cards, Choices: rename(p)})
	if !p.Ready() {
		t.Fatalf("%+v %+v", p.Conflicts, p.Issues)
	}
	for ref, want := range map[string]string{
		"Pc": "imported", "Bound": "imported", "Self": "existing", "Branch": "imported", "Range": "imported", "Dns": "imported", "Pool": "unsupported", "Empty": "imported",
		"Office": "imported", "Odd": "incomplete", "Https": "existing", "Web": "imported", "Ping": "existing", "Gre": "existing", "Esp": "unsupported", "Services": "imported",
		"Hours": "imported", "Once": "unsupported", "NetworkAny": "existing", "ServiceAny": "existing", "Ext": "imported", "Lab": "imported", "IntN": "not_needed",
		"plain": "imported on", "timed": "imported on", "dropped": "incomplete", "later": "imported on", "beside": "imported on", "nobody": "incomplete", "own": "not_needed", "mixed": "imported on",
		"mac": "incomplete", "single": "incomplete", "new": "incomplete", "odd": "incomplete", "off": "imported", "auto": "not_needed", "lost": "not_needed", "made": "not_needed",
		"publish": "imported on", "leave": "imported on", "tunnel": "incomplete", "pooled": "unsupported", "oneone": "imported on", "masq": "imported on", "masq2": "imported on", "route": "imported on",
	} {
		x := item(t, p, ref)
		got := x.State
		if x.Enabled && x.Position > 0 {
			got += " on"
		}
		if got != want {
			t.Errorf("%s: %s, want %s: %q", ref, got, want, x.Notes)
		}
	}
	for ref, want := range map[string]string{"mac": "source_mac_addresses", "new": "condition_of_2030", "tunnel": "ipsec", "dropped": `"Odd" was not imported completely`, "Odd": `"Web pool"`,
		"single": `"Move"`, "beside": `"Nobody" is empty and was left out`, "nobody": "it matched nothing", "plain": "does not open the services", "publish": "comes with it", "made": "made it by itself", "lost": "in no list"} {
		if x := item(t, p, ref); !strings.Contains(strings.Join(x.Notes, "\n"), want) {
			t.Errorf("%s: %q has no %q", ref, x.Notes, want)
		}
	}
	if len(p.Exposed) != 1 || p.Exposed[0].Position != 3 || !slices.Equal(p.Exposed[0].After, []int{4, 5, 8}) {
		t.Errorf("%+v", p.Exposed)
	}

	d := p.Document()
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	named := func(kind model.Kind, name string) model.Object {
		t.Helper()
		i := slices.IndexFunc(d.Objects, func(o model.Object) bool { return o.Kind == kind && o.Name == name })
		if i < 0 {
			t.Fatalf("no %s %q", kind, name)
		}
		return d.Objects[i]
	}
	pc, internal, external := named("host", "PC"), named("interface", "Internal"), named("interface", "External")
	if pc.Comment != "Desk 1\nground floor" {
		t.Errorf("%q", pc.Comment)
	}
	if x := named("host", "Bound server").Data.(*model.Host); x.Interface != internal.ID {
		t.Errorf("%+v", x)
	}
	if x := external.Data.(*model.Interface); x.Device != "wan0" || x.IPv4.Gateway.String() != "192.0.2.1" || len(x.Additional) != 1 || x.Additional[0].Name != "Shop" || x.IPv6.Mode != "" {
		t.Errorf("%+v", x)
	}
	if x := named("interface", "Lab").Data.(*model.Interface); x.Link() != "lan0.7" {
		t.Errorf("%+v", x)
	}
	if x := named("time_period", "Office hours").Data.(*model.TimePeriod); x.From != "08:00" || x.To != "18:30" || !slices.Equal(x.Weekdays, []string{"mon", "tue", "fri"}) {
		t.Errorf("%+v", x)
	}
	var rules []*model.Rule
	for _, o := range d.Objects {
		switch x := o.Data.(type) {
		case *model.Rule:
			rules = append(rules, x)
		case *model.NAT:
			if x.Type == "dnat" && x.Enabled && (x.Destination != external.ID+":address:a1" || !x.AutoRule || x.Service != "svc:https") {
				t.Errorf("%+v", x)
			}
		case *model.Masquerading:
			if x.Interface != external.ID || x.Network != internal.ID+":network" && x.Address != external.ID+":address:a1" {
				t.Errorf("%+v", x)
			}
		}
	}
	if len(rules) != 12 { // 14, without that of the firewall itself and the automatic one
		t.Fatal(len(rules))
	}
	if r := rules[0]; r.Group != "Internet" || !r.Log || !slices.Equal(r.Destinations, []model.ID{model.Any}) || r.Services[0] != "svc:https" {
		t.Errorf("%+v", r)
	}
	if r := rules[1]; r.Period != named("time_period", "Office hours").ID || r.Sources[0] != internal.ID+":network" {
		t.Errorf("%+v", r)
	}
	for _, r := range rules {
		if !r.Enabled && r.Action == "allow" && slices.Contains(r.Sources, model.Any) {
			t.Error("something that is not supported became Any")
		}
	}

	// the same file again
	again := Translate(b, d, Options{Interfaces: true, Cards: cards})
	if !again.Ready() || len(again.Document().Objects) != len(d.Objects) {
		t.Errorf("%d objects, now %d: %+v", len(d.Objects), len(again.Document().Objects), again.Conflicts)
	}
	// a later backup with rules that are new, before and between those that are here, and one of our own among them
	order := func(d *model.Document) (list []string) {
		for _, o := range d.Objects {
			if o.Kind == "rule" {
				list = append(list, o.Comment+fingerprint(o.Data))
			}
		}
		return
	}
	less, n := d.Clone(), 0
	less.Objects = slices.DeleteFunc(less.Objects, func(o model.Object) bool {
		if o.Kind == "rule" {
			n++
		}
		return o.Kind == "rule" && (n == 1 || n == 4 || n == 12)
	})
	own := model.Object{ID: "own", Kind: "rule", Comment: "ours", Data: &model.Rule{Sources: []model.ID{model.Any}, Services: []model.ID{model.AnyService}, Destinations: []model.ID{model.Any}, Action: "drop", Enabled: true}}
	for i, o := range less.Objects {
		if o.Kind == "rule" {
			less.Objects = slices.Insert(less.Objects, i+1, own) // after the second of the UTM
			break
		}
	}
	want := slices.Insert(order(d), 2, own.Comment+fingerprint(own.Data))
	if got := order(Translate(b, less, Options{Interfaces: true, Cards: cards}).Document()); !slices.Equal(got, want) {
		t.Errorf("the order of a second import:\n%s\nnot\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	off := Translate(b, before, Options{Interfaces: true, Cards: cards, Off: true})
	for _, x := range off.Items {
		if x.Position > 0 && x.Enabled {
			t.Errorf("%s is on", x.Name)
		}
	}
}

// TestWithoutSiteData reads a backup that the UTM made without its "unique site data": every address in it is 0.0.0.0.
func TestWithoutSiteData(t *testing.T) {
	b := invented(t)
	for _, o := range b.objects {
		if strings.HasPrefix(o.kind, "itfparams/") {
			o.data["address"] = "0.0.0.0"
		}
	}
	p := Translate(b, here(), Options{Interfaces: true, Cards: cards})
	for ref, want := range map[string]string{"Int": noAddress, "Ext": `its additional address "Shop"`} {
		if x := item(t, p, ref); x.State != Incomplete || !strings.Contains(strings.Join(x.Notes, "\n"), want) {
			t.Errorf("%+v", x)
		}
	}
}

func TestWithoutInterfaces(t *testing.T) {
	b, d := invented(t), here()
	d.Objects = append(d.Objects, model.Object{ID: "lan", Kind: "interface", Name: "LAN", Data: &model.Interface{Device: "lan0", Enabled: true, IPv4: model.Addressing{Mode: "static", Address: netip.MustParsePrefix("10.0.0.1/24")}}},
		model.Object{ID: "pc", Kind: "host", Name: "pc", Data: &model.Host{IPv4: netip.MustParseAddr("10.0.0.11")}})
	p := Translate(b, d, Options{Links: map[string]model.ID{"REF_Int": "lan"}, Choices: map[string]Choice{"REF_Pc": {Do: "keep"}, "REF_Sip": {Do: "keep"}, "REF_Case2": {Do: "rename", Name: "Printer"}}})
	if n := len(p.Conflicts); n != 3 || p.Ready() {
		t.Fatalf("%+v", p.Conflicts)
	}
	for _, c := range p.Conflicts {
		if c.Decided != (c.Ref != "REF_Case2") {
			t.Errorf("a name that is taken was accepted, or a decision was not: %+v", c)
		}
	}
	if x := item(t, p, "plain"); !x.Enabled {
		t.Errorf("%+v", x)
	}
	if x := item(t, p, "route"); x.State != NotNeeded || x.Detail != "" {
		t.Errorf("%+v", x)
	}
	if x := item(t, p, "publish"); x.Enabled {
		t.Errorf("a translation at an interface that is not here is on: %+v", x)
	}
	for _, o := range p.Document().Objects {
		if h, ok := o.Data.(*model.Host); ok && o.Name == "Bound server" && h.Interface != "lan" {
			t.Errorf("%+v", h)
		}
	}
	p = Translate(b, d, Options{Choices: map[string]Choice{"REF_Pc": {Do: "replace"}}})
	if x := p.Document().Index()["pc"].Data.(*model.Host); x.IPv4.String() != "10.0.0.10" {
		t.Errorf("%+v", x)
	}
	if x := item(t, p, "plain"); x.Enabled || x.State != Incomplete {
		t.Errorf("a rule with a host bound to an interface that is not here is on: %+v", x)
	}
}

func TestNothingSecret(t *testing.T) {
	b := invented(t)
	p := Translate(b, here(), Options{Interfaces: true, Cards: cards})
	report, _ := json.Marshal(p)
	doc, _ := json.Marshal(p.Document())
	if all := fmt.Sprintf("%#v", b) + string(report) + string(doc); strings.Contains(all, "MARKER") {
		t.Error("something secret was read")
	}
	for _, o := range b.objects {
		if strings.Contains(fmt.Sprintf("%#v", o), "MARKER") {
			t.Errorf("something secret was read: %#v", o)
		}
	}
	for _, bad := range []string{"", "Salted__xxxxxxxx", "\x05\x0b\x05", "PK"} {
		if _, err := Read([]byte(bad)); err == nil {
			t.Errorf("%q was read", bad)
		}
	}
}

// packet is all that the rules of the next test look at.
type packet struct {
	from, to netip.Addr
	udp      bool
	port     uint16
}

// TestNeverWider makes invented backups of all sorts and asks each enabled rule about packets: an imported one lets
// through nothing that the original did not, and one that arrived whole lets through the same.
func TestNeverWider(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	address := func(n int) netip.Addr { return netip.AddrFrom4([4]byte{10, 0, 0, byte(n)}) }
	some := func(from []string) storable.List {
		out := &[]any{}
		for range 1 + r.IntN(2) {
			*out = append(*out, from[r.IntN(len(from))])
		}
		return out
	}
	var full, on, all int
	for round := range 400 {
		objects := storable.Hash{}
		network, service := map[string]func(netip.Addr) bool{}, map[string]func(packet) bool{} // what each reference means there
		put := func(ref, class, kind string, data storable.Hash) string {
			if data["name"] == nil {
				data["name"] = ref
			}
			objects[ref] = storable.Hash{"class": class, "type": kind, "hidden": int64(0), "data": data}
			return ref
		}
		var nets, svcs []string
		for i := range 12 {
			ref := fmt.Sprintf("REF_n%d", i)
			a, bits := address(r.IntN(16)), 29+r.IntN(3)
			switch k := r.IntN(8); {
			case k < 3 || i == 0:
				put(ref, "network", "host", storable.Hash{"address": a.String(), "address6": "", "interface": ""})
				network[ref] = func(x netip.Addr) bool { return x == a }
			case k < 5:
				p, _ := a.Prefix(bits)
				put(ref, "network", "network", storable.Hash{"address": p.Addr().String(), "netmask": int64(bits), "address6": "", "netmask6": int64(64)})
				network[ref] = p.Contains
			case k == 5:
				put(ref, "network", "availability_group", storable.Hash{"members": some(nets)})
				network[ref] = func(netip.Addr) bool { return false } // nobody knows here
			default:
				members := &[]any{}
				if r.IntN(4) > 0 {
					members = some(append(nets, "REF_missing"))
				}
				put(ref, "network", "group", storable.Hash{"members": members})
				network[ref] = func(x netip.Addr) bool {
					return slices.ContainsFunc(*members, func(m any) bool { f := network[m.(string)]; return f != nil && f(x) })
				}
			}
			nets = append(nets, ref)
		}
		for i := range 5 {
			ref := fmt.Sprintf("REF_s%d", i)
			low := uint16(1 + r.IntN(6))
			high := low + uint16(r.IntN(3))
			kind := []string{"tcp", "udp", "tcpudp", "esp"}[r.IntN(4)]
			put(ref, "service", kind, storable.Hash{"src_low": int64(1), "src_high": int64(65535), "dst_low": int64(low), "dst_high": int64(high)})
			service[ref] = func(p packet) bool {
				return p.port >= low && p.port <= high && (kind == "tcpudp" || kind == "udp" && p.udp || kind == "tcp" && !p.udp)
			}
			svcs = append(svcs, ref)
		}
		put("REF_any", "network", "any", storable.Hash{"name": "Any", "address": "0.0.0.0", "address6": "::"})
		network["REF_any"] = func(netip.Addr) bool { return true }
		nets = append(nets, "REF_any")
		type original struct {
			means    func(packet) bool
			narrower bool // by something that is not known here
		}
		rules, originals := &[]any{}, map[string]original{}
		for i := range 8 {
			from, to, with := some(nets), some(nets), some(svcs)
			data := storable.Hash{"sources": from, "destinations": to, "services": with, "action": []any{"accept", "drop"}[r.IntN(2)], "status": int64(r.IntN(4))}
			x := original{means: func(p packet) bool {
				return slices.ContainsFunc(*from, func(m any) bool { return network[m.(string)](p.from) }) &&
					slices.ContainsFunc(*to, func(m any) bool { return network[m.(string)](p.to) }) && slices.ContainsFunc(*with, func(m any) bool { return service[m.(string)](p) })
			}}
			if r.IntN(5) == 0 {
				data[[]string{"interface", "source_mac_addresses", "direction", "time", "anything"}[r.IntN(5)]] = "REF_x"
				x.narrower = true
			}
			ref := put(fmt.Sprintf("REF_r%d", i), "packetfilter", "packetfilter", data)
			*rules, originals[ref] = append(*rules, ref), x
		}
		b, err := from(storable.Hash{"objects": objects, "main": storable.Hash{"packetfilter": storable.Hash{"rules": rules}}})
		if err != nil {
			t.Fatal(err)
		}
		p := Translate(b, here(), Options{})
		if len(p.Issues) > 0 {
			t.Fatalf("round %d: %v", round, p.Issues)
		}
		d := p.Document()
		index := d.Index()
		in := func(ids []model.ID, a netip.Addr) bool {
			return slices.ContainsFunc(index.Flatten(ids...), func(id model.ID) bool {
				if id == model.Any {
					return true
				}
				switch x := index[id].Data.(type) {
				case *model.Host:
					return x.IPv4 == a
				case *model.Network:
					return x.IPv4.Contains(a)
				}
				t.Fatalf("%s", id)
				return false
			})
		}
		var made []*model.Rule
		for _, o := range d.Objects {
			if x, ok := o.Data.(*model.Rule); ok {
				made = append(made, x)
			}
		}
		for _, x := range p.Items {
			o, ok := originals[x.Ref]
			if !ok || x.State == Unsupported {
				continue
			}
			rule := made[0] // they are in the same order
			made = made[1:]
			all++
			if x.State == Imported {
				full++
			}
			if !rule.Enabled {
				continue
			}
			if on++; o.narrower {
				t.Fatalf("round %d: %s lost a condition and is on", round, x.Ref)
			}
			for range 200 {
				q := packet{address(r.IntN(16)), address(r.IntN(16)), r.IntN(2) == 0, uint16(1 + r.IntN(9))}
				now := in(rule.Sources, q.from) && in(rule.Destinations, q.to) && slices.ContainsFunc(index.Flatten(rule.Services...), func(id model.ID) bool {
					s := index[id].Data.(*model.Service)
					return q.port >= s.Destination.From && q.port <= s.Destination.To && (s.Protocol == "tcp_udp" || s.Protocol == map[bool]string{true: "udp", false: "tcp"}[q.udp])
				})
				if was := o.means(q); now != was {
					t.Fatalf("round %d: %s and %+v: %v there, %v here: %+v", round, x.Ref, q, was, now, x)
				}
			}
		}
		if len(made) != 0 {
			t.Fatal("rules that nobody reported")
		}
	}
	t.Logf("%d rules, %d whole, %d on", all, full, on)
	if on < 200 || full == all {
		t.Error("the backups are too much alike")
	}
}

// A small file in which many objects share one long list must not fill the memory.
func TestSharedList(t *testing.T) {
	long := make([]any, 100_000)
	for i := range long {
		long[i] = "REF_x"
	}
	objects := storable.Hash{}
	for i := range 5000 {
		objects[fmt.Sprint("REF_", i)] = storable.Hash{"class": "network", "type": "group", "data": storable.Hash{"name": "g", "members": storable.List(&long)}}
	}
	if _, err := from(storable.Hash{"objects": objects, "main": storable.Hash{}}); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Error(err)
	}
}
