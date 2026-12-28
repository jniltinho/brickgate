package ntopng

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

const token = "0123456789abcdef0123456789abcdef"

// The files are answers of ntopng 7.0.261221 with invented hosts.
func answers(t *testing.T, change func(path, text string) string) (*Client, *[]string) {
	files := map[string]string{"ntopng/interfaces": "interfaces", "interface/data": "interface", "interface/l7/stats": "l7", "host/active": "hosts",
		"host/data": "host", "host/custom_data": "counters", "flow/active": "flows", "host/alert/list": "alerts-host", "flow/alert/list": "alerts-flow"}
	var asked []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/lua/rest/v2/get/"), ".lua")
		asked = append(asked, path+"?"+r.URL.RawQuery)
		if r.Header.Get("Authorization") != "Token "+token {
			http.Redirect(w, r, "/lua/login.lua", http.StatusFound)
			return
		}
		b, err := os.ReadFile("testdata/" + files[path] + ".json")
		if err != nil {
			t.Error(err)
		}
		text := string(b)
		if change != nil {
			text = change(path, text)
		}
		fmt.Fprint(w, text)
	}))
	t.Cleanup(s.Close)
	return New(s.Listener.Addr().String(), token), &asked
}

func file(t *testing.T, name string) string {
	b, err := os.ReadFile("testdata/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestAnswers(t *testing.T) {
	c, asked := answers(t, nil)
	ctx, pc, far := t.Context(), netip.MustParseAddr("10.10.0.10"), netip.MustParseAddr("203.0.113.2")
	if x, err := c.Interfaces(ctx); err != nil || len(x) != 2 || x[1] != (Interface{1, "lan0.20"}) {
		t.Error(x, err)
	}
	if x, err := c.Total(ctx, 0); err != nil || x != (Total{43480630, 0, 2, 1}) {
		t.Error(x, err)
	}
	if x, err := c.Applications(ctx, 0); err != nil || x["TLS"] != 147099 || x["ARP"] != 84 {
		t.Error(x, err)
	}
	if x, err := c.Counters(ctx, 0); err != nil || len(x) != 2 || x[1].Address != pc || !x[1].Local || x[0].Local || x[1].Applications["HTTP"] != [2]uint64{18536, 11134} || x[1].First != 1798435428 {
		t.Errorf("%+v %v", x, err)
	}
	if x, err := c.Hosts(ctx, 0, true, Page{1, 10}); err != nil || x[0].Address != far || x[0].Bytes != [2]uint64{110596, 41829} || x[0].Rate < 87577 || x[0].Flows != 3 {
		t.Errorf("%+v %v", x, err)
	}
	flows, all, err := c.Flows(ctx, 1, Filter{pc, "TLS", "out"}, Page{2, 50})
	if err != nil || all < 3 || flows[0].Client != (End{pc, "10.10.0.10", 37990, ""}) || flows[0].Server.Country != "BR" || flows[0].Server.Port != 443 || flows[0].Application != "TLS" || flows[0].Protocol != "tcp" || flows[0].Sent != 0.22 {
		t.Errorf("%+v %v", flows, err)
	}
	if q := (*asked)[len(*asked)-1]; q != "flow/active?application=TLS&currentPage=2&flowhosts_type=local_origin_remote_target&host=10.10.0.10&ifid=1&perPage=50&sortColumn=thpt&sortOrder=desc" {
		t.Error(q)
	}
	if x, err := c.Host(ctx, 0, pc); err != nil || !x.Local || x.Applications["TLS"] != [2]uint64{28397, 96784} {
		t.Errorf("%+v %v", x, err)
	}
	if x, err := c.Alerts(ctx, 0, pc, time.Unix(100, 0), time.Unix(200, 0), 2); err != nil || len(x) != 2 || x[0].Name != "Possible SQL Inj" ||
		x[0].Text != "Suspicious URL [/?id=1%27%20or%201=1]" || x[0].Severity != "error" || x[0].Application != "HTTP" || x[0].Server != far || x[0].At != 1798435884 {
		t.Errorf("%+v %v", x, err)
	}
	if _, err := c.Host(ctx, 0, far); !errors.Is(err, ErrNotUnderstood) {
		t.Error("another host than the one asked for:", err)
	}
}

// every asks each question once.
func every(ctx context.Context, c *Client) map[string]error {
	out := map[string]error{}
	_, out["interfaces"] = c.Interfaces(ctx)
	_, out["total"] = c.Total(ctx, 0)
	_, out["applications"] = c.Applications(ctx, 0)
	_, out["counters"] = c.Counters(ctx, 0)
	_, out["hosts"] = c.Hosts(ctx, 0, false, Page{1, 10})
	_, _, out["flows"] = c.Flows(ctx, 0, Filter{}, Page{1, 10})
	_, out["host"] = c.Host(ctx, 0, netip.MustParseAddr("10.10.0.10"))
	_, out["alerts"] = c.Alerts(ctx, 0, netip.MustParseAddr("10.10.0.10"), time.Unix(0, 0), time.Unix(1, 0), 5)
	return out
}

func TestWrongAnswers(t *testing.T) {
	for name, answer := range map[string]string{
		"page": "<html>", "no code": `{"rsp":[]}`, "refused": file(t, "nointerface"), "text": `{"rc":0,"rsp":"x"}`,
		"other names": `{"rc":0,"rsp":[{"a":1}]}`, "other names in a page": `{"rc":0,"rsp":{"data":[{"a":1}],"records":[{"a":1}]}}`,
		"too large": `{"rc":0,"rsp":[` + strings.Repeat(" ", maxAnswer) + `]}`,
	} {
		c, _ := answers(t, func(string, string) string { return answer })
		for question, err := range every(t.Context(), c) {
			if !errors.Is(err, ErrNotUnderstood) || strings.Contains(err.Error(), token) {
				t.Errorf("%s, %s: %v", name, question, err)
			}
		}
	}
	c, _ := answers(t, nil)
	c.token = "ffffffffffffffff"
	for question, err := range every(t.Context(), c) { // a redirect, which is not followed
		if !errors.Is(err, ErrNotUnderstood) || strings.Contains(err.Error(), c.token) {
			t.Errorf("%s: %v", question, err)
		}
	}
	c, _ = answers(t, func(string, string) string { return file(t, "notfound") })
	if _, err := c.Host(t.Context(), 0, netip.MustParseAddr("10.10.0.99")); !errors.Is(err, ErrNotFound) {
		t.Error(err)
	}
	if x, n, err := c.Flows(t.Context(), 0, Filter{}, Page{1, 10}); err != nil || n != 0 || len(x) != 0 {
		t.Error(x, n, err)
	}
	c, _ = answers(t, func(string, string) string { return `{"rc":0,"rsp":[]}` })
	if x, err := c.Counters(t.Context(), 0); err != nil || len(x) != 0 {
		t.Error("nothing seen yet:", x, err)
	}
}

func TestSilent(t *testing.T) {
	c := New("127.0.0.1:1", token)
	if err := every(t.Context(), c)["total"]; !errors.Is(err, ErrSilent) || strings.Contains(err.Error(), token) {
		t.Error(err)
	}
	synctest.Test(t, func(t *testing.T) {
		c.http.Transport = never{}
		start := time.Now()
		if err := every(t.Context(), c)["host"]; !errors.Is(err, ErrSilent) || time.Since(start) > 9*patience {
			t.Error(err, time.Since(start))
		}
	})
}

type never struct{}

func (never) RoundTrip(r *http.Request) (*http.Response, error) {
	<-r.Context().Done()
	return nil, r.Context().Err()
}

func TestNamesOfStrangers(t *testing.T) {
	c, _ := answers(t, func(_, text string) string {
		return strings.ReplaceAll(text, `"name":"203.0.113.2"`, `"name":"<img src=x>\u0000\n\u202e`+strings.Repeat("é", 300)+`"`)
	})
	x, err := c.Hosts(t.Context(), 0, false, Page{1, 10})
	if err != nil || x[0].Name != "<img src=x>"+strings.Repeat("é", 89)+"…" { // shown as text by the page
		t.Errorf("%q %v", x[0].Name, err)
	}
}

func TestCountry(t *testing.T) {
	for in, want := range map[string]string{"BR": "BR", "": "", "br": "", "BRA": "", "<b": "", "É": ""} {
		if got := country(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}
