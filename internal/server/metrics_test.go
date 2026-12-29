package server

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"brickgate/internal/agent"
	"brickgate/internal/service"
)

// full is a measure with every metric, and with names that need care.
func full() service.Load {
	return service.Load{At: 1798556645250, Hostname: "fw.example", System: "Debian GNU/Linux 13.8 (trixie)", Uptime: 3600.5, CPU: 12.5, Memory: [2]uint64{1 << 30, 4 << 30}, Disk: [2]uint64{5e9, 20e9},
		Links:    []service.Rate{{Link: agent.Link{Name: "eth0", Carrier: true, Received: 1 << 60, Sent: 7}}, {Link: agent.Link{Name: "eth1"}}},
		Uplinks:  []agent.Uplink{{ID: "wan", Device: "eth0", IPv4: &agent.UplinkFamily{Works: true}, IPv6: &agent.UplinkFamily{}}},
		Features: []service.Feature{{Name: "Packet filter", State: "active"}, {Name: "OpenVPN", State: "off"}, {Name: "Site-to-site VPN", State: "failed", Problem: "no"}},
		Warnings: []service.Warning{{Message: "secret text"}, {Message: "b", Urgent: true}, {Message: "c"}}, Clients: 3,
		Agent: &service.FromAgent{Allowed: 1300, Blocked: 90, Tunnels: []service.TunnelState{{ID: "s1", Name: "São \"Paulo\" \\ 1\n2", Up: true}, {ID: "s2", Name: "Rio"}}}}
}

func TestExposition(t *testing.T) {
	const want = `brickgate_info{version="1.2",hostname="fw.example",system="Debian GNU/Linux 13.8 (trixie)"} 1
brickgate_measured_timestamp_seconds 1798556645.25
brickgate_uptime_seconds 3600.5
brickgate_cpu_usage_ratio 0.125
brickgate_memory_used_bytes 1073741824
brickgate_memory_size_bytes 4294967296
brickgate_disk_used_bytes 5000000000
brickgate_disk_size_bytes 20000000000
brickgate_warnings{urgent="true"} 1
brickgate_warnings{urgent="false"} 2
brickgate_service_up{service="Packet filter"} 1
brickgate_service_up{service="Site-to-site VPN"} 0
brickgate_agent_up 1
brickgate_packets_total{action="allowed"} 1300
brickgate_packets_total{action="blocked"} 90
brickgate_interface_receive_bytes_total{device="eth0"} 1152921504606847000
brickgate_interface_receive_bytes_total{device="eth1"} 0
brickgate_interface_transmit_bytes_total{device="eth0"} 7
brickgate_interface_transmit_bytes_total{device="eth1"} 0
brickgate_interface_up{device="eth0"} 1
brickgate_interface_up{device="eth1"} 0
brickgate_tunnel_up{id="s1",name="São \"Paulo\" \\ 1\n2"} 1
brickgate_tunnel_up{id="s2",name="Rio"} 0
brickgate_uplink_up{id="wan",device="eth0",family="ipv4"} 1
brickgate_uplink_up{id="wan",device="eth0",family="ipv6"} 0
brickgate_vpn_clients 3
`
	text := exposition(full(), "1.2")
	if got := regexp.MustCompile(`(?m)^#.*\n`).ReplaceAllString(text, ""); got != want {
		t.Errorf("%s", got)
	}
	names := func(s, pattern string) []string {
		var out []string
		for _, m := range regexp.MustCompile(pattern).FindAllStringSubmatch(s, -1) {
			out = append(out, m[1])
		}
		slices.Sort(out)
		return slices.Compact(out)
	}
	guide, err := os.ReadFile("../../docs/prometheus.md")
	if err != nil {
		t.Fatal(err)
	}
	served := names(text, `(?m)^# TYPE (\S+)`)
	if told := names(string(guide), "(?m)^\\| `(brickgate_\\w+)"); !slices.Equal(told, served) {
		t.Errorf("docs/prometheus.md lists\n%v\nand the answer has\n%v", told, served)
	}

	l := full()
	l.Agent = nil
	if text := exposition(l, "1.2"); !strings.Contains(text, "brickgate_agent_up 0") || !strings.Contains(text, "brickgate_disk_size_bytes 2") || regexp.MustCompile("interface|packets|tunnel|uplink|clients").MatchString(text) {
		t.Errorf("without the agent:\n%s", text)
	}
}

func TestMetrics(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := console(t)
		d := &double{traffic: agent.Traffic{Allowed: 1000, Blocked: 50}}
		c.s.Agent, c.s.Now = d, time.Now
		if err := c.s.Start(); err != nil {
			t.Fatal(err)
		}
		c.signIn("ana", password, 200)
		_, secret := c.token(`{"name":"prometheus","account_id":1,"enabled":true,"networks":["192.0.2.9"]}`)
		p := c.with(secret)
		p.want(503, "GET", "/api/metrics", "")
		go c.s.Monitor(t.Context())
		time.Sleep(6 * time.Second)
		has := func(line string) {
			t.Helper()
			if out := p.want(200, "GET", "/api/metrics", "").Body.String(); !strings.Contains(out, line+"\n") {
				t.Errorf("no %s in\n%s", line, out)
			}
		}
		w := p.want(200, "GET", "/api/metrics", "")
		if got := w.Header().Get("Content-Type"); got != "text/plain; version=0.0.4; charset=utf-8" {
			t.Error(got)
		}
		has(`brickgate_packets_total{action="allowed"} 1000`)
		d.traffic = agent.Traffic{Allowed: 1300, Blocked: 90}
		for range 100 { // the same measure, and the agent is not asked
			if out := p.want(200, "GET", "/api/metrics", "").Body.String(); out != w.Body.String() {
				t.Fatal(out)
			}
		}
		time.Sleep(25 * time.Hour) // over midnight
		has(`brickgate_packets_total{action="allowed"} 1300`)
		if out := p.want(200, "GET", "/api/status", "").Body.String(); strings.Contains(out, "Agent") || strings.Contains(out, "Tunnels") {
			t.Errorf("the status has more than before: %s", out)
		}
		d.err = agent.ErrAbsent
		time.Sleep(10 * time.Second)
		has("brickgate_agent_up 0")

		// who may read it
		p.from = "192.0.2.10"
		p.want(401, "GET", "/api/metrics", "")
		(&client{t: t, h: c.h, s: c.s, now: c.now, from: c.from}).want(401, "GET", "/api/metrics", "")
		c.signIn("aldo", password, 200) // an auditor
		c.want(200, "GET", "/api/metrics", "")
	})
}
