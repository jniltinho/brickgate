// Package backup writes and reads the copies of a firewall.
package backup

import (
	"bytes"
	"compress/gzip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"golang.org/x/crypto/argon2"

	"brickgate/internal/model"
	"brickgate/internal/store"
)

const (
	// Format grows when an older version could not read what this one writes.
	Format = 1
	// MinPassphrase is the shortest passphrase of a file.
	MinPassphrase = 12
	// MaxSize is the largest file that is read.
	MaxSize = 32 << 20

	magic            = "brickgate backup "
	saltLen, headLen = 16, len(magic) + 4 // three digits and a line end
)

var (
	// ErrNewer refuses what this version cannot understand.
	ErrNewer = errors.New("the backup was made by a newer version: update this firewall first")
	// ErrFormat is a file of something else.
	ErrFormat = errors.New("this is not a backup of BrickGate")
	// ErrPassphrase does not tell the two causes apart, because the file does not either.
	ErrPassphrase = errors.New("wrong passphrase, or the file is damaged")
)

// Content is everything that a firewall needs to be built again.
type Content struct {
	Format      int               `json:"format"`
	Version     string            `json:"version"` // of BrickGate
	At          int64             `json:"at"`      // milliseconds since 1970
	Author      string            `json:"author"`
	Comment     string            `json:"comment"`
	Document    *model.Document   `json:"document"`
	Accounts    []store.Full      `json:"accounts"`
	Certificate store.Certificate `json:"certificate"`
	Mail        store.MailAccount `json:"mail,omitzero"`
	IPS         store.IPSAccount  `json:"ips,omitzero"`
	Devices     []store.Device    `json:"devices,omitempty"`   // of WireGuard
	WireGuard   string            `json:"wireguard,omitempty"` // public key of the server that their files name
	Authority   string            `json:"authority,omitempty"` // fingerprint of the one that signed the client files
	VPN         map[string][]byte `json:"vpn,omitempty"`       // its keys, only in a copy made by root
}

// Pack writes a content as compressed JSON.
func Pack(c *Content) ([]byte, error) {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	err := errors.Join(json.NewEncoder(z).Encode(c), z.Close())
	return b.Bytes(), err
}

// Unpack reads what Pack wrote.
func Unpack(b []byte) (*Content, error) {
	z, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, ErrFormat
	}
	text, err := io.ReadAll(io.LimitReader(z, 8*MaxSize))
	if err != nil {
		return nil, ErrFormat
	}
	var head struct{ Format int }
	if json.Unmarshal(text, &head) != nil || head.Format < 1 {
		return nil, ErrFormat
	}
	if head.Format > Format {
		return nil, ErrNewer
	}
	c := &Content{}
	if err := json.Unmarshal(text, c); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrFormat, err)
	}
	if c.Document == nil {
		return nil, ErrFormat
	}
	return c, nil
}

// Seal encrypts with a passphrase, which is stored nowhere.
func Seal(packed []byte, passphrase string) ([]byte, error) {
	if len(passphrase) < MinPassphrase {
		return nil, model.Issues{{Field: "passphrase", Message: "at least 12 characters are needed"}}
	}
	salt := make([]byte, saltLen)
	rand.Read(salt)
	head := append(fmt.Appendf(nil, "%s%03d\n", magic, Format), salt...)
	a, err := box(passphrase, salt)
	if err != nil {
		return nil, err
	}
	// the key is of this file only, so a fixed nonce is used once
	return a.Seal(head, make([]byte, a.NonceSize()), packed, head), nil
}

// Open decrypts a file.
func Open(file []byte, passphrase string) (*Content, error) {
	var format int
	if len(file) < headLen+saltLen || !bytes.HasPrefix(file, []byte(magic)) {
		return nil, ErrFormat
	}
	if _, err := fmt.Sscanf(string(file[len(magic):headLen]), "%03d\n", &format); err != nil {
		return nil, ErrFormat
	}
	if format > Format {
		return nil, ErrNewer
	}
	head := file[:headLen+saltLen]
	a, err := box(passphrase, head[headLen:])
	if err != nil {
		return nil, err
	}
	packed, err := a.Open(nil, make([]byte, a.NonceSize()), file[len(head):], head)
	if err != nil {
		return nil, ErrPassphrase
	}
	return Unpack(packed)
}

func box(passphrase string, salt []byte) (cipher.AEAD, error) {
	c, err := aes.NewCipher(argon2.IDKey([]byte(passphrase), salt, 3, 64<<10, 4, 32))
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(c)
}
