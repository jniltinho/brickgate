package agent

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"time"

	"golang.org/x/sys/unix"
)

// OtherServer asks for an address by DHCP on a card and takes none: it gives the server that offers one, if another
// machine is one. It writes whole packets, because the card has no address and the filter is not to be opened for it.
func OtherServer(device string) (server netip.Addr, _ error) {
	card, err := net.InterfaceByName(device)
	if err != nil {
		return server, err
	}
	const proto = unix.ETH_P_IP<<8&0xff00 | unix.ETH_P_IP>>8 // in the order of the network
	fd, err := unix.Socket(unix.AF_PACKET, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC, proto)
	if err != nil {
		return server, err
	}
	defer unix.Close(fd)
	to := &unix.SockaddrLinklayer{Protocol: proto, Ifindex: card.Index, Halen: 6, Addr: [8]byte{255, 255, 255, 255, 255, 255}}
	if err := errors.Join(unix.Bind(fd, to), unix.SetsockoptTimeval(fd, unix.SOL_SOCKET, unix.SO_RCVTIMEO, &unix.Timeval{Usec: 200000})); err != nil {
		return server, err
	}
	id := make([]byte, 4)
	_, _ = rand.Read(id)
	question := discover(card.HardwareAddr, id)
	in := make([]byte, 2048)
	for range 3 {
		if err := unix.Sendto(fd, question, 0, to); err != nil {
			return server, err
		}
		for end := time.Now().Add(1500 * time.Millisecond); time.Now().Before(end); {
			n, _, err := unix.Recvfrom(fd, in, 0)
			if err != nil {
				if errors.Is(err, unix.EAGAIN) || errors.Is(err, unix.EINTR) {
					continue
				}
				return server, err
			}
			if a, ok := offer(in[:n], id); ok {
				return a, nil
			}
		}
	}
	return server, nil
}

var cookie = []byte{99, 130, 83, 99}

// discover is a DHCPDISCOVER from 0.0.0.0 to everybody.
func discover(mac net.HardwareAddr, id []byte) []byte {
	b := make([]byte, 28+236, 300)
	dhcp := b[28:]
	dhcp[0], dhcp[1], dhcp[2] = 1, 1, 6
	copy(dhcp[4:], id)
	dhcp[10] = 0x80 // the answer goes to everybody too
	copy(dhcp[28:34], mac)
	b = append(append(b, cookie...), 53, 1, 1, 255)
	b = append(b, make([]byte, 28+300-len(b))...) // some servers want the size of BOOTP
	ip, udp := b[:20], b[20:28]
	copy(ip, []byte{0x45, 0, 0, 0, 0, 0, 0, 0, 64, 17, 0, 0, 0, 0, 0, 0, 255, 255, 255, 255})
	binary.BigEndian.PutUint16(ip[2:], uint16(len(b)))
	var sum uint32
	for i := 0; i < 20; i += 2 {
		sum += uint32(binary.BigEndian.Uint16(ip[i:]))
	}
	binary.BigEndian.PutUint16(ip[10:], ^uint16(sum+sum>>16))
	binary.BigEndian.PutUint16(udp, 68)
	binary.BigEndian.PutUint16(udp[2:], 67)
	binary.BigEndian.PutUint16(udp[4:], uint16(len(b)-20)) // no checksum: IPv4 allows it
	return b
}

// offer reads the server of a DHCPOFFER that answers this question.
func offer(b, id []byte) (server netip.Addr, ok bool) {
	if len(b) < 20 || b[0]>>4 != 4 || b[9] != 17 {
		return server, false
	}
	server = netip.AddrFrom4([4]byte(b[12:16]))
	head := int(b[0]&15) * 4
	if head < 20 || len(b) < head+8+240 || binary.BigEndian.Uint16(b[head+2:]) != 68 {
		return server, false
	}
	d := b[head+8:]
	if d[0] != 2 || !bytes.Equal(d[4:8], id) || !bytes.Equal(d[236:240], cookie) {
		return server, false
	}
	for o := d[240:]; len(o) >= 2 && o[0] != 255; {
		if o[0] == 0 {
			o = o[1:]
			continue
		}
		n := int(o[1])
		if len(o) < 2+n {
			break
		}
		switch {
		case o[0] == 53 && n == 1:
			ok = o[2] == 2
		case o[0] == 54 && n == 4:
			server = netip.AddrFrom4([4]byte(o[2:6]))
		}
		o = o[2+n:]
	}
	return server, ok
}
