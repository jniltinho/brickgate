package render

import (
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"brickgate/internal/model"
)

// NetworkPrefix begins the name of every file of systemd-networkd that belongs to BrickGate; no other one is touched.
const NetworkPrefix = "10-brickgate-"

// unit is a file of systemd-networkd under construction.
type unit struct{ strings.Builder }

func (u *unit) section(name string, lines ...string) {
	if len(lines) > 0 {
		fmt.Fprintf(u, "[%s]\n%s\n\n", name, strings.Join(lines, "\n"))
	}
}

func yes(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// Network gives the files of systemd-networkd, by name. A card that is in none of them is not configured.
func Network(d *model.Document, f Facts) map[string]string {
	r := &renderer{facts: f, index: d.Index()}
	v6on := r.index["system"].Data.(*model.System).IPv6
	files := map[string]string{}
	routes := r.routes(d, v6on)
	metric := func(n *model.Interface) int { return metrics(d)[n.Link()] }

	vlans := map[string][]string{} // by card
	cards := map[string]*model.Interface{}
	for _, o := range d.Objects {
		n, ok := o.Data.(*model.Interface)
		if !ok || !n.Enabled {
			continue
		}
		if n.VLAN == 0 {
			cards[n.Device] = n
			continue
		}
		vlans[n.Device] = append(vlans[n.Device], "VLAN="+n.Link())
		if cards[n.Device] == nil {
			cards[n.Device] = nil // the card only carries VLANs, unless it has an interface of its own
		}
		var u unit
		u.section("NetDev", "Name="+n.Link(), "Kind=vlan")
		u.section("VLAN", fmt.Sprintf("Id=%d", n.VLAN))
		files[NetworkPrefix+n.Link()+".netdev"] = u.String()
		files[NetworkPrefix+n.Link()+".network"] = network(n, nil, routes[n.Link()], v6on, metric(n))
	}
	for card, n := range cards {
		if n == nil {
			n = &model.Interface{Device: card}
		}
		files[NetworkPrefix+card+".network"] = network(n, vlans[card], routes[card], v6on, metric(n))
	}
	for _, x := range tunnels(d) {
		r.tunnelNetwork(x, Links(d), v6on, files)
	}
	if to := routes["lo"]; to != "" {
		var u unit
		u.section("Match", "Name=lo")
		files[NetworkPrefix+"lo.network"] = u.String() + to
	}
	return files
}

// metrics are those of the default routes of the uplinks, by device: the first one is the best. One uplink alone has none.
func metrics(d *model.Document) map[string]int {
	out := map[string]int{}
	if list := d.Uplinks(); len(list) > 1 {
		i := d.Index()
		for n, id := range list {
			out[i[id].Data.(*model.Interface).Link()] = (n + 1) * 100
		}
	}
	return out
}

func network(n *model.Interface, vlans []string, routes string, v6on bool, metric int) string {
	ranked := func(key string, lines ...string) []string {
		if metric != 0 {
			lines = append(lines, fmt.Sprintf("%s=%d", key, metric))
		}
		return lines
	}

	v4, v6 := n.IPv4, n.IPv6
	if !v6on {
		v6 = model.Addressing{}
	}
	var u unit
	u.section("Match", "Name="+n.Link())
	link := []string{"RequiredForOnline=no"}
	if n.MTU != 0 {
		link = append(link, fmt.Sprintf("MTUBytes=%d", n.MTU))
	}
	u.section("Link", link...)

	dhcp := map[[2]bool]string{{}: "no", {true, false}: "ipv4", {false, true}: "ipv6", {true, true}: "yes"}[[2]bool{v4.Mode == model.ModeDHCP, v6.Mode == model.ModeDHCP}]
	advertised := v6.Mode == model.ModeDHCP || v6.Mode == model.ModeAuto
	advertise := n.Advertise && v6.Mode == model.ModeStatic
	lines := []string{
		"DHCP=" + dhcp,
		// written also when it is off: the default of the kernel depends on forwarding
		"IPv6AcceptRA=" + yes(advertised),
		"IPv6PrivacyExtensions=no",
		"LinkLocalAddressing=" + map[bool]string{true: "ipv6", false: "no"}[v6.Mode != model.ModeOff],
		"LLMNR=no", "MulticastDNS=no",
		"IPv6SendRA=" + yes(advertise),
	}
	if v4.Mode == model.ModeStatic || v6.Mode == model.ModeStatic || len(vlans) > 0 {
		lines = append(lines, "ConfigureWithoutCarrier=yes") // the address of the console does not depend on a cable
	}
	lines = append(lines, vlans...)
	for _, a := range static(n, v6on) {
		lines = append(lines, "Address="+a.String())
	}
	u.section("Network", lines...)

	// names, domains and time are settings of the firewall, never of the network it is connected to
	if v4.Mode == model.ModeDHCP {
		u.section("DHCPv4", ranked("RouteMetric", "UseDNS=no", "UseNTP=no", "UseHostname=no", "UseDomains=no", "UseGateway="+yes(v4.DefaultRoute), "UseRoutes="+yes(v4.DefaultRoute))...)
	}
	if v6.Mode == model.ModeDHCP {
		u.section("DHCPv6", "UseDNS=no", "UseNTP=no", "UseHostname=no", "UseDomains=no", "UseDelegatedPrefix=no")
	}
	if advertised {
		ra := ranked("RouteMetric", "UseDNS=no", "UseDomains=no", "UseGateway="+yes(v6.DefaultRoute), "UseRoutePrefix=no")
		if v6.Mode == model.ModeDHCP {
			ra = append(ra, "DHCPv6Client=always", "UseAutonomousPrefix=no")
		} else {
			ra = append(ra, "DHCPv6Client=no")
		}
		u.section("IPv6AcceptRA", ra...)
	}
	if advertise {
		ra := []string{"EmitDomains=no", "EmitDNS=" + yes(len(n.AdvertiseDNS) > 0)}
		for _, a := range n.AdvertiseDNS {
			ra = append(ra, "DNS="+a.String())
		}
		u.section("IPv6SendRA", ra...)
		u.section("IPv6Prefix", "Prefix="+v6.Address.Masked().String())
	}
	for _, a := range []model.Addressing{v4, v6} {
		if a.Mode == model.ModeStatic && a.Gateway.IsValid() {
			u.section("Route", ranked("Metric", "Gateway="+a.Gateway.String())...)
		}
	}
	return u.String() + routes
}

// Link is a device that the configuration needs, with the addresses that do not depend on another machine.
type Link struct {
	Name, Card string // the same, without a tag
	Tag        uint16
	Addresses  []netip.Prefix
}

// Links lists the devices of the enabled interfaces.
func Links(d *model.Document) (out []Link) {
	v6on := d.Index()["system"].Data.(*model.System).IPv6
	for _, o := range d.Objects {
		if n, ok := o.Data.(*model.Interface); ok && n.Enabled {
			out = append(out, Link{n.Link(), n.Device, n.VLAN, static(n, v6on)})
		}
	}
	return
}

// static lists the fixed addresses of an interface, the primary of each family first.
func static(n *model.Interface, v6on bool) []netip.Prefix {
	var out []netip.Prefix
	for _, a := range []model.Addressing{n.IPv4, n.IPv6} {
		if a.Mode == model.ModeStatic {
			out = append(out, a.Address)
		}
	}
	for _, x := range n.Additional {
		out = append(out, x.Address)
	}
	return slices.DeleteFunc(out, func(p netip.Prefix) bool { return p.Addr().Is6() && !v6on })
}

// routes gives the static routes of each device; those to nowhere go to "lo".
func (r *renderer) routes(d *model.Document, v6on bool) map[string]string {
	out := map[string]string{}
	add := func(device string, to netip.Prefix, metric uint32, lines ...string) {
		if metric != 0 {
			lines = append(lines, fmt.Sprintf("Metric=%d", metric))
		}
		var u unit
		u.section("Route", append([]string{"Destination=" + to.String()}, lines...)...)
		out[device] += u.String()
	}
	for _, o := range d.Objects {
		x, ok := o.Data.(*model.Route)
		if !ok || !x.Enabled {
			continue
		}
		for _, v6 := range []bool{false, true} {
			to, ok := r.network(x.Network, v6)
			if !ok || v6 && !v6on {
				continue
			}
			switch x.Type {
			case "blackhole":
				add("lo", to, x.Metric, "Type=blackhole")
			case "interface":
				if n := r.index[x.Interface].Data.(*model.Interface); n.Enabled {
					add(n.Link(), to, x.Metric, "Scope=link")
				}
			case "gateway":
				if by, ok := r.one(x.Gateway, v6); ok {
					if device := r.behind(d, by); device != "" {
						add(device, to, x.Metric, "Gateway="+by.String())
					}
				}
			}
		}
	}
	return out
}

// behind is the device whose network has an address. When none has it, it can only be one that did not get its network
// yet.
func (r *renderer) behind(d *model.Document, a netip.Addr) string {
	dynamic := ""
	for _, o := range d.Objects {
		n, ok := o.Data.(*model.Interface)
		if !ok || !n.Enabled {
			continue
		}
		known := r.addresses(n, a.Is6())
		for _, x := range n.Additional {
			known = append(known, x.Address)
		}
		if slices.ContainsFunc(known, func(p netip.Prefix) bool { return p.Contains(a) }) {
			return n.Link()
		}
		mode := n.IPv4.Mode
		if a.Is6() {
			mode = n.IPv6.Mode
		}
		if dynamic == "" && mode != model.ModeOff && mode != model.ModeStatic {
			dynamic = n.Link()
		}
	}
	return dynamic
}
