package server

import (
	"github.com/labstack/echo/v5"

	"brickgate/internal/model"
)

func (a *api) lists(c *echo.Context) error {
	list, err := a.s.Lists()
	if err != nil {
		return err
	}
	return c.JSON(200, list)
}

func (a *api) fetchList(c *echo.Context) error {
	if err := a.s.FetchList(c.Request().Context(), model.ID(c.Param("id"))); err != nil {
		return err
	}
	return a.lists(c)
}
