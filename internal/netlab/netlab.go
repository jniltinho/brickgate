//go:build integration

// Package netlab builds a LAN, a firewall and a WAN out of network namespaces and sends real packets through them.
// It needs root and runs in a container of its own: make test-integration.
package netlab

import (
	"errors"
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
}

// Load replaces the ruleset of the firewall.
func Load(t *testing.T, ruleset string) {
	t.Helper()
	run(t, "flush ruleset\n"+ruleset, "ip", "netns", "exec", FW, "nft", "-f", "-")
}

// Listen accepts TCP connections on a port of a host, both families, until the test ends.
func Listen(t *testing.T, ns, port string) {
	t.Helper()
	var l net.Listener
	in(t, ns, func() (err error) { l, err = net.Listen("tcp", ":"+port); return })
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
}

// Connects tells whether a host opens a TCP connection to addr:port. Silence and an ICMP or TCP refusal are both false;
// anything else (no route, no address) is a broken lab and fails the test.
func Connects(t *testing.T, ns, addr, port string) bool {
	t.Helper()
	var ok bool
	in(t, ns, func() error {
		c, err := net.DialTimeout("tcp", net.JoinHostPort(addr, port), 700*time.Millisecond)
		if err == nil {
			ok = true
			return c.Close()
		}
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() || errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.EACCES) {
			return nil
		}
		return err
	})
	return ok
}

// in runs f on a thread moved to the namespace. A socket stays in the namespace it was made in.
func in(t *testing.T, ns string, f func() error) {
	t.Helper()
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
	if err := <-done; err != nil {
		t.Fatalf("in %s: %v", ns, err)
	}
}

func run(t *testing.T, stdin string, name string, args ...string) {
	t.Helper()
	c := exec.Command(name, args...)
	c.Stdin = strings.NewReader(stdin)
	if out, err := c.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", name, err, out)
	}
}
