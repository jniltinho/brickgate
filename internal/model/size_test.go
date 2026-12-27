package model

import (
	"fmt"
	"net/netip"
	"testing"
	"time"
)

// The size target of the design: 5000 definitions and 1000 rules are validated and copied while someone waits for a form.
func TestSize(t *testing.T) {
	d := office(t)
	for i := range 5000 {
		id := ID(fmt.Sprintf("h%d", i))
		d.Objects = append(d.Objects, obj(id, "host", string(id), &Host{IPv4: netip.AddrFrom4([4]byte{172, 16, byte(i >> 8), byte(i)})}))
	}
	for i := range 20 {
		d.Objects = append(d.Objects, obj(ID(fmt.Sprintf("v%d", i)), "interface", fmt.Sprintf("VLAN %d", i), &Interface{Device: "eth2", VLAN: uint16(i + 1), Enabled: true,
			IPv4: Addressing{Mode: ModeStatic, Address: netip.PrefixFrom(netip.AddrFrom4([4]byte{10, 100, byte(i), 1}), 24)}}))
	}
	for i := range 1000 {
		d.Objects = append(d.Objects, obj(ID(fmt.Sprintf("rule%d", i)), "rule", "", &Rule{Sources: []ID{ID(fmt.Sprintf("h%d", i))}, Services: []ID{"svc:http"}, Destinations: []ID{Any}, Action: "allow", Enabled: true}))
	}
	start := time.Now()
	if err := d.Validate(); err != nil {
		t.Fatal(err)
	}
	validated := time.Since(start)
	d.Clone()
	total := time.Since(start)
	t.Logf("validation %v, copy %v", validated, total-validated)
	if total > 2*time.Second {
		t.Errorf("validation and copy took %v", total)
	}
}
