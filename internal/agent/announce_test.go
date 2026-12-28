package agent

import (
	"crypto/sha256"
	"fmt"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func TestIssue(t *testing.T) {
	web := httptest.NewTLSServer(nil)
	defer web.Close()
	print := ConsolePrint(t.Context(), netip.MustParseAddrPort(web.Listener.Addr().String()).Port())
	if want := fmt.Sprintf("%X", sha256.Sum256(web.Certificate().Raw)); strings.ReplaceAll(print, ":", "") != want {
		t.Errorf("%s, want %s", print, want)
	}
	text := issueText([]string{"192.0.2.1", "2001:db8::1"}, 4444, print)
	for _, want := range []string{"https://192.0.2.1:4444\n", "https://[2001:db8::1]:4444\n", print[:48] + "\n", print[48:] + "\n", "brickgate menu"} {
		if !strings.Contains(text, want) {
			t.Errorf("without %q:\n%s", want, text)
		}
	}
	for line := range strings.Lines(text) {
		if len(line) > 80 || strings.Contains(line, "\\") {
			t.Errorf("not for a login screen: %q", line)
		}
	}
	if text := issueText(nil, 4444, ""); strings.Contains(text, "Certificate") {
		t.Error("a certificate that nobody showed")
	}
}
