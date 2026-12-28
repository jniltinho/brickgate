//go:build integration

package agent

import (
	"net/netip"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"go-astaro/internal/netlab"
	"go-astaro/internal/pcap"
)

// What was captured is what was sent: IPv4, IPv6 and a VLAN, over the card that carries it.
func TestLabCapture(t *testing.T) {
	netlab.New(t)
	netlab.Run(netlab.FW, "", "sh", "-ec", "ip link add link lan0 name lan0.7 type vlan id 7; ip addr add 10.0.7.1/24 dev lan0.7; ip link set lan0.7 up")
	netlab.Run(netlab.LAN, "", "sh", "-ec", "ip link add link eth0 name eth0.7 type vlan id 7; ip addr add 10.0.7.2/24 dev eth0.7; ip link set eth0.7 up")
	netlab.Load(t, "")
	l := Linux{Prefix: []string{"nsenter", "--net=/run/netns/" + netlab.FW}}
	c := newCaptures(l, t.TempDir())
	capture := func(want Capture, send func()) []pcap.Packet {
		t.Helper()
		want.Seconds = 30
		if _, err := c.start(want); err != nil {
			t.Fatal(err)
		}
		until(t, "tcpdump begins", func() bool { return c.status().Size > 0 })
		if out, err := exec.Command("ps", "-C", "tcpdump", "-o", "user=").Output(); err != nil || strings.TrimSpace(string(out)) != "tcpdump" {
			t.Errorf("tcpdump runs as %q %v", out, err)
		}
		send()
		time.Sleep(1200 * time.Millisecond)
		st, err := c.end()
		if err != nil || st.Reason != "stopped" {
			t.Fatalf("%+v %v", st, err)
		}
		b, err := os.ReadFile(c.file)
		if err != nil {
			t.Fatal(err)
		}
		link, err := pcap.Link(b)
		if err != nil {
			t.Fatal(err)
		}
		list, used, err := pcap.Read(b[pcap.Header:], link)
		if err != nil || used != len(b)-pcap.Header || int64(len(b)) != st.Size {
			t.Errorf("%d of %d bytes, %+v: %v", used, len(b), st, err)
		}
		return list
	}
	send := func() {
		for _, to := range []string{"10.0.0.1", "fd00:1::1", "10.0.7.1"} {
			netlab.Run(netlab.LAN, "sent", "python3", "-c", `
import socket, sys
s = socket.socket(socket.AF_INET6 if ":" in sys.argv[1] else socket.AF_INET, socket.SOCK_DGRAM); s.bind(("", 5353))
for port in (9000, 9001): s.sendto(b"x" * 500, (sys.argv[1], port))`, to)
		}
	}
	has := func(list []pcap.Packet, target string) bool {
		return slices.ContainsFunc(list, func(p pcap.Packet) bool {
			return p.Protocol == "udp" && p.Target == target && p.SourcePort == 5353 && p.TargetPort == 9000 && p.Length >= 542
		})
	}
	list := capture(Capture{Device: "lan0", Protocol: "udp", Port: 9000}, send)
	if len(list) != 3 || !has(list, "10.0.0.1") || !has(list, "fd00:1::1") || !has(list, "10.0.7.1") {
		t.Errorf("%+v", list)
	}
	list = capture(Capture{Device: "lan0.7", Whole: true}, send)
	if !has(list, "10.0.7.1") || has(list, "10.0.0.1") {
		t.Errorf("the VLAN: %+v", list)
	}
	list = capture(Capture{Device: "lan0", Hosts: []netip.Prefix{netip.MustParsePrefix("fd00:1::/64")}, Port: 9001}, send)
	if len(list) != 1 || list[0].Target != "fd00:1::1" || list[0].TargetPort != 9001 {
		t.Errorf("one network: %+v", list)
	}

	// who reads it is gone, as when the agent is killed: tcpdump ends too
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	p := exec.Command("nsenter", "--net=/run/netns/"+netlab.FW, "tcpdump", "-Z", "tcpdump", "-U", "-i", "lan0", "-w", "-")
	p.Stdout = w
	if err := p.Start(); err != nil {
		t.Fatal(err)
	}
	w.Close()
	time.Sleep(500 * time.Millisecond)
	r.Close()
	go func() { _ = p.Wait() }()
	until(t, "tcpdump ends", func() bool { send(); return exec.Command("pgrep", "-x", "tcpdump").Run() != nil })
}
