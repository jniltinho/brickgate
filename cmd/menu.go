package cmd

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/huh/v2"
	"github.com/spf13/cobra"

	"brickgate/internal/agent"
	"brickgate/internal/model"
	"brickgate/internal/render"
	"brickgate/internal/server"
	"brickgate/internal/service"
	"brickgate/internal/store"
)

// entry is a line of the menu. The numbers are those of OPNsense where it has the same.
type entry struct {
	text string
	run  func() error
}

var entries = []entry{
	{"Log out", nil},
	{"Network cards", menuCards},
	{"Address of a card", menuAddress},
	{"Passwords: console and root", menuPassword},
	{"Factory defaults", factory},
	{"Power off", func() error {
		return sure("Power this firewall off?", "Nothing passes through it until somebody starts it.", "systemctl", "poweroff")
	}},
	{"Restart the machine", func() error {
		return sure("Restart this firewall?", "Nothing passes through it for about a minute.", "systemctl", "reboot")
	}},
	{"Ping", menuPing},
	{"Shell", func() error {
		fmt.Println("\n\"exit\" returns to the menu.")
		return attached("bash")
	}},
	{"Connections now", func() error {
		return attached("watch", "-t", "-n", "2", "conntrack -L 2>/dev/null")
	}},
	{"Firewall log, live", menuLog},
	{"Restart the services", func() error {
		return sure("Restart the services of BrickGate?", "The filter stays in use. Who works in the console waits a few seconds.",
			"systemctl", "restart", "brickgate-agent.service", "brickgate.service")
	}},
	{"Update the system and BrickGate", func() error {
		if err := attached("apt-get", "update"); err != nil {
			return err
		}
		return attached("apt-get", "dist-upgrade")
	}},
	{"Return to an earlier configuration", menuEarlier},
	{"Who reaches the web console", menuAccess},
}

func init() {
	root.AddCommand(&cobra.Command{
		Use: "menu", Short: "Menu of this machine: cards, addresses, passwords, access, updates (root)", Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			if err := asRoot(); err != nil {
				return err
			}
			// Ctrl+C ends what an entry runs, not the menu
			stop := make(chan os.Signal, 1)
			signal.Notify(stop, os.Interrupt)
			for {
				if err := header(); err != nil {
					return err
				}
				half := (len(entries) + 1) / 2
				for i := range half {
					fmt.Printf("  %2d) %-34s", i, entries[i].text)
					if j := i + half; j < len(entries) {
						fmt.Printf("  %2d) %s", j, entries[j].text)
					}
					fmt.Println()
				}
				line, err := question("\nChoose a number", "")
				if errors.Is(err, io.EOF) || line == "0" {
					return nil
				}
				if err != nil {
					return err
				}
				n, err := strconv.Atoi(line)
				if err != nil || n < 1 || n >= len(entries) {
					continue
				}
				if err := entries[n].run(); err != nil && !errors.Is(err, errBack) && !errors.Is(err, errLeft) {
					fmt.Println("\n  " + err.Error())
				}
				for len(stop) > 0 {
					<-stop
				}
			}
		},
	})
}

// header says which machine this is, its cards and the way to the console.
func header() error {
	return opened(func(s *service.Service) error {
		if a, err := s.Store.Accounts(); err != nil {
			return err
		} else if len(a) == 0 {
			return errors.New("this machine is not set up yet: run brickgate setup, or brickgate restore FILE")
		}
		d, _, waiting, err := s.Current()
		if err != nil {
			return err
		}
		name, _ := os.Hostname()
		fmt.Printf("\n*** %s: BrickGate %s ***\n\n", name, server.Version)
		links, _ := agent.Linux{}.Links()
		for _, o := range d.Objects {
			x, ok := o.Data.(*model.Interface)
			if !ok || !x.Enabled {
				continue
			}
			var have []string
			for _, l := range links {
				if l.Name == x.Link() {
					for _, a := range l.Addresses {
						if !a.Addr().IsLinkLocalUnicast() {
							have = append(have, a.String())
						}
					}
				}
			}
			if have == nil {
				have = []string{"no address now"}
			}
			fmt.Printf("  %-13s %-10s %s\n", o.Name, x.Link(), strings.Join(have, ", "))
		}
		console := d.Index()["console"].Data.(*model.Console)
		if f, err := (agent.Linux{}).Addresses(); err == nil {
			fmt.Print(agent.ConsoleLines(render.ConsoleAddresses(d, f), console.Port, agent.ConsolePrint(context.Background(), console.Port)))
		}
		if console.Opened() {
			fmt.Println("\n  THE WEB CONSOLE IS OPEN TO EVERY ADDRESS: 14 returns to the restriction.")
		}
		if waiting != nil {
			fmt.Printf("\n  A change of the console is undone in %.0f seconds unless it is confirmed.\n", waiting.Remaining)
		}
		fmt.Println()
		return nil
	})
}

// opened runs with the database open, and no longer: another process may write it meanwhile.
func opened(run func(s *service.Service) error) error {
	s, _, err := openService()
	if err != nil {
		return err
	}
	defer s.Store.Close()
	return run(s)
}

// attached runs a program at this terminal.
func attached(name string, args ...string) error {
	c := exec.Command(name, args...)
	c.Stdin, c.Stdout, c.Stderr = os.Stdin, os.Stdout, os.Stderr
	err := c.Run()
	var code *exec.ExitError
	if errors.As(err, &code) { // it said why; Ctrl+C is a way to end it
		return nil
	}
	return err
}

// itself runs another command of this program.
func itself(args ...string) error {
	own, err := os.Executable()
	if err != nil {
		return err
	}
	return attached(own, append([]string{"--config", configFile}, args...)...)
}

func sure(title, about string, name string, args ...string) error {
	yes := false
	if err := one("BrickGate", choice(title, about, &yes, huh.NewOption("No", false), huh.NewOption("Yes", true))); err != nil || !yes {
		return err
	}
	return attached(name, args...)
}

// trial puts a change in use and undoes it unless somebody answers: the one who made it may be cut off.
func trial(s *service.Service, edit func(*model.Document) error) error {
	r, err := s.Change("root", "command line", edit)
	if err != nil {
		return err
	}
	if r.State != store.Pending {
		fmt.Println("\nDone.")
		return nil
	}
	if !kept(nil) {
		err := s.Undo(r.Number)
		if errors.Is(err, agent.ErrNotWaiting) { // the agent was faster
			err = nil
		}
		return errors.Join(errors.New("not confirmed: everything is as it was before"), err)
	}
	return keep(s, r, "Done.")
}

// interfaces are the cards of the configuration.
func interfaces(d *model.Document, vlans bool) (out []huh.Option[string]) {
	for _, o := range d.Objects {
		if x, ok := o.Data.(*model.Interface); ok && (vlans || x.VLAN == 0) {
			value := string(o.ID)
			if !vlans {
				value = x.Device
			}
			out = append(out, huh.NewOption(describe(o), value))
		}
	}
	return out
}

func menuCards() error {
	return opened(func(s *service.Service) error {
		d, _, _, err := s.Current()
		if err != nil {
			return err
		}
		used := interfaces(d, false)
		if len(used) == 0 {
			return errors.New("BrickGate configures no card of this machine: add the interfaces in the web console")
		}
		found, err := physical()
		if err != nil {
			return err
		}
		if len(found) == 0 {
			return errNoCard
		}
		from, to := used[0].Value, ""
		if err := walk("Network cards", []page{
			{name: "Interface", fields: func() []huh.Field {
				return []huh.Field{choice("Which interface gets another card?", "Its address, rules and services go with it.", &from, used...)}
			}},
			{name: "Card", fields: func() []huh.Field {
				rest := slices.DeleteFunc(slices.Clone(found), func(c card) bool { return c.name == from })
				if len(rest) == 0 {
					return []huh.Field{huh.NewNote().Title("There is no other card in this machine")}
				}
				return []huh.Field{choice("The card that takes its place", "If another interface has it, both change places.", &to, options(rest)...)}
			}},
		}); err != nil || to == "" {
			return err
		}
		return trial(s, func(d *model.Document) error { exchange(d, from, to); return nil })
	})
}

// exchange puts one card in the place of another, with its VLANs.
func exchange(d *model.Document, from, to string) {
	for _, o := range d.Objects {
		if x, ok := o.Data.(*model.Interface); ok {
			switch x.Device {
			case from:
				x.Device = to
			case to:
				x.Device = from
			}
		}
	}
}

func menuAddress() error {
	return opened(func(s *service.Service) error {
		d, _, _, err := s.Current()
		if err != nil {
			return err
		}
		used := interfaces(d, true)
		if len(used) == 0 {
			return errors.New("BrickGate configures no card of this machine: add the interfaces in the web console")
		}
		id, fixed, address, gateway := used[0].Value, true, "", "-"
		var a netip.Prefix
		var g netip.Addr
		if err := walk("Address of a card", []page{
			{name: "Interface", fields: func() []huh.Field {
				return []huh.Field{choice("Which interface?", "", &id, used...)}
			}},
			{name: "IPv4", before: func() error {
				now := d.Index()[model.ID(id)].Data.(*model.Interface).IPv4
				fixed, address, gateway = now.Mode != model.ModeDHCP, "", "-"
				if now.Mode == model.ModeStatic {
					address = now.Address.String()
				}
				if now.Gateway.IsValid() {
					gateway = now.Gateway.String()
				}
				return nil
			}, fields: func() []huh.Field {
				return []huh.Field{choice("How does it get its IPv4 address?", "IPv6 stays as it is.", &fixed,
					huh.NewOption("It is fixed", true), huh.NewOption("By DHCP, from another machine on its cable", false))}
			}},
			{name: "Address", skip: func() bool { return !fixed }, fields: func() []huh.Field {
				return []huh.Field{
					text("Address, with the length of the network", "Such as 192.0.2.1/24. The range of DHCP and the access to the console follow it.", &address, func(x string) (err error) {
						if a, err = netip.ParsePrefix(strings.TrimSpace(x)); err != nil || !a.Addr().Is4() {
							return fmt.Errorf("%q is not an address with its network, such as 192.0.2.1/24", x)
						}
						return nil
					}),
					text("Gateway (- for none, as on an internal network)", "", &gateway, func(x string) (err error) {
						if g = (netip.Addr{}); strings.TrimSpace(x) == "-" {
							return nil
						}
						if g, err = netip.ParseAddr(strings.TrimSpace(x)); err != nil || !a.Masked().Contains(g) || g == a.Addr() {
							return fmt.Errorf("%q is not another address of that network", x)
						}
						return nil
					}),
				}
			}},
		}); err != nil {
			return err
		}
		if !fixed {
			a, g = netip.Prefix{}, netip.Addr{}
		}
		return trial(s, func(d *model.Document) error { setAddress(d, model.ID(id), a, g); return nil })
	})
}

// setAddress changes the IPv4 address of an interface (none: by DHCP) and what would stay behind in the old network: the
// range of its DHCP server, and the access to the console and to SSH of who had it there.
func setAddress(d *model.Document, id model.ID, a netip.Prefix, gateway netip.Addr) {
	x := d.Index()[id].Data.(*model.Interface)
	was := x.IPv4
	if !a.IsValid() {
		x.IPv4 = model.Addressing{Mode: model.ModeDHCP, DefaultRoute: true}
	} else {
		x.IPv4 = model.Addressing{Mode: model.ModeStatic, Address: a, Gateway: gateway}
	}
	if was.Mode != model.ModeStatic {
		return
	}
	for _, o := range d.Objects {
		if p, ok := o.Data.(*model.DHCPServer); ok && p.Interface == id && !(a.IsValid() && a.Contains(p.From) && a.Contains(p.To)) {
			pool := ""
			if a.IsValid() {
				pool = service.UsualPool(a)
			}
			from, to, _ := strings.Cut(pool, "-")
			if p.Enabled = p.Enabled && pool != ""; pool != "" {
				p.From, p.To = netip.MustParseAddr(from), netip.MustParseAddr(to)
			}
		}
	}
	own := id + ":network" // follows the interface
	follow := func(networks []model.ID) []model.ID {
		for _, n := range networks {
			o := d.Index()[n]
			if o == nil {
				continue // follows by itself
			}
			if x, ok := o.Data.(*model.Network); ok && x.IPv4.IsValid() && x.IPv4.Overlaps(was.Address) && !slices.Contains(networks, own) {
				return append(slices.Clone(networks), own)
			}
		}
		return networks
	}
	c, sh := d.Index()["console"].Data.(*model.Console), d.Index()["shell"].Data.(*model.Shell)
	c.Networks, c.Before, sh.Networks = follow(c.Networks), follow(c.Before), follow(sh.Networks)
}

func menuPassword() error {
	const system = "" // no account has this name
	who := system
	var list []huh.Option[string]
	if err := opened(func(s *service.Service) error {
		accounts, err := s.Store.Accounts()
		for _, a := range accounts {
			if a.Role == store.Admin {
				who = cmp.Or(who, a.Username)
			}
			list = append(list, huh.NewOption(fmt.Sprintf("%s, of the web console (%s)", a.Username, a.Role), a.Username))
		}
		return err
	}); err != nil {
		return err
	}
	list = append(list, huh.NewOption("root, of this machine", system))
	if err := one("Passwords", choice("Whose password was lost?", "The sessions of an account end, and its second factor is removed.", &who, list...)); err != nil {
		return err
	}
	if who == system {
		return attached("passwd", "root")
	}
	return itself("user", "password", "--", who)
}

func menuPing() error {
	where := ""
	if err := one("Ping", text("Address or name", "Ctrl+C ends it.", &where, func(x string) error {
		if x == "" || strings.HasPrefix(x, "-") {
			return errors.New("an address or a name is needed")
		}
		return nil
	})); err != nil {
		return err
	}
	return attached("ping", "-c", "10", where)
}

func menuLog() error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	files, err := filepath.Glob(filepath.Join(cfg.LogDir, "firewall-*.log"))
	if err != nil || len(files) == 0 {
		return errors.Join(errors.New("nothing was logged yet"), err)
	}
	slices.Sort(files)
	fmt.Println("Ctrl+C returns to the menu.")
	return attached("tail", "-n", "20", "-f", files[len(files)-1])
}

func menuEarlier() error {
	number := ""
	if err := opened(func(s *service.Service) error {
		_, now, _, err := s.Current()
		if err != nil {
			return err
		}
		all, err := s.Store.Revisions(now.Number, 30)
		if err != nil {
			return err
		}
		var list []huh.Option[string]
		for _, r := range all {
			if r.State == store.Active && r.Number != now.Number && len(list) < 10 {
				list = append(list, huh.NewOption(fmt.Sprintf("%d  %s  by %s", r.Number, time.UnixMilli(r.At).Format(time.DateTime), r.Author), fmt.Sprint(r.Number)))
			}
		}
		if len(list) == 0 {
			return errors.New("there is no configuration before this one")
		}
		number = list[0].Value
		return one("Earlier configuration", choice("Which one?", "Accounts and passwords stay as they are now.", &number, list...))
	}); err != nil {
		return err
	}
	return itself("rollback", number)
}

func menuAccess() error {
	what := "open"
	list := []huh.Option[string]{
		huh.NewOption("Every address, on every card", "open"),
		huh.NewOption("One network only", "reset"),
	}
	if err := opened(func(s *service.Service) error {
		d, _, _, err := s.Current()
		if err == nil && d.Index()["console"].Data.(*model.Console).Opened() {
			what = "restrict"
			list = append([]huh.Option[string]{huh.NewOption("Return to who reached it before", "restrict")}, list[1:]...)
		}
		return err
	}); err != nil {
		return err
	}
	network := ""
	if err := walk("Who reaches the web console", []page{
		{name: "Access", fields: func() []huh.Field {
			return []huh.Field{choice("Who may open the web console?",
				"\"Every address\" is for who is locked out. The whole Internet can try passwords there until you return to the restriction, here or in the console.", &what, list...)}
		}},
		{name: "Network", skip: func() bool { return what != "reset" }, fields: func() []huh.Field {
			return []huh.Field{text("Network that reaches the console", "Such as 192.0.2.0/24, or one address: 192.0.2.7/32", &network, func(x string) error {
				if _, err := netip.ParsePrefix(x); err != nil {
					return fmt.Errorf("%q is not a network such as 192.0.2.0/24", x)
				}
				return nil
			})}
		}},
	}); err != nil {
		return err
	}
	if what == "reset" {
		return itself("access", "reset", "--allow", network)
	}
	return itself("access", what)
}

// factory erases what the setup and the console made. The machine asks for its first setup again.
func factory() error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	if cfg.DBDriver == "mariadb" {
		return errors.New("the configuration is in MariaDB, on another machine perhaps: empty that database there")
	}
	word := ""
	if err := one("Factory defaults", text("Type ERASE to go on",
		"The configuration, the accounts, the keys of the VPN, the stored backups and the logs are erased, and cannot be brought back. Nothing passes until a new setup.",
		&word, nil)); err != nil {
		return err
	}
	if word != "ERASE" {
		return errors.New("nothing was changed")
	}
	fmt.Println("Erasing...")
	if err := systemctl("disable", "--now", "brickgate.service", "brickgate-agent.service", "brickgate-boot.service"); err != nil {
		return err
	}
	_ = systemctl("stop", "brickgate-usage.service", "brickgate-usage-redis.service") // seldom there
	if err := agent.GiveBack(agent.Linux{}, stateDir); err != nil {
		return err
	}
	for _, dir := range []string{cfg.DataDir, stateDir, "/var/lib/brickgate-usage", cfg.LogDir} {
		list, err := os.ReadDir(dir)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		for _, f := range list {
			if err := os.RemoveAll(filepath.Join(dir, f.Name())); err != nil {
				return err
			}
		}
	}
	// what the console gave to the shell; the package made this user without a way in
	_ = exec.Command("usermod", "-p", "*", "loginuser").Run()
	_ = os.RemoveAll("/home/loginuser/.ssh")
	if _, err := os.Stat("/etc/systemd/system/getty@tty1.service.d/brickgate-first.conf"); err != nil { // not of the image
		_ = os.Symlink("/usr/share/brickgate/setup.issue", howToSetUp)
		fmt.Println("Erased. The network is as it was before BrickGate. Set it up again with: brickgate setup")
		os.Exit(0)
	}
	if err := os.WriteFile(firstStart, nil, 0o644); err != nil {
		return err
	}
	fmt.Println("Erased. The machine starts again with its first setup.")
	return systemctl("reboot")
}
