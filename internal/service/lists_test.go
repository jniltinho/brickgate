package service

import (
	"testing"

	"brickgate/internal/model"
)

func FuzzParseList(f *testing.F) {
	for _, s := range []string{"198.51.100.1\n", "\ufeff198.51.100.0/24 ; x\r\n#\n", "a\nb\n2001:db8::1", "", "\x00\xff"} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		list, bad, err := parseList(b)
		if err == nil && (len(list) == 0 || bad > len(list) || len(list) > model.MostListed) {
			t.Errorf("%q: %v %d", b, list, bad)
		}
	})
}
