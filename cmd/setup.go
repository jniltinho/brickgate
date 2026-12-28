package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"golang.org/x/term"

	"go-astaro/internal/model"
	"go-astaro/internal/service"
	"go-astaro/internal/store"
)

func init() {
	var username, allow, ssh string
	c := &cobra.Command{
		Use: "setup", Short: "First setup: the administrator and the network that reaches the console", Args: cobra.NoArgs,
		Long: "First setup: creates the administrator and says which network reaches the console.\nThe password is asked, or read from the first line of the standard input; it is never an argument.",
		RunE: func(*cobra.Command, []string) error {
			network, err := netip.ParsePrefix(allow)
			if err != nil {
				return fmt.Errorf("--allow %q is not a network such as 192.0.2.0/24", allow)
			}
			shell, err := netip.ParsePrefix(ssh)
			if err != nil && ssh != "" {
				return fmt.Errorf("--ssh %q is not a network such as 192.0.2.0/24", ssh)
			}
			s, _, err := openService()
			if err != nil {
				return err
			}
			defer s.Store.Close()
			if a, err := s.Store.Accounts(); err != nil {
				return err
			} else if len(a) > 0 {
				return errors.New("the setup was already done")
			}
			password, err := readSecret("Password", service.MinPassword, true)
			if err != nil {
				return err
			}
			if _, err := s.Change("setup", "command line", func(d *model.Document) error {
				if c := d.Index()["console"].Data.(*model.Console); len(c.Networks) == 0 { // else set by a setup that stopped before the account
					c.Networks = []model.ID{"administration"}
					if err := d.Put(definition("administration", "Administration", network)); err != nil {
						return err
					}
				}
				if s := d.Index()["shell"].Data.(*model.Shell); ssh != "" && len(s.Networks) == 0 {
					s.Networks = []model.ID{"administration"}
					if shell != network {
						s.Networks = []model.ID{"administration-ssh"}
						return d.Put(definition("administration-ssh", "Administration (SSH)", shell))
					}
				}
				return nil
			}); err != nil {
				return err
			}
			// the account comes last: it is what marks the setup as done
			if _, err := s.SaveAccount(0, service.AccountInput{Username: username, Role: store.Admin, Enabled: true, Password: password}, ""); err != nil {
				return err
			}
			fmt.Printf("Administrator %q created. Start the console with: go-astaro server\n", username)
			return nil
		},
	}
	c.Flags().StringVar(&username, "user", "admin", "name of the administrator")
	c.Flags().StringVar(&allow, "allow", "", "network that reaches the console, such as 192.0.2.0/24")
	c.Flags().StringVar(&ssh, "ssh", "", "network that reaches SSH; nobody without it, not even who runs this over SSH")
	_ = c.MarkFlagRequired("allow")
	root.AddCommand(c)
}

func definition(id model.ID, name string, p netip.Prefix) model.Object {
	n := &model.Network{IPv4: p}
	if p.Addr().Is6() {
		n = &model.Network{IPv6: p}
	}
	return model.Object{ID: id, Kind: "network", Name: name, Data: n}
}

// readSecret asks, twice for a new one, or reads the first line of the standard input.
func readSecret(what string, least int, isNew bool) (string, error) {
	in := int(os.Stdin.Fd())
	if !term.IsTerminal(in) {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && err != io.EOF {
			return "", err
		}
		return strings.TrimRight(line, "\r\n"), nil
	}
	ask := func(label string) (string, error) {
		fmt.Fprint(os.Stderr, label)
		b, err := term.ReadPassword(in)
		fmt.Fprintln(os.Stderr)
		return string(b), err
	}
	if !isNew {
		return ask(what + ": ")
	}
	first, err := ask(fmt.Sprintf("%s (at least %d characters): ", what, least))
	if err != nil {
		return "", err
	}
	again, err := ask("Again: ")
	if err != nil {
		return "", err
	}
	if first != again {
		return "", errors.New("the two are different")
	}
	return first, nil
}
