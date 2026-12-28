//go:build integration

package render

import (
	"net/netip"
	"testing"

	"brickgate/internal/model"
	"brickgate/internal/netlab"
)

// The ports are only in the first fragment: the others must not open or close anything by themselves.
func TestLabFragments(t *testing.T) {
	l := newLab(t)
	l.add("u7000", "service", &model.Service{Protocol: "udp", Destination: model.Ports{From: 7000, To: 7000}})
	l.rule("allow", "lanhost", "u7000", "wanhost")
	l.load()
	for _, x := range []struct{ port, want string }{{"7000", "2 whole"}, {"7001", "0 whole"}} {
		// one whole datagram of 4000 bytes for each family, sent through the firewall while the other end listens
		out, failed := netlab.Run(netlab.WAN, "", "sh", "-ec", `python3 -c '
import socket, subprocess, sys
got = 0
ends = []
for a, b in ((socket.AF_INET, "`+netlab.WAN4+`"), (socket.AF_INET6, "`+netlab.WAN6+`")):
    s = socket.socket(a, socket.SOCK_DGRAM); s.settimeout(1); s.bind((b, `+x.port+`)); ends.append(s)
print("ready", flush=True)
sys.stdin.close()
for s in ends:
    try: got += len(s.recv(9000)) == 4000
    except TimeoutError: pass
print(got, "whole")' & sleep .3
ip netns exec `+netlab.LAN+` python3 -c '
import socket
for a, b in ((socket.AF_INET, "`+netlab.WAN4+`"), (socket.AF_INET6, "`+netlab.WAN6+`")):
    socket.socket(a, socket.SOCK_DGRAM).sendto(bytes(4000), (b, `+x.port+`))'
wait`)
		if failed || out != "ready\n"+x.want+"\n" && out != "ready\n"+x.want {
			t.Errorf("fragments to port %s: %q, want %q", x.port, out, x.want)
		}
	}
}

// A host is the addresses that its definition has: a rule that closes one of them says nothing about the others, that
// IPv6 gives to a computer by itself.
func TestLabSecondAddress(t *testing.T) {
	l := newLab(t)
	const temporary = "fd00:1::beef"
	if out, failed := netlab.Run(netlab.LAN, "", "ip", "-6", "addr", "add", temporary+"/64", "dev", "eth0", "nodad"); failed {
		t.Fatal(out)
	}
	from := func(what, source, want string) {
		t.Helper()
		if got := netlab.Dial(t, netlab.LAN, source, netlab.WAN6, "80"); got != want {
			t.Errorf("%s, from %s: %q, want %q", what, source, got, want)
		}
	}
	l.rule("drop", "lanhost", "p80", model.Any)
	l.rule("allow", "lan:network", "p80", model.Any)
	l.load()
	from("the host is closed", netlab.LAN6, "")
	from("its other address is not the host", temporary, "wan "+temporary) // the way to close it is the network
	l.clear()
	l.add("lan64", "network", &model.Network{IPv6: netip.MustParsePrefix("fd00:1::/64")})
	l.rule("drop", "lan64", "p80", model.Any)
	l.rule("allow", model.Any, "p80", model.Any)
	l.load()
	from("the network is closed", temporary, "")
}
