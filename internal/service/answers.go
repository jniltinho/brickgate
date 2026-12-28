package service

import (
	"encoding/binary"
	"fmt"
	"net/netip"
	"os"
	"slices"
	"strings"

	"go-astaro/internal/agent"
	"go-astaro/internal/clock"
	"go-astaro/internal/model"
)

// Answers are what the first setup needs to know, from the screen, a file or the browser.
type Answers struct {
	User        string `toml:"user" json:"user"`
	Allow       string `toml:"allow" json:"-"`
	SSH         string `toml:"ssh" json:"-"`
	Internal    string `toml:"internal" json:"-"`
	Address     string `toml:"address" json:"-"`
	KeepNetwork bool   `toml:"keep_network" json:"-"`
	DHCP        string `toml:"dhcp" json:"dhcp"` // what the internal computers get, 192.0.2.100-192.0.2.199; empty or "-": nothing
	DNS         bool   `toml:"dns" json:"dns"`   // the firewall answers their questions for names

	External        string `toml:"external" json:"external"`                 // card; empty: as it is now
	ExternalAddress string `toml:"external_address" json:"external_address"` // dhcp, or an address with the length of its network
	Gateway         string `toml:"gateway" json:"gateway"`
	NameServers     string `toml:"name_servers" json:"name_servers"` // separated by commas; empty: those of the machine
	Rules           string `toml:"rules" json:"rules"`               // web, all, none; empty: no rule and no masquerading

	Hostname string `toml:"hostname" json:"hostname"`   // empty: that of the machine
	TimeZone string `toml:"time_zone" json:"time_zone"` // the same

	cards []string // of the machine; nil: this process looks
}

// The objects that the setup makes. The console edits and deletes them as any other.
const (
	ExternalID = "card-external"
	InternalID = "card-internal"
	firstDHCP  = "first-dhcp"
)

// Check tells what cannot be among the answers of the network, each on its field. partial: some are not given yet.
func (in *Answers) Check(partial bool) error {
	var issues model.Issues
	bad := func(field, format string, args ...any) {
		issues = append(issues, model.Issue{Field: field, Message: fmt.Sprintf(format, args...)})
	}
	card := func(field, name string) {
		_, err := os.Stat("/sys/class/net/" + name)
		if in.cards != nil && !slices.Contains(in.cards, name) || in.cards == nil && (err != nil || strings.Contains(name, "/")) {
			bad(field, "this machine has no card %q", name)
		}
	}
	fixed := func(field, text string) netip.Prefix {
		p, err := netip.ParsePrefix(text)
		if err != nil {
			bad(field, "%q is not an address with its network, such as 192.0.2.1/24", text)
		}
		return p
	}
	var inside, outside netip.Prefix
	external := in.External != "" && in.External != "-"
	if in.KeepNetwork && (in.Internal != "" || external) {
		bad(map[bool]string{true: "external", false: "internal"}[external], "the network is kept as it is")
		return issues
	}
	if in.Internal != "" {
		card("internal", in.Internal)
		if in.Address != "" || !partial {
			inside = fixed("address", in.Address)
		}
	}
	if external {
		card("external", in.External)
		if in.External == in.Internal {
			bad("external", "the card of the internal network cannot also be the one outside")
		}
		if in.ExternalAddress != "" && in.ExternalAddress != "dhcp" {
			outside = fixed("external_address", in.ExternalAddress)
			if inside.IsValid() && outside.IsValid() && outside.Overlaps(inside) {
				bad("external_address", "%s overlaps the internal network %s", outside.Masked(), inside.Masked())
			}
		}
	}
	if in.TimeZone != "" {
		if _, err := clock.Zone(in.TimeZone); err != nil {
			bad("time_zone", "not a time zone such as Europe/Berlin")
		}
	}
	if in.Gateway != "" {
		if g, err := netip.ParseAddr(in.Gateway); err != nil || !outside.IsValid() || !outside.Masked().Contains(g) || g == outside.Addr() {
			bad("gateway", "%q is not another address of the network outside", in.Gateway)
		}
	}
	if _, wrong := in.servers(); wrong != "" {
		bad("name_servers", "%q is not an address", wrong)
	}
	if from, to, ok := in.pool(); !ok {
		bad("dhcp", "%q is not a range of addresses, such as 192.0.2.100-192.0.2.199", in.DHCP)
	} else if from.IsValid() {
		switch {
		case !inside.IsValid() || !inside.Contains(from) || !inside.Contains(to):
			bad("dhcp", "the range is not inside the internal network")
		case from.Compare(inside.Addr()) <= 0 && to.Compare(inside.Addr()) >= 0:
			bad("dhcp", "the range has the address of the firewall")
		}
	}
	switch in.Rules {
	case "", "none":
	case "web", "all":
		if in.Internal == "" || !external {
			bad("rules", "they need the internal card and the one outside")
		}
	default:
		bad("rules", "%q is not web, all or none", in.Rules)
	}
	for _, x := range [][2]string{{"allow", in.Allow}, {"ssh", in.SSH}} {
		if _, err := netip.ParsePrefix(x[1]); err != nil && x[1] != "" && (x[0] == "allow" || x[1] != "-") {
			bad(x[0], "%q is not a network such as 192.0.2.0/24", x[1])
		}
	}
	if issues != nil {
		return issues
	}
	return nil
}

func (in *Answers) servers() (out []netip.Addr, wrong string) {
	if in.NameServers == "" || in.NameServers == "-" {
		return nil, ""
	}
	for text := range strings.SplitSeq(in.NameServers, ",") {
		a, err := netip.ParseAddr(strings.TrimSpace(text))
		if err != nil {
			return nil, strings.TrimSpace(text)
		}
		out = append(out, a)
	}
	return out, ""
}

func (in *Answers) pool() (from, to netip.Addr, ok bool) {
	if in.DHCP == "" || in.DHCP == "-" {
		return from, to, true
	}
	a, b, _ := strings.Cut(in.DHCP, "-")
	from, err1 := netip.ParseAddr(strings.TrimSpace(a))
	to, err2 := netip.ParseAddr(strings.TrimSpace(b))
	return from, to, err1 == nil && err2 == nil && from.Is4() && to.Is4() && !to.Less(from)
}

// UsualPool offers addresses of a network for its computers, without that of the firewall; none where there is no room.
func UsualPool(p netip.Prefix) string {
	if !p.Addr().Is4() || p.Bits() > 29 {
		return ""
	}
	b := p.Masked().Addr().As4()
	first := binary.BigEndian.Uint32(b[:])
	last := first + 1<<(32-p.Bits()) - 1 // the broadcast
	ranges := [][2]uint32{{first + 100, first + 199}, {first + 10, first + 99}}
	if p.Bits() > 24 {
		half := first + (last-first)/2
		ranges = [][2]uint32{{half + 1, last - 1}, {first + 1, half}}
	}
	own := p.Addr().As4()
	x := ranges[0]
	if a := binary.BigEndian.Uint32(own[:]); a >= x[0] && a <= x[1] {
		x = ranges[1]
	}
	text := func(n uint32) string { return netip.AddrFrom4([4]byte(binary.BigEndian.AppendUint32(nil, n))).String() }
	return text(x[0]) + "-" + text(x[1])
}

// Configuration gives the change that the answers mean, over the cards as they are configured now. It replaces whatever
// a setup that did not end has left.
func (in *Answers) Configuration(cards []model.Object) (func(*model.Document) error, error) {
	if err := in.Check(false); err != nil {
		return nil, err
	}
	if in.SSH == "-" {
		in.SSH = ""
	}
	if in.External == "-" {
		in.External = ""
	}
	network, err := netip.ParsePrefix(in.Allow)
	if err != nil {
		return nil, model.Issues{{Field: "allow", Message: fmt.Sprintf("%q is not a network such as 192.0.2.0/24", in.Allow)}}
	}
	shell, _ := netip.ParsePrefix(in.SSH)
	// a chosen card may already have a configuration, which this one replaces
	take := func(id model.ID, name string, x *model.Interface) {
		cards = slices.DeleteFunc(slices.Clone(cards), func(o model.Object) bool { return o.Data.(*model.Interface).Device == x.Device })
		for i, o := range cards {
			if o.Name == name {
				cards[i].Name = o.Data.(*model.Interface).Device
			}
		}
		cards = append([]model.Object{{ID: id, Kind: "interface", Name: name, Data: x}}, cards...)
	}
	put := func(x *model.Interface, p netip.Prefix, gateway netip.Addr) {
		a := model.Addressing{Mode: model.ModeStatic, Address: p, Gateway: gateway}
		if p.Addr().Is4() {
			x.IPv4 = a
		} else {
			x.IPv6 = a
		}
	}
	if in.External != "" {
		// IPv6 only as the router outside announces it
		auto := model.Addressing{Mode: model.ModeAuto, DefaultRoute: true}
		x := &model.Interface{Device: in.External, Enabled: true, IPv4: model.Addressing{Mode: model.ModeDHCP, DefaultRoute: true}, IPv6: auto}
		if p, err := netip.ParsePrefix(in.ExternalAddress); err == nil {
			g, _ := netip.ParseAddr(in.Gateway)
			if x.IPv4 = (model.Addressing{}); p.Addr().Is4() {
				x.IPv6 = auto
			}
			put(x, p, g)
		}
		take(ExternalID, "External", x)
	}
	if in.Internal != "" {
		x := &model.Interface{Device: in.Internal, Enabled: true}
		put(x, netip.MustParsePrefix(in.Address), netip.Addr{})
		take(InternalID, "Internal", x)
	}
	chosen, _ := in.servers()
	names := chosen
	if in.NameServers == "" {
		names = agent.SystemNameServers()
	}
	return func(d *model.Document) error {
		*d = *model.NewDocument()
		i := d.Index()
		sys := i["system"].Data.(*model.System)
		if sys.Hostname = in.Hostname; in.Hostname == "" {
			if name, err := os.Hostname(); err == nil {
				sys.Hostname = name
			}
		}
		sys.TimeZone, sys.NameServers = in.TimeZone, names
		i["console"].Data.(*model.Console).Networks = []model.ID{"administration"}
		if in.DNS && in.Internal != "" {
			*i["dns"].Data.(*model.DNS) = model.DNS{Networks: []model.ID{InternalID + ":network"}, Forwarders: chosen}
		}
		objects := append(slices.Clone(cards), Definition("administration", "Administration", network))
		if in.SSH != "" {
			id := model.ID("administration")
			if shell != network {
				id = "administration-ssh"
				objects = append(objects, Definition(id, "Administration (SSH)", shell))
			}
			i["shell"].Data.(*model.Shell).Networks = []model.ID{id}
		}
		if from, to, _ := in.pool(); from.IsValid() {
			objects = append(objects, model.Object{ID: firstDHCP, Kind: "dhcp_server", Name: "Internal", Comment: firstComment,
				Data: &model.DHCPServer{Interface: InternalID, From: from, To: to, Lease: 86400, Enabled: true}})
		}
		for _, o := range append(objects, in.basicRules()...) {
			if err := d.Put(o); err != nil {
				return err
			}
		}
		return nil
	}, nil
}

const firstComment = "Made by the first setup"

// basicRules gives the internal network what was chosen.
func (in *Answers) basicRules() []model.Object {
	if in.Rules == "" || in.External == "" || in.Internal == "" {
		return nil
	}
	inside := model.ID(InternalID + ":network")
	out := []model.Object{{ID: "first-masquerading", Kind: "masquerading", Comment: firstComment,
		Data: &model.Masquerading{Network: inside, Interface: ExternalID, IPv4: true, Enabled: true}}}
	services := []model.ID{"svc:web", "svc:dns"}
	switch in.Rules {
	case "none":
		return out
	case "all":
		services = []model.ID{model.AnyService}
	}
	return append(out, model.Object{ID: "first-rule", Kind: "rule", Comment: firstComment,
		Data: &model.Rule{Sources: []model.ID{inside}, Services: services, Destinations: []model.ID{model.Internet}, Action: "allow", Enabled: true}})
}

// Definition is a network as an object.
func Definition(id model.ID, name string, p netip.Prefix) model.Object {
	n := &model.Network{IPv4: p}
	if p.Addr().Is6() {
		n = &model.Network{IPv6: p}
	}
	return model.Object{ID: id, Kind: "network", Name: name, Data: n}
}
