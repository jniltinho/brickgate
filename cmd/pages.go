package cmd

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/huh/v2"
	"charm.land/lipgloss/v2"
	"golang.org/x/sys/unix"
	"golang.org/x/term"
)

// page is one subject of the questions at the terminal.
type page struct {
	name   string
	skip   func() bool
	before func() error // what its fields need to know; an error is shown in place of the fields
	fields func() []huh.Field
}

var (
	errBack = errors.New("nothing was chosen") // Esc on the first page
	errLeft = errors.New("nothing was changed")
)

// walk shows the pages in their order, and an earlier one again with Esc.
func walk(title string, pages []page) error {
	for i, step := 0, 1; i < len(pages); i += step {
		if i < 0 {
			return errBack
		}
		p := pages[i]
		if p.skip != nil && p.skip() {
			continue
		}
		var names []string
		at := 0
		for j, x := range pages {
			if x.skip == nil || !x.skip() {
				if j == i {
					at = len(names)
				}
				names = append(names, x.name)
			}
		}
		step = 1
		var fields []huh.Field
		if p.before != nil {
			if err := p.before(); err != nil {
				if simple() {
					return err
				}
				step = -1
				fields = []huh.Field{huh.NewNote().Title("This cannot be").Description(err.Error() + "\n\nEnter goes back.").Next(true)}
			}
		}
		if fields == nil {
			fields = p.fields()
		}
		switch err := present(title, names, at, fields); {
		case errors.Is(err, errBack):
			step = -1
		case err != nil:
			return err
		}
		if i == 0 && step < 0 {
			return errBack
		}
	}
	return nil
}

// one asks a single page.
func one(title string, fields ...huh.Field) error {
	return walk(title, []page{{name: title, fields: func() []huh.Field { return fields }}})
}

// simple tells that the terminal moves no cursor: the same fields are asked as lines.
func simple() bool {
	t := os.Getenv("TERM")
	return t == "" || t == "dumb"
}

func formOf(fields ...huh.Field) *huh.Form {
	keys := huh.NewDefaultKeyMap()
	keys.Select.Filter.Unbind() // "/" would hide the choices
	return huh.NewForm(huh.NewGroup(fields...)).WithTheme(huh.ThemeFunc(colours)).WithShowHelp(false).WithKeyMap(keys)
}

func present(title string, names []string, at int, fields []huh.Field) error {
	form := formOf(fields...)
	if simple() {
		if len(names) > 1 {
			fmt.Printf("\n%s (%d of %d)\n", names[at], at+1, len(names))
		}
		in := &untilEnd{File: os.Stdin}
		if err := form.WithAccessible(true).WithInput(in).Run(); err != nil {
			return err
		}
		if in.over { // the fields took it for an answer
			return errLeft
		}
		return nil
	}
	// a serial line does not say its size
	if w, h, err := term.GetSize(int(os.Stdout.Fd())); err == nil && (w == 0 || h == 0) {
		_ = unix.IoctlSetWinsize(int(os.Stdout.Fd()), unix.TIOCSWINSZ, &unix.Winsize{Row: 24, Col: 80})
	}
	fmt.Print("\x1b[H\x1b[2J")
	defer fmt.Print("\x1b[H\x1b[2J")
	end, err := tea.NewProgram(frame{form: form, title: title, names: names, at: at}).Run()
	if err != nil {
		return errors.Join(errLeft, err)
	}
	switch m := end.(frame); {
	case m.back:
		return errBack
	case form.State != huh.StateCompleted:
		return errLeft
	}
	return nil
}

type untilEnd struct {
	*os.File
	over bool
}

func (r *untilEnd) Read(b []byte) (int, error) {
	n, err := r.File.Read(b)
	r.over = r.over || errors.Is(err, io.EOF)
	return n, err
}

// frame is what stays around the fields: the name, the steps and the keys.
type frame struct {
	form         *huh.Form
	title        string
	names        []string
	at           int
	screen       tea.WindowSizeMsg
	width, space int // of the box, and the lines for the fields in it
	back, over   bool
}

func (m frame) Init() tea.Cmd { return m.form.Init() }

func (m frame) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch x := msg.(type) {
	case tea.WindowSizeMsg:
		// one size for every page, so that nothing moves from one to the next
		m.screen, m.width, m.space = x, min(x.Width-2, 96), max(min(x.Height-2, 26)-7, 6)
		msg = tea.WindowSizeMsg{Width: m.width - m.side() - 6, Height: m.space}
	case tea.KeyPressMsg:
		switch x.String() {
		case "esc":
			m.back, m.over = true, true
			return m, tea.Quit
		case "ctrl+c":
			m.over = true
			return m, tea.Quit
		}
	}
	form, cmd := m.form.Update(msg)
	m.form = form.(*huh.Form)
	if m.form.State == huh.StateCompleted {
		m.over = true
		return m, tea.Quit
	}
	return m, cmd
}

// side is the width of the list of steps, which a narrow terminal does not get.
func (m frame) side() int {
	if len(m.names) < 2 || m.width < 70 {
		return 0
	}
	return 23
}

var (
	red   = lipgloss.Color("1")
	green = lipgloss.Color("2")
	bold  = lipgloss.NewStyle().Bold(true)
)

func (m frame) View() tea.View {
	if m.over || m.width == 0 {
		return tea.NewView("")
	}
	inner := m.width - 2
	title := " BrickGate   " + m.title
	if len(m.names) > 1 {
		title += fmt.Sprintf(" (%d of %d)", m.at+1, len(m.names))
	}
	head := bold.Foreground(lipgloss.Color("15")).Background(red).Width(inner).Render(title)
	body := lipgloss.NewStyle().PaddingLeft(2).Render(m.form.View())
	if m.side() > 0 {
		var steps []string
		for i, n := range m.names {
			switch {
			case i < m.at:
				steps = append(steps, lipgloss.NewStyle().Foreground(green).Render("[x] "+n))
			case i == m.at:
				steps = append(steps, bold.Render("[>] "+n))
			default:
				steps = append(steps, "[ ] "+n)
			}
		}
		body = lipgloss.JoinHorizontal(lipgloss.Top, lipgloss.NewStyle().PaddingLeft(1).Width(m.side()).Render(strings.Join(steps, "\n")), body)
	}
	body = lipgloss.NewStyle().Height(m.space + 1).MaxHeight(m.space + 1).Render(body)
	rule := strings.Repeat("─", inner)
	keys := " Enter next   Tab, Shift+Tab field   Esc back   Ctrl+C leave"
	box := lipgloss.NewStyle().Border(lipgloss.NormalBorder()).Width(m.width).Render(strings.Join([]string{head, "", body, rule, keys}, "\n"))
	return tea.NewView(lipgloss.Place(m.screen.Width, m.screen.Height-1, lipgloss.Center, lipgloss.Center, box))
}

func colours(dark bool) *huh.Styles {
	t := huh.ThemeBase(dark)
	if simple() {
		return t
	}
	for _, f := range []*huh.FieldStyles{&t.Focused, &t.Blurred} {
		f.Title, f.NoteTitle = bold, bold
		f.ErrorIndicator, f.ErrorMessage = f.ErrorIndicator.Foreground(red), f.ErrorMessage.Foreground(red)
		f.SelectedOption = bold
	}
	t.Focused.Base = t.Focused.Base.BorderStyle(lipgloss.NormalBorder()).BorderForeground(red)
	t.Focused.SelectSelector = t.Focused.SelectSelector.Foreground(red)
	t.Blurred.Base = t.Focused.Base.BorderStyle(lipgloss.HiddenBorder())
	return t
}

// text asks for a line. What to holds is offered.
func text(title, about string, to *string, check func(string) error) *huh.Input {
	if simple() {
		if *to != "" {
			title += " [" + *to + "]"
		}
		title += ":"                                                 // and a space of the style
		if usual, inner := *to, check; usual != "" && inner != nil { // Enter takes what is offered, and huh checks the empty line
			check = func(x string) error { return inner(cmp.Or(x, usual)) }
		}
	}
	f := huh.NewInput().Title(title).Description(about).Value(to)
	if check != nil {
		f.Validate(check)
	}
	return f
}

// choice asks for one of a few. What to holds is offered.
func choice[T comparable](title, about string, to *T, options ...huh.Option[T]) *huh.Select[T] {
	if simple() {
		usual := slices.IndexFunc(options, func(o huh.Option[T]) bool { return o.Value == *to })
		title += fmt.Sprintf(" [%d]", max(usual, 0)+1)
	}
	return huh.NewSelect[T]().Title(title).Description(about).Options(options...).Value(to)
}
