package server

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"brickgate/internal/service"
	"brickgate/internal/store"
)

const setupCookie = "brickgate-setup"

// The first setup in the browser. Its routes exist only while root waits for it at the machine, and nothing else does then.

func (a *api) openSetup(c *echo.Context) error {
	code, err := readCode(c)
	if err != nil {
		return err
	}
	tok, err := a.s.OpenSetup(code, source(c))
	if err != nil {
		return err
	}
	c.SetCookie(&http.Cookie{Name: setupCookie, Value: tok, Path: "/api/setup", HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
	return c.NoContent(204)
}

func (a *api) setup(c *echo.Context) error {
	st, err := a.s.SetupState(c.Get("setup").(*store.Setup))
	if err != nil {
		return err
	}
	return c.JSON(200, st)
}

type setupInput struct {
	service.Answers
	Password string `json:"password"`
}

func (a *api) checkSetup(c *echo.Context) error {
	var in setupInput
	if err := read(c, &in); err != nil {
		return err
	}
	if err := a.s.CheckSetup(in.Answers, in.Password); err != nil {
		return err
	}
	return c.NoContent(204)
}

func (a *api) applySetup(c *echo.Context) error {
	var in setupInput
	if err := read(c, &in); err != nil {
		return err
	}
	r, err := a.s.ApplyWizard(c.Get("setup").(*store.Setup).Session, in.Answers, in.Password, source(c))
	if err != nil {
		return err
	}
	return c.JSON(200, map[string]uint64{"revision": r.Number})
}

func (a *api) confirmSetup(c *echo.Context) error {
	var in struct {
		Revision uint64 `json:"revision"`
		Anyway   bool   `json:"anyway"`
	}
	if err := read(c, &in); err != nil {
		return err
	}
	if err := a.s.ConfirmSetup(in.Revision, acceptedAt(c), in.Anyway); err != nil {
		return err
	}
	a.s.Record("setup", source(c), "first setup", "confirmed")
	c.SetCookie(&http.Cookie{Name: setupCookie, Path: "/api/setup", MaxAge: -1, HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode})
	return c.NoContent(204)
}
