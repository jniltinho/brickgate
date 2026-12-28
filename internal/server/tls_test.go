package server

import (
	"bytes"
	"crypto/tls"
	"os"
	"path/filepath"
	"testing"

	"brickgate/internal/config"
)

func TestTLSConfig(t *testing.T) {
	leaf := func(c *tls.Config) []byte { return c.Certificates[0].Certificate[0] }
	a := config.Config{DataDir: filepath.Join(t.TempDir(), "new"), TLSHosts: "fw.example.lan, 192.0.2.1,2001:db8::1"}
	first, err := TLSConfig(a)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"localhost", "127.0.0.1", "::1", "fw.example.lan", "192.0.2.1", "2001:db8::1"} {
		if err := first.Certificates[0].Leaf.VerifyHostname(name); err != nil {
			t.Error(err)
		}
	}
	certA, keyA := filepath.Join(a.DataDir, "console-cert.pem"), filepath.Join(a.DataDir, "console-key.pem")
	if st, err := os.Stat(keyA); err != nil || st.Mode().Perm() != 0o600 {
		t.Errorf("the key is for its owner only: %v %v", st.Mode(), err)
	}
	if again, err := TLSConfig(a); err != nil || !bytes.Equal(leaf(again), leaf(first)) {
		t.Errorf("a restart keeps the certificate: %v", err)
	}

	// the files of the settings win over the self-signed one
	b := config.Config{DataDir: t.TempDir()}
	other, err := TLSConfig(b)
	if err != nil {
		t.Fatal(err)
	}
	b.TLSCertFile, b.TLSKeyFile = certA, keyA
	if got, err := TLSConfig(b); err != nil || !bytes.Equal(leaf(got), leaf(first)) || bytes.Equal(leaf(got), leaf(other)) {
		t.Errorf("own certificate: %v", err)
	}
	b.TLSKeyFile = filepath.Join(b.DataDir, "console-key.pem")
	if _, err := TLSConfig(b); err == nil {
		t.Error("a key of another certificate must be refused")
	}
	b.TLSCertFile = filepath.Join(b.DataDir, "absent.pem")
	if _, err := TLSConfig(b); err == nil {
		t.Error("a missing file of the settings must not fall back to a self-signed certificate")
	}

	// the power went before the first files were on the disk
	for _, name := range []string{certA, keyA} {
		if err := os.Truncate(name, 0); err != nil {
			t.Fatal(err)
		}
		if got, err := TLSConfig(a); err != nil || bytes.Equal(leaf(got), leaf(first)) {
			t.Errorf("%s is empty: %v", name, err)
		}
	}
}
