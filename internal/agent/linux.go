package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"go-astaro/internal/render"
)

// Linux is the real System, over nft, ip and conntrack of Debian.
type Linux struct {
	Prefix []string // put before each command: the tests enter a network namespace with it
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
	out, err := l.run("", "ip", "-j", "address", "show")
	if err != nil {
		return f, err
	}
	var links []struct {
		Name  string `json:"ifname"`
		Addrs []struct {
			Local      netip.Addr `json:"local"`
			Length     int        `json:"prefixlen"`
			Tentative  bool       `json:"tentative"`
			Temporary  bool       `json:"temporary"`
			Deprecated bool       `json:"deprecated"`
		} `json:"addr_info"`
	}
	if err := json.Unmarshal([]byte(out), &links); err != nil {
		return f, fmt.Errorf("ip address: %w", err)
	}
	for _, n := range links {
		for _, a := range n.Addrs {
			if a.Local.IsValid() && !a.Tentative && !a.Temporary && !a.Deprecated {
				f.Addresses[n.Name] = append(f.Addresses[n.Name], netip.PrefixFrom(a.Local, a.Length))
			}
		}
	}
	return f, nil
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
	_, err := l.run(ruleset, "nft", "-f", "-")
	return err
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
