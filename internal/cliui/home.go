package cliui

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/eyupio/reet.sh/internal/quote"
)

type menuState struct {
	entries []Command
	cursor  int
	title   string
}

type homeModel struct {
	menuState
	stack              []menuState
	width, height      int
	colour             bool
	version            string
	searching, editing bool
	query, problem     string
	input              textinput.Model
	choice             []string
	typed              map[string]string // arguments last run from the editor, by command
	check              func() Status     // nil where there is nothing to check
	status             *Status
}

// Status is what home says about this machine. Next names what to do about it, and is empty when there is nothing.
type Status struct {
	Good       bool
	Text, Next string
}

func newHome(version string) homeModel {
	input := textinput.New()
	input.CharLimit = 4096
	// Static even when motion is enabled: home has nothing to animate.
	input.SetStyles(textinput.Styles{})
	return homeModel{menuState: menuState{entries: HomeCommands(), title: "Home"},
		width: 80, height: 30, colour: Colour(), version: version, input: input, typed: map[string]string{}}
}

// Home keeps its place, its search and its typed arguments from one command to the next.
type Home struct{ model homeModel }

// NewHome is home for this version. check reads this machine's state, and is run beside the menu each time it opens.
func NewHome(version string, check func() Status) *Home {
	m := newHome(version)
	m.check = check
	return &Home{m}
}

// Choose returns only after Bubble Tea has restored the terminal. The caller
// can now run the real CLI with its prompts, passwords and subprocesses intact.
func (h *Home) Choose(ctx context.Context, in io.Reader, out io.Writer) ([]string, error) {
	result, err := tea.NewProgram(h.model, tea.WithContext(ctx), tea.WithInput(in), tea.WithOutput(out)).Run()
	if err != nil {
		return nil, err
	}
	m := result.(homeModel)
	h.model = m.reopened()
	return m.choice, nil
}

// reopened is home as it is shown after the command it chose.
func (m homeModel) reopened() homeModel {
	m.choice = nil
	if m.editing {
		m = m.closeEditor()
	}
	return m
}

func (m homeModel) Init() tea.Cmd {
	if m.check == nil {
		return nil
	}
	return func() tea.Msg { return m.check() }
}

func (m homeModel) items() []Command {
	if m.query == "" {
		return m.entries
	}
	var result []Command
	var visit func([]Command, string)
	visit = func(commands []Command, group string) {
		for _, c := range commands {
			if c.Group == "" {
				c.Group = group
			}
			if strings.Contains(strings.ToLower(c.Name+" "+c.Title+" "+c.Summary+" "+strings.Join(c.Args, " ")), strings.ToLower(m.query)) {
				result = append(result, c)
			}
			visit(c.Children, c.Group)
		}
	}
	visit(Commands(), "")
	return result
}

// edit opens the selected command's arguments, with room to type the next one.
func (m homeModel) edit(c Command) (homeModel, tea.Cmd) {
	m.editing = true
	m.problem = ""
	m.input.Prompt = c.Args[0] + " "
	m.input.SetWidth(max(m.width-len(m.input.Prompt)-2, 1))
	value, again := m.typed[c.Name]
	if !again {
		if value = QuoteArgs(c.Args[1:]); value != "" {
			value += " "
		}
	}
	m.input.SetValue(value)
	m.input.CursorEnd()
	return m, m.input.Focus()
}

// closeEditor goes back to the menu, or to the search the editor was opened from.
func (m homeModel) closeEditor() homeModel {
	m.editing = false
	m.problem = ""
	if !m.searching {
		m.input.Blur()
		return m
	}
	m.input.Prompt = "/ "
	m.input.SetWidth(max(m.width-6, 1))
	m.input.SetValue(m.query)
	m.input.CursorEnd()
	return m
}

// consents is whether arguments agree to something. They are not kept: agreeing is typed each time.
func consents(args []string) bool {
	return slices.ContainsFunc(args, func(arg string) bool {
		name, _, _ := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		return strings.HasPrefix(arg, "-") && (name == "yes" || name == "apply" || name == "confirm")
	})
}

func (m homeModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case Status:
		m.status = &msg
	case tea.WindowSizeMsg:
		m.width, m.height = max(msg.Width, 1), max(msg.Height, 1)
		m.input.SetWidth(max(m.width-6, 1))
		if m.editing {
			m.input.SetWidth(max(m.width-len(m.input.Prompt)-2, 1))
		}
	case tea.KeyPressMsg:
		key := msg.String()
		if key == "ctrl+c" {
			m.choice = nil
			return m, tea.Quit
		}
		if m.width < 24 || m.height < 8 {
			if key == "esc" || key == "q" {
				return m, tea.Quit
			}
			return m, nil
		}
		if m.editing {
			switch key {
			case "esc":
				return m.closeEditor(), nil
			case "enter":
				args, err := SplitArgs(m.input.Value())
				if err != nil {
					m.problem = err.Error()
					return m, nil
				}
				items := m.items()
				if len(items) > 0 {
					if c := items[m.cursor]; consents(args) {
						delete(m.typed, c.Name)
					} else {
						m.typed[c.Name] = m.input.Value()
					}
					m.choice = append([]string{items[m.cursor].Args[0]}, args...)
					return m, tea.Quit
				}
			}
			var cmd tea.Cmd
			m.input, cmd = m.input.Update(msg)
			return m, cmd
		}
		if m.searching {
			switch key {
			case "esc":
				m.searching = false
				m.query = ""
				m.cursor = 0
				m.input.Blur()
				return m, nil
			case "up", "down", "enter", "tab", "?": // Selection keys still work while typing.
			default:
				var cmd tea.Cmd
				m.input, cmd = m.input.Update(msg)
				m.query = plain(m.input.Value())
				m.cursor = 0
				return m, cmd
			}
		}
		items := m.items()
		switch key {
		case "q":
			return m, tea.Quit
		case "esc":
			if m.query != "" {
				m.query = ""
				m.cursor = 0
			} else if len(m.stack) > 0 {
				m.menuState = m.stack[len(m.stack)-1]
				m.stack = m.stack[:len(m.stack)-1]
			} else {
				return m, tea.Quit
			}
		case "/":
			m.searching = true
			m.input.Prompt = "/ "
			m.input.SetValue(m.query)
			return m, m.input.Focus()
		case "up", "k":
			m.cursor = max(m.cursor-1, 0)
		case "down", "j":
			m.cursor = min(m.cursor+1, max(len(items)-1, 0))
		case "home", "g":
			m.cursor = 0
		case "end", "G":
			m.cursor = max(len(items)-1, 0)
		case "pgup":
			m.cursor = max(m.cursor-max(m.height-8, 1), 0)
		case "pgdown":
			m.cursor = min(m.cursor+max(m.height-8, 1), max(len(items)-1, 0))
		case "?":
			if len(items) > 0 {
				c := items[m.cursor]
				m.choice = append(append([]string{}, c.Args...), "--help")
				if c.Args[0] == "backup" {
					m.choice = []string{"backup", "--help"}
				}
				if strings.HasPrefix(c.Name, "agent vm") { // start, stop and signin read --help as a missing name
					m.choice = []string{"agent", "vm", "--help"}
				}
				return m, tea.Quit
			}
		case "e", "tab":
			if len(items) > 0 {
				return m.edit(items[m.cursor])
			}
		case "enter":
			if len(items) > 0 {
				c := items[m.cursor]
				if len(c.Children) > 0 {
					previous := m.menuState
					if m.query != "" {
						previous.cursor = 0
					}
					m.stack = append(m.stack, previous)
					m.menuState = menuState{entries: c.Children, title: c.Title}
					m.searching = false
					m.query = ""
					m.input.Blur()
				} else if c.Edit {
					return m.edit(c)
				} else {
					m.choice = append([]string{}, c.Args...)
					return m, tea.Quit
				}
			}
		}
	}
	return m, nil
}

func (m homeModel) View() tea.View {
	var rows []string
	if m.width < 24 || m.height < 8 {
		rows = []string{"reet.sh", "Resize to at least 24 × 8.", "Esc / q quit"}
	} else {
		rows = []string{pad(Brand(m.colour), max(m.width-len(m.version)-4, 7)) + styled(plain(m.version), "muted", m.colour), styled(Tagline, "muted", m.colour), ""}
		if m.editing {
			rows = append(rows, "Arguments · "+m.items()[m.cursor].Title, m.input.View())
			if m.problem != "" {
				rows = append(rows, styled(m.problem, "fail", m.colour))
			}
			if m.height >= 14 {
				rows = append(rows, "")
				for _, line := range strings.Split(ansi.Wrap(m.items()[m.cursor].Summary, m.width, ""), "\n") {
					rows = append(rows, styled(line, "muted", m.colour))
				}
			}
			if m.height >= 10 {
				rows = append(rows, "", "Quoted words only; no shell expansion.")
			}
			rows = append(rows, "Enter run   Esc cancel")
		} else {
			if m.searching {
				rows = append(rows, m.input.View())
			} else if m.query != "" {
				rows = append(rows, "/ "+plain(m.query))
			}
			items := m.items()
			if m.width >= 72 && m.height >= 16 {
				return m.wideView(rows, items)
			}
			var body []string
			selected, group := 0, ""
			for i, c := range items {
				g := c.Group
				if g == "" {
					g = m.title
				}
				if g != group {
					if group != "" && m.height >= 28 {
						body = append(body, "")
					}
					body = append(body, styled("  "+strings.ToUpper(g), "muted", m.colour))
					group = g
				}
				prefix := "  "
				role := ""
				if i == m.cursor {
					prefix = "› "
					role = "accent"
					selected = len(body)
				}
				line := prefix + pad(c.Title, 18)
				if m.width >= 64 {
					line += styled(c.Summary, "muted", m.colour)
				}
				body = append(body, styled(line, role, m.colour))
			}
			if len(items) == 0 {
				body = []string{"Nowt matches just yet.", "Try another search, or Esc to clear it."}
			}
			footer := []string{"", "↑/↓ j/k move   Enter open   / search", "e edit   ? help   Esc back   q quit"}
			if m.searching {
				footer = []string{"", "↑/↓ select   Enter open   Tab edit", "? help   Esc clear   Ctrl+C quit"}
			}
			if m.width < 40 {
				footer = []string{"", "↑/↓ j/k · Enter open", "e edit  ? help  / search", "Esc back  q quit"}
				if m.searching {
					footer = []string{"", "↑/↓ select · Enter open", "Tab edit  ? help  Esc clear"}
				}
			}
			if status := m.statusLine(); status != "" && m.height >= 18 {
				footer = append([]string{"", status}, footer[1:]...)
			}
			compact := m.width < 64 && m.height >= 12
			if compact && len(items) > 0 {
				footer = append([]string{styled(items[m.cursor].Summary, "muted", m.colour)}, footer...)
			}
			available := max(m.height-len(rows)-len(footer), 1)
			start := max(0, selected-available+2)
			start = min(start, max(len(body)-available, 0))
			end := min(start+available, len(body))
			rows = append(rows, body[start:end]...)
			rows = append(rows, footer...)
		}
	}
	for i := range rows {
		rows[i] = fit(rows[i], m.width)
	}
	view := tea.NewView(strings.Join(rows[:min(len(rows), m.height)], "\n"))
	view.AltScreen = true
	return view
}

// SplitArgs accepts shell-style quoting, but performs no expansion or execution.
func SplitArgs(s string) ([]string, error) {
	var args []string
	var word strings.Builder
	var quote rune
	escaped, started := false, false
	for _, r := range s {
		if unicode.IsControl(r) {
			return nil, fmt.Errorf("arguments cannot contain control characters")
		}
		if escaped {
			word.WriteRune(r)
			escaped = false
			started = true
			continue
		}
		if r == '\\' && quote != '\'' {
			escaped = true
			started = true
			continue
		}
		if quote != 0 {
			if r == quote {
				quote = 0
			} else {
				word.WriteRune(r)
			}
			started = true
			continue
		}
		switch r {
		case '\'', '"':
			quote = r
			started = true
		default:
			if unicode.IsSpace(r) {
				if started {
					args = append(args, word.String())
					word.Reset()
					started = false
				}
			} else {
				word.WriteRune(r)
				started = true
			}
		}
	}
	if escaped || quote != 0 {
		return nil, fmt.Errorf("close the quote or escape before running")
	}
	if started {
		args = append(args, word.String())
	}
	return args, nil
}

// plainArg is what a word may hold and be shown without quotes.
const plainArg = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_./:=,@%+"

func QuoteArgs(args []string) string {
	var words []string
	for _, arg := range args {
		if arg != "" && strings.Trim(arg, plainArg) == "" {
			words = append(words, arg)
			continue
		}
		words = append(words, quote.Shell(arg))
	}
	return strings.Join(words, " ")
}

type pauseModel struct {
	code, width int
	quit        bool
}

func (m pauseModel) Init() tea.Cmd { return nil }
func (m pauseModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
	case tea.KeyPressMsg:
		switch msg.String() {
		case "enter", "esc":
			return m, tea.Quit
		case "q", "ctrl+c":
			m.quit = true
			return m, tea.Quit
		}
	}
	return m, nil
}
func (m pauseModel) View() tea.View {
	status := "Command finished."
	if m.code != 0 {
		status = fmt.Sprintf("Command failed (exit %d).", m.code)
	}
	return tea.NewView("\n" + fit(status, m.width) + "\n" + fit("Enter / Esc home   q quit", m.width) + "\n")
}

// EnterFrame moves a command that must own the terminal onto the interface's
// full screen, under the same heading home uses, so choosing it does not drop
// the user back into shell scrollback. The command still talks to the real
// terminal, so its prompts and password input are unchanged.
func EnterFrame(out io.Writer, label string) {
	colour := Colour()
	fmt.Fprint(out, "\x1b[?1049h\x1b[2J\x1b[H")
	fmt.Fprintf(out, "%s  %s\n\n", Brand(colour), styled(plain(label), "muted", colour))
}

// LeaveFrame returns to home's caller: the shell screen as it was before reet.
func LeaveFrame(out io.Writer) { fmt.Fprint(out, "\x1b[?1049l") }

// Pause shows the result under the command's own output and waits for a key.
func Pause(ctx context.Context, in io.Reader, out io.Writer, code int) (bool, error) {
	result, err := tea.NewProgram(pauseModel{code: code, width: 80}, tea.WithContext(ctx), tea.WithInput(in), tea.WithOutput(out)).Run()
	if err != nil {
		return true, err
	}
	return result.(pauseModel).quit, nil
}

// statusLine is what is known about this machine, and what to do next.
func (m homeModel) statusLine() string {
	switch {
	case m.check == nil && m.status == nil:
		return ""
	case m.status == nil:
		return styled("· Checking this machine", "muted", m.colour)
	case m.status.Good:
		return styled("● Reight then", "accent", m.colour) + styled(" · "+plain(m.status.Text), "muted", m.colour)
	}
	line := styled("! "+plain(m.status.Text), "warn", m.colour)
	if m.status.Next != "" {
		next := styled("Next: "+plain(m.status.Next), "muted", m.colour)
		if line += styled(" · ", "muted", m.colour) + next; ansi.StringWidth(line) > m.width {
			line = styled("! ", "warn", m.colour) + next // where both do not fit, what to do is the one to keep
		}
	}
	return line
}

// wideView is the two-pane home: the grouped list on the left, and what the
// selected command does on the right. head holds the rows already drawn above.
func (m homeModel) wideView(head []string, items []Command) tea.View {
	head = []string{head[0], head[1]}
	head = append(head, styled("Ey up! What's tha after doing?", "ok", m.colour), "")
	if m.searching {
		head = append(head, m.input.View())
	} else if m.query != "" {
		head = append(head, "/ "+plain(m.query))
	}
	footer := []string{"", m.statusLine(),
		"↑/↓ j/k move   Enter open   / search   e edit   ? help   Esc back   q quit"}
	if m.width < 84 {
		footer[2] = "↑/↓ move  Enter open  / search  e edit  ? help  q quit"
	}
	if m.searching {
		footer[2] = "↑/↓ select   Enter open   Tab edit   ? help   Esc clear"
	}
	outer := max(m.height-len(head)-len(footer), 6)
	inner := outer - 2

	leftW := 36
	rightW := m.width - leftW - 1
	var body []string
	selected, group := 0, ""
	for i, c := range items {
		g := c.Group
		if g == "" {
			g = m.title
		}
		if g != group {
			body = append(body, styled(strings.ToUpper(g), "muted", m.colour))
			group = g
		}
		line := pad("  "+c.Title, leftW-4)
		if i == m.cursor {
			line = pad("› "+c.Title, leftW-4)
			selected = len(body)
			line = styled(line, "cursor", m.colour)
		} else {
			line = styled(line, "muted", m.colour)
		}
		body = append(body, line)
	}
	detail := styled("Nowt matches just yet.", "muted", m.colour)
	if len(items) > 0 {
		c := items[min(m.cursor, len(items)-1)]
		g := c.Group
		if g == "" {
			g = m.title
		}
		detail = styled(strings.ToUpper(g), "muted", m.colour) + "\n" + styled(c.Title, "ok", m.colour) + "\n\n" +
			styled("reet "+strings.Join(c.Args, " "), "muted", m.colour) + "\n\n" + plain(c.DetailFor())
		if outer < 12 { // The summary matters more than the group it is already listed under.
			detail = styled("reet "+strings.Join(c.Args, " "), "muted", m.colour) + "\n" + plain(c.DetailFor())
		}
		if len(c.Children) > 0 {
			detail += "\n\n" + styled("Enter opens "+fmt.Sprint(len(c.Children))+" actions.", "muted", m.colour)
		}
	}
	start := max(0, selected-inner+2)
	start = min(start, max(len(body)-inner, 0))
	body = body[start:min(start+inner, len(body))]

	rows := append(head, strings.Split(lipgloss.JoinHorizontal(lipgloss.Top,
		panel(strings.Join(body, "\n"), leftW, outer, true, m.colour), " ",
		panel(detail, rightW, outer, false, m.colour)), "\n")...)
	rows = append(rows, footer...)
	for i := range rows {
		rows[i] = fit(rows[i], m.width)
	}
	view := tea.NewView(strings.Join(rows[:min(len(rows), m.height)], "\n"))
	view.AltScreen = true
	return view
}
