// Package server serves the embedded web console and its API.
package server

import (
	"context"
	"io/fs"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"go-astaro/internal/service"
	"go-astaro/web"
)

// Version is set at build time.
var Version = "dev"

type acceptedKey struct{}

// NoteAccepted keeps, in every request, when its connection was accepted.
func NoteAccepted(s *http.Server) error {
	s.ConnContext = func(ctx context.Context, _ net.Conn) context.Context {
		return context.WithValue(ctx, acceptedKey{}, time.Now())
	}
	return nil
}

// New builds the HTTP server.
func New(s *service.Service) *echo.Echo {
	e := echo.New()
	e.HTTPErrorHandler = errorHandler
	e.Use(securityHeaders)
	a := &api{s}
	for _, r := range a.routes() {
		e.Add(r.method, r.path, a.guard(r))
	}
	e.Any("/api/*", func(*echo.Context) error { return echo.ErrNotFound })
	spa(e, web.Assets())
	return e
}

func securityHeaders(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c *echo.Context) error {
		h := c.Response().Header()
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		return next(c)
	}
}

// spa serves the embedded console: real files as they are, any other path as index.html (deep links).
func spa(e *echo.Echo, assets fs.FS) {
	files := http.FileServerFS(assets)
	e.GET("/*", func(c *echo.Context) error {
		p := strings.TrimPrefix(c.Request().URL.Path, "/")
		if st, err := fs.Stat(assets, p); p == "" || err != nil || st.IsDir() {
			p = "index.html"
		}
		if p == "index.html" {
			b, err := fs.ReadFile(assets, p)
			if err != nil {
				return c.String(http.StatusServiceUnavailable, "The console is not built into this binary (run `make frontend`).")
			}
			c.Response().Header().Set("Cache-Control", "no-cache")
			return c.Blob(http.StatusOK, "text/html; charset=utf-8", b)
		}
		if strings.HasPrefix(p, "assets/") { // file names carry a content hash
			c.Response().Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		files.ServeHTTP(c.Response(), c.Request())
		return nil
	})
}
