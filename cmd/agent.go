package cmd

import (
	"context"
	"fmt"
	"log/slog"
	"os/signal"
	"os/user"
	"strconv"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"go-astaro/internal/agent"
	"go-astaro/internal/server"
)

func init() {
	var socket, dir, account string
	c := &cobra.Command{
		Use: "agent", Short: "Apply the configuration to this machine (root)", Args: cobra.NoArgs,
		Long: "Applies the configuration to this machine. It needs root and REPLACES the packet filter and the network settings that\ngo-astaro made on the machine:\nwhat no rule allows is dropped from the first configuration on.",
		RunE: func(*cobra.Command, []string) error {
			u, err := user.Lookup(account)
			if err != nil {
				return err
			}
			uid, err1 := strconv.ParseUint(u.Uid, 10, 32)
			gid, err2 := strconv.Atoi(u.Gid)
			if err1 != nil || err2 != nil {
				return fmt.Errorf("the user %s has no numeric id", account)
			}
			a, err := agent.New(agent.Linux{}, dir, time.Minute)
			if err != nil {
				return err
			}
			ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
			defer stop()
			defer a.Close()
			go a.Watch(ctx)
			slog.Info("agent started", "socket", socket, "revision", a.Status().Revision, "version", server.Version)
			return a.Serve(ctx, socket, gid, 0, uint32(uid))
		},
	}
	c.Flags().StringVar(&socket, "socket", "/run/go-astaro/agent.sock", "socket for the console")
	c.Flags().StringVar(&dir, "state-dir", "/var/lib/go-astaro-agent", "where the last confirmed configuration is kept")
	c.Flags().StringVar(&account, "user", "go-astaro", "user of the console process, the only one accepted besides root")
	root.AddCommand(c)
}
