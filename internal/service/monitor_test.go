package service

import "testing"

func TestSystem(t *testing.T) {
	for in, want := range map[string]string{
		"PRETTY_NAME=\"Debian GNU/Linux 13 (trixie)\"\nVERSION_ID=\"13\"\nDEBIAN_VERSION_FULL=13.8\n": "Debian GNU/Linux 13.8 (trixie)",
		"PRETTY_NAME=\"Debian GNU/Linux 13 (trixie)\"\nVERSION_ID=\"13\"\n":                           "Debian GNU/Linux 13 (trixie)",
		"": "",
	} {
		if got := system(in); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
}
