package agent

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"os"
	"syscall"
	"time"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
	"golang.org/x/sys/unix"
)

// echoes is a raw socket of one device: the kernel chooses the source among the addresses of that device.
type echoes struct {
	c  net.PacketConn
	v6 bool
	id int
}

// Echoes implements System.
func (l Linux) Echoes(device string, v6 bool, answer func(from netip.Addr, number uint16)) (Echoes, error) {
	network, any := "ip4:icmp", "0.0.0.0"
	if v6 {
		network, any = "ip6:ipv6-icmp", "::"
	}
	e := &echoes{v6: v6, id: os.Getpid() & 0xffff}
	open := func() (err error) {
		var bound error
		bind := func(fd uintptr) { bound = unix.BindToDevice(int(fd), device) }
		listen := net.ListenConfig{Control: func(_, _ string, c syscall.RawConn) error {
			if err := c.Control(bind); err != nil {
				return err
			}
			return bound
		}}
		e.c, err = listen.ListenPacket(context.Background(), network, any)
		return err
	}
	inside := l.Inside
	if inside == nil {
		inside = func(f func() error) error { return f() }
	}
	if err := inside(open); err != nil {
		return nil, err
	}
	go e.read(answer)
	return e, nil
}

// read ends when the socket is closed.
func (e *echoes) read(answer func(netip.Addr, uint16)) {
	protocol, reply := 1, icmp.Type(ipv4.ICMPTypeEchoReply)
	if e.v6 {
		protocol, reply = 58, ipv6.ICMPTypeEchoReply
	}
	b := make([]byte, 1500)
	for {
		n, from, err := e.c.ReadFrom(b)
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil { // such as a device that went down, and may be back
			time.Sleep(100 * time.Millisecond)
			continue
		}
		m, err := icmp.ParseMessage(protocol, b[:n])
		if err != nil || m.Type != reply {
			continue
		}
		x, ok := m.Body.(*icmp.Echo)
		ip, is := from.(*net.IPAddr)
		if !ok || !is || x.ID != e.id {
			continue
		}
		if a, ok := netip.AddrFromSlice(ip.IP); ok {
			answer(a.Unmap(), uint16(x.Seq))
		}
	}
}

func (e *echoes) Send(to netip.Addr, number uint16) error {
	m := icmp.Message{Type: ipv4.ICMPTypeEcho, Body: &icmp.Echo{ID: e.id, Seq: int(number), Data: []byte("brickgate")}}
	at := &net.IPAddr{IP: to.AsSlice()}
	if e.v6 {
		m.Type = ipv6.ICMPTypeEchoRequest // the kernel writes its checksum, and knows the device of a link-local address
	}
	b, err := m.Marshal(nil)
	if err != nil {
		return err
	}
	_, err = e.c.WriteTo(b, at)
	return err
}

func (e *echoes) Close() error { return e.c.Close() }
