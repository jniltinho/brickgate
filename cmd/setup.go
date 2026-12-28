package cmd

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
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

// answers are those of the setup, asked at a terminal.
type answers struct {
	service.Answers
	first bool // on the screen of a new machine
}

const firstAddress = "192.168.100.1/24"

var errNoCard = errors.New("this machine has no network card that Debian knows: a firewall needs one. If it has, its driver or firmware is missing")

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
TOML file with the keys user, allow, ssh, internal, address, external, external_address, gateway, name_servers, rules,
dhcp, dns, hostname, time_zone and keep_network. The password is asked, or read from the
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
				if there, err := question("Go on in the browser of another computer (browser), or here (text)", "browser"); err != nil {
					return err
				} else if !strings.HasPrefix(strings.ToLower(there), "t") {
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
			if !in.KeepNetwork && !over { // what is there now is only provisional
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
			edit, err := in.Configuration(cards)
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
			if err := in.Check(true); err != nil {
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
		return errNoCard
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
	if err := in.askServices(put); err != nil {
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

// askServices offers what the computers of the internal network need, unless another machine gives it.
func (in *answers) askServices(put func(to *string, text, usual string) error) error {
	p, err := netip.ParsePrefix(in.Address)
	if err != nil || service.UsualPool(p) == "" {
		return nil
	}
	usual := service.UsualPool(p)
	if other, err := otherServer(in.Internal); err != nil {
		fmt.Printf("It cannot be told whether another one gives addresses there: %v\n", err)
		usual = "-"
	} else if other.IsValid() {
		fmt.Printf("%s gives addresses there already: two would disturb each other.\n", other)
		usual = "-"
	}
	if err := put(&in.DHCP, "Addresses for the computers of that network, first-last (- for none)", usual); err != nil {
		return err
	}
	text, err := question("Answer their questions for names (DNS)", "yes")
	in.DNS = strings.HasPrefix(strings.ToLower(text), "y")
	return err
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
	if from := strings.TrimPrefix(in.DHCP, "-"); from != "" {
		fmt.Fprintf(&b, "The computers of the internal network get the addresses %s.\n", in.DHCP)
	} else if in.first {
		fmt.Fprintln(&b, "The computers of the internal network get no address from this firewall yet: make a DHCP server in the console, under Network Services, or give them one by hand.")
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
