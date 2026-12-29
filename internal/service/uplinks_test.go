package service

import (
	"fmt"
	"strings"
	"testing"

	"brickgate/internal/agent"
	"brickgate/internal/model"
)

func TestUplinkWarnings(t *testing.T) {
	d := model.NewDocument()
	for _, x := range []string{"Fibre", "Radio"} {
		d.Objects = append(d.Objects, model.Object{ID: model.ID(strings.ToLower(x)), Kind: "interface", Name: x, Data: &model.Interface{}})
	}
	works, used := &agent.UplinkFamily{Works: true}, &agent.UplinkFamily{Works: true, Used: true}
	failed, trial := &agent.UplinkFamily{Problem: agent.SwitchSilent}, &agent.UplinkFamily{Used: true}
	for _, c := range []struct {
		first, second *agent.UplinkFamily
		want          string
	}{
		{used, works, ""},
		{failed, used, "IPv4 goes out through Radio, because Fibre does not work"},
		{works, used, "IPv4 goes out through Radio, although Fibre works"},
		{failed, trial, "IPv4 goes out through Radio, because Fibre does not work"},
		{&agent.UplinkFamily{Used: true, Problem: agent.SwitchSilent}, failed, "no uplink works for IPv4: nothing answers"},
		{nil, used, ""}, // the only one of the family
	} {
		var got []string
		uplinkWarnings(d, []agent.Uplink{{ID: "fibre", IPv4: c.first}, {ID: "radio", IPv4: c.second}, {ID: "gone", IPv4: used}}, func(_, f string, a ...any) *Warning {
			got = append(got, fmt.Sprintf(f, a...))
			return &Warning{}
		})
		if strings.Join(got, "; ") != c.want {
			t.Errorf("%q instead of %q", got, c.want)
		}
	}
}
