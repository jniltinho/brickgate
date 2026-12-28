package render

import (
	"brickgate/internal/model"
	"fmt"
	"strings"
)

func siteTunnel(x *model.Site) tunnel {
	return tunnel{
		device: func(dev *unit) { dev.section("NetDev", "Name="+x.Link(), "Kind=tun") },
		open: func(r *renderer, input *chain) {
			if x.Role == model.SiteServer {
				r.entrance(input, x.Protocol, x.Port, x.Address)
			}
		},
	}
}

// SiteRemote is where the client end finds the server.
type SiteRemote struct {
	Host     string `json:"host"`
	Port     uint16 `json:"port"`
	Protocol string `json:"protocol"`
}

// SiteTunnel is the configuration of OpenVPN for one tunnel, with its files in dir and the fingerprint of the
// certificate of the other end. The packet filter opens only its address. When the connection is lost the program ends, and the agent starts it again.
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
