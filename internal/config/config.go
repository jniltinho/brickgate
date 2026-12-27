// Package config loads the process settings from a TOML file and GO_ASTARO_* environment variables. The
// configuration of the firewall itself is not here: it lives in the database.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"

	"github.com/pelletier/go-toml/v2"
)

// Config is the process settings; the environment overrides the file.
type Config struct {
	Addr    string `toml:"addr"`
	DataDir string `toml:"data_dir"`
	// DBDriver is "sqlite" (a file in DataDir) or "mariadb" (DBDSN). DBDSN carries a password: never log it.
	DBDriver string `toml:"db_driver"`
	DBDSN    string `toml:"db_dsn"`
}

// Load reads path (defaults only when empty) and applies the environment.
func Load(path string) (Config, error) {
	c := Config{Addr: "127.0.0.1:4444", DataDir: "/var/lib/go-astaro", DBDriver: "sqlite"}
	if path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			return c, err
		}
		if err := toml.NewDecoder(bytes.NewReader(b)).DisallowUnknownFields().Decode(&c); err != nil {
			var sm *toml.StrictMissingError
			if errors.As(err, &sm) {
				return c, fmt.Errorf("%s: unknown key\n%s", path, sm.String())
			}
			return c, fmt.Errorf("%s: %w", path, err)
		}
	}
	for name, p := range map[string]*string{"ADDR": &c.Addr, "DATA_DIR": &c.DataDir, "DB_DRIVER": &c.DBDriver, "DB_DSN": &c.DBDSN} {
		if v, ok := os.LookupEnv("GO_ASTARO_" + name); ok {
			*p = v
		}
	}
	switch {
	case c.DBDriver != "sqlite" && c.DBDriver != "mariadb":
		return c, fmt.Errorf("db_driver: %q is not sqlite or mariadb", c.DBDriver)
	case c.DBDriver == "mariadb" && c.DBDSN == "":
		return c, errors.New("db_driver \"mariadb\" needs db_dsn")
	}
	return c, nil
}
