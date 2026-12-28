// Package pcap reads the headers of the packets that tcpdump wrote. The bytes come from strangers: every length is
// checked, and what is not understood is shown as it is or left out.
package pcap

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
	"strings"
)

// Header is the length of the beginning of a file.
const Header = 24

// largest is more than any packet that tcpdump keeps.
const largest = 262144

// ErrFormat means that the bytes are not a capture.
var ErrFormat = errors.New("this is not a capture that can be read")

// Packet is what its headers say.
type Packet struct {
	At         int64  `json:"at"` // microseconds
	VLAN       uint16 `json:"vlan,omitempty"`
	Protocol   string `json:"protocol"`
	Source     string `json:"source,omitempty"`
	SourcePort uint16 `json:"source_port,omitempty"`
	Target     string `json:"target,omitempty"`
	TargetPort uint16 `json:"target_port,omitempty"`
	Info       string `json:"info,omitempty"`
	Length     uint32 `json:"length"`
}

// Link reads the beginning of a file: the kind of its packets.
func Link(b []byte) (uint32, error) {
	if len(b) < Header || binary.LittleEndian.Uint32(b) != 0xa1b2c3d4 {
		return 0, ErrFormat
	}
	return binary.LittleEndian.Uint32(b[20:]) & 0xffff, nil
}

// Read reads the packets that are complete, and says how many bytes they are.
func Read(b []byte, link uint32) (list []Packet, used int, _ error) {
	list = []Packet{}
	for len(b)-used >= 16 {
		h := b[used:]
		seconds, micro := binary.LittleEndian.Uint32(h), binary.LittleEndian.Uint32(h[4:])
		kept, length := binary.LittleEndian.Uint32(h[8:]), binary.LittleEndian.Uint32(h[12:])
		if kept > largest || micro >= 1e6 {
			return list, used, ErrFormat
		}
		if len(h)-16 < int(kept) {
			break
		}
		p := Packet{At: int64(seconds)*1e6 + int64(micro), Length: length}
		p.frame(h[16:16+kept], link)
		list = append(list, p)
		used += 16 + int(kept)
	}
	return list, used, nil
}

func (p *Packet) frame(b []byte, link uint32) {
	var kind uint16
	switch link {
	case 1: // Ethernet
		if len(b) < 14 {
			p.Protocol = "?"
			return
		}
		kind, b = binary.BigEndian.Uint16(b[12:]), b[14:]
	case 113: // Linux, of a device without a header of its own
		if len(b) < 16 {
			p.Protocol = "?"
			return
		}
		kind, b = binary.BigEndian.Uint16(b[14:]), b[16:]
	case 12, 101: // nothing before the IP header
		kind = 0x0800
		if len(b) > 0 && b[0]>>4 == 6 {
			kind = 0x86dd
		}
	default:
		p.Protocol = "?"
		return
	}
	for (kind == 0x8100 || kind == 0x88a8) && len(b) >= 4 {
		p.VLAN = binary.BigEndian.Uint16(b) & 0xfff
		kind, b = binary.BigEndian.Uint16(b[2:]), b[4:]
	}
	switch kind {
	case 0x0800:
		p.ipv4(b)
	case 0x86dd:
		p.ipv6(b)
	case 0x0806:
		p.arp(b)
	default:
		p.Protocol = fmt.Sprintf("0x%04x", kind)
	}
}

func (p *Packet) arp(b []byte) {
	p.Protocol = "arp"
	if len(b) < 28 || b[4] != 6 || b[5] != 4 {
		return
	}
	p.Source, p.Target = netip.AddrFrom4([4]byte(b[14:18])).String(), netip.AddrFrom4([4]byte(b[24:28])).String()
	p.Info = map[uint16]string{1: "request", 2: "reply"}[binary.BigEndian.Uint16(b[6:])]
}

func (p *Packet) ipv4(b []byte) {
	p.Protocol = "ipv4"
	if len(b) < 20 {
		return
	}
	p.Source, p.Target = netip.AddrFrom4([4]byte(b[12:16])).String(), netip.AddrFrom4([4]byte(b[16:20])).String()
	head := int(b[0]&15) * 4
	if head < 20 || len(b) < head {
		return
	}
	if part := binary.BigEndian.Uint16(b[6:]); part&0x1fff != 0 {
		p.Protocol, p.Info = protocol(b[9]), "fragment"
		return
	}
	p.transport(b[9], b[head:])
}

func (p *Packet) ipv6(b []byte) {
	p.Protocol = "ipv6"
	if len(b) < 40 {
		return
	}
	p.Source, p.Target = netip.AddrFrom16([16]byte(b[8:24])).String(), netip.AddrFrom16([16]byte(b[24:40])).String()
	next := b[6]
	for b = b[40:]; ; {
		switch next {
		case 0, 43, 60: // options and routing
			if len(b) < 8 || len(b) < int(b[1])*8+8 {
				p.Protocol = protocol(next)
				return
			}
			next, b = b[0], b[int(b[1])*8+8:]
		case 44:
			if len(b) < 8 {
				p.Info = "fragment"
				return
			}
			if binary.BigEndian.Uint16(b[2:])&0xfff8 != 0 {
				p.Protocol, p.Info = protocol(b[0]), "fragment"
				return
			}
			next, b = b[0], b[8:]
		default:
			p.transport(next, b)
			return
		}
	}
}

func protocol(n byte) string {
	if name := map[byte]string{1: "icmp", 2: "igmp", 4: "ipip", 6: "tcp", 17: "udp", 47: "gre", 50: "esp", 51: "ah", 58: "icmpv6", 89: "ospf", 112: "vrrp", 132: "sctp"}[n]; name != "" {
		return name
	}
	return fmt.Sprintf("ip %d", n)
}

func (p *Packet) transport(n byte, b []byte) {
	p.Protocol = protocol(n)
	switch n {
	case 6, 17, 132:
		if len(b) < 4 {
			return
		}
		p.SourcePort, p.TargetPort = binary.BigEndian.Uint16(b), binary.BigEndian.Uint16(b[2:])
		if n == 6 && len(b) >= 14 {
			var flags []string
			for i, name := range []string{"FIN", "SYN", "RST", "PSH", "ACK", "URG"} {
				if b[13]&(1<<i) != 0 {
					flags = append(flags, name)
				}
			}
			p.Info = strings.Join(flags, " ")
		}
	case 1, 58:
		if len(b) < 2 {
			return
		}
		names := map[byte]string{0: "echo reply", 3: "unreachable", 5: "redirect", 8: "echo request", 11: "time exceeded"}
		if n == 58 {
			names = map[byte]string{1: "unreachable", 2: "packet too big", 3: "time exceeded", 128: "echo request", 129: "echo reply",
				133: "router solicitation", 134: "router advertisement", 135: "neighbour solicitation", 136: "neighbour advertisement"}
		}
		if p.Info = names[b[0]]; p.Info == "" {
			p.Info = fmt.Sprintf("type %d code %d", b[0], b[1])
		}
	}
}
