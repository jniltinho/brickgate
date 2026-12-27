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
	var username, allow string
	c := &cobra.Command{
		Use: "setup", Short: "First setup: the administrator and the network that reaches the console", Args: cobra.NoArgs,
		Long: "First setup: creates the administrator and says which network reaches the console.\nThe password is asked, or read from the first line of the standard input; it is never an argument.",
		RunE: func(*cobra.Command, []string) error {
			network, err := netip.ParsePrefix(allow)
			if err != nil {
				return fmt.Errorf("--allow %q is not a network such as 192.0.2.0/24", allow)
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
			password, err := readPassword()
			if err != nil {
				return err
			}
			data := &model.Network{}
			if network.Addr().Is4() {
				data.IPv4 = network
			} else {
				data.IPv6 = network
			}
			if _, err := s.Change("setup", "command line", func(d *model.Document) error {
				for _, o := range d.Objects {
					if o.Kind == "console" && len(o.Data.(*model.Console).Networks) == 0 {
						o.Data.(*model.Console).Networks = []model.ID{"administration"}
						return d.Put(model.Object{ID: "administration", Kind: "network", Name: "Administration", Data: data})
					}
				}
				return nil // the network was set by a setup that stopped before the account
			}); err != nil {
				return err
			}
			// the account comes last: it is what marks the setup as done
			if _, err := s.SaveAccount(0, service.AccountInput{Username: username, Role: store.Admin, Enabled: true, Password: password}); err != nil {
				return err
			}
			fmt.Printf("Administrator %q created. Start the console with: go-astaro server\n", username)
			return nil
		},
	}
	c.Flags().StringVar(&username, "user", "admin", "name of the administrator")
	c.Flags().StringVar(&allow, "allow", "", "network that reaches the console, such as 192.0.2.0/24")
	_ = c.MarkFlagRequired("allow")
	root.AddCommand(c)
}

func readPassword() (string, error) {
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
	first, err := ask(fmt.Sprintf("Password (at least %d characters): ", service.MinPassword))
	if err != nil {
		return "", err
	}
	again, err := ask("Again: ")
	if err != nil {
		return "", err
	}
	if first != again {
		return "", errors.New("the passwords are different")
	}
	return first, nil
}
