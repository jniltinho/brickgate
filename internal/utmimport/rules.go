package utmimport

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"brickgate/internal/model"
)

// interfaces brings in the interfaces, or takes those that are here in their place.
func (t *translator) interfaces() {
	refs := slices.Clone(t.b.interfaces)
	for _, ref := range t.b.refs { // those that are in no list
		if o := t.b.objects[ref]; strings.HasPrefix(o.kind, "interface/") && !o.hidden && !slices.Contains(refs, ref) {
			refs = append(refs, ref)
		}
	}
	cards := map[string]bool{}
	for _, ref := range refs {
		o := t.b.objects[ref]
		if o == nil {
			continue
		}
		if o.kind != "interface/ethernet" && o.kind != "interface/vlan" {
			if o.kind != "interface/group" {
				t.add(ref, o, Unsupported, "", "this kind of object does not exist here")
			}
			continue
		}
		card := o.text("itfhw")
		hw := t.b.objects[card]
		if hw != nil && !cards[card] {
			cards[card] = true
			t.plan.Cards = append(t.plan.Cards, Card{Ref: card, Name: t.name(card), Hardware: line(hw.text("hardware"), 100, false), Device: t.opt.Cards[card]})
		}
		data, extra, notes := t.card(o)
		detail := t.describe(data)
		there := t.name(card)
		if data.VLAN != 0 {
			there += fmt.Sprintf(", VLAN %d", data.VLAN)
		}
		detail = there + strings.TrimPrefix(detail, data.Link())
		id := t.interfaceFor(ref, o, data, detail, notes)
		t.plan.Interfaces = append(t.plan.Interfaces, Interface{Ref: ref, Name: t.name(ref), Detail: detail, Link: t.opt.Links[ref]})
		if id == "" {
			continue
		}
		t.links[ref] = id
		if p := t.b.objects[o.text("primary_address")]; p != nil {
			t.own[p.text("interface_address")] = id + ":address"
			t.own[p.text("interface_network")] = id + ":network"
			t.own[p.text("interface_broadcast")] = id + ":broadcast"
		}
		here := t.object(id).Data.(*model.Interface)
		for ref, a := range extra {
			for _, e := range here.Additional {
				if e.Address.Addr() == a {
					t.own[ref] = id + ":address:" + e.ID
					t.own[t.b.objects[ref].text("interface_address")] = t.own[ref]
				}
			}
		}
	}
	delete(t.own, "")
}

// noAddress is what a backup made without the "unique site data" looks like: the UTM puts 0.0.0.0 in it.
const noAddress = "the backup has no address for it: make one in the UTM without removing the unique site data"

// card is the interface as BrickGate would have it, and its additional addresses by reference.
func (t *translator) card(o *object) (*model.Interface, map[string]netip.Addr, []string) {
	var notes []string
	if len(o.unknown) > 0 {
		notes = append(notes, "it has settings that are not known: "+strings.Join(o.unknown, ", "))
	}
	x := &model.Interface{Device: t.opt.Cards[o.text("itfhw")], Enabled: o.on("status")}
	if n, ok := o.number("vlantag"); ok && n > 0 && n < 4095 {
		x.VLAN = uint16(n)
	}
	if n, ok := o.number("mtu"); ok && n > 0 && n < 65536 && n != 1500 {
		x.MTU = uint16(n)
	}
	if p := t.b.objects[o.text("primary_address")]; p != nil {
		for _, f := range []struct {
			to  *model.Addressing
			end string
		}{{&x.IPv4, ""}, {&x.IPv6, "6"}} {
			a := p.address("address"+f.end, &notes)
			switch how := p.text("type" + f.end); {
			case how == "static" && a.IsValid() && !a.IsUnspecified():
				n, _ := p.number("netmask" + f.end)
				f.to.Mode, f.to.Address = model.ModeStatic, netip.PrefixFrom(a, n)
				if p.on("default_gateway_status" + f.end) {
					f.to.Gateway = p.address("default_gateway_address"+f.end, &notes)
				}
			case how == "static" || how == "" || how == "none":
			case how == "dhcp" || how == "dynamic":
				f.to.Mode, f.to.DefaultRoute = model.ModeDHCP, p.on("default_gateway_status"+f.end)
			default:
				notes = append(notes, "it gets its address in a way that is not known: "+line(how, 30, false))
			}
		}
		notes = append(notes, t.unknown(p)...)
		if x.IPv4.Mode == "" && x.IPv6.Mode == "" {
			notes = append(notes, noAddress)
		}
	}
	extra := map[string]netip.Addr{}
	for i, ref := range o.list("additional_addresses") {
		p := t.b.objects[ref]
		if p == nil {
			continue
		}
		if !p.on("status") {
			notes = append(notes, fmt.Sprintf("its additional address %q was off, and is left out", t.name(ref)))
			continue
		}
		before := len(x.Additional)
		for _, end := range []string{"", "6"} {
			a := p.address("address"+end, &notes)
			n, _ := p.number("netmask" + end)
			if !a.IsValid() || a.IsUnspecified() {
				continue
			}
			x.Additional = append(x.Additional, model.ExtraAddress{ID: model.ID(fmt.Sprintf("a%d%s", i+1, strings.Replace(end, "6", "v6", 1))), Name: t.name(ref) + strings.Replace(end, "6", " (IPv6)", 1), Address: netip.PrefixFrom(a, n)})
			if _, was := extra[ref]; was {
				notes = append(notes, fmt.Sprintf("its additional address %q became two", t.name(ref)))
				continue
			}
			extra[ref] = a
		}
		if len(x.Additional) == before {
			notes = append(notes, fmt.Sprintf("the backup has no address for its additional address %q", t.name(ref)))
		}
	}
	return x, extra, notes
}

// interfaceFor decides which interface here is the one of the UTM.
func (t *translator) interfaceFor(ref string, o *object, x *model.Interface, detail string, notes []string) model.ID {
	if !t.opt.Interfaces {
		id := t.opt.Links[ref]
		if here := t.object(id); id != "" && here != nil && here.Kind == "interface" {
			t.add(ref, o, Existing, detail, fmt.Sprintf("the interface %q is used in its place", here.Name))
			return id
		}
		t.add(ref, o, NotNeeded, detail, "it was left out")
		return ""
	}
	if x.Device == "" {
		t.add(ref, o, Unsupported, detail, "no card was chosen for it")
		return ""
	}
	state := Imported
	if len(notes) > 0 {
		state = Incomplete
	}
	name := line(o.text("name"), 100, false)
	for i := range t.d.Objects {
		here := &t.d.Objects[i]
		n, ok := here.Data.(*model.Interface)
		if !ok || n.Link() != x.Link() {
			continue
		}
		if !t.before[here.ID] {
			t.add(ref, o, Unsupported, detail, fmt.Sprintf("the interface %q already has this card", here.Name))
			return ""
		}
		if a, _ := json.Marshal(n); string(a) == string(must(json.Marshal(x))) {
			t.add(ref, o, Existing, detail, fmt.Sprintf("the interface %q is used in its place", here.Name))
			return here.ID
		}
		if t.conflict(ref, o, detail, here.Name+": "+t.describe(n), Choice{Do: "keep"}, "keep", "replace").Do == "replace" {
			here.Data = x
			t.add(ref, o, state, detail, append(notes, "it replaces the one that was here")...)
			return here.ID
		}
		t.add(ref, o, Existing, detail, fmt.Sprintf("the interface %q is used in its place", here.Name))
		return here.ID
	}
	if id := t.names[key("interface", name)]; id != "" || name == "" {
		c := t.conflict(ref, o, detail, t.label(id), Choice{"rename", t.free("interface", name)}, "rename")
		if name = c.Name; name == "" || t.names[key("interface", name)] != "" {
			t.plan.Conflicts[len(t.plan.Conflicts)-1].Decided = false
			name = t.free("interface", o.text("name"))
		}
	}
	id := newID()
	t.d.Objects = append(t.d.Objects, model.Object{ID: id, Kind: "interface", Name: name, Comment: line(o.text("comment"), 1000, true), Data: x})
	t.names[key("interface", name)] = id
	t.made[id] = t.add(ref, o, state, detail, notes...)
	t.plan.Items[t.made[id]].Enabled = x.Enabled
	return id
}

func must(b []byte, _ error) []byte { return b }

// ordered translates what has an order, and reports what is in no list.
func (t *translator) ordered(kinds string, refs []string, one func(ref string, o *object) (model.Kind, any, []string, string)) {
	listed := map[string]bool{}
	var order []model.ID // of the UTM
	for i, ref := range refs {
		o := t.b.objects[ref]
		if o == nil || listed[ref] {
			continue
		}
		listed[ref] = true
		if !slices.Contains(strings.Fields(kinds), o.kind) {
			t.add(ref, o, Unsupported, "", "this kind of object does not exist here")
			continue
		}
		kind, data, notes, state := one(ref, o)
		at := t.add(ref, o, state, "", notes...)
		t.plan.Items[at].Position = i + 1
		if data == nil {
			continue
		}
		if state == Incomplete && o.on("status") {
			disable(data)
		}
		if t.opt.Off {
			disable(data)
		}
		t.plan.Items[at].Detail = t.sentence(data)
		t.plan.Items[at].Enabled = enabled(data)
		comment := line(o.text("comment"), 1000, true)
		if state == Incomplete {
			comment = line(comment+"\nUTM import: "+strings.Join(notes, "; "), 1000, true)
		}
		if id := t.twin(kind, data, comment); id != "" {
			t.plan.Items[at].State = Existing
			t.plan.Items[at].Enabled = enabled(t.object(id).Data)
			order = append(order, id)
			continue
		}
		id := newID()
		t.made[id] = at
		t.d.Objects = append(t.d.Objects, model.Object{ID: id, Kind: kind, Comment: comment, Data: data})
		order = append(order, id)
	}
	t.arrange(order)
	for _, ref := range t.b.refs {
		if o := t.b.objects[ref]; slices.Contains(strings.Fields(kinds), o.kind) && !listed[ref] {
			why := "it is in no list of the UTM, so it did nothing there"
			if o.on("auto") {
				why = "another setting of the UTM made it by itself"
			}
			t.add(ref, o, NotNeeded, "", why)
		}
	}
}

// arrange puts what is new among what an earlier import brought, in the order of the UTM: at the end, a rule that forbids
// would come after one that allows. Whatever else is here keeps its place, and without anything new nothing moves.
func (t *translator) arrange(order []model.ID) {
	var old []model.ID
	ahead, waiting := map[model.ID][]model.Object{}, []model.Object{}
	block := map[model.ID]model.Object{}
	for _, id := range order {
		o := *t.object(id)
		block[id] = o
		if !t.before[id] {
			waiting = append(waiting, o)
			continue
		}
		old = append(old, id)
		ahead[id], waiting = waiting, nil
	}
	if len(old) == 0 || len(old) == len(order) {
		return
	}
	var out []model.Object
	for _, o := range t.d.Objects {
		switch _, ours := block[o.ID]; {
		case !ours:
			out = append(out, o)
		case t.before[o.ID]: // the next place of an old one
			out = append(append(out, ahead[old[0]]...), block[old[0]])
			old = old[1:]
		}
	}
	t.d.Objects = append(out, waiting...)
}

// twin finds the same rule of an earlier import, turned on or off since then. Each counts once.
func (t *translator) twin(kind model.Kind, data any, comment string) model.ID {
	want := fingerprint(data)
	for _, o := range t.d.Objects {
		if o.Kind == kind && t.before[o.ID] && !t.taken[o.ID] && o.Comment == comment && fingerprint(o.Data) == want {
			t.taken[o.ID] = true
			return o.ID
		}
	}
	return ""
}

func fingerprint(data any) string {
	b, _ := json.Marshal(data)
	return strings.Replace(string(b), `"enabled":true`, `"enabled":false`, 1)
}

func enabled(data any) bool {
	switch x := data.(type) {
	case *model.Rule:
		return x.Enabled
	case *model.NAT:
		return x.Enabled
	case *model.Masquerading:
		return x.Enabled
	case *model.Route:
		return x.Enabled
	case *model.Interface:
		return x.Enabled
	}
	return false
}

func disable(data any) {
	switch x := data.(type) {
	case *model.Rule:
		x.Enabled = false
	case *model.NAT:
		x.Enabled = false
	case *model.Masquerading:
		x.Enabled = false
	case *model.Route:
		x.Enabled = false
	case *model.Interface:
		x.Enabled = false
	}
}

// uses translates one reference of a rule.
func (t *translator) uses(ref string, notes *[]string) model.ID {
	f := t.definition(ref)
	if f.gap {
		*notes = append(*notes, fmt.Sprintf("%q was not imported completely", t.name(ref)))
	}
	return f.id
}

func (t *translator) unknown(o *object) (notes []string) {
	if len(o.unknown) > 0 {
		notes = append(notes, "it has settings that are not known: "+strings.Join(o.unknown, ", "))
	}
	return
}

func result(notes []string) string {
	if len(notes) > 0 {
		return Incomplete
	}
	return Imported
}

func (t *translator) rule(ref string, o *object) (model.Kind, any, []string, string) {
	if o.on("auto") || o.on("auto_type") {
		return "", nil, []string{"another setting of the UTM made it by itself"}, NotNeeded
	}
	notes := t.unknown(o)
	var remarks []string // that do not disable it
	x := &model.Rule{Group: line(o.text("group"), 100, false), Log: o.on("log"), Enabled: o.on("status")}
	switch o.text("action") {
	case "accept":
		x.Action = "allow"
	case "drop", "reject":
		x.Action = o.text("action")
	default:
		return "", nil, []string{"its action is not known"}, Unsupported
	}
	if at := o.text("time"); at != "" {
		x.Period = t.uses(at, &notes)
	}
	index := t.d.Index
	own := 0
	field := func(name, class string) []model.ID {
		ids, empty := []model.ID{}, []model.ID{}
		refs := o.list(name)
		for _, r := range refs {
			id := t.uses(r, &notes)
			switch {
			case id == "" || slices.Contains(ids, id):
			case name == "sources" && slices.ContainsFunc(index().Flatten(id), isOwn): // also in a group
				rest := slices.DeleteFunc(index().Flatten(id), func(x model.ID) bool { return isOwn(x) || slices.Contains(ids, x) })
				ids = append(ids, rest...)
				own++
				remarks = append(remarks, "traffic of the firewall itself is not filtered here: that source was left out")
			case len(index().Flatten(id)) == 0:
				empty = append(empty, id)
			default:
				ids = append(ids, id)
			}
		}
		if len(ids) > 0 {
			for _, id := range empty {
				remarks = append(remarks, fmt.Sprintf("the group %q is empty and was left out", t.label(id)))
			}
			return ids
		}
		if own > 0 && own+len(empty) == len(refs) {
			return nil
		}
		if len(empty) > 0 {
			notes = append(notes, fmt.Sprintf("the group %q is empty, so it matched nothing", t.label(empty[0])))
			return empty
		}
		for _, r := range refs {
			ids = append(ids, t.hole(r, class))
		}
		return ids
	}
	x.Sources = field("sources", "network")
	if own > 0 && x.Sources == nil {
		return "", nil, []string{"traffic of the firewall itself is not filtered here"}, NotNeeded
	}
	x.Services, x.Destinations = field("services", "service"), field("destinations", "network")
	if len(x.Sources) == 0 || len(x.Services) == 0 || len(x.Destinations) == 0 {
		return "", nil, append(notes, "it has no source, service or destination"), Unsupported
	}
	if x.Action == "allow" && slices.Contains(x.Destinations, model.Any) {
		remarks = append(remarks, "here it does not open the services of the firewall itself")
	}
	return "rule", x, append(notes, remarks...), result(notes)
}

func isOwn(id model.ID) bool {
	_, part, _, ok := id.Own()
	return ok && part != "network"
}

func (t *translator) nat(ref string, o *object) (model.Kind, any, []string, string) {
	notes := t.unknown(o)
	x := &model.NAT{Group: line(o.text("group"), 100, false), AutoRule: o.on("auto_pfrule"), Log: o.on("log"), Enabled: o.on("status")}
	mode := o.text("mode")
	switch {
	case o.kind == "packetfilter/1to1nat" && (strings.Contains(mode, "src") || strings.Contains(mode, "source")):
		x.Type = "map_source"
	case o.kind == "packetfilter/1to1nat" && (strings.Contains(mode, "dst") || strings.Contains(mode, "dest")):
		x.Type = "map_destination"
	case o.kind == "packetfilter/nat" && (mode == "snat" || mode == "dnat" || mode == "full"):
		x.Type = mode
	case o.kind == "packetfilter/nat" && (mode == "none" || mode == "nonat"):
		x.Type = "none"
	default:
		return "", nil, []string{"its type of translation is not known"}, Unsupported
	}
	for field, to := range map[string]*model.ID{"source": &x.Source, "service": &x.Service, "destination": &x.Destination, "source_nat_address": &x.NewSource,
		"destination_nat_address": &x.NewDestination, "destination_nat_service": &x.NewService, "map_to": &x.MapTo} {
		r := o.text(field)
		if r == "" {
			continue
		}
		if *to = t.uses(r, &notes); *to == "" {
			class := "network"
			if field == "service" || field == "destination_nat_service" {
				class = "service"
			}
			*to = t.hole(r, class)
		}
	}
	slices.Sort(notes)
	if o.text("source_nat_service") != "" {
		notes = append(notes, "the change of the source port was not imported")
	}
	if o.on("auto_pfrule") {
		return "nat", x, append(notes, "its automatic rule of the firewall comes with it"), result(notes)
	}
	return "nat", x, notes, result(notes)
}

func (t *translator) masquerading(ref string, o *object) (model.Kind, any, []string, string) {
	notes := t.unknown(o)
	x := &model.Masquerading{IPv4: true, Enabled: o.on("status")}
	if x.Interface = t.links[o.text("source_nat_interface")]; x.Interface == "" {
		return "", nil, []string{fmt.Sprintf("the interface %q is not here", t.name(o.text("source_nat_interface")))}, Unsupported
	}
	if r := o.text("source"); r != "" {
		if x.Network = t.uses(r, &notes); x.Network == "" {
			x.Network = t.hole(r, "network")
		}
	}
	if r := o.text("additional_address"); r != "" {
		if x.Address = t.own[r]; x.Address == "" {
			notes = append(notes, "its additional address is not here")
		} else if _, _, extra, _ := x.Address.Own(); extra == "" {
			x.Address = "" // the first one, which is the default
		}
	}
	return "masquerading", x, notes, result(notes)
}

func (t *translator) route(ref string, o *object) (model.Kind, any, []string, string) {
	if !t.opt.Interfaces {
		return "", nil, []string{"it was left out"}, NotNeeded
	}
	notes := t.unknown(o)
	x := &model.Route{Enabled: o.on("status")}
	if n, ok := o.number("metric"); ok && n > 0 {
		x.Metric = uint32(n)
	}
	target := o.text("target")
	switch o.text("type") {
	case "host", "gateway", "gw":
		x.Type = "gateway"
		if x.Gateway = t.uses(target, &notes); x.Gateway == "" {
			return "", nil, append(notes, "its gateway is not here"), Unsupported
		}
	case "itf", "interface":
		x.Type = "interface"
		if x.Interface = t.links[target]; x.Interface == "" {
			return "", nil, []string{fmt.Sprintf("the interface %q is not here", t.name(target))}, Unsupported
		}
	case "blackhole":
		x.Type = "blackhole"
	default:
		return "", nil, []string{"its type is not known"}, Unsupported
	}
	if x.Network = t.uses(o.text("network"), &notes); x.Network == "" {
		return "", nil, append(notes, "its network is not here"), Unsupported
	}
	return "route", x, notes, result(notes)
}

// settle turns off, or takes out, the rules that the validation refuses. What is left is for the administrator.
func (t *translator) settle() {
	for range 3 {
		t.plan.Issues, _ = t.d.Validate().(model.Issues)
		again := false
		for _, i := range t.plan.Issues {
			at, ok := t.made[i.Object]
			if !ok {
				continue
			}
			o := t.object(i.Object)
			if o == nil || o.Kind == "interface" {
				continue
			}
			again = true
			item := &t.plan.Items[at]
			if !slices.Contains(item.Notes, i.Message) {
				item.Notes = append(item.Notes, i.Message)
			}
			if enabled(o.Data) {
				disable(o.Data)
				item.State, item.Enabled = Incomplete, false
				o.Comment = line(o.Comment+"\nUTM import: "+i.Message, 1000, true)
				continue
			}
			item.State = Unsupported
			t.d.Objects = slices.DeleteFunc(t.d.Objects, func(x model.Object) bool { return x.ID == i.Object })
		}
		if !again {
			return
		}
	}
	t.plan.Issues, _ = t.d.Validate().(model.Issues)
}

// exposed finds the rules that forbade something and do not any more, and those that allow after them.
func (t *translator) exposed() {
	if t.opt.Off {
		return
	}
	var allows []int
	for i := len(t.plan.Items) - 1; i >= 0; i-- {
		x := t.plan.Items[i]
		if x.Kind != "packetfilter/packetfilter" || x.Position == 0 {
			continue
		}
		o := t.b.objects[x.Ref]
		switch {
		case o.text("action") == "accept":
			if x.Enabled {
				allows = append(allows, x.Position)
			}
		case o.on("status") && !x.Enabled && x.State != NotNeeded && len(allows) > 0:
			after := slices.Clone(allows)
			slices.Sort(after)
			t.plan.Exposed = append(t.plan.Exposed, Exposed{x.Position, after})
		}
	}
	slices.Reverse(t.plan.Exposed)
}

// sentence says what a rule is about.
func (t *translator) sentence(data any) string {
	names := func(ids ...model.ID) string {
		var out []string
		for i, id := range ids {
			if i == 4 {
				out = append(out, fmt.Sprintf("+%d", len(ids)-i))
				break
			}
			if id != "" {
				out = append(out, t.label(id))
			}
		}
		return strings.Join(out, ", ")
	}
	switch x := data.(type) {
	case *model.Rule:
		return names(x.Sources...) + " → " + names(x.Services...) + " → " + names(x.Destinations...)
	case *model.NAT:
		return names(x.Source) + " → " + names(x.Service) + " → " + names(x.Destination) + " ⇒ " + names(x.NewSource, x.NewDestination, x.NewService, x.MapTo)
	case *model.Masquerading:
		return names(x.Network) + " → " + names(x.Interface)
	case *model.Route:
		return names(x.Network) + " → " + names(x.Gateway, x.Interface)
	}
	return ""
}
