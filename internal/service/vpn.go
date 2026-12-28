package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"time"

	"go-astaro/internal/agent"
	"go-astaro/internal/model"
	"go-astaro/internal/render"
	"go-astaro/internal/store"
)

var (
	// ErrOwnAccess refuses a change that would cut the connection it comes through.
	ErrOwnAccess = errors.New("you are connected through the VPN with this account: the change would end your own access")
	// ErrNoAgent refuses what only the agent can do.
	ErrNoAgent = errors.New("this console has no agent: the VPN does not run here")
)

func addressesOf(x *model.VPN, a store.Account) []netip.Addr {
	if a.VPNSlot == nil {
		return nil
	}
	if v4, v6 := render.SlotAddresses(x, *a.VPNSlot); v4.IsValid() {
		return []netip.Addr{v4, v6}
	}
	return nil
}

func (s *Service) vpnAddresses(d *model.Document) (map[model.ID][]netip.Addr, error) {
	_, list, err := s.Store.VPNAccounts()
	out := map[model.ID][]netip.Addr{}
	for _, a := range list {
		out[model.Account(a.ID)] = addressesOf(d.Index()["vpn"].Data.(*model.VPN), a)
	}
	return out, err
}

// VPNDefinitions are the automatic definitions of the accounts.
func (s *Service) VPNDefinitions() ([]model.Automatic, error) {
	_, list, err := s.Store.VPNAccounts()
	var out []model.Automatic
	for _, a := range list {
		out = append(out, model.Automatic{ID: model.Account(a.ID), Name: a.Username + " (VPN)"})
	}
	return out, err
}

// accountsExist checks what the document cannot know: the accounts it names, and that the pool holds every account.
func (s *Service) accountsExist(d *model.Document) error {
	addresses, err := s.vpnAddresses(d)
	if err != nil {
		return err
	}
	return accountsFit(d, addresses)
}

func accountsFit(d *model.Document, addresses map[model.ID][]netip.Addr) error {
	var issues model.Issues
	for id, uses := range d.AccountUses() {
		if _, ok := addresses[id]; ok {
			continue
		}
		for _, u := range uses {
			issues = append(issues, model.Issue{Object: u.Object, Name: u.Name, Field: u.Field, Message: "refers to an account that has no access to the VPN"})
		}
	}
	for _, a := range addresses {
		if a == nil {
			issues = append(issues, model.Issue{Object: "vpn", Name: "VPN server", Field: "pool_ipv4", Message: "the pool is too small for the accounts that have an address"})
			break
		}
	}
	if issues != nil {
		return issues
	}
	return nil
}

// unused refuses to take the VPN from an account that the configuration names.
func unused(d *model.Document, id uint) error {
	var issues model.Issues
	for _, u := range d.UsedBy(model.Account(id)) {
		issues = append(issues, model.Issue{Object: u.Object, Name: u.Name, Field: u.Field, Message: "uses this account"})
	}
	if issues != nil {
		return issues
	}
	return nil
}

func (s *Service) ownAccess(d *model.Document, a *store.Account, source string) error {
	from, err := netip.ParseAddr(source)
	if err != nil {
		return nil // the command line
	}
	for _, x := range addressesOf(d.Index()["vpn"].Data.(*model.VPN), *a) {
		if x == from.Unmap() {
			return ErrOwnAccess
		}
	}
	return nil
}

// DeleteAccount removes an account that the configuration does not name.
func (s *Service) DeleteAccount(id uint, source string) error {
	a, err := s.Store.Account(id)
	if err != nil {
		return err
	}
	if a == nil {
		return store.ErrNotFound
	}
	d, _, err := s.Store.Current()
	if err != nil {
		return err
	}
	if err := errors.Join(s.ownAccess(d, a, source), unused(d, id)); err != nil {
		return err
	}
	if err := s.Store.DeleteAccount(id); err != nil {
		return err
	}
	s.tellAgent()
	return nil
}

// sendMembers gives the agent the accounts of the VPN.
func (s *Service) sendMembers() error {
	version, list, err := s.Store.VPNAccounts()
	if err != nil {
		return err
	}
	in := agent.Members{Version: version, List: []agent.Member{}}
	for _, a := range list {
		if a.VPNSlot != nil {
			in.List = append(in.List, agent.Member{ID: model.Account(a.ID), Username: a.Username, PasswordHash: a.PasswordHash, Serial: a.VPNSerial, Slot: *a.VPNSlot, Enabled: a.Enabled})
		}
	}
	return s.Agent.SetMembers(in)
}

// tellAgent sends a change at once. When it does not arrive, Watch sends it again within seconds.
func (s *Service) tellAgent() {
	if s.Agent == nil {
		return
	}
	if err := s.sendMembers(); err != nil {
		slog.Error("the accounts of the VPN did not reach the agent yet", "err", err)
	}
}

// IssueFile makes the client file of an account; the one before stops working.
func (s *Service) IssueFile(id uint) (name, text string, err error) {
	a, err := s.vpnAccount(id)
	if err != nil {
		return "", "", err
	}
	f, err := s.Agent.IssueClientFile(model.Account(id))
	if err != nil {
		return "", "", err
	}
	if err := s.Store.SetCertificate(id, f.Serial, f.Expires.UnixMilli()); err != nil {
		return "", "", err
	}
	s.tellAgent()
	return a.Username, f.Text, nil
}

// RevokeFile leaves an account without a valid client file.
func (s *Service) RevokeFile(id uint) error {
	if _, err := s.vpnAccount(id); err != nil {
		return err
	}
	if err := s.Store.SetCertificate(id, "", 0); err != nil {
		return err
	}
	s.tellAgent()
	return nil
}

func (s *Service) vpnAccount(id uint) (*store.Account, error) {
	if s.Agent == nil {
		return nil, ErrNoAgent
	}
	a, err := s.Store.Account(id)
	if err == nil && (a == nil || !a.VPN) {
		err = store.ErrNotFound
	}
	return a, err
}

// VPNStatus tells who is connected.
func (s *Service) VPNStatus() (agent.VPNStatus, error) {
	if s.Agent == nil {
		return agent.VPNStatus{Connections: []agent.Connection{}}, nil
	}
	st, err := s.Agent.VPN(0)
	st.Events = nil // they are in the access log
	return st, err
}

// EndConnection closes a connection and tells whose it was.
func (s *Service) EndConnection(id uint64) (string, error) {
	st, err := s.VPNStatus()
	if err != nil {
		return "", err
	}
	for _, c := range st.Connections {
		if c.ID == id {
			return c.Username, s.Agent.EndConnection(id)
		}
	}
	return "", agent.ErrNoConnection
}

// Watch writes what happens in the VPN in the access log, and keeps the accounts of the agent up to date.
func (s *Service) Watch(ctx context.Context) {
	if s.Agent == nil {
		return
	}
	seen, said := uint64(0), ""
	for tick := time.NewTicker(3 * time.Second); ; {
		text := ""
		var err error
		if seen, err = s.follow(seen); err != nil {
			text = fmt.Sprint(err)
		}
		if text != "" && text != said {
			slog.Error("the VPN cannot be followed", "err", text)
		}
		said = text
		select {
		case <-ctx.Done():
			tick.Stop()
			return
		case <-tick.C:
		}
	}
}

func (s *Service) follow(seen uint64) (uint64, error) {
	st, err := s.Agent.VPN(seen)
	if err != nil {
		return seen, err
	}
	for _, e := range st.Events {
		if err := s.Store.AddEvent(event(e.At, e.Username, e.Source, e.Action, e.Result)); err != nil {
			return seen, err
		}
		seen = e.ID
	}
	version, _, err := s.Store.VPNAccounts()
	if err == nil && version != st.Version {
		err = s.sendMembers()
	}
	return seen, err
}

// Sites are the tunnels to other firewalls, with their state; none without an agent.
func (s *Service) Sites() ([]agent.SiteStatus, error) {
	if s.Agent == nil {
		return []agent.SiteStatus{}, nil
	}
	list, err := s.Agent.Sites()
	if list == nil {
		list = []agent.SiteStatus{}
	}
	return list, err
}

func (s *Service) site(id model.ID) (string, error) {
	d, _, _, err := s.Current()
	if err != nil {
		return "", err
	}
	o := d.Index()[id]
	if o == nil || o.Kind != "vpn_site" && o.Kind != "ipsec_connection" {
		return "", store.ErrNotFound
	}
	if s.Agent == nil {
		return "", ErrNoAgent
	}
	return o.Name, nil
}

// IssueSite makes the file of the other end of a tunnel; the one before stops working.
func (s *Service) IssueSite(id model.ID) (name, text string, err error) {
	if name, err = s.site(id); err == nil {
		text, err = s.Agent.IssueSite(id)
	}
	return name, text, err
}

// InstallSite puts the file that the other end made in use.
func (s *Service) InstallSite(id model.ID, text string) (name string, err error) {
	if name, err = s.site(id); err == nil {
		err = s.Agent.InstallSite(id, text)
	}
	return name, err
}

// SetSiteKey stores the preshared key of an IPsec connection; nothing gives it back.
func (s *Service) SetSiteKey(id model.ID, key string) (name string, err error) {
	if name, err = s.site(id); err == nil {
		err = s.Agent.SetSiteKey(id, key)
	}
	return name, err
}

// RestartSite ends a tunnel, which then starts again.
func (s *Service) RestartSite(id model.ID) (name string, err error) {
	if name, err = s.site(id); err == nil {
		err = s.Agent.RestartSite(id)
	}
	return name, err
}
