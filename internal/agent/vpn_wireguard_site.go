package agent

import (
	"errors"
	"log/slog"
	"net/netip"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"brickgate/internal/model"
	"brickgate/internal/render"
)

const (
	// alive is how long the keys of a handshake are valid; an end with the sign of life makes one every two minutes
	alive = 3 * time.Minute
	// retry is how long the kernel gets to reach an address of the gateway before the agent sets one again
	retry = 30 * time.Second
	// siteKey is the file of the private key of a connection, beside those of the other tunnels
	siteKey = "wireguard.key"
)

// wgSite is one connection as it is in the kernel.
type wgSite struct {
	link, conf string
	gateway    netip.Addr // in use
	set        time.Time
	last       time.Time // handshake that the kernel told
	seen       time.Time // when it was, by a clock that nobody sets
	up         bool
	problem    string
}

// wgSites keeps a device of WireGuard for each connection to another firewall, so that a change of one does not touch
// the others.
type wgSites struct {
	sys   System
	dir   string
	names *names

	mu   sync.Mutex
	doc  *model.Document
	have map[model.ID]*wgSite
}

func newWGSites(sys System, dir string, n *names) *wgSites {
	return &wgSites{sys: sys, dir: filepath.Join(dir, "sites"), names: n, have: map[model.ID]*wgSite{}}
}

func (s *wgSites) key(id model.ID, create bool) (private, public string, err error) {
	return keyPair(filepath.Join(s.dir, string(id), siteKey), create)
}

func wireguardSites(d *model.Document) map[model.ID]*model.WireGuardSite {
	out := map[model.ID]*model.WireGuardSite{}
	if d != nil {
		for _, o := range d.Objects {
			if x, ok := o.Data.(*model.WireGuardSite); ok {
				out[o.ID] = x
			}
		}
	}
	return out
}

// check refuses the likely mistake of entering the key of this end as that of the other: only the agent knows it.
func (s *wgSites) check(d *model.Document) error {
	var issues model.Issues
	list := wireguardSites(d)
	for id := range list {
		_, own, _ := s.key(id, false) // a damaged one is shown in the state
		for at, x := range list {
			if own != "" && x.Key == own {
				issues = append(issues, model.Issue{Object: at, Name: d.Index()[at].Name, Field: "key", Message: "this is the key of this firewall: the one of the other end is needed"})
			}
		}
	}
	if issues != nil {
		return issues
	}
	return nil
}

// use follows the configuration in use.
func (s *wgSites) use(d *model.Document, _ render.Facts) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.doc = d
	s.follow()
}

// again looks whether the tunnels are up, follows the names of the gateways, and makes what is missing.
func (s *wgSites) again() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.doc != nil {
		s.follow()
	}
}

func (s *wgSites) follow() {
	links, err := s.sys.Links()
	if err != nil {
		slog.Error("the devices of the WireGuard connections", "err", err)
		return
	}
	there := map[string]bool{}
	for _, l := range links {
		if strings.HasPrefix(l.Name, model.DevicePrefix+"w") {
			there[l.Name] = true
		}
	}
	keep := map[string]bool{}
	for id, x := range wireguardSites(s.doc) {
		private, _, err := s.key(id, true) // also when it is off: the other end needs the public one first
		if err != nil {
			slog.Error("the key of a WireGuard connection", "connection", id, "err", err)
		}
		if !x.Enabled || x.Key == "" || err != nil {
			delete(s.have, id)
			continue
		}
		keep[x.Link()] = true
		h := s.have[id]
		if h == nil || h.link != x.Link() || !there[x.Link()] {
			h = &wgSite{link: x.Link()}
			s.have[id] = h
		}
		s.look(id, x, h)
		if !s.set(x, h, private) {
			delete(keep, x.Link())
		}
	}
	for id := range s.have {
		if o := s.doc; o == nil || o.Index()[id] == nil {
			delete(s.have, id)
		}
	}
	for link := range there { // also what an agent that was killed left behind
		if !keep[link] {
			if err := s.sys.WireGuard(link, 0, "", nil); err != nil {
				slog.Error("a device of WireGuard stays", "device", link, "err", err)
			}
		}
	}
}

// look notes whether a tunnel is up.
func (s *wgSites) look(id model.ID, x *model.WireGuardSite, h *wgSite) {
	if h.conf == "" {
		return
	}
	peers, err := s.sys.Peers(h.link)
	if err != nil {
		h.problem = err.Error()
		return
	}
	if up := h.heard(peers[x.Key]); up != h.up {
		slog.Info("WireGuard", "connection", id, "up", up)
		h.up = up
	}
}

// heard tells whether the last handshake still counts. The kernel gives it by the clock of the wall, which may be set in
// between: from then on only a new handshake makes a tunnel young.
func (h *wgSite) heard(p Peer) bool {
	if !p.Heard.Equal(h.last) {
		h.last, h.seen = p.Heard, time.Now().Add(-max(0, time.Since(p.Heard)))
	}
	return !p.Heard.IsZero() && time.Since(h.seen) < alive
}

// set gives the kernel the connection when it has another one. When the tunnel is down it gets an address of the gateway
// again: the next one of the name, and also instead of one that the kernel has learnt and where nobody is any more.
// It tells whether there may be a device.
func (s *wgSites) set(x *model.WireGuardSite, h *wgSite, private string) bool {
	networks := render.RemoteNetworks(x, s.doc)
	stuck := !h.up && h.conf != "" && time.Since(h.set) > retry
	var problem string
	addresses := s.gateway(x)
	inside := func(a netip.Addr) bool {
		return slices.ContainsFunc(networks, func(n netip.Prefix) bool { return n.Contains(a) })
	}
	switch i := slices.Index(addresses, h.gateway); {
	case x.Gateway == "":
		h.gateway, stuck = netip.Addr{}, false
	case len(addresses) == 0:
		h.gateway, problem = netip.Addr{}, "the name of the gateway has no address"
	case i < 0:
		h.gateway = addresses[0]
	case stuck:
		h.gateway = addresses[(i+1)%len(addresses)]
	}
	endpoint := netip.AddrPort{}
	if h.gateway.IsValid() {
		if inside(h.gateway) { // its packets would go into themselves; and the kernel keeps an old address when it gets none
			h.conf, h.up, h.problem = "", false, "the gateway itself is in the remote networks"
			return false
		}
		endpoint = netip.AddrPortFrom(h.gateway, x.GatewayPort)
	}
	conf := render.WireGuardSite(x, private, networks, endpoint)
	if conf == h.conf && !stuck {
		h.problem = problem
		return true
	}
	if err := s.sys.WireGuard(h.link, render.TunnelMTU, conf, nil); err != nil {
		if err.Error() != h.problem {
			slog.Error("a WireGuard connection does not work, and is tried again", "device", h.link, "err", err)
		}
		// what is in the kernel is not known: nobody stays in
		_ = s.sys.WireGuard(h.link, 0, "", nil)
		h.conf, h.up, h.problem = "", false, err.Error()
		return true
	}
	h.conf, h.set, h.problem = conf, time.Now(), problem
	return true
}

// gateway gives the addresses where the other end may be.
func (s *wgSites) gateway(x *model.WireGuardSite) []netip.Addr {
	o := s.doc.Index()[x.Gateway]
	if o == nil {
		return nil
	}
	switch h := o.Data.(type) {
	case *model.Host:
		if h.IPv4.IsValid() {
			return []netip.Addr{h.IPv4}
		}
		return []netip.Addr{h.IPv6}
	case *model.DNSHost:
		return s.names.addresses()[h.Hostname]
	}
	return nil
}

func (s *wgSites) status() []SiteStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []SiteStatus{}
	if s.doc == nil {
		return out
	}
	for _, o := range s.doc.Objects {
		x, ok := o.Data.(*model.WireGuardSite)
		if !ok {
			continue
		}
		st := SiteStatus{ID: o.ID, State: "off"}
		var err error
		_, st.PublicKey, err = s.key(o.ID, false)
		h := s.have[o.ID]
		switch {
		case err != nil:
			st.Problem = err.Error()
			if x.Enabled {
				st.State = "down"
			}
		case x.Key == "":
			st.State = "missing"
		case x.Enabled:
			st.State = "down"
			if h == nil {
				break // it starts
			}
			st.Problem = h.problem
			if h.conf == "" {
				break
			}
			peers, err := s.sys.Peers(h.link)
			p := peers[x.Key]
			st.Peer, st.Since, st.Received, st.Sent = p.Source, p.Heard, p.Received, p.Sent
			switch {
			case err != nil:
				st.Problem = err.Error()
			case h.heard(p):
				st.State = "up"
			case st.Problem == "" && p.Heard.IsZero():
				st.Problem = "nothing was heard from the other end: look at the address, the port and the keys of both ends"
			}
		}
		out = append(out, st)
	}
	return out
}

func (s *wgSites) has(id model.ID) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return wireguardSites(s.doc)[id] != nil
}

// restart makes the device again, with new keys of the session.
func (s *wgSites) restart(id model.ID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	h := s.have[id]
	if h == nil {
		return ErrNoSite
	}
	delete(s.have, id)
	err := s.sys.WireGuard(h.link, 0, "", nil)
	s.follow()
	return err
}

var errDamaged = errors.New("the private key of this end is damaged")
