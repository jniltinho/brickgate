//go:build integration

// Package netlab builds a LAN, a firewall and a WAN out of network namespaces and sends real packets through them.
// It needs root and runs in a container of its own: make test-integration.
package netlab

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// The hosts of the lab. The firewall is .1 / ::1 of both networks, on its interfaces "lan0" and "wan0".
const (
	LAN = "lan"
	FW  = "fw"
	WAN = "wan"

	LAN4 = "10.0.0.2"
	LAN6 = "fd00:1::2"
	WAN4 = "203.0.113.2"
	WAN6 = "2001:db8:1::2"
)

// New builds the lab, with forwarding on and no ruleset, and removes it when the test ends.
func New(t *testing.T) {
	t.Helper()
	clean := func() {
		for _, ns := range []string{LAN, FW, WAN} {
			_ = exec.Command("ip", "netns", "del", ns).Run() // absent on the first run
		}
	}
	clean()
	t.Cleanup(clean)
	run(t, "", "sh", "-ec", `
		for ns in lan fw wan; do
			ip netns add $ns; ip -n $ns link set lo up
			# without this the link-local addresses are unusable for the first two seconds
			ip netns exec $ns sh -c 'for i in all default; do echo 0 > /proc/sys/net/ipv6/conf/$i/accept_dad; done'
		done
		ip link add lan0 netns fw type veth peer name eth0 netns lan
		ip link add wan0 netns fw type veth peer name eth0 netns wan
		net() { # namespace, its addresses, the firewall's interface and addresses
			ip -n $1 addr add $2/24 dev eth0; ip -n $1 addr add $3/64 dev eth0 nodad; ip -n $1 link set eth0 up
			ip -n fw addr add $5/24 dev $4; ip -n fw addr add $6/64 dev $4 nodad; ip -n fw link set $4 up
			ip -n $1 route add default via $5; ip -n $1 -6 route add default via $6
		}
		net lan 10.0.0.2 fd00:1::2 lan0 10.0.0.1 fd00:1::1
		net wan 203.0.113.2 2001:db8:1::2 wan0 203.0.113.1 2001:db8:1::1
		ip netns exec fw sh -c 'echo 1 > /proc/sys/net/ipv4/ip_forward; echo 1 > /proc/sys/net/ipv6/conf/all/forwarding'`)
	// a new link takes a moment, IPv6 the longest
	for _, a := range []struct{ ns, addr string }{{LAN, WAN4}, {LAN, WAN6}, {WAN, LAN6}} {
		for start := time.Now(); !Pings(a.ns, a.addr); {
			if time.Since(start) > 10*time.Second {
				t.Fatalf("the lab is broken: %s does not reach %s", a.ns, a.addr)
			}
		}
	}
}

// Load replaces the ruleset of the firewall.
func Load(t *testing.T, ruleset string) {
	t.Helper()
	run(t, "flush ruleset\n"+ruleset, "ip", "netns", "exec", FW, "nft", "-f", "-")
}

// Listen accepts TCP connections on a port of a host, both families, until the test ends, and tells each client who
// answered it and which address it was seen with.
func Listen(t *testing.T, ns, port string) {
	t.Helper()
	l := Listener(t, ns, ":"+port)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			host, _, _ := net.SplitHostPort(c.RemoteAddr().String())
			fmt.Fprint(c, ns, " ", strings.TrimPrefix(host, "::ffff:"))
			c.Close()
		}
	}()
}

// Listener opens a TCP port of a host for the test to serve; it is closed when the test ends.
func Listener(t *testing.T, ns, addr string) (l net.Listener) {
	t.Helper()
	in(t, ns, func() (err error) { l, err = net.Listen("tcp", addr); return })
	t.Cleanup(func() { l.Close() })
	return
}

// Conn opens a connection inside a host; it is closed when the test ends.
func Conn(t *testing.T, ns string, open func() (net.Conn, error)) (c net.Conn) {
	t.Helper()
	in(t, ns, func() (err error) { c, err = open(); return })
	t.Cleanup(func() { c.Close() })
	return
}

// Reaches tells whether a TCP connection is accepted, without waiting for an answer over it.
func Reaches(t *testing.T, ns, addr, port string) (ok bool) {
	t.Helper()
	in(t, ns, func() error {
		c, err := net.DialTimeout("tcp", net.JoinHostPort(addr, port), 300*time.Millisecond)
		if ok = err == nil; ok {
			c.Close()
		}
		return nil
	})
	return
}

// Connects tells whether a host opens a TCP connection to addr:port.
func Connects(t *testing.T, ns, addr, port string) bool {
	t.Helper()
	return Dial(t, ns, "", addr, port) != ""
}

// Dial opens a TCP connection, from a given address or any, and returns "<host that answered> <address it saw>".
// Silence and an ICMP or TCP refusal are both "": Refused tells them apart. Anything else (no route,
// no address) is a broken lab and fails the test.
func Dial(t *testing.T, ns, from, addr, port string) string {
	t.Helper()
	seen, _ := dial(t, ns, from, addr, port)
	return seen
}

// Refused tells whether a connection gets an immediate answer that denies it.
func Refused(t *testing.T, ns, addr, port string) bool {
	t.Helper()
	_, refused := dial(t, ns, "", addr, port)
	return refused
}

func dial(t *testing.T, ns, from, addr, port string) (seen string, refused bool) {
	t.Helper()
	in(t, ns, func() error {
		d := net.Dialer{Timeout: 300 * time.Millisecond}
		if from != "" {
			d.LocalAddr = &net.TCPAddr{IP: net.ParseIP(from)}
		}
		c, err := d.Dial("tcp", net.JoinHostPort(addr, port))
		if err == nil {
			defer c.Close()
			_ = c.SetDeadline(time.Now().Add(time.Second))
			b, err := io.ReadAll(c)
			seen = string(b)
			return err
		}
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return nil
		}
		if errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.EACCES) || errors.Is(err, syscall.EHOSTUNREACH) {
			refused = true
			return nil
		}
		return err
	})
	return
}

// Run executes a command in a namespace and returns what it wrote; failed tells whether it ended with an error.
func Run(ns, stdin string, command ...string) (out string, failed bool) {
	c := exec.Command("ip", append([]string{"netns", "exec", ns}, command...)...)
	c.Stdin = strings.NewReader(stdin)
	b, err := c.CombinedOutput()
	return string(b), err != nil
}

// Pings tells whether a host gets an answer to an echo request.
func Pings(ns, addr string) bool {
	_, failed := Run(ns, "", "ping", "-n", "-c1", "-W1", addr)
	return !failed
}

// Second gives the firewall another card, "wan1", to another provider: 192.0.2.2 and 2001:db8:2::2 on "eth1" of WAN.
func Second(t *testing.T) {
	t.Helper()
	run(t, "", "sh", "-ec", `
		ip link add wan1 netns fw type veth peer name eth1 netns wan
		ip -n wan addr add 192.0.2.2/24 dev eth1; ip -n wan addr add 2001:db8:2::2/64 dev eth1 nodad; ip -n wan link set eth1 up`)
}

// Inside runs what opens a socket in a host.
func Inside(ns string) func(func() error) error {
	return func(f func() error) error { return enter(ns, f) }
}

// in runs f on a thread moved to the namespace. A socket stays in the namespace it was made in.
func in(t *testing.T, ns string, f func() error) {
	t.Helper()
	if err := enter(ns, f); err != nil {
		t.Fatalf("in %s: %v", ns, err)
	}
}

func enter(ns string, f func() error) error {
	done := make(chan error)
	go func() {
		runtime.LockOSThread() // never unlocked: the runtime discards the thread with the goroutine
		h, err := os.Open("/run/netns/" + ns)
		if err == nil {
			defer h.Close()
			if err = unix.Setns(int(h.Fd()), unix.CLONE_NEWNET); err == nil {
				err = f()
			}
		}
		done <- err
	}()
	return <-done
}

func run(t *testing.T, stdin string, name string, args ...string) {
	t.Helper()
	c := exec.Command(name, args...)
	c.Stdin = strings.NewReader(stdin)
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", name, err, out)
	}
}

// Networkd starts the real systemd-networkd in the firewall and returns what commands need before them to talk to it.
func Networkd(t *testing.T) []string {
	t.Helper()
	enter := []string{"nsenter", "--net=/run/netns/" + FW}
	run(t, "", "sh", "-ec", `install -d /run/dbus /run/systemd; install -d -o systemd-network -g systemd-network /run/systemd/netif
		rm -f /run/dbus/pid; dbus-daemon --system --fork`)
	Start(t, FW, "/usr/lib/systemd/systemd-networkd")
	for start := time.Now(); exec.Command(enter[0], enter[1], "networkctl", "reload").Run() != nil; time.Sleep(50 * time.Millisecond) {
		if time.Since(start) > 10*time.Second {
			t.Fatal("systemd-networkd does not answer")
		}
	}
	return enter
}

// Start runs a program in a host until the test ends. It does not use "ip netns exec", whose own /sys would make
// networkd wait for udev.
func Start(t *testing.T, ns string, command ...string) {
	t.Helper()
	c := exec.Command("nsenter", append([]string{"--net=/run/netns/" + ns}, command...)...)
	var out strings.Builder
	c.Stdout, c.Stderr = &out, &out
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = c.Process.Kill()
		_ = c.Wait()
		if t.Failed() {
			t.Logf("%s:\n%s", command[0], out.String())
		}
	})
}
