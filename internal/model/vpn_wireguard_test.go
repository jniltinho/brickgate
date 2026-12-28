package model

import (
	"encoding/json"
	"strings"
	"testing"
)

// A document from before WireGuard gets the same settings each time it is read, turned off.
func TestWireGuardLater(t *testing.T) {
	d := NewDocument()
	want := get[WireGuard](d, "wireguard").Pool
	d.Objects = append(d.Objects[:d.index("wireguard")], d.Objects[d.index("wireguard")+1:]...)
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		old := &Document{}
		if err := json.Unmarshal(b, old); err != nil {
			t.Fatal(err)
		}
		if x := get[WireGuard](old, "wireguard"); x.Enabled || x.Pool != want || x.PoolIPv6 == get[VPN](old, "vpn").PoolIPv6 {
			t.Errorf("%+v, want %+v", x, want)
		}
	}
}

func TestWireGuardValid(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*Document, *WireGuard)
		issue  string
	}{
		"valid":          {func(*Document, *WireGuard) {}, ""},
		"no public name": {func(_ *Document, x *WireGuard) { x.PublicHost = "" }, "public_host"},
		"pool of OpenVPN": {func(d *Document, x *WireGuard) {
			v := get[VPN](d, "vpn")
			v.Enabled, v.PublicHost = true, "a"
			x.PoolIPv4 = v.PoolIPv4
		}, "pool_ipv4"},
		"port of OpenVPN": {func(d *Document, x *WireGuard) {
			v := get[VPN](d, "vpn")
			v.Enabled, v.PublicHost = true, "a"
			x.Port = v.Port
		}, "port"},
		"that is off": {func(d *Document, x *WireGuard) {
			x.Port, x.PoolIPv4 = get[VPN](d, "vpn").Port, get[VPN](d, "vpn").PoolIPv4
		}, ""},
		"a pool of no size": {func(_ *Document, x *WireGuard) { x.PoolIPv4 = Pool{}.PoolIPv4 }, "pool_ipv4"},
	} {
		d := NewDocument()
		console := get[Console](d, "console")
		console.Networks, console.AllowAny = []ID{Any}, true
		x := get[WireGuard](d, "wireguard")
		x.Enabled, x.PublicHost = true, "vpn.example"
		c.change(d, x)
		err := d.Validate()
		issues, _ := err.(Issues)
		if (err == nil) != (c.issue == "") || err != nil && !strings.Contains(issues[0].Field, c.issue) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
