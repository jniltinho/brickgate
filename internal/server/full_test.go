package server

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
)

type sqliteError int

func (e sqliteError) Error() string { return "database or disk is full" }
func (e sqliteError) Code() int     { return int(e) }

func TestFullDisk(t *testing.T) {
	for code, want := range map[sqliteError]int{13: 507, 5: 500} {
		w := httptest.NewRecorder()
		errorHandler(echo.New().NewContext(httptest.NewRequest("POST", "/api/objects", strings.NewReader("")), w), fmt.Errorf("saving: %w", code))
		if w.Code != want {
			t.Errorf("SQLite %d: status %d, want %d", code, w.Code, want)
		}
	}
}
