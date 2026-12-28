package agent

import (
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go-astaro/internal/model"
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
