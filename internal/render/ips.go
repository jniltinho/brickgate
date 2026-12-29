package render

import (
	"fmt"
	"slices"
	"strings"

	"brickgate/internal/ips"
	"brickgate/internal/model"
)

// IPSTable is the table that gives traffic to the engine. It is apart from Table, so that it goes away in one step.
const IPSTable = "brickgate_ips"

// NoInspection removes it.
const NoInspection = "add table inet " + IPSTable + "\ndelete table inet " + IPSTable + "\n"

// ProbeMark plus the number of a queue is the mark of a test packet for it.
const ProbeMark = 0x62670000

// IPSProbes is the table that takes the test packets of the agent to each queue, on this machine only. It is apart,
// because it is there before the engine is trusted with the traffic. A queue without an engine drops them.
var IPSProbes = func() string {
	const table = "table inet " + IPSTable + "_probes"
	var c chain
	for q := range 8 {
		c.add(`oifname "lo" meta mark 0x%08x queue to %d`, ProbeMark+q, q)
	}
	return NoProbes + table + " {\n\tchain probes {\n\t\ttype filter hook output priority 5; policy accept;\n" + c.String() + "\t}\n}\n"
}()

// NoProbes removes it.
const NoProbes = "add table inet " + IPSTable + "_probes\ndelete table inet " + IPSTable + "_probes\n"

// Queues are those that an engine which was seen to work reads: Count of them, from First. None: no engine works.
type Queues struct{ First, Count int }

func (q Queues) String() string {
	if q.Count == 1 {
		return fmt.Sprint(q.First)
	}
	return fmt.Sprintf("%d-%d", q.First, q.First+q.Count-1)
}

// protected are the addresses of the protected networks in each family.
func (r *renderer) protected(x *model.IPS) (v4, v6 []span) {
	for _, p := range r.places(x.Networks...) {
		if p.v6 {
			v6 = append(v6, p.spans...)
		} else {
			v4 = append(v4, p.spans...)
		}
	}
	return merge(v4), merge(v6)
}

// Inspection is the nftables file of the intrusion prevention. It sees only what the packet filter let pass, and an
// accepted packet goes on as if the table was not there.
func Inspection(d *model.Document, f Facts, q Queues) string {
	r := &renderer{facts: f, index: d.Index(), gateway: gateways(d), sets: map[string]string{}}
	x := r.index["ips"].Data.(*model.IPS)
	verdict := "drop"
	switch {
	case !x.Enabled || q.Count == 0 && x.Failure == model.IPSPass:
		return NoInspection
	case q.Count > 0 && x.Failure == model.IPSPass:
		verdict = "queue flags bypass to " + q.String()
	case q.Count > 0:
		verdict = "queue to " + q.String()
	}
	var inspect chain
	for _, o := range d.Objects {
		if e, ok := o.Data.(*model.IPSException); ok && e.Enabled {
			r.exception(e, &inspect)
		}
	}
	v4, v6 := r.protected(x)
	for _, p := range []place{{v6: false, spans: v4}, {v6: true, spans: v6}} {
		if len(p.spans) > 0 {
			inspect.add("%s %s", r.address("saddr", p), verdict)
			inspect.add("%s %s", r.address("daddr", p), verdict)
		}
	}
	return NoInspection + fmt.Sprintf("table inet %s {\n%s\tchain inspect {\n\t\ttype filter hook forward priority 5; policy accept;\n%s\t}\n}\n",
		IPSTable, r.head.String(), inspect.String())
}

// exception goes by who opened the connection, so one rule is for both directions: the source is that of the first
// packet, and the destination is who answers it, which is the real server also behind a port forwarding.
func (r *renderer) exception(x *model.IPSException, c *chain) {
	for _, from := range r.places(x.Sources...) {
		for _, to := range r.places(x.Destinations...) {
			if from.v6 != to.v6 {
				continue
			}
			for _, t := range r.opened(x.Services...) {
				if t.proto == "icmp" && from.v6 || t.proto == "icmpv6" && !from.v6 {
					continue
				}
				parts := []string{"meta nfproto " + map[bool]string{false: "ipv4", true: "ipv6"}[from.v6]}
				if a := r.address("saddr", from); a != "" {
					parts = append(parts, "ct original "+a)
				}
				if a := r.address("saddr", to); a != "" {
					parts = append(parts, "ct reply "+a)
				}
				if t.text != "" {
					parts = append(parts, t.text)
				}
				text := strings.Join(parts, " ")
				if from.dev == "" && to.dev == "" {
					c.add("%s accept", text)
					continue
				}
				through := func(in, out string) (s string) {
					if in != "" {
						s += fmt.Sprintf("iifname %q ", in)
					}
					if out != "" {
						s += fmt.Sprintf("oifname %q ", out)
					}
					return s
				}
				c.add("ct direction original %s%s accept", through(from.dev, to.dev), text)
				c.add("ct direction reply %s%s accept", through(to.dev, from.dev), text)
			}
		}
	}
}

// opened matches the service that a connection was opened to, in packets of both directions.
func (r *renderer) opened(ids ...model.ID) (out []traffic) {
	for _, id := range r.index.Flatten(ids...) {
		s := r.index[id].Data.(*model.Service)
		switch s.Protocol {
		case "any":
			return []traffic{{}}
		case "ip":
			out = append(out, traffic{text: fmt.Sprintf("meta l4proto %d", s.Number)})
		case "icmp", "icmpv6":
			t := traffic{s.Protocol, "meta l4proto " + map[string]string{"icmp": "icmp", "icmpv6": "ipv6-icmp"}[s.Protocol]}
			if s.Type != nil { // the connection has type and code in the place of a port
				first := int(*s.Type) << 8
				if s.Code != nil {
					t.text += fmt.Sprintf(" ct original proto-dst %d", first+int(*s.Code))
				} else {
					t.text += fmt.Sprintf(" ct original proto-dst %d-%d", first, first+255)
				}
			}
			out = append(out, t)
		default:
			t := traffic{text: "meta l4proto " + map[string]string{"tcp": "tcp", "udp": "udp", "tcp_udp": "{ tcp, udp }"}[s.Protocol]}
			if p := portList([]model.Ports{s.Source}); p != "" {
				t.text += " ct original proto-src " + p
			}
			if p := portList([]model.Ports{s.Destination}); p != "" {
				t.text += " ct reply proto-src " + p
			}
			out = append(out, t)
		}
	}
	return out
}

// Snort gives the configuration of the engine and the file of rules at a path, for the rules in use and the one of the
// test. Both are empty when
// it is off, or no protected network has an address now. No text of a rule is in the configuration, which is a program.
func Snort(d *model.Document, f Facts, used []ips.Used, path string) (config, rules string) {
	r := &renderer{facts: f, index: d.Index(), gateway: map[bool][]string{}}
	x := r.index["ips"].Data.(*model.IPS)
	v4, v6 := r.protected(x)
	var home []string
	for _, s := range slices.Concat(v4, v6) {
		for _, p := range prefixes(s) {
			home = append(home, p.String())
		}
	}
	if !x.Enabled || home == nil {
		return "", ""
	}
	var states, text strings.Builder
	fmt.Fprintf(&states, "block ( gid:1; sid:%d; enable:yes; )\n", ips.TestSID)
	fmt.Fprintf(&text, "alert udp 127.0.0.1 any -> 127.0.0.1 any ( msg:\"BrickGate test\"; content:\"%s\"; sid:%d; rev:1; )\n", ips.TestText, ips.TestSID)
	for _, u := range used {
		action := "alert"
		if u.Block {
			action = "block"
		}
		fmt.Fprintf(&states, "%s ( gid:1; sid:%d; enable:yes; )\n", action, u.SID)
		text.WriteString(u.Text + "\n")
	}
	return fmt.Sprintf(snort, strings.Join(home, " "), ips.Home, path, states.String()), text.String()
}

// jit.off: the compiler of Lua writes programs into memory, which the service forbids. normalizer.tcp.ips: without it a
// segment may be judged after the server got it. checksum_eval: the card checks later what this machine sends.
const snort = `jit.off()
HOME_NET = '%s'
EXTERNAL_NET = 'any'
include '%s/etc/snort_defaults.lua'
process = { }
stream = { }
stream_ip = { }
stream_icmp = { }
stream_tcp = { }
stream_udp = { }
normalizer = { ip4 = nil, tcp = { ips = true } }
network = { checksum_eval = 'none' }
dns = { }
imap = { }
pop = { }
rpc_decode = { }
sip = { }
ssh = { }
ssl = { }
telnet = { }
dce_smb = { }
dce_tcp = { }
dce_udp = { }
smtp = default_smtp
ftp_server = default_ftp_server
ftp_client = { }
ftp_data = { }
http_inspect = { }
http2_inspect = { }
js_norm = default_js_norm
file_id = { }
wizard = default_wizard
binder =
{
    { when = { proto = 'udp', ports = '53', role = 'server' }, use = { type = 'dns' } },
    { when = { proto = 'tcp', ports = '53', role = 'server' }, use = { type = 'dns' } },
    { when = { proto = 'tcp', ports = '111', role = 'server' }, use = { type = 'rpc_decode' } },
    { when = { proto = 'tcp', service = 'dcerpc' }, use = { type = 'dce_tcp' } },
    { when = { proto = 'udp', service = 'dcerpc' }, use = { type = 'dce_udp' } },
    { when = { service = 'http' }, use = { type = 'http_inspect' } },
    { when = { service = 'http2' }, use = { type = 'http2_inspect' } },
    { when = { service = 'dns' }, use = { type = 'dns' } },
    { when = { service = 'ssl' }, use = { type = 'ssl' } },
    { when = { service = 'smtp' }, use = { type = 'smtp' } },
    { when = { service = 'ssh' }, use = { type = 'ssh' } },
    { when = { service = 'sip' }, use = { type = 'sip' } },
    { when = { service = 'ftp' }, use = { type = 'ftp_server' } },
    { when = { service = 'ftp-data' }, use = { type = 'ftp_data' } },
    { when = { service = 'imap' }, use = { type = 'imap' } },
    { when = { service = 'pop3' }, use = { type = 'pop' } },
    { when = { service = 'telnet' }, use = { type = 'telnet' } },
    { when = { service = 'sunrpc' }, use = { type = 'rpc_decode' } },
    { when = { service = 'netbios-ssn' }, use = { type = 'dce_smb' } },
    { use = { type = 'wizard' } }
}
references = default_references
classifications = default_classifications
search_engine = { search_method = 'hyperscan' }
ips =
{
    mode = 'inline',
    default_rule_state = 'no',
    enable_builtin_rules = false,
    variables = default_variables,
    include = '%s',
    states = [[
%s]]
}
alert_json = { fields = 'seconds action gid sid rev msg class proto src_addr src_port dst_addr dst_port' }
`
