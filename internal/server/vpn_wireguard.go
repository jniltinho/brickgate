package server

import (
	"github.com/labstack/echo/v5"
)

func (a *api) wireGuard(c *echo.Context) error {
	st, err := a.s.WireGuard()
	if err != nil {
		return err
	}
	return c.JSON(200, st)
}

// addDevice answers with the file of the device. It is the only time that its key is seen.
func (a *api) addDevice(c *echo.Context) error {
	var in struct {
		AccountID uint   `json:"account_id"`
		Name      string `json:"name"`
	}
	if err := read(c, &in); err != nil {
		return err
	}
	f, err := a.s.AddDevice(in.AccountID, in.Name)
	if err != nil {
		return err
	}
	a.record(c, "WireGuard device "+f.Device.Name+" of "+f.Username, "added")
	return c.JSON(200, f)
}

func (a *api) renewDevice(c *echo.Context) error {
	id, err := number(c, "id")
	if err != nil {
		return err
	}
	f, err := a.s.RenewDevice(uint(id), source(c))
	if err != nil {
		return err
	}
	a.record(c, "WireGuard device "+f.Device.Name, "new key")
	return c.JSON(200, f)
}

func (a *api) deleteDevice(c *echo.Context) error {
	id, err := number(c, "id")
	if err != nil {
		return err
	}
	name, err := a.s.DeleteDevice(uint(id), source(c))
	if err != nil {
		return err
	}
	a.record(c, "WireGuard device "+name, "deleted")
	return c.NoContent(204)
}
