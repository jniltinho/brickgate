// Package render turns the configuration into the files of the system. It does no I/O: the agent gives it the document
// and what only the running system knows, and writes the result.
package render

import (
	"fmt"
	"hash/fnv"
	"maps"
	"net/netip"
	"slices"
	"strings"
	"time"

	"brickgate/internal/model"
)

// Table is the nftables table of the packet filter. Beside it there is only IPSTable; no other one is touched.
const Table = "brickgate"

// None removes the table: the packet filter of a machine that has no configuration.
// Ended refuses to take up again what was open to a network when it lost its tunnel. Without it the kernel takes the next
// packet of such a TCP connection for a new one, and a rule that lets everything out would send it in clear.
func Ended(n netip.Prefix) string {
	v := "4"
	if n.Addr().Is6() {
		v = "6"
	}
	var out strings.Builder
	fmt.Fprintf(&out, "table inet %s_ended {\n", Table)
	for _, x := range []string{"4", "6"} {
		fmt.Fprintf(&out, "\tset net%s { type ipv%s_addr; flags interval; auto-merge; }\n", x, x)
	}
	out.WriteString("}\n")
	for _, hook := range []string{"forward", "output"} {
		fmt.Fprintf(&out, "add chain inet %[1]s_ended %[2]s { type filter hook %[2]s priority filter - 1; }\nflush chain inet %[1]s_ended %[2]s\n", Table, hook)
		for _, x := range [][2]string{{"ip", "4"}, {"ip6", "6"}} {
			fmt.Fprintf(&out, "add rule inet %s_ended %s %s daddr @net%s ct state new tcp flags & (fin | syn | rst | ack) != syn counter drop\n", Table, hook, x[0], x[1])
		}
	}
	fmt.Fprintf(&out, "add element inet %s_ended net%s { %s }\n", Table, v, n.Masked())
	return out.String()
}

const None = "add table inet " + Table + "\ndelete table inet " + Table + "\n"

// LogGroup is the NFLOG group of the firewall log.
const LogGroup = 44

// The connection mark: the translation chosen in prerouting, and the counter of the apply that let the connection in.
const (
	markRule    = 0x00ffffff
	markCounter = 24
)

// Facts are what only the running system knows.
type Facts struct {
	Addresses map[string][]netip.Prefix // of each device, the primary first
	Names     map[string][]netip.Addr   // last answer of the name servers
	Counter   uint8                     // of this apply, from 1
	Accounts  map[model.ID][]netip.Addr // of the VPN: the fixed IPv4 and IPv6 address of each
	Now       time.Time                 // in the time zone of the firewall; only for rules with a period
}

type renderer struct {
	facts   Facts
	index   model.Index
	gateway map[bool][]string // devices with a default gateway, by family (true: IPv6)
	head    strings.Builder   // sets and chains that the others use
	sets    map[string]string
	sinks   map[string]bool
	numbers map[int]bool         // of the translations and of the rules with a limit, in use
	limits  bool                 // the sets of the limits are written
	servers []model.RemoteAccess // on or not, for deviceOf
}

// chain is the text of a chain under construction.
type chain struct{ strings.Builder }

func (c *chain) add(format string, args ...any) { fmt.Fprintf(c, "\t\t"+format+"\n", args...) }

func (c *chain) all(ms []matched, verdict string) {
	for _, m := range ms {
		c.add("%s", strings.TrimSpace(m.text+" "+verdict))
	}
}

// Counters of the table. They begin at zero with each load; what is logged and not written was over the rate.
const (
	CountAllowed = "allowed"
	CountBlocked = "blocked"
	CountLogged  = "logged"
	CountWritten = "written"
)

const logRate = `counter name "logged" limit name "log_rate" counter name "written" log prefix %q group %d snaplen 128`

func logTo(label string) string { return fmt.Sprintf(logRate, label, LogGroup) }

// sink is the verdict of an action. With a log it is a chain of its own: the limit of the log must not limit the verdict.
func (r *renderer) sink(action, label string, log bool) string {
	verdict := map[string]string{"allow": "accept", "drop": `counter name "blocked" drop`, "reject": "goto reject_it"}[action]
	if !log {
		return verdict
	}
	name := action + "_" + strings.ReplaceAll(label, " ", "_")
	if !r.sinks[name] {
		r.sinks[name] = true
		fmt.Fprintf(&r.head, "\tchain %s {\n\t\t%s\n\t\t%s\n\t}\n", name, logTo(action+" "+label), verdict)
	}
	return "goto " + name
}

// limited is a verdict that holds until a source opens more connections per minute than the limit; what is over it is
// dropped and logged. It is a chain, so that all the lines of a rule share one allowance. A source that finds no place in
// the set is let through: who fills it must not close the service to the others.
func (r *renderer) limited(label string, id model.ID, number int, limit uint16, verdict string) string {
	if limit == 0 {
		return verdict
	}
	if !r.limits {
		r.limits = true
		for _, v := range []string{"4", "6"} { // shared by all rules: the kernel reserves the memory of the whole size at once
			fmt.Fprintf(&r.head, "\tset limit%s {\n\t\ttype mark . ipv%s_addr\n\t\tsize 65535\n\t\tflags dynamic,timeout\n\t\ttimeout 2m\n\t}\n", v, v)
		}
	}
	over := r.sink("drop", label+" "+string(id), true)
	fmt.Fprintf(&r.head, "\tchain limit_%s {\n", id)
	for _, x := range [][2]string{{"4", "ip saddr"}, {"6", "ip6 saddr and ffff:ffff:ffff:ffff::"}} { // one computer has a whole /64
		fmt.Fprintf(&r.head, "\t\tmeta l4proto tcp ct state new update @limit%s { %d . %s limit rate over %d/minute burst %d packets } %s\n", x[0], number, x[1], limit, limit, over)
	}
	fmt.Fprintf(&r.head, "\t\t%s\n\t}\n", verdict)
	return "goto limit_" + string(id)
}

// gateways are the devices with a default gateway, by family.
func gateways(d *model.Document) map[bool][]string {
	out := map[bool][]string{}
	for _, o := range d.Objects {
		if n, ok := o.Data.(*model.Interface); ok {
			for _, v6 := range []bool{false, true} {
				if n.Leads(v6) {
					out[v6] = append(out[v6], n.Link())
				}
			}
		}
	}
	return out
}

// Ruleset is the nftables file of a valid configuration: it replaces the table in one transaction. A closed one accepts
// only console and shell and forwards nothing: it is in use while the network changes, and when nothing else loads.
//
// Only parsed addresses, numbers, checked device names and object IDs are written in it, never a text of the user.
func Ruleset(d *model.Document, f Facts, closed bool) string {
	r := &renderer{facts: f, index: d.Index(), gateway: gateways(d), sets: map[string]string{}, sinks: map[string]bool{}, numbers: map[int]bool{}}
	var (
		icmp     = r.index["icmp"].Data.(*model.ICMP)
		advanced = r.index["advanced"].Data.(*model.Advanced)
		system   = r.index["system"].Data.(*model.System)

		raw, access, limited, input, forward, dstnat, srcnat, auto chain
		external, advertised, dhcp4, dhcp6                         []string
	)
	for _, o := range d.Objects {
		if n, ok := o.Data.(*model.Interface); ok && n.Enabled {
			dev := fmt.Sprintf("%q", n.Link())
			if n.Leads(false) || n.Leads(true) {
				external = append(external, dev)
			}
			if n.IPv4.Mode == model.ModeDHCP {
				dhcp4 = append(dhcp4, dev)
			}
			if n.IPv6.Mode == model.ModeDHCP || n.IPv6.Mode == model.ModeAuto {
				dhcp6 = append(dhcp6, dev)
				advertised = append(advertised, dev)
			}
		}
	}
	anywhere := r.places(model.Any)

	// prerouting, before connection tracking
	var away, siteInput, siteForward chain
	r.vpnGuards(d, &raw, &away, &siteInput, &siteForward)
	if advanced.AntiSpoofing {
		raw.add(`iifname "lo" accept`)
		raw.add("ip saddr 0.0.0.0 accept")
		raw.add("ip6 saddr { ::, fe80::/10 } accept")
		other := ""
		if up := metrics(d); len(up) > 1 {
			// what comes through one uplink may be from any host that the best route reaches through another
			var names []string
			for _, name := range slices.Sorted(maps.Keys(up)) {
				names = append(names, fmt.Sprintf("%q", name))
			}
			set := "{ " + strings.Join(names, ", ") + " } "
			raw.add("iifname %sfib saddr oifname != %s%s", set, set, r.sink("drop", "spoofed", true))
			other = "iifname != " + set
		}
		raw.add("%sfib saddr . iif oif 0 %s", other, r.sink("drop", "spoofed", true))
	}

	shell := r.index["shell"].Data.(*model.Shell)
	sshFrom := shell.Networks
	if shell.Off {
		sshFrom = nil
	}
	// console and shell come before every rule and translation of the user
	for _, a := range []struct {
		networks []model.ID
		port     uint16
	}{
		{r.index["console"].Data.(*model.Console).Networks, r.index["console"].Data.(*model.Console).Port},
		{sshFrom, shell.Port},
	} {
		ms := r.combine(r.places(a.networks...), anywhere, []traffic{{"tcp", fmt.Sprintf("tcp dport %d", a.port)}})
		access.all(ms, "accept")
		dstnat.all(ms, "fib daddr type local accept")
	}

	input.add("icmpv6 type { nd-neighbor-solicit, nd-neighbor-advert, nd-router-solicit } ip6 hoplimit 255 accept")
	input.add("icmpv6 type { mld-listener-query, mld-listener-report, mld-listener-done, mld2-listener-report } accept")
	if advertised != nil {
		input.add("iifname { %s } icmpv6 type nd-router-advert ip6 hoplimit 255 accept", strings.Join(advertised, ", "))
	}
	input.add("icmpv6 type nd-router-advert drop") // from a network that must not configure the firewall
	if dhcp4 != nil {
		input.add("iifname { %s } udp sport 67 udp dport 68 accept", strings.Join(dhcp4, ", "))
	}
	if dhcp6 != nil {
		input.add("iifname { %s } ip6 saddr fe80::/10 udp sport 547 udp dport 546 accept", strings.Join(dhcp6, ", "))
	}

	if !closed {
		for _, a := range []struct {
			networks []model.ID
			traffic  []traffic
		}{
			{r.index["dns"].Data.(*model.DNS).Networks, []traffic{{"udp", "udp dport 53"}, {"tcp", "tcp dport 53"}}},
			{r.index["ntp"].Data.(*model.NTP).Networks, []traffic{{"udp", "udp dport 123"}}},
		} {
			input.all(r.combine(r.places(a.networks...), anywhere, a.traffic), "accept")
		}
		for _, o := range d.Objects { // the server reads requests before this; here they would only fill the log
			if x, ok := o.Data.(*model.DHCPServer); ok && x.Enabled {
				input.add("iifname %q udp sport 68 udp dport 67 accept", r.index[x.Interface].Data.(*model.Interface).Link())
			}
		}
		if icmp.AnswerPing {
			input.add("icmp type echo-request accept")
			input.add("icmpv6 type echo-request accept")
		}
		if icmp.ForwardPing {
			inside := ""
			if external != nil {
				inside = "iifname != { " + strings.Join(external, ", ") + " } "
			}
			forward.add("%sicmp type echo-request accept", inside)
			forward.add("%sicmpv6 type echo-request accept", inside)
		}
		if icmp.ForwardOther {
			forward.add("icmp type != echo-request accept")
			forward.add("icmpv6 type != echo-request accept")
		}
		for _, h := range []struct {
			on         bool
			name, port string
		}{{advanced.FTPHelper, "ftp", "tcp dport 21"}, {advanced.TFTPHelper, "tftp", "udp dport 69"}} {
			if h.on {
				fmt.Fprintf(&r.head, "\tct helper %s {\n\t\ttype %q protocol %s\n\t}\n", h.name, h.name, h.port[:3])
				forward.add("%s ct helper set %q", h.port, h.name)
			}
		}

		for _, o := range d.Objects {
			if x, ok := o.Data.(*model.NAT); ok && x.Enabled {
				in := &input
				if x.Limit > 0 {
					in = &limited // before what the services of the firewall accept, which would not count it
				}
				r.nat(o.ID, x, r.number(o.ID), &dstnat, &srcnat, in, &forward, &auto)
			}
		}
		for _, o := range d.Objects {
			if x, ok := o.Data.(*model.Masquerading); ok && x.Enabled {
				r.masquerading(x, &srcnat)
			}
		}
		// what is hidden behind one uplink is hidden behind the one that takes over; the rules for that one come before
		for _, o := range d.Objects {
			if x, ok := o.Data.(*model.Masquerading); ok && x.Enabled && x.Address == "" && slices.Contains(d.Uplinks(), x.Interface) {
				for _, id := range d.Uplinks() {
					if id != x.Interface {
						other := *x
						other.Interface = id
						r.masquerading(&other, &srcnat)
					}
				}
			}
		}
		forward.add("jump translated")
		for _, o := range d.Objects {
			x, ok := o.Data.(*model.Rule)
			if !ok || !x.Enabled {
				continue
			}
			when, ever := r.when(x.Period)
			if !ever {
				continue
			}
			from, to, services := r.places(x.Sources...), r.places(x.Destinations...), r.services(x.Services...)
			verdict := r.sink(x.Action, "rule "+string(o.ID), x.Log)
			if x.Limit > 0 {
				verdict = r.limited("rule", o.ID, r.number(o.ID), x.Limit, verdict)
			}
			verdict = when + verdict
			forward.all(r.combine(from, only(to, func(p place) bool { return !p.own }), services), verdict)
			// to open a port of the firewall its address must be named; to close it is enough to include it
			input.all(r.combine(from, only(to, func(p place) bool { return p.own || x.Action != "allow" && p.dev == "" }), services), verdict)
		}
		input.WriteString(siteInput.String())
		forward.WriteString(siteForward.String())
		r.remoteRules(d, &input, &forward)
	}
	if !advanced.LogBroadcasts {
		input.add("fib daddr type { broadcast, multicast } drop")
	}
	last := r.sink("drop", "default", true)

	var out strings.Builder
	fmt.Fprintf(&out, "add table inet %s\ndelete table inet %s\ntable inet %s {\n", Table, Table, Table)
	out.WriteString("\tlimit log_rate {\n\t\trate 200/second burst 500 packets\n\t}\n")
	for _, name := range []string{CountAllowed, CountBlocked, CountLogged, CountWritten} {
		fmt.Fprintf(&out, "\tcounter %s {\n\t}\n", name)
	}
	out.WriteString("\tchain reject_it {\n\t\tcounter name \"blocked\"\n\t\tmeta l4proto tcp reject with tcp reset\n\t\treject with icmpx admin-prohibited\n\t}\n")

	// what every packet meets first, both to the firewall and through it
	var first chain
	if !system.IPv6 {
		first.add(`iifname != "lo" meta nfproto ipv6 drop`)
	}
	first.add("ct state established,related accept")
	if advanced.BlockInvalid {
		first.add("ct state invalid %s", r.sink("drop", "invalid", true))
	}
	out.WriteString(r.head.String())

	hook := func(name, kind, hook, priority, policy string, body ...string) {
		fmt.Fprintf(&out, "\tchain c_%s {\n\t\ttype %s hook %s priority %s; policy %s;\n%s\t}\n", name, kind, hook, priority, policy, strings.Join(body, ""))
	}
	fmt.Fprintf(&out, "\tchain translated {\n%s\t}\n", auto.String())
	hook("raw", "filter", "prerouting", "raw", "accept", raw.String())
	// a repeated first packet is still new, so a mark that is there stays
	hook("mark", "filter", "prerouting", "mangle", "accept", fmt.Sprintf("\t\tct state new ct mark 0 ct mark set 0x%08x\n", uint32(f.Counter)<<markCounter))
	if s := segments(d); s != "" && !closed {
		hook("segments", "filter", "forward", "mangle", "accept", s)
	}
	hook("dstnat", "nat", "prerouting", "dstnat", "accept", dstnat.String())
	hook("input", "filter", "input", "filter", "drop", "\t\tiifname \"lo\" accept\n", first.String(), access.String(), limited.String(), input.String(), "\t\t"+last+"\n")
	if closed {
		hook("forward", "filter", "forward", "filter", "drop") // not even what is established: its way may be another one
	} else {
		hook("forward", "filter", "forward", "filter", "drop", away.String(), first.String(), forward.String(), "\t\t"+last+"\n")
	}
	if s := away.String(); s != "" { // the answers of the firewall itself; what it says to itself goes by lo
		hook("output", "filter", "output", "filter", "accept", "\t\toifname \"lo\" accept\n", s)
	}
	// what gets here was accepted before
	hook("allowed_in", "filter", "input", "10", "accept", "\t\tiifname != \"lo\" counter name \"allowed\"\n")
	hook("allowed", "filter", "forward", "10", "accept", "\t\tcounter name \"allowed\"\n")
	// the firewall's own connections are not translated
	hook("srcnat", "nat", "postrouting", "srcnat", "accept", "\t\tfib saddr type local accept\n", srcnat.String())
	out.WriteString("}\n")
	return out.String()
}

// when is the match of a period, and whether it holds at all in the next days. It has instants, because nftables knows no
// time zones: it turns an hour of the day into UTC when it loads, and a day of the week not at all.
func (r *renderer) when(period model.ID) (match string, ever bool) {
	if period == "" {
		return "", true
	}
	var spans []string
	for _, m := range r.index[period].Data.(*model.TimePeriod).Occurrences(r.facts.Now) {
		spans = append(spans, fmt.Sprintf("%d-%d", m.From.Unix(), m.To.Unix()))
	}
	return "meta time { " + strings.Join(spans, ", ") + " } ", spans != nil
}

// number identifies a translation in the connection mark. It comes from the ID, not from the position: a connection that
// is still new when the rules are replaced must not be taken for one of another translation.
func (r *renderer) number(id model.ID) int {
	h := fnv.New32a()
	h.Write([]byte(id))
	n := int(h.Sum32() & markRule)
	for n == 0 || r.numbers[n] {
		n = (n + 1) & markRule
	}
	r.numbers[n] = true
	return n
}

// nat writes one translation. A destination is translated before routing and a source after it, so both sides of a full
// translation, and the automatic rule, recognise the connection by the number of the rule in its mark.
func (r *renderer) nat(id model.ID, x *model.NAT, number int, dstnat, srcnat, input, forward, auto *chain) {
	from, to, services := r.places(x.Source), r.places(x.Destination), r.services(x.Service)
	mark := fmt.Sprintf("ct mark set 0x%08x", uint32(r.facts.Counter)<<markCounter|uint32(number))
	marked := fmt.Sprintf("ct mark and 0x%08x == 0x%08x", markRule, number)
	log := func(c *chain, m string) {
		if x.Log {
			c.add("%s %s", m, logTo("nat "+string(id)))
		}
	}
	switch x.Type {
	case "none":
		// before routing nothing is known of the outgoing interface: a definition bound to one is left to the end
		for _, m := range r.combine(from, only(to, func(p place) bool { return p.dev == "" }), services) {
			dstnat.add("%s %s accept", m.text, mark)
		}
		ms := r.combine(from, to, services)
		for _, m := range ms {
			log(srcnat, m.text)
		}
		srcnat.add("%s accept", marked)
		srcnat.all(ms, "accept")
		auto.all(ms, "return")
	case "dnat", "full", "map_destination":
		port := ""
		if x.NewService != "" {
			port = fmt.Sprintf(":%d", r.index[r.index.Flatten(x.NewService)[0]].Data.(*model.Service).Destination.From)
		}
		for _, m := range r.combine(from, to, services) {
			target := ""
			if x.Type == "map_destination" {
				target = r.prefix("daddr", x.Destination, x.MapTo, m.v6)
			} else if a, ok := r.one(x.NewDestination, m.v6); ok {
				target = "to " + a.String()
				if port != "" && m.v6 {
					target = "to [" + a.String() + "]"
				}
				target += port
			}
			if x.Type == "full" {
				if _, ok := r.one(x.NewSource, m.v6); !ok {
					target = "" // half of a translation would send the answers another way
				}
			}
			if target == "" {
				continue
			}
			log(dstnat, m.text)
			dstnat.add("%s %s dnat %s %s", m.text, mark, ipWord[m.v6], target)
		}
		if x.Type == "full" {
			for _, v6 := range []bool{false, true} {
				if a, ok := r.one(x.NewSource, v6); ok {
					srcnat.add("%s snat %s to %s", marked, ipWord[v6], a)
				}
			}
		}
		if x.AutoRule {
			verdict := r.limited("nat", id, number, x.Limit, "accept")
			forward.add("%s %s", marked, verdict)
			input.add("%s %s", marked, verdict)
		}
	case "snat", "map_source":
		verdict := "return"
		if x.AutoRule {
			verdict = "accept"
		}
		for _, m := range r.combine(from, to, services) {
			target := ""
			if x.Type == "map_source" {
				target = r.prefix("saddr", x.Source, x.MapTo, m.v6)
			} else if a, ok := r.one(x.NewSource, m.v6); ok {
				target = "to " + a.String()
			}
			if target == "" {
				continue
			}
			log(srcnat, m.text)
			srcnat.add("%s snat %s %s", m.text, ipWord[m.v6], target)
			auto.add("%s %s", m.text, verdict)
		}
	}
}

// network is the one network of a definition in a family.
func (r *renderer) network(id model.ID, v6 bool) (netip.Prefix, bool) {
	for _, p := range r.places(id) {
		if p.v6 == v6 && len(p.spans) == 1 {
			s := p.spans[0]
			for bits := range s.from.BitLen() + 1 {
				if n := netip.PrefixFrom(s.from, bits); n.Masked() == n && prefixSpan(n) == s {
					return n, true
				}
			}
		}
	}
	return netip.Prefix{}, false
}

// prefix maps a network to another of the same size, address by address.
func (r *renderer) prefix(which string, from, to model.ID, v6 bool) string {
	a, ok1 := r.network(from, v6)
	b, ok2 := r.network(to, v6)
	if !ok1 || !ok2 {
		return ""
	}
	return fmt.Sprintf("prefix to %s %s map { %s : %s }", ipWord[v6], which, a, b)
}

func (r *renderer) masquerading(x *model.Masquerading, srcnat *chain) {
	n := r.index[x.Interface].Data.(*model.Interface)
	if !n.Enabled {
		return
	}
	for _, v6 := range []bool{false, true} {
		if v6 && !x.IPv6 || !v6 && !x.IPv4 {
			continue
		}
		verdict := "masquerade" // follows a dynamic address by itself
		as := r.addresses(n, v6)
		if static := len(as) == 1 && (n.IPv4.Mode == model.ModeStatic && !v6 || n.IPv6.Mode == model.ModeStatic && v6); static {
			verdict = fmt.Sprintf("snat %s to %s", ipWord[v6], as[0].Addr())
		}
		if x.Address != "" {
			if a, ok := r.one(x.Address, v6); ok {
				verdict = fmt.Sprintf("snat %s to %s", ipWord[v6], a)
			}
		}
		out := []place{{v6: v6, dev: n.Link(), spans: []span{everything[v6]}}}
		srcnat.all(r.combine(r.places(x.Network), out, []traffic{{}}), verdict)
	}
}
