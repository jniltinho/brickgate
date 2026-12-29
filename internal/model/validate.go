package model

import (
	"crypto/ecdsa"
	"crypto/rsa"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"net/mail"
	"net/netip"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

var (
	idPattern     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,39}$`)
	devicePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,14}$`)
	labelPattern  = regexp.MustCompile(`^[A-Za-z0-9_]([A-Za-z0-9_-]{0,61}[A-Za-z0-9_])?$`)
)

// leaf is a network definition after opening the groups, with what the validation needs to know about it.
type leaf struct {
	name   string
	v4, v6 bool         // families it can match
	p4, p6 netip.Prefix // its networks, when they are fixed
	single bool         // exactly one address of each family
	bound  bool         // matches one interface only
	list   bool         // of addresses that somebody publishes
	own    bool         // an address of the firewall itself
	dns    bool
	all    bool // every address
}

type validator struct {
	d        *Document
	byID     Index
	networks map[ID]leaf           // everything but groups
	own      map[netip.Addr]string // addresses of the firewall, with the name of their definition
	issues   Issues
}

// Validate checks the whole document. Every problem is reported, each on its object and field.
func (d *Document) Validate() error {
	v := &validator{d: d, byID: Index{}, networks: map[ID]leaf{}}
	v.identities()
	v.references()
	if v.issues != nil {
		return v.issues // what follows relies on references that exist and end
	}
	v.definitions()
	v.lists()
	v.interfaces()
	v.own = map[netip.Addr]string{}
	for _, l := range v.networks {
		if l.own {
			v.own[l.p4.Addr()], v.own[l.p6.Addr()] = l.name, l.name
		}
	}
	for _, o := range d.Objects {
		switch x := o.Data.(type) {
		case *Host:
			v.ownAddress(o, x)
			v.known(o, x)
		case *DNS:
			v.clients(o, x.Networks, "a resolver that answers everyone would be abused against others")
			v.addresses(o, "forwarders", x.Forwarders)
			v.toItself(o, "forwarders", x.Forwarders)
		case *DNSRoute:
			v.dnsRoute(o, x)
		case *DHCPServer:
			v.dhcp(o, x)
		case *NTP:
			v.clients(o, x.Networks, "a time server that answers everyone would be abused against others")
		case *Route:
			v.route(o, x)
		case *Rule:
			v.rule(o, x)
		case *TimePeriod:
			v.period(o, x)
		case *NAT:
			v.nat(o, x)
		case *Masquerading:
			v.masquerading(o, x)
		case *VPNProfile:
			if x.Enabled {
				v.notEmpty(o, "networks", x.Networks)
				v.check(len(x.Accounts) > 0, o, "accounts", "at least one account is needed")
			}
		case *Console:
			v.check(len(x.Networks) > 0, o, "networks", "at least one network is needed, or nobody reaches the console")
			v.access(o, x.Networks, x.Port, x.AllowAny)
			v.check(len(x.Themes) <= 100 && !slices.ContainsFunc(x.Themes, func(s string) bool { return !themePattern.MatchString(s) }), o, "themes", "not a valid name of a theme")
		case *Shell:
			v.access(o, x.Networks, x.Port, x.AllowAny)
			v.shell(o, x)
		case *System:
			v.check(hostname(x.Hostname), o, "hostname", "not a valid host name")
			v.addresses(o, "name_servers", x.NameServers)
			for field, text := range map[string]string{"organization": x.Organization, "city": x.City, "country": x.Country, "contact": x.Contact} {
				v.check(len(text) <= 200 && !strings.ContainsFunc(text, unicode.IsControl), o, field, "one line of at most 200 characters")
			}
			v.check(x.TimeZone == "" || zonePattern.MatchString(x.TimeZone), o, "time_zone", "not a time zone such as Europe/Berlin")
			for _, s := range x.TimeServers {
				v.check(PublicHost(s), o, "time_servers", "not the name or the address of a server")
			}
		case *VPN:
			v.vpn(o, x)
		case *WireGuard:
			v.wireguard(o, x)
		case *Usage:
			v.usage(o, x)
		case *IPS:
			v.ips(o, x)
		case *IPSException:
			v.selection(o, x.Enabled, x.Sources, x.Services, x.Destinations)
		case *Uplinks:
			v.uplinks(o, x)
		case *Notifications:
			v.notifications(o, x)
		case *RemoteLog:
			v.remoteLog(o, x)
		case *Site:
			v.site(o, x)
		case *IPsec:
			v.ipsec(o, x)
		case *WireGuardSite:
			v.wireguardSite(o, x)
		}
	}
	if v.issues != nil {
		return v.issues
	}
	return nil
}

// outside: this interface has the way to the Internet.
func (a Addressing) outside() bool {
	return a.Mode == ModeStatic && a.Gateway.IsValid() || a.Mode != ModeOff && a.Mode != ModeStatic && a.DefaultRoute
}

const maxWatched = 8 // interfaces, of the free edition of ntopng

func (v *validator) usage(o Object, x *Usage) {
	v.check(x.KeepDays >= 1 && x.KeepDays <= 365, o, "keep_days", "1 to 365 days")
	v.check(!x.Enabled || len(x.Interfaces) > 0, o, "interfaces", "at least one interface is needed")
	v.check(len(x.Interfaces) <= maxWatched, o, "interfaces", fmt.Sprintf("at most %d interfaces", maxWatched))
	for i, id := range x.Interfaces {
		v.check(!slices.Contains(x.Interfaces[:i], id), o, "interfaces", "the same interface twice")
		if to := v.byID[id]; to != nil && x.Enabled {
			if n, ok := to.Data.(*Interface); ok && !n.Enabled {
				v.fail(o, "interfaces", "the interface %s is off", to.Name)
			}
		}
	}
}

// How the connection to a mail server is protected.
const (
	MailSTARTTLS = "starttls"
	MailTLS      = "tls"
	MailPlain    = "none"
)

// mailAddress: only the address, in ASCII, so that nothing else gets into a header.
func mailAddress(s string) bool {
	a, err := mail.ParseAddress(s)
	return err == nil && a.Address == s && len(s) <= 254 && !strings.ContainsFunc(s, func(r rune) bool { return r <= ' ' || r > '~' })
}

func (v *validator) notifications(o Object, x *Notifications) {
	v.check(x.Port > 0, o, "port", "a port from 1 to 65535 is needed")
	v.check(slices.Contains([]string{MailSTARTTLS, MailTLS, MailPlain}, x.Security), o, "security", "the security is starttls, tls or none")
	v.check(slices.Contains([]string{"en", "pt-BR", "es"}, x.Language), o, "language", "the language is en, pt-BR or es")
	v.check(len(x.Username) <= 200 && !strings.ContainsFunc(x.Username, unicode.IsControl), o, "username", "one line of at most 200 characters")
	v.check(x.Username == "" || x.Security != MailPlain, o, "username", "a password is never sent without TLS: choose TLS, or leave the user empty")
	v.check(x.Server == "" && !x.Enabled || PublicHost(x.Server), o, "server", "not the name or the address of a server")
	v.check(x.From == "" && !x.Enabled || mailAddress(x.From), o, "from", "not a mail address such as firewall@example.com")
	v.check(!x.Enabled || len(x.To) > 0, o, "to", "at least one recipient is needed")
	v.check(len(x.To) <= 20, o, "to", "at most 20 recipients")
	for _, a := range x.To {
		v.check(mailAddress(a), o, "to", "not a mail address such as firewall@example.com")
	}
}

// How the firewall log goes to a log server.
const (
	LogTLS = "tls"
	LogTCP = "tcp"
	LogUDP = "udp"
)

func (v *validator) remoteLog(o Object, x *RemoteLog) {
	v.check(x.Port > 0, o, "port", "a port from 1 to 65535 is needed")
	v.check(slices.Contains([]string{LogTLS, LogTCP, LogUDP}, x.Protocol), o, "protocol", "the protocol is tls, tcp or udp")
	v.check(x.Server == "" && !x.Enabled || PublicHost(x.Server), o, "server", "not the name or the address of a server")
	if x.CA == "" {
		return
	}
	v.check(x.Protocol == LogTLS, o, "ca", "only TLS has a certificate")
	v.check(len(x.CA) <= 16<<10, o, "ca", "one certificate in PEM is needed")
	if _, err := x.Authorities(); err != nil {
		v.fail(o, "ca", "%s", err)
	}
}

func (v *validator) fail(o Object, field, format string, args ...any) {
	v.issues = append(v.issues, Issue{o.ID, v.d.Label(o), field, fmt.Sprintf(format, args...)})
}

func (v *validator) check(ok bool, o Object, field, message string) {
	if !ok {
		v.fail(o, field, "%s", message)
	}
}

// identities checks IDs, names and kinds.
func (v *validator) identities() {
	names := map[string]string{}
	key := func(c class, name string) string { return string(c) + "/" + strings.ToLower(name) }
	for i := range predefined {
		o := &predefined[i]
		v.byID[o.ID] = o
		names[key(classService, o.Name)] = o.Name
	}
	settings := map[Kind]bool{}
	for i := range v.d.Objects {
		o := &v.d.Objects[i]
		k, ok := kinds[o.Kind]
		if !ok || o.Data == nil {
			v.fail(*o, "kind", "unknown kind")
			continue
		}
		v.check(idPattern.MatchString(string(o.ID)), *o, "id", "not a valid identifier")
		v.check(v.byID[o.ID] == nil, *o, "id", "identifier already in use")
		v.byID[o.ID] = o
		if k.class == classSettings {
			v.check(o.ID == ID(o.Kind), *o, "id", "a settings object has a fixed identifier")
			settings[o.Kind] = true
		}
		v.check(len(o.Comment) <= 1000, *o, "comment", "longer than 1000 bytes")
		v.check(!strings.ContainsFunc(o.Comment, func(r rune) bool { return unicode.IsControl(r) && r != '\n' }), *o, "comment", "control characters are not accepted")
		if k.class == classOther {
			continue // rules are known by their position
		}
		v.name(*o, "name", o.Name)
		// the automatic definitions are network definitions too
		if n, was := names[key(k.class, o.Name)]; was {
			v.fail(*o, "name", "the name %q is already in use", n)
		}
		names[key(k.class, o.Name)] = o.Name
	}
	for _, a := range v.d.Automatics() {
		if n, was := names[key(classNetwork, a.Name)]; was {
			for _, o := range v.d.Objects {
				if kinds[o.Kind].class == classNetwork && o.Name == n {
					v.fail(o, "name", "the name %q belongs to an automatic definition", a.Name)
				}
			}
		}
	}
	for k, x := range kinds {
		if x.class == classSettings && !settings[k] {
			v.issues = append(v.issues, Issue{ID(k), x.label, "", "the settings object is missing"})
		}
	}
}

func (v *validator) name(o Object, field, name string) {
	v.check(name != "" && len(name) <= 100 && name == strings.TrimSpace(name) && !strings.ContainsFunc(name, unicode.IsControl),
		o, field, "a name of 1 to 100 bytes is needed, without spaces at its ends")
}

// references checks that every reference exists, is of the right class, and that groups do not contain themselves.
func (v *validator) references() {
	auto := map[ID]bool{}
	for _, a := range v.d.Automatics() {
		auto[a.ID] = true
	}
	for _, o := range v.d.Objects {
		if o.Data == nil {
			continue
		}
		for _, r := range refs(o) {
			to := v.byID[r.to]
			switch {
			case r.class == classNetwork && (auto[r.to] || r.to.IsAccount()), r.class == classAccount && r.to.IsAccount():
			case r.class == classAccount:
				v.fail(o, r.field, "%q is not an account", r.to)
			case to == nil:
				v.fail(o, r.field, "refers to %q, which does not exist", r.to)
			case kinds[to.Kind].class != r.class:
				v.fail(o, r.field, "%q is not a %s", to.Name, r.class)
			}
		}
	}
	// a group is in a cycle when it can be reached from itself
	state := map[ID]int{} // 1 open, 2 done
	var walk func(id ID) bool
	walk = func(id ID) bool {
		if state[id] != 0 {
			return state[id] == 1
		}
		state[id] = 1
		defer func() { state[id] = 2 }()
		return slices.ContainsFunc(v.byID.members(id), walk)
	}
	for _, o := range v.d.Objects {
		if (o.Kind == "network_group" || o.Kind == "service_group") && state[o.ID] == 0 && walk(o.ID) {
			v.fail(o, "members", "the group contains itself, directly or through another group")
		}
	}
}

func (v *validator) leaves(ids ...ID) []leaf {
	var out []leaf
	for _, id := range v.byID.Flatten(ids...) {
		out = append(out, v.networks[id])
	}
	return out
}

func (v *validator) services(ids ...ID) []*Service {
	var out []*Service
	for _, id := range v.byID.Flatten(ids...) {
		out = append(out, v.byID[id].Data.(*Service))
	}
	return out
}

func is4(a netip.Addr) bool { return a.Is4() }
func is6(a netip.Addr) bool { return a.Is6() && !a.Is4In6() && a.Zone() == "" }

func hostPrefix(a netip.Addr) netip.Prefix {
	if !a.IsValid() {
		return netip.Prefix{}
	}
	return netip.PrefixFrom(a, a.BitLen())
}

func hostname(s string) bool {
	if len(s) > 253 {
		return false
	}
	for l := range strings.SplitSeq(s, ".") {
		if !labelPattern.MatchString(l) {
			return false
		}
	}
	return true
}

// definitions checks each network and service definition by itself and fills v.networks.
func (v *validator) definitions() {
	v.networks[Any] = leaf{name: "Any", v4: true, v6: true, all: true}
	v.networks[Internet] = leaf{name: "Internet", v4: true, v6: true, all: true, bound: true}
	for _, o := range v.d.Objects {
		for _, r := range refs(o) {
			if r.to.IsAccount() {
				v.networks[r.to] = leaf{name: string(r.to), v4: true, v6: true, single: true, bound: true}
			}
		}
		l := leaf{name: o.Name}
		family := func(field string, a netip.Addr, ok func(netip.Addr) bool, what string) {
			v.check(!a.IsValid() || ok(a), o, field, "not an "+what+" address")
		}
		switch x := o.Data.(type) {
		case *Host:
			v.check(x.IPv4.IsValid() || x.IPv6.IsValid(), o, "ipv4", "an IPv4 or an IPv6 address is needed")
			family("ipv4", x.IPv4, is4, "IPv4")
			family("ipv6", x.IPv6, is6, "IPv6")
			l.p4, l.p6, l.single, l.bound = hostPrefix(x.IPv4), hostPrefix(x.IPv6), true, x.Interface != ""
			l.v4, l.v6 = l.p4.IsValid(), l.p6.IsValid()
		case *Network:
			v.check(x.IPv4.IsValid() || x.IPv6.IsValid(), o, "ipv4", "an IPv4 or an IPv6 network is needed")
			family("ipv4", x.IPv4.Addr(), is4, "IPv4")
			family("ipv6", x.IPv6.Addr(), is6, "IPv6")
			for field, p := range map[string]netip.Prefix{"ipv4": x.IPv4, "ipv6": x.IPv6} {
				if p.IsValid() && p != p.Masked() {
					v.fail(o, field, "%s is an address inside a network; the network is %s", p, p.Masked())
				}
			}
			l.p4, l.p6, l.bound = x.IPv4, x.IPv6, x.Interface != ""
			l.v4, l.v6 = l.p4.IsValid(), l.p6.IsValid()
			l.all = l.v4 && l.p4.Bits() == 0 || l.v6 && l.p6.Bits() == 0
		case *Range:
			l.v4, l.v6, l.bound = x.IPv4From.IsValid(), x.IPv6From.IsValid(), x.Interface != ""
			v.check(l.v4 || l.v6, o, "ipv4_from", "an IPv4 or an IPv6 range is needed")
			for _, r := range []struct {
				from, to   netip.Addr
				field      string
				ok         func(netip.Addr) bool
				familyName string
			}{{x.IPv4From, x.IPv4To, "ipv4", is4, "IPv4"}, {x.IPv6From, x.IPv6To, "ipv6", is6, "IPv6"}} {
				family(r.field+"_from", r.from, r.ok, r.familyName)
				family(r.field+"_to", r.to, r.ok, r.familyName)
				v.check(r.from.IsValid() == r.to.IsValid(), o, r.field+"_to", "both ends of the range are needed")
				v.check(!r.from.IsValid() || !r.to.IsValid() || r.from.Compare(r.to) <= 0, o, r.field+"_to", "the last address comes before the first")
			}
		case *DNSHost:
			v.check(hostname(x.Hostname), o, "hostname", "not a valid host name")
			l.v4, l.v6, l.dns, l.single, l.bound = true, true, true, true, x.Interface != ""
		case *DNSGroup:
			v.check(hostname(x.Hostname), o, "hostname", "not a valid host name")
			l.v4, l.v6, l.dns, l.bound = true, true, true, x.Interface != ""
		case *AddressList:
			v.addressList(o, x)
			l.v4, l.v6, l.list = true, true, true
		case *Service:
			v.service(o, x)
			continue
		case *Interface:
			v4, v6 := x.IPv4.Mode != ModeOff, x.IPv6.Mode != ModeOff
			a4, a6 := x.IPv4.Address, x.IPv6.Address
			v.networks[o.ID+suffixAddress] = leaf{name: o.Name + " (Address)", v4: v4, v6: v6, p4: hostPrefix(a4.Addr()), p6: hostPrefix(a6.Addr()), single: true, own: true}
			v.networks[o.ID+suffixNetwork] = leaf{name: o.Name + " (Network)", v4: v4, v6: v6, p4: a4.Masked(), p6: a6.Masked()}
			v.networks[o.ID+suffixBroadcast] = leaf{name: o.Name + " (Broadcast)", v4: v4, single: true, own: true}
			for _, e := range x.Additional {
				p := hostPrefix(e.Address.Addr())
				el := leaf{name: o.Name + " [" + e.Name + "] (Address)", v4: is4(p.Addr()), v6: is6(p.Addr()), single: true, own: true}
				if el.v4 {
					el.p4 = p
				} else {
					el.p6 = p
				}
				v.networks[o.ID+suffixAddress+":"+e.ID] = el
			}
			continue
		default:
			continue
		}
		v.networks[o.ID] = l
	}
}

func (v *validator) service(o Object, x *Service) {
	ports := x.Protocol == "tcp" || x.Protocol == "udp" || x.Protocol == "tcp_udp"
	icmp := x.Protocol == "icmp" || x.Protocol == "icmpv6"
	v.check(ports || icmp || x.Protocol == "ip", o, "protocol", "unknown protocol")
	v.check(x.Destination.From <= x.Destination.To, o, "destination", "the first port is greater than the last")
	v.check(x.Source.From <= x.Source.To, o, "source", "the first port is greater than the last")
	v.check(ports || x.Destination == Ports{} && x.Source == Ports{}, o, "destination", "only TCP and UDP have ports")
	v.check(icmp || x.Type == nil && x.Code == nil, o, "type", "only ICMP has a type and a code")
	v.check(x.Code == nil || x.Type != nil, o, "code", "a code needs a type")
	v.check((x.Protocol == "ip") == (x.Number != 0), o, "number", "an IP protocol, and only it, needs a number from 1 to 255")
}

type connected struct {
	object Object
	prefix netip.Prefix
}

// connected lists the static networks of the enabled interfaces.
func (v *validator) connected() []connected {
	var out []connected
	for _, o := range v.d.Objects {
		x, ok := o.Data.(*Interface)
		if !ok || !x.Enabled {
			continue
		}
		for _, a := range []Addressing{x.IPv4, x.IPv6} {
			if a.Mode == ModeStatic && a.Address.IsValid() {
				out = append(out, connected{o, a.Address})
			}
		}
		for _, e := range x.Additional {
			if e.Address.IsValid() {
				out = append(out, connected{o, e.Address})
			}
		}
	}
	return out
}

func (v *validator) interfaces() {
	tags := map[string]string{}
	gateways := map[string]Object{}
	several := v.d.Uplinks()
	for _, o := range v.d.Objects {
		x, ok := o.Data.(*Interface)
		if !ok {
			continue
		}
		v.check(devicePattern.MatchString(x.Device) && x.Device != "lo", o, "device", "not a valid network card")
		v.check(!strings.HasPrefix(x.Device, DevicePrefix), o, "device", "this device belongs to a tunnel")
		v.check(x.VLAN <= 4094, o, "vlan", "a VLAN tag goes from 1 to 4094")
		if other, was := tags[x.Link()]; was {
			v.fail(o, "vlan", "the card is already used with this tag by %s", other)
		}
		tags[x.Link()] = o.Name
		least := uint16(576)
		if x.IPv6.Mode != ModeOff {
			least = 1280
		}
		v.check(x.MTU == 0 || x.MTU >= least && x.MTU <= 9216, o, "mtu", fmt.Sprintf("the MTU goes from %d to 9216", least))

		for _, f := range []struct {
			field, family string
			a             Addressing
			ok            func(netip.Addr) bool
			modes         []string
		}{
			{"ipv4", "IPv4", x.IPv4, is4, []string{ModeOff, ModeStatic, ModeDHCP}},
			{"ipv6", "IPv6", x.IPv6, is6, []string{ModeOff, ModeStatic, ModeDHCP, ModeAuto}},
		} {
			v.check(slices.Contains(f.modes, f.a.Mode), o, f.field, "unknown way of getting an address")
			static := f.a.Mode == ModeStatic
			v.check(static || !f.a.Address.IsValid() && !f.a.Gateway.IsValid(), o, f.field, "an address or gateway is only given to a static interface")
			v.check(!static || !f.a.DefaultRoute, o, f.field, "a static interface names its gateway")
			if static {
				v.address(o, f.field, f.a.Address, f.ok, f.family)
				g := f.a.Gateway
				v.check(!g.IsValid() || f.ok(g) && g != f.a.Address.Addr() && (f.a.Address.Masked().Contains(g) || g.IsLinkLocalUnicast() && g.Is6()),
					o, f.field, "the gateway is not another address of the interface's network")
			}
			if x.Enabled && (f.a.Gateway.IsValid() || f.a.DefaultRoute) {
				if other, was := gateways[f.field]; was && !(slices.Contains(several, o.ID) && slices.Contains(several, other.ID)) {
					v.fail(o, f.field, "%s already has the %s default gateway: with two links to the Internet, first put both interfaces in the uplinks", other.Name, f.family)
				}
				gateways[f.field] = o
			}
		}
		ids := map[ID]bool{}
		for _, e := range x.Additional {
			v.check(idPattern.MatchString(string(e.ID)) && !ids[e.ID], o, "additional", "each additional address needs its own identifier")
			ids[e.ID] = true
			v.name(o, "additional", e.Name)
			if is4(e.Address.Addr()) {
				v.address(o, "additional", e.Address, is4, "IPv4")
			} else {
				v.address(o, "additional", e.Address, is6, "IPv6")
			}
		}
		if x.Advertise {
			v.check(x.IPv6.Mode == ModeStatic && x.IPv6.Address.Bits() == 64, o, "advertise", "only a static /64 network can be advertised: clients could not configure themselves")
		}
		for _, a := range x.AdvertiseDNS {
			v.check(is6(a), o, "advertise_dns", "a name server announced over IPv6 needs an IPv6 address")
		}
	}
	nets := v.connected()
	for i, a := range nets {
		for _, b := range nets[:i] {
			if a.object.ID != b.object.ID && a.prefix.Overlaps(b.prefix) {
				v.fail(a.object, "ipv"+family(a.prefix), "the network %s of %s overlaps %s of %s", a.prefix.Masked(), a.object.Name, b.prefix.Masked(), b.object.Name)
			} else if a.object.ID == b.object.ID && a.prefix.Addr() == b.prefix.Addr() {
				v.fail(a.object, "additional", "the address %s is repeated", a.prefix.Addr())
			}
		}
	}
}

// uplinks does not ask for a gateway on each interface: the list comes first, because without it a second gateway is refused.
func (v *validator) uplinks(o Object, x *Uplinks) {
	seen := map[ID]bool{}
	for _, id := range x.Interfaces {
		if seen[id] {
			v.fail(o, "interfaces", "%s is there twice", v.byID[id].Name)
		}
		seen[id] = true
	}
	v.check(!x.Enabled || len(x.Interfaces) > 1, o, "interfaces", "at least two interfaces are needed")
	v.check(x.Failed >= 2 && x.Failed <= 60, o, "failed", "it goes from 2 to 60 seconds")
	v.check(x.Return >= 10 && x.Return <= 3600, o, "return", "it goes from 10 to 3600 seconds")
	count := map[bool]int{}
	asked := map[netip.Addr]bool{}
	for _, a := range x.Addresses {
		if !is4(a) && !is6(a) || a.IsUnspecified() || a.IsLoopback() || a.IsMulticast() || a.IsLinkLocalUnicast() {
			v.fail(o, "addresses", "%s is not the address of a host in the Internet", a)
			continue
		}
		if asked[a] {
			v.fail(o, "addresses", "%s is there twice", a)
		}
		asked[a] = true
		count[a.Is6()]++
		for _, c := range v.connected() {
			if c.prefix.Contains(a) {
				v.fail(o, "addresses", "%s is in the network of %s: only one uplink reaches it", a, c.object.Name)
			}
		}
	}
	v.check(count[false] <= 3 && count[true] <= 3, o, "addresses", "up to three addresses of each family are asked")
}

func family(p netip.Prefix) string {
	if p.Addr().Is4() {
		return "4"
	}
	return "6"
}

// address checks the address of an interface: usable by a host, with the length of its network.
func (v *validator) address(o Object, field string, p netip.Prefix, ok func(netip.Addr) bool, name string) {
	a := p.Addr()
	usable := p.IsValid() && p.Bits() > 0 && ok(a) && !a.IsUnspecified() && !a.IsMulticast() && !a.IsLoopback()
	if usable && a.Is4() && p.Bits() < 31 {
		usable = a != p.Masked().Addr() && p.Contains(a.Next()) // neither the network nor its broadcast
	}
	v.check(usable, o, field, "an "+name+" address of a host is needed, with the length of its network")
}

func (v *validator) ownAddress(o Object, x *Host) {
	for field, a := range map[string]netip.Addr{"ipv4": x.IPv4, "ipv6": x.IPv6} {
		if name, own := v.own[a]; a.IsValid() && own {
			v.fail(o, field, "this address is of the firewall itself: use %q", name)
		}
	}
}

func (v *validator) route(o Object, x *Route) {
	to := v.leaves(x.Network)
	fixed := len(to) == 1 && (to[0].p4.IsValid() || to[0].p6.IsValid()) && !to[0].all && !to[0].own
	v.check(fixed, o, "network", "a route goes to one host or network with a fixed address")
	v.check((x.Type == "gateway") == (x.Gateway != ""), o, "gateway", "a gateway route, and only it, needs a gateway")
	v.check((x.Type == "interface") == (x.Interface != ""), o, "interface", "an interface route, and only it, needs an interface")
	v.check(x.Type == "gateway" || x.Type == "interface" || x.Type == "blackhole", o, "type", "unknown type of route")
	if x.Type != "gateway" || x.Gateway == "" || !fixed {
		return
	}
	by := v.leaves(x.Gateway)
	if len(by) != 1 || !by[0].single || by[0].own || by[0].dns {
		v.fail(o, "gateway", "the gateway is one host with a fixed address")
		return
	}
	if to[0].p4.IsValid() && !by[0].p4.IsValid() || to[0].p6.IsValid() && !by[0].p6.IsValid() {
		v.fail(o, "gateway", "the gateway needs an address of the same family as the network")
		return
	}
	if !x.Enabled {
		return
	}
	for _, p := range []struct{ to, by netip.Prefix }{{to[0].p4, by[0].p4}, {to[0].p6, by[0].p6}} {
		if p.to.IsValid() && !v.reachable(p.by.Addr()) {
			v.fail(o, "gateway", "the gateway %s is in no connected network", p.by.Addr())
		}
	}
}

// reachable is true as well when an interface gets its network from outside: only the running system knows it.
func (v *validator) reachable(a netip.Addr) bool {
	for _, o := range v.d.Objects {
		if x, ok := o.Data.(*Interface); ok && x.Enabled {
			if m := x.IPv4.Mode; a.Is4() && m == ModeDHCP {
				return true
			}
			if m := x.IPv6.Mode; a.Is6() && (m == ModeDHCP || m == ModeAuto) {
				return true
			}
		}
	}
	return slices.ContainsFunc(v.connected(), func(c connected) bool { return c.prefix.Contains(a) && c.prefix.Addr() != a })
}

// notEmpty refuses a list that matches nothing because its groups are empty.
func (v *validator) notEmpty(o Object, field string, ids []ID) {
	if len(ids) == 0 {
		v.fail(o, field, "at least one is needed")
		return
	}
	for _, id := range ids {
		if id != "" && len(v.byID.Flatten(id)) == 0 {
			v.fail(o, field, "the group %q is empty", v.byID[id].Name)
		}
	}
}

func (v *validator) rule(o Object, x *Rule) {
	v.check(x.Action == "allow" || x.Action == "drop" || x.Action == "reject", o, "action", "unknown action")
	v.check(len(x.Group) <= 100 && !strings.ContainsFunc(x.Group, unicode.IsControl), o, "group", "not a valid name of a group")
	v.selection(o, x.Enabled, x.Sources, x.Services, x.Destinations)
	v.check(x.Limit == 0 || x.Action == "allow", o, "limit", "only a rule that allows has a limit")
	v.limit(o, x.Limit, x.Services...)
}

const mostLimit = 10_000

// limit checks how many connections a source may open: only TCP is counted.
func (v *validator) limit(o Object, limit uint16, services ...ID) {
	v.check(limit <= mostLimit, o, "limit", "1 to 10000 connections per minute")
	v.check(limit == 0 || slices.ContainsFunc(v.services(services...), func(s *Service) bool {
		return s.Protocol == "any" || strings.Contains(s.Protocol, "tcp") || s.Protocol == "ip" && s.Number == 6
	}), o, "limit", "only TCP is limited, and no service here is TCP")
}

// selection checks what says to which traffic an object applies.
func (v *validator) selection(o Object, enabled bool, sources, services, destinations []ID) {
	for field, ids := range map[string][]ID{"sources": sources, "services": services, "destinations": destinations} {
		if enabled {
			v.notEmpty(o, field, ids)
		} else {
			v.check(len(ids) > 0, o, field, "at least one is needed")
		}
	}
	for _, l := range v.leaves(sources...) {
		if l.own {
			v.fail(o, "sources", "%s is the firewall itself, whose own traffic is not filtered", l.name)
		}
	}
}

// families are the address families a set of definitions can match.
func families(ls []leaf) (v4, v6 bool) {
	for _, l := range ls {
		v4, v6 = v4 || l.v4, v6 || l.v6
	}
	return
}

func (v *validator) nat(o Object, x *NAT) {
	uses := map[string]struct{ newSource, newDestination, mapTo bool }{
		"snat": {newSource: true}, "dnat": {newDestination: true}, "full": {newSource: true, newDestination: true},
		"map_source": {mapTo: true}, "map_destination": {mapTo: true}, "none": {},
	}
	u, ok := uses[x.Type]
	v.check(ok, o, "type", "unknown type of translation")
	for _, f := range []struct {
		field string
		id    ID
		used  bool
	}{{"new_source", x.NewSource, u.newSource}, {"new_destination", x.NewDestination, u.newDestination}, {"map_to", x.MapTo, u.mapTo}} {
		if ok {
			v.check(f.used == (f.id != ""), o, f.field, map[bool]string{true: "this type of translation needs it", false: "this type of translation does not use it"}[f.used])
		}
	}
	for field, id := range map[string]ID{"source": x.Source, "service": x.Service, "destination": x.Destination} {
		v.check(id != "", o, field, "it is needed")
		if x.Enabled && id != "" {
			v.notEmpty(o, field, []ID{id})
		}
	}
	if !ok || x.Source == "" || x.Service == "" || x.Destination == "" {
		return
	}
	if x.Limit != 0 {
		v.check(u.newDestination || x.Type == "map_destination", o, "limit", "only a translation of the destination has a limit")
		v.check(x.AutoRule, o, "limit", "without the automatic firewall rule the limit belongs in the firewall rule that allows this")
		v.limit(o, x.Limit, x.Service)
	}
	for _, l := range v.leaves(x.Source) {
		if l.own {
			v.fail(o, "source", "%s is the firewall itself, whose own traffic is not translated", l.name)
		}
	}
	if u.newDestination || x.Type == "map_destination" {
		for _, l := range v.leaves(x.Destination) {
			if l.bound {
				v.fail(o, "destination", "%s is bound to an interface, and the outgoing interface is not known before the destination is translated", l.name)
			}
		}
	}
	// a family counts when every part of the translation has it
	v4, v6 := families(v.leaves(x.Source))
	and := func(ls []leaf) { a, b := families(ls); v4, v6 = v4 && a, v6 && b }
	and(v.leaves(x.Destination))
	for field, id := range map[string]ID{"new_source": x.NewSource, "new_destination": x.NewDestination} {
		if id == "" {
			continue
		}
		ls := v.leaves(id)
		v.check(len(ls) == 1 && ls[0].single && v.byID[id].notGroup(), o, field, "a translation goes to exactly one address, not to a group, range or network")
		and(ls)
	}
	if x.MapTo != "" {
		field, from := "source", v.leaves(x.Source)
		if x.Type == "map_destination" {
			field, from = "destination", v.leaves(x.Destination)
		}
		to := v.leaves(x.MapTo)
		and(to)
		fixed := func(ls []leaf) bool { return len(ls) == 1 && (ls[0].p4.IsValid() || ls[0].p6.IsValid()) }
		v.check(fixed(from), o, field, "a 1:1 translation starts from one network with fixed addresses")
		v.check(fixed(to), o, "map_to", "a 1:1 translation goes to one network with fixed addresses")
		if fixed(from) && fixed(to) {
			v.check(!(v4 && from[0].p4.Bits() != to[0].p4.Bits()) && !(v6 && from[0].p6.Bits() != to[0].p6.Bits()), o, "map_to", "both networks of a 1:1 translation have the same size")
		}
	}
	if v.flattened(x) {
		v.check(v4 || v6, o, "type", "no address family is common to every part of the translation")
	}
	if x.NewService != "" {
		v.check(u.newDestination, o, "new_service", "only a translation of the destination changes the service")
		to := v.services(x.NewService)
		one := len(to) == 1 && v.byID[x.NewService].notGroup() && to[0].Destination.From != 0 && to[0].Destination.From == to[0].Destination.To
		v.check(one, o, "new_service", "the new service has exactly one port")
		for _, s := range v.services(x.Service) {
			if one && s.Protocol != to[0].Protocol {
				v.fail(o, "new_service", "the protocol cannot change: both services need the same one")
				break
			}
		}
	}
}

func (o *Object) notGroup() bool {
	return o == nil || o.Kind != "network_group" && o.Kind != "service_group"
}

// flattened tells whether source and destination match something; an empty group is reported only on an enabled rule.
func (v *validator) flattened(x *NAT) bool {
	return len(v.byID.Flatten(x.Source)) > 0 && len(v.byID.Flatten(x.Destination)) > 0
}

func (v *validator) masquerading(o Object, x *Masquerading) {
	v.check(x.Network != "", o, "network", "it is needed")
	v.check(x.Interface != "", o, "interface", "it is needed")
	v.check(x.IPv4 || x.IPv6, o, "ipv4", "IPv4, IPv6 or both are needed")
	if x.Enabled && x.Network != "" {
		v.notEmpty(o, "network", []ID{x.Network})
	}
	if x.Address != "" {
		l := v.networks[x.Address]
		v.check(l.own && l.single && x.Address.owner() == x.Interface && !strings.HasSuffix(string(x.Address), suffixBroadcast), o, "address", "it is not an address of the interface")
		v.check(!(x.IPv4 && !l.v4 && !x.IPv6 || x.IPv6 && !l.v6 && !x.IPv4), o, "address", "the address is of the other family")
	}
}

// access checks who may reach the firewall itself.
func (v *validator) access(o Object, ids []ID, port uint16, allowAny bool) {
	v.check(port != 0, o, "port", "a port is needed")
	if len(ids) > 0 {
		v.notEmpty(o, "networks", ids)
	}
	for _, l := range v.leaves(ids...) {
		if l.dns {
			v.fail(o, "networks", "%s is a DNS name: a change of the name would change who has access", l.name)
		}
		if l.all && !allowAny {
			v.fail(o, "networks", "%s opens the access to everyone, which needs a separate acknowledgement", l.name)
		}
	}
}

var (
	zonePattern  = regexp.MustCompile(`^[A-Za-z0-9_+-]{1,32}(/[A-Za-z0-9_+-]{1,32}){0,2}$`)
	themePattern = regexp.MustCompile(`^[a-z0-9-]{1,40}$`)
	userPattern  = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)
	keyTypes     = []string{"ssh-ed25519", "ssh-rsa", "ecdsa-sha2-nistp256", "ecdsa-sha2-nistp384", "ecdsa-sha2-nistp521",
		"sk-ssh-ed25519@openssh.com", "sk-ecdsa-sha2-nistp256@openssh.com"}
)

// ShellUser tells whether a text is the name of a user of the machine, and nothing else.
func ShellUser(s string) bool { return userPattern.MatchString(s) }

func (v *validator) shell(o Object, x *Shell) {
	v.check(slices.Contains([]string{"", "no", "keys", "yes"}, x.Root), o, "root", "root signs in never, with a key, or in every way")
	v.check(x.Root == "" || x.Off || x.Passwords || x.Keys, o, "passwords", "nobody could sign in: allow passwords or public keys, or turn SSH off")
	for _, k := range x.Authorized {
		v.check(ShellUser(k.User), o, "authorized", "not the name of a user of the machine")
		v.check(publicKey(k.Key), o, "authorized", "not a public key: a line such as ssh-ed25519 AAAA… name is needed")
	}
}

// publicKey tells whether a text is one line of an authorized_keys file, without options.
func publicKey(s string) bool {
	f := strings.Fields(s)
	if len(s) > 4000 || strings.ContainsFunc(s, unicode.IsControl) || len(f) < 2 || !slices.Contains(keyTypes, f[0]) {
		return false
	}
	b, err := base64.StdEncoding.DecodeString(f[1])
	n := len(f[0])
	return err == nil && len(b) > 4+n+32 && binary.BigEndian.Uint32(b) == uint32(n) && string(b[4:4+n]) == f[0]
}

func (v *validator) addresses(o Object, field string, as []netip.Addr) {
	for _, a := range as {
		v.check((is4(a) || is6(a)) && !a.IsUnspecified() && !a.IsMulticast(), o, field, "not the address of a host")
	}
}

func (v *validator) listens(o Object, address ID) {
	if address != "" {
		l := v.networks[address]
		v.check(l.own && l.single && !strings.HasSuffix(string(address), suffixBroadcast), o, "address", "the server listens on an address of the firewall")
	}
}

// Everywhere tells whether a server of a VPN is open on every address of the firewall, as those from before may be.
func (o *Object) Everywhere() bool {
	switch x := o.Data.(type) {
	case *VPN:
		return x.Enabled && x.Address == ""
	case *WireGuard:
		return x.Enabled && x.Address == ""
	case *Site:
		return x.Enabled && x.Role == SiteServer && x.Address == ""
	}
	return false
}

func (v *validator) vpn(o Object, x *VPN) {
	v.check(x.Protocol == "udp" || x.Protocol == "tcp", o, "protocol", "the protocol is udp or tcp")
	v.check(x.Port != 0, o, "port", "a port is needed")
	v.pool(o, x)
	v.check(x.Domain == "" || hostname(x.Domain), o, "domain", "not a valid domain")
	v.addresses(o, "dns", x.DNS)
	v.listens(o, x.Address)
	if x.PublicHost != "" || x.Enabled {
		v.check(PublicHost(x.PublicHost), o, "public_host", "the name or address that clients use is needed")
	}
	if !x.Enabled {
		return
	}
	for _, s := range v.d.Objects {
		var port uint16
		switch a := s.Data.(type) {
		case *Console:
			port = a.Port
		case *Shell:
			port = a.Port
		}
		if x.Protocol == "tcp" && port == x.Port {
			v.fail(o, "port", "TCP port %d belongs to %s", port, s.Name)
		}
	}
}

func (v *validator) wireguard(o Object, x *WireGuard) {
	v.check(x.Port != 0, o, "port", "a port is needed")
	v.pool(o, x)
	v.listens(o, x.Address)
	v.addresses(o, "dns", x.DNS)
	if x.PublicHost != "" || x.Enabled {
		v.check(PublicHost(x.PublicHost), o, "public_host", "the name or address that clients use is needed")
	}
	if !x.Enabled {
		return
	}
	for _, other := range v.d.Objects {
		taken := false
		switch y := other.Data.(type) {
		case *VPN:
			taken = y.Enabled && y.Protocol == "udp" && y.Port == x.Port
		case *IPsec:
			taken = y.Enabled && (x.Port == 500 || x.Port == 4500)
		}
		if taken { // a tunnel with this port says so itself
			v.fail(o, "port", "port %d belongs to %s", x.Port, other.Name)
		}
	}
}

// pool checks the addresses that a server for the accounts gives.
func (v *validator) pool(o Object, x RemoteAccess) {
	clients := x.Clients()
	p4, p6 := clients.PoolIPv4, clients.PoolIPv6
	v.check(p4.IsValid() && is4(p4.Addr()) && p4 == p4.Masked() && p4.Bits() >= 16 && p4.Bits() <= 29, o, "pool_ipv4", "an IPv4 network from /16 to /29 is needed")
	v.check(p6.IsValid() && is6(p6.Addr()) && p6 == p6.Masked() && p6.Bits() == 64, o, "pool_ipv6", "an IPv6 /64 network is needed")
	if !x.On() {
		return
	}
	for _, p := range []struct {
		field string
		pool  netip.Prefix
	}{{"pool_ipv4", clients.PoolIPv4}, {"pool_ipv6", clients.PoolIPv6}} {
		for _, c := range v.connected() {
			if p.pool.IsValid() && p.pool.Overlaps(c.prefix) {
				v.fail(o, p.field, "the pool overlaps the network of %s", c.object.Name)
			}
		}
		for _, other := range v.d.Objects {
			if y, ok := other.Data.(RemoteAccess); ok && y.On() && other.ID != o.ID && slices.ContainsFunc(y.Clients().Networks(), p.pool.Overlaps) {
				v.fail(o, p.field, "the pool overlaps the one of %s", other.Name)
			}
		}
		for _, r := range v.d.Objects {
			rt, ok := r.Data.(*Route)
			if !ok || !rt.Enabled {
				continue
			}
			for _, l := range v.leaves(rt.Network) {
				if p.pool.IsValid() && (l.p4.IsValid() && p.pool.Overlaps(l.p4) || l.p6.IsValid() && p.pool.Overlaps(l.p6)) {
					v.fail(o, p.field, "the pool overlaps the route to %s", l.name)
				}
			}
		}
	}
}

// PublicHost tells whether a text is the name or the address of a host, and nothing else.
func PublicHost(s string) bool {
	a, err := netip.ParseAddr(s)
	return err == nil && a.Zone() == "" || hostname(s)
}

// tunnel checks what every connection to another firewall has, and gives the networks behind the other end.
func (v *validator) tunnel(o Object, x Tunnel) (remote []netip.Prefix) {
	v.name(o, "name", o.Name)
	v.check(*x.slot() != 0, o, "slot", "there are too many connections")
	local, far := x.Ends()
	if x.On() {
		v.notEmpty(o, "local", local)
		v.notEmpty(o, "remote", far)
	} else {
		v.check(len(local) > 0, o, "local", "at least one is needed")
		v.check(len(far) > 0, o, "remote", "at least one is needed")
	}
	for _, l := range v.leaves(far...) {
		if l.own || l.all || l.dns || l.bound || !l.p4.IsValid() && !l.p6.IsValid() {
			v.fail(o, "remote", "%s is not a host or network with a fixed address", l.name)
			continue
		}
		for _, p := range []netip.Prefix{l.p4, l.p6} {
			if p.IsValid() {
				remote = append(remote, p)
			}
		}
	}
	conflict := func(name string, networks ...netip.Prefix) {
		for _, p := range networks {
			for _, r := range remote {
				if p.IsValid() && r.Overlaps(p) {
					v.fail(o, "remote", "%s overlaps %s of %s", r, p.Masked(), name)
					break
				}
			}
		}
	}
	for _, other := range v.d.Objects {
		if y, ok := other.Data.(Tunnel); ok && other.ID != o.ID && y.Link() == x.Link() {
			v.fail(o, "slot", "%s has the same device", other.Name)
		}
	}
	if !x.On() {
		return
	}
	for _, c := range v.connected() {
		conflict(c.object.Name, c.prefix)
	}
	for _, other := range v.d.Objects {
		switch y := other.Data.(type) {
		case *Route:
			if y.Enabled {
				for _, l := range v.leaves(y.Network) {
					conflict(v.d.Label(other), l.p4, l.p6)
				}
			}
		case RemoteAccess:
			if y.On() {
				conflict(other.Name, y.Clients().Networks()...)
			}
		case Tunnel:
			if y.On() && other.ID != o.ID {
				_, far := y.Ends()
				for _, l := range v.leaves(far...) {
					conflict(other.Name, l.p4, l.p6)
				}
			}
		}
	}
	return
}

func (v *validator) site(o Object, x *Site) {
	v.check(x.Role == SiteServer || x.Role == SiteClient, o, "role", "one end is the server and the other the client")
	v.tunnel(o, x)
	if x.Role != SiteServer {
		return
	}
	v.check(x.Protocol == "udp" || x.Protocol == "tcp", o, "protocol", "the protocol is udp or tcp")
	v.check(x.Port != 0, o, "port", "a port is needed")
	v.check(PublicHost(x.PublicHost), o, "public_host", "the name or address that the other end uses is needed")
	v.listens(o, x.Address)
	for _, other := range v.d.Objects {
		port, protocol, on := uint16(0), "tcp", x.Enabled
		switch y := other.Data.(type) {
		case RemoteAccess:
			protocol, port, _ = y.Entrance()
			on = on && y.On()
		case *Site:
			port, protocol, on = y.Port, y.Protocol, on && y.Enabled && y.Role == SiteServer && other.ID != o.ID
		case *Console:
			port = y.Port
		case *Shell:
			port = y.Port
		case *IPsec:
			if on && y.Enabled && x.Protocol == "udp" && (x.Port == 500 || x.Port == 4500) {
				port, protocol = x.Port, "udp"
			}
		}
		if on && port == x.Port && protocol == x.Protocol {
			v.fail(o, "port", "port %d belongs to %s", port, other.Name)
		}
	}
}

// wireguardSite checks a connection by WireGuard. Its port is its own on every address: the kernel does not bind one.
func (v *validator) wireguardSite(o Object, x *WireGuardSite) {
	remote := v.tunnel(o, x)
	v.check(x.Key == "" || WireGuardKey(x.Key), o, "key", "not a public key of WireGuard")
	v.check(x.Gateway != "" || x.Address != "", o, "gateway", "a gateway to connect to or an address to listen on is needed")
	if gw := v.byID[x.Gateway]; gw != nil {
		v.check(x.GatewayPort != 0, o, "gateway_port", "a port is needed")
		switch h := gw.Data.(type) {
		case *DNSHost:
		case *Host:
			v.check(h.IPv4.IsValid() != h.IPv6.IsValid(), o, "gateway", "the gateway is a host with one address, or a DNS host")
			for _, a := range []netip.Addr{h.IPv4, h.IPv6} {
				if a.IsValid() && slices.ContainsFunc(remote, func(p netip.Prefix) bool { return p.Contains(a) }) {
					v.fail(o, "remote", "the gateway itself is in the remote networks")
				}
			}
		default:
			v.fail(o, "gateway", "the gateway is a host with one address, or a DNS host")
		}
	}
	if x.Address != "" {
		v.check(x.Port != 0, o, "port", "a port is needed")
		v.listens(o, x.Address)
	}
	if !x.Enabled {
		return
	}
	for _, other := range v.d.Objects {
		if other.ID == o.ID {
			continue
		}
		taken := false
		switch y := other.Data.(type) {
		case RemoteAccess:
			protocol, port, _ := y.Entrance()
			taken = y.On() && protocol == "udp" && port == x.Port
		case *Site:
			taken = y.Enabled && y.Role == SiteServer && y.Protocol == "udp" && y.Port == x.Port
		case *IPsec:
			taken = y.Enabled && (x.Port == 500 || x.Port == 4500)
		case *WireGuardSite:
			taken = y.Enabled && y.Address != "" && y.Port == x.Port
			if y.Enabled && x.Key != "" && y.Key == x.Key {
				v.fail(o, "key", "%s has the same key", other.Name)
			}
		}
		if taken && x.Address != "" {
			v.fail(o, "port", "port %d belongs to %s", x.Port, other.Name)
		}
	}
}

var (
	ciphers     = []string{"aes128", "aes192", "aes256", "aes128gcm16", "aes256gcm16", "chacha20poly1305"}
	integrities = []string{"sha1", "sha256", "sha384", "sha512"}
	groups      = []string{"modp1024", "modp1536", "modp2048", "modp3072", "modp4096", "ecp256", "ecp384", "ecp521", "x25519"}

	identityPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9@._:-]{0,99}$`)
)

func (v *validator) ipsec(o Object, x *IPsec) {
	remote := v.tunnel(o, x)
	v.check(x.Interface != "", o, "interface", "an interface is needed")
	v.check(x.IKE == "ikev2" || x.IKE == "ikev1", o, "ike", "the version is IKEv2 or IKEv1")
	for field, id := range map[string]string{"local_id": x.LocalID, "remote_id": x.RemoteID} {
		v.check(id == "" || identityPattern.MatchString(id), o, field, "an identity is an address, a host name or an e-mail address")
	}
	v.check(x.Auth == "" || x.ByCertificate(), o, "auth", "choose one of the list")
	if x.ByCertificate() && x.Certificate != "" { // without it the connection waits
		v.peer(o, x)
	}
	named := x.RemoteID != "" || x.ByCertificate() // the certificate has a name
	if gw := v.byID[x.Gateway]; gw != nil {
		switch h := gw.Data.(type) {
		case *DNSHost:
			v.check(named, o, "remote_id", "a gateway without a fixed address needs an identity")
		case *Host:
			v.check(h.IPv4.IsValid() != h.IPv6.IsValid(), o, "gateway", "the gateway is a host with one address, or a DNS host")
			for _, a := range []netip.Addr{h.IPv4, h.IPv6} {
				if a.IsValid() && slices.ContainsFunc(remote, func(p netip.Prefix) bool { return p.Contains(a) }) {
					v.fail(o, "remote", "the gateway itself is in the remote networks")
				}
			}
		default:
			v.fail(o, "gateway", "the gateway is a host with one address, or a DNS host")
		}
	} else {
		v.check(named, o, "remote_id", "a gateway without a fixed address needs an identity")
		v.check(!x.Initiate, o, "initiate", "without the address of the gateway this end can only answer")
		v.check(x.IKE != "ikev1" || x.ByCertificate(), o, "ike", "IKEv1 with a preshared key needs the address of the gateway")
	}
	if _, ok := policies[x.Policy]; !ok {
		v.check(x.Policy == PolicyCustom, o, "policy", "unknown policy")
		p := x.Proposal
		one := func(field, value string, of []string, empty bool) {
			v.check(slices.Contains(of, value) || empty && value == "", o, field, "choose one of the list")
		}
		one("ike_encryption", p.IKEEncryption, ciphers, false)
		one("ike_integrity", p.IKEIntegrity, integrities, false)
		one("ike_group", p.IKEGroup, groups, false)
		one("esp_encryption", p.ESPEncryption, ciphers, false)
		one("esp_integrity", p.ESPIntegrity, integrities, Combined(p.ESPEncryption))
		one("esp_group", p.ESPGroup, groups, true)
		v.check(p.IKELifetime >= 600 && p.IKELifetime <= 604800, o, "ike_lifetime", "between 600 and 604800 seconds")
		v.check(p.ESPLifetime >= 600 && p.ESPLifetime <= 86400, o, "esp_lifetime", "between 600 and 86400 seconds")
	}
	if !x.Enabled {
		return
	}
	for _, other := range v.d.Objects {
		if y, ok := other.Data.(*IPsec); ok && y.Enabled && other.ID != o.ID && y.Gateway == x.Gateway && y.RemoteID == x.RemoteID && y.Auth == x.Auth && y.Certificate == x.Certificate {
			v.fail(o, "gateway", "%s joins the same gateway", other.Name)
		}
	}
}

// peer checks the certificate of the other end. When it ends is not checked: a configuration in use would stop being valid.
func (v *validator) peer(o Object, x *IPsec) {
	c, err := x.Peer()
	if err != nil || len(x.Certificate) > 16<<10 {
		v.fail(o, "certificate", "this is not the certificate of the other end in PEM, alone and without its key")
		return
	}
	switch k := c.PublicKey.(type) {
	case *rsa.PublicKey:
		v.check(k.N.BitLen() >= 2048, o, "certificate", "the key of the certificate is weak")
	case *ecdsa.PublicKey:
	default:
		v.fail(o, "certificate", "the certificate has a key that is neither RSA nor ECDSA")
	}
	v.check(len(c.RawSubject) > 2 || x.RemoteID != "", o, "remote_id", "the certificate has no name: the identity of the other end is needed")
}

// Warnings are problems that do not stop a valid configuration: rules that can never match, and weak ciphers.
func (d *Document) Warnings() Issues {
	v := &validator{d: d, byID: Index{}, networks: map[ID]leaf{}}
	v.identities()
	v.definitions()
	v.issues = nil
	for _, o := range d.Objects {
		if o.Everywhere() {
			v.fail(o, "address", "the port is open on every address of the firewall: choose one")
		}
		if x, ok := o.Data.(*IPsec); ok {
			p := x.Parameters()
			if weak := []string{"sha1", "modp1024", "modp1536"}; slices.ContainsFunc([]string{p.IKEIntegrity, p.IKEGroup, p.ESPIntegrity, p.ESPGroup}, func(s string) bool { return slices.Contains(weak, s) }) {
				v.fail(o, "policy", "the policy is weak: SHA-1 or a group under 2048 bits")
			}
		}
		if x, ok := o.Data.(*Uplinks); ok && x.Enabled {
			for _, id := range x.Interfaces {
				to := v.byID[id]
				if to == nil {
					continue
				}
				if n, ok := to.Data.(*Interface); ok && n.Enabled && !n.Leads(false) && !n.Leads(true) {
					v.fail(o, "interfaces", "%s has no default gateway: it cannot take over", to.Name)
				}
			}
		}
		if x, ok := o.Data.(*Usage); ok && x.Enabled {
			for _, id := range x.Interfaces {
				to := v.byID[id]
				if to == nil {
					continue
				}
				if n, ok := to.Data.(*Interface); ok && (n.IPv4.outside() || n.IPv6.outside()) {
					v.fail(o, "interfaces", "%s leads to the Internet: there every host is seen with the address of the firewall", to.Name)
				}
			}
		}
		x, ok := o.Data.(*Rule)
		if !ok {
			continue
		}
		s4, s6 := families(v.leaves(x.Sources...))
		d4, d6 := families(v.leaves(x.Destinations...))
		if (s4 || s6) && (d4 || d6) && !(s4 && d4) && !(s6 && d6) {
			v.fail(o, "destinations", "the rule can never match: sources and destinations have no address family in common")
		}
	}
	return v.issues
}
