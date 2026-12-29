package model

import (
	"cmp"
	"slices"
)

// What intrusion prevention does with a group of rules, or with one of them.
const (
	IPSOff   = "off"
	IPSWarn  = "warn"
	IPSBlock = "block"
)

// What happens to the traffic of the protected networks while the engine does not work.
const (
	IPSPass = "pass"
	IPSStop = "stop"
)

// Where the rules come from.
const (
	IPSCommunity = "community"
	IPSAccount   = "account" // of the administrator at snort.org
)

// IPSGroups are the groups of rules.
var IPSGroups = []string{"os", "servers", "clients", "protocols", "malware"}

const maxChanged = 1000 // rules with an action of their own

type (
	// IPS is the intrusion prevention.
	IPS struct {
		Enabled  bool              `json:"enabled,omitempty"`
		Networks []ID              `json:"networks" ref:"network"` // protected
		Failure  string            `json:"failure"`                // pass, stop
		Groups   map[string]string `json:"groups"`                 // each of IPSGroups: off, warn, block
		Changed  []IPSChange       `json:"changed,omitempty"`
		// BlockAfter lets a group that only warns block by itself after so many days without an alarm; 0: never
		BlockAfter int    `json:"block_after,omitempty"`
		KeepDays   int    `json:"keep_days"`         // events
		Source     string `json:"source,omitempty"`  // community, which is also the empty one, or account
		Licence    bool   `json:"licence,omitempty"` // of the account: accepted at snort.org
	}
	// IPSChange gives a rule another action than that of its group. It does nothing while the group is off.
	IPSChange struct {
		SID    uint32 `json:"sid"`
		Action string `json:"action"`
	}
	// IPSException leaves connections that are opened from a source to a service of a destination out of it.
	IPSException struct {
		Sources      []ID `json:"sources" ref:"network"`
		Services     []ID `json:"services" ref:"service"`
		Destinations []ID `json:"destinations" ref:"network"` // the real server, also behind a port forwarding
		Enabled      bool `json:"enabled"`
	}
)

// From is where the rules come from.
func (x *IPS) From() string { return cmp.Or(x.Source, IPSCommunity) }

func (v *validator) ips(o Object, x *IPS) {
	action := func(a string) bool { return a == IPSOff || a == IPSWarn || a == IPSBlock }
	if x.Enabled {
		v.notEmpty(o, "networks", x.Networks)
	}
	for _, l := range v.leaves(x.Networks...) {
		if l.all {
			v.fail(o, "networks", "%s is every address: choose the networks inside", l.name)
		}
		if l.dns {
			v.fail(o, "networks", "the address of %s changes by itself: choose a network or an address", l.name)
		}
	}
	v.check(x.Failure == IPSPass || x.Failure == IPSStop, o, "failure", "unknown choice")
	v.check(x.From() == IPSCommunity || x.From() == IPSAccount, o, "source", "unknown choice")
	v.check(x.From() != IPSAccount || x.Licence, o, "licence", "the licence of the rules has to be accepted at snort.org first")
	for _, g := range IPSGroups {
		v.check(action(x.Groups[g]), o, "groups", "each group needs an action: off, warn or block")
	}
	for g := range x.Groups {
		v.check(slices.Contains(IPSGroups, g), o, "groups", "unknown group")
	}
	v.check(len(x.Changed) <= maxChanged, o, "changed", "at most 1000 rules")
	seen := map[uint32]bool{}
	for _, c := range x.Changed {
		v.check(c.SID > 0, o, "changed", "the number of a rule is needed")
		v.check(action(c.Action), o, "changed", "unknown action")
		if seen[c.SID] {
			v.fail(o, "changed", "the rule %d is there twice", c.SID)
		}
		seen[c.SID] = true
	}
	v.check(x.BlockAfter == 0 || x.BlockAfter >= 7 && x.BlockAfter <= 90, o, "block_after", "7 to 90 days")
	v.check(x.KeepDays >= 1 && x.KeepDays <= 365, o, "keep_days", "1 to 365 days")
}
