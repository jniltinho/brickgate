package cmd

import (
	"cmp"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/term"

	"brickgate/internal/agent"
)

// firstStart exists on a machine of the installer image until its setup is confirmed. SSH and the setup on the screen
// look at it.
const firstStart = "/var/lib/brickgate-first-start"

// leaveWhenDone ends the questions of this terminal when somebody finished the setup, or restored a backup, at another.
func leaveWhenDone() {
	terminalBefore, _ := term.GetState(int(os.Stdin.Fd())) // the pages change it
	for range time.Tick(time.Second) {
		if _, err := os.Stat(firstStart); err != nil && !settingUp.Load() {
			if terminalBefore != nil {
				_ = term.Restore(int(os.Stdin.Fd()), terminalBefore)
				fmt.Print("\x1b[H\x1b[2J\x1b[?25h")
			}
			fmt.Println("\n\nThe setup was finished at another terminal.")
			os.Exit(0)
		}
	}
}

type card struct {
	name, mac, speed string
	cable            bool
}

func (c card) String() string {
	cable := "no cable"
	if c.cable {
		cable = strings.TrimSpace("cable " + c.speed)
	}
	return fmt.Sprintf("%-8s %s  %s", c.name, c.mac, cable)
}

const netDevices = "/sys/class/net"

// physical lists every card, configured or not. One that is off knows nothing of its cable: it is on for a moment,
// without an address of any kind.
func physical() ([]card, error) {
	names, err := cardNames(netDevices)
	if err != nil {
		return nil, err
	}
	defer raise(names)()
	var out []card
	for _, n := range names {
		out = append(out, readCard(filepath.Join(netDevices, n), n))
	}
	return out, nil
}

// raise turns on the cards that are off, until lower is called.
func raise(names []string) (lower func()) {
	var off []string
	var undo []func()
	for _, n := range names {
		if _, err := os.ReadFile(filepath.Join(netDevices, n, "carrier")); err != nil {
			off = append(off, n)
		}
	}
	for _, n := range off {
		v6 := "/proc/sys/net/ipv6/conf/" + n + "/disable_ipv6"
		was, err := os.ReadFile(v6)
		if err == nil {
			err = os.WriteFile(v6, []byte("1"), 0)
			undo = append(undo, func() { _ = os.WriteFile(v6, was, 0) })
		}
		if err == nil || errors.Is(err, os.ErrNotExist) { // a kernel without IPv6
			_ = exec.Command("ip", "link", "set", n, "up").Run()
			undo = append(undo, func() { _ = exec.Command("ip", "link", "set", n, "down").Run() })
		}
	}
	if len(off) > 0 {
		time.Sleep(4 * time.Second) // what a copper card needs to agree on a speed
	}
	return func() {
		for _, f := range slices.Backward(undo) {
			f()
		}
	}
}

// otherServer looks for a machine that gives addresses on the cable of a card.
func otherServer(name string) (server netip.Addr, _ error) {
	fmt.Println("Looking for another DHCP server there...")
	unlock, err := lockSetup()
	if err != nil {
		return server, err
	}
	defer unlock()
	defer raise([]string{name})()
	return agent.OtherServer(name) // without a cable nobody answers
}

// cardNames are the devices with hardware behind them, in the order of their numbers.
func cardNames(dir string) (out []string, _ error) {
	all, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, e := range all {
		kind, _ := os.ReadFile(filepath.Join(dir, e.Name(), "type"))
		_, real := os.Stat(filepath.Join(dir, e.Name(), "device"))
		_, wireless := os.Stat(filepath.Join(dir, e.Name(), "wireless"))
		if real == nil && wireless != nil && strings.TrimSpace(string(kind)) == "1" {
			out = append(out, e.Name())
		}
	}
	slices.SortFunc(out, func(a, b string) int { return cmp.Or(cmp.Compare(len(a), len(b)), strings.Compare(a, b)) })
	return out, nil
}

func readCard(path, name string) card {
	read := func(file string) string {
		b, _ := os.ReadFile(filepath.Join(path, file))
		return strings.TrimSpace(string(b))
	}
	c := card{name: name, mac: read("address"), cable: read("carrier") == "1"}
	if s := read("speed"); c.cable && s != "" && s != "-1" {
		c.speed = s + " Mbit/s"
	}
	return c
}
