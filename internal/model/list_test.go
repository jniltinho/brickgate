package model

import (
	"encoding/json"
	"strings"
	"testing"
)

func FuzzParseListed(f *testing.F) {
	for _, s := range []string{"192.0.2.1", "192.0.2.1/24", "2001:db8::1", "::ffff:192.0.2.1", "fe80::1%eth0", "1.2.3.4/33", "x", ""} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if p, ok := ParseListed(s); ok && (!p.IsValid() || p != p.Masked() || p.Addr().Zone() != "" || p.Addr().Is4In6() || strings.ContainsAny(p.String(), " ;{}\n")) {
			t.Errorf("%q: %v", s, p)
		}
	})
}

func TestAddressList(t *testing.T) {
	list := func(data string, more ...string) string {
		d := NewDocument()
		d.Index()["console"].Data.(*Console).Networks = []ID{"admins"}
		add := append([]string{`{"id":"admins","kind":"network","name":"A","data":{"ipv4":"192.0.2.0/24"}}`, `{"id":"l1","kind":"address_list","name":"L","data":` + data + `}`}, more...)
		for _, s := range add {
			var o Object
			if err := json.Unmarshal([]byte(s), &o); err != nil {
				return err.Error()
			}
			d.Objects = append(d.Objects, o)
		}
		if err := d.Validate(); err != nil {
			return err.Error()
		}
		return ""
	}
	fetched := `{"url":"https://example.com/list","hours":24}`
	for _, c := range []struct {
		data string
		more []string
		want string // "" is valid
	}{
		{fetched, nil, ""},
		{`{"networks":["198.51.100.1","2001:db8::/32"]}`, nil, ""},
		{`{"networks":["198.51.100.300"]}`, nil, "line 1 is not an address"},
		{`{}`, nil, "at least one"},
		{`{"url":"http://example.com/list","hours":24}`, nil, "https://"},
		{`{"country":"br","hours":24}`, nil, ""},
		{`{"country":"../x","hours":24}`, nil, "not a country"},
		{`{"country":"br","url":"https://example.com/list","hours":24}`, nil, "not both"},
		{`{"url":"https://example.com/list"}`, nil, "1 to 168"},
		{`{"url":"https://example.com/list","hours":24,"networks":["198.51.100.1"]}`, nil, "not both"},
		{fetched, []string{`{"id":"r1","kind":"rule","name":"R","data":{"sources":["l1"],"services":["svc:any"],"destinations":["net:any"],"action":"drop","enabled":true}}`}, ""},
		{fetched, []string{`{"id":"g1","kind":"network_group","name":"G","data":{"members":["l1"]}}`, `{"id":"e1","kind":"ips_exception","name":"E","data":{"sources":["g1"],"services":["svc:any"],"destinations":["net:any"],"enabled":true}}`}, "is an address list"},
	} {
		if got := list(c.data, c.more...); (got == "") != (c.want == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s %v: %q instead of %q", c.data, c.more, got, c.want)
		}
	}
}
