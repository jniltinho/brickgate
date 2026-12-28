package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/labstack/echo/v5"
)

func TestSPA(t *testing.T) {
	built, empty := echo.New(), echo.New()
	spa(built, fstest.MapFS{"index.html": {Data: []byte("<app>")}, "assets/a.js": {Data: []byte("js")}})
	spa(empty, fstest.MapFS{})
	for _, c := range []struct {
		h          http.Handler
		path, body string
		code       int
	}{
		{built, "/", "<app>", 200},
		{built, "/firewall/rules", "<app>", 200}, // a deep link opens the console
		{built, "/assets/a.js", "js", 200},
		{empty, "/", "not built", 503},
		{console(t).h, "/api/unknown", "", 404}, // never the console's page
	} {
		w := httptest.NewRecorder()
		c.h.ServeHTTP(w, httptest.NewRequest("GET", c.path, nil))
		if w.Code != c.code || !strings.Contains(w.Body.String(), c.body) {
			t.Errorf("%s: %d %q", c.path, w.Code, w.Body)
		}
	}
}
