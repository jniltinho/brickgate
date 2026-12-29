package render

import (
	"brickgate/internal/model"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"strings"
)

// TunnelMTU leaves room for the headers of IPsec and WireGuard over IPv6 and NAT, also on a line of 1492 bytes.
const TunnelMTU = 1400

// interfaceID joins the device of an IPsec connection to its policies in the kernel.
func interfaceID(x *model.IPsec) string { return fmt.Sprint(1000 + int(x.Slot)) }

func ipsecTunnel(x *model.IPsec) tunnel {
	return tunnel{
		device: func(dev *unit) {
			dev.section("NetDev", "Name="+x.Link(), "Kind=xfrm")
			dev.section("Xfrm", "InterfaceId="+interfaceID(x), "Independent=yes")
		},
		mtu: TunnelMTU,
		open: func(r *renderer, input *chain) {
			from := x.Gateway // a name without an address matches nothing
			if from == "" {
				from = model.Any
			}
			input.all(r.combine(r.places(from), r.places(model.Any), []traffic{{"udp", "udp dport { 500, 4500 }"}, {"", "meta l4proto esp"}}), "accept")
		},
	}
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
