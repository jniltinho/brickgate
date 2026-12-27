package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	f := filepath.Join(t.TempDir(), "c.toml")
	write := func(s string) { os.WriteFile(f, []byte(s), 0o600) }

	write("addr = \"127.0.0.1:1\"\ndata_dir = \"/x\"\n")
	t.Setenv("GO_ASTARO_ADDR", "127.0.0.1:2")
	if c, err := Load(f); err != nil || c.Addr != "127.0.0.1:2" || c.DataDir != "/x" || c.DBDriver != "sqlite" {
		t.Fatalf("environment over file over defaults: %+v %v", c, err)
	}
	for text, want := range map[string]string{
		"adr = \"x\"\n":             "adr",
		"db_driver = \"oracle\"\n":  "oracle",
		"idle_minutes = 0\n":        "idle_minutes",
		"db_driver = \"mariadb\"\n": "db_dsn",
		"tls_cert_file = \"c\"\n":   "tls_key_file",
	} {
		write(text)
		if _, err := Load(f); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: error must name %q: %v", text, want, err)
		}
	}
}

// The example file is the documentation of the defaults: it must load, and change nothing.
func TestExampleIsTheDefaults(t *testing.T) {
	def, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if ex, err := Load("../../config.toml.example"); err != nil || ex != def {
		t.Fatalf("config.toml.example: %v\n%+v\n%+v", err, ex, def)
	}
}
