package agent

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"brickgate/internal/render"
)

// Linux is the real System, over nft, ip and conntrack of Debian.
type Linux struct {
	Prefix []string                 // put before each command: the tests enter a network namespace with it
	Dir    string                   // of the files of networkd; empty: the one of the system
	Inside func(func() error) error // runs what opens a socket: the tests enter a network namespace with it
}

func (l Linux) run(stdin, name string, args ...string) (string, error) {
	command := append(append([]string{}, l.Prefix...), append([]string{name}, args...)...)
	c := exec.Command(command[0], command[1:]...)
	c.Stdin = strings.NewReader(stdin)
	var out, problem strings.Builder
	c.Stdout, c.Stderr = &out, &problem
	if err := c.Run(); err != nil {
		text := strings.TrimSpace(problem.String())
		return out.String(), fmt.Errorf("%s: %w: %s", name, err, text[:min(len(text), 500)])
	}
	return out.String(), nil
}

// Addresses implements System.
func (l Linux) Addresses() (render.Facts, error) {
	f := render.Facts{Addresses: map[string][]netip.Prefix{}}
	links, err := l.Links()
	for _, x := range links {
		if len(x.usable) > 0 {
			f.Addresses[x.Name] = x.usable
		}
	}
	return f, err
}

// Check implements System.
func (l Linux) Check(ruleset string) error {
	_, err := l.run(ruleset, "nft", "-c", "-f", "-")
	return err
}

// Load implements System.
func (l Linux) Load(ruleset string) error {
	if strings.Contains(ruleset, "ct helper set") {
		// nft loads the helpers but not their part for translated connections; built into some kernels
		_, _ = l.run("", "modprobe", "-a", "nf_nat_ftp", "nf_nat_tftp")
	}
	if _, err := l.run(ruleset, "nft", "-f", "-"); err != nil {
		return err
	}
	// only behind a ruleset may packets go through this machine
	return l.forward(ruleset != render.None)
}

var loadedMark = regexp.MustCompile(`ct mark set 0x([0-9a-f]{8})`)

// Loaded implements System.
func (l Linux) Loaded() (uint8, error) {
	out, err := l.run("", "nft", "list", "tables")
	if err != nil || !strings.Contains(out+"\n", "table inet "+render.Table+"\n") {
		return 0, err
	}
	if out, err = l.run("", "nft", "list", "chain", "inet", render.Table, "c_mark"); err != nil {
		return 0, err
	}
	m := loadedMark.FindStringSubmatch(out)
	if m == nil {
		return 0, errors.New("the table in the kernel was changed by something else")
	}
	n, err := strconv.ParseUint(m[1], 16, 32)
	return uint8(n >> 24), err
}

func mark(counter uint8) string { return fmt.Sprintf("0x%x/0xff000000", uint32(counter)<<24) }

// InUse implements System.
func (l Linux) InUse(counter uint8) (bool, error) {
	for _, family := range []string{"ipv4", "ipv6"} {
		out, err := l.run("", "conntrack", "-L", "-f", family, "-m", mark(counter))
		if err != nil || strings.TrimSpace(out) != "" {
			return true, err
		}
	}
	return false, nil
}

// Forget implements System.
func (l Linux) Forget(counter uint8) error {
	for _, family := range []string{"ipv4", "ipv6"} {
		if _, err := l.run("", "conntrack", "-D", "-f", family, "-m", mark(counter)); err != nil && !strings.Contains(err.Error(), "0 flow entries") {
			return err
		}
	}
	return nil
}

// ForgetNetwork implements System.
// shortcut: a connection published to a client by a translation has another destination and goes on; upgrade when conntrack takes a network for --reply-src
func (l Linux) ForgetNetwork(n netip.Prefix) error {
	family := "ipv4"
	if n.Addr().Is6() {
		family = "ipv6"
	}
	if _, err := l.run(render.Ended(n), "nft", "-f", "-"); err != nil {
		return err
	}
	for _, side := range []string{"--orig-src", "--orig-dst"} {
		if _, err := l.run("", "conntrack", "-D", "-f", family, side, n.String()); err != nil && !strings.Contains(err.Error(), "0 flow entries") {
			return err
		}
	}
	return nil
}

// ForgetTranslated implements System.
func (l Linux) ForgetTranslated(to netip.Addr) error {
	family := "ipv4"
	if to.Is6() {
		family = "ipv6"
	}
	_, err := l.run("", "conntrack", "-D", "-f", family, "--src-nat", to.String())
	if err != nil && strings.Contains(err.Error(), "0 flow entries") {
		return nil
	}
	return err
}

// OpenVPN implements System.
func (l Linux) OpenVPN(ctx context.Context, config string) error {
	return l.serve(ctx, nil, "openvpn", "--config", config)
}

// IPsec implements System. What a strongSwan that was killed left in the kernel would stand in the way.
func (l Linux) IPsec(ctx context.Context, config string) error {
	for _, what := range []string{"state", "policy"} {
		if _, err := l.run("", "ip", "xfrm", what, "flush"); err != nil {
			return err
		}
	}
	return l.serve(ctx, []string{"STRONGSWAN_CONF=" + config}, "/usr/sbin/charon-systemd")
}

// serve runs a program until it ends or the context does.
func (l Linux) serve(ctx context.Context, env []string, program ...string) error {
	command := append(append([]string{}, l.Prefix...), program...)
	c := exec.CommandContext(ctx, command[0], command[1:]...)
	c.Env = append(os.Environ(), env...)
	c.Cancel = func() error { return c.Process.Signal(syscall.SIGTERM) }
	c.WaitDelay = 5 * time.Second
	out := &tail{}
	c.Stdout, c.Stderr = out, out
	if err := c.Run(); err != nil {
		return fmt.Errorf("%s: %w: %s", filepath.Base(program[0]), err, out.last)
	}
	return nil
}

// tail passes what a program says to the log of the system, and keeps the last line but the farewell of OpenVPN.
type tail struct{ last string }

func (t *tail) Write(b []byte) (int, error) {
	for line := range strings.Lines(string(b)) {
		if line = strings.TrimSpace(line); line != "" && line != "Exiting due to fatal error" {
			t.last = line[:min(len(line), 300)]
		}
	}
	return os.Stdout.Write(b)
}

// ClientKey implements System.
func (l Linux) ClientKey(server string) (string, error) {
	return l.run("", "openvpn", "--tls-crypt-v2", server, "--genkey", "tls-crypt-v2-client")
}
