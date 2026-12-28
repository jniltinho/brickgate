package pcap

import (
	"encoding/binary"
	"encoding/hex"
	"reflect"
	"strings"
	"testing"
)

// file has one record for each packet, given in hexadecimal.
func file(link uint32, packets ...string) []byte {
	b := binary.LittleEndian.AppendUint32(nil, 0xa1b2c3d4)
	b = append(b, make([]byte, 16)...)
	b = binary.LittleEndian.AppendUint32(b, link)
	for _, text := range packets {
		data, err := hex.DecodeString(strings.ReplaceAll(text, " ", ""))
		if err != nil {
			panic(err)
		}
		for _, n := range []uint32{1700000000, 5, uint32(len(data)), 1500} {
			b = binary.LittleEndian.AppendUint32(b, n)
		}
		b = append(b, data...)
	}
	return b
}

const (
	cards  = "020000000001 020000000002 "
	ip4    = "4500003c 00004000 40060000 0a000005 cb007102 "
	syn    = "c000 01bb 00000001 00000000 50 02 ffff 0000 0000"
	ip6udp = "60000000 0008 11 40 fd000001000000000000000000000005 20010db8000000000000000000000001 1388 0035 0008 0000"
)

var known = []struct {
	name, data string
	want       Packet
}{
	{"tcp", cards + "0800" + ip4 + syn, Packet{Protocol: "tcp", Source: "10.0.0.5", SourcePort: 49152, Target: "203.0.113.2", TargetPort: 443, Info: "SYN"}},
	{"vlan", cards + "8100 000a 0800" + ip4 + strings.Replace(syn, "50 02", "50 12", 1), Packet{VLAN: 10, Protocol: "tcp", Source: "10.0.0.5", SourcePort: 49152, Target: "203.0.113.2", TargetPort: 443, Info: "SYN ACK"}},
	{"udp over IPv6", cards + "86dd" + ip6udp, Packet{Protocol: "udp", Source: "fd00:1::5", SourcePort: 5000, Target: "2001:db8::1", TargetPort: 53}},
	{"options of IPv6", cards + "86dd 60000000 0010 00 40 fd000001000000000000000000000005 ff020000000000000000000000000001 3a00050200000100 8700 0000", Packet{Protocol: "icmpv6", Source: "fd00:1::5", Target: "ff02::1", Info: "neighbour solicitation"}},
	{"fragment", cards + "0800 4500003c 0000 0010 40110000 0a000005 cb007102 11223344", Packet{Protocol: "udp", Source: "10.0.0.5", Target: "203.0.113.2", Info: "fragment"}},
	{"arp", cards + "0806 0001 0800 06 04 0001 020000000002 0a000005 000000000000 0a000001", Packet{Protocol: "arp", Source: "10.0.0.5", Target: "10.0.0.1", Info: "request"}},
	{"esp", cards + "0800 4500003c 00000000 40320000 0a000005 cb007102 11223344", Packet{Protocol: "esp", Source: "10.0.0.5", Target: "203.0.113.2"}},
}

func TestRead(t *testing.T) {
	for _, c := range known {
		b := file(1, c.data)
		link, err := Link(b)
		list, used, err2 := Read(b[Header:], link)
		c.want.At, c.want.Length = 1700000000000005, 1500
		if err != nil || err2 != nil || used != len(b)-Header || !reflect.DeepEqual(list, []Packet{c.want}) {
			t.Errorf("%s: %v %v %d\n%+v\n%+v", c.name, err, err2, used, list, c.want)
		}
	}
	// a tunnel has no Ethernet header
	if list, _, _ := Read(file(101, ip6udp)[Header:], 101); len(list) != 1 || list[0].TargetPort != 53 {
		t.Errorf("%+v", list)
	}
	if _, err := Link([]byte("not a capture, only some text that is long enough")); err != ErrFormat {
		t.Error(err)
	}
}

// Cut at each byte: in the file, the packet waits for the rest; in the packet itself, nothing breaks.
func TestCut(t *testing.T) {
	for _, c := range known {
		b := file(1, c.data)[Header:]
		for i := range b {
			if list, used, err := Read(b[:i], 1); err != nil || len(list) != 0 || used != 0 {
				t.Fatalf("%s cut at %d: %v %d %v", c.name, i, list, used, err)
			}
		}
		data := strings.ReplaceAll(c.data, " ", "")
		for i := 0; i < len(data); i += 2 {
			if list, _, err := Read(file(1, data[:i])[Header:], 1); err != nil || len(list) != 1 || list[0].Protocol == "" {
				t.Fatalf("%s with %d bytes: %v %v", c.name, i/2, list, err)
			}
		}
	}
}

func FuzzRead(f *testing.F) {
	for _, c := range known {
		f.Add(file(1, c.data)[Header:], uint32(1))
	}
	f.Add(file(101, ip6udp)[Header:], uint32(101))
	f.Fuzz(func(t *testing.T, b []byte, link uint32) {
		if list, used, err := Read(b, link); used > len(b) || err == nil && len(b)-used >= 16+largest || len(list)*16 > used {
			t.Fatal(len(list), used, err)
		}
	})
}
