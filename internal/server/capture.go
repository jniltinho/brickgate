package server

import (
	"fmt"
	"io"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"go-astaro/internal/agent"
	"go-astaro/internal/model"
	"go-astaro/internal/pcap"
	"go-astaro/internal/service"
)

func (a *api) capture(c *echo.Context) error {
	if a.s.Agent == nil {
		return c.JSON(200, agent.CaptureStatus{})
	}
	st, err := a.s.Agent.Captured()
	if err != nil {
		return err
	}
	return c.JSON(200, st)
}

func (a *api) startCapture(c *echo.Context) error {
	var in struct {
		Device   string   `json:"device"`
		Hosts    []string `json:"hosts"`
		Protocol string   `json:"protocol"`
		Port     uint16   `json:"port"`
		Whole    bool     `json:"whole"`
		Console  bool     `json:"console"` // also the packets of the console itself
		Minutes  int      `json:"minutes"`
	}
	if err := read(c, &in); err != nil {
		return err
	}
	if in.Minutes < 1 || in.Minutes > 10 {
		return model.Issues{{Field: "minutes", Message: "from 1 to 10 minutes"}}
	}
	want := agent.Capture{Device: in.Device, Protocol: in.Protocol, Port: in.Port, Whole: in.Whole, Seconds: in.Minutes * 60}
	for _, text := range in.Hosts {
		p, err := netip.ParsePrefix(text)
		if one, e := netip.ParseAddr(text); e == nil && one.Zone() == "" {
			p, err = one.Prefix(one.BitLen())
		}
		if err != nil {
			return model.Issues{{Field: "hosts", Message: "not a valid address or network"}}
		}
		want.Hosts = append(want.Hosts, p.Masked())
	}
	if a.s.Agent == nil {
		return service.ErrNoAgent
	}
	if !in.Console {
		d, _, err := a.s.Store.Current()
		if err != nil {
			return err
		}
		if x, ok := d.Index()["console"]; ok && x.Data.(*model.Console).Port != in.Port {
			want.Except = []uint16{x.Data.(*model.Console).Port}
		}
	}
	st, err := a.s.Agent.StartCapture(want)
	if err != nil {
		return err
	}
	a.s.Record(who(c), source(c), "capture", strings.Join(strings.Fields(fmt.Sprintf("started on %s: %s %s port %d, whole packets %v",
		in.Device, strings.Join(in.Hosts, " "), in.Protocol, in.Port, in.Whole)), " "))
	return c.JSON(200, st)
}

func (a *api) stopCapture(c *echo.Context) error {
	if a.s.Agent == nil {
		return service.ErrNoAgent
	}
	st, err := a.s.Agent.StopCapture()
	if err != nil {
		return err
	}
	a.s.Record(who(c), source(c), "capture", "stopped")
	return c.JSON(200, st)
}

// The part of the file that one question reads: more than the largest packet.
const captureStep = 512 << 10

// packets answers with those after a place, for a page that asks again and again. Those of another capture than the
// one it knows are given from the first.
func (a *api) packets(c *echo.Context) error {
	if a.s.Agent == nil {
		return service.ErrNoAgent
	}
	id, _ := strconv.ParseInt(c.QueryParam("id"), 10, 64)
	after, _ := strconv.ParseInt(c.QueryParam("after"), 10, 64)
	out := struct {
		Status  agent.CaptureStatus `json:"status"`
		Packets []pcap.Packet       `json:"packets"`
		Next    int64               `json:"next"`
		More    bool                `json:"more"`
	}{Packets: []pcap.Packet{}}
	var err error
	if out.Status, err = a.s.Agent.Captured(); err != nil {
		return err
	}
	if out.Status.Size < pcap.Header {
		return c.JSON(200, out)
	}
	if id != out.Status.ID || after < pcap.Header {
		after = pcap.Header
	}
	part := func(from, to int64) ([]byte, error) {
		r, _, err := a.s.Agent.CaptureFile(from, to)
		if err != nil {
			return nil, err
		}
		defer r.Close()
		return io.ReadAll(io.LimitReader(r, to-from))
	}
	head, err := part(0, pcap.Header)
	if err != nil {
		return err
	}
	link, err := pcap.Link(head)
	if err != nil {
		return refusal{409, err.Error()}
	}
	out.Next = after
	if after < out.Status.Size {
		b, err := part(after, min(after+captureStep, out.Status.Size))
		if err != nil {
			return err
		}
		var used int
		if out.Packets, used, err = pcap.Read(b, link); err != nil {
			return refusal{409, err.Error()}
		}
		out.Next += int64(used)
		out.More = used > 0 && out.Status.Size-out.Next > captureStep/8
	}
	return c.JSON(200, out)
}

func (a *api) captureFile(c *echo.Context) error {
	if a.s.Agent == nil {
		return service.ErrNoAgent
	}
	st, err := a.s.Agent.Captured()
	if err != nil {
		return err
	}
	r, size, err := a.s.Agent.CaptureFile(0, 0)
	if err != nil {
		return err
	}
	defer r.Close()
	a.s.Record(who(c), source(c), "capture", "downloaded that of "+st.Started.Format(time.DateTime)+" on "+st.Capture.Device)
	h := c.Response().Header()
	h.Set("Content-Disposition", `attachment; filename="capture-`+st.Started.UTC().Format("20060102-150405")+`.pcap"`)
	h.Set("Content-Length", strconv.FormatInt(size, 10))
	return c.Stream(200, "application/vnd.tcpdump.pcap", r)
}
