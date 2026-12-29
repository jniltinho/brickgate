package server

import (
	"net/netip"
	"strconv"
	"strings"

	"github.com/labstack/echo/v5"

	"brickgate/internal/fwlog"
)

// searchLog answers with entries of the firewall log, the newest first.
func (a *api) searchLog(c *echo.Context) error {
	f := fwlog.Filter{Action: c.QueryParam("action"), Rule: c.QueryParam("rule"), Words: strings.Fields(c.QueryParam("text"))}
	bad := refusal{400, "the search is not valid"}
	for name, to := range map[string]*int64{"from": &f.From, "to": &f.To} {
		if v := c.QueryParam(name); v != "" {
			var err error
			if *to, err = strconv.ParseInt(v, 10, 64); err != nil {
				return bad
			}
		}
	}
	if v := c.QueryParam("port"); v != "" {
		n, err := strconv.ParseUint(v, 10, 16)
		if err != nil || n == 0 {
			return refusal{400, "not a valid port"}
		}
		f.Port = uint16(n)
	}
	if v := strings.TrimSpace(c.QueryParam("address")); v != "" {
		p, err := netip.ParsePrefix(v)
		if one, e := netip.ParseAddr(v); e == nil {
			p, err = one.Prefix(one.BitLen())
		}
		if err != nil {
			return refusal{400, "not a valid address or network"}
		}
		f.Address = p.Masked()
	}
	page, err := fwlog.Search(a.s.Machine.LogDir, f, c.QueryParam("before"), 100)
	if err == fwlog.ErrPlace {
		return bad
	}
	if err != nil {
		return err
	}
	return c.JSON(200, page)
}

// followLog answers with what was written after a place; the console asks every second.
func (a *api) followLog(c *echo.Context) error {
	page, err := fwlog.Follow(a.s.Machine.LogDir, c.QueryParam("after"))
	if err == fwlog.ErrPlace {
		return refusal{400, "the search is not valid"}
	}
	if err != nil {
		return err
	}
	return c.JSON(200, page)
}

func (a *api) status(c *echo.Context) error { return c.JSON(200, a.s.Load()) }

func (a *api) chart(c *echo.Context) error {
	x, err := a.s.Chart(c.Param("period"))
	if err != nil {
		return err
	}
	return c.JSON(200, x)
}

func (a *api) testRemoteLog(c *echo.Context) error {
	if err := a.s.TestRemoteLog(c.Request().Context()); err != nil {
		return err
	}
	a.record(c, "test message to the log server", "sent")
	return c.NoContent(204)
}
