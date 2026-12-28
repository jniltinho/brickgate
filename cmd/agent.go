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

	"brickgate/internal/agent"
	"brickgate/internal/fwlog"
	"brickgate/internal/server"
)

func init() {
	var socket, dir, account, logDir string
	var logDays int
	var logSize int64
	c := &cobra.Command{
		Use: "agent", Short: "Apply the configuration to this machine (root)", Args: cobra.NoArgs,
		Long: "Applies the configuration to this machine. It needs root and REPLACES the packet filter and the network settings that\nbrickgate made on the machine:\nwhat no rule allows is dropped from the first configuration on.",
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
			go a.Resolve(ctx)
			go a.Announce(ctx)
			go a.FollowUpdates(ctx)
			a.Log = &fwlog.Writer{Dir: logDir, Group: gid, Days: logDays, Size: logSize << 20}
			go func() {
				for ctx.Err() == nil {
					if err := a.FollowLog(ctx, 0); err != nil {
						slog.Error("the firewall log cannot be read", "err", err)
					}
					select {
					case <-ctx.Done():
					case <-time.After(10 * time.Second):
					}
				}
			}()
			slog.Info("agent started", "socket", socket, "revision", a.Status().Revision, "version", server.Version)
			return a.Serve(ctx, socket, gid, 0, uint32(uid))
		},
	}
	c.Flags().StringVar(&socket, "socket", "/run/brickgate/agent.sock", "socket for the console")
	c.Flags().StringVar(&dir, "state-dir", stateDir, "where the last confirmed configuration is kept")
	c.Flags().StringVar(&logDir, "log-dir", "/var/log/brickgate", "where the firewall log is written")
	c.Flags().IntVar(&logDays, "log-days", 30, "days that the firewall log is kept")
	c.Flags().Int64Var(&logSize, "log-size", 1024, "largest size of the firewall log, in MiB; the oldest part is removed")
	c.Flags().StringVar(&account, "user", "brickgate", "user of the console process, the only one accepted besides root")
	root.AddCommand(c)
}
