// Package utmimport turns the backup of an Astaro / Sophos UTM 9 into objects of go-astaro. What it does not know makes
// a rule arrive disabled: an imported rule is never wider than it was.
package utmimport

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"go-astaro/internal/storable"
)

// object is one of the backup, with the fields that the translation uses and nothing else.
type object struct {
	kind    string // class/type, as network/host
	hidden  bool
	data    map[string]any
	unknown []string // names of filled fields that nobody here knows
}

// Backup is the part of a backup that is looked at.
type Backup struct {
	version string
	taken   time.Time
	objects map[string]*object
	refs    []string // of the objects, in a fixed order
	others  map[string]int
	// references in their order
	rules, nat, masq, routes, interfaces []string
	policies                             int
}

// fields are those that are used, and after the bar those that mean nothing here. Any other one that is filled is unknown.
var fields = map[string]string{
	"network/any":                 "name comment address address6 interface | netmask netmask6 resolved resolved6",
	"network/host":                "name comment address address6 interface | duids hostnames macs resolved resolved6 reverse_dns",
	"network/network":             "name comment address address6 netmask netmask6 interface | resolved resolved6",
	"network/range":               "name comment from to from6 to6 interface | resolved resolved6",
	"network/dns_host":            "name comment hostname interface | address address6 resolved resolved6 timeout",
	"network/dns_group":           "name comment hostname interface | addresses addresses6 resolved resolved6 timeout",
	"network/group":               "name comment members | types",
	"network/interface_address":   "name comment |",
	"network/interface_network":   "name comment |",
	"network/interface_broadcast": "name comment |",
	"service/any":                 "name comment |",
	"service/tcp":                 "name comment src_low src_high dst_low dst_high | auto_pf_svc_dst auto_pf_svc_src",
	"service/udp":                 "name comment src_low src_high dst_low dst_high | auto_pf_svc_dst auto_pf_svc_src",
	"service/tcpudp":              "name comment src_low src_high dst_low dst_high | auto_pf_svc_dst auto_pf_svc_src",
	"service/icmp":                "name comment type code |",
	"service/icmpv6":              "name comment type code |",
	"service/ip":                  "name comment proto |",
	"service/group":               "name comment members | types",
	"time/recurring":              "name comment start_time end_time weekdays |",
	"time/single":                 "name comment start_date start_time end_date end_time |",
	"interface/ethernet":          ethernet,
	"interface/vlan":              ethernet,
	"itfhw/ethernet":              "name hardware mac description |",
	"itfparams/primary": "name type address netmask type6 address6 netmask6 default_gateway_status default_gateway_address default_gateway_status6 default_gateway_address6 " +
		"interface_address interface_network interface_broadcast | comment dns_server_1 dns_server_2 dns_server_3 dns_server_4 gateway_type gateway_type6 hostname resolved resolved6 dhcpv6_rapid_commit pd_netmask6",
	"itfparams/secondary":       "name comment status address netmask address6 netmask6 interface_address interface_network interface_broadcast | resolved resolved6 id ha_node type type6",
	"packetfilter/packetfilter": "name comment group status action sources services destinations time log auto auto_type |",
	"packetfilter/nat": "name comment group status mode source service destination source_nat_address source_nat_service destination_nat_address destination_nat_service auto_pfrule log | " +
		"auto_pf_in",
	"packetfilter/1to1nat": "name comment group status mode source service destination map_to auto_pfrule log | auto_pf_in",
	"packetfilter/masq":    "name comment status source source_nat_interface additional_address |",
	"route/static":         "name comment status type network target metric |",
}

const ethernet = "name comment status itfhw vlantag mtu primary_address additional_addresses | bandwidth inbandwidth outbandwidth link mtu_auto_discovery"

// Read looks at a backup without encryption. Everything that is not in fields is left behind here: users, passwords,
// keys and certificates never leave this function.
func Read(b []byte) (*Backup, error) {
	if strings.HasPrefix(string(b), "Salted__") {
		return nil, errors.New("this backup is encrypted: download it from the UTM without encryption")
	}
	v, err := storable.Read(b)
	if err != nil {
		return nil, err
	}
	return from(v)
}

func from(v any) (*Backup, error) {
	top, _ := v.(storable.Hash)
	objects, _ := top["objects"].(storable.Hash)
	main, _ := top["main"].(storable.Hash)
	snapshot, _ := top["snapshot"].(storable.Hash)
	if objects == nil || main == nil {
		return nil, errors.New("this file is not a backup of UTM 9")
	}
	out := &Backup{version: text(snapshot["version"]), objects: map[string]*object{}, others: map[string]int{}}
	if s, err := strconv.ParseInt(text(snapshot["timestamp"]), 10, 64); err == nil {
		out.taken = time.Unix(s, 0)
	}
	size := 0
	for ref, v := range objects {
		x, _ := v.(storable.Hash)
		kind := text(x["class"]) + "/" + text(x["type"])
		known, ok := fields[kind]
		o := &object{kind: kind, hidden: filled(x["hidden"]), data: map[string]any{}}
		if !ok {
			// what is not supported is still named where a rule uses it
			class, _, _ := strings.Cut(kind, "/")
			if class != "network" && class != "service" && class != "time" && class != "interface" && class != "packetfilter" && class != "route" {
				if !o.hidden && class != "itfhw" && class != "itfparams" {
					out.others[class]++
				}
				continue
			}
			known = "name comment status group |"
		}
		data, _ := x["data"].(storable.Hash)
		size += len(data)
		for _, v := range data {
			if l, ok := v.(storable.List); ok {
				size += len(*l)
			}
		}
		if size > maxValues {
			return nil, errors.New("this backup is too large")
		}
		used, ignored, _ := strings.Cut(known, "|")
		names, silent := strings.Fields(used), strings.Fields(ignored)
		for name, v := range data {
			switch {
			case slices.Contains(names, name):
				o.data[name] = plain(v)
			case ok && !slices.Contains(silent, name) && filled(v):
				o.unknown = append(o.unknown, name)
			}
		}
		slices.Sort(o.unknown)
		out.objects[ref] = o
		out.refs = append(out.refs, ref)
	}
	slices.Sort(out.refs)
	order := func(path ...string) []string {
		var v any = main
		for _, name := range path {
			h, _ := v.(storable.Hash)
			v = h[name]
		}
		return list(plain(v))
	}
	out.rules, out.nat, out.masq = order("packetfilter", "rules"), order("nat", "rules"), order("masq", "rules")
	out.routes, out.interfaces = order("routes", "static"), order("interfaces", "interfaces")
	out.policies = len(order("routes", "policy"))
	return out, nil
}

// maxValues is what all objects may have together: in the file many can share one list, and here each has its own.
const maxValues = 1_000_000

// plain keeps texts, numbers and lists of texts. What else there is becomes something filled that nothing understands.
func plain(v any) any {
	switch x := v.(type) {
	case storable.List:
		out := []string{}
		for _, e := range *x {
			out = append(out, text(e))
		}
		return out
	case storable.Hash:
		return "?"
	}
	return text(v)
}

// text is a value as Perl would print it.
func text(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		if x {
			return "1"
		}
	}
	return ""
}

// filled is what Perl takes for true, and a list or a table with something in it.
func filled(v any) bool {
	switch x := v.(type) {
	case storable.List:
		return len(*x) > 0
	case storable.Hash:
		return len(x) > 0
	case []string:
		return len(x) > 0
	}
	s := text(v)
	return s != "" && s != "0"
}

func list(v any) []string {
	l, _ := v.([]string)
	return l
}

func (o *object) text(field string) string {
	s, _ := o.data[field].(string)
	return s
}
func (o *object) list(field string) []string { return list(o.data[field]) }
func (o *object) on(field string) bool       { return filled(o.data[field]) }

func (o *object) number(field string) (int, bool) {
	n, err := strconv.Atoi(o.text(field))
	return n, err == nil
}
