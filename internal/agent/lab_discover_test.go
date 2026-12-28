//go:build integration

package agent

import (
	"net"
	"net/netip"
	"testing"

	"go-astaro/internal/netlab"
)

// The search for another DHCP server finds one through a filter that lets nothing in, and takes no address.
func TestLabOtherServer(t *testing.T) {
	netlab.New(t)
	netlab.Run(netlab.LAN, "", "nft", "add table inet f; add chain inet f in { type filter hook input priority 0; policy drop; }")
	ask := func() (server netip.Addr) {
		netlab.Conn(t, netlab.LAN, func() (net.Conn, error) {
			a, err := OtherServer("eth0")
			server = a
			c, _ := net.Pipe()
			return c, err
		})
		return
	}
	if a := ask(); a.IsValid() {
		t.Fatalf("%s answers, and nobody serves", a)
	}
	netlab.Start(t, netlab.FW, "dnsmasq", "-k", "-u", "root", "--port=0", "--log-facility=-", "--pid-file=", "--dhcp-leasefile=/run/leases", "--interface=lan0", "--dhcp-range=10.0.0.100,10.0.0.110")
	until(t, "the server is not found", func() bool { return ask() == netip.MustParseAddr("10.0.0.1") })
	if out, _ := netlab.Run(netlab.FW, "", "cat", "/run/leases"); out != "" {
		t.Errorf("an address was taken: %s", out)
	}
}
