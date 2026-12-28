package model

import (
	"strings"
	"testing"
	"time"
)

func TestOccurrences(t *testing.T) {
	every := Weekdays
	for _, c := range []struct {
		name, zone, now string
		period          TimePeriod
		want            string // the first ones, by the clock of the zone
	}{
		{"working hours", "America/Sao_Paulo", "2026-12-31T12:00", TimePeriod{Weekdays: []string{"mon", "tue", "wed", "thu", "fri"}, From: "08:00", To: "18:00"},
			"12-30 08:00 -03 > 12-30 18:00 -03, 12-31 08:00 -03 > 12-31 18:00 -03, 01-01 08:00 -03 > 01-01 18:00 -03, 01-04 08:00 -03"},
		{"over midnight", "UTC", "2026-12-26T01:00", TimePeriod{Weekdays: []string{"fri"}, From: "22:00", To: "06:00"},
			"12-25 22:00 UTC > 12-26 06:00 UTC, 01-01 22:00 UTC > 01-02 06:00 UTC"},
		{"whole days touch", "UTC", "2026-12-28T01:00", TimePeriod{Weekdays: []string{"sat", "sun"}, From: "00:00", To: "00:00"},
			"12-27 00:00 UTC > 12-28 00:00 UTC, 01-02 00:00 UTC > 01-04 00:00 UTC"},
		{"clocks go forward", "Europe/Berlin", "2026-03-28T12:00", TimePeriod{Weekdays: []string{"sat", "sun"}, From: "08:00", To: "18:00"},
			"03-28 08:00 CET > 03-28 18:00 CET, 03-29 08:00 CEST > 03-29 18:00 CEST"},
		{"clocks go back", "America/New_York", "2026-10-31T12:00", TimePeriod{Weekdays: []string{"sat"}, From: "20:00", To: "08:00"},
			"10-31 20:00 EDT > 11-01 08:00 EST"},
		{"starts in the hour that is skipped", "Europe/Berlin", "2026-03-29T12:00", TimePeriod{Weekdays: []string{"sun"}, From: "02:30", To: "03:10"},
			"03-29 03:00 CEST > 03-29 03:10 CEST"},
		{"ends in the hour that is skipped", "Europe/Berlin", "2026-03-29T12:00", TimePeriod{Weekdays: []string{"sun"}, From: "01:00", To: "02:30"},
			"03-29 01:00 CET > 03-29 03:00 CEST"},
		{"all in the hour that is skipped", "Europe/Berlin", "2026-03-29T12:00", TimePeriod{Weekdays: []string{"sun"}, From: "02:10", To: "02:30"},
			"04-05 02:10 CEST > 04-05 02:30 CEST"},
		{"midnight that is skipped", "America/Sao_Paulo", "2018-11-04T12:00", TimePeriod{Weekdays: []string{"sun"}, From: "00:00", To: "00:00"},
			"11-04 01:00 -02 > 11-05 00:00 -02"},
		{"single", "UTC", "2026-12-11T23:00", TimePeriod{Type: PeriodSingle, Start: "2026-12-10T22:00", End: "2026-12-11T02:00"},
			"12-10 22:00 UTC > 12-11 02:00 UTC"},
		{"single, yesterday", "UTC", "2026-12-12T00:00", TimePeriod{Type: PeriodSingle, Start: "2026-12-10T22:00", End: "2026-12-11T02:00"}, ""},
		{"single, in a year", "UTC", "2025-12-12T00:00", TimePeriod{Type: PeriodSingle, Start: "2026-12-10T22:00", End: "2026-12-11T02:00"},
			"12-10 22:00 UTC > 12-11 02:00 UTC"},
		{"every day", "UTC", "2026-12-12T00:00", TimePeriod{Weekdays: every, From: "00:00", To: "00:00"}, "12-11 00:00 UTC > 12-21 00:00 UTC"},
	} {
		zone, err := time.LoadLocation(c.zone)
		if err != nil {
			t.Fatal(err)
		}
		now, err := time.ParseInLocation(periodDate, c.now, zone)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, m := range c.period.Occurrences(now) {
			got = append(got, m.From.Format("01-02 15:04 MST")+" > "+m.To.Format("01-02 15:04 MST"))
		}
		if text := strings.Join(got, ", "); !strings.HasPrefix(text, c.want) || c.want == "" && text != "" {
			t.Errorf("%s:\n got %s\nwant %s", c.name, text, c.want)
		}
	}
}

func TestHolds(t *testing.T) {
	friday := TimePeriod{Weekdays: []string{"fri"}, From: "22:00", To: "06:00"}
	once := TimePeriod{Type: PeriodSingle, Start: "2026-12-10T22:00", End: "2026-12-11T02:00"}
	for _, c := range []struct {
		period    TimePeriod
		now, next string
		holds     bool
	}{
		{friday, "2026-12-25 05:00:00", "2026-12-25 22:00:00", false},
		{friday, "2026-12-26 05:59:59", "2026-12-26 06:00:00", true},
		{friday, "2026-12-26 06:00:00", "2027-01-01 22:00:00", false},
		{once, "2026-12-10 22:00:00", "2026-12-11 02:00:00", true},
		{once, "2026-12-11 02:00:00", "0001-01-01 00:00:00", false},
	} {
		now, _ := time.Parse(time.DateTime, c.now)
		if holds, next := c.period.Holds(now); holds != c.holds || next.Format(time.DateTime) != c.next {
			t.Errorf("%s: %v until %s", c.now, holds, next)
		}
	}
}
