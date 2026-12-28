package cmd

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"go-astaro/internal/agent"
	"go-astaro/internal/model"
	"go-astaro/internal/service"
	"go-astaro/internal/store"
)

// answers are what the setup needs to know; a file has the same names.
type answers struct {
	User        string `toml:"user"`
	Allow       string `toml:"allow"`
	SSH         string `toml:"ssh"`
	Internal    string `toml:"internal"`
	Address     string `toml:"address"`
	KeepNetwork bool   `toml:"keep_network"`
}

func init() {
	var in answers
	var from, state string
	var storeOnly bool
	c := &cobra.Command{
		Use: "setup", Short: "First setup: the network, who reaches the console, and the administrator (root)", Args: cobra.NoArgs,
		Long: `First setup. It takes the network cards over as they are configured now, sets the internal one, says which networks
reach the console and SSH, and creates the administrator. The result is shown before it is applied and, at a
terminal, is undone after 60 seconds unless it is confirmed there.

What is not given is asked. Without a terminal nothing is asked: give the answers as options or with --from FILE, a
TOML file with the keys user, allow, ssh, internal, address and keep_network. The password is asked, or read from the
first line of the standard input; it is never an argument.`,
		RunE: func(*cobra.Command, []string) error {
			if err := asRoot(); err != nil && !storeOnly {
				return err
			}
			if from != "" {
				b, err := os.ReadFile(from)
				if err != nil {
					return err
				}
				if err := toml.NewDecoder(bytes.NewReader(b)).DisallowUnknownFields().Decode(&in); err != nil {
					return fmt.Errorf("%s: %w", from, err)
				}
			}
			s, cfg, err := openService()
			if err != nil {
				return err
			}
			defer s.Store.Close()
			if a, err := s.Store.Accounts(); err != nil {
				return err
			} else if len(a) > 0 {
				return errors.New("the setup was already done")
			}
			if storeOnly {
				in.KeepNetwork = true
			}
			if err := agent.NotTaken(state); err != nil && !storeOnly {
				return err
			}
			var cards []model.Object
			if !in.KeepNetwork {
				if cards, err = detect(); err != nil {
					return err
				}
			}
			terminal := term.IsTerminal(int(os.Stdin.Fd()))
			if terminal {
				if err := in.ask(cards); err != nil {
					return err
				}
			}
			edit, err := in.configuration(cards)
			if err != nil {
				return err
			}
			try := model.NewDocument()
			if err := errors.Join(edit(try), try.Validate()); err != nil {
				return err
			}
			password, err := readSecret("Password of "+in.User, service.MinPassword, true)
			if err != nil {
				return err
			}
			account := service.AccountInput{Username: in.User, Role: store.Admin, Enabled: true, Password: password}
			if err := s.CheckAccount(account); err != nil {
				return err
			}
			fmt.Print(in.summary(try))
			// the account comes last: it is what marks the setup as done
			create := func() error {
				_, err := s.SaveAccount(0, account, "")
				return err
			}
			if storeOnly {
				s.Agent = nil
				_, err := s.Change("setup", "command line", edit)
				return errors.Join(err, create())
			}
			if terminal {
				if ok, err := question("Apply this", "yes"); err != nil || !strings.HasPrefix(strings.ToLower(ok), "y") {
					return errors.Join(errors.New("nothing was changed"), err)
				}
			}
			f := first{s: s, state: state, keepNetwork: in.KeepNetwork, done: create,
				apply: func() (store.Revision, error) { return s.ChangeHeld("setup", "command line", edit) }}
			if err := f.run(); err != nil {
				return err
			}
			fmt.Printf("Done. The console answers at port %s of this machine, for %s.\n", cfg.Addr[strings.LastIndex(cfg.Addr, ":")+1:], in.Allow)
			return nil
		},
	}
	c.Flags().StringVar(&in.User, "user", "admin", "name of the administrator")
	c.Flags().StringVar(&in.Allow, "allow", "", "network that reaches the console, such as 192.0.2.0/24")
	c.Flags().StringVar(&in.SSH, "ssh", "", "network that reaches SSH; nobody without it, not even who runs this over SSH")
	c.Flags().StringVar(&in.Internal, "internal", "", "card of the internal network, such as eth1")
	c.Flags().StringVar(&in.Address, "address", "", "address of the firewall there, with the length of the network: 192.0.2.1/24")
	c.Flags().BoolVar(&in.KeepNetwork, "keep-network", false, "take no card over: whoever configures them now goes on")
	c.Flags().StringVar(&from, "from", "", "TOML file with the answers")
	c.Flags().StringVar(&state, "state-dir", stateDir, "directory of the agent")
	c.Flags().BoolVar(&storeOnly, "store-only", false, "write the database and touch nothing of the machine, to try the console")
	_ = c.Flags().MarkHidden("store-only")
	root.AddCommand(c)
}

var lines = bufio.NewReader(os.Stdin)

func question(text, usual string) (string, error) {
	if usual != "" {
		text += " [" + usual + "]"
	}
	fmt.Print(text + ": ")
	line, err := lines.ReadString('\n')
	if err != nil {
		return "", err
	}
	if line = strings.TrimSpace(line); line == "" {
		line = usual
	}
	return line, nil
}

// ask completes the answers at the terminal.
func (in *answers) ask(cards []model.Object) error {
	put := func(to *string, text, usual string) error {
		if *to != "" {
			return nil
		}
		line, err := question(text, usual)
		*to = line
		return err
	}
	if !in.KeepNetwork {
		fmt.Println("Network cards in use now:")
		for _, o := range cards {
			fmt.Println("  " + describe(o))
		}
		usual := ""
		for _, o := range cards {
			if o.Name != "External" && usual == "" {
				usual = o.Data.(*model.Interface).Device
			}
		}
		if err := put(&in.Internal, "Card of the internal network (- for none)", usual); err != nil {
			return err
		}
		if in.Internal == "-" {
			in.Internal = ""
		}
		if in.Internal != "" {
			now := ""
			for _, o := range cards {
				if x := o.Data.(*model.Interface); x.Device == in.Internal && x.IPv4.Mode == model.ModeStatic {
					now = x.IPv4.Address.String()
				}
			}
			if err := put(&in.Address, "Address of the firewall there, such as 192.0.2.1/24", now); err != nil {
				return err
			}
		}
	}
	usual := ""
	if p, err := netip.ParsePrefix(in.Address); err == nil {
		usual = p.Masked().String()
	}
	return errors.Join(put(&in.Allow, "Network that reaches the console", usual), put(&in.SSH, "Network that reaches SSH (- for nobody)", in.Allow))
}

// configuration gives the change that the answers mean.
func (in *answers) configuration(cards []model.Object) (func(*model.Document) error, error) {
	if in.SSH == "-" {
		in.SSH = ""
	}
	network, err := netip.ParsePrefix(in.Allow)
	if err != nil {
		return nil, fmt.Errorf("allow: %q is not a network such as 192.0.2.0/24", in.Allow)
	}
	shell, err := netip.ParsePrefix(in.SSH)
	if err != nil && in.SSH != "" {
		return nil, fmt.Errorf("ssh: %q is not a network such as 192.0.2.0/24", in.SSH)
	}
	if in.Internal != "" {
		if in.KeepNetwork {
			return nil, errors.New("internal: the network is kept as it is")
		}
		p, err := netip.ParsePrefix(in.Address)
		if err != nil {
			return nil, fmt.Errorf("address: %q is not an address with its network, such as 192.0.2.1/24", in.Address)
		}
		if _, err := os.Stat("/sys/class/net/" + in.Internal); err != nil || strings.Contains(in.Internal, "/") {
			return nil, fmt.Errorf("internal: this machine has no card %q", in.Internal)
		}
		x := &model.Interface{Device: in.Internal, Enabled: true}
		if p.Addr().Is4() {
			x.IPv4 = model.Addressing{Mode: model.ModeStatic, Address: p}
		} else {
			x.IPv6 = model.Addressing{Mode: model.ModeStatic, Address: p}
		}
		// the card may already have a configuration, which this one replaces
		cards = slices.DeleteFunc(slices.Clone(cards), func(o model.Object) bool { return o.Data.(*model.Interface).Device == in.Internal })
		cards = append([]model.Object{{ID: "card-internal", Kind: "interface", Name: "Internal", Data: x}}, cards...)
	}
	names := agent.SystemNameServers()
	return func(d *model.Document) error {
		if len(d.Index()["console"].Data.(*model.Console).Networks) > 0 {
			return nil // of a setup that stopped before the account
		}
		if name, err := os.Hostname(); err == nil {
			d.Index()["system"].Data.(*model.System).Hostname = name
		}
		d.Index()["system"].Data.(*model.System).NameServers = names
		for _, o := range cards {
			if err := d.Put(o); err != nil {
				return err
			}
		}
		if err := d.Put(definition("administration", "Administration", network)); err != nil {
			return err
		}
		d.Index()["console"].Data.(*model.Console).Networks = []model.ID{"administration"}
		if in.SSH == "" {
			return nil
		}
		id := model.ID("administration")
		if shell != network {
			id = "administration-ssh"
			if err := d.Put(definition(id, "Administration (SSH)", shell)); err != nil {
				return err
			}
		}
		d.Index()["shell"].Data.(*model.Shell).Networks = []model.ID{id}
		return nil
	}, nil
}

func describe(o model.Object) string {
	x := o.Data.(*model.Interface)
	var parts []string
	for _, a := range []model.Addressing{x.IPv4, x.IPv6} {
		switch a.Mode {
		case model.ModeStatic:
			text := a.Address.String()
			if a.Gateway.IsValid() {
				text += " gateway " + a.Gateway.String()
			}
			parts = append(parts, text)
		case model.ModeDHCP:
			parts = append(parts, "DHCP")
		case model.ModeAuto:
			parts = append(parts, "IPv6 from the router")
		}
	}
	for _, a := range x.Additional {
		parts = append(parts, a.Address.String())
	}
	return fmt.Sprintf("%-10s %-10s %s", x.Device, o.Name, strings.Join(parts, ", "))
}

func (in *answers) summary(d *model.Document) string {
	var b strings.Builder
	fmt.Fprintln(&b, "\nThe firewall will have:")
	for _, o := range d.Objects {
		if _, ok := o.Data.(*model.Interface); ok {
			fmt.Fprintln(&b, "  "+describe(o))
		}
	}
	if in.KeepNetwork {
		fmt.Fprintln(&b, "  the network cards as they are configured now, outside go-astaro")
	}
	shell := in.SSH
	if shell == "" {
		shell = "nobody"
	}
	fmt.Fprintf(&b, "  console    for %s, user %s\n  SSH        for %s\nEverything else is dropped until there are rules.\n", in.Allow, in.User, shell)
	return b.String()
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
		line, err := lines.ReadString('\n')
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
