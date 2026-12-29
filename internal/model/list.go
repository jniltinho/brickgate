package model

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"regexp"
	"strings"

	"brickgate/internal/fetch"
)

// Of all the address lists together, and of what is typed into one.
const (
	MostListed = 200_000
	mostTyped  = 5_000
)

// Listed are networks; one address may be written without its length.
type Listed []netip.Prefix

// ParseListed reads an address or a network.
func ParseListed(s string) (p netip.Prefix, ok bool) {
	if strings.Contains(s, "/") {
		var err error
		if p, err = netip.ParsePrefix(s); err != nil {
			return p, false
		}
	} else {
		a, err := netip.ParseAddr(s)
		if err != nil || a.Zone() != "" {
			return p, false
		}
		p = netip.PrefixFrom(a, a.BitLen())
	}
	return p.Masked(), !p.Addr().Is4In6()
}

// UnmarshalJSON implements json.Unmarshaler.
func (l *Listed) UnmarshalJSON(b []byte) error {
	var list []string
	if err := json.Unmarshal(b, &list); err != nil {
		return err
	}
	*l = nil
	for i, s := range list {
		p, ok := ParseListed(s)
		if !ok {
			return Issues{{Message: fmt.Sprintf("line %d is not an address", i+1)}}
		}
		*l = append(*l, p)
	}
	return nil
}

// AddressList has the networks of a file that somebody publishes, or those that were typed. The rules that use it follow
// it; what is private or of the firewall never counts.
type AddressList struct {
	URL      string `json:"url,omitempty"`
	Country  string `json:"country,omitempty"` // two letters, in place of an address
	Hours    int    `json:"hours,omitempty"`   // between two fetches
	Networks Listed `json:"networks,omitempty"`
}

// countries has the networks that the regional registries gave out, by country: CC0, new each day.
const countries = "https://raw.githubusercontent.com/ipverse/country-ip-blocks/master/country/"

var countryPattern = regexp.MustCompile(`^[a-z]{2}$`)

// Source names what is fetched, the same for two definitions of it; "" when the networks were typed.
func (x *AddressList) Source() string {
	if x.Country != "" {
		return "country:" + x.Country
	}
	return x.URL
}

// Files are the addresses to fetch. The second one of a country may be missing: not every one has IPv6.
func (x *AddressList) Files() []string {
	if x.Country != "" {
		return []string{countries + x.Country + "/ipv4-aggregated.txt", countries + x.Country + "/ipv6-aggregated.txt"}
	}
	return []string{x.URL}
}

func (v *validator) addressList(o Object, x *AddressList) {
	if x.Source() == "" {
		v.check(len(x.Networks) > 0, o, "networks", "at least one is needed")
		v.check(len(x.Networks) <= mostTyped, o, "networks", "at most 5000 lines: publish a longer list, and give its address")
		return
	}
	v.check(x.Country == "" || countryPattern.MatchString(x.Country), o, "country", "not a country")
	v.check(x.Country == "" || x.URL == "", o, "url", "a list is of a country or of an address, not both")
	v.check(x.URL == "" || fetch.Address(x.URL), o, "url", "an address that begins with https:// is needed")
	v.check(x.Hours >= 1 && x.Hours <= 168, o, "hours", "1 to 168 hours")
	v.check(len(x.Networks) == 0, o, "networks", "a list is fetched or typed, not both")
}

// lists refuses an address list where somebody else must not decide, or where no set fits.
func (v *validator) lists() {
	for _, o := range v.d.Objects {
		switch o.Data.(type) {
		case nil, *Rule, *NAT, *NetworkGroup:
			continue
		}
		for _, r := range refs(o) {
			if r.class != classNetwork {
				continue
			}
			for _, l := range v.leaves(r.to) {
				if l.list {
					v.fail(o, r.field, "%s is an address list: only rules of the firewall and of NAT use it", l.name)
				}
			}
		}
	}
}
