package server

import (
	"encoding/binary"
	"encoding/json"
	"strings"
	"testing"
)

func TestCapture(t *testing.T) {
	c := console(t)
	d := &double{}
	c.s.Agent = d
	c.signIn("ana", password, 200)
	for body, code := range map[string]int{
		`{"device":"eth0","minutes":1,"hosts":["10.0.0.5; reboot"]}`: 422,
		`{"device":"eth0","minutes":1,"hosts":["fe80::1%eth0"]}`:     422,
		`{"device":"eth0","minutes":11}`:                             422,
		`{"device":"eth0","minutes":1,"port":70000}`:                 400,
		`{"device":"eth0","minutes":1,"filter":"tcp"}`:               400,
	} {
		c.want(code, "POST", "/api/capture", body)
	}
	if d.capture != nil {
		t.Fatal("a refused request reached the agent")
	}
	c.want(200, "POST", "/api/capture", `{"device":"eth0","minutes":2,"hosts":["10.0.0.5","2001:db8::/32"],"protocol":"tcp","port":443}`)
	if g := d.capture; g.Hosts[0].String() != "10.0.0.5/32" || g.Hosts[1].Bits() != 32 || len(g.Except) != 1 || g.Except[0] != 4444 || g.Seconds != 120 || g.Whole {
		t.Errorf("%+v", g)
	}

	// two packets of a device without a header of its own, of which the second is still being written
	b := binary.LittleEndian.AppendUint32(nil, 0xa1b2c3d4)
	b = binary.LittleEndian.AppendUint32(append(b, make([]byte, 16)...), 101)
	packet := binary.LittleEndian.AppendUint32(make([]byte, 8), 20)
	packet = append(binary.LittleEndian.AppendUint32(packet, 60), 0x45, 0, 0, 60, 0, 0, 0, 0, 64, 50, 0, 0, 10, 0, 0, 5, 203, 0, 113, 2)
	d.file = string(b) + string(packet) + string(packet[:30])
	ask := func(query string) (out struct {
		Packets []struct{ Protocol, Source string }
		Next    int64
	}) {
		t.Helper()
		if err := json.Unmarshal(c.want(200, "GET", "/api/capture/packets"+query, "").Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return
	}
	first := ask("")
	if len(first.Packets) != 1 || first.Packets[0].Protocol != "esp" || first.Packets[0].Source != "10.0.0.5" || first.Next != 60 {
		t.Errorf("%+v", first)
	}
	d.file = string(b) + string(packet) + string(packet)
	if next := ask("?id=7&after=60"); len(next.Packets) != 1 || next.Next != 96 {
		t.Errorf("%+v", next)
	}
	if again := ask("?id=6&after=60"); len(again.Packets) != 2 {
		t.Errorf("the place of another capture was believed: %+v", again)
	}
	w := c.want(200, "GET", "/api/capture/file", "")
	if w.Body.String() != d.file || !strings.Contains(w.Header().Get("Content-Disposition"), ".pcap") {
		t.Error(w.Header(), w.Body.Len())
	}
	events, _ := c.s.Store.Events(10)
	if len(events) < 2 || !strings.Contains(events[0].Result, "downloaded") || !strings.Contains(events[1].Result, "started on eth0: 10.0.0.5 2001:db8::/32 tcp port 443") {
		t.Errorf("%+v", events)
	}
	// an auditor asks for none of it
	c.signIn("aldo", password, 200)
	for _, x := range [][2]string{{"POST", ""}, {"GET", ""}, {"GET", "/packets"}, {"GET", "/file"}} {
		c.want(403, x[0], "/api/capture"+x[1], "{}")
	}
}
