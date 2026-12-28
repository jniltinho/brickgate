package cmd

import (
	"errors"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"

	"brickgate/internal/model"
	"brickgate/internal/service"
)

// The frame shows its steps and an error beside the field, and Esc and Ctrl+C mean different things.
func TestFrame(t *testing.T) {
	t.Setenv("TERM", "linux")
	press := func(m tea.Model, keys ...tea.KeyPressMsg) tea.Model {
		for _, k := range keys {
			var cmd tea.Cmd
			m, cmd = m.Update(k)
			for i := 0; cmd != nil && i < 5; i++ {
				m, cmd = m.Update(cmd())
			}
		}
		return m
	}
	begin := func() tea.Model {
		value, which := "x", "a"
		form := formOf(text("Address", "Such as this", &value, func(s string) error {
			if s != "xy" {
				return errors.New("it is wrong")
			}
			return nil
		}), choice("Which", "", &which, huh.NewOption("First", "a"), huh.NewOption("Second", "b")))
		var m tea.Model = frame{form: form, title: "Test", names: []string{"One", "Two"}, at: 1}
		m.Init()
		m, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		return m
	}
	enter, esc := tea.KeyPressMsg{Code: tea.KeyEnter}, tea.KeyPressMsg{Code: tea.KeyEscape}
	m := press(begin(), enter)
	view := m.View().Content
	for _, want := range []string{"[x] One", "[>] Two", "Address", "it is wrong", "Esc back"} {
		if !strings.Contains(view, want) {
			t.Errorf("%q is missing in\n%s", want, view)
		}
	}
	for _, line := range strings.Split(view, "\n") {
		if n := lipgloss.Width(line); n > 80 {
			t.Errorf("%d columns: %s", n, line)
		}
	}
	if n := lipgloss.Height(view); n > 24 {
		t.Error(n, "lines")
	}
	m = press(begin(), tea.KeyPressMsg{Code: 'y', Text: "y"}, enter, tea.KeyPressMsg{Code: '/', Text: "/"}, tea.KeyPressMsg{Code: 'z', Text: "z"})
	if view := m.View().Content; !strings.Contains(view, "Which") || !strings.Contains(view, "Second") {
		t.Errorf("a slash hides the choices\n%s", view)
	}
	if m = press(m, esc); !m.(frame).back {
		t.Error("Esc does not go back")
	}
	if m = press(begin(), tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}); m.(frame).back || !m.(frame).over {
		t.Error("Ctrl+C does not leave")
	}
}

// A simple terminal gets lines, and Enter takes what is offered.
func TestSimple(t *testing.T) {
	t.Setenv("TERM", "dumb")
	value, where := "192.0.2.0/24", "b"
	form := huh.NewForm(huh.NewGroup(
		text("Network", "", &value, func(s string) error {
			if s != "192.0.2.0/24" {
				return errors.New("it is wrong")
			}
			return nil
		}),
		choice("Where", "", &where, huh.NewOption("There", "a"), huh.NewOption("Here", "b")),
	)).WithTheme(huh.ThemeFunc(colours))
	var out strings.Builder
	in := iotest.OneByteReader(strings.NewReader("x\n\n\n"))
	if err := form.WithAccessible(true).WithInput(in).WithOutput(&out).Run(); err != nil {
		t.Fatal(err)
	}
	if s := out.String(); value != "192.0.2.0/24" || where != "b" || !strings.Contains(s, "Network [192.0.2.0/24]: it is wrong") || !strings.Contains(s, "Where [2]") || strings.Contains(s, "\x1b") {
		t.Errorf("%q %q\n%q", value, where, s)
	}
}

// What a page that is not shown any more had is not among the answers.
func TestSettled(t *testing.T) {
	in := answers{first: true, Answers: service.Answers{Internal: "lan0", Address: "192.0.2.1/30", DHCP: "192.0.2.2-192.0.2.3", DNS: true,
		External: "-", ExternalAddress: "203.0.113.2/24", Gateway: "203.0.113.1", Rules: "web"}}
	if x := in.settled(); x.DHCP != "" || x.DNS || x.External != "" || x.ExternalAddress != "" || x.Gateway != "" || x.Rules != "" {
		t.Errorf("%+v", x)
	}
	in.External = "wan0"
	if x := in.settled(); x.ExternalAddress != "dhcp" || x.Gateway != "" || x.Rules != "web" {
		t.Errorf("%+v", x)
	}
	in.fixed = true
	if x := in.settled(); x.ExternalAddress != "203.0.113.2/24" || x.Gateway == "" {
		t.Errorf("%+v", x)
	}
}

func TestSetAddress(t *testing.T) {
	in := service.Answers{Allow: "192.0.2.0/24", SSH: "192.0.2.0/24", Internal: "lo", Address: "192.0.2.1/24", DHCP: "192.0.2.100-192.0.2.199"}
	make := func() *model.Document {
		edit, err := in.Configuration([]model.Object{{ID: "card-wan0", Kind: "interface", Name: "External",
			Data: &model.Interface{Device: "wan0", Enabled: true, IPv4: model.Addressing{Mode: model.ModeDHCP, DefaultRoute: true}}}})
		if err != nil {
			t.Fatal(err)
		}
		d := model.NewDocument()
		if err := edit(d); err != nil {
			t.Fatal(err)
		}
		d.Index()[service.InternalID].Data.(*model.Interface).Device = "lan0" // lo is no card, but every machine has it
		if err := d.Validate(); err != nil {
			t.Fatal(err)
		}
		return d
	}
	console := func(d *model.Document) *model.Console { return d.Index()["console"].Data.(*model.Console) }
	own := model.ID(service.InternalID + ":network")

	d := make()
	setAddress(d, service.InternalID, netip.MustParsePrefix("198.51.100.1/24"), netip.Addr{})
	pool := d.Index()["first-dhcp"].Data.(*model.DHCPServer)
	if err := d.Validate(); err != nil || !slices.Contains(console(d).Networks, own) || pool.From.String() != "198.51.100.100" || !pool.Enabled {
		t.Error(err, console(d).Networks, pool)
	}
	if !slices.Contains(d.Index()["shell"].Data.(*model.Shell).Networks, own) {
		t.Error("SSH stayed in the old network")
	}

	// the network outside never reaches the console because its address changed
	d = make()
	setAddress(d, "card-wan0", netip.MustParsePrefix("203.0.113.2/24"), netip.MustParseAddr("203.0.113.1"))
	if err := d.Validate(); err != nil || len(console(d).Networks) != 1 {
		t.Error(err, console(d).Networks)
	}

	exchange(d, "lan0", "wan0")
	if a, b := d.Index()[service.InternalID].Data.(*model.Interface), d.Index()["card-wan0"].Data.(*model.Interface); a.Device != "wan0" || b.Device != "lan0" {
		t.Error(a.Device, b.Device)
	}

	// open to every address, twice, and back
	d = make()
	console(d).Open()
	console(d).Open()
	if err := d.Validate(); err != nil || !console(d).Opened() {
		t.Fatal(err)
	}
	if err := d.Delete("administration", d.Index()["administration"].Version); err == nil {
		t.Error("the network of the way back was deleted")
	}
	console(d).Restrict()
	if c := console(d); c.AllowAny || c.Opened() || len(c.Before) > 0 || !slices.Equal(c.Networks, []model.ID{"administration"}) || d.Validate() != nil {
		t.Errorf("%+v", c)
	}
}
