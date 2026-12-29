package server

import (
	"strconv"

	"github.com/labstack/echo/v5"

	"brickgate/internal/store"
)

func (a *api) ips(c *echo.Context) error {
	st, err := a.s.IPS()
	if err != nil {
		return err
	}
	return c.JSON(200, st)
}

func (a *api) fetchIPSRules(c *echo.Context) error {
	if err := a.s.AskIPSRules(c.Request().Context()); err != nil {
		return err
	}
	return a.ips(c)
}

// setIPSCode: nothing gives it back.
func (a *api) setIPSCode(c *echo.Context) error {
	var in struct {
		Code string `json:"code"`
	}
	if err := read(c, &in); err != nil {
		return err
	}
	if err := a.s.SetIPSCode(in.Code); err != nil {
		return err
	}
	result := "changed"
	if in.Code == "" {
		result = "removed"
	}
	a.record(c, "code of the account at snort.org", result)
	return c.NoContent(204)
}

func (a *api) acceptIPSRules(c *echo.Context) error {
	if err := a.s.AcceptIPSRules(); err != nil {
		return err
	}
	a.s.Record(who(c), source(c), "use the smaller set of rules of the intrusion prevention", "accepted")
	return a.ips(c)
}

func (a *api) retryIPS(c *echo.Context) error {
	if err := a.s.RetryIPS(); err != nil {
		return err
	}
	a.s.Record(who(c), source(c), "start the intrusion prevention again", "accepted")
	return a.ips(c)
}

func (a *api) ipsRules(c *echo.Context) error {
	return c.JSON(200, a.s.IPSRules(c.QueryParam("search")))
}

func (a *api) ipsEvents(c *echo.Context) error {
	q := store.IPSQuery{Text: c.QueryParam("search"), Group: c.QueryParam("group"), Outcome: c.QueryParam("outcome")}
	if before := c.QueryParam("before"); before != "" {
		n, err := strconv.ParseUint(before, 10, 64)
		if err != nil {
			return refusal{400, "before is the id of an event"}
		}
		q.Before = n
	}
	list, err := a.s.IPSEvents(q)
	if err != nil {
		return err
	}
	return c.JSON(200, list)
}
