package cmd

import (
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
	"golang.org/x/term"

	"brickgate/internal/agent"
	"brickgate/internal/model"
	"brickgate/internal/service"
	"brickgate/internal/store"
)

// first is the first configuration of a machine, from the setup or from a backup.
type first struct {
	s           *service.Service
	state       string
	keepNetwork bool // the cards stay with whoever configures them now
	apply       func() (store.Revision, error)
	done        func() error // after the confirmation
	provisional bool         // nobody is asked, and the setup goes on after it; the caller has the lock
}

const confirmTime = time.Minute

// settingUp tells that this process is the one that removes the mark of the first start.
var settingUp atomic.Bool

// run puts it in use. With somebody at the terminal it is undone unless they answer: who works over the network and
// is cut off gets the machine back as it was.
func (f first) run() error {
	client, ok := f.s.Agent.(*agent.Client)
	if !ok {
		return errors.New("the settings name no agent_socket: this machine cannot be configured")
	}
	asked := term.IsTerminal(int(os.Stdin.Fd())) && !f.provisional
	over := continuing(f.s, f.state)
	signal.Ignore(syscall.SIGHUP, syscall.SIGPIPE) // the connection may be lost now; the undo must still happen
	// two terminals may ask at once: the second one must not touch what the first is trying
	if !f.provisional {
		unlock, err := lockSetup()
		if err != nil {
			return err
		}
		defer unlock()
	}
	if over {
		if err := settle(f.s); err != nil {
			return err
		}
	}
	if a, err := f.s.Store.Accounts(); err != nil {
		return err
	} else if len(a) > 0 {
		return errors.New("the setup was already done")
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	_ = systemctl("disable", "--now", "nftables.service") // it would empty the ruleset
	if err := f.startAgent(client); err != nil {
		return err
	}
	undo := func(r store.Revision) error {
		var err error
		if r.State == store.Pending {
			err = f.s.Undo(r.Number)
		}
		if over {
			return err // to the provisional configuration
		}
		return errors.Join(err, systemctl("stop", "brickgate-agent.service"), agent.GiveBack(agent.Linux{}, f.state), systemctl("disable", "brickgate-boot.service"))
	}
	// a power cut before the confirmation: the boot returns the network
	if err := systemctl("enable", "brickgate-boot.service"); err != nil {
		return errors.Join(err, undo(store.Revision{}))
	}
	if !f.keepNetwork && !over {
		if err := agent.TakeNetwork(agent.Linux{}, f.state); err != nil {
			return errors.Join(err, undo(store.Revision{}))
		}
	}
	r, err := f.apply()
	if err != nil {
		return errors.Join(err, undo(r))
	}
	if asked {
		if !kept(stop) {
			return errors.Join(errors.New("not confirmed: everything is as it was before"), undo(r))
		}
	}
	if r.State == store.Pending {
		if err := f.s.Confirm(r.Number, time.Now()); err != nil {
			return errors.Join(err, undo(r))
		}
	}
	if err := f.done(); err != nil || f.provisional {
		return err
	}
	return finish()
}

// kept asks whether what is in use now may stay. No answer in time, or a signal, means no.
func kept(stop <-chan os.Signal) bool {
	fmt.Printf("\nIn use. Without an answer in %d seconds everything returns to how it was.\nKeep it? [yes] ", int(confirmTime.Seconds()))
	in := []unix.PollFd{{Fd: int32(os.Stdin.Fd()), Events: unix.POLLIN}}
	for end := time.Now().Add(confirmTime); time.Now().Before(end); {
		select {
		case <-stop:
			return false
		default:
		}
		// the terminal gives whole lines
		if n, err := unix.Poll(in, 500); n < 1 && lines.Buffered() == 0 || err != nil && !errors.Is(err, unix.EINTR) {
			continue
		}
		text, err := lines.ReadString('\n')
		text = strings.ToLower(strings.TrimSpace(text))
		return err == nil && (text == "" || text == "y" || text == "yes")
	}
	fmt.Println()
	return false
}

// lockSetup keeps two terminals from touching the cards at once. It waits for one that only looks at them, which takes
// a few seconds, and not for one that tries its answers.
func lockSetup() (unlock func(), _ error) {
	f, err := os.OpenFile("/run/brickgate-setup.lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	for start := time.Now(); ; time.Sleep(200 * time.Millisecond) {
		if err = unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB); err == nil {
			return func() { f.Close() }, nil
		}
		if time.Since(start) > 8*time.Second {
			f.Close()
			return nil, errors.New("another terminal is trying its answers now")
		}
	}
}

// unfinished tells whether a setup was confirmed and the power was cut before it made the administrator: only that is
// left to do.
func unfinished(s *service.Service, state string) (bool, error) {
	if x, err := s.Store.Setup(); err != nil || x != nil {
		return false, err // what was confirmed is only provisional
	}
	if _, err := os.Stat(filepath.Join(state, "last-good.json")); err != nil {
		return false, nil // nothing was confirmed
	}
	// the agent may know of the confirmation and the database not yet
	if client, ok := s.Agent.(*agent.Client); ok {
		if err := errors.Join(systemctl("start", "brickgate-agent.service"), client.WaitSocket(20*time.Second), s.Start()); err != nil {
			return false, err
		}
	}
	_, r, err := s.Store.Current()
	if err != nil || r.Number == 0 || r.State == store.Pending {
		return false, err
	}
	list, err := s.Store.Accounts()
	return err == nil && len(list) == 0, err
}

// howToSetUp is what the package shows above the login while there was no setup.
const howToSetUp = "/etc/issue.d/brickgate-setup.issue"

// finish is what follows the account. A power cut may have come between them, so it can be done again.
func finish() error {
	if err := systemctl("enable", "--now", "systemd-networkd.service", "brickgate-boot.service", "brickgate-agent.service", "brickgate.service"); err != nil {
		return err
	}
	_ = os.Remove(howToSetUp)
	settingUp.Store(true)
	if err := os.Remove(firstStart); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil // not of the installer image
		}
		return err
	}
	// it waited for this; the filter says who reaches it
	return systemctl("start", "ssh.service")
}

// startAgent starts it, or again: it reads the keys of the VPN when it starts.
func (f first) startAgent(client *agent.Client) error {
	if err := agent.NotTaken(f.state); err != nil && !continuing(f.s, f.state) {
		return err
	}
	if err := systemctl("restart", "brickgate-agent.service"); err != nil {
		return err
	}
	return client.WaitSocket(20 * time.Second)
}

// leaseServers gives the name servers that DHCP offered to a card, once there is a lease. The firewall does not follow
// them by itself: the setup makes them its own.
func leaseServers(card string) (out []netip.Addr) {
	n, err := net.InterfaceByName(card)
	if err != nil {
		return nil
	}
	for range 20 {
		if b, err := os.ReadFile(fmt.Sprintf("/run/systemd/netif/leases/%d", n.Index)); err == nil {
			return leaseDNS(string(b))
		}
		time.Sleep(time.Second)
	}
	return nil
}

func leaseDNS(lease string) (out []netip.Addr) {
	for line := range strings.Lines(lease) {
		if list, ok := strings.CutPrefix(strings.TrimSpace(line), "DNS="); ok {
			for _, text := range strings.Fields(list) {
				if a, err := netip.ParseAddr(text); err == nil && len(out) < 3 {
					out = append(out, a)
				}
			}
		}
	}
	return out
}

func systemctl(args ...string) error {
	if out, err := exec.Command("systemctl", args...).CombinedOutput(); err != nil {
		return fmt.Errorf("systemctl %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

// detect describes the network of now as interfaces, so that taking the cards over changes nothing.
func detect() ([]model.Object, error) {
	links, err := agent.Linux{}.Links()
	if err != nil {
		return nil, err
	}
	var out []model.Object
	for _, l := range links {
		var routable []netip.Prefix
		for _, a := range l.Addresses {
			if !a.Addr().IsLoopback() && !a.Addr().IsLinkLocalUnicast() {
				routable = append(routable, a)
			}
		}
		if len(routable) == 0 {
			continue
		}
		if l.Kind != "" || l.MAC == "" {
			return nil, fmt.Errorf("%s (%s) has an address and is not a plain network card: configure it after a setup with --keep-network", l.Name, l.Kind)
		}
		x := &model.Interface{Device: l.Name, Enabled: true}
		for _, a := range routable {
			family, dynamic := &x.IPv4, model.ModeDHCP
			if a.Addr().Is6() {
				family, dynamic = &x.IPv6, model.ModeAuto
			}
			switch {
			case family.Mode != "" && (family.Mode != model.ModeStatic || slices.Contains(l.Dynamic, a)):
			case family.Mode == model.ModeStatic:
				x.Additional = append(x.Additional, model.ExtraAddress{ID: model.ID(fmt.Sprintf("%s-extra-%d", l.Name, len(x.Additional)+1)), Name: fmt.Sprintf("extra %d", len(x.Additional)+1), Address: a})
			case slices.Contains(l.Dynamic, a):
				*family = model.Addressing{Mode: dynamic, DefaultRoute: true}
			default:
				*family = model.Addressing{Mode: model.ModeStatic, Address: a}
				for _, g := range l.Gateways {
					if g.Is4() == a.Addr().Is4() {
						family.Gateway = g
					}
				}
			}
		}
		name := l.Name
		if len(l.Gateways) > 0 {
			name = "External"
		}
		if slices.ContainsFunc(out, func(o model.Object) bool { return o.Name == name }) {
			name = l.Name
		}
		out = append(out, model.Object{ID: model.ID("card-" + strings.ToLower(l.Name)), Kind: "interface", Name: name, Data: x})
	}
	return out, nil
}
