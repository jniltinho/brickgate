package storable

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func file(t testing.TB, name string) []byte {
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestRead(t *testing.T) {
	for _, name := range []string{"native.bin", "network.bin", "file.bin"} {
		v, err := Read(file(t, name))
		if err != nil {
			t.Fatal(name, err)
		}
		d := v.(Hash)
		for key, want := range map[string]any{"text": "plain", "long": strings.Repeat("x", 300), "utf8": "São Paulo €", "none": nil, "small": int64(-5),
			"large": int64(70000), "reference": "deep", "kéy€": int64(1), "list": &[]any{int64(1), "two", nil}, "empty": &[]any{},
			"object": Hash{"a": int64(1)}, "again": &[]any{int64(2)}} {
			if got, ok := d[key]; !ok || !reflect.DeepEqual(got, want) {
				t.Errorf("%s: %s is %#v, want %#v", name, key, got, want)
			}
		}
		if h := d["huge"]; h != int64(5000000000) && h != "5000000000" { // text in the form for any machine
			t.Errorf("%s: huge is %#v", name, h)
		}
		if x := d["real"]; x != 1.5 && x != "1.5" {
			t.Errorf("%s: real is %#v", name, x)
		}
		if d["one"].(Hash)["name"] = "changed"; d["two"].(Hash)["name"] != "changed" {
			t.Error(name, "a value in two places became two values")
		}
		if l := d["loop"].(List); (*l)[0] != l {
			t.Error(name, "a list in itself")
		}
	}
}

func TestReadRefuses(t *testing.T) {
	whole := file(t, "native.bin")
	for n := range whole {
		if _, err := Read(whole[:n]); !errors.Is(err, ErrFormat) {
			t.Fatalf("cut at %d: %v", n, err)
		}
	}
	head := string(whole[:15])
	for name, s := range map[string]string{
		"text":        "PK\x03\x04 something else",
		"encrypted":   "Salted__0123456789",
		"more":        string(whole) + "x",
		"long list":   head + "\x02\xff\xff\xff\x7f",
		"long text":   head + "\x01\xff\xff\xff\xff",
		"false end":   head + "\x00\x00\x00\x00\x09",
		"deep":        head + strings.Repeat("\x04", 5000) + "\x05",
		"many":        head + "\x02\x40\x42\x0f\x00" + strings.Repeat("\x05", 1_000_000),
		"hook":        head + "\x13\x00",
		"unknown":     head + "\x7f",
		"other sizes": head[:11] + "\x04\x03\x08\x08\x05",
	} {
		if _, err := Read([]byte(s)); !errors.Is(err, ErrFormat) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := Read(file(t, "code.bin")); !errors.Is(err, ErrFormat) {
		t.Error("code:", err)
	}
	if _, err := Read(make([]byte, MaxSize+1)); err == nil {
		t.Error("too large")
	}
}

func FuzzRead(f *testing.F) {
	for _, name := range []string{"native.bin", "network.bin", "file.bin", "code.bin"} {
		f.Add(file(f, name))
	}
	f.Fuzz(func(_ *testing.T, b []byte) { _, _ = Read(b) })
}
