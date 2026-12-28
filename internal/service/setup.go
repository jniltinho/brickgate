package service

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"go-astaro/internal/agent"
	"go-astaro/internal/clock"
	"go-astaro/internal/model"
	"go-astaro/internal/store"
)

var (
	// ErrSetup answers everything that is not the setup while a new machine waits for it.
	ErrSetup = errors.New("this firewall is not set up yet")
	// ErrSetupCode is a wrong, used or old code.
	ErrSetupCode = errors.New("this is not the code on the screen of the firewall now")
	// ErrNoLease is an uplink by DHCP that has no address yet.
	ErrNoLease = errors.New("the network outside has given no address yet")
)

const (
	codeLetters   = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ" // 32, without those that look alike
	setupCodeTime = time.Hour
	// short: the network may change in a few minutes.
	firstLease = 600
)

// Provisional is what a new machine has while the browser asks: the internal card, the console for its network and, unless
// another machine gives them, addresses. It forwards nothing.
func Provisional(card, address string, dhcp bool) (func(*model.Document) error, error) {
	p, err := netip.ParsePrefix(address)
	if err != nil {
		return nil, err
	}
	in := Answers{Internal: card, Address: address, Allow: p.Masked().String(), NameServers: "-"}
	if dhcp {
		in.DHCP = UsualPool(p)
	}
	edit, err := in.Configuration(nil)
	if err != nil {
		return nil, err
	}
	return func(d *model.Document) error {
		if err := edit(d); err != nil {
			return err
		}
		if o := d.Index()[firstDHCP]; o != nil {
			o.Data.(*model.DHCPServer).Lease = firstLease
		}
		return nil
	}, nil
}

// NewSetupCode makes the code for the screen, ends the session of the one before, and undoes what that one left waiting:
// it has the administrator of somebody else.
func (s *Service) NewSetupCode() (string, error) {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	for i := range b {
		b[i] = codeLetters[b[i]%32]
	}
	if err := s.Store.SetCode(hashToken(string(b)), s.Now().Add(setupCodeTime).UnixMilli()); err != nil {
		return "", err
	}
	return string(b[:4]) + "-" + string(b[4:]), s.UndoWaiting()
}

// UndoWaiting takes back the change that waits, if one does. One that was confirmed first stays.
func (s *Service) UndoWaiting() error {
	_, _, w, err := s.Current()
	if err != nil || w == nil {
		return err
	}
	if err := s.Undo(w.Revision); !errors.Is(err, agent.ErrNotWaiting) {
		return err
	}
	return nil
}

// SettingUp is the setup that has not ended, or nil. Once there is none this process does not look again: root starts
// it anew after it began one.
func (s *Service) SettingUp() (*store.Setup, error) {
	if s.setUp.Load() {
		return nil, nil
	}
	x, err := s.Store.Setup()
	if err == nil && x == nil {
		s.setUp.Store(true)
	}
	return x, err
}

// OpenSetup changes the code for a session. Wrong ones delay their sender, and never replace the code: whoever is on the
// cable could keep the person at the screen out.
func (s *Service) OpenSetup(code, source string) (string, error) {
	if ok, report := s.failures.Try("setup", source, s.Now()); !ok {
		if report {
			s.Record("setup", source, "setup code", "refused: too many failures")
		}
		return "", ErrThrottled
	}
	code = strings.Map(func(r rune) rune {
		if strings.ContainsRune(codeLetters, r) {
			return r
		}
		return -1
	}, strings.ToUpper(code))
	token := rand.Text()
	ok, err := s.Store.TakeCode(hashToken(code), s.Now().UnixMilli(), hashToken(token))
	if err != nil {
		return "", err
	}
	if !ok {
		s.Record("setup", source, "setup code", "refused")
		return "", ErrSetupCode
	}
	s.failures.Passed("setup", source)
	s.Record("setup", source, "setup code", "accepted")
	return token, nil
}

// SetupState is what the wizard has to know.
type SetupState struct {
	Cards    []agent.Link `json:"cards"` // which may be outside
	Internal string       `json:"internal"`
	Address  netip.Prefix `json:"address"`
	Pool     string       `json:"pool"`  // the range that is offered
	Other    string       `json:"other"` // DHCP server that is there already
	Hostname string       `json:"hostname"`
	TimeZone string       `json:"time_zone"`
	Outside  string       `json:"outside"` // address of the uplink while the change waits
	Waiting  *Waiting     `json:"waiting"`
	Problem  string       `json:"problem"` // of the last change
}

// SetupState reads it from the provisional configuration, or from the one that waits: both have the same inside.
func (s *Service) SetupState(x *store.Setup) (*SetupState, error) {
	d, _, w, err := s.Current()
	if err != nil {
		return nil, err
	}
	links, err := s.Links()
	if err != nil {
		return nil, err
	}
	in, ok := inside(d)
	if !ok {
		return nil, ErrSetup
	}
	st := &SetupState{Cards: []agent.Link{}, Internal: in.Device, Address: in.IPv4.Address, Pool: UsualPool(in.IPv4.Address), Other: x.Other, Waiting: w, Problem: x.Problem,
		Hostname: d.Index()["system"].Data.(*model.System).Hostname}
	if zone, err := clock.Zone(""); err == nil {
		st.TimeZone = zone.String()
	}
	for _, l := range links {
		if l.Name != in.Device && l.MAC != "" && l.Card == "" {
			st.Cards = append(st.Cards, l)
		}
	}
	if w != nil {
		a, _, _ := uplink(d, links)
		if a.IsValid() {
			st.Outside = a.String()
		}
	}
	return st, nil
}

func inside(d *model.Document) (*model.Interface, bool) {
	if o := d.Index()[InternalID]; o != nil {
		x, ok := o.Data.(*model.Interface)
		return x, ok
	}
	return nil, false
}

// uplink tells whether the card outside has what it needs, and whether its network is the internal one: only the card
// knows what DHCP gave it.
func uplink(d *model.Document, links []agent.Link) (address netip.Prefix, ready, overlaps bool) {
	in, _ := inside(d)
	o := d.Index()[ExternalID]
	if in == nil || o == nil {
		return address, true, false
	}
	x := o.Data.(*model.Interface)
	if x.IPv4.Mode != model.ModeDHCP {
		return x.IPv4.Address, true, false
	}
	i := slices.IndexFunc(links, func(l agent.Link) bool { return l.Name == x.Device })
	if i < 0 {
		return address, false, false
	}
	for _, a := range links[i].Addresses {
		if a.Addr().Is4() && !a.Addr().IsLinkLocalUnicast() {
			return a, true, a.Overlaps(in.IPv4.Address)
		}
	}
	return address, false, false
}

// fill adds what was chosen at the screen: the browser cannot change it.
func (s *Service) fill(in *Answers) error {
	d, _, err := s.Store.Current()
	if err != nil {
		return err
	}
	x, ok := inside(d)
	if !ok {
		return ErrSetup
	}
	in.Internal, in.Address, in.Allow = x.Device, x.IPv4.Address.String(), x.IPv4.Address.Masked().String()
	in.SSH, in.KeepNetwork = "", false
	links, err := s.Links()
	if err != nil {
		return err
	}
	in.cards = []string{x.Device}
	for _, l := range links {
		in.cards = append(in.cards, l.Name)
	}
	if in.NameServers == "" {
		in.NameServers = "-" // not those of the machine: it has none yet
	}
	return nil
}

// CheckSetup refuses answers of the browser, each on its field, and changes nothing.
func (s *Service) CheckSetup(in Answers, password string) error {
	if err := s.fill(&in); err != nil {
		return err
	}
	var issues, more model.Issues
	if errors.As(s.CheckAccount(AccountInput{Username: in.User, Password: password, Role: store.Admin}), &more) {
		for _, x := range more {
			if x.Field == "username" {
				x.Field = "user"
			}
			issues = append(issues, x)
		}
	}
	if in.External != "" && in.ExternalAddress != "dhcp" { // which would give both
		if in.Gateway == "" {
			issues = append(issues, model.Issue{Field: "gateway", Message: "it is needed for the way to the Internet"})
		}
		if in.NameServers == "-" {
			issues = append(issues, model.Issue{Field: "name_servers", Message: "at least one is needed: the firewall itself has to find names"})
		}
	}
	edit, err := in.Configuration(nil)
	if errors.As(err, &more) {
		return append(issues, more...)
	} else if err != nil {
		return err
	}
	d := model.NewDocument()
	if err := edit(d); err != nil {
		return err
	}
	if err := d.Validate(); errors.As(err, &more) {
		for _, x := range more { // on the question that it came from
			switch x.Object {
			case firstDHCP:
				x.Field = "dhcp"
			case ExternalID:
				if x.Field != "gateway" {
					x.Field = "external_address"
				}
			}
			issues = append(issues, model.Issue{Field: x.Field, Message: x.Message})
		}
	} else if err != nil {
		return err
	}
	if issues != nil {
		return issues
	}
	return nil
}

// ApplySetup puts the answers in use until they are confirmed, which also makes the administrator, or undone. session: of
// the browser, as it is stored; empty at the screen.
func (s *Service) ApplySetup(session string, in Answers, password, source string) (store.Revision, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return store.Revision{}, err
	}
	edit, err := in.Configuration(nil)
	if err != nil {
		return store.Revision{}, err
	}
	return s.apply(true, func() (store.Revision, error) {
		return s.Store.ChangeSetup(session, "setup", source, edit, in.User, string(hash))
	})
}

// ApplyWizard is ApplySetup for the browser. It watches the uplink: an address of the internal network there may cut the
// browser off before it can ask anything.
func (s *Service) ApplyWizard(session string, in Answers, password, source string) (store.Revision, error) {
	if err := s.CheckSetup(in, password); err != nil {
		return store.Revision{}, err
	}
	if err := s.fill(&in); err != nil {
		return store.Revision{}, err
	}
	r, err := s.ApplySetup(session, in, password, source)
	if errors.Is(err, store.ErrNotFound) {
		return r, ErrNoSession
	}
	if err == nil && r.State == store.Pending {
		go func() {
			for range 300 { // more than any change waits
				time.Sleep(time.Second)
				d, _, w, err := s.Current()
				if err == nil && (w == nil || w.Revision != r.Number) {
					return
				}
				if err != nil {
					continue
				}
				if links, err := s.Links(); err == nil && s.refuseOverlap(d, links, r.Number) != nil {
					return
				}
			}
		}()
	}
	return r, err
}

// refuseOverlap undoes a change whose uplink got the internal network, and leaves the reason for the page.
func (s *Service) refuseOverlap(d *model.Document, links []agent.Link, number uint64) error {
	a, _, overlaps := uplink(d, links)
	if !overlaps {
		return nil
	}
	why := fmt.Sprintf("the network outside gave the address %s, which is in the internal network: choose another internal address at the screen of the firewall", a)
	return errors.Join(model.Issues{{Field: "external_address", Message: why}}, s.Store.SetProblem(why), s.Undo(number))
}

// ConfirmSetup makes the setup final, over a connection made after the change. anyway: also without an address outside.
func (s *Service) ConfirmSetup(number uint64, accepted time.Time, anyway bool) error {
	d, _, w, err := s.Current()
	if err != nil {
		return err
	}
	if w == nil || w.Revision != number {
		return agent.ErrNotWaiting
	}
	links, err := s.Links()
	if err != nil {
		return err
	}
	if err := s.refuseOverlap(d, links, number); err != nil {
		return err
	}
	if _, ready, _ := uplink(d, links); !ready && !anyway {
		return ErrNoLease
	}
	if err := s.Confirm(number, accepted); err != nil {
		return err
	}
	s.tellAgent()
	return nil
}
