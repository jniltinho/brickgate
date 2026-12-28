package server

import (
	"net/netip"

	"github.com/labstack/echo/v5"

	"go-astaro/internal/model"
	"go-astaro/internal/ntopng"
)

func (a *api) usage(c *echo.Context) error {
	st, err := a.s.Usage()
	if err != nil {
		return err
	}
	return c.JSON(200, st)
}

func (a *api) usageNow(c *echo.Context) error {
	n, err := a.s.UsageNow(model.ID(c.Param("interface")))
	if err != nil {
		return err
	}
	return c.JSON(200, n)
}

// usageHost reads the address of one host; empty is any. The look at it is in the access log before the answer.
func (a *api) usageHost(c *echo.Context, text string) (netip.Addr, error) {
	if text == "" {
		return netip.Addr{}, nil
	}
	h, err := netip.ParseAddr(text)
	if err != nil || h.Zone() != "" {
		return h, refusal{400, "not a valid address"}
	}
	h = h.Unmap()
	return h, a.s.LookAt(who(c), source(c), h)
}

func usageApplication(c *echo.Context) (string, error) {
	name := c.QueryParam("application")
	if len(name) > 100 {
		return "", refusal{400, "not a valid application"}
	}
	return name, nil
}

func (a *api) usageFlows(c *echo.Context) error {
	f := ntopng.Filter{Direction: c.QueryParam("direction")}
	if _, ok := ntopng.Directions[f.Direction]; !ok && f.Direction != "" {
		return refusal{400, "not a valid direction"}
	}
	var err error
	if f.Application, err = usageApplication(c); err != nil {
		return err
	}
	if f.Host, err = a.usageHost(c, c.QueryParam("host")); err != nil {
		return err
	}
	x, err := a.s.UsageFlows(c.Request().Context(), model.ID(c.Param("interface")), f)
	if err != nil {
		return err
	}
	return c.JSON(200, x)
}

func (a *api) usageOne(c *echo.Context) error {
	h, err := a.usageHost(c, c.Param("address"))
	if err != nil {
		return err
	}
	x, err := a.s.UsageOne(c.Request().Context(), model.ID(c.Param("interface")), h)
	if err != nil {
		return err
	}
	return c.JSON(200, x)
}

func (a *api) usageHistory(c *echo.Context) error {
	name, err := usageApplication(c)
	if err != nil {
		return err
	}
	h, err := a.usageHost(c, c.QueryParam("host"))
	if err != nil {
		return err
	}
	x, err := a.s.UsageHistory(model.ID(c.Param("interface")), c.QueryParam("from"), c.QueryParam("to"), h, name)
	if err != nil {
		return err
	}
	return c.JSON(200, x)
}

func (a *api) forgetUsage(c *echo.Context) error {
	h, err := netip.ParseAddr(c.Param("address"))
	if err != nil || h.Zone() != "" {
		return refusal{400, "not a valid address"}
	}
	if err := a.s.ForgetUsage(h.Unmap()); err != nil {
		return err
	}
	a.s.Record(who(c), source(c), "delete the network usage of "+h.Unmap().String(), "accepted")
	return c.NoContent(204)
}
