package cmd

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"
	"github.com/spf13/cobra"
	"golang.org/x/term"

	"charm.land/huh/v2"

	"brickgate/internal/agent"
	"brickgate/internal/model"
	"brickgate/internal/service"
	"brickgate/internal/store"
)

// answers are those of the setup, asked at a terminal.
type answers struct {
	service.Answers
	first    bool // a new machine: nothing is configured on its cards
	password string

	fixed        bool   // the address outside
	looked       string // the card where another DHCP server was looked for
	usualAddress string // what was offered last: a new one replaces it only while nobody wrote another
	usualAllow   string
}

const firstAddress = "192.168.100.1/24"

var errNoCard = errors.New("this machine has no network card that Debian knows: a firewall needs one. If it has, its driver or firmware is missing")

func init() {
	var in answers
	var from, state string
	var atStart, storeOnly bool
	c := &cobra.Command{
		Use: "setup", Short: "First setup: the network, who reaches the console, and the administrator (root)", Args: cobra.NoArgs,
		Long: `First setup. It takes the network cards over as they are configured now, sets the internal one, says which networks
reach the console and SSH, and creates the administrator. The result is shown before it is applied and, at a
terminal, is undone after 60 seconds unless it is confirmed there.

What is not given is asked, one subject on each page; Esc returns to the page before. A terminal of the type "dumb" gets
plain questions. Without a terminal nothing is asked: give the answers as options or with --from FILE, a
TOML file with the keys user, allow, ssh, internal, address, external, external_address, gateway, name_servers, rules,
dhcp, dns, hostname, time_zone and keep_network. The password is asked, or read from the
first line of the standard input; it is never an argument.`,
		RunE: func(c *cobra.Command, _ []string) (failed error) {
			if err := asRoot(); err != nil && !storeOnly {
				return err
			}
			_, notNew := os.Stat(firstStart)
			terminal := term.IsTerminal(int(os.Stdin.Fd()))
			if atStart && notNew != nil {
				return nil // done: the login follows
			}
			in.first = atStart || notNew == nil && terminal && from == "" && !storeOnly && !in.KeepNetwork
			if in.first {
				go leaveWhenDone()
				fmt.Print("\n\n  BrickGate: first setup of this firewall\n\n")
			}
			if atStart {
				defer func() {
					if errors.Is(failed, errBack) || errors.Is(failed, errLeft) {
						failed = nil // it is still not done: the service asks again
						os.Exit(1)
					}
					if failed != nil { // the terminal is cleared when the setup starts again
						fmt.Println("\n  " + failed.Error() + "\n  The setup begins again in 10 seconds.")
						time.Sleep(10 * time.Second)
					}
				}()
			}
			if from != "" {
				b, err := os.ReadFile(from)
				if err != nil {
					return err
				}
				if err := toml.NewDecoder(bytes.NewReader(b)).DisallowUnknownFields().Decode(&in.Answers); err != nil {
					return fmt.Errorf("%s: %w", from, err)
				}
			}
			s, cfg, err := openService()
			if err != nil {
				return err
			}
			defer s.Store.Close()
			over := continuing(s, state)
			if over { // of the browser, or of a text over it; the power may have been cut right after its confirmation
				unlock, err := lockSetup()
				if err != nil {
					return err
				}
				err = settle(s)
				unlock()
				if err != nil {
					return err
				}
			}
			if a, err := s.Store.Accounts(); err != nil {
				return err
			} else if len(a) > 0 {
				if in.first {
					return errors.Join(finish(), leaseNames(s))
				}
				return errors.New("the setup was already done")
			}
			if in.first {
				// only the names: turning the cards on and off here would take the one that another terminal is using
				if cards, err := cardNames(netDevices); err == nil && len(cards) == 0 {
					return errNoCard
				}
				here := false
				if err := one("First setup of this firewall", choice("Where do you want to set it up?",
					"Nothing answers from the network and nothing is changed until you finish.", &here,
					huh.NewOption("In the browser of another computer, on a cable of this one", false),
					huh.NewOption("Here, at this screen", true))); err != nil {
					return err
				}
				if !here {
					return inBrowser(s, cfg, state)
				}
			}
			if !over { // of a browser setup only the beginning may be there
				if err := s.Store.DropSetup(); err != nil {
					return err
				}
			}
			if storeOnly {
				in.KeepNetwork = true
			}
			if taken := agent.NotTaken(state); taken != nil && !storeOnly && !over {
				unlock, err := lockSetup()
				if err != nil {
					return err
				}
				defer unlock()
				if ok, err := unfinished(s, state); err != nil || !ok {
					return errors.Join(taken, err)
				}
				fmt.Println("The network is set up, but the power was cut before the administrator was made.")
				account, err := in.administrator(s)
				if err != nil {
					return err
				}
				if _, err := s.SaveAccount(0, account, ""); err != nil {
					return err
				}
				return finish()
			}
			var cards []model.Object
			if !in.KeepNetwork && !over { // what is there now is only provisional
				if cards, err = detect(); err != nil {
					return err
				}
			}
			if terminal {
				if err := in.ask(s, cards); err != nil {
					return err
				}
			}
			edit, try, err := in.result(cards)
			if err != nil {
				return err
			}
			account, err := in.administrator(s)
			if err != nil {
				return err
			}
			if !terminal || !simple() { // there it still stands above
				fmt.Print(in.summary(try))
			}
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
			f := first{s: s, state: state, keepNetwork: in.KeepNetwork, done: create,
				apply: func() (store.Revision, error) { return s.ChangeHeld("setup", "command line", edit) }}
			if over {
				f.done = func() error { return nil } // the confirmation makes the administrator
				f.apply = func() (store.Revision, error) {
					if err := s.Store.StartSetup(""); err != nil {
						return store.Revision{}, err
					}
					return s.ApplySetup("", in.Answers, account.Password, "command line")
				}
			}
			if err := f.run(); err != nil {
				return err
			}
			if err := leaseNames(s); err != nil {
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
	c.Flags().StringVar(&in.External, "external", "", "card of the network outside, such as eth0; without it the cards stay as they are configured")
	c.Flags().StringVar(&in.ExternalAddress, "external-address", "dhcp", "address of the firewall there: dhcp, or fixed as 203.0.113.2/24")
	c.Flags().StringVar(&in.Gateway, "gateway", "", "gateway of a fixed address outside")
	c.Flags().StringVar(&in.NameServers, "name-servers", "", "addresses of the name servers, separated by commas; without it, those that the machine has now")
	c.Flags().StringVar(&in.DHCP, "dhcp", "", "addresses for the computers of the internal network, such as 192.0.2.100-192.0.2.199; without it the firewall gives none")
	c.Flags().BoolVar(&in.DNS, "dns", false, "answer the questions of the internal network for names")
	c.Flags().StringVar(&in.Rules, "rules", "", "what the internal network may do outside, translated to the address of the firewall: web (web and DNS), all, none")
	c.Flags().BoolVar(&atStart, "first", false, "the first start of a machine of the installer image: also cards without an address")
	_ = c.Flags().MarkHidden("first")
	c.Flags().BoolVar(&in.KeepNetwork, "keep-network", false, "take no card over: whoever configures them now goes on")
	c.Flags().StringVar(&from, "from", "", "TOML file with the answers")
	c.Flags().StringVar(&state, "state-dir", stateDir, "directory of the agent")
	c.Flags().BoolVar(&storeOnly, "store-only", false, "write the database and touch nothing of the machine, to try the console")
	_ = c.Flags().MarkHidden("store-only")
	root.AddCommand(c)
}

// administrator is the first account, asked at a terminal unless the pages did, or read from the standard input.
func (in *answers) administrator(s *service.Service) (service.AccountInput, error) {
	if in.password == "" && term.IsTerminal(int(os.Stdin.Fd())) {
		if err := one("Administrator", in.accountFields(s)...); err != nil {
			return service.AccountInput{}, err
		}
	}
	if in.password == "" {
		var err error
		if in.password, err = readSecret("Password of "+in.User, service.MinPassword, true); err != nil {
			return service.AccountInput{}, err
		}
	}
	return in.account(), s.CheckAccount(in.account())
}

func (in *answers) account() service.AccountInput {
	return service.AccountInput{Username: in.User, Password: in.password, Role: store.Admin, Enabled: true}
}

func (in *answers) accountFields(s *service.Service) []huh.Field {
	if in.User == "" {
		in.User = "admin"
	}
	again := ""
	return []huh.Field{
		text("Name of the administrator of the console", "", &in.User, func(name string) error {
			a := in.account()
			a.Username = name
			return onField(s.CheckAccount(a), "username")
		}),
		text("Password", fmt.Sprintf("At least %d characters.", service.MinPassword), &in.password, func(p string) error {
			a := in.account()
			a.Password = p
			return onField(s.CheckAccount(a), "password")
		}).EchoMode(huh.EchoModePassword),
		text("Password again", "", &again, func(p string) error {
			if p != in.password {
				return errors.New("the two are different")
			}
			return nil
		}).EchoMode(huh.EchoModePassword),
	}
}

// onField is what an error says about one field.
func onField(err error, field string) error {
	var issues model.Issues
	if errors.As(err, &issues) {
		for _, x := range issues {
			if x.Field == field {
				return errors.New(x.Message)
			}
		}
		return nil
	}
	return err
}

// result is the change that the answers mean, and what it makes of an empty configuration.
func (in *answers) result(cards []model.Object) (func(*model.Document) error, *model.Document, error) {
	in.Answers = in.settled()
	edit, err := in.Configuration(cards)
	if err != nil {
		return nil, nil, err
	}
	try := model.NewDocument()
	return edit, try, errors.Join(edit(try), try.Validate())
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
			fmt.Fprintln(&b, "  "+strings.ReplaceAll(describe(o), ", ", "\n"+strings.Repeat(" ", 24))) // one address in a line
		}
	}
	if in.KeepNetwork {
		fmt.Fprintln(&b, "  the network cards as they are configured now, outside BrickGate")
	}
	shell := in.SSH
	if shell == "" {
		shell = "nobody"
	}
	fmt.Fprintf(&b, "  console    for %s, user %s\n  SSH        for %s\n", in.Allow, in.User, shell)
	if from := strings.TrimPrefix(in.DHCP, "-"); from != "" {
		fmt.Fprintf(&b, "  DHCP       %s\n", in.DHCP)
	} else if in.first {
		fmt.Fprintln(&b, "  DHCP       none: the console can start it")
	}
	if may, ok := map[string]string{"web": "web and DNS", "all": "everything", "none": "nothing yet"}[in.Rules]; ok && in.External != "" {
		fmt.Fprintf(&b, "  goes out   %s, with the address of the firewall\nEverything else is dropped.\n", may)
	} else {
		fmt.Fprintln(&b, "Everything else is dropped until there are rules.")
	}
	return b.String()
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
