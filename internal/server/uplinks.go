package server

import "github.com/labstack/echo/v5"

func (a *api) uplinks(c *echo.Context) error {
	st, err := a.s.Uplinks()
	if err != nil {
		return err
	}
	return c.JSON(200, st)
}
