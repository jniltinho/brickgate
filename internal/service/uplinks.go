package service

import (
	"slices"

	"brickgate/internal/agent"
	"brickgate/internal/model"
)

// Uplinks tells how the ways to the Internet are, and the last switches between them.
func (s *Service) Uplinks() (agent.UplinksStatus, error) {
	if s.Agent == nil {
		return agent.UplinksStatus{Uplinks: []agent.Uplink{}, Switches: []agent.Switch{}}, nil
	}
	return s.Agent.Uplinks()
}

// uplinkWarnings tells, for each family, that nothing works or that the first uplink is not the one in use.
func uplinkWarnings(d *model.Document, list []agent.Uplink, warn warner) {
	page := "/interfaces/uplinks"
	for _, family := range []struct {
		name string
		of   func(agent.Uplink) *agent.UplinkFamily
	}{
		{"IPv4", func(x agent.Uplink) *agent.UplinkFamily { return x.IPv4 }},
		{"IPv6", func(x agent.Uplink) *agent.UplinkFamily { return x.IPv6 }},
	} {
		var ways []agent.Uplink
		for _, x := range list {
			if family.of(x) != nil && d.Index()[x.ID] != nil {
				ways = append(ways, x)
			}
		}
		if len(ways) == 0 {
			continue
		}
		if !slices.ContainsFunc(ways, func(x agent.Uplink) bool { f := family.of(x); return f.Works || f.Problem == "" }) {
			warn(page, "no uplink works for %s: nothing answers", family.name).Event = "links uplinks " + family.name
			continue
		}
		used := slices.IndexFunc(ways, func(x agent.Uplink) bool { return family.of(x).Used })
		if used <= 0 {
			continue
		}
		name := func(i int) string { return d.Index()[ways[i].ID].Name }
		text := "%s goes out through %s, because %s does not work"
		if family.of(ways[0]).Works {
			text = "%s goes out through %s, although %s works"
		}
		warn(page, text, family.name, name(used), name(0)).Event = "links uplink " + family.name
	}
}
