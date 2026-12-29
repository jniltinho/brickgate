package cmd

import (
	"errors"
	"strconv"
	"syscall"
	"unsafe"

	"github.com/spf13/cobra"
	"golang.org/x/sys/unix"

	"brickgate/internal/agent"
	"brickgate/internal/ips"
)

func init() {
	root.AddCommand(&cobra.Command{
		Use: "ips-engine test|run QUEUE", Short: "Run the engine of the intrusion prevention (brickgate-ips@.service)", Args: cobra.ExactArgs(2), Hidden: true,
		RunE: func(_ *cobra.Command, args []string) error {
			first, err := strconv.Atoi(args[1])
			if err != nil {
				return err
			}
			switch args[0] {
			case "test":
				return ips.Test(agent.EngineDir(first))
			case "run":
				return ips.Run(agent.EngineDir(first), agent.EngineSocket(first), dropRights)
			}
			return errors.New("test or run")
		},
	})
}

// dropRights gives up every capability of this process, in all its threads.
func dropRights() error {
	head := unix.CapUserHeader{Version: unix.LINUX_CAPABILITY_VERSION_3}
	var none [2]unix.CapUserData
	if _, _, err := syscall.AllThreadsSyscall(unix.SYS_CAPSET, uintptr(unsafe.Pointer(&head)), uintptr(unsafe.Pointer(&none[0])), 0); err != 0 {
		return err
	}
	return nil
}
