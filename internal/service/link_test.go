package service

import (
	"slices"
	"testing"

	"go-astaro/internal/agent"
	"go-astaro/internal/model"
)

// A cable that is out is told once for the card and its VLANs, and only for interfaces in use.
func TestLinkWarnings(t *testing.T) {
	d := &model.Document{}
	add := func(name, device string, vlan uint16, enabled bool) {
		d.Objects = append(d.Objects, model.Object{Kind: "interface", Name: name, Data: &model.Interface{Device: device, VLAN: vlan, Enabled: enabled}})
	}
	add("Voice", "lan0", 20, true)
	add("LAN", "lan0", 0, true)
	add("Out", "wan0", 0, true)
	add("Off", "dmz0", 0, false)
	add("Gone", "old0", 0, true)
	got := linkWarnings(d, []agent.Link{{Name: "lan0", Up: true}, {Name: "wan0", Up: true, Carrier: true}, {Name: "dmz0"}})
	want := []string{"the interface LAN is disconnected: lan0 has no cable, or the other end is off", "the interface Gone has no card: this machine has no old0"}
	if !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
}
