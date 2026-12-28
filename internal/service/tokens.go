package service

import (
	"crypto/rand"
	"encoding/base32"
	"errors"
	"log/slog"
	"net/netip"
	"regexp"
	"strings"
	"time"

	"gorm.io/gorm"

	"brickgate/internal/clock"
	"brickgate/internal/model"
	"brickgate/internal/store"
)

// ErrToken is the same for every token that does not get in; the access log says why.
var ErrToken = errors.New("this token is not valid")

var tokenName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._ -]{0,39}$`)

// TokenInput is the form of a token.
type TokenInput struct {
	Name      string   `json:"name"`
	AccountID uint     `json:"account_id"`
	Change    bool     `json:"change"`
	Networks  []string `json:"networks"`
	Until     string   `json:"until"`
	Enabled   bool     `json:"enabled"`
}

// SaveToken creates (id 0) or edits a token. Only the creation gives the secret, and only once.
func (s *Service) SaveToken(id uint, in TokenInput) (x *store.Token, secret string, err error) {
	in.Name = strings.TrimSpace(in.Name)
	var issues model.Issues
	fail := func(field, message string) { issues = append(issues, model.Issue{Field: field, Message: message}) }
	if !tokenName.MatchString(in.Name) {
		fail("name", "use 1 to 40 letters, digits, spaces, dots, dashes or underscores")
	}
	var networks []string
	for _, n := range in.Networks {
		p, err := netip.ParsePrefix(n)
		if a, bad := netip.ParseAddr(n); bad == nil && a.Zone() == "" {
			p, err = netip.PrefixFrom(a, a.BitLen()), nil
		}
		if err != nil || p != p.Masked() || p.Addr().Is4In6() {
			fail("networks", "write networks as 192.0.2.0/24 or 2001:db8::/64")
			break
		}
		networks = append(networks, p.String())
	}
	if len(strings.Join(networks, " ")) > 1000 {
		fail("networks", "these are too many networks")
	}
	if _, err := time.Parse(time.DateOnly, in.Until); in.Until != "" && err != nil {
		fail("until", "this is not a day")
	}
	a, err := s.Store.Account(in.AccountID)
	if err != nil {
		return nil, "", err
	}
	if a == nil || in.Enabled && a.Role == store.NoRole { // one that is off may have lost its account's role
		fail("account_id", "choose an account with access to the console")
	} else if in.Enabled && in.Change && a.Role != store.Admin {
		fail("change", "this account changes nothing, so its token cannot either")
	}
	if issues != nil {
		return nil, "", issues
	}
	x = &store.Token{ID: id, Name: in.Name, AccountID: in.AccountID, Change: in.Change, Networks: strings.Join(networks, " "), Until: in.Until, Enabled: in.Enabled}
	if id == 0 {
		b := make([]byte, 32)
		_, _ = rand.Read(b) // it never fails
		secret = "ga_" + strings.ToLower(base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b))
		x.Hash = hashToken(secret)
	}
	if err := s.Store.SaveToken(x); errors.Is(err, gorm.ErrDuplicatedKey) {
		return nil, "", model.Issues{{Field: "name", Message: "the name is already in use"}}
	} else if err != nil {
		return nil, "", err
	}
	return x, secret, nil
}

// UseToken gives the token of a secret and its account, if it is good now and from this address.
func (s *Service) UseToken(secret, source string) (*store.Token, *store.Account, error) {
	x, err := s.Store.TokenByHash(hashToken(secret))
	if err != nil {
		return nil, nil, err
	}
	now := s.Now()
	var a *store.Account
	who, why := "?", "unknown"
	if x != nil {
		if a, err = s.Store.Account(x.AccountID); err != nil {
			return nil, nil, err
		}
		if a != nil {
			who = a.Username
		}
		if why, err = s.tokenRefused(x, a, source, now); err != nil {
			return nil, nil, err
		}
	}
	if why != "" {
		action := "API token"
		if x != nil {
			action += " " + x.Name
		}
		ok, report := s.failures.Try("API token", source, now)
		if ok {
			s.Record(who, source, action, "refused: "+why)
			return nil, nil, ErrToken
		}
		if report {
			s.Record(who, source, action, "refused: too many failures")
		}
		return nil, nil, ErrThrottled
	}
	if now.Sub(time.UnixMilli(x.UsedAt)) > time.Minute || x.UsedFrom != source { // at most one write a minute
		if err := s.Store.TouchToken(x.ID, now.UnixMilli(), source); err != nil {
			slog.Error("the use of a token was not recorded", "err", err)
		}
	}
	return x, a, nil
}

// TokenChanges says whether a token may still change something, at the moment of the change.
func (s *Service) TokenChanges(id uint, source string) error {
	x, err := s.Store.Token(id)
	if err != nil || x == nil {
		return errors.Join(err, ErrToken)
	}
	a, err := s.Store.Account(x.AccountID)
	if err != nil {
		return err
	}
	why, err := s.tokenRefused(x, a, source, s.Now())
	if err != nil {
		return err
	}
	if why != "" || !x.Change || a.Role != store.Admin {
		return ErrToken
	}
	return nil
}

// tokenRefused says why a token does not get in; nothing when it does.
func (s *Service) tokenRefused(x *store.Token, a *store.Account, source string, now time.Time) (string, error) {
	switch {
	case !x.Enabled:
		return "it is off", nil
	case a == nil || !a.Enabled || a.Role == store.NoRole:
		return "its account has no access", nil
	}
	if x.Networks != "" {
		from, err := netip.ParseAddr(source)
		inside := false
		for _, n := range strings.Fields(x.Networks) {
			p, bad := netip.ParsePrefix(n)
			inside = inside || err == nil && bad == nil && p.Contains(from.Unmap().WithZone(""))
		}
		if !inside {
			return "from another network", nil
		}
	}
	if x.Until != "" {
		d, _, err := s.Store.Current()
		if err != nil {
			return "", err
		}
		zone, err := clock.Zone(d.Index()["system"].Data.(*model.System).TimeZone)
		if err != nil {
			zone = time.UTC
		}
		if now.In(zone).Format(time.DateOnly) > x.Until {
			return "it ended", nil
		}
	}
	return "", nil
}
