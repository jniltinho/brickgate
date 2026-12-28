package agent

import (
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"brickgate/internal/model"
)

// serving is a firewall that gives addresses, names and time to its LAN.
func serving(t *testing.T) *model.Document {
	d := document(t, "10.0.0.0/24")
	d.Objects = append(d.Objects,
		model.Object{ID: "lan", Kind: "interface", Name: "LAN", Data: &model.Interface{Device: "lan0", Enabled: true,
			IPv4: model.Addressing{Mode: model.ModeStatic, Address: netip.MustParsePrefix("10.0.0.1/24")}, IPv6: model.Addressing{Mode: model.ModeOff}}},
		model.Object{ID: "pool", Kind: "dhcp_server", Name: "Pool", Data: &model.DHCPServer{Interface: "lan", From: netip.MustParseAddr("10.0.0.100"),
			To: netip.MustParseAddr("10.0.0.110"), Lease: 3600, Enabled: true}})
	d.Index()["dns"].Data.(*model.DNS).Networks = []model.ID{"admins"}
	d.Index()["ntp"].Data.(*model.NTP).Networks = []model.ID{"admins"}
	return d
}

func TestServices(t *testing.T) {
	m := &machine{addresses: map[string][]netip.Prefix{"lan0": {netip.MustParsePrefix("10.0.0.1/24")}}}
	a, err := New(m, t.TempDir(), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	first := serving(t)
	if _, err := a.Apply(1, first); err != nil {
		t.Fatal(err)
	}
	good, rules := m.services, m.loaded
	for _, want := range []string{good.DNS + "\x00access-control: 10.0.0.0/24 allow", good.DHCP + "\x0010.0.0.100 - 10.0.0.110", good.Time + "\x00allow 10.0.0.0/24",
		rules + "\x00ip saddr 10.0.0.0-10.0.0.255 udp dport 53 accept", rules + "\x00ip saddr 10.0.0.0-10.0.0.255 udp dport 123 accept"} {
		if text, part, _ := strings.Cut(want, "\x00"); !strings.Contains(text, part) {
			t.Errorf("%q is missing in\n%s", part, text)
		}
	}

	// one that refuses its configuration takes the whole change with it
	next := first.Clone()
	next.Index()["dns"].Data.(*model.DNS).DNSSEC = true
	m.fail = "services"
	if st, err := a.Apply(2, next); !errors.Is(err, errBroken) || st.Revision != 1 || m.services != good || m.loaded != rules {
		t.Errorf("after a refusal: %+v, %v", st, err)
	}

	// an address that somebody else holds is not given to a host
	m.leases = []Lease{{Address: netip.MustParseAddr("10.0.0.105"), MAC: "02:00:00:00:00:09", Name: "visitor", Until: time.Date(2030, 1, 2, 3, 4, 0, 0, time.UTC)}}
	host := func(mac string) *model.Document {
		d := first.Clone()
		d.Index()["system"].Data.(*model.System).TimeZone = "UTC"
		d.Objects = append(d.Objects, model.Object{ID: "pc", Kind: "host", Name: "PC", Data: &model.Host{IPv4: netip.MustParseAddr("10.0.0.105"), DHCP: "pool", MACs: []string{mac}}})
		return d
	}
	if _, err := a.Apply(2, host("02:00:00:00:00:01")); err == nil || !strings.Contains(err.Error(), "visitor has this address until 2030-01-02 03:04") {
		t.Errorf("a leased address: %v", err)
	}
	if _, err := a.Apply(2, host("02:00:00:00:00:09")); err != nil {
		t.Errorf("the host that holds it: %v", err)
	}
}

func TestLeases(t *testing.T) {
	name := filepath.Join(t.TempDir(), "leases.csv")
	write := func(ending, text string) {
		t.Helper()
		if err := os.WriteFile(name+ending, []byte("address,hwaddr,client_id,valid_lifetime,expire,subnet_id,fqdn_fwd,fqdn_rev,hostname,state,user_context,pool_id\n"+text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(".2", "10.0.0.1,02:00:00:00:00:01,,3600,5000,1,0,0,old,0,,0\n10.0.0.4,02:00:00:00:00:04,,3600,5000,1,0,0,four,0,,0\n")
	write("", "10.0.0.1,02:00:00:00:00:01,,3600,9000,1,0,0,one.,0,,0\n"+ // renewed
		"10.0.0.2,02:00:00:00:00:02,,3600,900,1,0,0,two,0,,0\n"+ // over
		"10.0.0.3,02:00:00:00:00:03,,3600,9000,1,0,0,three,0,,0\n10.0.0.3,02:00:00:00:00:03,,0,1000,1,0,0,three,0,,0\n"+ // given back
		"10.0.0.5,02:00:00:00:0")
	got, err := leases(name, time.Unix(1000, 0))
	if err != nil || len(got) != 2 || got[0].Name != "one" || got[0].Until.Unix() != 9000 || got[1].Name != "four" {
		t.Errorf("%+v, %v", got, err)
	}
	if none, err := leases(name+"x", time.Now()); err != nil || none == nil || len(none) != 0 {
		t.Errorf("without a file: %v, %v", none, err)
	}
}

// Kea renames its files while it cleans them up; a lease must never be missing meanwhile.
func TestLeasesWhileCleaning(t *testing.T) {
	name := filepath.Join(t.TempDir(), "leases.csv")
	head := "address,hwaddr,client_id,valid_lifetime,expire,subnet_id,fqdn_fwd,fqdn_rev,hostname,state,user_context,pool_id\n"
	lease := head + "10.0.0.1,02:00:00:00:00:01,,3600,9000,1,0,0,one,0,,0\n"
	if err := os.WriteFile(name, []byte(lease), 0o600); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		var failed error
		for range 150 {
			failed = errors.Join(failed, os.Rename(name, name+".1"), os.WriteFile(name, []byte(head), 0o600), os.WriteFile(name+".output", []byte(lease), 0o600),
				os.Rename(name+".output", name+".completed"), os.Remove(name+".1"))
			_ = os.Remove(name + ".2") // there is none the first time
			failed = errors.Join(failed, os.Rename(name+".completed", name+".2"))
			time.Sleep(time.Millisecond)
			failed = errors.Join(failed, os.WriteFile(name+".new", []byte(lease), 0o600), os.Rename(name+".new", name))
		}
		done <- failed
	}()
	for {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
			return
		default:
		}
		if got, err := leases(name, time.Unix(1000, 0)); err != nil || len(got) != 1 {
			t.Fatalf("%v, %v", got, err)
		}
	}
}
