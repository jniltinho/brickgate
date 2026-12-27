package cmd

import (
	"context"
	"fmt"
	"log/slog"
	"net/netip"
	"os/signal"
	"syscall"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/spf13/cobra"

	"go-astaro/internal/server"
)

func init() {
	root.AddCommand(&cobra.Command{
		Use: "server", Short: "Serve the web console", Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			// shortcut: loopback only, until sign-in and allowed networks exist (tasks 7.1 and 7.2)
			if a, err := netip.ParseAddrPort(cfg.Addr); err != nil || !a.Addr().IsLoopback() {
				return fmt.Errorf("addr %q: only a loopback address is accepted while the console has no sign-in", cfg.Addr)
			}
			tlsConfig, err := server.TLSConfig(cfg)
			if err != nil {
				return err
			}
			ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			slog.Info("console started", "url", "https://"+cfg.Addr, "version", server.Version)
			return echo.StartConfig{Address: cfg.Addr, HideBanner: true, HidePort: true, TLSConfig: tlsConfig, GracefulTimeout: 15 * time.Second}.Start(ctx, server.New())
		},
	})
}
