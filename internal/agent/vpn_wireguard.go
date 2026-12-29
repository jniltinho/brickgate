package agent

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"brickgate/internal/model"
	"brickgate/internal/render"
)

// wireguardKey is the file of the private key of the server, beside the authority of OpenVPN.
const wireguardKey = "wireguard.key"

// Peer is what WireGuard knows of a device.
type Peer struct {
	Source   string    `json:"source"` // address and port that it was last heard from
	Heard    time.Time `json:"heard"`  // the last handshake; zero: never since the device was made
	Received uint64    `json:"received"`
	Sent     uint64    `json:"sent"`
}

// WireGuardStatus is what the console shows of WireGuard.
type WireGuardStatus struct {
	Running   bool            `json:"running"`
	Problem   string          `json:"problem,omitempty"`
	PublicKey string          `json:"public_key"` // of the server; empty before it was on for the first time
	Peers     map[string]Peer `json:"peers"`      // by the public key
}

// wireguard keeps the device of WireGuard. There is no program: the kernel does it all.
type wireguard struct {
	sys      System
	file     string
	accounts *accounts

	mu      sync.Mutex
	doc     *model.Document
	known   bool // what is in the kernel is what is below; an agent that was killed may have left something else
	conf    string
	at      []netip.Prefix
	peers   map[netip.Prefix]string // the key behind each address
	problem string
}

func newWireGuard(sys System, dir string, list *accounts) *wireguard {
	return &wireguard{sys: sys, file: filepath.Join(dir, "vpn", wireguardKey), accounts: list}
}

// use follows the configuration in use.
func (w *wireguard) use(d *model.Document, _ render.Facts) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.doc = d
	w.follow()
}

func (w *wireguard) review() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.follow()
}

// again tries once more what failed.
func (w *wireguard) again() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.problem != "" {
		w.follow()
	}
}

// follow puts the devices that may connect now in the kernel, and ends the connections of the others.
func (w *wireguard) follow() {
	server := &model.WireGuard{}
	device := server.Link()
	conf, at, peers, err := w.wanted()
	if err == nil && w.known && conf == w.conf && slices.Equal(at, w.at) {
		return
	}
	same := w.known && slices.Equal(at, w.at)
	if err == nil && !same {
		err = w.sys.WireGuard(device, 0, "", nil)
	}
	if err == nil && conf != "" {
		err = w.sys.WireGuard(device, server.MTU(), conf, at)
	}
	if err != nil { // a device that was removed must not stay in: nobody does, until it works
		err = errors.Join(err, w.sys.WireGuard(device, 0, "", nil))
		if err.Error() != w.problem {
			slog.Error("WireGuard does not run, and is tried again", "err", err)
		}
		w.known, w.problem = false, err.Error()
		return
	}
	if same { // with another pool all its connections have ended
		for n, key := range w.peers {
			if peers[n] == key {
				continue
			}
			if err := w.sys.ForgetNetwork(n); err != nil {
				slog.Error("the connections of a removed device go on", "address", n, "err", err)
			}
		}
	}
	w.known, w.conf, w.at, w.peers, w.problem = true, conf, at, peers, ""
}

// wanted is the configuration for the devices of the accounts that are on and have a profile; empty when it is off.
func (w *wireguard) wanted() (conf string, at []netip.Prefix, peers map[netip.Prefix]string, err error) {
	if w.doc == nil {
		return
	}
	x := w.doc.Index()["wireguard"].Data.(*model.WireGuard)
	if !x.Enabled {
		return
	}
	private, _, err := w.key(true)
	if err != nil {
		return
	}
	members, may := w.accounts.all(), map[model.ID]bool{}
	for _, m := range members.List {
		may[m.ID] = m.Enabled && render.Admitted(w.doc, m.ID)
	}
	peers = map[netip.Prefix]string{}
	var list []render.Peer
	for _, d := range members.Devices {
		if !model.WireGuardKey(d.Key) || !may[d.Account] { // a text that is no key could be a line of its own
			continue
		}
		list = append(list, render.Peer{Key: d.Key, Slot: d.Slot})
		if v4, v6 := render.SlotAddresses(x.Pool, d.Slot); v4.IsValid() {
			peers[netip.PrefixFrom(v4, 32)], peers[netip.PrefixFrom(v6, 128)] = d.Key, d.Key
		}
	}
	return render.WireGuardServer(x, private, list), render.ServerAddresses(x.Pool), peers, nil
}

// key reads the pair of the server, and makes it at its first use; without that it may be empty.
func (w *wireguard) key(create bool) (private, public string, err error) {
	private, public, err = keyPair(w.file, create)
	if errors.Is(err, errDamaged) {
		err = errors.New("the key of the WireGuard server is damaged")
	}
	return
}

// keyPair reads the private key in a file, and makes one when there is none; without that it may be empty.
func keyPair(file string, create bool) (private, public string, err error) {
	text, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		if !create {
			return "", "", nil
		}
		k, err := ecdh.X25519().GenerateKey(rand.Reader)
		if err != nil {
			return "", "", err
		}
		text = []byte(base64.StdEncoding.EncodeToString(k.Bytes()))
		if err := errors.Join(os.MkdirAll(filepath.Dir(file), 0o700), replace(file, text, 0o600)); err != nil {
			return "", "", err
		}
	} else if err != nil {
		return "", "", err
	}
	// checked here, because wg would repeat a wrong one in its message
	if !model.WireGuardKey(string(text)) {
		return "", "", errDamaged
	}
	b, _ := base64.StdEncoding.DecodeString(string(text))
	k, err := ecdh.X25519().NewPrivateKey(b)
	if err != nil {
		return "", "", errDamaged
	}
	return string(text), base64.StdEncoding.EncodeToString(k.PublicKey().Bytes()), nil
}

func (w *wireguard) status() (WireGuardStatus, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	st := WireGuardStatus{Running: w.known && w.conf != "", Problem: w.problem, Peers: map[string]Peer{}}
	var err error
	if _, st.PublicKey, err = w.key(false); err == nil && st.Running {
		st.Peers, err = w.sys.Peers((&model.WireGuard{}).Link())
	}
	return st, err
}

// WireGuard implements System. The configuration has a key, so it goes by the standard input: it is in no argument and
// in no file.
func (l Linux) WireGuard(device string, mtu int, config string, addresses []netip.Prefix) error {
	if config == "" {
		_, err := l.run("", "ip", "link", "del", device)
		if err != nil && strings.Contains(err.Error(), "Cannot find device") {
			return nil
		}
		return err
	}
	if _, err := l.run("", "ip", "link", "add", device, "mtu", strconv.Itoa(mtu), "type", "wireguard"); err != nil && !strings.Contains(err.Error(), "File exists") {
		return err
	}
	if _, err := l.run(config, "wg", "syncconf", device, "/dev/stdin"); err != nil {
		return err
	}
	for _, a := range addresses {
		if _, err := l.run("", "ip", "address", "replace", a.String(), "dev", device); err != nil {
			return err
		}
	}
	_, err := l.run("", "ip", "link", "set", device, "up")
	return err
}

// Peers implements System.
func (l Linux) Peers(device string) (map[string]Peer, error) {
	out, err := l.run("", "wg", "show", device, "dump")
	if err != nil {
		return nil, err
	}
	return readPeers(out)
}

// readPeers understands "wg show DEVICE dump". Its first line is of the server and has the private key: it is left out.
func readPeers(dump string) (map[string]Peer, error) {
	peers := map[string]Peer{}
	_, dump, _ = strings.Cut(dump, "\n")
	for line := range strings.Lines(dump) {
		// key, preshared key, endpoint, addresses, handshake, received, sent, keepalive
		f := strings.Split(strings.TrimSpace(line), "\t")
		if len(f) != 8 {
			return nil, fmt.Errorf("wg: a line of %d fields", len(f))
		}
		heard, err1 := strconv.ParseInt(f[4], 10, 64)
		received, err2 := strconv.ParseUint(f[5], 10, 64)
		sent, err3 := strconv.ParseUint(f[6], 10, 64)
		if err := errors.Join(err1, err2, err3); err != nil {
			return nil, err
		}
		p := Peer{Received: received, Sent: sent}
		if heard != 0 {
			p.Heard, p.Source = time.Unix(heard, 0), f[2]
		}
		peers[f[0]] = p
	}
	return peers, nil
}
