package utmimport

import (
	"cmp"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/netip"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"brickgate/internal/model"
)

// Options are what the administrator decides.
type Options struct {
	Interfaces bool                `json:"interfaces"` // with interfaces and routes
	Cards      map[string]string   `json:"cards"`      // card of the UTM: the one here
	Links      map[string]model.ID `json:"links"`      // interface of the UTM: the one here, when they are not imported
	Off        bool                `json:"off"`        // every rule arrives disabled
	Choices    map[string]Choice   `json:"choices"`    // for the conflicts
}

// Choice answers a conflict: keep, replace, or rename to Name.
type Choice struct {
	Do   string `json:"do"`
	Name string `json:"name,omitempty"`
}

// The states of an Item.
const (
	Imported    = "imported"
	Existing    = "existing"    // the one that is here is used
	Incomplete  = "incomplete"  // something of it is missing; a rule is disabled
	Unsupported = "unsupported" // it is not here
	NotNeeded   = "not_needed"
)

// Item is what became of one object of the UTM.
type Item struct {
	Ref      string   `json:"ref"`
	Kind     string   `json:"kind"` // of the UTM
	Name     string   `json:"name"`
	Detail   string   `json:"detail,omitempty"`
	State    string   `json:"state"`
	Enabled  bool     `json:"enabled"`
	Position int      `json:"position,omitempty"` // from 1, of what has an order
	Notes    []string `json:"notes,omitempty"`
}

// Conflict is a name, or a card, that something else has.
type Conflict struct {
	Ref      string   `json:"ref"`
	Kind     string   `json:"kind"`
	Name     string   `json:"name"`
	Detail   string   `json:"detail"`
	Existing string   `json:"existing"`
	Options  []string `json:"options"`
	Suggest  Choice   `json:"suggest"`
	Decided  bool     `json:"decided"`
}

// Card and Interface are what the administrator maps.
type Card struct {
	Ref      string `json:"ref"`
	Name     string `json:"name"`
	Hardware string `json:"hardware"`
	Device   string `json:"device"`
}
type Interface struct {
	Ref    string   `json:"ref"`
	Name   string   `json:"name"`
	Detail string   `json:"detail"`
	Link   model.ID `json:"link"`
}

// Exposed is a rule that forbids and does not work, with the positions of the rules that allow after it.
type Exposed struct {
	Position int   `json:"position"`
	After    []int `json:"after"`
}

// Plan is an import before it happens, and its report after that.
type Plan struct {
	Version    string         `json:"version"`
	Tested     bool           `json:"tested"`
	Taken      int64          `json:"taken"` // milliseconds since 1970
	Cards      []Card         `json:"cards"`
	Interfaces []Interface    `json:"interfaces"`
	Items      []Item         `json:"items"`
	Conflicts  []Conflict     `json:"conflicts"`
	Exposed    []Exposed      `json:"exposed"`
	Others     map[string]int `json:"others"` // objects of other parts of the UTM, by class
	Issues     model.Issues   `json:"issues"`

	doc *model.Document
}

// Ready says whether nothing is left to decide.
func (p *Plan) Ready() bool {
	return p.Issues == nil && !slices.ContainsFunc(p.Conflicts, func(c Conflict) bool { return !c.Decided })
}

// Document is the configuration with what was imported.
func (p *Plan) Document() *model.Document { return p.doc }

// found is what a reference of the UTM became.
type found struct {
	id   model.ID // empty: nothing here
	gap  bool     // it does not mean the same as there
	item int      // its place in the items; -1 without one
}

type translator struct {
	b       *Backup
	opt     Options
	d       *model.Document
	plan    *Plan
	done    map[string]found
	open    map[string]bool // being translated, to end at a group in itself
	names   map[string]model.ID
	before  map[model.ID]bool // were here before
	links   map[string]model.ID
	own     map[string]model.ID     // automatic definitions of interfaces
	holes   map[string]model.ID     // empty groups in the place of what is not supported
	made    map[model.ID]int        // rules that were made: the item
	taken   map[model.ID]bool       // rules of before that an imported one is equal to
	address map[netip.Addr]model.ID // of the firewall itself
}

// Translate gives the configuration d with the backup in it. Neither is changed.
func Translate(b *Backup, d *model.Document, opt Options) *Plan {
	t := &translator{b: b, opt: opt, d: d.Clone(), done: map[string]found{}, open: map[string]bool{}, names: map[string]model.ID{}, before: map[model.ID]bool{},
		links: map[string]model.ID{}, own: map[string]model.ID{}, holes: map[string]model.ID{}, made: map[model.ID]int{}, taken: map[model.ID]bool{}, address: map[netip.Addr]model.ID{}}
	t.plan = &Plan{Version: b.version, Tested: strings.HasPrefix(b.version, "9.509") || strings.HasPrefix(b.version, "9.720"), Taken: max(b.taken.UnixMilli(), 0), Others: b.others, doc: t.d,
		Cards: []Card{}, Interfaces: []Interface{}, Items: []Item{}, Conflicts: []Conflict{}, Exposed: []Exposed{}}
	for _, o := range append(model.Predefined(), t.d.Objects...) {
		t.before[o.ID] = true
		if c := class(o.Kind); c != "" {
			t.names[key(c, o.Name)] = o.ID
		}
	}
	t.interfaces()
	for _, a := range t.d.Automatics() {
		t.names[key("network", a.Name)] = a.ID
	}
	for _, o := range t.d.Objects {
		if n, ok := o.Data.(*model.Interface); ok {
			for _, a := range []netip.Addr{n.IPv4.Address.Addr(), n.IPv6.Address.Addr()} {
				if a.IsValid() {
					t.address[a] = o.ID + ":address"
				}
			}
			for _, e := range n.Additional {
				t.address[e.Address.Addr()] = o.ID + ":address:" + e.ID
			}
		}
	}
	for _, ref := range b.refs {
		switch c, _, _ := strings.Cut(b.objects[ref].kind, "/"); c {
		case "network", "service", "time":
			if !b.objects[ref].hidden {
				t.definition(ref)
			}
		}
	}
	t.ordered("packetfilter/packetfilter", b.rules, t.rule)
	t.ordered("packetfilter/nat packetfilter/1to1nat", b.nat, t.nat)
	t.ordered("packetfilter/masq", b.masq, t.masquerading)
	t.ordered("route/static", b.routes, t.route)
	if b.policies > 0 {
		t.plan.Others["policy route"] = b.policies
	}
	t.settle()
	t.exposed()
	return t.plan
}

func class(k model.Kind) string {
	switch k {
	case "host", "network", "range", "dns_host", "dns_group", "network_group":
		return "network"
	case "service", "service_group":
		return "service"
	case "time_period":
		return "time"
	case "interface":
		return "interface"
	}
	return ""
}

func key(class, name string) string { return class + "/" + strings.ToLower(name) }

func newID() model.ID { return model.ID(strings.ToLower(rand.Text())) }

// line makes a text fit for a name or, with breaks, for a comment.
func line(s string, most int, breaks bool) string {
	s = strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && (r != '\n' || !breaks) {
			return ' '
		}
		return r
	}, s))
	for len(s) > most {
		r := []rune(s)
		s = strings.TrimSpace(string(r[:len(r)-1]))
	}
	return s
}

func (t *translator) add(ref string, o *object, state, detail string, notes ...string) int {
	t.plan.Items = append(t.plan.Items, Item{Ref: ref, Kind: o.kind, Name: line(o.text("name"), 200, false), Detail: detail, State: state, Notes: notes})
	return len(t.plan.Items) - 1
}

func (t *translator) name(ref string) string {
	if o := t.b.objects[ref]; o != nil && o.text("name") != "" {
		return line(o.text("name"), 100, false)
	}
	return "?"
}

// conflict records one and gives the decision, if there is one that is possible.
func (t *translator) conflict(ref string, o *object, detail, existing string, suggest Choice, options ...string) Choice {
	c := t.opt.Choices[ref]
	ok := slices.Contains(options, c.Do) && (c.Do != "rename" || c.Name != "" && line(c.Name, 100, false) == c.Name)
	t.plan.Conflicts = append(t.plan.Conflicts, Conflict{Ref: ref, Kind: o.kind, Name: t.name(ref), Detail: detail, Existing: existing, Options: options, Suggest: suggest, Decided: ok})
	if !ok {
		return Choice{}
	}
	return c
}

// free is a name that nobody has.
func (t *translator) free(class, name string) string {
	for n := 1; ; n++ {
		end := " (UTM)"
		if n > 1 {
			end = fmt.Sprintf(" (UTM %d)", n)
		}
		if try := line(name, 100-len(end), false) + end; t.names[key(class, try)] == "" {
			return try
		}
	}
}

func (t *translator) label(id model.ID) string {
	for _, a := range t.d.Automatics() {
		if a.ID == id {
			return a.Name
		}
	}
	for _, o := range append(model.Predefined(), t.d.Objects...) {
		if o.ID == id {
			return o.Name
		}
	}
	return "?"
}

func (t *translator) object(id model.ID) *model.Object {
	for i := range t.d.Objects {
		if t.d.Objects[i].ID == id {
			return &t.d.Objects[i]
		}
	}
	for _, o := range model.Predefined() {
		if o.ID == id {
			return &o
		}
	}
	return nil
}

// same compares what two objects mean. The order in a group means nothing.
func same(a, b any) bool {
	sorted := func(x any) any {
		switch g := x.(type) {
		case *model.NetworkGroup:
			m := slices.Clone(g.Members)
			slices.Sort(m)
			return m
		case *model.ServiceGroup:
			m := slices.Clone(g.Members)
			slices.Sort(m)
			return m
		}
		return x
	}
	return reflect.TypeOf(a) == reflect.TypeOf(b) && reflect.DeepEqual(sorted(a), sorted(b))
}

// put brings a definition in, or finds the one that means the same.
func (t *translator) put(ref string, o *object, kind model.Kind, data any, notes []string) found {
	c, detail := class(kind), t.describe(data)
	name := line(o.text("name"), 100, false)
	state := Imported
	if len(notes) > 0 {
		state = Incomplete
	}
	if kind == "service" && state == Imported {
		for _, p := range model.Predefined() {
			if same(p.Data, data) {
				return found{p.ID, false, t.add(ref, o, Existing, detail, fmt.Sprintf("it is the predefined service %q", p.Name))}
			}
		}
	}
	if issues := alone(kind, data); issues != nil {
		return found{"", true, t.add(ref, o, Unsupported, detail, issues...)}
	}
	if name == "" {
		name = t.free(c, "?")
	}
	if name != o.text("name") {
		notes = append(notes, "its name was changed to fit")
	}
	if id := t.names[key(c, name)]; id != "" {
		here := t.object(id)
		if here != nil && here.Kind == kind && same(here.Data, data) {
			return found{id, state == Incomplete, t.add(ref, o, kept(state), detail, notes...)}
		}
		for _, x := range t.d.Objects { // an earlier import gave it another name
			if t.before[x.ID] && x.Kind == kind && strings.HasPrefix(strings.ToLower(x.Name), strings.ToLower(name)) && same(x.Data, data) {
				return found{x.ID, state == Incomplete, t.add(ref, o, kept(state), detail, append(notes, fmt.Sprintf("it is %q", x.Name))...)}
			}
		}
		options := []string{"rename"}
		if t.before[id] {
			options = append(options, "keep")
			if here != nil && here.Kind == kind && !strings.Contains(string(id), ":") {
				options = append(options, "replace")
			}
		}
		had := t.label(id)
		if here != nil {
			had += ": " + t.describe(here.Data)
		}
		choice := t.conflict(ref, o, detail, had, Choice{"rename", t.free(c, name)}, options...)
		switch choice.Do {
		case "keep":
			return found{id, false, t.add(ref, o, Existing, detail, "the one that was here is kept")}
		case "replace":
			here.Data, here.Comment = data, line(o.text("comment"), 1000, true)
			return found{id, state == Incomplete, t.add(ref, o, state, detail, append(notes, "it replaces the one that was here")...)}
		case "rename":
			name = choice.Name
			if t.names[key(c, name)] != "" {
				t.plan.Conflicts[len(t.plan.Conflicts)-1].Decided = false
				name = t.free(c, name)
			}
		default:
			name = t.free(c, name)
		}
	}
	if name != line(o.text("name"), 100, false) {
		notes = append(notes, fmt.Sprintf("here it is called %q", name))
	}
	id := newID()
	t.d.Objects = append(t.d.Objects, model.Object{ID: id, Kind: kind, Name: name, Comment: line(o.text("comment"), 1000, true), Data: data})
	t.names[key(c, name)] = id
	return found{id, state == Incomplete, t.add(ref, o, state, detail, notes...)}
}

// kept is the state of something that uses what is here already.
func kept(state string) string {
	if state == Incomplete {
		return state
	}
	return Existing
}

// alone validates a definition by itself. Its references are not looked at here.
func alone(kind model.Kind, data any) (out []string) {
	b, _ := json.Marshal(data)
	var plain map[string]any
	_ = json.Unmarshal(b, &plain)
	delete(plain, "interface")
	if _, group := plain["members"]; group {
		return nil
	}
	b, _ = json.Marshal(map[string]any{"id": "one", "kind": kind, "name": "one", "data": plain})
	var o model.Object
	if err := json.Unmarshal(b, &o); err != nil {
		return []string{"it has a value that is not understood"}
	}
	d := model.NewDocument()
	d.Objects = append(d.Objects, o)
	issues, _ := d.Validate().(model.Issues)
	for _, i := range issues {
		if i.Object == "one" {
			out = append(out, i.Message)
		}
	}
	return
}

// bind finds the interface of a definition.
func (t *translator) bind(o *object, notes *[]string) model.ID {
	ref := o.text("interface")
	if ref == "" {
		return ""
	}
	id := t.links[ref]
	if id == "" {
		*notes = append(*notes, fmt.Sprintf("it was bound to the interface %q, which is not here", t.name(ref)))
	}
	return id
}

func (o *object) address(field string, notes *[]string) netip.Addr {
	s := o.text(field)
	a, err := netip.ParseAddr(s)
	if s != "" && err != nil {
		*notes = append(*notes, "it has an address that is not understood")
	}
	return a
}

func (o *object) prefix(address, mask string, notes *[]string) netip.Prefix {
	a := o.address(address, notes)
	n, ok := o.number(mask)
	if !a.IsValid() {
		return netip.Prefix{}
	}
	p, err := a.Prefix(n)
	if !ok || err != nil {
		*notes = append(*notes, "it has an address that is not understood")
		return netip.Prefix{}
	}
	return p
}

func (o *object) ports(low, high string, notes *[]string) model.Ports {
	a, ok1 := o.number(low)
	b, ok2 := o.number(high)
	if !ok1 || !ok2 || a < 0 || b < a || b > 65535 {
		*notes = append(*notes, "it has a port that is not understood")
		return model.Ports{}
	}
	if a <= 1 && b == 65535 {
		return model.Ports{}
	}
	return model.Ports{From: uint16(a), To: uint16(b)}
}

// definition translates one of a network, a service or a time, and what it uses.
func (t *translator) definition(ref string) found {
	if f, ok := t.done[ref]; ok {
		return f
	}
	o := t.b.objects[ref]
	if o == nil || t.open[ref] {
		return found{gap: true, item: -1}
	}
	t.open[ref] = true
	f := t.translate(ref, o)
	delete(t.open, ref)
	t.done[ref] = f
	return f
}

func (t *translator) translate(ref string, o *object) found {
	var notes []string
	if len(o.unknown) > 0 {
		notes = append(notes, "it has settings that are not known: "+strings.Join(o.unknown, ", "))
	}
	_, kind, _ := strings.Cut(o.kind, "/")
	switch o.kind {
	case "network/interface_address", "network/interface_network", "network/interface_broadcast":
		if id := t.own[ref]; id != "" {
			return found{id, false, t.add(ref, o, NotNeeded, "", "every interface here has it")}
		}
		return found{"", true, t.add(ref, o, Unsupported, "", "its interface is not here")}
	case "network/any":
		v4, v6 := o.text("address") != "", o.text("address6") != ""
		if v4 && v6 && o.text("interface") == "" && notes == nil {
			return found{model.Any, false, t.add(ref, o, Existing, "")}
		}
		x := &model.Network{Interface: t.bind(o, &notes)}
		if v4 {
			x.IPv4 = netip.MustParsePrefix("0.0.0.0/0")
		}
		if v6 {
			x.IPv6 = netip.MustParsePrefix("::/0")
		}
		return t.put(ref, o, "network", x, notes)
	case "network/host":
		x := &model.Host{IPv4: o.address("address", &notes), IPv6: o.address("address6", &notes), Interface: t.bind(o, &notes)}
		if a4, a6 := t.address[x.IPv4], t.address[x.IPv6]; a4 != "" || a6 != "" {
			if (a4 == "" || !x.IPv6.IsValid()) && (a6 == "" || !x.IPv4.IsValid()) {
				id := cmp.Or(a4, a6)
				// the automatic definition may have an address of the other family too
				if own := t.families(id); !own {
					return found{id, false, t.add(ref, o, Existing, t.describe(x), fmt.Sprintf("it is %q", t.label(id)))}
				}
			}
			return found{"", true, t.add(ref, o, Unsupported, t.describe(x), "it has an address of the firewall itself")}
		}
		return t.put(ref, o, "host", x, notes)
	case "network/network":
		return t.put(ref, o, "network", &model.Network{IPv4: o.prefix("address", "netmask", &notes), IPv6: o.prefix("address6", "netmask6", &notes), Interface: t.bind(o, &notes)}, notes)
	case "network/range":
		return t.put(ref, o, "range", &model.Range{IPv4From: o.address("from", &notes), IPv4To: o.address("to", &notes),
			IPv6From: o.address("from6", &notes), IPv6To: o.address("to6", &notes), Interface: t.bind(o, &notes)}, notes)
	case "network/dns_host":
		return t.put(ref, o, "dns_host", &model.DNSHost{Hostname: strings.TrimSuffix(o.text("hostname"), "."), Interface: t.bind(o, &notes)}, notes)
	case "network/dns_group":
		return t.put(ref, o, "dns_group", &model.DNSGroup{Hostname: strings.TrimSuffix(o.text("hostname"), "."), Interface: t.bind(o, &notes)}, notes)
	case "network/group", "service/group":
		members := []model.ID{}
		for _, m := range o.list("members") {
			f := t.definition(m)
			if f.gap {
				notes = append(notes, fmt.Sprintf("its member %q was not imported completely", t.name(m)))
			}
			if f.id != "" && !slices.Contains(members, f.id) {
				members = append(members, f.id)
			}
		}
		if o.kind == "service/group" {
			return t.put(ref, o, "service_group", &model.ServiceGroup{Members: members}, notes)
		}
		return t.put(ref, o, "network_group", &model.NetworkGroup{Members: members}, notes)
	case "service/any":
		return found{model.AnyService, false, t.add(ref, o, Existing, "")}
	case "service/tcp", "service/udp", "service/tcpudp":
		if kind == "tcpudp" {
			kind = "tcp_udp"
		}
		return t.put(ref, o, "service", &model.Service{Protocol: kind, Source: o.ports("src_low", "src_high", &notes), Destination: o.ports("dst_low", "dst_high", &notes)}, notes)
	case "service/icmp", "service/icmpv6":
		x := &model.Service{Protocol: kind}
		for field, to := range map[string]**uint8{"type": &x.Type, "code": &x.Code} {
			if n, ok := o.number(field); ok && n >= 0 && n <= 255 {
				b := uint8(n)
				*to = &b
			} else {
				notes = append(notes, "its type or code is not understood")
			}
		}
		if x.Type == nil {
			x.Code = nil
		}
		return t.put(ref, o, "service", x, notes)
	case "service/ip":
		n, _ := o.number("proto")
		if n < 1 || n > 255 {
			return found{"", true, t.add(ref, o, Unsupported, "", "it has a protocol that is not understood")}
		}
		return t.put(ref, o, "service", &model.Service{Protocol: "ip", Number: uint8(n)}, notes)
	case "time/recurring":
		x := &model.TimePeriod{Type: model.PeriodRecurring, From: short(o.text("start_time")), To: short(o.text("end_time"))}
		for _, d := range o.list("weekdays") {
			x.Weekdays = append(x.Weekdays, strings.ToLower(d))
		}
		return t.put(ref, o, "time_period", x, notes)
	case "time/single":
		x := &model.TimePeriod{Type: model.PeriodSingle}
		for _, end := range []struct {
			to   *string
			name string
		}{{&x.Start, "start"}, {&x.End, "end"}} {
			at := o.text(end.name+"_date") + "T" + short(o.text(end.name+"_time"))
			if _, err := time.Parse("2006-01-02T15:04", at); err != nil {
				return found{"", true, t.add(ref, o, Unsupported, "", "its dates are written in a form that is not known")}
			}
			*end.to = at
		}
		return t.put(ref, o, "time_period", x, notes)
	}
	return found{"", true, t.add(ref, o, Unsupported, "", "this kind of object does not exist here")}
}

// families tells whether the automatic definition has addresses of both families.
func (t *translator) families(id model.ID) bool {
	owner, _, extra, _ := id.Own()
	n, ok := t.object(owner).Data.(*model.Interface)
	return ok && extra == "" && n.IPv4.Mode != model.ModeOff && n.IPv6.Mode != model.ModeOff
}

// short leaves out seconds that are zero: 08:00:00.
func short(s string) string {
	if len(s) == 8 {
		return strings.TrimSuffix(s, ":00")
	}
	return s
}

// hole is an empty group in the place of something that is not here, so that a disabled rule shows what it lost.
func (t *translator) hole(ref, class string) model.ID {
	if id := t.holes[ref]; id != "" {
		return id
	}
	name := t.name(ref)
	if t.names[key(class, name)] != "" || name == "?" {
		name = t.free(class, name)
	}
	kind, what := "", ""
	if o := t.b.objects[ref]; o != nil {
		what = " (" + o.kind + ")"
	}
	var data any = &model.NetworkGroup{Members: []model.ID{}}
	if kind = "network_group"; class == "service" {
		kind, data = "service_group", &model.ServiceGroup{Members: []model.ID{}}
	}
	comment := "Empty: the one of the UTM was not imported" + what
	// one of an earlier import
	for _, o := range t.d.Objects {
		if t.before[o.ID] && o.Comment == comment && same(o.Data, data) && strings.EqualFold(strings.TrimSuffix(o.Name, " (UTM)"), t.name(ref)) {
			t.holes[ref] = o.ID
			return o.ID
		}
	}
	id := newID()
	t.d.Objects = append(t.d.Objects, model.Object{ID: id, Kind: model.Kind(kind), Name: name, Comment: comment, Data: data})
	t.names[key(class, name)], t.holes[ref] = id, id
	return id
}

func (t *translator) describe(data any) string {
	var out []string
	add := func(v fmt.Stringer, ok bool) {
		if ok {
			out = append(out, v.String())
		}
	}
	names := func(ids []model.ID) {
		for i, id := range ids {
			if i == 5 {
				out = append(out, fmt.Sprintf("+%d", len(ids)-i))
				break
			}
			out = append(out, t.label(id))
		}
	}
	switch x := data.(type) {
	case *model.Host:
		add(x.IPv4, x.IPv4.IsValid())
		add(x.IPv6, x.IPv6.IsValid())
	case *model.Network:
		add(x.IPv4, x.IPv4.IsValid())
		add(x.IPv6, x.IPv6.IsValid())
	case *model.Range:
		if x.IPv4From.IsValid() {
			out = append(out, x.IPv4From.String()+" - "+x.IPv4To.String())
		}
		if x.IPv6From.IsValid() {
			out = append(out, x.IPv6From.String()+" - "+x.IPv6To.String())
		}
	case *model.DNSHost:
		return line(x.Hostname, 200, false)
	case *model.DNSGroup:
		return line(x.Hostname, 200, false)
	case *model.NetworkGroup:
		names(x.Members)
	case *model.ServiceGroup:
		names(x.Members)
	case *model.Service:
		s := strings.ToUpper(strings.ReplaceAll(x.Protocol, "_", "/"))
		if x.Number != 0 {
			s += " " + strconv.Itoa(int(x.Number))
		}
		if p, _ := x.Destination.MarshalText(); len(p) > 0 {
			s += " " + string(p)
		}
		return s
	case *model.TimePeriod:
		if x.Type == model.PeriodSingle {
			return strings.Replace(x.Start, "T", " ", 1) + " - " + strings.Replace(x.End, "T", " ", 1)
		}
		return strings.Join(x.Weekdays, " ") + " " + x.From + " - " + x.To
	case *model.Interface:
		out = append(out, x.Link())
		add(x.IPv4.Address, x.IPv4.Address.IsValid())
		add(x.IPv6.Address, x.IPv6.Address.IsValid())
	}
	return strings.Join(out, ", ")
}
