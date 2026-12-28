package server

import (
	"bytes"
	"encoding/json"
	"fmt"

	"github.com/labstack/echo/v5"

	"go-astaro/internal/model"
	"go-astaro/internal/render"
	"go-astaro/internal/storable"
	"go-astaro/internal/utmimport"
)

var errMeanwhile = refusal{409, "the configuration changed meanwhile: look at the import again"}

func marshal(d *model.Document) []byte { b, _ := json.Marshal(d); return b }

// importUTM shows what the backup of a UTM would become here and, with apply, brings it in. The file comes with every
// request, so nothing of it is ever kept.
func (a *api) importUTM(c *echo.Context) error {
	var in struct {
		File    []byte            `json:"file"`
		Options utmimport.Options `json:"options"`
		Base    uint64            `json:"base"` // the revision that was looked at
		Apply   bool              `json:"apply"`
	}
	if err := readUpTo(c, &in, 2*storable.MaxSize); err != nil {
		return err
	}
	b, err := utmimport.Read(in.File)
	if err != nil {
		return refusal{422, err.Error()}
	}
	in.File = nil
	seen, now, err := a.s.Store.Current()
	if err != nil {
		return err
	}
	if !in.Apply {
		return c.JSON(200, map[string]any{"plan": utmimport.Translate(b, seen, in.Options), "base": now.Number})
	}
	if in.Base != now.Number {
		return errMeanwhile
	}
	var plan *utmimport.Plan
	r, err := a.s.ChangeHeld(who(c), source(c), func(d *model.Document) error {
		if a, b := marshal(d), marshal(seen); !bytes.Equal(a, b) { // changed between the question above and here
			return errMeanwhile
		}
		before := render.Links(d)
		plan = utmimport.Translate(b, d, in.Options)
		switch {
		case plan.Issues != nil:
			return plan.Issues
		case !plan.Ready():
			return refusal{422, "something is still to be decided"}
		}
		*d = *plan.Document()
		return a.reached(c, before, d)
	})
	if err != nil {
		return err
	}
	a.s.Record(who(c), source(c), fmt.Sprintf("import a backup of UTM %s", plan.Version), "accepted")
	return c.JSON(200, map[string]any{"plan": plan, "revision": r})
}
