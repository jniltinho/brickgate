package server

import (
	"strconv"

	"github.com/labstack/echo/v5"

	"go-astaro/internal/agent"
	"go-astaro/internal/service"
)

func (a *api) updates(c *echo.Context) error {
	if a.s.Agent == nil {
		return service.ErrNoAgent
	}
	st, err := a.s.Agent.Updates()
	if err != nil {
		return err
	}
	return c.JSON(200, st)
}

func (a *api) startUpdate(c *echo.Context, want agent.Update) error {
	st, err := a.s.StartUpdate(want, func(action, result string) { a.record(c, action, result) })
	if err != nil {
		return err
	}
	return c.JSON(200, st)
}

func (a *api) checkUpdates(c *echo.Context) error {
	return a.startUpdate(c, agent.Update{Check: true})
}

func (a *api) installUpdates(c *echo.Context) error {
	var in struct {
		All      bool     `json:"all"`
		Packages []string `json:"packages"`
	}
	if err := read(c, &in); err != nil {
		return err
	}
	return a.startUpdate(c, agent.Update{All: in.All, Names: in.Packages})
}

// updateOutput answers with what comes after a place, for a page that asks again and again.
func (a *api) updateOutput(c *echo.Context) error {
	if a.s.Agent == nil {
		return service.ErrNoAgent
	}
	st, err := a.s.Agent.Updates()
	if err != nil {
		return err
	}
	var out struct {
		ID   int64  `json:"id"`
		Text string `json:"text"`
		Next int64  `json:"next"`
	}
	if st.Job == nil {
		return c.JSON(200, out)
	}
	out.ID = st.Job.ID
	if id, _ := strconv.ParseInt(c.QueryParam("id"), 10, 64); id == out.ID {
		out.Next, _ = strconv.ParseInt(c.QueryParam("after"), 10, 64)
		out.Next = max(out.Next, 0)
	}
	if out.Text, err = a.s.Agent.UpdateOutput(out.Next); err != nil {
		return err
	}
	out.Next += int64(len(out.Text))
	return c.JSON(200, out)
}
