package agent

import (
	"errors"
	"net/netip"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"go-astaro/internal/model"
)

func TestCaptureFilter(t *testing.T) {
	links := []Link{{Name: "eth0"}, {Name: "eth0.10", Card: "eth0", Tag: 10}}
	net := netip.MustParsePrefix
	for _, c := range []struct {
		want    Capture
		carries bool
		filter  string // or the field that is refused
	}{
		{Capture{Device: "eth0"}, true, ""},
		{Capture{Device: "eth0", Hosts: []netip.Prefix{net("10.0.0.5/32"), net("2001:db8::1/64")}}, false, "net 10.0.0.5/32 and net 2001:db8::/64"},
		{Capture{Device: "eth0", Protocol: "tcp", Port: 443, Except: []uint16{4444, 22}}, false, "tcp and port 443 and not tcp port 4444 and not tcp port 22"},
		{Capture{Device: "eth0", Protocol: "icmp"}, true, "((icmp or icmp6)) or (vlan and ((icmp or icmp6)))"},
		{Capture{Device: "eth0", Port: 53}, false, "port 53"},
		{Capture{Device: "eth1"}, false, "!device"},
		{Capture{Device: "-w /etc/passwd"}, false, "!device"},
		{Capture{Device: "eth0", Hosts: make([]netip.Prefix, 1)}, false, "!hosts"},
		{Capture{Device: "eth0", Hosts: []netip.Prefix{net("10.0.0.5/32"), net("10.0.0.6/32"), net("10.0.0.7/32")}}, false, "!hosts"},
		{Capture{Device: "eth0", Protocol: "tcp or udp"}, false, "!protocol"},
		{Capture{Device: "eth0", Protocol: "esp", Port: 1}, false, "!port"},
		{Capture{Device: "eth0", Seconds: 601}, false, "!seconds"},
		{Capture{Device: "eth0", Seconds: -1}, false, "!seconds"},
	} {
		if c.want.Seconds == 0 {
			c.want.Seconds = 600
		}
		err := c.want.validate(links)
		if field, refused := strings.CutPrefix(c.filter, "!"); refused {
			var issues model.Issues
			if !errors.As(err, &issues) || issues[0].Field != field {
				t.Errorf("%+v: %v", c.want, err)
			}
		} else if got := c.want.filter(c.carries); err != nil || got != c.filter {
			t.Errorf("%+v: %q %v, want %q", c.want, got, err, c.filter)
		}
	}
}

func TestCapture(t *testing.T) {
	dir := t.TempDir()
	left := dir + "/capture.pcap"
	if err := os.WriteFile(left, []byte("of an agent that was killed"), 0o600); err != nil {
		t.Fatal(err)
	}
	synctest.Test(t, func(t *testing.T) {
		m := &machine{links: []Link{{Name: "eth0"}, {Name: "eth0.10", Card: "eth0"}}}
		c := newCaptures(m, dir)
		if _, err := os.Stat(left); err == nil {
			t.Error("what an agent left is still there")
		}
		want := Capture{Device: "eth0", Port: 443, Seconds: 60}
		if _, err := c.start(want); err != nil {
			t.Fatal(err)
		}
		if _, err := c.start(want); err != ErrCapturing {
			t.Error("two at a time: ", err)
		}
		time.Sleep(10*time.Second + time.Millisecond)
		st, err := c.end()
		if err != nil || st.Reason != "stopped" || st.Running || st.Dropped != 3 || st.Size != 1100 {
			t.Errorf("%+v %v", st, err)
		}
		if m.asked != "eth0 128 (port 443) or (vlan and (port 443))" {
			t.Error(m.asked)
		}
		if info, err := os.Stat(left); err != nil || info.Size() != 1100 || info.Mode().Perm() != 0o600 {
			t.Error(info, err)
		}
		if _, err := c.end(); err != ErrNoCapture {
			t.Error(err)
		}

		want.Whole = true
		first, err := c.start(want)
		time.Sleep(62 * time.Second)
		if st = c.status(); err != nil || st.ID != first.ID || st.Reason != "time" || m.asked[:6] != "eth0 0" {
			t.Errorf("%+v %v %s", st, err, m.asked)
		}
		c.most = 500
		_, err = c.start(want)
		time.Sleep(10 * time.Second)
		if st = c.status(); err != nil || st.Reason != "size" || st.Size != 500 {
			t.Errorf("%+v %v", st, err)
		}
		m.fail = "capture"
		_, err = c.start(want)
		time.Sleep(time.Second)
		if st = c.status(); err != nil || st.Reason != "failed" || st.Problem == "" {
			t.Errorf("%+v %v", st, err)
		}
		time.Sleep(captureKept + time.Second)
		if _, err := os.Stat(left); err == nil || c.status().ID != 0 {
			t.Error("a day later it is still there")
		}
	})
}
