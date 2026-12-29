package server

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/labstack/echo/v5"

	"brickgate/internal/service"
)

// metrics answers with the last measure in the text format of Prometheus. It asks the agent nothing.
func (a *api) metrics(c *echo.Context) error {
	l := a.s.Load()
	if l.At == 0 {
		return refusal{503, "nothing was measured yet"}
	}
	return c.Blob(200, "text/plain; version=0.0.4; charset=utf-8", []byte(exposition(l, a.s.Machine.Version)))
}

var labelEscapes = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)

// exposition writes the metrics. What only the agent knows is absent without it: a zero would be a counter that began again.
func exposition(l service.Load, version string) string {
	var out strings.Builder
	family := func(name, kind, help string) func(value float64, labels ...string) {
		told := false
		return func(value float64, labels ...string) {
			if !told {
				told = true
				fmt.Fprintf(&out, "# HELP brickgate_%s %s\n# TYPE brickgate_%s %s\n", name, help, name, kind)
			}
			out.WriteString("brickgate_" + name)
			for i := 0; i < len(labels); i += 2 {
				fmt.Fprintf(&out, `%s%s="%s"`, map[bool]string{true: "{", false: ","}[i == 0], labels[i], labelEscapes.Replace(strings.ToValidUTF8(labels[i+1], "?")))
			}
			if len(labels) > 0 {
				out.WriteByte('}')
			}
			out.WriteString(" " + strconv.FormatFloat(value, 'f', -1, 64) + "\n")
		}
	}
	bit := func(b bool) float64 {
		if b {
			return 1
		}
		return 0
	}

	family("info", "gauge", "Version, name and operating system of this firewall.")(1, "version", version, "hostname", l.Hostname, "system", l.System)
	family("measured_timestamp_seconds", "gauge", "When these values were measured.")(float64(l.At) / 1000)
	family("uptime_seconds", "gauge", "Time since the machine started.")(l.Uptime)
	family("cpu_usage_ratio", "gauge", "Use of the processors in the last seconds, from 0 to 1.")(l.CPU / 100)
	family("memory_used_bytes", "gauge", "Memory in use.")(float64(l.Memory[0]))
	family("memory_size_bytes", "gauge", "Memory of the machine.")(float64(l.Memory[1]))
	family("disk_used_bytes", "gauge", "Used space of the disk with the configuration.")(float64(l.Disk[0]))
	family("disk_size_bytes", "gauge", "Size of the disk with the configuration.")(float64(l.Disk[1]))
	urgent := 0
	for _, w := range l.Warnings {
		if w.Urgent {
			urgent++
		}
	}
	warnings := family("warnings", "gauge", "Warnings on the dashboard.")
	warnings(float64(urgent), "urgent", "true")
	warnings(float64(len(l.Warnings)-urgent), "urgent", "false")
	up := family("service_up", "gauge", "Whether a part of the firewall that is on works.")
	for _, f := range l.Features {
		if f.State != "off" {
			up(bit(f.State == "active"), "service", f.Name)
		}
	}
	family("agent_up", "gauge", "Whether the agent, which knows the packet filter and the network, answers.")(bit(l.Agent != nil))
	if l.Agent == nil {
		return out.String()
	}

	packets := family("packets_total", "counter", "Packets that the packet filter decided.")
	packets(float64(l.Agent.Allowed), "action", "allowed")
	packets(float64(l.Agent.Blocked), "action", "blocked")
	// each family in one piece, as the format asks
	in := family("interface_receive_bytes_total", "counter", "Bytes that a network device received.")
	for _, x := range l.Links {
		in(float64(x.Received), "device", x.Name)
	}
	sent := family("interface_transmit_bytes_total", "counter", "Bytes that a network device sent.")
	for _, x := range l.Links {
		sent(float64(x.Sent), "device", x.Name)
	}
	carrier := family("interface_up", "gauge", "Whether a network device has a carrier.")
	for _, x := range l.Links {
		carrier(bit(x.Carrier), "device", x.Name)
	}
	tunnel := family("tunnel_up", "gauge", "Whether a tunnel to another office is up with all its networks.")
	for _, x := range l.Agent.Tunnels {
		tunnel(bit(x.Up), "id", string(x.ID), "name", x.Name)
	}
	uplink := family("uplink_up", "gauge", "Whether an uplink reaches the Internet.")
	for _, x := range l.Uplinks {
		if x.IPv4 != nil {
			uplink(bit(x.IPv4.Works), "id", string(x.ID), "device", x.Device, "family", "ipv4")
		}
		if x.IPv6 != nil {
			uplink(bit(x.IPv6.Works), "id", string(x.ID), "device", x.Device, "family", "ipv6")
		}
	}
	family("vpn_clients", "gauge", "Clients connected by OpenVPN, as on the dashboard.")(float64(l.Clients))
	return out.String()
}
