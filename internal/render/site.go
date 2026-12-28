package render

import (
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"net/netip"
	"strings"

	"go-astaro/internal/model"
)

// tunnels are the enabled connections to other firewalls.
func tunnels(d *model.Document) (out []model.Tunnel) {
	for _, o := range d.Objects {
		if x, ok := o.Data.(model.Tunnel); ok && x.On() {
			out = append(out, x)
		}
	}
	return
}

// networks of one family in a list of definitions, as few as possible and apart from each other.
func (r *renderer) networks(v6 bool, ids ...model.ID) (out []netip.Prefix) {
	for _, p := range r.places(ids...) {
		if p.v6 == v6 {
			for _, s := range p.spans {
				out = append(out, prefixes(s)...)
			}
		}
	}
	return
}

// tunnelMTU leaves room for the headers of IPsec over IPv6 and NAT, also on a line of 1492 bytes.
const tunnelMTU = 1400

// interfaceID joins the device of an IPsec connection to its policies in the kernel.
func interfaceID(x *model.IPsec) string { return fmt.Sprint(1000 + int(x.Slot)) }

// tunnelNetwork gives the files of the device. The device and its routes stay while the tunnel is down: what goes to
// the other end is then dropped, and never leaves by the Internet in clear.
func (r *renderer) tunnelNetwork(x model.Tunnel, v6on bool, files map[string]string) {
	var dev, u unit
	link := []string{"RequiredForOnline=no"}
	if s, ok := x.(*model.IPsec); ok {
		dev.section("NetDev", "Name="+x.Link(), "Kind=xfrm")
		dev.section("Xfrm", "InterfaceId="+interfaceID(s), "Independent=yes")
		link = append(link, fmt.Sprintf("MTUBytes=%d", tunnelMTU))
	} else {
		dev.section("NetDev", "Name="+x.Link(), "Kind=tun")
	}
	files[NetworkPrefix+x.Link()+".netdev"] = dev.String()
	u.section("Match", "Name="+x.Link())
	u.section("Link", link...)
	u.section("Network", "DHCP=no", "IPv6AcceptRA=no", "LinkLocalAddressing=no", "LLMNR=no", "MulticastDNS=no", "ConfigureWithoutCarrier=yes")
	_, remote := x.Ends()
	for _, v6 := range []bool{false, true} {
		if v6 && !v6on {
			continue
		}
		for _, n := range r.networks(v6, remote...) {
			u.section("Route", "Destination="+n.String(), "Scope="+map[bool]string{false: "link", true: "global"}[v6])
		}
	}
	files[NetworkPrefix+x.Link()+".network"] = u.String()
}

// tunnelRules opens the ports, lets the networks of both ends reach each other, and drops what comes out of the tunnel
// with a source that is not behind it.
func (r *renderer) tunnelRules(x model.Tunnel, raw, away, input, forward *chain) {
	near, far := x.Ends()
	for _, v6 := range []bool{false, true} {
		var list []string
		for _, n := range r.networks(v6, far...) {
			list = append(list, n.String())
		}
		what := "meta nfproto " + map[bool]string{false: "ipv4", true: "ipv6"}[v6]
		if list != nil {
			what = fmt.Sprintf("%s saddr != { %s }", ipWord[v6], strings.Join(list, ", "))
		}
		if list != nil {
			// whatever route the network of an interface offers, these never leave in clear
			away.add("oifname != %q %s daddr { %s } %s", x.Link(), ipWord[v6], strings.Join(list, ", "), r.sink("drop", "", false))
		}
		raw.add("iifname %q %s %s", x.Link(), what, r.sink("drop", "spoofed", true))
	}
	switch x := x.(type) {
	case *model.Site:
		if x.Role == model.SiteServer {
			input.add("%s dport %d accept", x.Protocol, x.Port)
		}
	case *model.IPsec:
		from := x.Gateway // a name without an address matches nothing
		if from == "" {
			from = model.Any
		}
		input.all(r.combine(r.places(from), r.places(model.Any), []traffic{{"udp", "udp dport { 500, 4500 }"}, {"", "meta l4proto esp"}}), "accept")
	}
	if !x.Automatic() {
		return
	}
	local, remote := r.places(near...), r.places(far...)
	for i := range remote {
		remote[i].dev = x.Link()
	}
	foreign := func(p place) bool { return !p.own }
	forward.all(r.combine(only(local, foreign), remote, []traffic{{}}), "accept")
	forward.all(r.combine(remote, only(local, foreign), []traffic{{}}), "accept")
	input.all(r.combine(remote, only(local, func(p place) bool { return p.own }), []traffic{{}}), "accept")
}

// segments limits TCP to what fits in the tunnels of IPsec, in both directions: many networks lose the ICMP messages
// that would tell so. OpenVPN does it by itself.
func segments(d *model.Document) string {
	var c chain
	for _, x := range tunnels(d) {
		if _, ok := x.(*model.IPsec); ok {
			for _, way := range []string{"iifname", "oifname"} {
				for _, f := range []struct {
					family  string
					headers int
				}{{"ipv4", 40}, {"ipv6", 60}} {
					most := tunnelMTU - f.headers
					c.add("%s %q meta nfproto %s tcp flags syn tcp option maxseg size > %d tcp option maxseg size set %d", way, x.Link(), f.family, most, most)
				}
			}
		}
	}
	return c.String()
}

// Connection is what strongSwan gets for one tunnel; the key is added by the agent.
type Connection struct {
	Config   map[string]any
	Owners   []string // of the key
	Address  string   // of the gateway, when it is known
	Children []string
}

// IPsecConnection gives the parameters of a connection in the words of strongSwan. There is a child for each pair of
// networks: IKEv1 and many devices accept only one.
func IPsecConnection(x *model.IPsec, d *model.Document, f Facts) Connection {
	r := &renderer{facts: f, index: d.Index()}
	v6on := r.index["system"].Data.(*model.System).IPv6
	p := x.Parameters()
	ike := p.IKEEncryption + "-" + p.IKEIntegrity + "-" + p.IKEGroup
	if model.Combined(p.IKEEncryption) {
		ike = p.IKEEncryption + "-prf" + p.IKEIntegrity + "-" + p.IKEGroup
	}
	esp := p.ESPEncryption
	if !model.Combined(esp) {
		esp += "-" + p.ESPIntegrity
	}
	if p.ESPGroup != "" {
		esp += "-" + p.ESPGroup
	}
	number := interfaceID(x)
	out := Connection{}
	address, remoteID, v6 := "%any", x.RemoteID, false
	if gw := r.index[x.Gateway]; gw != nil {
		switch h := gw.Data.(type) {
		case *model.DNSHost:
			address = h.Hostname
		case *model.Host:
			a := h.IPv4
			if v6 = !a.IsValid(); v6 {
				a = h.IPv6
			}
			address = a.String()
			out.Address = address
		}
	}
	auth, peer := "psk", (*x509.Certificate)(nil)
	if x.ByCertificate() {
		auth = "pubkey"
		peer, _ = x.Peer() // valid: the document is
	}
	if remoteID == "" && peer != nil {
		remoteID = "asn1dn:#" + hex.EncodeToString(peer.RawSubject)
	}
	if remoteID == "" {
		remoteID = address
	}
	out.Owners = []string{remoteID}
	if x.IKE == "ikev1" && remoteID != address { // it needs the key before it knows the identity
		out.Owners = append(out.Owners, address)
	}
	children := map[string]any{}
	near, far := x.Ends()
	for _, six := range []bool{false, true} {
		if six && !v6on {
			continue
		}
		for _, l := range r.networks(six, near...) {
			for _, m := range r.networks(six, far...) {
				name := fmt.Sprintf("%s = %s", l, m)
				out.Children = append(out.Children, name)
				children[name] = map[string]any{"local_ts": []string{l.String()}, "remote_ts": []string{m.String()}, "esp_proposals": []string{esp},
					"rekey_time": fmt.Sprintf("%ds", p.ESPLifetime), "dpd_action": "clear", "mode": "tunnel"}
			}
		}
	}
	local, remote := map[string]any{"auth": auth}, map[string]any{"auth": auth, "id": remoteID}
	if peer != nil { // no other one, whoever signed it; the name of this end is that of its certificate
		remote["certs"] = []string{string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: peer.Raw}))}
	} else if x.LocalID != "" {
		local["id"] = x.LocalID
	}
	out.Config = map[string]any{
		"version": strings.TrimPrefix(x.IKE, "ikev"), "remote_addrs": []string{address}, "proposals": []string{ike},
		"if_id_in": number, "if_id_out": number, "mobike": "no", "aggressive": "no", "unique": "replace", "keyingtries": "1",
		"dpd_delay": "15s", "dpd_timeout": "60s", "rekey_time": fmt.Sprintf("%ds", p.IKELifetime),
		"local": local, "remote": remote, "children": children,
	}
	if n, ok := r.index[x.Interface].Data.(*model.Interface); ok && address != "%any" {
		if gw, ok := r.index[x.Gateway].Data.(*model.Host); ok && gw != nil {
			if as := r.addresses(n, v6); len(as) > 0 { // a name can be of either family: the routes decide
				out.Config["local_addrs"] = []string{as[0].Addr().String()}
			}
		}
	}
	return out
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
