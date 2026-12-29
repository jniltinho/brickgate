package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"brickgate/internal/ips"
	"brickgate/internal/render"
)

// Lockdown is loaded when nothing else can be: only the machine itself is answered, and nothing is forwarded.
const Lockdown = render.None + "table inet " + render.Table + ` {
	chain input {
		type filter hook input priority filter; policy drop;
		iif "lo" accept
		ct state established,related accept
		meta l4proto ipv6-icmp accept
	}
	chain forward {
		type filter hook forward priority filter; policy drop;
	}
	chain c_mark {
		ct mark set 0x01000000
	}
}
`

// Boot puts the last confirmed configuration in place before the network starts, with nothing but nft. A change that
// was waiting is discarded. Packets are forwarded only when the whole ruleset is loaded.
func Boot(l Linux, dir string) error {
	b, err := os.ReadFile(filepath.Join(dir, "last-good.json"))
	if errors.Is(err, fs.ErrNotExist) {
		if _, err := os.Stat(taken(dir)); err == nil { // the machine went down before the setup was confirmed
			// udev announced the cards while ifupdown had none of them: again, for those of allow-hotplug
			err := GiveBack(l, dir)
			_, again := l.run("", "udevadm", "trigger", "--action=add", "--subsystem-match=net")
			return errors.Join(err, again)
		}
		return nil // not set up
	}
	s := &saved{}
	if err == nil {
		err = json.Unmarshal(b, s)
	}
	if err != nil || s.Document == nil {
		return errors.Join(fmt.Errorf("the last good configuration cannot be read: %w", err), l.Load(Lockdown), l.forward(false))
	}
	files := s.Files
	if files == nil { // written by a version that did not keep them
		files = render.Network(s.Document, render.Facts{Counter: s.Counter})
	}
	problem := l.write(files)
	if _, err := os.Stat(ips.Home); err == nil && s.Inspection != "" { // stops the protected networks until the engine works, if that was chosen
		problem = errors.Join(problem, l.Inspect(s.Inspection))
	}
	lists := openLists(dir)
	lists.use(render.GuardOf(s.Document, render.Facts{}))
	err = l.Load(s.Ruleset + lists.fill(s.Ruleset))
	if err != nil { // better without the lists than closed
		problem = errors.Join(problem, err)
		err = l.Load(s.Ruleset)
	}
	if err == nil {
		return errors.Join(problem, l.forward(true))
	}
	problem = errors.Join(problem, fmt.Errorf("the ruleset cannot be loaded, only console and shell are open: %w", err))
	if err := l.Load(render.Ruleset(s.Document, render.Facts{Counter: s.Counter}, true)); err != nil {
		problem = errors.Join(problem, err, l.Load(Lockdown))
	}
	return errors.Join(problem, l.forward(false))
}

// forward switches the forwarding of packets.
func (l Linux) forward(on bool) error {
	v := "0"
	if on {
		v = "1"
	}
	_, err := l.run("", "sysctl", "-qw", "net.ipv4.ip_forward="+v, "net.ipv6.conf.all.forwarding="+v)
	return err
}

const interfacesFile = "/etc/network/interfaces"

// taken is where the network of the machine is kept as it was before the setup.
func taken(dir string) string { return filepath.Join(dir, "before-setup") }

// ErrTaken refuses a second setup: the first one is waiting, or returning the network.
var ErrTaken = errors.New("another setup has not ended: wait a minute or, if it was killed, run brickgate give-back")

// NotTaken tells whether the network is still the one of the machine.
func NotTaken(dir string) error {
	if _, err := os.Stat(taken(dir)); err == nil {
		return ErrTaken
	}
	return nil
}

// TakeNetwork makes networkd responsible for the cards instead of ifupdown, keeping what is needed to return. The
// addresses go away until a configuration is applied.
func TakeNetwork(l Linux, dir string) error {
	if out, _ := l.run("", "systemctl", "is-active", "NetworkManager"); strings.TrimSpace(out) == "active" {
		return errors.New("NetworkManager runs on this machine: remove it, or keep the network as it is")
	}
	keep := taken(dir)
	if err := os.MkdirAll(keep, 0o700); err != nil {
		return err
	}
	for from, name := range map[string]string{interfacesFile: "interfaces", "/etc/resolv.conf": "resolv.conf"} {
		b, err := os.ReadFile(from)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err == nil {
			err = replace(filepath.Join(keep, name), b, 0o600)
		}
		if err != nil {
			return err
		}
	}
	if _, err := l.run("", "systemctl", "is-enabled", "systemd-networkd"); err != nil {
		if err := replace(filepath.Join(keep, "networkd-was-off"), nil, 0o600); err != nil {
			return err
		}
	}
	if _, err := os.Stat(filepath.Join(keep, "interfaces")); err == nil {
		// it needs the old file to know what to end
		if _, err := l.run("", "ifdown", "-a", "--force", "--exclude=lo"); err != nil {
			slog.Warn("ifupdown", "err", err)
		}
		text := "# brickgate configures the network of this machine; the file from before the setup is\n# " + keep + "/interfaces and returns when the package is removed\nauto lo\niface lo inet loopback\n"
		if err := replace(interfacesFile, []byte(text), 0o644); err != nil {
			return err
		}
	}
	if err := returnNames(keep); err != nil { // the DHCP client took its name servers with it
		return err
	}
	_, err := l.run("", "systemctl", "enable", "--now", "systemd-networkd")
	return err
}

func returnNames(keep string) error {
	b, err := os.ReadFile(filepath.Join(keep, "resolv.conf"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err == nil {
		// not a rename: the file may be a link
		err = os.WriteFile("/etc/resolv.conf", b, 0o644)
	}
	return err
}

// GiveBack takes BrickGate out of the network: no packet filter, no forwarding, the cards as they were before the setup.
func GiveBack(l Linux, dir string) error {
	have, err := l.Files()
	problem := errors.Join(err, l.Settings(render.Machine{}), l.Services(render.Services{}), l.Load(render.None), l.Inspect(render.NoInspection+render.NoProbes), l.StopEngine(0), l.StopEngine(4), l.forward(false), l.write(nil))
	for name := range have {
		device, isNetwork := strings.CutSuffix(strings.TrimPrefix(name, render.NetworkPrefix), ".network")
		if _, vlan := have[render.NetworkPrefix+device+".netdev"]; isNetwork && vlan {
			_, _ = l.run("", "ip", "link", "delete", device)
		} else if isNetwork && device != "lo" {
			_, _ = l.run("", "ip", "-4", "address", "flush", "dev", device) // the card may be gone
			_, _ = l.run("", "ip", "-6", "address", "flush", "dev", device, "scope", "global")
		}
	}
	keep := taken(dir)
	if _, err := os.Stat(keep); err != nil {
		if len(have) > 0 {
			_, err := l.run("", "networkctl", "reload")
			problem = errors.Join(problem, err)
		}
		return problem
	}
	if _, err := os.Stat(filepath.Join(keep, "networkd-was-off")); err == nil {
		_, err := l.run("", "systemctl", "disable", "--now", "systemd-networkd.service", "systemd-networkd.socket")
		problem = errors.Join(problem, err)
	} else {
		_, err := l.run("", "systemctl", "try-restart", "systemd-networkd")
		problem = errors.Join(problem, err)
	}
	if b, err := os.ReadFile(filepath.Join(keep, "interfaces")); err == nil {
		problem = errors.Join(problem, replace(interfacesFile, b, 0o644))
		// at boot the service starts by itself, after this
		if out, _ := l.run("", "systemctl", "is-active", "networking"); strings.TrimSpace(out) == "active" {
			_, err := l.run("", "ifup", "-a", "--force")
			if err == nil {
				_, err = l.run("", "ifup", "-a", "--force", "--allow=hotplug")
			}
			problem = errors.Join(problem, err)
		}
	}
	if err := errors.Join(problem, returnNames(keep)); err != nil {
		return err
	}
	return os.RemoveAll(keep)
}

// WaitSocket waits until the agent answers.
func (c *Client) WaitSocket(most time.Duration) error {
	for end := time.Now().Add(most); ; time.Sleep(200 * time.Millisecond) {
		_, err := os.Stat(c.socket) // first, for call logs a failure
		if err == nil {
			_, err = c.call("GET", "status", request{})
		}
		if err == nil || time.Now().After(end) {
			return err
		}
	}
}
