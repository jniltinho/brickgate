package render

import (
	"fmt"
	"net/netip"
	"strings"

	"go-astaro/internal/model"
)

// site is one end of a tunnel to another firewall, with what it needs to filter.
type site struct {
	model.Object
	*model.Site
}

func sites(d *model.Document) (out []site) {
	for _, o := range d.Objects {
		if x, ok := o.Data.(*model.Site); ok && x.Enabled {
			out = append(out, site{o, x})
		}
	}
	return
}

// remote are the networks behind the other end, as few as possible and apart from each other.
func (r *renderer) remote(x *model.Site, v6 bool) (out []netip.Prefix) {
	for _, p := range r.places(x.Remote...) {
		if p.v6 == v6 {
			for _, s := range p.spans {
				out = append(out, prefixes(s)...)
			}
		}
	}
	return
}

// siteNetwork gives the files of the device. The device and its routes stay while the tunnel is down: what goes to the
// other end is then dropped, and never leaves by the Internet in clear.
func (r *renderer) siteNetwork(x *model.Site, v6on bool, files map[string]string) {
	var dev, u unit
	dev.section("NetDev", "Name="+x.Link(), "Kind=tun")
	files[NetworkPrefix+x.Link()+".netdev"] = dev.String()
	u.section("Match", "Name="+x.Link())
	u.section("Link", "RequiredForOnline=no")
	u.section("Network", "DHCP=no", "IPv6AcceptRA=no", "LinkLocalAddressing=no", "LLMNR=no", "MulticastDNS=no", "ConfigureWithoutCarrier=yes")
	for _, v6 := range []bool{false, true} {
		if v6 && !v6on {
			continue
		}
		for _, n := range r.remote(x, v6) {
			u.section("Route", "Destination="+n.String(), "Scope="+map[bool]string{false: "link", true: "global"}[v6])
		}
	}
	files[NetworkPrefix+x.Link()+".network"] = u.String()
}

// siteRules opens the port of a server, lets the networks of both ends reach each other, and drops what comes out of
// the tunnel with a source that is not behind it.
func (r *renderer) siteRules(x site, raw, input, forward *chain) {
	for _, v6 := range []bool{false, true} {
		var list []string
		for _, n := range r.remote(x.Site, v6) {
			list = append(list, n.String())
		}
		what := "meta nfproto " + map[bool]string{false: "ipv4", true: "ipv6"}[v6]
		if list != nil {
			what = fmt.Sprintf("%s saddr != { %s }", ipWord[v6], strings.Join(list, ", "))
		}
		raw.add("iifname %q %s %s", x.Link(), what, r.sink("drop", "spoofed", true))
	}
	if x.Role == model.SiteServer {
		input.add("%s dport %d accept", x.Protocol, x.Port)
	}
	if !x.AutoRule {
		return
	}
	local, remote := r.places(x.Local...), r.places(x.Remote...)
	for i := range remote {
		remote[i].dev = x.Link()
	}
	foreign := func(p place) bool { return !p.own }
	forward.all(r.combine(only(local, foreign), remote, []traffic{{}}), "accept")
	forward.all(r.combine(remote, only(local, foreign), []traffic{{}}), "accept")
	input.all(r.combine(remote, only(local, func(p place) bool { return p.own }), []traffic{{}}), "accept")
}

// SiteRemote is where the client end finds the server.
type SiteRemote struct {
	Host     string `json:"host"`
	Port     uint16 `json:"port"`
	Protocol string `json:"protocol"`
}

// SiteTunnel is the configuration of OpenVPN for one tunnel, with its files in dir and the fingerprint of the
// certificate of the other end. When the connection is lost the program ends, and the agent starts it again.
func SiteTunnel(x *model.Site, dir, peer string, to SiteRemote) string {
	lines := []string{"dev " + x.Link(), "dev-type tun", "mode p2p"}
	if x.Role == model.SiteServer {
		lines = append(lines, "tls-server", "dh none", "proto "+map[string]string{"udp": "udp6", "tcp": "tcp6-server"}[x.Protocol], fmt.Sprintf("port %d", x.Port), "float")
		if x.Protocol == "udp" {
			lines = append(lines, "multihome")
		}
	} else {
		lines = append(lines, siteClient(to)...)
	}
	return strings.Join(append(lines,
		"cert "+dir+"/self.crt", "key "+dir+"/self.key", "tls-crypt "+dir+"/tls-crypt.key", "peer-fingerprint "+peer,
		"tls-version-min 1.2", "data-ciphers "+ciphers, "allow-compression no", "disable-dco",
		"ping 10", "ping-restart 60", "remap-usr1 SIGTERM",
		"management "+dir+"/management unix", "management-client",
		"user nobody", "group nogroup", "persist-key", "persist-tun", "suppress-timestamps", "verb 1"), "\n") + "\n"
}

func siteClient(to SiteRemote) []string {
	return []string{"tls-client", "proto " + map[string]string{"udp": "udp", "tcp": "tcp-client"}[to.Protocol], fmt.Sprintf("remote %s %d", to.Host, to.Port), "nobind"}
}

// SiteFile is the file for the other end without its certificate and keys. Any OpenVPN from 2.6 on understands it.
func SiteFile(x *model.Site) string {
	return strings.Join(append([]string{"dev tun", "mode p2p"}, append(siteClient(SiteRemote{x.PublicHost, x.Port, x.Protocol}),
		"tls-version-min 1.2", "data-ciphers "+ciphers, "ping 10", "ping-restart 60", "persist-key", "persist-tun", "verb 3")...), "\n") + "\n"
}
