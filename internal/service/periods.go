package service

import (
	"math"
	"time"

	"go-astaro/internal/clock"
	"go-astaro/internal/model"
)

// Period is the state of a time period now.
type Period struct {
	Holds     bool  `json:"holds"`
	ChangesIn int64 `json:"changes_in,omitempty"` // seconds; none when it is over
}

// Periods tells the time zone of the firewall and the state of its time periods, by the clock of this machine and with
// what the ruleset is made of.
func (s *Service) Periods(d *model.Document) (string, map[model.ID]Period) {
	out := map[model.ID]Period{}
	zone, err := clock.Zone(d.Index()["system"].Data.(*model.System).TimeZone)
	if err != nil {
		return "", out // the agent refuses such a zone
	}
	now := s.Now().In(zone)
	for _, o := range d.Objects {
		if x, ok := o.Data.(*model.TimePeriod); ok {
			p := Period{}
			var next time.Time
			if p.Holds, next = x.Holds(now); !next.IsZero() {
				p.ChangesIn = max(int64(math.Ceil(next.Sub(now).Seconds())), 1)
			}
			out[o.ID] = p
		}
	}
	return zone.String(), out
}
