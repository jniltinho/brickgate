package agent

import (
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"brickgate/internal/model"
)

func siteDocument(t *testing.T, role string) *model.Document {
	t.Helper()
	d := document(t, "192.0.2.0/24")
	d.Objects = append(d.Objects,
		model.Object{ID: "here", Kind: "network", Name: "Here", Data: &model.Network{IPv4: netip.MustParsePrefix("10.1.0.0/24")}},
		model.Object{ID: "there", Kind: "network", Name: "There", Data: &model.Network{IPv4: netip.MustParsePrefix("10.2.0.0/24")}})
	x := &model.Site{Role: role, Local: []model.ID{"here"}, Remote: []model.ID{"there"}, Enabled: true}
	if role == model.SiteServer {
		x.Protocol, x.Port, x.PublicHost = "udp", 1195, "fw.example.com"
	}
	if err := d.Put(model.Object{ID: "s1", Kind: "vpn_site", Name: "Plant", Data: x}); err != nil {
		t.Fatal(err)
	}
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestSiteFile(t *testing.T) {
	dir := t.TempDir()
	server, client := start(t, &machine{}, dir), start(t, &machine{}, t.TempDir())
	if _, err := server.Apply(1, siteDocument(t, model.SiteServer)); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Apply(1, siteDocument(t, model.SiteClient)); err != nil {
		t.Fatal(err)
	}
	if st := client.sites.status(); len(st) != 1 || st[0].State != "missing" {
		t.Errorf("%+v", st)
	}
	file, err := server.sites.issue("s1")
	if err != nil {
		t.Fatal(err)
	}
	if err := client.sites.install("s1", file); err != nil {
		t.Fatal(err)
	}
	conf := client.sites.conf("s1", client.good.Document.Index()["s1"].Data.(*model.Site))
	for _, w := range []string{"remote fw.example.com 1195", "tls-client", "dev ga-o1"} {
		if !strings.Contains(conf, w) {
			t.Errorf("no %q in\n%s", w, conf)
		}
	}
	// each end is refused the work of the other
	if _, err := client.sites.issue("s1"); err != ErrNoSite {
		t.Error(err)
	}
	if err := server.sites.install("s1", file); err != ErrNoSite {
		t.Error(err)
	}
	// nothing else of the file reaches OpenVPN
	if err := client.sites.install("s1", "script-security 2\nup /bin/evil\n"+file); err != nil {
		t.Fatal(err)
	}
	if conf := client.sites.conf("s1", client.good.Document.Index()["s1"].Data.(*model.Site)); strings.Contains(conf, "evil") || strings.Contains(conf, "script") {
		t.Error(conf)
	}
	for what, bad := range map[string]string{
		"nothing":     "",
		"host":        strings.Replace(file, "fw.example.com", "x;y", 1),
		"port":        strings.Replace(file, " 1195", " 0", 1),
		"fingerprint": strings.Replace(file, "peer-fingerprint ", "peer-fingerprint 0", 1),
		"static key":  strings.Replace(file, "-----BEGIN OpenVPN Static key V1-----\n", "-----BEGIN OpenVPN Static key V1-----\nup x\n", 1),
		"certificate": strings.Replace(file, "<cert>\n-----BEGIN CERTIFICATE-----\n", "<cert>\n-----BEGIN CERTIFICATE-----\nAAAA", 1),
	} {
		if err := client.sites.install("s1", bad); err == nil {
			t.Errorf("accepted with a wrong %s", what)
		}
	}

	// nor does what a crafted backup put in the files that the agent wrote itself
	remote, fingerprint := filepath.Join(client.sites.of("s1"), "remote.json"), filepath.Join(client.sites.of("s1"), "peer")
	for path, bad := range map[string]string{remote: `{"host":"x\nup /bin/evil","port":1,"protocol":"udp"}`, fingerprint: "\nup /bin/evil"} {
		good, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if path == fingerprint {
			bad = string(good) + bad
		}
		if err := os.WriteFile(path, []byte(bad), 0o600); err != nil {
			t.Fatal(err)
		}
		if conf := client.sites.conf("s1", client.good.Document.Index()["s1"].Data.(*model.Site)); conf != "" {
			t.Errorf("%s: %s", path, conf)
		}
		if err := os.WriteFile(path, good, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// root only, in a complete backup, and gone with the connection
	if st, err := os.Stat(filepath.Join(dir, "sites", "s1", "self.key")); err != nil || st.Mode().Perm() != 0o600 {
		t.Error(st, err)
	}
	keys, err := ReadKeys(dir)
	if err != nil || keys["sites/s1/self.key"] == nil {
		t.Error("not in the backup", err)
	}
	keys["sites/../../evil/self.key"] = []byte("x")
	other := t.TempDir()
	if err := WriteKeys(other, keys); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(other, "sites", "s1", "self.key")); err != nil || string(b) != string(keys["sites/s1/self.key"]) {
		t.Error("not restored", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(other), "evil")); err == nil {
		t.Error("a backup wrote outside of its directory")
	}
	st, err := server.Apply(2, document(t, "192.0.2.0/24"))
	if err == nil && st.Waiting {
		_, err = server.Confirm(2)
	}
	if _, gone := os.Stat(filepath.Join(dir, "sites", "s1")); err != nil || gone == nil {
		t.Error("the keys of a deleted connection stay", err)
	}
}

func TestSiteKey(t *testing.T) {
	dir := t.TempDir()
	a := start(t, &machine{}, dir)
	d := siteDocument(t, model.SiteClient)
	d.Objects = append(d.Objects, model.Object{ID: "wan", Kind: "interface", Name: "WAN", Data: &model.Interface{Device: "eth0", Enabled: true,
		IPv4: model.Addressing{Mode: model.ModeStatic, Address: netip.MustParsePrefix("203.0.113.1/24")}}},
		model.Object{ID: "far", Kind: "network", Name: "Far", Data: &model.Network{IPv4: netip.MustParsePrefix("10.3.0.0/24")}},
		model.Object{ID: "gw", Kind: "host", Name: "Gateway", Data: &model.Host{IPv4: netip.MustParseAddr("203.0.113.2")}})
	if err := d.Put(model.Object{ID: "i1", Kind: "ipsec_connection", Name: "Partner", Data: &model.IPsec{Local: []model.ID{"here"}, Remote: []model.ID{"far"},
		Gateway: "gw", Interface: "wan", IKE: "ikev2", Policy: model.PolicyStrong, Enabled: true}}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Apply(1, d); err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	const key = "0123456789-abcdefghij"
	for _, bad := range []string{"", key[:19], key + " x", key + "\n", strings.Repeat("x", 201)} {
		if err := a.ipsec.setKey("i1", bad); err == nil {
			t.Errorf("accepted: %q", bad)
		}
	}
	if err := a.ipsec.setKey("s1", key); err != ErrNoSite {
		t.Error(err)
	}
	if st := a.ipsec.status(); len(st) != 1 || st[0].State != "missing" {
		t.Errorf("%+v", st)
	}
	if err := a.ipsec.setKey("i1", key); err != nil {
		t.Fatal(err)
	}
	if st := a.ipsec.status(); st[0].State == "missing" || strings.Contains(fmt.Sprintf("%+v", st), key) {
		t.Errorf("%+v", st)
	}
	if st, err := os.Stat(filepath.Join(dir, "sites", "i1", "psk")); err != nil || st.Mode().Perm() != 0o600 {
		t.Error(st, err)
	}
	if keys, err := ReadKeys(dir); err != nil || string(keys["sites/i1/psk"]) != key {
		t.Error("not in the complete backup", err)
	}
	b, err := os.ReadFile(a.file())
	if err != nil || strings.Contains(string(b), key) {
		t.Error("the key is in the configuration", err)
	}
}
