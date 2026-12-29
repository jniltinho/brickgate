package fetch

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func TestGet(t *testing.T) {
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("plain")) }))
	defer plain.Close()
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/list":
			_, _ = w.Write([]byte("content"))
		case "/moved":
			http.Redirect(w, r, "/list", http.StatusFound)
		case "/plain":
			http.Redirect(w, r, plain.URL, http.StatusFound)
		case "/loop":
			http.Redirect(w, r, "/loop", http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	}))
	defer s.Close()
	c := Client{Transport: s.Client().Transport.(*http.Transport), Inside: true}
	for path, want := range map[string]string{"/list": "content", "/moved": "content", "/plain": "", "/loop": "", "/none": ""} {
		if b, err := c.Get(t.Context(), s.URL+path, 7); string(b) != want || (err == nil) != (want != "") {
			t.Errorf("%s: %q %v", path, b, err)
		}
	}
	if _, err := c.Get(t.Context(), s.URL+"/list", 6); err == nil {
		t.Error("too large")
	}
	if _, err := c.Get(t.Context(), plain.URL, 7); err == nil {
		t.Error("without TLS")
	}
	if _, err := (Client{Inside: true}).Get(t.Context(), s.URL+"/list", 7); err == nil || !strings.Contains(err.Error(), "certificate") {
		t.Error("a certificate that nobody knows:", err)
	}
	c.Inside = false
	if _, err := c.Get(t.Context(), s.URL+"/list", 7); err == nil || !strings.Contains(err.Error(), "private") {
		t.Error("this machine:", err)
	}
}

func TestInside(t *testing.T) {
	for a, want := range map[string]bool{"127.0.0.1": true, "::1": true, "::ffff:10.0.0.1": true, "192.168.1.1": true, "169.254.169.254": true,
		"fe80::1": true, "fd00::1": true, "224.0.0.1": true, "100.64.0.1": true, "198.51.100.1": false, "2001:db8::1": false} {
		if in, _ := inside(netip.MustParseAddr(a)); in != want { // the error is of who has no way there
			t.Errorf("%s: %v", a, in)
		}
	}
	if is, err := own(netip.MustParseAddr("127.0.0.1")); !is || err != nil {
		t.Error("its own address: ", is, err)
	}
	for text, want := range map[string]bool{"https://example.com/a?b=c": true, "http://example.com": false, "https://u:p@example.com": false, "https:///x": false, "file:///etc/passwd": false, "": false} {
		if Address(text) != want {
			t.Errorf("%q: %v", text, !want)
		}
	}
}
