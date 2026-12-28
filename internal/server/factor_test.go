package server

import (
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"go-astaro/internal/model"
)

// telephone is an application for codes, written apart from the server.
func telephone(secret string, at time.Time) string {
	key, _ := base32.StdEncoding.DecodeString(secret)
	m := hmac.New(sha1.New, key)
	_ = binary.Write(m, binary.BigEndian, at.Unix()/30)
	h := m.Sum(nil)
	return fmt.Sprintf("%06d", binary.BigEndian.Uint32(h[h[19]&15:])&0x7fffffff%1000000)
}

func (c *client) factor() (secret string, codes []string) {
	c.t.Helper()
	var start struct{ Secret, URI string }
	var end struct {
		Codes []string `json:"recovery_codes"`
	}
	_ = json.Unmarshal(c.want(200, "POST", "/api/second-factor", "").Body.Bytes(), &start)
	c.want(422, "PUT", "/api/second-factor", `{"code":"12"}`)
	_ = json.Unmarshal(c.want(200, "PUT", "/api/second-factor", `{"code":"`+telephone(start.Secret, c.now)+`"}`).Body.Bytes(), &end)
	if !strings.HasPrefix(start.URI, "otpauth://totp/") || !strings.Contains(start.URI, start.Secret) || len(end.Codes) != 10 {
		c.t.Fatalf("%+v %+v", start, end)
	}
	return start.Secret, end.Codes
}

func (c *client) enter(name, pass, code string) (int, string) {
	c.t.Helper()
	b, _ := json.Marshal(map[string]string{"username": name, "password": pass, "code": code})
	w := c.do("POST", "/api/session", string(b))
	if w.Code == 200 {
		c.cookie = w.Result().Cookies()[0].Value
	}
	return w.Code, w.Body.String()
}

func TestSecondFactor(t *testing.T) {
	c := console(t)
	refused := func(what string, code int, need bool) func(int, string) {
		return func(got int, body string) {
			t.Helper()
			if got != code || strings.Contains(body, `"need"`) != need {
				t.Errorf("%s: %d %s", what, got, body)
			}
		}
	}
	c.signIn("ana", password, 200)
	c.want(200, "POST", "/api/second-factor", "")
	c.signIn("ana", password, 200) // left half way: as before
	secret, codes := c.factor()
	c.want(409, "POST", "/api/second-factor", "")

	refused("without the code", 401, true)(c.enter("ana", password, ""))
	refused("wrong password", 401, false)(c.enter("ana", "not the password", telephone(secret, c.now)))
	refused("the code of the set-up again", 401, true)(c.enter("ana", password, telephone(secret, c.now)))
	c.now = c.now.Add(time.Minute)
	code := telephone(secret, c.now)

	// of many at the same time one gets in
	var wg sync.WaitGroup
	var mu sync.Mutex
	in := 0
	for range 3 {
		wg.Go(func() {
			if w := c.do("POST", "/api/session", `{"username":"ana","password":"`+password+`","code":"`+code+`"}`); w.Code == 200 {
				mu.Lock()
				in++
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if in != 1 {
		t.Errorf("%d sign-ins with one code", in)
	}
	c.now = c.now.Add(11 * time.Minute)
	if got, body := c.enter("ana", password, strings.ToLower(strings.ReplaceAll(codes[3], "-", " "))); got != 200 {
		t.Errorf("a recovery code: %d %s", got, body)
	}
	refused("a recovery code again", 401, true)(c.enter("ana", password, codes[3]))

	// asking for the code is no failure, wrong codes are
	for range 10 {
		refused("the question", 401, true)(c.enter("ana", password, ""))
	}
	last := 0
	for range 6 {
		last, _ = c.enter("ana", password, "000000")
	}
	if last != 429 {
		t.Errorf("guesses: %d", last)
	}
	c.now = c.now.Add(11 * time.Minute)

	// a change of the account keeps it, and nothing shows a secret
	c.want(200, "PUT", "/api/accounts/1", `{"username":"ana","full_name":"Ana","role":"admin","enabled":true}`)
	all := c.want(200, "GET", "/api/accounts", "").Body.String() + c.want(200, "GET", "/api/events", "").Body.String() + c.want(200, "GET", "/api/config", "").Body.String()
	for _, x := range append(codes, secret) {
		if strings.Contains(all, x) || strings.Contains(all, strings.ReplaceAll(x, "-", "")) {
			t.Error("a secret in an answer")
		}
	}
	if !strings.Contains(all, `"second_factor":true`) {
		t.Error("the list does not say who has one")
	}

	c.want(409, "DELETE", "/api/accounts/1/second-factor", "")
	c.want(422, "DELETE", "/api/second-factor", `{"code":"000000"}`)
	c.want(204, "DELETE", "/api/second-factor", `{"code":"`+telephone(secret, c.now)+`"}`)
	c.signIn("ana", password, 200)
}

func TestSecondFactorDemanded(t *testing.T) {
	c := console(t)
	c.signIn("ana", password, 200)
	demand := func(on bool, code int) {
		t.Helper()
		d, _, err := c.s.Store.Current()
		if err != nil {
			t.Fatal(err)
		}
		o := *d.Index()["console"]
		o.Data.(*model.Console).SecondFactor = on
		b, _ := json.Marshal(o)
		c.want(code, "PUT", "/api/objects/console", string(b))
	}
	demand(true, 409) // not without one's own
	_, _ = c.factor()
	demand(true, 200)
	c.want(200, "GET", "/api/config", "")
	ana := c.cookie

	c.signIn("aldo", password, 200)
	if b := c.want(200, "GET", "/api/session", "").Body.String(); !strings.Contains(b, `"must_set_up":true`) {
		t.Error(b)
	}
	for _, r := range (&api{c.s}).routes() {
		if r.access == reader {
			c.want(403, r.method, strings.NewReplacer(":id", "2", ":number", "1", ":interface", "x", ":address", "192.0.2.1", ":period", "day").Replace(r.path), "")
		}
	}
	c.factor()
	c.want(200, "GET", "/api/config", "")
	c.want(403, "DELETE", "/api/accounts/1/second-factor", "") // an auditor changes nothing
	c.cookie = ana
	c.want(204, "DELETE", "/api/accounts/2/second-factor", "")
	c.want(409, "DELETE", "/api/accounts/2/second-factor", "")
	c.signIn("aldo", password, 200)
	c.want(403, "GET", "/api/config", "")
	c.cookie = ana
	demand(false, 200)
	c.signIn("aldo", password, 200)
	c.want(200, "GET", "/api/config", "")
}
