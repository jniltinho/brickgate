package utmimport

import (
	"testing"

	"brickgate/internal/model"
)

func TestSinglePeriod(t *testing.T) {
	for start, want := range map[string]string{"2026-12-28": "2026-12-28T22:00", "28.12.2026": "", "2026-13-28": ""} {
		b, d := invented(t), here()
		b.objects["REF_Once"].data = map[string]any{"name": "Move", "start_date": start, "start_time": "22:00:00", "end_date": "2026-12-29", "end_time": "02:00"}
		b.objects["REF_Once"].unknown = nil
		p := Translate(b, d, Options{Interfaces: true, Cards: cards})
		if on := item(t, p, "single").Enabled; on != (want != "") {
			t.Errorf("%s: the rule is on: %v", start, on)
		}
		got := ""
		for _, o := range p.Document().Objects {
			if x, ok := o.Data.(*model.TimePeriod); ok && o.Name == "Move" {
				if got = x.Start; x.End != "2026-12-29T02:00" || x.Type != model.PeriodSingle {
					t.Errorf("%+v", x)
				}
			}
		}
		if got != want {
			t.Errorf("%s: %q, want %q", start, got, want)
		}
	}
}
