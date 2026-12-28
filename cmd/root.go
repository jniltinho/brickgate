// Package cmd is the command line of go-astaro.
package cmd

import (
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"

	"go-astaro/internal/agent"
	"go-astaro/internal/config"
	"go-astaro/internal/server"
	"go-astaro/internal/service"
	"go-astaro/internal/store"
)

var configFile string

var root = &cobra.Command{
	Use:           "go-astaro",
	Short:         "Network firewall for Debian with a web console",
	SilenceUsage:  true,
	SilenceErrors: true,
}

// Execute runs the command line.
func Execute() {
	root.PersistentFlags().StringVarP(&configFile, "config", "c", os.Getenv("GO_ASTARO_CONFIG"), "settings file (TOML); GO_ASTARO_* variables override it")
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func loadConfig() (config.Config, error) { return config.Load(configFile) }

// openService loads the settings and opens the database.
func openService() (*service.Service, config.Config, error) {
	cfg, err := loadConfig()
	if err != nil {
		return nil, cfg, err
	}
	st, err := store.Open(cfg)
	if err != nil {
		return nil, cfg, err
	}
	if os.Geteuid() == 0 && cfg.DBDriver != "mariadb" {
		if err := likeDirectory(cfg.DataDir); err != nil {
			return nil, cfg, err
		}
	}
	s := service.New(st, time.Duration(cfg.IdleMinutes)*time.Minute)
	s.Machine.DataDir, s.Machine.LogDir, s.Machine.Version = cfg.DataDir, cfg.LogDir, server.Version
	if cfg.AgentSocket != "" {
		s.Agent = agent.NewClient(cfg.AgentSocket)
	}
	return s, cfg, nil
}
