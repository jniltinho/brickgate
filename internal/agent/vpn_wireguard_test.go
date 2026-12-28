package agent

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"go-astaro/internal/model"
)

func testKey(n byte) string { return base64.StdEncoding.EncodeToString(append(make([]byte, 31), n)) }

func TestWireGuard(t *testing.T) {
	m, dir := &machine{}, t.TempDir()
	a, err := New(m, dir, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	last := func() string { return m.wireguard[len(m.wireguard)-1] }
	d := model.NewDocument()
	d.Objects = append(d.Objects, model.Object{ID: "p", Kind: "vpn_profile", Name: "P", Data: &model.VPNProfile{Accounts: []model.ID{"account:1", "account:2"}, Networks: []model.ID{model.Any}, Enabled: true}})
	d.Index()["console"].Data.(*model.Console).Networks = []model.ID{model.Any}
	d.Index()["console"].Data.(*model.Console).AllowAny = true
	x := d.Index()["wireguard"].Data.(*model.WireGuard)
	x.PublicHost = "vpn.example"
	apply := func(n uint64) {
		t.Helper()
		st, err := a.Apply(n, d.Clone())
		if err == nil && st.Waiting {
			_, err = a.Confirm(n)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	apply(1)
	if !slices.Equal(m.wireguard, []string{""}) {
		t.Fatalf("what a killed agent left is not taken away: %q", m.wireguard)
	}
	if st, err := a.wireguard.status(); err != nil || st.PublicKey != "" || st.Running {
		t.Errorf("off: %+v %v", st, err)
	}

	members := Members{Version: 1, List: []Member{{ID: "account:1", Enabled: true}, {ID: "account:2", Slot: 1, Enabled: true}, {ID: "account:3", Slot: 2, Enabled: true}},
		Devices: []Device{{"account:1", testKey(1), 0}, {"account:2", testKey(2), 1}, {"account:3", testKey(3), 2}, {"account:1", "x\nPostUp = y", 3}}}
	set := func(change func()) {
		t.Helper()
		members.List, members.Devices = slices.Clone(members.List), slices.Clone(members.Devices)
		change()
		members.Version++
		if err := a.SetMembers(members); err != nil {
			t.Fatal(err)
		}
	}
	set(func() {})
	x.Enabled = true
	apply(2)
	if s := last(); strings.Count(s, "[Peer]") != 2 || !strings.Contains(s, testKey(1)) || !strings.Contains(s, testKey(2)) || strings.Contains(s, "PostUp") {
		t.Fatalf("only devices with a real key, of accounts with a profile: %s", s)
	}
	st, err := a.wireguard.status()
	private, _ := os.ReadFile(filepath.Join(dir, "vpn", wireguardKey))
	if err != nil || !st.Running || st.PublicKey == "" || !strings.Contains(last(), string(private)) {
		t.Errorf("on: %+v %v", st, err)
	}
	if keys, err := ReadKeys(dir); err != nil || string(keys[wireguardKey]) != string(private) {
		t.Errorf("a complete backup without the key of the server: %v", err)
	}

	// nothing new, nothing done
	n := len(m.wireguard)
	set(func() {})
	if len(m.wireguard) != n || m.ended != nil {
		t.Errorf("done again: %q, ended %v", m.wireguard[n:], m.ended)
	}
	// who leaves: the device stays up for the others, and the connections end
	set(func() { members.List[0].Enabled = false })
	if s := m.wireguard[n:]; len(s) != 1 || strings.Contains(s[0], testKey(1)) || len(m.ended) != 2 {
		t.Errorf("an account that is off: %q, ended %v", s, m.ended)
	}
	m.ended = nil
	set(func() { members.Devices[1].Key = testKey(9) })
	if strings.Contains(last(), testKey(2)) || len(m.ended) != 2 {
		t.Errorf("a new key: %q, ended %v", last(), m.ended)
	}

	// a failure leaves nobody in, and is tried again
	m.fail = "wireguard"
	set(func() { members.Devices = members.Devices[:1] })
	if st, _ := a.wireguard.status(); st.Running || st.Problem == "" || last() != "" {
		t.Errorf("after a failure: %+v, %q", st, last())
	}
	a.wireguard.again()
	if st, _ := a.wireguard.status(); !st.Running || st.Problem != "" || strings.Contains(last(), "[Peer]") {
		t.Errorf("tried again: %+v, %q", st, last())
	}

	// a killed agent: the next one begins from nothing, with the same key
	n = len(m.wireguard)
	if a, err = New(m, dir, time.Minute); err != nil {
		t.Fatal(err)
	}
	if s := m.wireguard[n:]; len(s) != 2 || s[0] != "" || !strings.Contains(s[1], string(private)) {
		t.Errorf("after a kill: %q", s)
	}
	a.Close()
	if last() != "" {
		t.Error("the device stays when the agent stops")
	}
	if err := os.WriteFile(filepath.Join(dir, "vpn", wireguardKey), []byte("spoiled secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.wireguard.status(); err == nil || strings.Contains(err.Error(), "secret") {
		t.Errorf("a damaged key: %v", err)
	}
}

func TestReadPeers(t *testing.T) {
	peers, err := readPeers("PRIVATE\tPUBLIC\t51820\toff\nA\t(none)\t198.51.100.7:4000\t10.0.0.2/32,fd00::2/128\t1700000000\t10\t20\toff\nB\t(none)\t(none)\t10.0.0.3/32\t0\t0\t0\toff\n")
	if err != nil || len(peers) != 2 || peers["A"].Source != "198.51.100.7:4000" || peers["A"].Heard.Unix() != 1700000000 || peers["A"].Sent != 20 || !peers["B"].Heard.IsZero() || peers["B"].Source != "" {
		t.Errorf("%+v %v", peers, err)
	}
	if _, err := readPeers("PRIVATE\nA\tB\n"); err == nil || strings.Contains(err.Error(), "PRIVATE") {
		t.Errorf("another format: %v", err)
	}
}
