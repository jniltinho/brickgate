package server

import (
	"github.com/labstack/echo/v5"

	"go-astaro/internal/agent"
	"go-astaro/internal/service"
)

func (a *api) leases(c *echo.Context) error {
	list := []agent.Lease{}
	if a.s.Agent != nil {
		now, err := a.s.Agent.Leases()
		if err != nil {
			return err
		}
		list = append(list, now...)
	}
	return c.JSON(200, list)
}

func (a *api) forgetNames(c *echo.Context) error {
	if a.s.Agent == nil {
		return service.ErrNoAgent
	}
	if err := a.s.Agent.ForgetNames(); err != nil {
		return err
	}
	a.s.Record(who(c), source(c), "resolver", "cache emptied")
	return c.NoContent(204)
}
