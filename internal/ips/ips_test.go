package ips

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"brickgate/internal/model"
)

// rule is a line with these options; the texts are our own.
func rule(options string) string {
	return `alert tcp $EXTERNAL_NET any -> $HOME_NET [80,8000:] ( msg:"SERVER-WEBAPP test"; ` + options + ` sid:100; rev:2; )`
}

func TestParse(t *testing.T) {
	for _, good := range []string{
		rule(``),
		rule(`flow:to_server,established; http_uri; content:"/a;b\"c|0D 0A|",fast_pattern,nocase; pcre:!"/x\/y(z|w){2}/i";`),
		rule(`byte_test:4,!&,0x80,-4,relative,little; reference:url,example.com/a#b(c); metadata:policy balanced-ips drop,policy max-detect-ips drop;`),
		`alert http ( msg:"OS-OTHER x"; http_header:field user-agent; content:"x"; sid:1; )`,
		`drop udp [10.0.0.0/8,!$DNS_SERVERS] any <> any !53 ( msg:"x"; sid:1; gid:1; )`,
	} {
		if _, err := Parse(good); err != nil {
			t.Errorf("%v: %s", err, good)
		}
	}
	for want, lines := range map[error][]string{
		ErrLine:     {rule("dsize:1;\n"), rule(`content:"é";`), rule(`content:"` + strings.Repeat("x", MaxLine) + `";`)},
		ErrCompiled: {rule(`gid:3;`)},
		ErrHeader: {`include /etc/passwd`, `alert tcp any any -> any any`, `reject tcp any any -> any any ( msg:"x"; sid:1; )`, rule(``) + ` #`, rule(``) + ` alert`,
			`alert tcp $OTHER any -> any any ( msg:"x"; sid:1; )`, `alert tcp any any -> any any include:x ( msg:"x"; sid:1; )`, `alert tcp any`, ``},
		ErrOption: {rule(`replace:"x";`), rule(`include:rules;`), rule(`soid:1;`), rule(`logto:"/tmp/x";`), rule(`react;`)},
		ErrValue: {rule(`content:x;`), rule(`content:"x;`), rule(`content:"x" "y";`), rule(`dsize:1) alert tcp any any -> any any (;`), rule(`pkt_data:1;`),
			rule(`dsize:"1";`), rule(`reference:url,a/*b;`), rule(`rev:99999999999;`), rule(`flow`), rule(`# x;`), rule(`sid:99999999999;`)},
		ErrRepeated:   {`alert http ( msg:"x"; sid:1999999999; )`},
		ErrIncomplete: {rule(`sid:7;`), rule(`msg:"again";`), `alert http ( msg:"x"; )`, `alert http ( sid:1; )`, `alert http ( )`, `alert http ( msg:"x"; sid:0; )`},
	} {
		for _, line := range lines {
			if _, err := Parse(line); err != want {
				t.Errorf("%v, want %v: %.200s", err, want, line)
			}
		}
	}
	r, _ := Parse(rule(`flowbits:set,a&b; flowbits:isset,c|d; flowbits:noalert; classtype:web-application-attack; metadata:policy balanced-ips drop;`))
	if r.SID != 100 || r.Rev != 2 || r.Group != "servers" || !r.Balanced || !r.silent || len(r.sets) != 2 || len(r.needs) != 1 || r.Class != "web-application-attack" {
		t.Errorf("%+v", r)
	}
	if r, _ := Parse(`alert http ( msg:"a \"b\" \\ c"; sid:1; )`); r.Message != `a "b" \ c` {
		t.Error(r.Message)
	}
}

func TestChoose(t *testing.T) {
	line := func(sid, begin, options string) string {
		return `alert http ( msg:"` + begin + ` x"; ` + options + ` sid:` + sid + `; )`
	}
	const on = "metadata:policy balanced-ips drop;"
	rules, left := Read(strings.Join([]string{"# a comment", "",
		line("1", "SERVER-", on), line("2", "SERVER-", ""), line("3", "SERVER-", on), line("4", "OS-", on), line("5", "INDICATOR-", on),
		line("6", "MALWARE-", on+"flowbits:isset,a;flowbits:set,b;"), line("7", "MALWARE-", on+"flowbits:isset,b|z;"),
		line("8", "FILE-", on+"flowbits:set,c;flowbits:noalert;"), line("9", "FILE-", on+"flowbits:isset,c;"), line("9", "FILE-", on), "include x"}, "\n"))
	if len(rules) != 9 || left[ErrRepeated] != 1 || left[ErrHeader] != 1 {
		t.Fatal(len(rules), left)
	}
	x := &model.IPS{Groups: map[string]string{"servers": model.IPSBlock, "os": model.IPSOff, "malware": model.IPSWarn, "clients": model.IPSBlock},
		Changed: []model.IPSChange{{SID: 2, Action: model.IPSWarn}, {SID: 3, Action: model.IPSOff}, {SID: 4, Action: model.IPSBlock}, {SID: 5, Action: model.IPSBlock}}}
	used, waiting := Choose(rules, x)
	got := map[uint32]bool{}
	for _, u := range used {
		got[u.SID] = u.Block
	}
	// 7 waits for 6, which waits for what nobody sets
	want := map[uint32]bool{1: true, 2: false, 8: false, 9: true}
	if len(got) != len(want) || waiting != 2 {
		t.Errorf("%v, %d waiting", got, waiting)
	}
	for sid, block := range want {
		if b, ok := got[sid]; !ok || b != block {
			t.Errorf("rule %d: %v %v", sid, ok, b)
		}
	}
}

// The real file is not in the repository. BRICKGATE_RULES has its path; the numbers are of the one in design.md.
func TestCommunity(t *testing.T) {
	path := os.Getenv("BRICKGATE_RULES")
	if path == "" {
		t.Skip("BRICKGATE_RULES is empty")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	rules, left := Read(string(b))
	x := model.NewDocument().Index()["ips"].Data.(*model.IPS)
	used, waiting := Choose(rules, x)
	groups := map[string]int{}
	for _, u := range used {
		groups[u.Group]++
	}
	t.Log(len(rules), left, len(used), waiting, groups)
	if len(rules) != 4045 || len(used) != 479 || waiting != 0 || groups["servers"] != 118 || groups["clients"] != 92 || groups["os"] != 12 || groups["protocols"] != 2 || groups["malware"] != 255 {
		t.Error("not the numbers of design.md")
	}
}

var literal = regexp.MustCompile(`"(\\.|[^"\\])*"`)

// Whatever is accepted is one rule on one line, and says so again when it is read back.
func FuzzParse(f *testing.F) {
	f.Add(rule(`content:"a",nocase; reference:url,x;`))
	f.Add(rule(`metadata:policy balanced-ips drop; flowbits:isset,a|b;`))
	f.Add("alert http ( msg:\"x\"; sid:1; )\ninclude x")
	f.Fuzz(func(t *testing.T, line string) {
		r, err := Parse(line)
		if err != nil {
			return
		}
		if again, err := Read(line); r.Text != line || len(err) != 0 || len(again) != 1 || again[0].SID != r.SID {
			t.Fatalf("%q reads as %v", line, again)
		}
		bare := literal.ReplaceAllString(line, "")
		head, body, _ := strings.Cut(bare, "(")
		for _, bad := range []string{"\n", "\r", "\x00", `"`, `\`, "/*", "include", "$(", "`"} {
			if strings.Contains(bare, bad) && !(bad == "include" && strings.Contains(body, bad) && !strings.Contains(body, "include:") && !strings.Contains(head, bad)) {
				t.Fatalf("%q has %q outside of a text", line, bad)
			}
		}
		for o := range strings.SplitSeq(strings.TrimSuffix(body, ")"), ";") {
			name, _, _ := strings.Cut(o, ":")
			if name = strings.TrimSpace(name); name != "" && options[name] == nil {
				t.Fatalf("%q has the option %q", line, name)
			}
		}
	})
}
