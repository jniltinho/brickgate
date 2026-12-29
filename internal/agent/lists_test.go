package agent

import (
	"encoding/json"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"brickgate/internal/model"
)

func withList(d *model.Document, url string) *model.Document {
	d = d.Clone()
	d.Objects = append(d.Objects,
		model.Object{ID: "bad", Kind: "address_list", Name: "Bad", Data: &model.AddressList{URL: url, Hours: 1}},
		model.Object{ID: "block", Kind: "rule", Name: "Block", Data: &model.Rule{Sources: []model.ID{"bad"}, Services: []model.ID{"svc:any"}, Destinations: []model.ID{model.Any}, Action: "drop", Enabled: true}})
	return d
}

func prefixes(list ...string) (out []netip.Prefix) {
	for _, s := range list {
		p, _ := model.ParseListed(s)
		out = append(out, p)
	}
	return out
}

func TestLists(t *testing.T) {
	const url = "https://example.com/list"
	m, dir := &machine{addresses: map[string][]netip.Prefix{}}, t.TempDir()
	a := start(t, m, dir)
	if _, err := a.SetList(url, prefixes("198.51.100.1")); !errors.Is(err, ErrNoList) {
		t.Fatal("before a configuration:", err)
	}
	d := withList(document(t, "192.0.2.0/24"), url)
	if _, err := a.Apply(1, d); err != nil {
		t.Fatal(err)
	}
	set := func(want string, list ...string) List {
		t.Helper()
		x, err := a.SetList(url, prefixes(list...))
		if got := ""; err != nil {
			if got = err.Error(); want == "" || !strings.Contains(got, want) {
				t.Fatal(err)
			}
		} else if want != "" {
			t.Fatal("accepted")
		}
		return x
	}
	if x := set("", "198.51.100.1", "198.51.100.1", "10.0.0.0/8", "2001:db8::1"); x.Count != 3 || x.Added != 3 || x.Refused != 1 {
		t.Errorf("%+v", x)
	}
	if !strings.HasPrefix(m.loaded, "add table") || !strings.Contains(m.loaded, "{ 198.51.100.1 }") {
		t.Error("rules and list are loaded together:", m.loaded)
	}
	m.loaded = ""
	if x := set("", "10.0.0.0/8", "2001:db8::1", "198.51.100.1"); x.Added+x.Removed != 0 || m.loaded != "" {
		t.Errorf("nothing changed: %+v %s", x, m.loaded)
	}
	m.fail = "load"
	set("broken", "198.51.100.2")
	if x := a.Lists()[url]; x.Count != 3 {
		t.Errorf("the one of before stays: %+v", x)
	}
	if _, err := a.SetList(url, make([]netip.Prefix, 1)); err == nil {
		t.Error("a network that is none")
	}
	many := make([]netip.Prefix, model.MostListed+1)
	for i := range many {
		many[i] = netip.PrefixFrom(netip.AddrFrom4([4]byte{byte(20 + i>>16), byte(i >> 8), byte(i), 1}), 32)
	}
	if _, err := a.SetList(url, many); !errors.Is(err, ErrListed) {
		t.Error(err)
	}

	// rules and lists are loaded in one transaction
	if _, err := a.Apply(2, withRule(d)); err != nil || !strings.HasPrefix(m.loaded, "add table") || !strings.Contains(m.loaded, " { 198.51.100.1 }\n") {
		t.Errorf("%v\n%s", err, m.loaded)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "last-good.json")); strings.Contains(string(b), "198.51.100.1") {
		t.Error("the networks belong to a file of their own")
	}
	// an address that the firewall gets later leaves the list
	m.addresses["eth9"] = prefixes("198.51.100.1")
	if err := a.Refresh(); err != nil || strings.Contains(m.loaded, "198.51.100.1 }") || a.Lists()[url].Refused != 2 {
		t.Errorf("%v %+v", err, a.Lists())
	}
	delete(m.addresses, "eth9")

	// after a restart, without anybody to ask
	a.Close()
	m.loaded = ""
	a = start(t, m, dir)
	if !strings.Contains(m.loaded, " { 198.51.100.1 }\n") || a.Lists()[url].Count != 3 {
		t.Error(m.loaded)
	}
	// a list of another address does not get the networks of this one, which go away with the next fetch
	const other = "https://example.com/other"
	if _, err := a.Apply(3, withList(document(t, "192.0.2.0/24"), other)); err != nil || strings.Contains(m.loaded, "198.51.100.1") {
		t.Errorf("%v\n%s", err, m.loaded)
	}
	if a.Status().Waiting { // the lists of both stay until it is confirmed
		if _, err := a.Confirm(3); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.SetList(other, prefixes("198.51.100.3")); err != nil || len(a.Lists()) != 1 {
		t.Errorf("%v %+v", err, a.Lists())
	}
}

func TestStoredLists(t *testing.T) {
	good, _ := json.Marshal(map[string]stored{"u": {Networks: prefixes("198.51.100.1")}})
	large, _ := json.Marshal(map[string]stored{"u": {Networks: slices.Repeat(prefixes("198.51.100.1"), model.MostListed+1)}})
	for name, c := range map[string]struct {
		content []byte
		want    int
	}{
		"good": {good, 1}, "missing": {nil, 0}, "cut": {good[:len(good)/2], 0}, "too large": {large, 0}, "empty": {[]byte{}, 0},
		"bad": {[]byte(`{"u":{"Networks":["198.51.100.1/8"]}}`), 0}, "none": {[]byte(`{"u":{"Networks":[""]}}`), 0},
	} {
		dir := t.TempDir()
		if c.content != nil {
			_ = os.WriteFile(filepath.Join(dir, "lists.json"), c.content, 0o600)
		}
		if l := openLists(dir); len(l.known) != c.want {
			t.Errorf("%s: %d lists", name, len(l.known))
		}
	}
}
