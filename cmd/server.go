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
			s, cfg, err := openService()
			if err != nil {
				return err
			}
			defer s.Store.Close()
			// shortcut: loopback only, until the allowed networks are checked (task 7.2)
			if a, err := netip.ParseAddrPort(cfg.Addr); err != nil || !a.Addr().IsLoopback() {
				return fmt.Errorf("addr %q: only a loopback address is accepted until the console checks its allowed networks", cfg.Addr)
			}
			tlsConfig, err := server.TLSConfig(cfg)
			if err != nil {
				return err
			}
			ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			if err := s.Start(); err != nil {
				slog.Error("the agent and the database could not be brought together", "err", err) // the console shows it at the first change
			}
			slog.Info("console started", "url", "https://"+cfg.Addr, "version", server.Version)
			return echo.StartConfig{Address: cfg.Addr, HideBanner: true, HidePort: true, TLSConfig: tlsConfig, GracefulTimeout: 15 * time.Second, BeforeServeFunc: server.NoteAccepted}.Start(ctx, server.New(s))
		},
	})
}
