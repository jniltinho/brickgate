package server

import (
	"net"
	"strings"
	"testing"
	"time"

	"brickgate/internal/model"
)

func TestRemoteLog(t *testing.T) {
	c := console(t)
	c.signIn("ana", password, 200)
	put := func(code int, more string) {
		t.Helper()
		d, _, _ := c.s.Store.Current()
		c.want(code, "PUT", "/api/objects/remotelog", `{"kind":"remotelog","name":"Remote log","version":`+text(t, d.Index()["remotelog"].Version)+`,"data":{`+more+`}}`)
	}
	c.want(409, "POST", "/api/remote-log/test", "")
	put(422, `"enabled":true,"port":514,"protocol":"tcp"`)

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan string, 1)
	go func() {
		conn, err := l.Accept()
		if err != nil {
			return
		}
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		b := make([]byte, 1000)
		n, _ := conn.Read(b)
		conn.Close()
		got <- string(b[:n])
	}()
	_, port, _ := net.SplitHostPort(l.Addr().String())
	put(200, `"enabled":true,"server":"127.0.0.1","protocol":"tcp","port":`+port)
	// it opens nothing and cuts nobody off: it is in use at once
	if d, r, _ := c.s.Store.Current(); r.State != "active" || !d.Index()["remotelog"].Data.(*model.RemoteLog).Enabled {
		t.Errorf("%+v", r)
	}

	_, reads := c.token(`{"name":"watch","account_id":1,"enabled":true}`)
	c.with(reads).want(200, "GET", "/api/remote-log", "")
	c.with(reads).want(403, "POST", "/api/remote-log/test", "")
	_, changes := c.token(`{"name":"job","account_id":1,"change":true,"enabled":true}`)
	c.with(changes).want(204, "POST", "/api/remote-log/test", "")
	if m := <-got; !strings.HasPrefix(m, "<133>1 ") || !strings.HasSuffix(m, "\n") || !strings.Contains(m, " brickgate - test - message=\"this is a test") {
		t.Error(m)
	}
	l.Close()
	if out := c.want(502, "POST", "/api/remote-log/test", "").Body.String(); !strings.Contains(out, "refused") {
		t.Error(out)
	}
	c.want(204, "DELETE", "/api/session", "")
	c.want(401, "GET", "/api/remote-log", "")
	c.signIn("aldo", password, 200)
	c.want(200, "GET", "/api/remote-log", "")
	c.want(403, "POST", "/api/remote-log/test", "")
	put(403, `"port":6514,"protocol":"tls"`)
}
