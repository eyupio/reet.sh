package cliui

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func key(s string) tea.KeyPressMsg {
	switch s {
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	}
	return tea.KeyPressMsg{Code: []rune(s)[0], Text: s}
}
func homeKey(m homeModel, s string) (homeModel, tea.Cmd) {
	next, cmd := m.Update(key(s))
	return next.(homeModel), cmd
}

func TestHomeNavigationAndSubmenusUseExistingHandlers(t *testing.T) {
	m := newHome("dev")
	m.colour = false
	if m.Init() != nil {
		t.Fatal("idle home must not schedule animation")
	}
	m, _ = homeKey(m, "j")
	m, _ = homeKey(m, "down")
	m, _ = homeKey(m, "k")
	if m.cursor != 1 {
		t.Fatal(m.cursor)
	}
	m, cmd := homeKey(m, "enter")
	if cmd == nil || !slices.Equal(m.choice, []string{"healthcheck"}) {
		t.Fatalf("choice=%v", m.choice)
	}
	m = newHome("dev")
	m.cursor = 3
	m, cmd = homeKey(m, "enter")
	if cmd != nil || len(m.stack) != 1 || m.title != "Backups" {
		t.Fatal("backup must open its actions")
	}
	m, cmd = homeKey(m, "enter")
	if cmd == nil || !slices.Equal(m.choice, []string{"backup", "list"}) {
		t.Fatal(m.choice)
	}
	m.choice = nil
	m, _ = homeKey(m, "esc")
	if m.title != "Home" || m.cursor != 3 {
		t.Fatal("Escape did not restore the menu selection")
	}
}

func TestHomeNeverSuppliesApprovalAndHelpCannotTakeABackup(t *testing.T) {
	var visit func([]Command)
	visit = func(commands []Command) {
		for _, c := range commands {
			for _, arg := range c.Args {
				if arg == "--yes" || arg == "--apply" || arg == "--confirm" {
					t.Fatalf("%s supplies consent", c.Name)
				}
			}
			visit(c.Children)
		}
	}
	visit(Commands())
	m := newHome("dev")
	m.cursor = 2
	m, cmd := homeKey(m, "enter")
	if cmd == nil || !slices.Equal(m.choice, []string{"upgrade"}) {
		t.Fatal("upgrade flags changed")
	}
	m = newHome("dev")
	m.cursor = 3
	m, _ = homeKey(m, "enter")
	m.cursor = 1
	m, cmd = homeKey(m, "?")
	if cmd == nil || !slices.Equal(m.choice, []string{"backup", "--help"}) {
		t.Fatal("help could execute backup run")
	}
}

func TestHomeSearchMatchesRegistryAndTypingQDoesNotQuit(t *testing.T) {
	m := newHome("dev")
	m, _ = homeKey(m, "/")
	for _, r := range "doctor" {
		m, _ = homeKey(m, string(r))
	}
	if len(m.items()) != 1 || m.items()[0].Name != "doctor" {
		t.Fatal(m.items())
	}
	m, cmd := homeKey(m, "enter")
	if cmd == nil || !slices.Equal(m.choice, []string{"doctor"}) {
		t.Fatal(m.choice)
	}
	m = newHome("dev")
	m, _ = homeKey(m, "/")
	m, cmd = homeKey(m, "q")
	if cmd != nil || m.query != "q" {
		t.Fatal("typing q closed search")
	}
	m, cmd = homeKey(m, "enter")
	if cmd != nil || m.choice != nil || !strings.Contains(m.View().Content, "Nowt matches") {
		t.Fatal("empty search ran a command")
	}
	m, _ = homeKey(m, "esc")
	if m.query != "" || m.searching {
		t.Fatal("Escape did not clear search")
	}
}

func TestArgumentEditingPreservesQuotedFlagsWithoutShellExpansion(t *testing.T) {
	want := []string{"--state-dir", "/tmp/reet state", "--version", "dev", "$(not-a-command)", "", "it's literal"}
	got, err := SplitArgs(QuoteArgs(want))
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("%q %v", got, err)
	}
	for _, invalid := range []string{"'unfinished", "trailing\\", "line\nbreak"} {
		if _, err := SplitArgs(invalid); err == nil {
			t.Fatal(invalid)
		}
	}
	m := newHome("dev")
	m.cursor = 2
	m, _ = homeKey(m, "e")
	m.input.SetValue("--version dev --state-dir '/tmp/reet state'")
	m, cmd := homeKey(m, "enter")
	if cmd == nil || !slices.Equal(m.choice, []string{"upgrade", "--version", "dev", "--state-dir", "/tmp/reet state"}) {
		t.Fatal(m.choice)
	}
	m = newHome("dev")
	m, _ = homeKey(m, "e")
	m.input.SetValue("'unfinished")
	m, cmd = homeKey(m, "enter")
	if cmd != nil || m.problem == "" {
		t.Fatal("invalid quoting ran a command")
	}
	m, _ = homeKey(m, "esc")
	if m.editing || m.choice != nil {
		t.Fatal("cancelled edit ran a command")
	}
}

func TestHomeResizesWithoutHidingTheSelectionOrQuit(t *testing.T) {
	for _, size := range [][2]int{{12, 4}, {24, 8}, {40, 18}, {64, 24}, {80, 30}, {140, 45}} {
		m := newHome("dev")
		m.colour = false
		m.cursor = len(m.entries) - 1
		next, _ := m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		m = next.(homeModel)
		view := m.View().Content
		rows := strings.Split(view, "\n")
		if len(rows) > size[1] {
			t.Fatalf("%v too tall: %d", size, len(rows))
		}
		for _, row := range rows {
			if ansi.StringWidth(row) > size[0] {
				t.Fatalf("%v wide row %q", size, row)
			}
		}
		if strings.Count(view, Tagline) > 1 {
			t.Fatal("repeated tagline")
		}
		if size[0] >= 24 && size[1] >= 8 && !strings.Contains(view, "› Help") {
			t.Fatalf("%v missing selected command: %s", size, view)
		}
		if size[0] < 24 {
			m, cmd := homeKey(m, "enter")
			if cmd != nil || m.choice != nil {
				t.Fatal("hidden selection ran")
			}
		}
	}
}

func TestCommandReferenceAndHelpComeFromTheCatalog(t *testing.T) {
	var help, reference bytes.Buffer
	Help(&help)
	Reference(&reference)
	for _, c := range Commands() {
		if !strings.Contains(help.String(), c.Name) || !strings.Contains(reference.String(), "## reet "+c.Name) {
			t.Fatal(c.Name)
		}
	}
	data, err := os.ReadFile("../../docs/cli-reference.md")
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != reference.String() {
		t.Fatal("run go run ./cmd/command-reference > docs/cli-reference.md")
	}
}

func TestArgumentEditorKeepsItsControlsVisibleAfterNarrowResize(t *testing.T) {
	m := newHome("dev")
	m.cursor = 2
	m, _ = homeKey(m, "e")
	m.input.SetValue("--state-dir '/tmp/a much longer path' --version dev")
	next, _ := m.Update(tea.WindowSizeMsg{Width: 28, Height: 8})
	m = next.(homeModel)
	view := m.View().Content
	if !strings.Contains(view, "Enter run   Esc cancel") {
		t.Fatal(view)
	}
	if m.input.Width()+len(m.input.Prompt) > 28 {
		t.Fatal("editor cursor could extend outside the terminal")
	}
}

func TestOutputWaitsForAnExplicitReturnOrQuit(t *testing.T) {
	m := pauseModel{code: 7, width: 40}
	if !strings.Contains(m.View().Content, "exit 7") {
		t.Fatal("failure outcome lost")
	}
	next, cmd := m.Update(key("j"))
	if cmd != nil || next.(pauseModel).quit {
		t.Fatal("output disappeared on an unrelated key")
	}
	next, cmd = m.Update(key("esc"))
	if cmd == nil || next.(pauseModel).quit {
		t.Fatal("Escape must return home")
	}
	next, cmd = m.Update(key("q"))
	if cmd == nil || !next.(pauseModel).quit {
		t.Fatal("q must exit")
	}
}

func TestWideHomeShowsDetailBesideTheSelection(t *testing.T) {
	m := newHome("dev")
	m.colour = false
	m.cursor = 4 // Branches
	m.status = &Status{Good: true, Text: "agent running"}
	next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 26})
	view := next.(homeModel).View().Content
	for _, want := range []string{"› Branches", "reet branches", "tidy them", "Ey up", "Reight then"} {
		if !strings.Contains(view, want) {
			t.Fatalf("missing %q in\n%s", want, view)
		}
	}
	next, _ = next.(homeModel).Update(tea.WindowSizeMsg{Width: 60, Height: 26})
	if strings.Contains(next.(homeModel).View().Content, "Ey up") {
		t.Fatal("narrow terminals keep the single list")
	}
}

func TestWideHomeKeepsItsFooterAtEveryHeightAndSelection(t *testing.T) {
	for _, size := range [][2]int{{72, 16}, {100, 16}, {140, 20}} {
		for cursor := range HomeCommands() {
			m := newHome("dev")
			m.colour = false
			m.cursor = cursor
			next, _ := m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			view := next.(homeModel).View().Content
			rows := strings.Split(view, "\n")
			if len(rows) > size[1] || !strings.Contains(view, "q quit") {
				t.Fatalf("%v cursor %d lost its footer (%d rows):\n%s", size, cursor, len(rows), view)
			}
			for _, row := range rows {
				if ansi.StringWidth(row) > size[0] {
					t.Fatalf("%v wide row %q", size, row)
				}
			}
		}
	}
}

// reet sync and reet agent library-import are gone: home, help and the
// reference no longer offer them.
func TestRemovedSkillCommandsAreNotOffered(t *testing.T) {
	var help, reference bytes.Buffer
	Help(&help)
	Reference(&reference)
	var visit func([]Command)
	visit = func(cs []Command) {
		for _, c := range cs {
			if c.Name == "sync" || c.Name == "agent library-import" {
				t.Fatalf("%s is still in the catalog", c.Name)
			}
			visit(c.Children)
		}
	}
	visit(Commands())
	for _, gone := range []string{"reet sync", "library-import", "  sync "} {
		if strings.Contains(help.String(), gone) {
			t.Fatalf("help still offers %q", gone)
		}
	}
	for _, gone := range []string{"## reet sync", "`reet agent library-import` —"} {
		if strings.Contains(reference.String(), gone) {
			t.Fatalf("the reference still offers %q", gone)
		}
	}
	// The reference says what replaced them.
	if !strings.Contains(reference.String(), "`reet sync` and `reet agent library-import` are removed.") || !strings.Contains(reference.String(), "New on a machine") {
		t.Fatal("the reference does not say what replaced the removed commands")
	}
}

func TestNewCatalogueEntriesOnlyRead(t *testing.T) {
	var ref bytes.Buffer
	Reference(&ref)
	for _, line := range []string{"`reet agent allow-apply status`", "`reet agent restore --list`", "`reet agent lock status`", "`reet agent follow-moves status`",
		"`reet agent terminal status`", "`reet agent service status`", "`reet agent run`", "`reet setup remote list`", "`reet setup verify`", "`reet setup support`"} {
		if !strings.Contains(ref.String(), "- "+line) {
			t.Fatal(line)
		}
	}
	// Whatever changes something is shown before it runs.
	changes := []string{"on", "off", "lock", "unlock", "enable", "disable", "install", "uninstall", "end", "put", "delete",
		"remove", "destroy", "fence", "stop", "restart", "apply", "report", "keygen", "push"}
	var visit func([]Command)
	visit = func(commands []Command) {
		for _, c := range commands {
			if len(c.Args) > 1 && slices.Contains(changes, c.Args[len(c.Args)-1]) && len(c.Children) == 0 && !c.Edit {
				t.Errorf("%s would run bare from home", c.Name)
			}
			visit(c.Children)
		}
	}
	visit(Commands())
}

func TestHomeSearchReachesTheVMCommandsAndEnterAsksForTheirArguments(t *testing.T) {
	m := newHome("dev")
	m.colour = false
	m, _ = homeKey(m, "/")
	for _, r := range "vm prepare" {
		m, _ = homeKey(m, string(r))
	}
	if items := m.items(); len(items) != 1 || items[0].Name != "agent vm prepare" {
		t.Fatal(items)
	}
	m, cmd := homeKey(m, "enter")
	if !m.editing || m.choice != nil {
		t.Fatal("Enter ran a command that changes the machine without showing its arguments")
	}
	if view := m.View().Content; !strings.Contains(view, "agent vm prepare") || !strings.Contains(view, "--setup FILE") {
		t.Fatal(view)
	}
	// Escape goes back to the search, not to a search for the arguments.
	m, _ = homeKey(m, "esc")
	if m.editing || !m.searching || m.query != "vm prepare" || m.input.Value() != "vm prepare" {
		t.Fatal(m.query, m.input.Value())
	}
	m, _ = homeKey(m, "enter")
	for _, r := range "--agent claude" {
		m, _ = homeKey(m, string(r))
	}
	m, cmd = homeKey(m, "enter")
	if cmd == nil || !slices.Equal(m.choice, []string{"agent", "vm", "prepare", "--agent", "claude"}) {
		t.Fatal(m.choice)
	}
}

func TestVirtualMachinesIsAMenuWithItsOwnHelp(t *testing.T) {
	m := newHome("dev")
	m.cursor = slices.IndexFunc(m.entries, func(c Command) bool { return c.Name == "agent vm" })
	m, cmd := homeKey(m, "enter")
	if cmd != nil || m.title != "Virtual machines" || m.entries[0].Name != "agent vm setup" {
		t.Fatal("Virtual machines did not open its commands")
	}
	for i, c := range m.entries {
		at := m
		at.cursor = i
		if at, _ = homeKey(at, "?"); !slices.Equal(at.choice, []string{"agent", "vm", "--help"}) {
			t.Fatal(c.Name, at.choice)
		}
	}
	m, cmd = homeKey(m, "enter")
	if cmd == nil || !slices.Equal(m.choice, []string{"agent", "vm", "setup"}) {
		t.Fatal(m.choice)
	}
}

func TestHomeHasOneHeadingForEachGroup(t *testing.T) {
	seen, last := map[string]bool{}, ""
	for _, c := range HomeCommands() {
		if c.Group != last && (c.Group == "" || seen[c.Group]) {
			t.Fatalf("%s starts a second or empty heading %q", c.Name, c.Group)
		}
		seen[c.Group], last = true, c.Group
	}
}

func TestSearchResultsCanBeEditedAndReadAbout(t *testing.T) {
	m := newHome("dev")
	m, _ = homeKey(m, "/")
	for _, r := range "upgrade" {
		m, _ = homeKey(m, string(r))
	}
	if at, _ := homeKey(m, "?"); !slices.Equal(at.choice, []string{"upgrade", "--help"}) {
		t.Fatal(at.choice)
	}
	next, _ := m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	if m = next.(homeModel); !m.editing {
		t.Fatal("Tab did not open the arguments")
	}
}

func TestHomeKeepsItsPlaceAndTypedArgumentsButNeverConsent(t *testing.T) {
	m := newHome("dev")
	m.cursor = slices.IndexFunc(m.entries, func(c Command) bool { return c.Name == "agent vm" })
	m, _ = homeKey(m, "enter")
	m.cursor = slices.IndexFunc(m.entries, func(c Command) bool { return c.Name == "agent vm destroy" })
	run := func(typed string) {
		t.Helper()
		m, _ = homeKey(m, "enter")
		m.input.SetValue(typed)
		if m, _ = homeKey(m, "enter"); m.choice == nil {
			t.Fatal("did not run")
		}
		m = m.reopened()
		if m.editing || m.choice != nil || m.title != "Virtual machines" || m.entries[m.cursor].Name != "agent vm destroy" {
			t.Fatal("home lost its place")
		}
	}
	run("vm destroy box")
	if m, _ = homeKey(m, "enter"); m.input.Value() != "vm destroy box" {
		t.Fatal("typed arguments were lost", m.input.Value())
	}
	m, _ = homeKey(m, "esc")
	run("vm destroy box --confirm=true")
	if m, _ = homeKey(m, "enter"); m.input.Value() != "vm destroy " {
		t.Fatal("home supplied consent", m.input.Value())
	}
}

func TestHomeSaysOnlyWhatItHasChecked(t *testing.T) {
	m := newHome("dev")
	m.colour = false
	m.width, m.height = 100, 30
	if strings.Contains(m.View().Content, "Reight then") {
		t.Fatal("all is well, with nothing checked")
	}
	m.check = func() Status { return Status{Text: "box's agent is stopped", Next: "Start the agent"} }
	if !strings.Contains(m.View().Content, "Checking this machine") {
		t.Fatal(m.View().Content)
	}
	next, _ := m.Update(m.Init()())
	m = next.(homeModel)
	m.width = 40
	if !strings.Contains(m.View().Content, "! Next: Start the agent") {
		t.Fatal(m.View().Content)
	}
	for _, width := range []int{100, 60} {
		m = next.(homeModel)
		m.width = width
		if view := m.View().Content; !strings.Contains(view, "! box's agent is stopped · Next: Start the agent") || strings.Contains(view, "Reight then") {
			t.Fatal(view)
		}
	}
}
