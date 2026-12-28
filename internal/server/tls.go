package server

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"brickgate/internal/config"
	"brickgate/internal/service"
)

// TLSConfig returns the certificate the console serves: the one of the settings, or a self-signed one that is made
// once and kept in the data directory, so a browser that trusted it keeps trusting it.
func TLSConfig(cfg config.Config) (*tls.Config, error) {
	certFile, keyFile := cfg.TLSCertFile, cfg.TLSKeyFile
	own := certFile == ""
	if own {
		certFile, keyFile = filepath.Join(cfg.DataDir, "console-cert.pem"), filepath.Join(cfg.DataDir, "console-key.pem")
	}
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	// damaged too: a machine that lost its power in the first minute may have empty files, and needs its console
	if own && (err != nil && !errors.Is(err, fs.ErrPermission) || err == nil && time.Now().After(cert.Leaf.NotAfter)) {
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			slog.Warn("the certificate of the console is damaged: a new one is made", "err", err)
		}
		if err := selfSigned(certFile, keyFile, cfg.TLSHosts); err != nil {
			return nil, fmt.Errorf("self-signed certificate: %w", err)
		}
		cert, err = tls.LoadX509KeyPair(certFile, keyFile)
	}
	if err != nil {
		return nil, fmt.Errorf("console certificate: %w", err)
	}
	// only a warning: refusing to start would leave the administrator without a console
	if time.Now().After(cert.Leaf.NotAfter) {
		slog.Warn("the console certificate has expired", "file", certFile, "expired", cert.Leaf.NotAfter)
	}
	return &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}, nil
}

// ServeCertificate makes each new connection use the certificate of that moment: an upload or a restore needs no restart.
func ServeCertificate(c *tls.Config, s *service.Service, fromSettings bool) {
	s.Machine.Certificate, s.Machine.CertificateFile = &c.Certificates[0], fromSettings
	c.Certificates = nil // else a browser that comes by address would always get the first one
	c.GetCertificate = func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
		cert, err := s.Certificate()
		if err != nil {
			slog.Error("the uploaded certificate cannot be used", "err", err)
		}
		return cert, nil
	}
}

func selfSigned(certFile, keyFile, hosts string) error {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 126))
	if err != nil {
		return err
	}
	tpl := x509.Certificate{
		SerialNumber: serial, Subject: pkix.Name{CommonName: "brickgate", Organization: []string{"BrickGate self-signed"}},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(5, 0, 0),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, BasicConstraintsValid: true,
		DNSNames: []string{"localhost"}, IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1), net.IPv6loopback},
	}
	if h, err := os.Hostname(); err == nil {
		tpl.DNSNames = append(tpl.DNSNames, h)
	}
	for h := range strings.SplitSeq(hosts, ",") {
		if h = strings.TrimSpace(h); h == "" {
			continue
		} else if ip := net.ParseIP(h); ip != nil {
			tpl.IPAddresses = append(tpl.IPAddresses, ip)
		} else {
			tpl.DNSNames = append(tpl.DNSNames, h)
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, &tpl, &tpl, &key.PublicKey, key)
	if err != nil {
		return err
	}
	kb, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(keyFile), 0o750); err != nil {
		return err
	}
	if err := onDisk(keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb}), 0o600); err != nil {
		return err
	}
	return onDisk(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644)
}

// onDisk writes a file that is on the disk when it returns.
func onDisk(name string, b []byte, mode fs.FileMode) error {
	f, err := os.OpenFile(name, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	return errors.Join(err, f.Sync(), f.Close())
}
