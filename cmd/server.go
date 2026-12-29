package cmd

import (
	"context"
	"log/slog"
	"os/signal"
	"syscall"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/spf13/cobra"

	"brickgate/internal/server"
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
			tlsConfig, err := server.TLSConfig(cfg)
			if err != nil {
				return err
			}
			server.ServeCertificate(tlsConfig, s, cfg.TLSCertFile != "")
			ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			if err := s.Start(); err != nil {
				slog.Error("the agent and the database could not be brought together", "err", err) // the console shows it at the first change
			}
			go s.Watch(ctx)
			go s.Monitor(ctx)
			go s.FollowUsage(ctx)
			go s.FollowLists(ctx)
			go s.FollowIPS(ctx)
			go s.Notify(ctx)
			slog.Info("console started", "url", "https://"+cfg.Addr, "version", server.Version)
			return echo.StartConfig{Address: cfg.Addr, HideBanner: true, HidePort: true, TLSConfig: tlsConfig, GracefulTimeout: 15 * time.Second, BeforeServeFunc: server.NoteAccepted}.Start(ctx, server.New(s))
		},
	})
}
