package server

import "github.com/labstack/echo/v5"

func (a *api) notifications(c *echo.Context) error {
	st, err := a.s.Notifications()
	if err != nil {
		return err
	}
	return c.JSON(200, st)
}

// setMailPassword: nothing gives it back.
func (a *api) setMailPassword(c *echo.Context) error {
	var in struct {
		Password string `json:"password"`
	}
	if err := read(c, &in); err != nil {
		return err
	}
	if err := a.s.SetMailPassword(in.Password); err != nil {
		return err
	}
	a.record(c, "password of the mail account", "changed")
	return c.NoContent(204)
}

func (a *api) testMail(c *echo.Context) error {
	err := a.s.TestMail(c.Request().Context())
	if err != nil {
		return err
	}
	a.record(c, "test message by mail", "sent")
	return c.NoContent(204)
}
