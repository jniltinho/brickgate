package render

import (
	"cmp"
	"fmt"
	"math/bits"
	"net/netip"
	"slices"
	"strings"

	"brickgate/internal/model"
)

// span is a range of addresses, both ends included.
type span struct{ from, to netip.Addr }

// place is what a list of network definitions matches in one family, through one interface.
type place struct {
	v6    bool
	dev   string // bound to this interface; any when empty
	own   bool   // addresses of the firewall itself
	spans []span
	list  string // the set of a published list, in place of spans
}

func prefixSpan(p netip.Prefix) span {
	b := p.Masked().Addr().AsSlice()
	for i := p.Bits(); i < len(b)*8; i++ {
		b[i/8] |= 1 << (7 - i%8)
	}
	last, _ := netip.AddrFromSlice(b)
	return span{p.Masked().Addr(), last}
}

// prefixes covers a span with networks, as few as possible.
func prefixes(s span) (out []netip.Prefix) {
	for from := s.from; from.IsValid() && from.Compare(s.to) <= 0; {
		size := from.BitLen()
		b := from.AsSlice()
		zeros := 0
		for i := len(b) - 1; i >= 0; i-- {
			zeros += bits.TrailingZeros8(b[i])
			if b[i] != 0 {
				break
			}
		}
		n := netip.PrefixFrom(from, size-zeros)
		for prefixSpan(n).to.Compare(s.to) > 0 {
			n = netip.PrefixFrom(from, n.Bits()+1)
		}
		out = append(out, n)
		from = prefixSpan(n).to.Next()
	}
	return out
}

var everything = map[bool]span{
	false: prefixSpan(netip.MustParsePrefix("0.0.0.0/0")),
	true:  prefixSpan(netip.MustParsePrefix("::/0")),
}

// merge sorts the spans and joins those that touch: nft refuses a set with overlaps.
func merge(in []span) []span {
	slices.SortFunc(in, func(a, b span) int { return cmp.Or(a.from.Compare(b.from), a.to.Compare(b.to)) })
	var out []span
	for _, s := range in {
		if n := len(out) - 1; n >= 0 && (s.from.Compare(out[n].to) <= 0 || s.from == out[n].to.Next()) {
			if s.to.Compare(out[n].to) > 0 {
				out[n].to = s.to
			}
			continue
		}
		out = append(out, s)
	}
	return out
}

// addresses of an interface in one family, the primary first. Those of a dynamic interface are facts.
func (r *renderer) addresses(n *model.Interface, v6 bool) []netip.Prefix {
	a := n.IPv4
	if v6 {
		a = n.IPv6
	}
	if a.Mode == model.ModeStatic {
		return []netip.Prefix{a.Address}
	}
	var out []netip.Prefix
	if a.Mode != model.ModeOff {
		for _, p := range r.facts.Addresses[n.Link()] {
			if p.Addr().Is6() == v6 && !p.Addr().IsLinkLocalUnicast() {
				out = append(out, p)
			}
		}
	}
	return out
}

// places resolves definitions. What has no address now (a name never resolved, an interface without a lease) gives
// nothing, so it matches nothing.
func (r *renderer) places(ids ...model.ID) []place {
	type key struct {
		v6  bool
		dev string
		own bool
		set string
	}
	found := map[key][]span{}
	add := func(dev string, own bool, spans ...span) {
		for _, s := range spans {
			if s.from.IsValid() && s.to.IsValid() {
				k := key{s.from.Is6(), dev, own, ""}
				found[k] = append(found[k], s)
			}
		}
	}
	host := func(a netip.Addr) span { return span{a, a} }
	for _, id := range r.index.Flatten(ids...) {
		if id == model.Any {
			add("", false, everything[false], everything[true])
			continue
		}
		if id == model.Internet {
			for v6, all := range everything {
				for _, dev := range r.gateway[v6] {
					add(dev, false, all)
				}
			}
			continue
		}
		if id.IsAccount() {
			for _, a := range r.facts.Accounts[id] {
				add(r.deviceOf(a), false, host(a))
			}
			continue
		}
		if owner, part, extra, ok := id.Own(); ok {
			n := r.index[owner].Data.(*model.Interface)
			if !n.Enabled {
				continue
			}
			for _, x := range n.Additional {
				if part == "address" && extra != "" && x.ID == extra {
					add("", true, host(x.Address.Addr()))
				}
			}
			for _, v6 := range []bool{false, true} {
				as := r.addresses(n, v6)
				if extra != "" || len(as) == 0 {
					continue
				}
				switch p := as[0]; {
				case part == "address":
					add("", true, host(p.Addr()))
				case part == "network":
					add("", false, prefixSpan(p))
				case part == "broadcast" && !v6 && p.Bits() < 31:
					add("", true, host(prefixSpan(p).to))
				}
			}
			continue
		}
		dev := func(i model.ID) string {
			if o := r.index[i]; o != nil {
				return o.Data.(*model.Interface).Link()
			}
			return ""
		}
		switch x := r.index[id].Data.(type) {
		case *model.Host:
			add(dev(x.Interface), false, host(x.IPv4), host(x.IPv6))
		case *model.Network:
			for _, p := range []netip.Prefix{x.IPv4, x.IPv6} {
				if p.IsValid() {
					add(dev(x.Interface), false, prefixSpan(p))
				}
			}
		case *model.Range:
			add(dev(x.Interface), false, span{x.IPv4From, x.IPv4To}, span{x.IPv6From, x.IPv6To})
		case *model.DNSHost: // one address of each family
			for _, v6 := range []bool{false, true} {
				if i := slices.IndexFunc(r.facts.Names[x.Hostname], func(a netip.Addr) bool { return a.Is6() == v6 }); i >= 0 {
					add(dev(x.Interface), false, host(r.facts.Names[x.Hostname][i]))
				}
			}
		case *model.AddressList:
			if x.Source() == "" {
				kept, _ := split(x.Networks, r.guard())
				add("", false, kept...)
				continue
			}
			for _, v6 := range []bool{false, true} {
				found[key{v6, "", false, SetName(x.Source(), v6)}] = nil
			}
		case *model.DNSGroup:
			for _, a := range r.facts.Names[x.Hostname] {
				add(dev(x.Interface), false, host(a))
			}
		}
	}
	var out []place
	for k, spans := range found {
		out = append(out, place{k.v6, k.dev, k.own, merge(spans), k.set})
	}
	slices.SortFunc(out, func(a, b place) int {
		return cmp.Compare(fmt.Sprint(a.v6, a.own, a.dev, a.list), fmt.Sprint(b.v6, b.own, b.dev, b.list))
	})
	return out
}

func only(ps []place, keep func(place) bool) []place {
	return slices.DeleteFunc(slices.Clone(ps), func(p place) bool { return !keep(p) })
}

// one is the address of a definition that has exactly one in the family.
func (r *renderer) one(id model.ID, v6 bool) (netip.Addr, bool) {
	for _, p := range r.places(id) {
		if p.v6 == v6 && len(p.spans) == 1 && p.spans[0].from == p.spans[0].to {
			return p.spans[0].from, true
		}
	}
	return netip.Addr{}, false
}

var ipWord = map[bool]string{false: "ip", true: "ip6"}

// inlineSet is how many ranges a rule carries itself; longer lists become a named set that rules share.
const inlineSet = 8

// address matches the source ("saddr") or destination ("daddr") of a packet; nothing to say when it is every address.
func (r *renderer) address(which string, p place) string {
	if p.list != "" {
		if r.sets[p.list] == "" {
			r.sets[p.list] = p.list
			fmt.Fprintf(&r.head, "\tset %s {\n\t\ttype ipv%s_addr\n\t\tflags interval\n\t}\n", p.list, map[bool]string{false: "4", true: "6"}[p.v6])
		}
		return ipWord[p.v6] + " " + which + " @" + p.list
	}
	if slices.Equal(p.spans, []span{everything[p.v6]}) {
		return ""
	}
	list := make([]string, len(p.spans))
	for i, s := range p.spans {
		list[i] = s.from.String()
		if s.from != s.to {
			list[i] += "-" + s.to.String()
		}
	}
	text := "{ " + strings.Join(list, ", ") + " }"
	switch {
	case len(list) == 1:
		text = list[0]
	case len(list) > inlineSet:
		name, known := r.sets[text]
		if !known {
			name = fmt.Sprintf("s_%d", len(r.sets)+1)
			r.sets[text] = name
			fmt.Fprintf(&r.head, "\tset %s {\n\t\ttype ipv%s_addr\n\t\tflags interval\n\t\telements = %s\n\t}\n", name, map[bool]string{false: "4", true: "6"}[p.v6], text)
		}
		text = "@" + name
	}
	return ipWord[p.v6] + " " + which + " " + text
}

// traffic is what a list of services matches with one protocol.
type traffic struct {
	proto string // tcp, udp, icmp, icmpv6 or empty
	text  string
}

func (r *renderer) services(ids ...model.ID) []traffic {
	type key struct {
		proto  string
		source model.Ports
	}
	ports := map[key][]model.Ports{}
	var order []key
	var out []traffic
	for _, id := range r.index.Flatten(ids...) {
		s := r.index[id].Data.(*model.Service)
		switch s.Protocol {
		case "any":
			return []traffic{{}}
		case "icmp", "icmpv6":
			text := "meta l4proto " + map[string]string{"icmp": "icmp", "icmpv6": "ipv6-icmp"}[s.Protocol]
			if s.Type != nil {
				text = fmt.Sprintf("%s type %d", s.Protocol, *s.Type)
			}
			if s.Code != nil {
				text += fmt.Sprintf(" %s code %d", s.Protocol, *s.Code)
			}
			out = append(out, traffic{s.Protocol, text})
		case "ip":
			out = append(out, traffic{"", fmt.Sprintf("meta l4proto %d", s.Number)})
		default:
			for _, proto := range []string{"tcp", "udp"} {
				if strings.Contains(s.Protocol, proto) {
					k := key{proto, s.Source}
					if ports[k] == nil {
						order = append(order, k)
					}
					ports[k] = append(ports[k], s.Destination)
				}
			}
		}
	}
	for _, k := range order {
		text := "meta l4proto " + k.proto
		if k.source != (model.Ports{}) {
			text = k.proto + " sport " + portList([]model.Ports{k.source})
		}
		if d := portList(ports[k]); d != "" {
			if k.source == (model.Ports{}) {
				text = ""
			}
			text = strings.TrimSpace(text + " " + k.proto + " dport " + d)
		}
		out = append(out, traffic{k.proto, text})
	}
	return out
}

// portList joins ports as nft writes them; empty when they are all.
func portList(ps []model.Ports) string {
	ps = slices.Clone(ps)
	slices.SortFunc(ps, func(a, b model.Ports) int { return cmp.Or(cmp.Compare(a.From, b.From), cmp.Compare(a.To, b.To)) })
	var joined []model.Ports
	for _, p := range ps {
		if p == (model.Ports{}) {
			return ""
		}
		if n := len(joined) - 1; n >= 0 && int(p.From) <= int(joined[n].To)+1 {
			joined[n].To = max(joined[n].To, p.To)
			continue
		}
		joined = append(joined, p)
	}
	list := make([]string, len(joined))
	for i, p := range joined {
		list[i] = fmt.Sprint(p.From)
		if p.To != p.From {
			list[i] += fmt.Sprint("-", p.To)
		}
	}
	if len(list) == 1 {
		return list[0]
	}
	return "{ " + strings.Join(list, ", ") + " }"
}

// matched is one combination of family, interfaces and protocol of a rule.
type matched struct {
	v6    bool
	proto string
	text  string
}

// combine gives every combination that can exist; a nil list of places leaves that side open.
func (r *renderer) combine(from, to []place, services []traffic) []matched {
	var out []matched
	for _, s := range from {
		for _, d := range to {
			for _, t := range services {
				if s.v6 != d.v6 || t.proto == "icmp" && s.v6 || t.proto == "icmpv6" && !s.v6 {
					continue
				}
				var parts []string
				say := func(p string) {
					if p != "" {
						parts = append(parts, p)
					}
				}
				if s.dev != "" {
					say(fmt.Sprintf("iifname %q", s.dev))
				}
				if d.dev != "" {
					say(fmt.Sprintf("oifname %q", d.dev))
				}
				a, b := r.address("saddr", s), r.address("daddr", d)
				if a == "" && b == "" {
					say("meta nfproto " + map[bool]string{false: "ipv4", true: "ipv6"}[s.v6])
				}
				say(a)
				say(b)
				say(t.text)
				out = append(out, matched{s.v6, t.proto, strings.Join(parts, " ")})
			}
		}
	}
	return out
}

// Within says whether an address belongs to the definitions. It does not see the interface that a definition is bound
// to: that is up to the packet filter.
func Within(d *model.Document, f Facts, a netip.Addr, ids ...model.ID) bool {
	r := &renderer{facts: f, index: d.Index(), gateway: map[bool][]string{}}
	return slices.ContainsFunc(r.places(ids...), func(p place) bool {
		return slices.ContainsFunc(p.spans, func(s span) bool {
			return s.from.Is6() == a.Is6() && s.from.Compare(a) <= 0 && a.Compare(s.to) <= 0
		})
	})
}

// ConsoleAddresses are those of the firewall in the networks that reach the console. When none of its own networks is
// one of them (the administrators are behind a router) all are given.
func ConsoleAddresses(d *model.Document, f Facts) []string {
	r := &renderer{facts: f, index: d.Index(), gateway: map[bool][]string{}}
	from := r.places(r.index["console"].Data.(*model.Console).Networks...)
	var some, all []string
	for _, o := range d.Objects {
		n, ok := o.Data.(*model.Interface)
		if !ok || !n.Enabled {
			continue
		}
		own := append(r.addresses(n, false), r.addresses(n, true)...)
		for _, x := range n.Additional {
			own = append(own, x.Address)
		}
		for _, p := range own {
			near, a := prefixSpan(p), p.Addr().String()
			all = append(all, a)
			if slices.ContainsFunc(from, func(x place) bool {
				return (x.dev == "" || x.dev == n.Link()) && slices.ContainsFunc(x.spans, func(s span) bool {
					return s.from.Is6() == near.from.Is6() && s.from.Compare(near.to) <= 0 && near.from.Compare(s.to) <= 0
				})
			}) {
				some = append(some, a)
			}
		}
	}
	if some == nil {
		return all
	}
	return some
}
