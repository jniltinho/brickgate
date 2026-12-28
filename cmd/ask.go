package cmd

import (
	"errors"
	"fmt"
	"net/netip"
	"strings"

	"charm.land/huh/v2"

	"brickgate/internal/model"
	"brickgate/internal/service"
)

// settled are the answers without what an earlier choice left over on a page that is not shown any more.
func (in *answers) settled() service.Answers {
	out := in.Answers
	if out.Internal == "-" {
		out.Internal = ""
	}
	if out.External == "-" {
		out.External = ""
	}
	if !in.first {
		return out
	}
	if p, err := netip.ParsePrefix(out.Address); err == nil && service.UsualPool(p) == "" {
		out.DHCP, out.DNS = "", false
	}
	switch {
	case out.External == "":
		out.ExternalAddress, out.Gateway, out.Rules = "", "", ""
	case !in.fixed:
		out.ExternalAddress, out.Gateway = "dhcp", ""
	}
	return out
}

// valid checks one answer among the others, for the page to show the error beside it.
func (in *answers) valid(field string, put func(*service.Answers, string)) func(string) error {
	return func(text string) error {
		if text == "" {
			return errors.New("an answer is needed")
		}
		try := in.settled()
		put(&try, text)
		return onField(try.Check(false), field)
	}
}

func options(cards []card) (out []huh.Option[string]) {
	for _, c := range cards {
		out = append(out, huh.NewOption(c.String(), c.name))
	}
	return out
}

// ask completes the answers at the terminal, and ends with the review.
func (in *answers) ask(s *service.Service, cards []model.Object) error {
	var pages []page
	if in.first {
		fmt.Println("Looking at the network cards...")
		unlock, err := lockSetup() // it turns cards on and off again
		if err != nil {
			return err
		}
		found, err := physical()
		unlock()
		if err != nil {
			return err
		}
		if len(found) == 0 {
			return errNoCard
		}
		pages = in.newMachine(found)
	} else {
		pages = in.thisMachine(cards)
	}
	open := in.Allow != "" && in.SSH != "" && !in.first
	pages = append(pages, page{name: "Access", skip: func() bool { return open }, before: func() error {
		if p, err := netip.ParsePrefix(in.settled().Address); err == nil && (in.Allow == "" || in.Allow == in.usualAllow) {
			if in.SSH == in.Allow {
				in.SSH = ""
			}
			in.usualAllow = p.Masked().String()
			in.Allow = in.usualAllow
		}
		if in.SSH == "" {
			if in.SSH = in.Allow; in.first || in.SSH == "" {
				in.SSH = "-"
			}
		}
		return nil
	}, fields: func() []huh.Field {
		return []huh.Field{
			text("Network that reaches the console", "Its computers open the console in the browser.", &in.Allow, in.valid("allow", func(a *service.Answers, x string) { a.Allow = x })),
			text("Network that reaches SSH (- for nobody)", "", &in.SSH, in.valid("ssh", func(a *service.Answers, x string) { a.SSH = x })),
		}
	}}, page{name: "Administrator", fields: func() []huh.Field { return in.accountFields(s) }})
	var review string
	apply := true
	pages = append(pages, page{name: "Review", before: func() error {
		x := *in
		_, try, err := x.result(cards)
		if err == nil {
			review = strings.TrimPrefix(strings.TrimSpace(x.summary(try)), "The firewall will have:\n")
		}
		return err
	}, fields: func() []huh.Field {
		return []huh.Field{huh.NewNote().Description(review),
			choice("Apply this? Without a confirmation it is undone.", "", &apply,
				huh.NewOption("Yes, use it", true), huh.NewOption("No, leave this machine as it is", false))}
	}})
	if err := walk("First setup of this firewall", pages); err != nil {
		return err
	}
	if !apply {
		return errLeft
	}
	return nil
}

// newMachine are the pages of both networks where nothing is configured.
func (in *answers) newMachine(cards []card) []page {
	if in.Internal == "" {
		in.Internal = cards[min(1, len(cards)-1)].name
	}
	if in.Address == "" {
		in.Address = firstAddress
	}
	if in.Rules == "" {
		in.Rules = "web"
	}
	if in.External == "" && len(cards) > 1 {
		in.External = cards[0].name // another one, when that is the internal: see the page
	}
	in.fixed = in.ExternalAddress != "" && in.ExternalAddress != "dhcp"
	about := "Your computers are on it."
	if len(cards) == 1 {
		about = "This machine has a single card: until there is another one, nothing passes through it."
	}
	pool := func() string {
		p, err := netip.ParsePrefix(in.Address)
		if err != nil {
			return ""
		}
		return service.UsualPool(p)
	}
	other, usual := "", ""
	return []page{{name: "Internal network", fields: func() []huh.Field {
		return []huh.Field{
			choice("Card of the internal network", about, &in.Internal, options(cards)...),
			text("Address of the firewall there", "Such as "+firstAddress, &in.Address,
				in.valid("address", func(a *service.Answers, x string) { a.Address, a.DHCP = x, "" })),
		}
	}}, {name: "DHCP and DNS", skip: func() bool { return pool() == "" }, before: func() error {
		wrong := in.valid("dhcp", func(a *service.Answers, x string) { a.DHCP = x })(in.DHCP) != nil
		if in.looked != in.Internal {
			in.looked = in.Internal
			other, usual, in.DNS = "", pool(), true
			if found, err := otherServer(in.Internal); err != nil {
				other, usual = "It cannot be told whether another machine gives addresses there: "+err.Error()+". ", "-"
			} else if found.IsValid() {
				other, usual = found.String()+" gives addresses there already: two would disturb each other. ", "-"
			}
			in.DHCP = usual
		} else if wrong {
			in.DHCP = pool()
		}
		return nil
	}, fields: func() []huh.Field {
		if simple() && other != "" {
			fmt.Println(other)
		}
		return []huh.Field{
			text("Addresses for the computers there (- for none)", other+"First-last. The firewall gives them by DHCP.", &in.DHCP,
				in.valid("dhcp", func(a *service.Answers, x string) { a.DHCP = x })),
			choice("Answer their questions for names (DNS)", "", &in.DNS, huh.NewOption("Yes", true), huh.NewOption("No", false)),
		}
	}}, {name: "Internet", skip: func() bool { return len(cards) == 1 }, before: func() error {
		if in.External == "" || in.External == in.Internal {
			for _, c := range cards {
				if c.name != in.Internal {
					in.External = c.name
					break
				}
			}
		}
		return nil
	}, fields: func() []huh.Field {
		var rest []card
		for _, c := range cards {
			if c.name != in.Internal {
				rest = append(rest, c)
			}
		}
		return []huh.Field{
			choice("Card of the network outside", "The modem or the router of the provider is on it.", &in.External, append(options(rest), huh.NewOption("None now", "-"))...),
			choice("How that card gets its address", "", &in.fixed, huh.NewOption("By DHCP, from the provider or its router", false), huh.NewOption("It is fixed: I have it at hand", true)),
		}
	}}, {name: "Fixed address", skip: func() bool { return !in.outside() || !in.fixed }, before: func() error {
		if in.ExternalAddress == "dhcp" {
			in.ExternalAddress = ""
		}
		if in.NameServers == "-" {
			in.NameServers = ""
		}
		return nil
	}, fields: func() []huh.Field {
		return []huh.Field{
			text("Address of the firewall outside", "Such as 203.0.113.2/24", &in.ExternalAddress,
				in.valid("external_address", func(a *service.Answers, x string) { a.ExternalAddress = x })),
			text("Gateway", "The router of the provider.", &in.Gateway, in.valid("gateway", func(a *service.Answers, x string) { a.Gateway = x })),
			in.serversField("Name servers, separated by commas"),
		}
	}}, {name: "Name servers", skip: func() bool { return in.outside() && in.fixed }, before: func() error {
		if in.NameServers == "" {
			in.NameServers = "-"
		}
		return nil
	}, fields: func() []huh.Field {
		title := "Name servers, separated by commas (- for none)"
		if in.outside() {
			title = "Name servers, separated by commas (- for those of DHCP)"
		}
		return []huh.Field{in.serversField(title)}
	}}, {name: "What may go out", skip: func() bool { return !in.outside() }, fields: func() []huh.Field {
		return []huh.Field{choice("What the internal network may do outside", "With the address of the firewall. Nothing comes in, whatever you choose.", &in.Rules,
			huh.NewOption("Web and DNS", "web"), huh.NewOption("Everything", "all"), huh.NewOption("Nothing until there are rules", "none"))}
	}}}
}

func (in *answers) outside() bool { return in.External != "" && in.External != "-" }

func (in *answers) serversField(title string) huh.Field {
	return text(title, "", &in.NameServers, in.valid("name_servers", func(a *service.Answers, x string) { a.NameServers = x }))
}

// thisMachine are the pages of a Debian of one's own, whose cards stay as they are but for the internal one.
func (in *answers) thisMachine(cards []model.Object) []page {
	given := in.KeepNetwork || in.Internal != "" && in.Address != ""
	list := []huh.Option[string]{}
	now := map[string]string{}
	for _, o := range cards {
		x := o.Data.(*model.Interface)
		list = append(list, huh.NewOption(describe(o), x.Device))
		if x.IPv4.Mode == model.ModeStatic {
			now[x.Device] = x.IPv4.Address.String()
		}
		if o.Name != "External" && in.Internal == "" && !given {
			in.Internal = x.Device
		}
	}
	names, _ := cardNames(netDevices)
	for _, n := range names {
		if !hasOption(list, n) {
			list = append(list, huh.NewOption(fmt.Sprintf("%-10s without an address now", n), n))
		}
	}
	list = append(list, huh.NewOption("None: every card stays as it is", "-"))
	if in.Internal == "" {
		in.Internal = "-"
	}
	return []page{{name: "Internal network", skip: func() bool { return given }, fields: func() []huh.Field {
		return []huh.Field{choice("Card of the internal network", "The other cards stay as they are configured now.", &in.Internal, list...)}
	}}, {name: "Its address", skip: func() bool { return given || in.Internal == "-" }, before: func() error {
		if in.Address == in.usualAddress {
			in.usualAddress = now[in.Internal]
			in.Address = in.usualAddress
		}
		return nil
	}, fields: func() []huh.Field {
		return []huh.Field{text("Address of the firewall there", "Such as 192.0.2.1/24", &in.Address,
			in.valid("address", func(a *service.Answers, x string) { a.Address = x }))}
	}}}
}

func hasOption(list []huh.Option[string], value string) bool {
	for _, o := range list {
		if o.Value == value {
			return true
		}
	}
	return false
}
