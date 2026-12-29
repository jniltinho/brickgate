package model

import (
	"crypto/rand"
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"strings"
)

// Automatic definitions. They are computed, never stored, so they cannot be edited and follow their interface.
const (
	Any        ID = "net:any"
	Internet   ID = "net:internet"
	AnyService ID = "svc:any"

	suffixAddress   = ":address"
	suffixNetwork   = ":network"
	suffixBroadcast = ":broadcast"
	prefixAccount   = "account:"
)

// Own splits the ID of an automatic definition of an interface: "wan:address:web" is the interface "wan", the part
// "address" and the additional address "web".
func (id ID) Own() (iface ID, part string, extra ID, ok bool) {
	if iface = id.owner(); iface == "" {
		return
	}
	part, rest, _ := strings.Cut(string(id)[len(iface)+1:], ":")
	return iface, part, ID(rest), true
}

// Account is the automatic definition of a VPN account, "account:7": the addresses that it always gets.
func Account(number uint) ID { return ID(fmt.Sprintf("%s%d", prefixAccount, number)) }

// IsAccount tells whether an ID is one of an account. Accounts are not in the document: whether it exists is known by
// the server, and an account that is gone has no address.
func (id ID) IsAccount() bool {
	n, ok := strings.CutPrefix(string(id), prefixAccount)
	v, err := strconv.ParseUint(n, 10, 32)
	return ok && err == nil && v > 0 && string(Account(uint(v))) == string(id)
}

// owner is the interface of an automatic definition ("wan:address", "wan:address:web"), or nothing.
func (id ID) owner() ID {
	before, _, ok := strings.Cut(string(id), ":")
	if !ok || before == "net" || before == "svc" || before+":" == prefixAccount {
		return ""
	}
	return ID(before)
}

func num(n uint8) *uint8 { return &n }

func port(name, id, protocol string, from uint16, to ...uint16) Object {
	p := Ports{from, from}
	if to != nil {
		p.To = to[0]
	}
	return Object{ID: ID("svc:" + id), Kind: "service", Name: name, Data: &Service{Protocol: protocol, Destination: p}}
}

func group(name, id string, members ...ID) Object {
	return Object{ID: ID("svc:" + id), Kind: "service_group", Name: name, Data: &ServiceGroup{Members: members}}
}

var predefined = []Object{
	{ID: AnyService, Kind: "service", Name: "Any", Data: &Service{Protocol: "any"}},
	port("BGP", "bgp", "tcp", 179),
	port("DNS", "dns", "tcp_udp", 53),
	port("FTP", "ftp", "tcp", 21),
	port("HTTP", "http", "tcp", 80),
	port("HTTP proxy", "http-proxy", "tcp", 8080),
	port("HTTP/3", "http3", "udp", 443),
	port("HTTPS", "https", "tcp", 443),
	port("IMAP", "imap", "tcp", 143),
	port("IMAPS", "imaps", "tcp", 993),
	port("IPsec IKE", "ipsec-ike", "udp", 500),
	port("IPsec NAT-T", "ipsec-nat-t", "udp", 4500),
	port("Kerberos", "kerberos", "tcp_udp", 88),
	port("L2TP", "l2tp", "udp", 1701),
	port("LDAP", "ldap", "tcp_udp", 389),
	port("LDAPS", "ldaps", "tcp", 636),
	port("Microsoft SQL", "mssql", "tcp", 1433),
	port("MySQL", "mysql", "tcp", 3306),
	port("NTP", "ntp", "udp", 123),
	port("OpenVPN", "openvpn", "udp", 1194),
	port("POP3", "pop3", "tcp", 110),
	port("POP3S", "pop3s", "tcp", 995),
	port("PostgreSQL", "postgresql", "tcp", 5432),
	port("PPTP", "pptp", "tcp", 1723),
	port("RADIUS", "radius", "udp", 1812, 1813),
	port("RDP", "rdp", "tcp_udp", 3389),
	port("SIP", "sip", "tcp_udp", 5060),
	port("SMB", "smb", "tcp", 445),
	port("SMTP", "smtp", "tcp", 25),
	port("SMTP submission", "submission", "tcp", 587),
	port("SMTPS", "smtps", "tcp", 465),
	port("SNMP", "snmp", "udp", 161, 162),
	port("SSH", "ssh", "tcp", 22),
	port("Syslog", "syslog", "udp", 514),
	port("Telnet", "telnet", "tcp", 23),
	port("TFTP", "tftp", "udp", 69),
	port("VNC", "vnc", "tcp", 5900, 5909),
	{ID: "svc:ping4", Kind: "service", Name: "Ping (IPv4)", Data: &Service{Protocol: "icmp", Type: num(8), Code: num(0)}},
	{ID: "svc:ping6", Kind: "service", Name: "Ping (IPv6)", Data: &Service{Protocol: "icmpv6", Type: num(128), Code: num(0)}},
	{ID: "svc:gre", Kind: "service", Name: "GRE", Data: &Service{Protocol: "ip", Number: 47}},
	{ID: "svc:esp", Kind: "service", Name: "IPsec ESP", Data: &Service{Protocol: "ip", Number: 50}},
	group("Ping", "ping", "svc:ping4", "svc:ping6"),
	group("Web surfing", "web", "svc:http", "svc:https", "svc:http3"),
	group("E-mail", "email", "svc:smtp", "svc:submission", "svc:smtps", "svc:imap", "svc:imaps", "svc:pop3", "svc:pop3s"),
}

// Predefined lists the services every firewall has.
func Predefined() []Object { return slices.Clone(predefined) }

// NewDocument is the configuration of a new firewall: the settings objects, with nothing allowed. The caller names
// the networks of the console before it is valid.
func NewDocument() *Document {
	// a random private /64 (RFC 4193) for the VPN
	ula := [16]byte{0xfd}
	_, _ = rand.Read(ula[1:6]) // never fails (crypto/rand)
	clients := Pool{netip.MustParsePrefix("10.242.2.0/24"), netip.PrefixFrom(netip.AddrFrom16(ula), 64)}
	return &Document{Objects: append([]Object{
		{ID: "console", Kind: "console", Name: "Console access", Data: &Console{Port: 4444}},
		{ID: "shell", Kind: "shell", Name: "Shell access", Data: &Shell{Port: 22}},
		{ID: "icmp", Kind: "icmp", Name: "ICMP", Data: &ICMP{AnswerPing: true}},
		{ID: "advanced", Kind: "advanced", Name: "Advanced", Data: &Advanced{AntiSpoofing: true, BlockInvalid: true}},
		{ID: "system", Kind: "system", Name: "System", Data: &System{Hostname: "firewall", IPv6: true}},
		{ID: "vpn", Kind: "vpn", Name: "VPN server", Data: &VPN{Protocol: "udp", Port: 1194, Pool: clients}},
	}, later(clients)...)}
}

// later are the settings that the first versions did not have, turned off. The IPv6 network for WireGuard is the one
// after that of the OpenVPN clients, so that an old document gets the same each time it is read.
func later(clients Pool) []Object {
	devices := Pool{PoolIPv4: netip.MustParsePrefix("10.242.3.0/24")}
	if clients.PoolIPv6.IsValid() && clients.PoolIPv6.Addr().Is6() {
		b := clients.PoolIPv6.Addr().As16()
		if b[7]++; b[7] == 0 {
			b[6]++
		}
		devices.PoolIPv6 = netip.PrefixFrom(netip.AddrFrom16(b), 64)
	}
	watched := map[string]string{}
	for _, g := range IPSGroups {
		watched[g] = IPSWarn
	}
	return []Object{
		{ID: "wireguard", Kind: "wireguard", Name: "WireGuard", Data: &WireGuard{Port: 51820, Pool: devices}},
		{ID: "usage", Kind: "usage", Name: "Network usage", Data: &Usage{KeepDays: 30}},
		{ID: "ips", Kind: "ips", Name: "Intrusion prevention", Data: &IPS{Failure: IPSPass, KeepDays: 30, Groups: watched}},
		{ID: "notifications", Kind: "notifications", Name: "Notifications", Data: &Notifications{Port: 587, Security: MailSTARTTLS, Language: "en",
			Services: true, Links: true, Disk: true, Certificates: true, Restart: true, Undone: true, SignIns: true}},
		{ID: "remotelog", Kind: "remotelog", Name: "Remote log", Data: &RemoteLog{Port: 6514, Protocol: LogTLS}},
		{ID: "uplinks", Kind: "uplinks", Name: "Uplinks", Data: &Uplinks{Failed: 5, Return: 60}},
		{ID: "dns", Kind: "dns", Name: "DNS", Data: &DNS{}},
		{ID: "ntp", Kind: "ntp", Name: "NTP", Data: &NTP{}},
	}
}

// Automatic is a computed network definition, as the lists show it.
type Automatic struct {
	ID   ID     `json:"id"`
	Name string `json:"name"`
}

// Automatics lists the network definitions that exist without being stored.
func (d *Document) Automatics() []Automatic {
	out := []Automatic{{Any, "Any"}, {Internet, "Internet"}}
	for _, o := range d.Objects {
		n, ok := o.Data.(*Interface)
		if !ok {
			continue
		}
		out = append(out, Automatic{o.ID + suffixAddress, o.Name + " (Address)"}, Automatic{o.ID + suffixNetwork, o.Name + " (Network)"},
			Automatic{o.ID + suffixBroadcast, o.Name + " (Broadcast)"})
		for _, x := range n.Additional {
			out = append(out, Automatic{o.ID + suffixAddress + ":" + x.ID, o.Name + " [" + x.Name + "] (Address)"})
		}
	}
	return out
}
