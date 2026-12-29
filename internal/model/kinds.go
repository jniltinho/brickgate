package model

import (
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"hash/fnv"
	"net/netip"
	"slices"
	"strconv"
	"strings"
)

// Kind is the type of an object.
type Kind string

// class groups the kinds a field may refer to; names are unique inside one.
type class string

const (
	classNetwork   class = "network"
	classService   class = "service"
	classInterface class = "interface"
	classSettings  class = "settings"
	classTime      class = "time"
	classDHCP      class = "dhcp"
	classAccount   class = "account" // not in the document
	classOther     class = "other"
)

var kinds = map[Kind]struct {
	class class
	label string
	make  func() any
}{
	"host":             {classNetwork, "Host", func() any { return &Host{} }},
	"network":          {classNetwork, "Network", func() any { return &Network{} }},
	"range":            {classNetwork, "Range", func() any { return &Range{} }},
	"dns_host":         {classNetwork, "DNS host", func() any { return &DNSHost{} }},
	"dns_group":        {classNetwork, "DNS group", func() any { return &DNSGroup{} }},
	"address_list":     {classNetwork, "Address list", func() any { return &AddressList{} }},
	"network_group":    {classNetwork, "Network group", func() any { return &NetworkGroup{} }},
	"service":          {classService, "Service", func() any { return &Service{} }},
	"service_group":    {classService, "Service group", func() any { return &ServiceGroup{} }},
	"time_period":      {classTime, "Time period", func() any { return &TimePeriod{} }},
	"interface":        {classInterface, "Interface", func() any { return &Interface{} }},
	"route":            {classOther, "Route", func() any { return &Route{} }},
	"rule":             {classOther, "Rule", func() any { return &Rule{} }},
	"nat":              {classOther, "NAT rule", func() any { return &NAT{} }},
	"masquerading":     {classOther, "Masquerading rule", func() any { return &Masquerading{} }},
	"vpn_profile":      {classOther, "VPN profile", func() any { return &VPNProfile{} }},
	"vpn_site":         {classOther, "Site-to-site connection", func() any { return &Site{} }},
	"ipsec_connection": {classOther, "IPsec connection", func() any { return &IPsec{} }},
	"wireguard_site":   {classOther, "WireGuard connection", func() any { return &WireGuardSite{} }},
	"console":          {classSettings, "Console access", func() any { return &Console{} }},
	"shell":            {classSettings, "Shell access", func() any { return &Shell{} }},
	"icmp":             {classSettings, "ICMP", func() any { return &ICMP{} }},
	"advanced":         {classSettings, "Advanced", func() any { return &Advanced{} }},
	"system":           {classSettings, "System", func() any { return &System{} }},
	"vpn":              {classSettings, "VPN server", func() any { return &VPN{} }},
	"wireguard":        {classSettings, "WireGuard", func() any { return &WireGuard{} }},
	"dns_route":        {classOther, "Request route", func() any { return &DNSRoute{} }},
	"dhcp_server":      {classDHCP, "DHCP server", func() any { return &DHCPServer{} }},
	"dns":              {classSettings, "DNS", func() any { return &DNS{} }},
	"ntp":              {classSettings, "NTP", func() any { return &NTP{} }},
	"ips":              {classSettings, "Intrusion prevention", func() any { return &IPS{} }},
	"ips_exception":    {classOther, "Intrusion prevention exception", func() any { return &IPSException{} }},
	"usage":            {classSettings, "Network usage", func() any { return &Usage{} }},
	"uplinks":          {classSettings, "Uplinks", func() any { return &Uplinks{} }},
	"notifications":    {classSettings, "Notifications", func() any { return &Notifications{} }},
	"remotelog":        {classSettings, "Remote log", func() any { return &RemoteLog{} }},
}

// Definitions. Interface binds one to an interface: it matches only packets that enter or leave through it.
type (
	// Host is one address, or one of each family.
	Host struct {
		IPv4      netip.Addr `json:"ipv4"`
		IPv6      netip.Addr `json:"ipv6"`
		Interface ID         `json:"interface,omitempty" ref:"interface"`
		// DHCP is the server that gives IPv4 to these MAC addresses
		DHCP ID       `json:"dhcp,omitempty" ref:"dhcp"`
		MACs []string `json:"macs,omitempty"`
		// Names are answered by the resolver, and with Reverse the first one is the name of the addresses
		Names   []string `json:"names,omitempty"`
		Reverse bool     `json:"reverse,omitempty"`
	}
	// Network is one prefix, or one of each family.
	Network struct {
		IPv4      netip.Prefix `json:"ipv4"`
		IPv6      netip.Prefix `json:"ipv6"`
		Interface ID           `json:"interface,omitempty" ref:"interface"`
	}
	// Range includes both ends.
	Range struct {
		IPv4From  netip.Addr `json:"ipv4_from"`
		IPv4To    netip.Addr `json:"ipv4_to"`
		IPv6From  netip.Addr `json:"ipv6_from"`
		IPv6To    netip.Addr `json:"ipv6_to"`
		Interface ID         `json:"interface,omitempty" ref:"interface"`
	}
	// DNSHost uses one address of each family of the name.
	DNSHost struct {
		Hostname  string `json:"hostname"`
		Interface ID     `json:"interface,omitempty" ref:"interface"`
	}
	// DNSGroup uses every address of the name.
	DNSGroup struct {
		Hostname  string `json:"hostname"`
		Interface ID     `json:"interface,omitempty" ref:"interface"`
	}
	// NetworkGroup may hold other groups.
	NetworkGroup struct {
		Members []ID `json:"members" ref:"network"`
	}
	// Service is a protocol with its ports or numbers.
	Service struct {
		Protocol    string `json:"protocol"` // tcp, udp, tcp_udp, icmp, icmpv6, ip
		Destination Ports  `json:"destination"`
		Source      Ports  `json:"source"`
		Type        *uint8 `json:"type,omitempty"`   // icmp, icmpv6: every type when absent
		Code        *uint8 `json:"code,omitempty"`   // icmp, icmpv6
		Number      uint8  `json:"number,omitempty"` // ip
	}
	// ServiceGroup may hold other groups.
	ServiceGroup struct {
		Members []ID `json:"members" ref:"service"`
	}
)

// Ports is a port ("443"), a range ("8000:8010") or, empty, every port.
type Ports struct{ From, To uint16 }

// MarshalText implements encoding.TextMarshaler.
func (p Ports) MarshalText() ([]byte, error) {
	switch {
	case p == Ports{}:
		return nil, nil
	case p.From == p.To:
		return fmt.Append(nil, p.From), nil
	}
	return fmt.Appendf(nil, "%d:%d", p.From, p.To), nil
}

// UnmarshalText implements encoding.TextUnmarshaler. The order of the ends is left to the validation.
func (p *Ports) UnmarshalText(b []byte) error {
	*p = Ports{}
	if len(b) == 0 {
		return nil
	}
	from, to, ranged := strings.Cut(string(b), ":")
	if !ranged {
		to = from
	}
	f, err1 := strconv.ParseUint(from, 10, 16)
	t, err2 := strconv.ParseUint(to, 10, 16)
	if err1 != nil || err2 != nil || f == 0 || t == 0 {
		return fmt.Errorf("%q is not a port or a range of ports", b)
	}
	p.From, p.To = uint16(f), uint16(t)
	return nil
}

// Interface modes.
const (
	ModeOff    = ""
	ModeStatic = "static"
	ModeDHCP   = "dhcp"
	ModeAuto   = "auto" // IPv6 router advertisement
)

type (
	// Interface is a card, or a VLAN on one.
	Interface struct {
		Device     string         `json:"device"`
		VLAN       uint16         `json:"vlan,omitempty"`
		MTU        uint16         `json:"mtu,omitempty"`
		Enabled    bool           `json:"enabled"`
		IPv4       Addressing     `json:"ipv4"`
		IPv6       Addressing     `json:"ipv6"`
		Additional []ExtraAddress `json:"additional,omitempty"`
		// Advertise announces the IPv6 network to its hosts, with these name servers.
		Advertise    bool         `json:"advertise,omitempty"`
		AdvertiseDNS []netip.Addr `json:"advertise_dns,omitempty"`
	}
	// Addressing is how an interface gets its address of one family.
	Addressing struct {
		Mode    string       `json:"mode,omitempty"`
		Address netip.Prefix `json:"address"` // static: the address with its network's length
		Gateway netip.Addr   `json:"gateway"` // static: the default gateway, when it is on this interface
		// DefaultRoute takes the default gateway the network offers (dhcp, auto).
		DefaultRoute bool `json:"default_route,omitempty"`
	}
	// ExtraAddress has an automatic definition of its own.
	ExtraAddress struct {
		ID      ID           `json:"id"`
		Name    string       `json:"name"`
		Address netip.Prefix `json:"address"`
	}
	// Route is a static route.
	Route struct {
		Type      string `json:"type"` // gateway, interface, blackhole
		Network   ID     `json:"network" ref:"network"`
		Gateway   ID     `json:"gateway,omitempty" ref:"network"`
		Interface ID     `json:"interface,omitempty" ref:"interface"`
		Metric    uint32 `json:"metric,omitempty"`
		Enabled   bool   `json:"enabled"`
	}
	// Rule is a rule of the packet filter.
	Rule struct {
		Group        string `json:"group,omitempty"`
		Sources      []ID   `json:"sources" ref:"network"`
		Services     []ID   `json:"services" ref:"service"`
		Destinations []ID   `json:"destinations" ref:"network"`
		Action       string `json:"action"`                      // allow, drop, reject
		Period       ID     `json:"period,omitempty" ref:"time"` // always when empty
		Limit        uint16 `json:"limit,omitempty"`             // new TCP connections per minute of each source; 0: as many as come
		Log          bool   `json:"log,omitempty"`
		Enabled      bool   `json:"enabled"`
	}
	// NAT is a translation. NewSource, NewDestination and NewService replace what matched; MapTo is the other
	// network of a 1:1 translation.
	NAT struct {
		Group          string `json:"group,omitempty"`
		Type           string `json:"type"` // snat, dnat, full, map_source, map_destination, none
		Source         ID     `json:"source" ref:"network"`
		Service        ID     `json:"service" ref:"service"`
		Destination    ID     `json:"destination" ref:"network"`
		NewSource      ID     `json:"new_source,omitempty" ref:"network"`
		NewDestination ID     `json:"new_destination,omitempty" ref:"network"`
		NewService     ID     `json:"new_service,omitempty" ref:"service"`
		MapTo          ID     `json:"map_to,omitempty" ref:"network"`
		AutoRule       bool   `json:"auto_rule,omitempty"`
		Limit          uint16 `json:"limit,omitempty"` // of the automatic rule, as in Rule
		Log            bool   `json:"log,omitempty"`
		Enabled        bool   `json:"enabled"`
	}
	// Masquerading hides a network behind an address of the interface it leaves through.
	Masquerading struct {
		Network   ID   `json:"network" ref:"network"`
		Interface ID   `json:"interface" ref:"interface"`
		Address   ID   `json:"address,omitempty" ref:"network"` // an additional address; the primary when empty
		IPv4      bool `json:"ipv4"`
		IPv6      bool `json:"ipv6,omitempty"`
		Enabled   bool `json:"enabled"`
	}
	// VPNProfile gives accounts access to networks.
	VPNProfile struct {
		Accounts []ID `json:"accounts" ref:"account"`
		Networks []ID `json:"networks" ref:"network"`
		AutoRule bool `json:"auto_rule,omitempty"`
		Enabled  bool `json:"enabled"`
	}
)

// Ends of a tunnel to another firewall. The server gives the file that the client needs.
const (
	SiteServer = "server"
	SiteClient = "client"
)

// Site joins networks of this firewall to those of another one, by an OpenVPN tunnel.
type Site struct {
	Role     string `json:"role"`
	Slot     uint8  `json:"slot"` // number of its device, given by the server
	Local    []ID   `json:"local" ref:"network"`
	Remote   []ID   `json:"remote" ref:"network"`
	AutoRule bool   `json:"auto_rule,omitempty"`
	Enabled  bool   `json:"enabled"`
	// of the server end
	Protocol   string `json:"protocol,omitempty"`
	Port       uint16 `json:"port,omitempty"`
	PublicHost string `json:"public_host,omitempty"`
	Address    ID     `json:"address,omitempty" ref:"network"` // where the port opens; empty only in what is from before: every address
}

// Policies of IPsec. The last has its parameters in the connection.
const (
	PolicyStrong     = "strong"
	PolicyCompatible = "compatible"
	PolicyLegacy     = "legacy"
	PolicyCustom     = "custom"
)

// IPsec joins networks of this firewall to those of another gateway, which can be of any maker.
type IPsec struct {
	Slot     uint8 `json:"slot"`
	Local    []ID  `json:"local" ref:"network"`
	Remote   []ID  `json:"remote" ref:"network"`
	AutoRule bool  `json:"auto_rule,omitempty"`
	Enabled  bool  `json:"enabled"`

	Gateway   ID     `json:"gateway,omitempty" ref:"network"` // one host; without it the other end has no fixed address
	Interface ID     `json:"interface" ref:"interface"`       // that leads to it
	Initiate  bool   `json:"initiate,omitempty"`              // this end starts the tunnel
	IKE       string `json:"ike"`                             // ikev2, ikev1
	LocalID   string `json:"local_id,omitempty"`              // the address when empty
	RemoteID  string `json:"remote_id,omitempty"`
	Policy    string `json:"policy"`
	Proposal

	Auth        string `json:"auth,omitempty"`        // certificate; a preshared key when empty
	Certificate string `json:"certificate,omitempty"` // of the other end, the only one that is accepted: it is not secret
}

// ByCertificate tells whether the ends prove who they are with certificates.
func (x *IPsec) ByCertificate() bool { return x.Auth == "certificate" }

// Peer is the certificate of the other end.
func (x *IPsec) Peer() (*x509.Certificate, error) {
	b, rest := pem.Decode([]byte(x.Certificate))
	if b == nil || b.Type != "CERTIFICATE" || strings.TrimSpace(string(rest)) != "" {
		return nil, errors.New("one certificate in PEM is needed")
	}
	return x509.ParseCertificate(b.Bytes)
}

// Authorities are those that may sign the certificate of the log server.
func (x *RemoteLog) Authorities() (*x509.CertPool, error) {
	b, rest := pem.Decode([]byte(x.CA))
	if b == nil || b.Type != "CERTIFICATE" || strings.TrimSpace(string(rest)) != "" {
		return nil, errors.New("one certificate in PEM is needed")
	}
	c, err := x509.ParseCertificate(b.Bytes)
	if err != nil {
		return nil, errors.New("this certificate cannot be read")
	}
	if !c.IsCA {
		return nil, errors.New("this is not the certificate of an authority")
	}
	pool := x509.NewCertPool()
	pool.AddCert(c)
	return pool, nil
}

// Proposal is what both ends must accept.
type Proposal struct {
	IKEEncryption string `json:"ike_encryption,omitempty"`
	IKEIntegrity  string `json:"ike_integrity,omitempty"`
	IKEGroup      string `json:"ike_group,omitempty"`
	IKELifetime   uint32 `json:"ike_lifetime,omitempty"` // seconds
	ESPEncryption string `json:"esp_encryption,omitempty"`
	ESPIntegrity  string `json:"esp_integrity,omitempty"`
	ESPGroup      string `json:"esp_group,omitempty"` // of perfect forward secrecy; empty is without
	ESPLifetime   uint32 `json:"esp_lifetime,omitempty"`
}

var policies = map[string]Proposal{
	PolicyStrong:     {"aes256gcm16", "sha384", "ecp384", 28800, "aes256gcm16", "", "ecp384", 3600},
	PolicyCompatible: {"aes256", "sha256", "modp2048", 28800, "aes256", "sha256", "modp2048", 3600},
	PolicyLegacy:     {"aes128", "sha1", "modp1024", 28800, "aes128", "sha1", "modp1024", 3600},
}

// Parameters are those of the policy, or its own.
func (x *IPsec) Parameters() Proposal {
	if p, ok := policies[x.Policy]; ok {
		return p
	}
	return x.Proposal
}

// WireGuardSite joins networks of this firewall to those of another one, by a WireGuard tunnel. It has no roles: the end
// with a gateway connects, and the one with an address to listen on waits. It can do both.
type WireGuardSite struct {
	Slot     uint8 `json:"slot"`
	Local    []ID  `json:"local" ref:"network"`
	Remote   []ID  `json:"remote" ref:"network"`
	AutoRule bool  `json:"auto_rule,omitempty"`
	Enabled  bool  `json:"enabled"`

	Key         string `json:"key,omitempty"`                   // the public one of the other end; until it is here the connection waits
	Gateway     ID     `json:"gateway,omitempty" ref:"network"` // one host; without it this end only waits
	GatewayPort uint16 `json:"gateway_port,omitempty"`
	Address     ID     `json:"address,omitempty" ref:"network"` // where the port opens; without it none does
	Port        uint16 `json:"port,omitempty"`
}

// WireGuardKey tells whether a text is a key of WireGuard, and nothing else: it goes into a file with lines.
func WireGuardKey(s string) bool {
	b, err := base64.StdEncoding.Strict().DecodeString(s)
	return err == nil && len(b) == 32 && !strings.ContainsAny(s, "\r\n")
}

// Combined tells whether a cipher protects the integrity too.
func Combined(cipher string) bool {
	return strings.Contains(cipher, "gcm") || strings.HasPrefix(cipher, "chacha")
}

// Tunnel is a connection to another firewall of any kind.
type Tunnel interface {
	Link() string // the name of its device
	Ends() (local, remote []ID)
	Automatic() bool
	On() bool
	slot() *uint8
}

// Link is the name of its device.
func (x *Site) Link() string               { return fmt.Sprintf("%so%d", DevicePrefix, x.Slot) }
func (x *Site) Ends() (local, remote []ID) { return x.Local, x.Remote }
func (x *Site) Automatic() bool            { return x.AutoRule }
func (x *Site) On() bool                   { return x.Enabled }
func (x *Site) slot() *uint8               { return &x.Slot }

// Link is the name of its device.
func (x *IPsec) Link() string               { return fmt.Sprintf("%ss%d", DevicePrefix, x.Slot) }
func (x *IPsec) Ends() (local, remote []ID) { return x.Local, x.Remote }
func (x *IPsec) Automatic() bool            { return x.AutoRule }
func (x *IPsec) On() bool                   { return x.Enabled }
func (x *IPsec) slot() *uint8               { return &x.Slot }

// Link is the name of its device.
func (x *WireGuardSite) Link() string               { return fmt.Sprintf("%sw%d", DevicePrefix, x.Slot) }
func (x *WireGuardSite) Ends() (local, remote []ID) { return x.Local, x.Remote }
func (x *WireGuardSite) Automatic() bool            { return x.AutoRule }
func (x *WireGuardSite) On() bool                   { return x.Enabled }
func (x *WireGuardSite) slot() *uint8               { return &x.Slot }

// Pool are the addresses that a server gives to its clients.
type Pool struct {
	PoolIPv4 netip.Prefix `json:"pool_ipv4"`
	PoolIPv6 netip.Prefix `json:"pool_ipv6"`
}

// Clients is the pool of a server.
func (p Pool) Clients() Pool { return p }

// Networks are those of both families.
func (p Pool) Networks() []netip.Prefix { return []netip.Prefix{p.PoolIPv4, p.PoolIPv6} }

// RemoteAccess is a server for the accounts, of any kind.
type RemoteAccess interface {
	Link() string // the name of its device
	On() bool
	Clients() Pool
	Entrance() (protocol string, port uint16, address ID) // where clients reach it; every address when empty
	MTU() int                                             // of its device, for the size of TCP segments; 0: the program takes care of it
}

// Link is the name of its device.
func (x *VPN) Link() string                   { return "tun-ga0" }
func (x *VPN) On() bool                       { return x.Enabled }
func (x *VPN) MTU() int                       { return 0 }
func (x *VPN) Entrance() (string, uint16, ID) { return x.Protocol, x.Port, x.Address }

// Link is the name of its device.
func (x *WireGuard) Link() string                   { return "wg-ga0" }
func (x *WireGuard) On() bool                       { return x.Enabled }
func (x *WireGuard) MTU() int                       { return 1420 }
func (x *WireGuard) Entrance() (string, uint16, ID) { return "udp", x.Port, x.Address }

// DevicePrefix begins the name of the devices that belong to BrickGate.
const DevicePrefix = "ga-"

// Link is the name of the device in the system: the card itself, or the one that is made for its VLAN.
func (n *Interface) Link() string {
	if n.VLAN == 0 {
		return n.Device
	}
	name := fmt.Sprintf("%s.%d", n.Device, n.VLAN)
	if len(name) > 15 { // the limit of the kernel
		h := fnv.New32a()
		h.Write([]byte(n.Device))
		name = fmt.Sprintf("v%08x.%d", h.Sum32(), n.VLAN)
	}
	return name
}

// Leads tells whether the default gateway of the family is on this interface.
func (n *Interface) Leads(v6 bool) bool {
	a := n.IPv4
	if v6 {
		a = n.IPv6
	}
	return n.Enabled && (a.Gateway.IsValid() || a.DefaultRoute)
}

// Settings: one object of each, always present.
type (
	// Console says who reaches the web console.
	Console struct {
		Networks []ID   `json:"networks" ref:"network"`
		Port     uint16 `json:"port"`
		// AllowAny acknowledges that the console is open to the world.
		AllowAny bool `json:"allow_any,omitempty"`
		// SecondFactor demands one from every account that signs in.
		SecondFactor bool `json:"second_factor,omitempty"`
		// Themes are those that a user may choose, by their names in the console, besides the first one; null: the usual ones.
		Themes []string `json:"themes"`
		// Before are the networks that reached it until it was opened to every address at the machine.
		Before []ID `json:"before,omitempty" ref:"network"`
	}
	// Uplinks are the interfaces that lead to the Internet, in the order they are wanted. Each may have a default gateway.
	Uplinks struct {
		// Enabled asks whether they work, and uses the first one that does; without it the order alone decides.
		Enabled    bool `json:"enabled"`
		Interfaces []ID `json:"interfaces" ref:"interface"`
		// Addresses are asked through each uplink, up to three of a family; without one its gateway is.
		Addresses []netip.Addr `json:"addresses,omitempty"`
		// Failed and Return are seconds: without any answer, and of answers before an uplink is used again.
		Failed int `json:"failed"`
		Return int `json:"return"`
		// Stay does not go back to a better uplink while the one in use works.
		Stay bool `json:"stay,omitempty"`
	}
	// Usage says which interfaces are watched for who uses the network and for what.
	Usage struct {
		Enabled    bool `json:"enabled,omitempty"`
		Interfaces []ID `json:"interfaces" ref:"interface"`
		KeepDays   int  `json:"keep_days"`
	}
	// Notifications says who is told by mail, and of what. The password of the account is not in the document, which
	// every role and every token reads.
	RemoteLog struct {
		Enabled  bool   `json:"enabled,omitempty"`
		Server   string `json:"server,omitempty"`
		Port     uint16 `json:"port"`
		Protocol string `json:"protocol"`     // tls, tcp, udp
		CA       string `json:"ca,omitempty"` // of tls: the only authority that counts, in PEM; those of Debian when empty
	}
	Notifications struct {
		Enabled  bool     `json:"enabled,omitempty"`
		Server   string   `json:"server,omitempty"`
		Port     uint16   `json:"port"`
		Security string   `json:"security"` // starttls, tls, none
		Username string   `json:"username,omitempty"`
		From     string   `json:"from,omitempty"`
		To       []string `json:"to,omitempty"`
		Language string   `json:"language"` // en, pt-BR, es

		Services     bool `json:"services"`
		Links        bool `json:"links"`
		Disk         bool `json:"disk"`
		Certificates bool `json:"certificates"`
		Restart      bool `json:"restart"`
		Undone       bool `json:"undone"`
		SignIns      bool `json:"sign_ins"`
	}
	// Shell says who reaches SSH; nobody when Networks is empty.
	Shell struct {
		Networks []ID   `json:"networks" ref:"network"`
		Port     uint16 `json:"port"`
		AllowAny bool   `json:"allow_any,omitempty"`
		// Off stops the SSH server too.
		Off bool `json:"off,omitempty"`
		// Root says how root signs in: no, keys, yes. While it is empty the SSH server keeps the settings that it has,
		// and Port, Passwords and Keys are not written to it.
		Root      string `json:"root,omitempty"`
		Passwords bool   `json:"passwords,omitempty"`
		Keys      bool   `json:"keys,omitempty"`
		// Authorized keys count besides those that a user has in the own home.
		Authorized []AuthorizedKey `json:"authorized,omitempty"`
	}
	// AuthorizedKey lets who has its private part sign in as a user of the machine.
	AuthorizedKey struct {
		User string `json:"user"`
		Key  string `json:"key"` // a line of an authorized_keys file, without options
	}
	// ICMP settings; errors and neighbour discovery always work.
	ICMP struct {
		AnswerPing   bool `json:"answer_ping"`
		ForwardPing  bool `json:"forward_ping"`
		ForwardOther bool `json:"forward_other"`
	}
	// Advanced settings of the packet filter.
	Advanced struct {
		AntiSpoofing  bool `json:"anti_spoofing"`
		BlockInvalid  bool `json:"block_invalid"`
		LogBroadcasts bool `json:"log_broadcasts"`
		FTPHelper     bool `json:"ftp_helper"`
		TFTPHelper    bool `json:"tftp_helper"`
	}
	// System is the identity of the firewall itself.
	System struct {
		Hostname    string       `json:"hostname"`
		NameServers []netip.Addr `json:"name_servers"`
		IPv6        bool         `json:"ipv6"`
		// whose firewall it is
		Organization string `json:"organization,omitempty"`
		City         string `json:"city,omitempty"`
		Country      string `json:"country,omitempty"`
		Contact      string `json:"contact,omitempty"`
		// empty: those that the machine has
		TimeZone    string   `json:"time_zone,omitempty"` // Europe/Berlin
		TimeServers []string `json:"time_servers,omitempty"`
	}
	// VPN is the remote access server.
	VPN struct {
		Enabled    bool   `json:"enabled"`
		Address    ID     `json:"address,omitempty" ref:"network"` // as that of a Site
		Protocol   string `json:"protocol"`                        // udp, tcp
		Port       uint16 `json:"port"`
		PublicHost string `json:"public_host"`
		Pool
		DNS    []netip.Addr `json:"dns,omitempty"`
		Domain string       `json:"domain,omitempty"`
	}
	// WireGuard is the remote access server for devices that are known by their key.
	WireGuard struct {
		Enabled    bool   `json:"enabled"`
		Address    ID     `json:"address,omitempty" ref:"network"` // as that of a Site
		Port       uint16 `json:"port"`
		PublicHost string `json:"public_host"`
		Pool
		DNS []netip.Addr `json:"dns,omitempty"`
	}
)

// Open lets every address reach the console, and keeps who did before.
func (c *Console) Open() {
	if !c.Opened() {
		c.Before = c.Networks
	}
	c.Networks, c.AllowAny = []ID{Any}, true
}

// Opened tells whether every address reaches the console for now, and Restrict has where to return.
func (c *Console) Opened() bool { return len(c.Before) > 0 && slices.Contains(c.Networks, Any) }

// Restrict returns to who reached the console before it was opened.
func (c *Console) Restrict() {
	if c.Opened() {
		c.Networks, c.AllowAny = c.Before, slices.Contains(c.Before, Any)
	}
	c.Before = nil
}
