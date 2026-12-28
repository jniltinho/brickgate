package cmd

import (
	"errors"
	"os"

	"github.com/spf13/cobra"

	"go-astaro/internal/agent"
)

func init() {
	var state string
	boot := &cobra.Command{
		Use: "boot", Short: "Load the last confirmed configuration before the network starts (go-astaro-boot.service)", Args: cobra.NoArgs, Hidden: true,
		RunE: func(*cobra.Command, []string) error { return agent.Boot(agent.Linux{}, state) },
	}
	back := &cobra.Command{
		Use: "give-back", Short: "Return the network to how it was before the setup (removal of the package)", Args: cobra.NoArgs, Hidden: true,
		RunE: func(*cobra.Command, []string) error {
			if err := asRoot(); err != nil {
				return err
			}
			return agent.GiveBack(agent.Linux{}, state)
		},
	}
	for _, c := range []*cobra.Command{boot, back} {
		c.Flags().StringVar(&state, "state-dir", stateDir, "directory of the agent")
		root.AddCommand(c)
	}
}

func asRoot() error {
	if os.Geteuid() != 0 {
		return errors.New("only root can do this")
	}
	return nil
}
