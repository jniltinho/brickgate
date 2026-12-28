package model

import (
	"slices"
	"time"
)

// Types of a time period.
const (
	PeriodRecurring = "recurring"
	PeriodSingle    = "single"
)

// Weekdays are the names of the days in a period, by time.Weekday.
var Weekdays = []string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"}

const (
	periodHour = "15:04"
	periodDate = "2006-01-02T15:04"
	// PeriodDays is how far ahead occurrences are given.
	PeriodDays = 8
)

// TimePeriod says when a rule holds, by the clock of the firewall. The end is not part of it.
type TimePeriod struct {
	Type string `json:"type"` // recurring, single
	// recurring: on these days from a time to another one, which is on the next day when it is not after the first
	Weekdays []string `json:"weekdays,omitempty"`
	From     string   `json:"from,omitempty"` // 08:00
	To       string   `json:"to,omitempty"`
	// single
	Start string `json:"start,omitempty"` // 2026-12-28T08:00
	End   string `json:"end,omitempty"`
}

// Moment is one occurrence of a period.
type Moment struct{ From, To time.Time }

func (v *validator) period(o Object, x *TimePeriod) {
	read := func(field, layout, text, message string) time.Time {
		t, err := time.Parse(layout, text)
		v.check(err == nil && t.Format(layout) == text, o, field, message)
		return t
	}
	switch x.Type {
	case PeriodRecurring:
		v.check(len(x.Weekdays) > 0, o, "weekdays", "at least one day of the week is needed")
		for i, day := range x.Weekdays {
			v.check(slices.Contains(Weekdays, day) && !slices.Contains(x.Weekdays[:i], day), o, "weekdays", "not a day of the week, or one that is repeated")
		}
		read("from", periodHour, x.From, "a time from 00:00 to 23:59 is needed")
		read("to", periodHour, x.To, "a time from 00:00 to 23:59 is needed")
	case PeriodSingle:
		start := read("start", periodDate, x.Start, "a date and a time are needed")
		end := read("end", periodDate, x.End, "a date and a time are needed")
		for field, t := range map[string]time.Time{"start": start, "end": end} {
			v.check(t.IsZero() || t.Year() >= 2000 && t.Year() < 2200, o, field, "a year from 2000 to 2199 is needed")
		}
		v.check(start.IsZero() || end.IsZero() || end.After(start), o, "end", "the end is not after the start")
	default:
		v.fail(o, "type", "unknown type of period")
	}
}

// wall is the instant at which the clocks of a place show a time. One that they skip is the moment of the change.
func wall(y int, m time.Month, d, hour, minute int, zone *time.Location) time.Time {
	t := time.Date(y, m, d, hour, minute, 0, 0, zone)
	want := time.Date(y, m, d, hour, minute, 0, 0, time.UTC)
	shown := time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), 0, 0, time.UTC)
	if shown.Equal(want) {
		return t
	}
	before, after := t.ZoneBounds()
	if shown.After(want) {
		return before
	}
	return after
}

// Occurrences lists when a valid period holds, in order and apart from each other, by the time zone of now. A recurring one is
// given from yesterday to PeriodDays days ahead; a single one until the end of its last day. So it depends on the date
// and not on the time.
func (x *TimePeriod) Occurrences(now time.Time) (out []Moment) {
	zone := now.Location()
	y, m, d := now.Date()
	if x.Type == PeriodSingle {
		at := func(text string) time.Time {
			t, _ := time.Parse(periodDate, text)
			return wall(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), zone)
		}
		if one := (Moment{at(x.Start), at(x.End)}); one.From.Before(one.To) && one.To.After(wall(y, m, d, 0, 0, zone)) {
			out = append(out, one)
		}
		return out
	}
	from, _ := time.Parse(periodHour, x.From)
	to, _ := time.Parse(periodHour, x.To)
	over := 0
	if !to.After(from) {
		over = 1
	}
	for i := -1; i <= PeriodDays; i++ {
		day := time.Date(y, m, d+i, 0, 0, 0, 0, time.UTC)
		if !slices.Contains(x.Weekdays, Weekdays[day.Weekday()]) {
			continue
		}
		one := Moment{wall(day.Year(), day.Month(), day.Day(), from.Hour(), from.Minute(), zone),
			wall(day.Year(), day.Month(), day.Day()+over, to.Hour(), to.Minute(), zone)}
		if !one.From.Before(one.To) {
			continue // all of it is in an hour that the clocks skip
		}
		if n := len(out) - 1; n >= 0 && !one.From.After(out[n].To) {
			if one.To.After(out[n].To) {
				out[n].To = one.To
			}
			continue
		}
		out = append(out, one)
	}
	return out
}

// HasPeriods tells whether an enabled rule depends on the time.
func (d *Document) HasPeriods() bool {
	return slices.ContainsFunc(d.Objects, func(o Object) bool {
		x, ok := o.Data.(*Rule)
		return ok && x.Enabled && x.Period != ""
	})
}

// Holds tells whether a period holds, and when that changes next: zero when it is over.
func (x *TimePeriod) Holds(now time.Time) (holds bool, next time.Time) {
	for _, m := range x.Occurrences(now) {
		switch {
		case now.Before(m.From):
			return false, m.From
		case now.Before(m.To):
			return true, m.To
		}
	}
	return false, time.Time{}
}
