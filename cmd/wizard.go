package cmd

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"go-astaro/internal/agent"
	"go-astaro/internal/config"
	"go-astaro/internal/model"
	"go-astaro/internal/service"
	"go-astaro/internal/store"
)

// continuing tells whether this machine has the provisional configuration of a setup in the browser.
func continuing(s *service.Service, state string) bool {
	x, err := s.Store.Setup()
	if err != nil || x == nil || agent.NotTaken(state) == nil {
		return false
	}
	_, err = os.Stat(filepath.Join(state, "last-good.json"))
	return err == nil
}

// settle ends the wizard that may still answer, with what it left waiting, and learns from the agent what became of the
// change before. The caller has the lock.
func settle(s *service.Service) error {
	client, ok := s.Agent.(*agent.Client)
	if !ok {
		return errors.New("the settings name no agent_socket: this machine cannot be configured")
	}
	if err := errors.Join(systemctl("stop", "go-astaro.service"), systemctl("start", "go-astaro-agent.service")); err != nil {
		return err
	}
	if err := errors.Join(client.WaitSocket(20*time.Second), s.Start()); err != nil {
		return err
	}
	return s.UndoWaiting()
}

// inBrowser asks for the internal card, which only somebody at the machine can know, and shows the code that opens the
// wizard until somebody finished it.
func inBrowser(s *service.Service, cfg config.Config, state string) error {
	unlock, err := lockSetup() // held until the end: another terminal waits
	if err != nil {
		return err
	}
	defer unlock()
	if a, err := s.Store.Accounts(); err != nil {
		return err
	} else if len(a) > 0 {
		return errors.New("the setup was already done")
	}
	cards, err := physical()
	if err != nil {
		return err
	}
	if len(cards) == 0 {
		return errNoCard
	}
	fmt.Println("\nNetwork cards:")
	usual, address := cards[min(1, len(cards)-1)].name, firstAddress
	for _, c := range cards {
		fmt.Println("  " + c.String())
	}
	if d, _, err := s.Store.Current(); err == nil {
		if o := d.Index()[service.InternalID]; o != nil {
			x := o.Data.(*model.Interface)
			usual, address = x.Device, x.IPv4.Address.String()
		}
	}
	card, err := insist("Card of the internal network, where that computer is", usual, func(text string) error {
		return (&service.Answers{Internal: text}).Check(true)
	})
	if err != nil {
		return err
	}
	address, err = insist("Address of the firewall there", address, func(text string) error {
		if p, err := netip.ParsePrefix(text); err == nil && service.UsualPool(p) == "" {
			return errors.New("the wizard needs an IPv4 network of at least 8 addresses")
		}
		return (&service.Answers{Internal: card, Address: text}).Check(false)
	})
	if err != nil {
		return err
	}
	lower := raise([]string{card})
	fmt.Println("Looking for another DHCP server there...")
	other, err := agent.OtherServer(card)
	lower()
	if err != nil {
		return fmt.Errorf("it cannot be told whether another one gives addresses there: %w", err)
	}
	name := ""
	if other.IsValid() {
		name = other.String()
	}

	edit, err := service.Provisional(card, address, name == "")
	if err != nil {
		return err
	}
	// before the configuration: without it a power cut would leave the provisional one as the final one
	if err := s.Store.StartSetup(name); err != nil {
		return err
	}
	fmt.Println("Starting the console...")
	f := first{s: s, state: state, provisional: true, done: func() error { return nil }, apply: func() (store.Revision, error) {
		return s.ChangeHeld("setup", "command line", edit)
	}}
	if err := f.run(); err != nil {
		return err
	}
	if err := systemctl("restart", "go-astaro.service"); err != nil {
		return err
	}
	p := netip.MustParsePrefix(address)
	_, port, _ := net.SplitHostPort(cfg.Addr)
	if err := waitForBrowser(s, "https://"+net.JoinHostPort(p.Addr().String(), port), port, p, name); err != nil {
		return err
	}
	return errors.Join(finish(), leaseNames(s))
}

// insist asks until the answer can be.
func insist(text, usual string, check func(string) error) (string, error) {
	for {
		line, err := question(text, usual)
		if err != nil {
			return "", err
		}
		if err = check(line); err == nil {
			return line, nil
		}
		fmt.Println("  " + err.Error())
	}
}

// waitForBrowser shows the way in, with a new code whenever somebody asks here, until there is an administrator.
func waitForBrowser(s *service.Service, url, port string, inside netip.Prefix, other string) error {
	print := ""
	for range 20 { // the console is starting
		if n, _ := strconv.ParseUint(port, 10, 16); n != 0 {
			print = agent.ConsolePrint(context.Background(), uint16(n))
		}
		if print != "" {
			break
		}
		time.Sleep(time.Second)
	}
	if print == "" {
		return errors.New("the console does not answer: see journalctl -u go-astaro")
	}
	enter := make(chan struct{})
	go func() {
		for {
			if _, err := lines.ReadString('\n'); err != nil {
				return
			}
			enter <- struct{}{}
		}
	}()
	for {
		code, err := s.NewSetupCode()
		if err != nil {
			return err
		}
		if a, err := s.Store.Accounts(); err == nil && len(a) > 0 { // confirmed at that moment
			return nil
		}
		fmt.Printf("\n  Go on in the browser of a computer on that cable:\n\n    Address       %s\n    Setup code    %s\n    Certificate   SHA-256 %s\n                  %s\n\n", url, code, print[:48], print[48:])
		fmt.Println("  The browser will not know the certificate: compare it with the one above.")
		if other == "" {
			fmt.Println("  The computer gets its address from this firewall by DHCP.")
		} else {
			fmt.Printf("  %s gives the addresses there. The computer needs one in %s.\n", other, inside.Masked())
		}
		fmt.Println("  The code is good for one browser and one hour. Enter makes a new one, and ends the old.")
	wait:
		for tick := time.NewTicker(time.Second); ; {
			select {
			case <-enter:
				tick.Stop()
				break wait
			case <-tick.C:
				if a, err := s.Store.Accounts(); err == nil && len(a) > 0 {
					fmt.Println("\n  The setup was finished in the browser.")
					return nil
				}
			}
		}
	}
}

// leaseNames makes the name servers that DHCP gave those of the firewall, when the setup named none.
func leaseNames(s *service.Service) error {
	d, _, err := s.Store.Current()
	if err != nil {
		return err
	}
	o := d.Index()[service.ExternalID]
	if o == nil || o.Data.(*model.Interface).IPv4.Mode != model.ModeDHCP || len(d.Index()["system"].Data.(*model.System).NameServers) > 0 {
		return nil
	}
	fmt.Println("Waiting for the name servers of DHCP...")
	list := leaseServers(o.Data.(*model.Interface).Device)
	if len(list) == 0 {
		fmt.Println("DHCP gave none yet: set them in the console, or names are not found.")
		return nil
	}
	if _, err := s.Change("setup", "command line", func(d *model.Document) error {
		d.Index()["system"].Data.(*model.System).NameServers = list
		return nil
	}); err != nil {
		fmt.Println("The name servers of DHCP were not taken: " + err.Error())
	}
	return nil
}
