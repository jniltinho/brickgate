package server

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"go-astaro/internal/store"
	"go-astaro/internal/utmimport"
)

func TestImport(t *testing.T) {
	c := console(t)
	d := &double{}
	c.s.Agent = d
	if err := c.s.Start(); err != nil {
		t.Fatal(err)
	}
	c.signIn("ana", password, 200)
	c.want(200, "POST", "/api/objects", `{"kind":"host","name":"pc","data":{"ipv4":"198.51.100.1"}}`)
	file, err := os.ReadFile("../utmimport/testdata/invented.abf.bin")
	if err != nil {
		t.Fatal(err)
	}
	type answer struct {
		Plan     utmimport.Plan
		Base     uint64
		Revision store.Revision
	}
	send := func(code int, o utmimport.Options, base uint64, apply bool) (a answer) {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"file": file, "options": o, "base": base, "apply": apply})
		w := c.want(code, "POST", "/api/import", string(body))
		if strings.Contains(w.Body.String(), "MARKER") {
			t.Error("something secret in the answer")
		}
		if code == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &a); err != nil {
				t.Fatal(err)
			}
		}
		return a
	}
	document := func() string {
		doc, _, err := c.s.Store.Current()
		if err != nil {
			t.Fatal(err)
		}
		return text(t, doc)
	}
	before := document()
	o := utmimport.Options{Interfaces: true, Cards: map[string]string{"REF_Hw0": "lan0", "REF_Hw1": "wan0"}}
	p := send(200, o, 0, false)
	if len(p.Plan.Conflicts) != 3 || p.Plan.Items == nil || document() != before {
		t.Fatalf("%+v", p.Plan.Conflicts)
	}
	send(422, o, p.Base, true) // nothing decided
	o.Choices = map[string]utmimport.Choice{}
	for _, x := range p.Plan.Conflicts {
		o.Choices[x.Ref] = x.Suggest
	}
	send(409, o, p.Base-1, true)
	if document() != before {
		t.Error("a refused import changed something")
	}
	r := send(200, o, p.Base, true)
	if r.Revision.State != store.Pending || !strings.Contains(document(), "Office hours") {
		t.Fatalf("%+v", r.Revision)
	}
	c.want(204, "POST", "/api/revisions/"+strings.TrimSpace(text(t, r.Revision.Number))+"/undo", "")
	if got := document(); strings.Contains(got, "Office hours") || strings.Contains(got, `"External"`) {
		t.Error("something of the import stayed")
	}
	events := c.want(200, "GET", "/api/events", "").Body.String()
	if !strings.Contains(events, "import a backup of UTM 9.509003") || strings.Contains(events, "MARKER") {
		t.Error(events)
	}
	for _, bad := range []string{"Salted__and more", "", "PK\x03\x04"} {
		c.want(422, "POST", "/api/import", `{"file":"`+base64.StdEncoding.EncodeToString([]byte(bad))+`"}`)
	}
	c.signIn("aldo", password, 200)
	c.want(403, "POST", "/api/import", `{}`)
}
