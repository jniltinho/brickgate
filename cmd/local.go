package cmd

import (
	"errors"
	"fmt"
	"net/netip"
	"os"
	"strconv"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"brickgate/internal/model"
	"brickgate/internal/service"
	"brickgate/internal/store"
)

// local is a command of who sits at the machine: root, with the database open.
func local(use, short string, args cobra.PositionalArgs, run func(s *service.Service, args []string) error) *cobra.Command {
	return &cobra.Command{Use: use, Short: short + " (root)", Args: args, RunE: func(_ *cobra.Command, args []string) error {
		if err := asRoot(); err != nil {
			return err
		}
		s, _, err := openService()
		if err != nil {
			return err
		}
		defer s.Store.Close()
		return run(s, args)
	}}
}

func init() {
	status := local("status", "What is in use", cobra.NoArgs, func(s *service.Service, _ []string) error {
		_, r, w, err := s.Current()
		if err != nil {
			return err
		}
		if r.Number == 0 {
			fmt.Println("not set up: run brickgate setup")
			return nil
		}
		fmt.Printf("revision     %d (%s) of %s, by %s\n", r.Number, r.State, time.UnixMilli(r.At).Format(time.DateTime), r.Author)
		if w != nil {
			fmt.Printf("waiting      undone in %.0f seconds: brickgate confirm, or brickgate rollback\n", w.Remaining)
		}
		if s.Agent == nil {
			fmt.Println("agent        none: the configuration is only stored")
			return nil
		}
		vpn, err := s.Agent.VPN(0)
		if err != nil {
			return err
		}
		traffic, err := s.Agent.Traffic()
		if err != nil {
			return err
		}
		fmt.Printf("agent        answers; %d packets allowed, %d blocked since it started\n", traffic.Allowed, traffic.Blocked)
		switch {
		case vpn.Running:
			fmt.Printf("OpenVPN      active, %d connected\n", len(vpn.Connections))
		case vpn.Problem != "":
			fmt.Println("OpenVPN      failed:", vpn.Problem)
		default:
			fmt.Println("OpenVPN      off")
		}
		if traffic.LogProblem != "" {
			return errors.New("the firewall log cannot be written: " + traffic.LogProblem)
		}
		return nil
	})
	confirm := local("confirm", "Make the waiting change final", cobra.NoArgs, func(s *service.Service, _ []string) error {
		_, r, w, err := s.Current()
		if err != nil {
			return err
		}
		if w == nil {
			return errors.New("no change is waiting")
		}
		if err := s.Confirm(r.Number, time.Now()); err != nil {
			return err
		}
		s.Record("root", "command line", fmt.Sprintf("confirm revision %d", r.Number), "accepted")
		return nil
	})
	rollback := local("rollback [REVISION]", "Undo the waiting change or, without one, return to the revision before or to the given one", cobra.MaximumNArgs(1), func(s *service.Service, args []string) error {
		_, r, w, err := s.Current()
		if err != nil {
			return err
		}
		if w != nil && len(args) == 0 {
			if err := s.Undo(r.Number); err != nil {
				return err
			}
			fmt.Printf("Revision %d was undone.\n", r.Number)
			return nil
		}
		var to uint64
		if len(args) > 0 {
			if to, err = strconv.ParseUint(args[0], 10, 32); err != nil {
				return fmt.Errorf("%q is not the number of a revision", args[0])
			}
		} else {
			list, err := s.Store.Revisions(r.Number, 50)
			if err != nil {
				return err
			}
			for _, x := range list {
				if x.State == store.Active {
					to = x.Number
					break
				}
			}
			if to == 0 {
				return errors.New("there is no revision before this one")
			}
		}
		n, err := s.Restore("root", "command line", to)
		if err != nil {
			return err
		}
		return keep(s, n, fmt.Sprintf("The configuration of revision %d is in use again, as revision %d.", to, n.Number))
	})

	var allow, ssh string
	reset := local("reset", "Open the console, and SSH, for one network", cobra.NoArgs, func(s *service.Service, _ []string) error {
		networks := map[string]netip.Prefix{}
		for name, text := range map[string]string{"console": allow, "shell": ssh} {
			if text == "" {
				continue
			}
			p, err := netip.ParsePrefix(text)
			if err != nil {
				return fmt.Errorf("%q is not a network such as 192.0.2.0/24", text)
			}
			networks[name] = p
		}
		if len(networks) == 0 {
			return errors.New("give --allow, --ssh or both")
		}
		r, err := s.Change("root", "command line", func(d *model.Document) error {
			for name, p := range networks {
				id := model.ID("reset-" + name)
				o := service.Definition(id, "Access reset ("+name+")", p)
				if old := d.Index()[id]; old != nil {
					o.Version = old.Version
				}
				if err := d.Put(o); err != nil {
					return err
				}
				switch x := d.Index()[model.ID(name)].Data.(type) {
				case *model.Console:
					x.Networks, x.AllowAny, x.Before = []model.ID{id}, false, nil
				case *model.Shell:
					x.Networks, x.Off = []model.ID{id}, false
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		return keep(s, r, "Done.")
	})
	reset.Flags().StringVar(&allow, "allow", "", "network that reaches the console, such as 192.0.2.0/24")
	reset.Flags().StringVar(&ssh, "ssh", "", "network that reaches SSH")
	access := &cobra.Command{Use: "access", Short: "Who reaches this machine"}
	access.AddCommand(reset, local("open", "Let every address on every card reach the console, until access restrict", cobra.NoArgs, func(s *service.Service, _ []string) error {
		r, err := s.Change("root", "command line", func(d *model.Document) error {
			d.Index()["console"].Data.(*model.Console).Open()
			return nil
		})
		if err != nil {
			return err
		}
		return keep(s, r, "Every address reaches the console now, also from the Internet. Return with: brickgate access restrict")
	}), local("restrict", "Return to who reached the console before access open", cobra.NoArgs, func(s *service.Service, _ []string) error {
		r, err := s.Change("root", "command line", func(d *model.Document) error {
			c := d.Index()["console"].Data.(*model.Console)
			if !c.Opened() {
				return errors.New("the console was not opened with access open")
			}
			c.Restrict()
			return nil
		})
		if err != nil {
			return err
		}
		return keep(s, r, "Only the networks of before reach the console again.")
	}))

	user := &cobra.Command{Use: "user", Short: "Accounts of the console and the VPN"}
	user.AddCommand(local("list", "List the accounts", cobra.NoArgs, func(s *service.Service, _ []string) error {
		list, err := s.Store.Accounts()
		if err != nil {
			return err
		}
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "USER\tCONSOLE\tVPN\tON")
		for _, a := range list {
			fmt.Fprintf(w, "%s\t%s\t%v\t%v\n", a.Username, a.Role, a.VPN, a.Enabled)
		}
		return w.Flush()
	}), local("password USER", "Set a password, asked or read from the standard input; the sessions of the user end, and the second factor is removed", cobra.ExactArgs(1), func(s *service.Service, args []string) error {
		a, err := s.Store.AccountByName(args[0])
		if err != nil {
			return err
		}
		if a == nil {
			return fmt.Errorf("there is no user %q", args[0])
		}
		password, err := readSecret("New password", service.MinPassword, true)
		if err != nil {
			return err
		}
		if password == "" {
			return errors.New("the password is empty")
		}
		if _, err := s.SaveAccount(a.ID, service.AccountInput{Username: a.Username, FullName: a.FullName, Role: a.Role, Enabled: a.Enabled, VPN: a.VPN, Password: password}, ""); err != nil {
			return err
		}
		s.Record("root", "command line", "set the password of "+a.Username, "accepted")
		if a.SecondFactor { // who comes to the machine for a password has lost more than that
			return s.RemoveFactor(a, "root", "command line")
		}
		return nil
	}))
	root.AddCommand(status, confirm, rollback, access, user)
}

// keep confirms at once: who sits at the machine is not cut off by a change of the network.
func keep(s *service.Service, r store.Revision, done string) error {
	if r.State == store.Pending {
		if err := s.Confirm(r.Number, time.Now()); err != nil {
			return err
		}
	}
	fmt.Println(done)
	return nil
}
