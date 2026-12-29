package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"brickgate/internal/render"
)

// networkTime is how long networkd has to put the addresses that do not depend on another machine.
const networkTime = 10 * time.Second

// Link is a network device as it is now.
type Link struct {
	Name      string         `json:"name"`
	Card      string         `json:"card,omitempty"` // that carries a VLAN
	Tag       uint16         `json:"tag,omitempty"`
	MAC       string         `json:"mac,omitempty"`
	Up        bool           `json:"up"`
	Carrier   bool           `json:"carrier"`
	Addresses []netip.Prefix `json:"addresses"`
	Gateways  []netip.Addr   `json:"gateways,omitempty"` // of its default routes
	Received  uint64         `json:"received"`           // bytes since the start
	Sent      uint64         `json:"sent"`
	Defaults  []Default      `json:"-"` // default routes, the best first
	Kind      string         `json:"-"` // bridge, bond, vlan...; empty for a card
	Dynamic   []netip.Prefix `json:"-"` // the addresses that another machine gave
	usable    []netip.Prefix
}

// Default is a default route. Ours is the one of the uplink in use, beside that of networkd.
type Default struct {
	Device  string
	Gateway netip.Addr
	Ours    bool
}

// What tells the route of the uplink in use from the others; its metric is better than those of render.Network.
const (
	uplinkProtocol = "201"
	uplinkMetric   = "50"
)

// DefaultRoute implements System.
func (l Linux) DefaultRoute(v6 bool, device string, gateway netip.Addr) error {
	family := map[bool]string{false: "-4", true: "-6"}[v6]
	if device == "" {
		_, err := l.run("", "ip", family, "route", "del", "default", "proto", uplinkProtocol, "metric", uplinkMetric)
		if err != nil && strings.Contains(err.Error(), "No such process") {
			return nil
		}
		return err
	}
	_, err := l.run("", "ip", family, "route", "replace", "default", "via", gateway.String(), "dev", device, "proto", uplinkProtocol, "metric", uplinkMetric)
	return err
}

func (l Linux) dir() string {
	if l.Dir == "" {
		return "/etc/systemd/network"
	}
	return l.Dir
}

// Links implements System.
func (l Linux) Links() ([]Link, error) {
	out, err := l.run("", "ip", "-j", "-d", "-s", "address", "show")
	if err != nil {
		return nil, err
	}
	var in []struct {
		Name  string   `json:"ifname"`
		Card  string   `json:"link"`
		Type  string   `json:"link_type"`
		MAC   string   `json:"address"`
		Flags []string `json:"flags"`
		Info  struct {
			Kind string `json:"info_kind"`
			Data struct {
				ID uint16 `json:"id"`
			} `json:"info_data"`
		} `json:"linkinfo"`
		Stats struct {
			RX, TX struct{ Bytes uint64 }
		} `json:"stats64"`
		Addrs []struct {
			Local      netip.Addr `json:"local"`
			Length     int        `json:"prefixlen"`
			Dynamic    bool       `json:"dynamic"`
			Tentative  bool       `json:"tentative"`
			Temporary  bool       `json:"temporary"`
			Deprecated bool       `json:"deprecated"`
		} `json:"addr_info"`
	}
	if err := json.Unmarshal([]byte(out), &in); err != nil {
		return nil, fmt.Errorf("ip address: %w", err)
	}
	links := make([]Link, len(in))
	for i, n := range in {
		x := Link{Name: n.Name, Up: slices.Contains(n.Flags, "UP"), Carrier: slices.Contains(n.Flags, "LOWER_UP"),
			Kind: n.Info.Kind, Received: n.Stats.RX.Bytes, Sent: n.Stats.TX.Bytes, Addresses: []netip.Prefix{}}
		if n.Type == "ether" {
			x.MAC = n.MAC
		}
		if n.Info.Kind == "vlan" {
			x.Card, x.Tag = n.Card, n.Info.Data.ID
		}
		for _, a := range n.Addrs {
			if !a.Local.IsValid() {
				continue
			}
			p := netip.PrefixFrom(a.Local, a.Length)
			x.Addresses = append(x.Addresses, p)
			if a.Dynamic {
				x.Dynamic = append(x.Dynamic, p)
			}
			if !a.Tentative && !a.Temporary && !a.Deprecated {
				x.usable = append(x.usable, p)
			}
		}
		links[i] = x
	}
	for _, family := range []string{"-4", "-6"} {
		out, err := l.run("", "ip", "-j", family, "route", "show", "default")
		if err != nil {
			return nil, err
		}
		var routes []struct {
			Gateway  netip.Addr `json:"gateway"`
			Device   string     `json:"dev"`
			Protocol string     `json:"protocol"`
		}
		if out = strings.TrimSpace(out); out != "" {
			if err := json.Unmarshal([]byte(out), &routes); err != nil {
				return nil, fmt.Errorf("ip route: %w", err)
			}
		}
		for _, r := range routes {
			if i := slices.IndexFunc(links, func(x Link) bool { return x.Name == r.Device }); i >= 0 && r.Gateway.IsValid() {
				links[i].Defaults = append(links[i].Defaults, Default{r.Device, r.Gateway, r.Protocol == uplinkProtocol})
				if !slices.Contains(links[i].Gateways, r.Gateway) {
					links[i].Gateways = append(links[i].Gateways, r.Gateway)
				}
			}
		}
	}
	return links, nil
}

// Files implements System.
func (l Linux) Files() (map[string]string, error) {
	paths, err := filepath.Glob(filepath.Join(l.dir(), render.NetworkPrefix+"*"))
	files := map[string]string{}
	for _, p := range paths {
		b, e := os.ReadFile(p)
		err = errors.Join(err, e)
		files[filepath.Base(p)] = string(b)
	}
	return files, err
}

// Network implements System.
func (l Linux) Network(files map[string]string, want []render.Link) error {
	have, err := l.Files()
	if err != nil {
		return err
	}
	live, err := l.Links()
	if err != nil {
		return err
	}
	// networkd neither removes a VLAN device nor changes its tag, and makes a new one only when it is gone before the reload
	for _, x := range live {
		_, ours := have[render.NetworkPrefix+x.Name+".netdev"]
		_, stays := files[render.NetworkPrefix+x.Name+".netdev"]
		// networkd leaves an MTU that is no longer asked for on the device
		name, mtu := render.NetworkPrefix+x.Name+".network", "\nMTUBytes="
		usual := strings.Contains(have[name], mtu) && !strings.Contains(files[name], mtu)
		if usual && !ours {
			if _, err := l.run("", "ip", "link", "set", x.Name, "mtu", "1500"); err != nil {
				return err
			}
		}
		wrong := slices.ContainsFunc(want, func(w render.Link) bool {
			return w.Tag != 0 && w.Name == x.Name && (w.Tag != x.Tag || w.Card != x.Card)
		})
		if ours && (!stays || usual) || wrong { // a new VLAN takes the MTU of its card
			if _, err := l.run("", "ip", "link", "delete", x.Name); err != nil {
				return err
			}
		}
	}
	if err := l.write(files); err != nil {
		return err
	}
	if _, err := l.run("", "networkctl", "reload"); err != nil {
		return err
	}
	for _, x := range live { // a card that is not used any more is off
		name := render.NetworkPrefix + x.Name + ".network"
		_, ours := have[name]
		_, stays := files[name]
		_, made := have[render.NetworkPrefix+x.Name+".netdev"] // deleted above
		if ours && !stays && !made && x.Tag == 0 && x.Name != "lo" {
			if _, err := l.run("", "ip", "link", "set", x.Name, "down"); err != nil {
				return err
			}
		}
	}
	for start := time.Now(); ; time.Sleep(100 * time.Millisecond) {
		if live, err = l.Links(); err != nil {
			return err
		}
		missing := missing(live, want)
		if missing == "" {
			return l.linkLocal(files, live)
		}
		if time.Since(start) > networkTime {
			return errors.New("the network did not get " + missing)
		}
	}
}

// linkLocal gives a card that lost its link-local address, and stayed up, another one: networkd leaves that to the
// kernel, which makes one only when the card goes up. Without it the kernel finds no neighbour for a forwarded IPv6
// packet, although the firewall itself reaches every host.
func (l Linux) linkLocal(files map[string]string, live []Link) error {
	for _, x := range live {
		if !strings.Contains(files[render.NetworkPrefix+x.Name+".network"], "\nLinkLocalAddressing=ipv6\n") {
			continue
		}
		out, err := l.run("", "ip", "-6", "-o", "address", "show", "dev", x.Name, "scope", "link")
		if err != nil {
			return err
		}
		if strings.TrimSpace(out) != "" {
			continue
		}
		for _, mode := range []string{"1", "0"} { // none, and again from the hardware address
			if _, err := l.run("", "sysctl", "-qw", "net/ipv6/conf/"+x.Name+"/addr_gen_mode="+mode); err != nil {
				return err
			}
		}
	}
	return nil
}

// write replaces the files, without telling networkd.
func (l Linux) write(files map[string]string) error {
	have, err := l.Files()
	if err != nil {
		return err
	}
	for name, text := range files {
		if have[name] != text {
			if err := replace(filepath.Join(l.dir(), name), []byte(text), 0o644); err != nil {
				return err
			}
		}
	}
	for name := range have {
		if _, ok := files[name]; !ok {
			if err := os.Remove(filepath.Join(l.dir(), name)); err != nil {
				return err
			}
		}
	}
	return nil
}

// missing names the first device or fixed address that is not there. A card that the machine does not have is no
// reason to refuse the others: the console shows it.
func missing(live []Link, want []render.Link) string {
	for _, w := range want {
		if !slices.ContainsFunc(live, func(x Link) bool { return x.Name == w.Card }) {
			continue
		}
		i := slices.IndexFunc(live, func(x Link) bool { return x.Name == w.Name })
		if i < 0 || live[i].Tag != w.Tag {
			return w.Name
		}
		for _, a := range w.Addresses {
			if !slices.Contains(live[i].Addresses, a) {
				return a.String() + " on " + w.Name
			}
		}
	}
	return ""
}

// replace writes a file completely, or leaves the one that was there.
func replace(path string, content []byte, mode os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name()) // gone after the rename
	_, err = f.Write(content)
	if err = errors.Join(err, f.Chmod(mode), f.Sync(), f.Close()); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return err
	}
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}
