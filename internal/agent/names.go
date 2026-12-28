package agent

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/dns/dnsmessage"

	"brickgate/internal/model"
)

const (
	shortest = time.Minute // between two questions for a name, whatever the record says
	longest  = time.Hour
)

// Name is what is known of a host name that a definition uses.
type Name struct {
	Addresses []netip.Addr `json:"addresses"`
	At        time.Time    `json:"at"`                // of the last answer
	Problem   string       `json:"problem,omitempty"` // of the last question; the addresses are then the ones of before
	Since     time.Time    `json:"since,omitzero"`    // when the problem began
	next      time.Time
}

// names asks the name servers of the configuration, and keeps the answers for a restart.
type names struct {
	file string
	port uint16

	mu      sync.Mutex
	known   map[string]Name
	servers []netip.Addr
}

func newNames(dir string) *names {
	n := &names{file: filepath.Join(dir, "names.json"), port: 53, known: map[string]Name{}}
	if b, err := os.ReadFile(n.file); err == nil && json.Unmarshal(b, &n.known) != nil {
		slog.Warn("the stored names cannot be read: all are asked again")
		n.known = map[string]Name{}
	}
	return n
}

// hostnames are the names that a configuration uses.
func hostnames(d *model.Document) (out []string) {
	for _, o := range d.Objects {
		switch x := o.Data.(type) {
		case *model.DNSHost:
			out = append(out, x.Hostname)
		case *model.DNSGroup:
			out = append(out, x.Hostname)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// addresses are the last answers, for the rules.
func (n *names) addresses() map[string][]netip.Addr {
	n.mu.Lock()
	defer n.mu.Unlock()
	out := map[string][]netip.Addr{}
	for name, x := range n.known {
		if len(x.Addresses) > 0 {
			out[name] = x.Addresses
		}
	}
	return out
}

func (n *names) list() map[string]Name {
	n.mu.Lock()
	defer n.mu.Unlock()
	return maps.Clone(n.known)
}

// ask asks for the names that are due, and tells whether an address changed.
// With keep, names that are not in the configuration stay: it may be undone.
func (n *names) ask(ctx context.Context, d *model.Document, now time.Time, keep bool) bool {
	servers := nameServers(d)
	if len(servers) == 0 {
		servers = SystemNameServers()
	}
	wanted := hostnames(d)
	n.mu.Lock()
	again := !slices.Equal(servers, n.servers)
	n.servers = servers
	var due []string
	for _, name := range wanted {
		if x, ok := n.known[name]; again || !ok || !now.Before(x.next) {
			due = append(due, name)
		}
	}
	n.mu.Unlock()
	if len(due) == 0 {
		return false
	}
	changed, stored := false, false
	var wg sync.WaitGroup
	slots := make(chan struct{}, 8)
	for _, name := range due {
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			v4, ttl4, err4 := lookup(ctx, servers, n.port, name, dnsmessage.TypeA)
			v6, ttl6, err6 := lookup(ctx, servers, n.port, name, dnsmessage.TypeAAAA)
			n.mu.Lock()
			defer n.mu.Unlock()
			old := n.known[name]
			// a family that was not answered keeps its addresses
			if err4 != nil {
				v4, ttl4 = family(old.Addresses, false), shortest
			}
			if err6 != nil {
				v6, ttl6 = family(old.Addresses, true), shortest
			}
			x := Name{Addresses: append(v4, v6...), At: now, next: now.Add(min(max(min(ttl4, ttl6), shortest), longest))}
			if err4 != nil && err6 != nil && err4.Error() == err6.Error() {
				err6 = nil
			}
			if err := errors.Join(err4, err6); err != nil {
				x.Problem, x.At = strings.ReplaceAll(err.Error(), "\n", "; "), old.At
			} else if len(x.Addresses) == 0 {
				x = Name{Addresses: old.Addresses, At: old.At, Problem: "the name has no address", next: now.Add(shortest)}
			}
			if x.Problem != "" {
				if x.Since = old.Since; old.Problem == "" {
					x.Since = now
				}
			}
			if x.Problem != "" && x.Problem != old.Problem {
				slog.Warn("a name was not resolved", "name", name, "err", x.Problem)
			}
			changed = changed || !slices.Equal(x.Addresses, old.Addresses)
			stored = stored || x.Problem == "" || x.Problem != old.Problem
			n.known[name] = x
		})
	}
	wg.Wait()
	n.mu.Lock()
	defer n.mu.Unlock()
	maps.DeleteFunc(n.known, func(name string, _ Name) bool { return !keep && !slices.Contains(wanted, name) })
	if stored {
		b, err := json.Marshal(n.known)
		if err == nil {
			err = replace(n.file, b, 0o600)
		}
		if err != nil {
			slog.Error("the names cannot be stored", "err", err)
		}
	}
	return changed
}

func family(list []netip.Addr, v6 bool) (out []netip.Addr) {
	for _, a := range list {
		if a.Is6() == v6 {
			out = append(out, a)
		}
	}
	return out
}

// lookup asks one server after the other for the addresses of a name, in a fixed order: servers rotate them.
func lookup(ctx context.Context, servers []netip.Addr, port uint16, name string, t dnsmessage.Type) ([]netip.Addr, time.Duration, error) {
	if len(servers) == 0 {
		return nil, 0, errors.New("no name server is configured")
	}
	var problem error
	failed := make([]bool, len(servers))
	for round := range 2 { // a datagram may get lost: silence is asked a second time
		for i, s := range servers {
			if failed[i] {
				continue
			}
			at := netip.AddrPortFrom(s, port).String()
			out, ttl, short, err := question(ctx, "udp", at, name, t)
			if short {
				out, ttl, _, err = question(ctx, "tcp", at, name, t)
			}
			if err == nil {
				return out, ttl, nil
			}
			if round == 0 && errors.Is(err, errSilent) {
				continue
			}
			failed[i] = true
			problem = errors.Join(problem, fmt.Errorf("name server %s: %w", s, err))
		}
	}
	return nil, 0, problem
}

var errSilent = errors.New("no answer")

func question(ctx context.Context, network, server, name string, t dnsmessage.Type) (out []netip.Addr, ttl time.Duration, short bool, err error) {
	q := dnsmessage.Question{Type: t, Class: dnsmessage.ClassINET}
	if q.Name, err = dnsmessage.NewName(strings.TrimSuffix(name, ".") + "."); err != nil {
		return
	}
	var id [2]byte
	_, _ = rand.Read(id[:])
	ask := dnsmessage.Message{Header: dnsmessage.Header{ID: binary.BigEndian.Uint16(id[:]), RecursionDesired: true}, Questions: []dnsmessage.Question{q}}
	b, err := ask.Pack()
	if err != nil {
		return
	}
	c, err := (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, network, server)
	if err != nil {
		return
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(3 * time.Second))
	if network == "tcp" {
		b = append(binary.BigEndian.AppendUint16(nil, uint16(len(b))), b...)
	}
	if _, err = c.Write(b); err != nil {
		return
	}
	for {
		b = make([]byte, 65535)
		var size int
		if network == "tcp" {
			if _, err = io.ReadFull(c, b[:2]); err == nil {
				size = int(binary.BigEndian.Uint16(b))
				_, err = io.ReadFull(c, b[:size])
			}
		} else {
			size, err = c.Read(b)
		}
		if err != nil {
			var late net.Error
			if errors.As(err, &late) && late.Timeout() {
				err = errSilent
			}
			return
		}
		var m dnsmessage.Message
		if m.Unpack(b[:size]) != nil || !m.Response || m.ID != ask.ID || len(m.Questions) != 1 || m.Questions[0].Type != t ||
			!strings.EqualFold(m.Questions[0].Name.String(), q.Name.String()) {
			if network == "tcp" {
				err = errors.New("not an answer")
				return
			}
			continue // somebody else's: the real one may still come
		}
		if m.Truncated {
			short = true
			return
		}
		switch m.RCode {
		case dnsmessage.RCodeSuccess:
		case dnsmessage.RCodeNameError:
			err = errors.New("the name does not exist")
			return
		default:
			err = fmt.Errorf("refused: %s", strings.TrimPrefix(m.RCode.String(), "RCode"))
			return
		}
		ttl = longest
		for _, r := range m.Answers {
			var a netip.Addr
			switch x := r.Body.(type) {
			case *dnsmessage.AResource:
				a = netip.AddrFrom4(x.A)
			case *dnsmessage.AAAAResource:
				a = netip.AddrFrom16(x.AAAA)
			}
			ttl = min(ttl, time.Duration(r.Header.TTL)*time.Second) // also of an alias
			if a.IsValid() && !a.IsUnspecified() && !a.IsMulticast() && !a.IsLoopback() && !a.Is4In6() {
				out = append(out, a)
			}
		}
		slices.SortFunc(out, netip.Addr.Compare)
		out = slices.Compact(out)
		return
	}
}

// Resolve keeps the names of the definitions up to date until the context ends.
func (a *Agent) Resolve(ctx context.Context) {
	for tick := time.NewTicker(time.Second); ; {
		select {
		case <-ctx.Done():
			tick.Stop()
			return
		case <-tick.C:
		}
		a.resolve(ctx, time.Now())
	}
}

func (a *Agent) resolve(ctx context.Context, now time.Time) {
	a.mu.Lock()
	s, waiting := a.good, a.waiting != nil
	if waiting {
		s = a.waiting
	}
	a.mu.Unlock()
	if s == nil {
		return
	}
	ownNameServers(a.dir, nameServers(s.Document))
	if a.names.ask(ctx, s.Document, now, waiting) {
		if err := a.Refresh(); err != nil {
			slog.Error("a change of name could not be applied", "err", err)
		}
	}
}

// nameServers are those that the firewall itself asks: its own resolver, once there is one.
func nameServers(d *model.Document) []netip.Addr {
	i := d.Index()
	if len(i["dns"].Data.(*model.DNS).Networks) > 0 {
		return []netip.Addr{netip.AddrFrom4([4]byte{127, 0, 0, 1})}
	}
	return i["system"].Data.(*model.System).NameServers
}

const ownNames = "# written by brickgate\n"

// ownNameServers makes the machine itself use the name servers of the configuration, once the setup took its network.
func ownNameServers(dir string, servers []netip.Addr) {
	if _, err := os.Stat(taken(dir)); err != nil {
		return
	}
	if len(servers) == 0 {
		if have, _ := os.ReadFile("/etc/resolv.conf"); strings.HasPrefix(string(have), ownNames) { // of a resolver that is off now
			if err := returnNames(taken(dir)); err != nil {
				slog.Error("the name servers of this machine", "err", err)
			}
		}
		return
	}
	text := ownNames
	for _, s := range servers {
		text += "nameserver " + s.String() + "\n"
	}
	if have, _ := os.ReadFile("/etc/resolv.conf"); string(have) != text {
		if err := os.WriteFile("/etc/resolv.conf", []byte(text), 0o644); err != nil {
			slog.Error("the name servers of this machine", "err", err)
		}
	}
}

// SystemNameServers are those of the machine itself.
func SystemNameServers() (out []netip.Addr) {
	b, _ := os.ReadFile("/etc/resolv.conf")
	for line := range strings.Lines(string(b)) {
		if f := strings.Fields(line); len(f) == 2 && f[0] == "nameserver" {
			if a, err := netip.ParseAddr(f[1]); err == nil && a.Zone() == "" && len(out) < 3 {
				out = append(out, a)
			}
		}
	}
	return out
}

// Names tells what is known of the names in use.
func (a *Agent) Names() map[string]Name { return a.names.list() }
