package server

import (
	"encoding/json"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"brickgate/internal/agent"
	"brickgate/internal/backup"
	"brickgate/internal/model"
	"brickgate/internal/store"
)

func TestNotifications(t *testing.T) {
	c := console(t)
	c.signIn("ana", password, 200)
	put := func(code int, more string) {
		t.Helper()
		d, _, _ := c.s.Store.Current()
		o := d.Index()["notifications"]
		c.want(code, "PUT", "/api/objects/notifications", `{"kind":"notifications","name":"Notifications","version":`+text(t, o.Version)+`,"data":{"port":587,"language":"en",`+more+`}}`)
	}
	c.want(409, "POST", "/api/notifications/test", "")
	c.want(409, "PUT", "/api/notifications/password", `{"password":"mail secret"}`)
	put(422, `"security":"none","username":"fw"`)
	put(422, `"security":"tls","from":"Firewall <fw@example.com>"`)
	put(422, `"security":"tls","to":["a@example.com\nBcc: b@example.com"]`)
	put(422, `"security":"tls","enabled":true`)
	put(200, `"security":"tls","enabled":true,"server":"mail.example.com","username":"fw","from":"fw@example.com","to":["ana@example.com"]`)
	c.want(204, "PUT", "/api/notifications/password", `{"password":"mail secret"}`)

	// it is nowhere but in the encrypted file
	for _, path := range []string{"/api/notifications", "/api/config", "/api/revisions", "/api/events"} {
		if body := c.want(200, "GET", path, "").Body.String(); strings.Contains(body, "mail secret") {
			t.Errorf("%s has the password", path)
		} else if path == "/api/notifications" && !strings.Contains(body, `"password":true`) {
			t.Error(body)
		}
	}
	c.want(200, "POST", "/api/backups", `{"comment":""}`)
	file := c.want(200, "POST", "/api/backups/1/file", `{"passphrase":"a long passphrase"}`).Body.Bytes()
	content, err := backup.Open(file, "a long passphrase")
	if err != nil || content.Mail.Password != "mail secret" || strings.Contains(string(file), "mail secret") {
		t.Fatalf("%v", err)
	}

	// another server never gets it
	put(200, `"security":"tls","enabled":true,"server":"other.example.com","username":"fw","from":"fw@example.com","to":["ana@example.com"]`)
	if body := c.want(200, "GET", "/api/notifications", "").Body.String(); !strings.Contains(body, `"password":false`) {
		t.Error(body)
	}
	c.want(409, "POST", "/api/notifications/test", "")

	c.want(204, "PUT", "/api/notifications/password", `{"password":""}`)
	plan, err := c.s.PlanRestore(content, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.s.RestoreBackup("ana", "", plan); err != nil {
		t.Fatal(err)
	}
	if a, _ := c.s.Store.MailAccount(); a.Password != "mail secret" || a.Server != "mail.example.com" {
		t.Errorf("the restore brings it back: %+v", a.Server)
	}
}

// A change that is undone while nobody looks is told, although no page asks.
func TestUndoneIsTold(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := console(t)
		d := &double{}
		c.s.Agent, c.s.Now = d, time.Now
		if err := c.s.Start(); err != nil {
			t.Fatal(err)
		}
		if _, err := c.s.Change("ana", "", func(d *model.Document) error {
			x := d.Index()["notifications"].Data.(*model.Notifications)
			x.Enabled, x.Security, x.Server, x.From, x.To = true, model.MailPlain, "192.0.2.1", "fw@example.com", []string{"ana@example.com"}
			x.Username = "x" // it has no password: the message waits
			x.Security = model.MailTLS
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		go c.s.Monitor(t.Context())
		go c.s.Notify(t.Context())
		time.Sleep(time.Minute)
		r, err := c.s.ChangeHeld("ana", "", func(d *model.Document) error {
			d.Index()["system"].Data.(*model.System).Hostname = "other"
			return nil
		})
		if err != nil || r.State != store.Pending {
			t.Fatalf("%v %+v", err, r)
		}
		time.Sleep(time.Minute)
		d.st = agent.Status{Revision: r.Number - 1}
		time.Sleep(6 * time.Minute)
		list, err := c.s.Store.Mails()
		if err != nil || len(list) != 1 || !strings.Contains(list[0].Body, "was undone") {
			t.Errorf("%v %+v", err, list)
		}
		var st struct{ Problem string }
		c.signIn("ana", password, 200)
		_ = json.Unmarshal(c.want(200, "GET", "/api/notifications", "").Body.Bytes(), &st)
		if !strings.Contains(st.Problem, "password") {
			t.Error(st.Problem)
		}
	})
}
