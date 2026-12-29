package server

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"brickgate/internal/agent"
	"brickgate/internal/fetch"
)

func TestLists(t *testing.T) {
	c := console(t)
	d := &double{}
	c.s.Agent = d
	c.signIn("ana", password, 200)
	var body atomic.Value
	body.Store("# comment\n198.51.100.1\n198.51.100.0/24 ; SBL1\n\n2001:db8::/32 # x\nnot one\n")
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body.Load().(string))) }))
	defer s.Close()

	add := func(id, data string) string {
		t.Helper()
		return c.want(200, "POST", "/api/objects", `{"kind":"address_list","name":"`+id+`","data":`+data+`}`).Body.String()
	}
	add("Typed", `{"networks":["198.51.100.1"]}`)
	add("Bad", `{"url":"`+s.URL+`","hours":1}`)
	c.want(422, "POST", "/api/objects", `{"kind":"address_list","name":"X","data":{"url":"http://example.com","hours":1}}`)
	list, err := c.s.Lists()
	if err != nil || len(list) != 1 {
		t.Fatalf("%v %v", list, err)
	}
	path := "/api/lists/" + string(list[0].ID) + "/fetch"
	c.want(404, "POST", "/api/lists/system/fetch", "")
	c.want(404, "POST", "/api/lists/none/fetch", "")
	if got := c.want(502, "POST", path, "").Body.String(); !strings.Contains(got, "private network") {
		t.Error("this machine is asked:", got)
	}
	c.s.Fetcher = fetch.Client{Transport: s.Client().Transport.(*http.Transport), Inside: true}
	if got := c.want(200, "POST", path, "").Body.String(); !strings.Contains(got, `"count":3`) || strings.Contains(got, "problem") {
		t.Error(got)
	}
	// what cannot be right does not replace the last good one
	for _, bad := range []string{"", "<html>\n<body>\nno\n198.51.100.1\n", "# nothing\n", strings.Repeat("x", 70000)} {
		body.Store(bad)
		c.want(502, "POST", path, "")
	}
	if list, _ := c.s.Lists(); list[0].Count != 3 || list[0].Problem == "" || time.Until(list[0].Next) > 16*time.Minute {
		t.Errorf("%+v", list)
	}
	d.err = errors.New("away")
	body.Store("198.51.100.1")
	c.want(500, "POST", path, "")
	d.err = nil
	d.lists[s.URL] = agent.List{At: time.Now(), Count: 3, Added: 2, Removed: 2}
	c.want(200, "GET", "/api/lists", "")
	if got := c.want(200, "GET", "/api/events", "").Body.String(); !strings.Contains(got, "3 networks: 3 added, 0 removed") {
		t.Error(got)
	}
}
