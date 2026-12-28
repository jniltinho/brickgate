package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"brickgate/internal/server"
)

func init() {
	root.AddCommand(&cobra.Command{
		Use: "version", Short: "Print the version", Args: cobra.NoArgs,
		Run: func(*cobra.Command, []string) { fmt.Println("brickgate", server.Version) },
	})
}
