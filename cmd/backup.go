package cmd

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"syscall"

	"github.com/spf13/cobra"

	"go-astaro/internal/agent"
	"go-astaro/internal/backup"
	"go-astaro/internal/store"
)

const stateDir = "/var/lib/go-astaro-agent"

func init() {
	var state, comment string
	var stored bool
	save := &cobra.Command{
		Use: "backup FILE", Short: "Write a complete backup, with the keys of the VPN (root)", Args: cobra.MaximumNArgs(1),
		Long: "Writes a complete backup, encrypted with a passphrase: a machine restored from it accepts the VPN client files that were\ndelivered before. The console cannot make one, because it never has the keys of the VPN.\nThe passphrase is asked, or read from the first line of the standard input; it is never an argument.",
		RunE: func(_ *cobra.Command, args []string) error {
			if os.Geteuid() != 0 {
				return errors.New("a complete backup has the keys of the VPN: only root can make it")
			}
			s, _, err := openService()
			if err != nil {
				return err
			}
			defer s.Store.Close()
			if stored {
				_, err := s.CreateBackup("root", comment, false)
				return err
			}
			if len(args) == 0 {
				return errors.New("the name of the file is missing")
			}
			c, err := s.BackupContent("root", comment)
			if err != nil {
				return err
			}
			if c.VPN, err = agent.ReadKeys(state); err != nil {
				return err
			}
			passphrase, err := readSecret("Passphrase", backup.MinPassphrase, true)
			if err != nil {
				return err
			}
			packed, err := backup.Pack(c)
			if err != nil {
				return err
			}
			file, err := backup.Seal(packed, passphrase)
			if err != nil {
				return err
			}
			f, err := os.OpenFile(args[0], os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
			if errors.Is(err, fs.ErrExist) {
				return fmt.Errorf("%s exists already", args[0])
			}
			if err != nil {
				return err
			}
			_, err = f.Write(file)
			if err := errors.Join(err, f.Sync(), f.Close()); err != nil {
				return errors.Join(err, os.Remove(args[0]))
			}
			fmt.Printf("%s: %d objects, %d accounts, %d files of the VPN\n", args[0], len(c.Document.Objects), len(c.Accounts), len(c.VPN))
			return nil
		},
	}
	save.Flags().BoolVar(&stored, "stored", false, "only add a copy to the list of the console, without the keys of the VPN")
	save.Flags().StringVar(&comment, "comment", "", "what the backup is for")

	var cards []string
	var keepNetwork bool
	restore := &cobra.Command{
		Use: "restore FILE", Short: "Build this machine again from a backup (root)", Args: cobra.ExactArgs(1),
		Long: "Builds a new machine again from a backup, instead of the setup. On a machine in use, restore in the console.\nThe passphrase is asked, or read from the first line of the standard input; it is never an argument.",
		RunE: func(_ *cobra.Command, args []string) error {
			if err := asRoot(); err != nil {
				return err
			}
			names := map[string]string{}
			for _, x := range cards {
				from, to, ok := strings.Cut(x, "=")
				if !ok || from == "" || to == "" {
					return fmt.Errorf("--card %q is not OLD=NEW, or OLD=- to switch the interface off", x)
				}
				names[from] = to
			}
			s, cfg, err := openService()
			if err != nil {
				return err
			}
			defer s.Store.Close()
			if a, err := s.Store.Accounts(); err != nil {
				return err
			} else if len(a) > 0 {
				return errors.New("this machine is in use: restore the backup in the console")
			}
			st, err := os.Stat(args[0])
			if err != nil {
				return err
			}
			if st.Size() > backup.MaxSize {
				return backup.ErrFormat
			}
			file, err := os.ReadFile(args[0])
			if err != nil {
				return err
			}
			passphrase, err := readSecret("Passphrase", 0, false)
			if err != nil {
				return err
			}
			c, err := s.OpenBackup(0, file, passphrase)
			if err != nil {
				return err
			}
			// the plan asks the agent for the cards; without a configuration it changes nothing
			client, ok := s.Agent.(*agent.Client)
			if !ok {
				return errors.New("the settings name no agent_socket: this machine cannot be configured")
			}
			if err := (first{s: s, state: state}).startAgent(client); err != nil {
				return err
			}
			used := false
			defer func() {
				if !used && !continuing(s, state) {
					_ = systemctl("stop", "go-astaro-agent.service")
				}
			}()
			// first a plan as if there were no keys: nothing is written for a backup that cannot be used
			plan, err := s.PlanRestore(c, names)
			if err != nil {
				return err
			}
			if len(plan.Missing) > 0 {
				return fmt.Errorf("this machine has no %s: say which card replaces each one with --card OLD=NEW, or --card OLD=- to switch the interface off", strings.Join(plan.Missing, ", "))
			}
			if len(c.VPN) > 0 {
				if err := agent.WriteKeys(state, c.VPN); err != nil {
					return err
				}
				if plan, err = s.PlanRestore(c, names); err != nil {
					return err
				}
			}
			f := first{s: s, state: state, keepNetwork: keepNetwork, done: func() error { return nil },
				apply: func() (store.Revision, error) { return s.RestoreBackup("root", "command line", plan) }}
			used = true // from here on, it stops the agent itself
			if err := f.run(); err != nil {
				return err
			}
			if plan.NewFiles {
				fmt.Println("The backup has no keys of the VPN: every user needs a new client file.")
			}
			fmt.Printf("Restored. Sign in at port %s with an account of the backup: %s\n", cfg.Addr[strings.LastIndex(cfg.Addr, ":")+1:], strings.Join(plan.Accounts, ", "))
			return nil
		},
	}
	restore.Flags().StringArrayVar(&cards, "card", nil, "OLD=NEW: the network card that replaces one of the backup")
	restore.Flags().BoolVar(&keepNetwork, "keep-network", false, "take no card over that the backup does not configure")
	for _, c := range []*cobra.Command{save, restore} {
		c.Flags().StringVar(&state, "state-dir", stateDir, "directory of the agent")
		root.AddCommand(c)
	}
}

// likeDirectory gives the files that root made in a directory to its owner: the console could not write them.
func likeDirectory(dir string) error {
	st, err := os.Stat(dir)
	if err != nil {
		return err
	}
	owner := st.Sys().(*syscall.Stat_t)
	list, err := os.ReadDir(dir)
	for _, f := range list {
		if err == nil {
			err = os.Lchown(dir+"/"+f.Name(), int(owner.Uid), int(owner.Gid))
		}
	}
	return err
}
