package service

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"time"

	"brickgate/internal/agent"
	"brickgate/internal/backup"
	"brickgate/internal/model"
	"brickgate/internal/store"
)

const (
	keepBackups = 14
	// NoCard is the answer for an interface that this machine has no card for: it is switched off.
	NoCard = "-"
)

// ErrCertificateFile refuses to replace a certificate that the process settings name.
var ErrCertificateFile = errors.New("the certificate is a file named in the settings of the server: change it there")

// Certificate is the one to serve: of the settings, else the uploaded one, else the self-signed one. With an error it is
// still one that works.
func (s *Service) Certificate() (*tls.Certificate, error) {
	own := s.Machine.Certificate
	if s.Machine.CertificateFile {
		return own, nil
	}
	c, err := s.Store.Certificate()
	if err != nil || c.Chain == "" {
		return own, err
	}
	pair, err := tls.X509KeyPair([]byte(c.Chain), []byte(c.Key))
	if err != nil {
		return own, err
	}
	return &pair, nil
}

// PutCertificate serves an uploaded certificate from the next connection on; an empty one returns to the own one.
func (s *Service) PutCertificate(c store.Certificate) error {
	if s.Machine.CertificateFile {
		return ErrCertificateFile
	}
	if err := checkCertificate(c); err != nil && c != (store.Certificate{}) {
		return err
	}
	return s.Store.PutCertificate(c)
}

func checkCertificate(c store.Certificate) error {
	pair, err := tls.X509KeyPair([]byte(c.Chain), []byte(c.Key))
	switch {
	case err != nil: // its text could have a part of the key
		return model.Issues{{Field: "chain", Message: "the certificate and the key are not valid PEM, or do not belong together"}}
	case time.Now().After(pair.Leaf.NotAfter):
		return model.Issues{{Field: "chain", Message: "the certificate has expired"}}
	}
	return nil
}

func (s *Service) authority() string {
	if s.Agent == nil {
		return ""
	}
	st, err := s.Agent.VPN(0)
	if err != nil {
		return "" // unknown: a restore then asks for new client files
	}
	return st.Authority
}

// BackupContent is the firewall of now, without the keys of the VPN.
func (s *Service) BackupContent(author, comment string) (*backup.Content, error) {
	d, r, err := s.Store.Current()
	if err != nil {
		return nil, err
	}
	if r.State == store.Pending {
		return nil, store.ErrPending
	}
	accounts, err := s.Store.Accounts()
	if err != nil {
		return nil, err
	}
	c := &backup.Content{Format: backup.Format, Version: s.Machine.Version, At: s.Now().UnixMilli(), Author: author, Comment: comment,
		Document: d, Accounts: store.Fulls(accounts), Authority: s.authority()}
	if c.Devices, err = s.Store.Devices(); err != nil {
		return nil, err
	}
	if c.Mail, err = s.Store.MailAccount(); err != nil {
		return nil, err
	}
	if c.IPS, err = s.Store.IPSAccount(); err != nil {
		return nil, err
	}
	c.WireGuard = s.wireGuardKey()
	if pair, _ := s.Certificate(); pair != nil {
		for _, der := range pair.Certificate {
			c.Certificate.Chain += string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
		}
		key, err := x509.MarshalPKCS8PrivateKey(pair.PrivateKey)
		if err != nil {
			return nil, err
		}
		c.Certificate.Key = string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key}))
	} else if c.Certificate, err = s.Store.Certificate(); err != nil {
		return nil, err
	}
	return c, nil
}

// CreateBackup stores a copy.
func (s *Service) CreateBackup(author, comment string, auto bool) (*store.Backup, error) {
	if len(comment) > 200 {
		return nil, model.Issues{{Field: "comment", Message: "longer than 200 bytes"}}
	}
	c, err := s.BackupContent(author, comment)
	if err != nil {
		return nil, err
	}
	b := &store.Backup{At: c.At, Author: author, Comment: comment, Version: c.Version, Auto: auto}
	if b.Content, err = backup.Pack(c); err != nil {
		return nil, err
	}
	return b, s.Store.AddBackup(b, keepBackups)
}

// daily makes the automatic copy when the last one is a day old.
func (s *Service) daily(now time.Time) error {
	last, err := s.Store.LastAuto()
	if err != nil || now.Sub(time.UnixMilli(last)) < 24*time.Hour {
		return err
	}
	_, r, err := s.Store.Current()
	if err != nil || r.State != store.Active { // not set up yet, or a change waits: the next measure tries again
		return err
	}
	_, err = s.CreateBackup("brickgate", "", true)
	return err
}

// BackupFile is a stored copy, encrypted.
func (s *Service) BackupFile(id uint, passphrase string) (time.Time, []byte, error) {
	b, err := s.Store.Backup(id)
	if err != nil {
		return time.Time{}, nil, err
	}
	file, err := backup.Seal(b.Content, passphrase)
	return time.UnixMilli(b.At), file, err
}

// OpenBackup reads a stored copy, or a file with its passphrase.
func (s *Service) OpenBackup(id uint, file []byte, passphrase string) (*backup.Content, error) {
	if id == 0 {
		return backup.Open(file, passphrase)
	}
	b, err := s.Store.Backup(id)
	if err != nil {
		return nil, err
	}
	return backup.Unpack(b.Content)
}

// Restoring is what a restore would do.
type Restoring struct {
	At       int64          `json:"at"`
	Author   string         `json:"author"`
	Comment  string         `json:"comment"`
	Version  string         `json:"version"`
	Changes  []store.Change `json:"changes"`
	Accounts []string       `json:"accounts"`  // who can sign in afterwards
	Missing  []string       `json:"missing"`   // cards of the backup that this machine does not have
	NewFiles bool           `json:"new_files"` // the client files delivered before do not work here
	SameCert bool           `json:"same_certificate"`

	document *model.Document
	accounts []store.Account
	devices  []store.Device
	cert     store.Certificate
	mail     store.MailAccount
	ips      store.IPSAccount
}

// PlanRestore checks a backup completely. cards names the card of this machine for each one that is missing.
func (s *Service) PlanRestore(c *backup.Content, cards map[string]string) (*Restoring, error) {
	p := &Restoring{At: c.At, Author: c.Author, Comment: c.Comment, Version: c.Version, Accounts: []string{}, Missing: []string{},
		document: c.Document.Clone(), accounts: store.Accounts(c.Accounts), devices: c.Devices, cert: c.Certificate, mail: c.Mail, ips: c.IPS}
	links, err := s.Links()
	if err != nil {
		return nil, err
	}
	for _, o := range p.document.Objects {
		x, ok := o.Data.(*model.Interface)
		if !ok || s.Agent == nil || slices.ContainsFunc(links, func(l agent.Link) bool { return l.Name == x.Device }) {
			continue
		}
		switch to := cards[x.Device]; to {
		case "":
			if x.Enabled && !slices.Contains(p.Missing, x.Device) {
				p.Missing = append(p.Missing, x.Device)
			}
		case NoCard:
			x.Enabled = false
		default:
			x.Device = to
		}
	}
	if err := p.document.Validate(); err != nil {
		return nil, err
	}

	same := c.Authority != "" && c.Authority == s.authority()
	addresses := map[model.ID][]netip.Addr{}
	pool := p.document.Index()["vpn"].Data.(*model.VPN).Pool
	for i := range p.accounts {
		a := &p.accounts[i]
		if a.VPNSerial != "" && !same {
			p.NewFiles, a.VPNSerial, a.VPNExpires = true, "", 0
		}
		if a.VPN {
			addresses[model.Account(a.ID)] = addressesOf(pool, *a)
		}
		if a.Enabled && a.Role == store.Admin {
			p.Accounts = append(p.Accounts, a.Username)
		}
	}
	if len(p.devices) > 0 && c.WireGuard != s.wireGuardKey() {
		p.NewFiles = true
	}
	if err := errors.Join(accountsFit(p.document, addresses), devicesFit(p.document, p.devices)); err != nil {
		return nil, err
	}
	if len(p.Accounts) == 0 {
		return nil, store.ErrLastAdmin
	}

	if now, _ := s.Certificate(); now != nil {
		p.SameCert = s.Machine.CertificateFile
		if pair, err := tls.X509KeyPair([]byte(p.cert.Chain), []byte(p.cert.Key)); err == nil {
			p.SameCert = p.SameCert || slices.Equal(pair.Certificate[0], now.Certificate[0])
		}
	}
	if err := checkCertificate(p.cert); err != nil { // one that ended meanwhile: the machine has its own
		p.cert = store.Certificate{}
	}
	if p.Changes, err = s.Store.Compare(p.document); err != nil {
		return nil, err
	}
	if p.Changes == nil {
		p.Changes = []store.Change{}
	}
	return p, nil
}

// RestoreBackup puts a plan in use: configuration, accounts and certificate, until somebody confirms it or it is undone.
func (s *Service) RestoreBackup(author, source string, p *Restoring) (store.Revision, error) {
	if len(p.Missing) > 0 {
		return store.Revision{}, model.Issues{{Field: "cards", Message: fmt.Sprintf("choose a card for %s", p.Missing[0])}}
	}
	r, err := s.apply(true, func() (store.Revision, error) {
		return s.Store.RestoreBackup(author, source, p.document, p.accounts, p.devices, p.cert, p.mail, p.ips)
	})
	s.tellAgent() // after an undo by time, Watch does it
	return r, err
}
