package agent

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

const (
	authorityYears = 20
	serverYears    = 10
	clientYears    = 3
)

// authority issues the certificates of the VPN. Its files are for root only, and the key never leaves the machine.
type authority struct {
	dir  string
	key  *ecdsa.PrivateKey
	cert *x509.Certificate
	pem  []byte
}

// openAuthority reads the authority of a directory and makes what is missing.
func openAuthority(dir string) (*authority, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	a := &authority{dir: dir}
	key, err1 := os.ReadFile(a.path("ca.key"))
	cert, err2 := os.ReadFile(a.path("ca.crt"))
	switch {
	case errors.Is(err1, os.ErrNotExist) && errors.Is(err2, os.ErrNotExist):
		var err error
		if key, cert, _, err = a.issue("brickgate VPN CA", authorityYears, 0); err != nil {
			return nil, err
		}
		if err := errors.Join(replace(a.path("ca.key"), key, 0o600), replace(a.path("ca.crt"), cert, 0o600)); err != nil {
			return nil, err
		}
	case err1 != nil || err2 != nil: // a new one would leave every client outside without a word
		return nil, fmt.Errorf("the certificate authority of the VPN is incomplete: %w", errors.Join(err1, err2))
	}
	k, c := decode(key), decode(cert)
	var err error
	if a.key, err = x509.ParseECPrivateKey(k); err != nil {
		return nil, fmt.Errorf("ca.key: %w", err)
	}
	if a.cert, err = x509.ParseCertificate(c); err != nil {
		return nil, fmt.Errorf("ca.crt: %w", err)
	}
	if !a.key.PublicKey.Equal(a.cert.PublicKey) {
		return nil, errors.New("the key of the certificate authority of the VPN belongs to another certificate")
	}
	a.pem = cert
	for _, f := range []struct {
		name string
		make func() error
	}{
		{"server.crt", func() error {
			key, cert, _, err := a.issue(serverName, serverYears, x509.ExtKeyUsageServerAuth)
			if err != nil {
				return err
			}
			return errors.Join(replace(a.path("server.key"), key, 0o600), replace(a.path("server.crt"), cert, 0o600))
		}},
		{"tls-crypt-v2.key", func() error {
			b := make([]byte, 128)
			rand.Read(b)
			return replace(a.path("tls-crypt-v2.key"), pem.EncodeToMemory(&pem.Block{Type: "OpenVPN tls-crypt-v2 server key", Bytes: b}), 0o600)
		}},
	} {
		if _, err := os.Stat(a.path(f.name)); errors.Is(err, os.ErrNotExist) {
			err = f.make()
			if err != nil {
				return nil, err
			}
		} else if err != nil {
			return nil, err
		}
	}
	return a, nil
}

// Fingerprint tells one authority from another; empty when the directory has none.
func Fingerprint(dir string) string {
	b, err := os.ReadFile(filepath.Join(dir, "ca.crt"))
	if err != nil {
		return ""
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// ReadKeys gives the files of the authority, for a complete backup: only root can.
func ReadKeys(state string) (map[string][]byte, error) {
	out := map[string][]byte{}
	for _, name := range keyFiles {
		b, err := os.ReadFile(filepath.Join(state, "vpn", name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out[name] = b
	}
	list, _ := filepath.Glob(filepath.Join(state, "sites", "*", "*"))
	for _, path := range list {
		name, _ := filepath.Rel(state, path)
		if siteFile.MatchString(name) {
			b, err := os.ReadFile(path)
			if err != nil {
				return nil, err
			}
			out[name] = b
		}
	}
	return out, nil
}

// siteFile is a file of a tunnel to another firewall, as a backup names it.
var siteFile = regexp.MustCompile(`^sites/[a-z0-9][a-z0-9_-]{0,63}/(self\.crt|self\.key|tls-crypt\.key|peer|remote\.json|psk|ipsec\.crt|ipsec\.key|wireguard\.key)$`)

// WriteKeys puts them on a machine that has no authority yet.
func WriteKeys(state string, files map[string][]byte) error {
	dir := filepath.Join(state, "vpn")
	if Fingerprint(dir) != "" {
		return errors.New("this machine already has a certificate authority of the VPN")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	for _, name := range keyFiles {
		if b, ok := files[name]; ok {
			if err := replace(filepath.Join(dir, name), b, 0o600); err != nil {
				return err
			}
		}
	}
	for name, b := range files {
		if !siteFile.MatchString(name) {
			continue
		}
		path := filepath.Join(state, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return err
		}
		if err := replace(path, b, 0o600); err != nil {
			return err
		}
	}
	return nil
}

var keyFiles = []string{"ca.key", "ca.crt", "server.key", "server.crt", "tls-crypt-v2.key", wireguardKey}

func (a *authority) path(name string) string { return filepath.Join(a.dir, name) }

func decode(text []byte) []byte {
	if b, _ := pem.Decode(text); b != nil {
		return b.Bytes
	}
	return nil
}

// issue makes a key and its certificate, signed by the authority, or by itself without a use: that is the authority.
func (a *authority) issue(name string, years int, use x509.ExtKeyUsage) (key, cert []byte, serial *big.Int, err error) {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, nil, err
	}
	if serial, err = rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127)); err != nil {
		return nil, nil, nil, err
	}
	serial.Add(serial, big.NewInt(1)) // zero is not a serial number
	now := time.Now()
	c := &x509.Certificate{
		SerialNumber: serial, Subject: pkix.Name{CommonName: name},
		NotBefore: now.Add(-time.Hour), NotAfter: now.AddDate(years, 0, 0),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{use}, BasicConstraintsValid: true,
	}
	parent, signer := a.cert, a.key
	if a.cert == nil {
		c.IsCA, c.MaxPathLenZero, c.KeyUsage, c.ExtKeyUsage = true, true, x509.KeyUsageCertSign|x509.KeyUsageCRLSign, nil
		parent, signer = c, k
	}
	der, err := x509.CreateCertificate(rand.Reader, c, parent, &k.PublicKey, signer)
	if err != nil {
		return nil, nil, nil, err
	}
	kder, err := x509.MarshalECPrivateKey(k)
	if err != nil {
		return nil, nil, nil, err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kder}), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), serial, nil
}
