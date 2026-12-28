package render

import (
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"brickgate/internal/model"
)

const (
	// UsageAddress is where ntopng answers, for this machine only.
	UsageAddress = "127.0.0.1:3000"
	// UsageDir is where ntopng may write; it is emptied at each start.
	UsageDir = "/var/lib/brickgate-usage"
	// UsageSocket is of the Redis that only ntopng uses.
	UsageSocket = "/run/brickgate-usage/redis.sock"
)

// Usage gives the options of ntopng for a machine with this memory in bytes; empty when it is off. No secret is in it.
func Usage(d *model.Document, f Facts, memory uint64) string {
	r := &renderer{facts: f, index: d.Index()}
	x := r.index["usage"].Data.(*model.Usage)
	if !x.Enabled {
		return ""
	}
	v6on := r.index["system"].Data.(*model.System).IPv6
	var b strings.Builder
	var devices []string
	var local []netip.Prefix
	for _, id := range x.Interfaces {
		n := r.index[id].Data.(*model.Interface)
		devices = append(devices, n.Link())
		fmt.Fprintf(&b, "-i=%s\n", n.Link())
		known := append(r.addresses(n, false), r.addresses(n, true)...)
		for _, a := range n.Additional {
			known = append(known, a.Address)
		}
		local = append(local, known...)
	}
	// also what is behind a router inside, or its hosts would count as those of the Internet
	for _, o := range d.Objects {
		x, ok := o.Data.(*model.Route)
		if !ok || !x.Enabled {
			continue
		}
		for _, v6 := range []bool{false, true} {
			to, ok := r.network(x.Network, v6)
			if !ok || to.Bits() == 0 {
				continue
			}
			device := ""
			switch x.Type {
			case "interface":
				device = r.index[x.Interface].Data.(*model.Interface).Link()
			case "gateway":
				if by, ok := r.one(x.Gateway, v6); ok {
					device = r.behind(d, by)
				}
			}
			if slices.Contains(devices, device) {
				local = append(local, to)
			}
		}
	}
	var networks []string
	for _, p := range local {
		if s := p.Masked().String(); (v6on || p.Addr().Is4()) && !slices.Contains(networks, s) {
			networks = append(networks, s)
		}
	}
	slices.Sort(networks)
	if len(networks) == 0 {
		networks = []string{"127.0.0.0/8"} // without any, ntopng takes every private network for a local one
	}
	hosts, flows := UsageSize(memory)
	fmt.Fprintf(&b, "-m=%s\n-w=%s\n-W=0\n-r=%s\n-n=2\n-d=%s\n--offline\n--no-promisc\n-B=not vlan\n-x=%d\n-X=%d\n--limit-resources\n",
		strings.Join(networks, ","), UsageAddress, UsageSocket, UsageDir, hosts, flows)
	return b.String()
}

// UsageSize is how many hosts and flows ntopng holds on a machine with this memory. More are not counted.
func UsageSize(memory uint64) (hosts, flows int) {
	if memory >= 4e9 {
		return 16384, 131072
	}
	return 4096, 32768
}
