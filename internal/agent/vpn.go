// What the kinds of VPN share. What only one of them needs is in the file of its name.
package agent

import (
	"brickgate/internal/model"
	"brickgate/internal/render"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ErrOldAccounts refuses a list of accounts that is older than the one in use: it could bring a revoked one back.
var ErrOldAccounts = errors.New("a newer list of VPN accounts is in use")

// vpn is one kind of VPN.
type vpn interface {
	// use follows the configuration in use. Without a document everything ends: the agent stops, or has no configuration.
	use(*model.Document, render.Facts)
}

// remoteAccess is a kind for the accounts.
type remoteAccess interface {
	review() // the list of accounts changed: ends what is no longer allowed
}

// Member is an account of the VPN. Members are outside the configuration: undoing a change of the firewall must not
// bring a revoked certificate back.
type Member struct {
	ID           model.ID `json:"id"`
	Username     string   `json:"username"`
	PasswordHash string   `json:"password_hash"`
	Serial       string   `json:"serial"` // of its only valid certificate; none when empty
	Slot         uint32   `json:"slot"`   // its place in the pools
	Enabled      bool     `json:"enabled"`
}

// Members is the complete list, with a version that only grows.
type Members struct {
	Version uint64   `json:"version"`
	List    []Member `json:"list"`
	Devices []Device `json:"devices,omitempty"` // of WireGuard
}

// Device is one that connects with WireGuard, for an account of the list.
type Device struct {
	Account model.ID `json:"account"`
	Key     string   `json:"key"`  // the public one
	Slot    uint32   `json:"slot"` // its place in the pool
}

// Addresses gives the fixed addresses that each account has in the pools of a configuration, of every kind.
func (m Members) Addresses(d *model.Document) map[model.ID][]netip.Addr {
	out := addresses(d, m.List)
	x := d.Index()["wireguard"].Data.(*model.WireGuard)
	for _, dev := range m.Devices {
		if v4, v6 := render.SlotAddresses(x.Pool, dev.Slot); v4.IsValid() {
			out[dev.Account] = append(out[dev.Account], v4, v6)
		}
	}
	return out
}

// accounts is the list that every kind for the accounts uses. It is kept for a restart.
type accounts struct {
	sys  System
	file string

	mu    sync.Mutex
	now   Members
	pools []netip.Prefix // of the servers in use
}

func openAccounts(sys System, dir string) (*accounts, error) {
	c := &accounts{sys: sys, file: filepath.Join(dir, "vpn-accounts.json")}
	b, err := os.ReadFile(c.file)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &c.now)
	}
	if err != nil {
		return nil, fmt.Errorf("the accounts of the VPN: %w", err)
	}
	return c, nil
}

func (c *accounts) list() []Member {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now.List
}

func (c *accounts) all() Members {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// replace puts a list in use. The same version may come again.
func (c *accounts) replace(in Members) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if in.Version < c.now.Version {
		return ErrOldAccounts
	}
	b, err := json.Marshal(in)
	if err != nil {
		return err
	}
	if err := replace(c.file, b, 0o600); err != nil {
		return err
	}
	c.now = in
	return nil
}

// use ends the connections of the pools that are no longer in use: the rules guard only the networks of now, and no
// connection may go on without its tunnel.
func (c *accounts) use(d *model.Document) {
	c.mu.Lock()
	defer c.mu.Unlock()
	old := c.pools
	c.pools = nil
	for _, o := range d.Objects {
		if x, ok := o.Data.(model.RemoteAccess); ok && x.On() {
			c.pools = append(c.pools, x.Clients().Networks()...)
		}
	}
	for _, n := range old {
		if !slices.Contains(c.pools, n) {
			if err := c.sys.ForgetNetwork(n); err != nil {
				slog.Error("the connections of the old network of the VPN go on", "network", n, "err", err)
			}
		}
	}
}

// addresses gives the fixed addresses of the accounts in the pools of OpenVPN.
func addresses(d *model.Document, list []Member) map[model.ID][]netip.Addr {
	x := d.Index()["vpn"].Data.(*model.VPN)
	out := map[model.ID][]netip.Addr{}
	for _, m := range list {
		if v4, v6 := render.SlotAddresses(x.Pool, m.Slot); v4.IsValid() {
			out[m.ID] = []netip.Addr{v4, v6}
		}
	}
	return out
}

// keep runs a program again whenever it ends, until stop is called, which waits for its end.
func keep(pause time.Duration, run func(context.Context)) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		for ctx.Err() == nil {
			run(ctx)
			select {
			case <-ctx.Done():
			case <-time.After(pause):
			}
		}
	}()
	return func() { cancel(); <-done }
}

// manageOpenVPN runs OpenVPN with a configuration, and gives the connection to its management to talk, until it ends.
func manageOpenVPN(ctx context.Context, sys System, dir, name, conf string, talk func(net.Conn)) error {
	file, socket := filepath.Join(dir, name), filepath.Join(dir, "management")
	if err := replace(file, []byte(conf), 0o600); err != nil {
		return err
	}
	if err := os.Remove(socket); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	l, err := net.Listen("unix", socket) // in a directory for root only, which OpenVPN reaches before it gives root up
	if err != nil {
		return err
	}
	defer l.Close()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ended := make(chan error, 1)
	go func() {
		ended <- sys.OpenVPN(ctx, file)
		l.Close()
	}()
	if c, err := l.Accept(); err == nil {
		talk(c)
		c.Close()
	}
	cancel()
	return <-ended
}

func numbers(s string) (out []uint64) {
	for _, f := range strings.Split(s, ",") {
		n, err := strconv.ParseUint(f, 10, 64)
		if err != nil {
			break
		}
		out = append(out, n)
	}
	return out
}
