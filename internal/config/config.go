// Package config loads the process settings from a TOML file and GO_ASTARO_* environment variables. The
// configuration of the firewall itself is not here: it lives in the database.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/pelletier/go-toml/v2"
)

// Config is the process settings; the environment overrides the file.
type Config struct {
	Addr    string `toml:"addr"`
	DataDir string `toml:"data_dir"`
	// DBDriver is "sqlite" (a file in DataDir) or "mariadb" (DBDSN). DBDSN carries a password: never log it.
	DBDriver string `toml:"db_driver"`
	DBDSN    string `toml:"db_dsn"`
	// AgentSocket is where the agent listens. Without it the configuration is stored and nothing applies it.
	AgentSocket string `toml:"agent_socket"`
	// LogDir is where the agent writes the firewall log.
	LogDir string `toml:"log_dir"`
	// IdleMinutes ends a session without activity of its user.
	IdleMinutes int `toml:"idle_minutes"`
	// TLSCertFile and TLSKeyFile are the console's certificate; without them it is self-signed, for this machine and
	// TLSHosts (names and addresses, comma separated).
	TLSCertFile string `toml:"tls_cert_file"`
	TLSKeyFile  string `toml:"tls_key_file"`
	TLSHosts    string `toml:"tls_hosts"`
}

// Load reads path (defaults only when empty) and applies the environment.
func Load(path string) (Config, error) {
	c := Config{Addr: "127.0.0.1:4444", DataDir: "/var/lib/go-astaro", DBDriver: "sqlite", IdleMinutes: 30, LogDir: "/var/log/go-astaro"}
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
	for name, p := range map[string]*string{"ADDR": &c.Addr, "DATA_DIR": &c.DataDir, "DB_DRIVER": &c.DBDriver, "DB_DSN": &c.DBDSN, "AGENT_SOCKET": &c.AgentSocket, "LOG_DIR": &c.LogDir,
		"TLS_CERT_FILE": &c.TLSCertFile, "TLS_KEY_FILE": &c.TLSKeyFile, "TLS_HOSTS": &c.TLSHosts} {
		if v, ok := os.LookupEnv("GO_ASTARO_" + name); ok {
			*p = v
		}
	}
	if v, ok := os.LookupEnv("GO_ASTARO_IDLE_MINUTES"); ok {
		n, err := strconv.Atoi(v)
		if err != nil {
			return c, fmt.Errorf("GO_ASTARO_IDLE_MINUTES: %q is not a number", v)
		}
		c.IdleMinutes = n
	}
	switch {
	case c.IdleMinutes < 1 || c.IdleMinutes > 1440:
		return c, errors.New("idle_minutes goes from 1 to 1440")
	case c.DBDriver != "sqlite" && c.DBDriver != "mariadb":
		return c, fmt.Errorf("db_driver: %q is not sqlite or mariadb", c.DBDriver)
	case c.DBDriver == "mariadb" && c.DBDSN == "":
		return c, errors.New("db_driver \"mariadb\" needs db_dsn")
	case (c.TLSCertFile == "") != (c.TLSKeyFile == ""):
		return c, errors.New("tls_cert_file and tls_key_file go together: set both, or neither for a self-signed certificate")
	}
	return c, nil
}
