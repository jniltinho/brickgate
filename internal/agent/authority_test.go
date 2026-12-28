package agent

import (
	"bytes"
	"crypto/x509"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestAuthority(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "vpn")
	a, err := openAuthority(dir)
	if err != nil {
		t.Fatal(err)
	}
	files, _ := os.ReadDir(dir)
	for _, f := range files {
		if i, _ := f.Info(); i.Mode().Perm() != 0o600 {
			t.Errorf("%s: %v", f.Name(), i.Mode())
		}
	}
	if len(files) != 5 {
		t.Errorf("%d files", len(files))
	}
	again, err := openAuthority(dir)
	if err != nil || !bytes.Equal(a.pem, again.pem) {
		t.Fatalf("a second start made another authority: %v", err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(a.cert)
	_, one, s1, _ := again.issue("ana", clientYears, x509.ExtKeyUsageClientAuth)
	_, _, s2, _ := again.issue("ana", clientYears, x509.ExtKeyUsageClientAuth)
	c, _ := x509.ParseCertificate(decode(one))
	if s1.Cmp(s2) == 0 || c.SerialNumber.Cmp(s1) != 0 || c.Subject.CommonName != "ana" || c.IsCA {
		t.Errorf("certificate: %v %v", c.SerialNumber, c.Subject)
	}
	for use, ok := range map[x509.ExtKeyUsage]bool{x509.ExtKeyUsageClientAuth: true, x509.ExtKeyUsageServerAuth: false} {
		if _, err := c.Verify(x509.VerifyOptions{Roots: roots, KeyUsages: []x509.ExtKeyUsage{use}}); (err == nil) != ok {
			t.Errorf("use %v: %v", use, err) // a client must not pass for the server
		}
	}
	// a complete backup takes it to a new machine, and never over another one
	state := t.TempDir()
	keys, err := ReadKeys(filepath.Dir(dir))
	if err != nil || WriteKeys(state, keys) != nil || WriteKeys(state, keys) == nil {
		t.Fatalf("%d keys, %v", len(keys), err)
	}
	if moved, err := openAuthority(filepath.Join(state, "vpn")); err != nil || c.CheckSignatureFrom(moved.cert) != nil || Fingerprint(moved.dir) != Fingerprint(dir) {
		t.Errorf("the authority did not move: %v", err)
	}

	// half an authority is a failure to report, never a reason to make a new one
	os.Remove(filepath.Join(dir, "ca.key"))
	if _, err := openAuthority(dir); err == nil {
		t.Error("an authority without its key was accepted")
	}
}

func TestOldAccounts(t *testing.T) {
	a := start(t, &machine{}, t.TempDir())
	if err := a.SetMembers(Members{Version: 5, List: []Member{{ID: "account:1", Username: "ana"}}}); err != nil {
		t.Fatal(err)
	}
	if err := a.SetMembers(Members{Version: 4}); !errors.Is(err, ErrOldAccounts) || len(a.vpn.members.List) != 1 {
		t.Errorf("an old list replaced a newer one: %v", err)
	}
}
