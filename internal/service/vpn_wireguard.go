package service

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/netip"
	"strings"
	"time"
	"unicode"

	"gorm.io/gorm"

	"go-astaro/internal/agent"
	"go-astaro/internal/model"
	"go-astaro/internal/render"
	"go-astaro/internal/store"
)

// forgotten is how long a device may be silent before the page marks it.
const forgotten = 90 * 24 * time.Hour

// Device is one of WireGuard with its state.
type Device struct {
	store.Device
	Username  string     `json:"username"`
	IPv4      netip.Addr `json:"ipv4"`
	IPv6      netip.Addr `json:"ipv6"`
	Received  uint64     `json:"received"` // since WireGuard started
	Sent      uint64     `json:"sent"`
	Forgotten bool       `json:"forgotten"` // not heard for 90 days
	Closed    string     `json:"closed"`    // why it may not connect: account, profile; empty when it may
}

// DeviceFile is the file of a device. Its private key is nowhere else.
type DeviceFile struct {
	Device   store.Device `json:"device"`
	Username string       `json:"username"`
	Name     string       `json:"name"` // of the file
	Text     string       `json:"text"`
}

// WireGuardStatus is what the page shows.
type WireGuardStatus struct {
	Running bool     `json:"running"`
	Problem string   `json:"problem,omitempty"`
	Devices []Device `json:"devices"`
}

func (s *Service) wireGuard() (agent.WireGuardStatus, error) {
	if s.Agent == nil {
		return agent.WireGuardStatus{}, nil
	}
	return s.Agent.WireGuard()
}

// wireGuardKey is the public key of the server; empty when nobody knows it.
func (s *Service) wireGuardKey() string {
	st, _ := s.wireGuard()
	return st.PublicKey
}

// WireGuard tells whether it runs, and when each device was heard.
func (s *Service) WireGuard() (*WireGuardStatus, error) {
	d, _, err := s.Store.Current()
	if err != nil {
		return nil, err
	}
	list, err1 := s.Store.Devices()
	accounts, err2 := s.Store.Accounts()
	st, err3 := s.wireGuard()
	if err := errors.Join(err1, err2, err3); err != nil {
		return nil, err
	}
	of := map[uint]store.Account{}
	for _, a := range accounts {
		of[a.ID] = a
	}
	pool := d.Index()["wireguard"].Data.(*model.WireGuard).Pool
	out := &WireGuardStatus{Running: st.Running, Problem: st.Problem, Devices: []Device{}}
	for _, x := range list {
		a, p := of[x.AccountID], st.Peers[x.PublicKey]
		dev := Device{Device: x, Username: a.Username, Received: p.Received, Sent: p.Sent}
		if at := p.Heard.UnixMilli(); !p.Heard.IsZero() && at >= x.HeardAt {
			dev.HeardAt, dev.HeardFrom = at, p.Source
		}
		dev.IPv4, dev.IPv6 = render.SlotAddresses(pool, x.Slot)
		dev.Forgotten = s.Now().Sub(time.UnixMilli(max(dev.At, dev.HeardAt))) > forgotten
		switch {
		case !a.Enabled:
			dev.Closed = "account"
		case !render.Admitted(d, model.Account(a.ID)):
			dev.Closed = "profile"
		}
		out.Devices = append(out.Devices, dev)
	}
	return out, nil
}

// heardDevices writes when the devices were heard, so that a new start of the machine does not lose it.
func (s *Service) heardDevices() error {
	list, err := s.Store.Devices()
	if err != nil || len(list) == 0 {
		return err
	}
	st, err := s.wireGuard()
	if err != nil {
		return err
	}
	for _, x := range list {
		// shortcut: a start of the machine may lose the last ten minutes, so that not every handshake is written
		if p := st.Peers[x.PublicKey]; !p.Heard.IsZero() && p.Heard.UnixMilli()-x.HeardAt > 10*60*1000 {
			if err := s.Store.HeardDevice(x.PublicKey, p.Heard.UnixMilli(), p.Source); err != nil {
				return err
			}
		}
	}
	return nil
}

// accessAddresses are all the addresses of the accounts, of every kind of VPN.
func (s *Service) accessAddresses(d *model.Document) (map[model.ID][]netip.Addr, error) {
	out, err := s.vpnAddresses(d)
	if err != nil {
		return nil, err
	}
	list, err := s.Store.Devices()
	pool := d.Index()["wireguard"].Data.(*model.WireGuard).Pool
	for _, x := range list {
		if v4, v6 := render.SlotAddresses(pool, x.Slot); v4.IsValid() {
			id := model.Account(x.AccountID)
			out[id] = append(out[id], v4, v6)
		}
	}
	return out, err
}

func devicesFit(d *model.Document, list []store.Device) error {
	slots := render.Slots(d.Index()["wireguard"].Data.(*model.WireGuard).Pool)
	for _, x := range list {
		if x.Slot >= slots {
			return model.Issues{{Object: "wireguard", Name: "WireGuard", Field: "pool_ipv4", Message: "the pool is too small for the devices that have an address"}}
		}
	}
	return nil
}

// ownDevice refuses a change of the device that it comes through.
func (s *Service) ownDevice(d *model.Document, from netip.Addr, which func(store.Device) bool) error {
	list, err := s.Store.Devices()
	if err != nil {
		return err
	}
	pool := d.Index()["wireguard"].Data.(*model.WireGuard).Pool
	for _, x := range list {
		if v4, v6 := render.SlotAddresses(pool, x.Slot); which(x) && (from.Unmap() == v4 || from.Unmap() == v6) {
			return ErrOwnAccess
		}
	}
	return nil
}

// AddDevice adds a device to an account and gives its file, once.
func (s *Service) AddDevice(account uint, name string) (*DeviceFile, error) {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 60 || strings.ContainsFunc(name, unicode.IsControl) {
		return nil, model.Issues{{Field: "name", Message: "a name of one line and at most 60 bytes is needed"}}
	}
	a, err := s.vpnAccount(account)
	if err != nil {
		return nil, err
	}
	return s.deviceFile(a, store.Device{AccountID: account, Name: name}, func(x *store.Device, slots uint32) error {
		return s.Store.AddDevice(x, slots)
	})
}

// RenewDevice gives a device a new key and its file; the one before stops working.
func (s *Service) RenewDevice(id uint, source string) (*DeviceFile, error) {
	x, err := s.device(id, source)
	if err != nil {
		return nil, err
	}
	a, err := s.vpnAccount(x.AccountID)
	if err != nil {
		return nil, err
	}
	return s.deviceFile(a, *x, func(x *store.Device, _ uint32) error { return s.Store.RenewDevice(x.ID, x.PublicKey) })
}

// DeleteDevice removes a device, and tells whose it was.
func (s *Service) DeleteDevice(id uint, source string) (string, error) {
	x, err := s.device(id, source)
	if err != nil {
		return "", err
	}
	if err := s.Store.DeleteDevice(id); err != nil {
		return "", err
	}
	s.tellAgent()
	return x.Name, nil
}

func (s *Service) device(id uint, source string) (*store.Device, error) {
	x, err := s.Store.Device(id)
	if err != nil {
		return nil, err
	}
	d, _, err := s.Store.Current()
	if err != nil {
		return nil, err
	}
	if from, err := netip.ParseAddr(source); err == nil {
		if err := s.ownDevice(d, from, func(x store.Device) bool { return x.ID == id }); err != nil {
			return nil, err
		}
	}
	return x, nil
}

// deviceFile makes the keys of a device, stores the public one and gives the file with the private one, which is
// forgotten here.
func (s *Service) deviceFile(a *store.Account, x store.Device, save func(*store.Device, uint32) error) (*DeviceFile, error) {
	d, _, err := s.Store.Current()
	if err != nil {
		return nil, err
	}
	settings := d.Index()["wireguard"].Data.(*model.WireGuard)
	st, err := s.wireGuard()
	if err != nil {
		return nil, err
	}
	if !settings.Enabled || st.PublicKey == "" {
		return nil, agent.ErrVPNOff
	}
	account := model.Account(a.ID)
	if !render.Admitted(d, account) {
		return nil, model.Issues{{Field: "account_id", Message: "no enabled VPN profile has this account: it would reach nothing"}}
	}
	facts, err := s.linkFacts()
	if err != nil {
		return nil, err
	}
	names, err := s.Agent.Names()
	if err != nil {
		return nil, err
	}
	facts.Names = map[string][]netip.Addr{}
	for name, n := range names {
		facts.Names[name] = n.Addresses
	}
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	x.PublicKey = base64.StdEncoding.EncodeToString(key.PublicKey().Bytes())
	if err := save(&x, render.Slots(settings.Pool)); errors.Is(err, gorm.ErrDuplicatedKey) {
		return nil, model.Issues{{Field: "name", Message: "this account already has a device with this name"}}
	} else if errors.Is(err, store.ErrDevicesFull) {
		return nil, model.Issues{{Field: "name", Message: err.Error()}}
	} else if err != nil {
		return nil, err
	}
	s.tellAgent()
	text, _ := render.WireGuardFile(d, facts, account, x.Slot, base64.StdEncoding.EncodeToString(key.Bytes()), st.PublicKey)
	return &DeviceFile{x, a.Username, fileName(a.Username + "-" + x.Name), text}, nil
}

// fileName is a name that every client takes: it becomes that of the interface, of at most 15 characters.
func fileName(name string) string {
	name = strings.Trim(strings.Map(func(r rune) rune {
		if r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			return unicode.ToLower(r)
		}
		return '-'
	}, name), "-")
	return strings.TrimRight(name[:min(len(name), 15)], "-") + ".conf"
}

// wireGuardFeature is its line on the dashboard.
func (s *Service) wireGuardFeature(d *model.Document, warn func(page, format string, args ...any)) Feature {
	f := Feature{Name: "WireGuard", State: "off"}
	if d == nil || !d.Index()["wireguard"].Data.(*model.WireGuard).Enabled {
		return f
	}
	st, err := s.wireGuard()
	if f.State = "active"; err != nil || !st.Running {
		if f.State, f.Problem = "failed", st.Problem; err != nil {
			f.Problem = err.Error()
		}
		warn("/remote-access/wireguard", "WireGuard is not running: %s", f.Problem)
	}
	return f
}
