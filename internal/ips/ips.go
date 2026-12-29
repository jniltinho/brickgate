// Package ips reads the rules of Snort as text. Whoever sends them is not trusted: only what is known here passes, and
// what passes keeps its text, because writing it again could change its meaning.
package ips

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"brickgate/internal/model"
)

// MaxLine is the length of the longest rule that is read.
const MaxLine = 32 << 10

// Why a rule is left out.
var (
	ErrLine       = errors.New("not one line of plain text")
	ErrCompiled   = errors.New("compiled rule")
	ErrHeader     = errors.New("the beginning of the rule is not understood")
	ErrOption     = errors.New("an option that is not on the list")
	ErrValue      = errors.New("a value that is not understood")
	ErrIncomplete = errors.New("without a number or a message, or with two")
	ErrRepeated   = errors.New("the number of another rule")
)

// Rule is one that passed.
type Rule struct {
	SID      uint32
	Rev      uint32
	Message  string
	Class    string
	Group    string // of model.IPSGroups; empty: in none, and never in use
	Balanced bool   // of the policy that a group turns on
	Text     string

	silent bool       // only helps other rules
	sets   []string   // flowbits
	needs  [][]string // flowbits: one of each
}

// Forms of values.
var (
	bare      = regexp.MustCompile(`^$`)
	plain     = regexp.MustCompile(`^[A-Za-z0-9 _.,+!<>=&|^*-]+$`)
	either    = regexp.MustCompile(`^[A-Za-z0-9 _-]*$`)
	number    = regexp.MustCompile(`^[0-9]{1,10}$`)
	text      = `"(?:[^"\\]|\\.)*"`
	field     = regexp.MustCompile(`^[A-Za-z0-9 _,-]*$`)
	quoted    = regexp.MustCompile(`^` + text + `$`)
	search    = regexp.MustCompile(`^!? ?` + text + `(?:,[A-Za-z0-9 _,-]+)?$`)
	reference = regexp.MustCompile(`^[a-z0-9]+,[^"\\]+$`)
)

// options of the rules that may be used, each with the form of its value. They are those of the community rules and
// most of those of an account: what others need is added when it was seen with the engine.
var options = map[string]*regexp.Regexp{
	"msg": quoted, "gid": number, "sid": number, "rev": number, "classtype": either, "metadata": plain, "reference": reference, "service": plain,
	"content": search, "pcre": search, "dce_opnum": quoted, "http_param": search,
	"bufferlen": plain, "isdataat": plain, "dsize": plain, "byte_test": plain, "byte_jump": plain, "byte_extract": plain, "byte_math": plain,
	"base64_decode": plain, "base64_data": bare, "ber_data": plain, "ber_skip": plain,
	"pkt_data": bare, "raw_data": bare, "file_data": bare,
	"http_uri": either, "http_raw_uri": either, "http_header": field, "http_raw_header": field, "http_cookie": either, "http_raw_cookie": either,
	"http_client_body": bare, "http_raw_body": bare, "http_version": bare, "http_num_headers": plain, "http_header_test": plain, "http_method": bare, "http_stat_code": bare, "http_stat_msg": bare,
	"sip_header": bare, "sip_body": bare, "sip_method": plain, "sip_stat_code": plain, "ssl_state": plain, "ssl_version": plain,
	"dce_iface": plain, "dce_stub_data": bare,
	"flow": plain, "flowbits": plain, "stream_size": plain, "detection_filter": plain, "tag": plain,
	"flags": plain, "seq": plain, "ack": plain, "ttl": plain, "id": plain, "ip_proto": plain, "fragbits": plain,
	"itype": plain, "icode": plain, "icmp_id": plain, "icmp_seq": plain,
}

// The variables are those that the configuration of the engine has: with another one it would read no rule at all.
const (
	addresses = `!?(?:any|\$(?:HOME_NET|EXTERNAL_NET|(?:DNS|FTP|HTTP|SIP|SMTP|SQL|SSH|TELNET)_SERVERS)|[0-9A-Fa-f.:]+(?:/[0-9]{1,3})?)`
	ports     = `!?(?:any|\$(?:FILE_DATA|FTP|HTTP|MAIL|ORACLE|SIP|SSH)_PORTS|[0-9]{1,5}(?::[0-9]{0,5})?|:[0-9]{1,5})`
)

var (
	header = func() *regexp.Regexp {
		list := func(one string) string { return `(?:` + one + `|!?\[ ?` + one + `(?: ?, ?` + one + `)* ?\])` }
		side := list(addresses) + ` +` + list(ports)
		const service = `file|http|http2|smtp|ssl|dns|ftp|ftp-data|imap|pop3|sip|ssh|netbios-ssn|dcerpc|telnet|sunrpc`
		return regexp.MustCompile(`^(?:alert|block|drop) +(?:(?:tcp|udp|icmp|ip|` + service + `) +` + side + ` +(?:->|<>) +` + side + `|(?:` + service + `)) *\(`)
	}()
	option = regexp.MustCompile(`^ *([a-z0-9_]+) *(?:: *((?:[^";\\]|` + text + `)*))?;`)
	escape = regexp.MustCompile(`\\(.)`)
)

// Parse reads one rule.
func Parse(line string) (Rule, error) {
	r := Rule{Text: line}
	if len(line) > MaxLine || strings.ContainsFunc(line, func(c rune) bool { return c < ' ' || c > '~' }) {
		return r, ErrLine
	}
	head := header.FindString(line)
	body, closed := strings.CutSuffix(line[len(head):], ")")
	if head == "" || !closed {
		return r, ErrHeader
	}
	seen := map[string]bool{}
	for strings.TrimLeft(body, " ") != "" {
		m := option.FindStringSubmatch(body)
		if m == nil {
			return r, ErrValue
		}
		body = body[len(m[0]):]
		name, value := m[1], strings.TrimRight(m[2], " ")
		form := options[name]
		switch {
		case form == nil:
			return r, ErrOption
		case !form.MatchString(value) || strings.Contains(value, "/*") && name == "reference": // that begins a comment
			return r, ErrValue
		}
		n, err := uint64(0), error(nil)
		if form == number {
			if n, err = strconv.ParseUint(value, 10, 32); err != nil {
				return r, ErrValue
			}
		}
		switch name {
		case "gid", "sid", "rev", "msg", "classtype":
			if seen[name] {
				return r, ErrIncomplete
			}
			seen[name] = true
		}
		switch name {
		case "gid":
			if n != 1 {
				return r, ErrCompiled
			}
		case "sid":
			r.SID = uint32(n)
		case "rev":
			r.Rev = uint32(n)
		case "msg":
			r.Message = strings.TrimSpace(escape.ReplaceAllString(value[1:len(value)-1], "$1"))
		case "classtype":
			r.Class = value
		case "metadata":
			for item := range strings.SplitSeq(value, ",") {
				if f := strings.Fields(item); len(f) > 1 && f[0] == "policy" && f[1] == "balanced-ips" {
					r.Balanced = true
				}
			}
		case "flowbits":
			r.flowbits(value)
		}
	}
	if r.SID == 0 || r.Message == "" {
		return r, ErrIncomplete
	}
	if r.SID == TestSID {
		return r, ErrRepeated
	}
	r.Group = groupOf(r.Message)
	return r, nil
}

func (r *Rule) flowbits(value string) {
	what, bits, _ := strings.Cut(value, ",")
	names := strings.FieldsFunc(bits, func(c rune) bool { return c == '|' || c == '&' || c == ' ' })
	switch strings.TrimSpace(what) {
	case "noalert":
		r.silent = true
	case "set":
		r.sets = append(r.sets, names...)
	case "isset":
		if strings.Contains(bits, "|") {
			r.needs = append(r.needs, names)
			break
		}
		for _, n := range names {
			r.needs = append(r.needs, []string{n})
		}
	}
}

// groupOf goes by the beginning of the message, which is how snort.org sorts its rules.
func groupOf(message string) string {
	for _, g := range []struct{ begins, group string }{
		{"OS-", "os"}, {"SERVER-", "servers"}, {"BROWSER-", "clients"}, {"FILE-", "clients"},
		{"PROTOCOL-", "protocols"}, {"MALWARE-", "malware"}, {"EXPLOIT-KIT", "malware"},
	} {
		if strings.HasPrefix(message, g.begins) {
			return g.group
		}
	}
	return ""
}

// Read gives the rules of a file, and how many were left out for each reason. Empty lines and comments are neither.
func Read(file string) ([]Rule, map[error]int) {
	var out []Rule
	left, known := map[error]int{}, map[uint32]bool{}
	for line := range strings.Lines(file) {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		r, err := Parse(line)
		if err == nil && known[r.SID] {
			err = ErrRepeated
		}
		if err != nil {
			left[err]++
			continue
		}
		known[r.SID] = true
		out = append(out, r)
	}
	return out, left
}

// Used is a rule in use.
type Used struct {
	Rule
	Block bool
}

// Choose gives the rules that the settings turn on, and how many of those wait for another one that is off: they could
// never match, and are off too.
func Choose(rules []Rule, x *model.IPS) (on []Used, waiting int) {
	changed := map[uint32]string{}
	for _, c := range x.Changed {
		changed[c.SID] = c.Action
	}
	for _, r := range rules {
		action := x.Groups[r.Group]
		if action == "" || action == model.IPSOff {
			continue
		}
		if c, ok := changed[r.SID]; ok {
			action = c
		} else if !r.Balanced {
			continue
		}
		if action != model.IPSOff {
			on = append(on, Used{r, action == model.IPSBlock && !r.silent})
		}
	}
	for {
		set := map[string]bool{}
		for _, r := range on {
			for _, b := range r.sets {
				set[b] = true
			}
		}
		before := len(on)
		on = slices.DeleteFunc(on, func(r Used) bool {
			return slices.ContainsFunc(r.needs, func(any []string) bool {
				return !slices.ContainsFunc(any, func(b string) bool { return set[b] })
			})
		})
		if len(on) == before {
			return on, waiting
		}
		waiting += before - len(on)
	}
}
