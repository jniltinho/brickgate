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
	"time"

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

	External        string `toml:"external"`         // card; empty: as it is now
	ExternalAddress string `toml:"external_address"` // dhcp, or an address with the length of its network
	Gateway         string `toml:"gateway"`
	NameServers     string `toml:"name_servers"` // separated by commas; empty: those of the machine
	Rules           string `toml:"rules"`        // web, all, none; empty: no rule and no masquerading

	first bool // on the screen of a new machine
}

const (
	externalID   = "card-external"
	internalID   = "card-internal"
	firstAddress = "192.168.100.1/24"
)

func init() {
	var in answers
	var from, state string
	var again bool
	var storeOnly bool
	c := &cobra.Command{
		Use: "setup", Short: "First setup: the network, who reaches the console, and the administrator (root)", Args: cobra.NoArgs,
		Long: `First setup. It takes the network cards over as they are configured now, sets the internal one, says which networks
reach the console and SSH, and creates the administrator. The result is shown before it is applied and, at a
terminal, is undone after 60 seconds unless it is confirmed there.

What is not given is asked. Without a terminal nothing is asked: give the answers as options or with --from FILE, a
TOML file with the keys user, allow, ssh, internal, address, external, external_address, gateway, name_servers, rules
and keep_network. The password is asked, or read from the
first line of the standard input; it is never an argument.`,
		RunE: func(c *cobra.Command, _ []string) (failed error) {
			if err := asRoot(); err != nil && !storeOnly {
				return err
			}
			if in.first {
				if _, err := os.Stat(firstStart); err != nil {
					return nil // done: the login follows
				}
				if again = !c.Flags().Changed("user"); again {
					in.User = ""
				}
				go leaveWhenDone()
				defer func() {
					if failed != nil { // the terminal is cleared when the setup starts again
						fmt.Println("\n  " + failed.Error() + "\n  The setup begins again in 10 seconds.")
						time.Sleep(10 * time.Second)
					}
				}()
				fmt.Print("\n\n  go-astaro: first setup of this firewall\n\n")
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
				if in.first {
					return finish() // the power was cut at the end of it
				}
				return errors.New("the setup was already done")
			}
			if storeOnly {
				in.KeepNetwork = true
			}
			if taken := agent.NotTaken(state); taken != nil && !storeOnly {
				unlock, err := lockSetup()
				if err != nil {
					return err
				}
				defer unlock()
				if ok, err := unfinished(s, state); err != nil || !ok {
					return errors.Join(taken, err)
				}
				fmt.Println("The network is set up, but the power was cut before the administrator was made.")
				account, err := in.administrator(s, again)
				if err != nil {
					return err
				}
				if _, err := s.SaveAccount(0, account, ""); err != nil {
					return err
				}
				return finish()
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
			account, err := in.administrator(s, again)
			if err != nil {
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
			if in.External != "" && in.ExternalAddress == "dhcp" && len(try.Index()["system"].Data.(*model.System).NameServers) == 0 {
				fmt.Println("Waiting for the name servers of DHCP...")
				list := leaseServers(in.External)
				if len(list) == 0 {
					fmt.Println("DHCP gave none yet: set them in the console, or names are not found.")
				} else if _, err := s.Change("setup", "command line", func(d *model.Document) error {
					d.Index()["system"].Data.(*model.System).NameServers = list
					return nil
				}); err != nil {
					fmt.Println("The name servers of DHCP were not taken: " + err.Error())
				}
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
	c.Flags().StringVar(&in.External, "external", "", "card of the network outside, such as eth0; without it the cards stay as they are configured")
	c.Flags().StringVar(&in.ExternalAddress, "external-address", "dhcp", "address of the firewall there: dhcp, or fixed as 203.0.113.2/24")
	c.Flags().StringVar(&in.Gateway, "gateway", "", "gateway of a fixed address outside")
	c.Flags().StringVar(&in.NameServers, "name-servers", "", "addresses of the name servers, separated by commas; without it, those that the machine has now")
	c.Flags().StringVar(&in.Rules, "rules", "", "what the internal network may do outside, translated to the address of the firewall: web (web and DNS), all, none")
	c.Flags().BoolVar(&in.first, "first", false, "the first start of a machine of the installer image: also cards without an address")
	_ = c.Flags().MarkHidden("first")
	c.Flags().BoolVar(&in.KeepNetwork, "keep-network", false, "take no card over: whoever configures them now goes on")
	c.Flags().StringVar(&from, "from", "", "TOML file with the answers")
	c.Flags().StringVar(&state, "state-dir", stateDir, "directory of the agent")
	c.Flags().BoolVar(&storeOnly, "store-only", false, "write the database and touch nothing of the machine, to try the console")
	_ = c.Flags().MarkHidden("store-only")
	root.AddCommand(c)
}

// administrator asks for the name and the password until both can be. With again a name that was refused is asked too.
func (in *answers) administrator(s *service.Service, again bool) (service.AccountInput, error) {
	account := service.AccountInput{Role: store.Admin, Enabled: true}
	for {
		var err error
		if in.User == "" {
			if in.User, err = question("Name of the administrator of the console", "admin"); err != nil {
				return account, err
			}
		}
		account.Username = in.User
		if account.Password, err = readSecret("Password of "+in.User, service.MinPassword, true); err == nil {
			err = s.CheckAccount(account)
		}
		if err == nil || !in.first {
			return account, err
		}
		fmt.Println("  " + err.Error())
		if again {
			in.User = ""
		}
	}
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

// ask completes the answers at the terminal. On a new machine an answer that cannot be is asked again.
func (in *answers) ask(cards []model.Object) error {
	put := func(to *string, text, usual string) error {
		for *to == "" {
			line, err := question(text, usual)
			if err != nil {
				return err
			}
			*to = line
			if !in.first {
				break
			}
			if err := in.wrong(); err != nil {
				fmt.Println("  " + err.Error())
				*to = ""
			}
		}
		return nil
	}
	if in.first {
		if err := in.askCards(put); err != nil {
			return err
		}
	} else if !in.KeepNetwork {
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
	shell := in.Allow
	if in.first {
		shell = "-"
	}
	return errors.Join(put(&in.Allow, "Network that reaches the console", usual), put(&in.SSH, "Network that reaches SSH (- for nobody)", shell))
}

// askCards asks for both networks of a machine where nothing is configured.
func (in *answers) askCards(put func(to *string, text, usual string) error) error {
	fmt.Println("Looking at the network cards...")
	unlock, err := lockSetup() // it turns cards on and off again
	if err != nil {
		return err
	}
	cards, err := physical()
	unlock()
	if err != nil {
		return err
	}
	if len(cards) == 0 {
		return errors.New("this machine has no network card that Debian knows: a firewall needs one. If it has, its driver or firmware is missing")
	}
	fmt.Println("Network cards:")
	for _, c := range cards {
		fmt.Println("  " + c.String())
	}
	if len(cards) == 1 {
		fmt.Println("There is a single card, for the internal network: until there is another one, nothing passes through this machine.")
	}
	other := func() string {
		for _, c := range cards {
			if c.name != in.Internal {
				return c.name
			}
		}
		return ""
	}
	usual := cards[0].name
	if len(cards) > 1 {
		usual = cards[1].name
	}
	if err := errors.Join(put(&in.Internal, "Card of the internal network", usual), put(&in.Address, "Address of the firewall there", firstAddress)); err != nil {
		return err
	}
	if len(cards) == 1 {
		return put(&in.NameServers, "Name servers, separated by commas (- for none)", "-")
	}
	if err := put(&in.External, "Card of the network outside (- for none now)", other()); err != nil || in.External == "-" {
		return errors.Join(err, put(&in.NameServers, "Name servers, separated by commas (- for none)", "-"))
	}
	if in.ExternalAddress == "dhcp" {
		in.ExternalAddress = ""
	}
	if err := put(&in.ExternalAddress, "Address of the firewall there: dhcp, or fixed as 203.0.113.2/24", "dhcp"); err != nil {
		return err
	}
	servers := "Name servers, separated by commas"
	if in.ExternalAddress != "dhcp" {
		if err := put(&in.Gateway, "Gateway", ""); err != nil {
			return err
		}
	} else {
		servers += " (- for those of DHCP)"
	}
	return errors.Join(put(&in.NameServers, servers, map[bool]string{true: "-"}[in.ExternalAddress == "dhcp"]),
		put(&in.Rules, "What the internal network may do outside: web (web and DNS), all, none", "web"))
}

// wrong tells what cannot be among the answers of the network that were given.
func (in *answers) wrong() error {
	card := func(what, name string) error {
		if _, err := os.Stat("/sys/class/net/" + name); err != nil || strings.Contains(name, "/") {
			return fmt.Errorf("%s: this machine has no card %q", what, name)
		}
		return nil
	}
	fixed := func(what, text string) (netip.Prefix, error) {
		p, err := netip.ParsePrefix(text)
		if err != nil {
			return p, fmt.Errorf("%s: %q is not an address with its network, such as 192.0.2.1/24", what, text)
		}
		return p, nil
	}
	var inside, outside netip.Prefix
	if in.Internal != "" {
		if in.KeepNetwork {
			return errors.New("internal: the network is kept as it is")
		}
		if err := card("internal", in.Internal); err != nil {
			return err
		}
		if in.Address != "" || !in.first {
			var err error
			if inside, err = fixed("address", in.Address); err != nil {
				return err
			}
		}
	}
	if in.External != "" && in.External != "-" {
		if in.KeepNetwork {
			return errors.New("external: the network is kept as it is")
		}
		if err := card("external", in.External); err != nil {
			return err
		}
		if in.External == in.Internal {
			return errors.New("external: the card of the internal network cannot also be the one outside")
		}
		if in.ExternalAddress != "" && in.ExternalAddress != "dhcp" {
			var err error
			if outside, err = fixed("external address", in.ExternalAddress); err != nil {
				return err
			}
			if inside.IsValid() && outside.Overlaps(inside) {
				return fmt.Errorf("external address: %s overlaps the internal network %s", outside.Masked(), inside.Masked())
			}
		}
	}
	if in.Gateway != "" {
		g, err := netip.ParseAddr(in.Gateway)
		if err != nil || !outside.IsValid() || !outside.Masked().Contains(g) || g == outside.Addr() {
			return fmt.Errorf("gateway: %q is not another address of the network outside", in.Gateway)
		}
	}
	if _, err := in.servers(); err != nil {
		return err
	}
	switch in.Rules {
	case "", "none":
	case "web", "all":
		if in.Internal == "" || in.External == "" || in.External == "-" {
			return errors.New("rules: they need the internal card and the one outside")
		}
	default:
		return fmt.Errorf("rules: %q is not web, all or none", in.Rules)
	}
	for _, x := range [][2]string{{"allow", in.Allow}, {"ssh", in.SSH}} {
		if _, err := netip.ParsePrefix(x[1]); err != nil && (x[0] == "allow" && x[1] != "" || x[0] == "ssh" && x[1] != "" && x[1] != "-") {
			return fmt.Errorf("%s: %q is not a network such as 192.0.2.0/24", x[0], x[1])
		}
	}
	return nil
}

func (in *answers) servers() (out []netip.Addr, _ error) {
	if in.NameServers == "" || in.NameServers == "-" {
		return nil, nil
	}
	for text := range strings.SplitSeq(in.NameServers, ",") {
		a, err := netip.ParseAddr(strings.TrimSpace(text))
		if err != nil {
			return nil, fmt.Errorf("name servers: %q is not an address", strings.TrimSpace(text))
		}
		out = append(out, a)
	}
	return out, nil
}

// configuration gives the change that the answers mean.
func (in *answers) configuration(cards []model.Object) (func(*model.Document) error, error) {
	if err := in.wrong(); err != nil {
		return nil, err
	}
	if in.SSH == "-" {
		in.SSH = ""
	}
	if in.External == "-" {
		in.External = ""
	}
	network, err := netip.ParsePrefix(in.Allow)
	if err != nil {
		return nil, fmt.Errorf("allow: %q is not a network such as 192.0.2.0/24", in.Allow)
	}
	shell, _ := netip.ParsePrefix(in.SSH)
	// a chosen card may already have a configuration, which this one replaces
	take := func(id model.ID, name string, x *model.Interface) {
		cards = slices.DeleteFunc(slices.Clone(cards), func(o model.Object) bool { return o.Data.(*model.Interface).Device == x.Device })
		for i, o := range cards {
			if o.Name == name {
				cards[i].Name = o.Data.(*model.Interface).Device
			}
		}
		cards = append([]model.Object{{ID: id, Kind: "interface", Name: name, Data: x}}, cards...)
	}
	put := func(x *model.Interface, p netip.Prefix, gateway netip.Addr) {
		a := model.Addressing{Mode: model.ModeStatic, Address: p, Gateway: gateway}
		if p.Addr().Is4() {
			x.IPv4 = a
		} else {
			x.IPv6 = a
		}
	}
	if in.External != "" {
		// IPv6 only as the router outside announces it
		auto := model.Addressing{Mode: model.ModeAuto, DefaultRoute: true}
		x := &model.Interface{Device: in.External, Enabled: true, IPv4: model.Addressing{Mode: model.ModeDHCP, DefaultRoute: true}, IPv6: auto}
		if p, err := netip.ParsePrefix(in.ExternalAddress); err == nil {
			g, _ := netip.ParseAddr(in.Gateway)
			if x.IPv4 = (model.Addressing{}); p.Addr().Is4() {
				x.IPv6 = auto
			}
			put(x, p, g)
		}
		take(externalID, "External", x)
	}
	if in.Internal != "" {
		x := &model.Interface{Device: in.Internal, Enabled: true}
		put(x, netip.MustParsePrefix(in.Address), netip.Addr{})
		take(internalID, "Internal", x)
	}
	names, _ := in.servers()
	if names == nil && in.NameServers == "" {
		names = agent.SystemNameServers()
	}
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
		if err := in.basicRules(d); err != nil {
			return err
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

// basicRules gives the internal network what was chosen, as ordinary objects that the console changes and deletes.
func (in *answers) basicRules(d *model.Document) error {
	if in.Rules == "" || in.External == "" || in.Internal == "" {
		return nil
	}
	const origin = "Made by the first setup"
	inside := model.ID(internalID + ":network")
	if err := d.Put(model.Object{ID: "first-masquerading", Kind: "masquerading", Comment: origin,
		Data: &model.Masquerading{Network: inside, Interface: externalID, IPv4: true, Enabled: true}}); err != nil {
		return err
	}
	services := []model.ID{"svc:web", "svc:dns"}
	switch in.Rules {
	case "none":
		return nil
	case "all":
		services = []model.ID{model.AnyService}
	}
	return d.Put(model.Object{ID: "first-rule", Kind: "rule", Comment: origin,
		Data: &model.Rule{Sources: []model.ID{inside}, Services: services, Destinations: []model.ID{model.Internet}, Action: "allow", Enabled: true}})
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
	fmt.Fprintf(&b, "  console    for %s, user %s\n  SSH        for %s\n", in.Allow, in.User, shell)
	if may, ok := map[string]string{"web": "web and DNS outside", "all": "everything outside", "none": "nothing outside until there are rules"}[in.Rules]; ok && in.External != "" {
		fmt.Fprintf(&b, "  internal   may use %s, with the address of the firewall\nEverything else is dropped.\n", may)
	} else {
		fmt.Fprintln(&b, "Everything else is dropped until there are rules.")
	}
	if in.first {
		fmt.Fprintln(&b, "The computers of the internal network get no address from this firewall yet: make a DHCP server in the console, under Network Services, or give them one by hand.")
	}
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
