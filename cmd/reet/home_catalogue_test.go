package main

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/cliui"
	"github.com/eyupio/reet.sh/internal/scan"
	"github.com/eyupio/reet.sh/internal/setup"
)

// leftOut is every public command home does not list, and why.
var leftOut = map[string]string{
	"agent vm only off":     "change on to off in the editor",
	"agent vm fence off":    "change on to off in the editor",
	"agent vm allow remove": "change add to remove in the editor",
	"terminal browse":       "the same switch as agent terminal browse",
	"terminal clipboard":    "the same switch as agent terminal clipboard",
	"terminal uploads":      "the same switch as agent terminal uploads",
	"terminal models":       "the same switch as agent terminal models",
	"terminal yolo":         "the same switch as agent terminal yolo",
}

var commandWords = regexp.MustCompile(`^[a-z][a-z-]*( [a-z][a-z-]*)*`)

// offered reads the commands out of a usage line: "a | b [--flag] | c d NAME" is a, b and c d.
func offered(usage, prefix string) []string {
	_, usage, _ = strings.Cut(usage, "reet "+prefix+" ")
	usage, _, _ = strings.Cut(usage, "\n")
	usage, _, _ = strings.Cut(usage, ";")
	usage = regexp.MustCompile(`\[[^]]*\]`).ReplaceAllString(usage, "")
	var found []string
	for _, part := range strings.Split(usage, "|") {
		if words := commandWords.FindString(strings.Trim(part, " ()")); words != "" {
			found = append(found, prefix+" "+words)
		}
	}
	return found
}

// A command added to the CLI is added to home, or to leftOut with its reason.
func TestHomeListsEveryPublicCommand(t *testing.T) {
	help := func(run func(io.Writer) error) string {
		t.Helper()
		var out bytes.Buffer
		if err := run(&out); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	agent := func(args ...string) string {
		return help(func(w io.Writer) error { return scan.RunAgent(append(args, "--help"), w, "test") })
	}
	var public []string
	add := func(usage, prefix string, atLeast int) {
		t.Helper()
		found := offered(usage, prefix)
		if len(found) < atLeast {
			t.Fatalf("read only %q from the usage of reet %s", found, prefix)
		}
		public = append(public, found...)
	}
	add(agent(), "agent", 15)
	add(agent("vm"), "agent vm", 15)
	add(agent("session"), "agent session", 3)
	add(agent("terminal"), "agent terminal", 11)
	add(agent("service"), "agent service", 3)
	add(agent("disk-housekeeping"), "agent disk-housekeeping", 4)
	add(help(func(w io.Writer) error { return runBackup([]string{"help"}, w) }), "backup", 9)
	terminal := help(func(w io.Writer) error { return runTerminal([]string{"--help"}, w) })
	add(terminal, "terminal", 4)
	for _, m := range regexp.MustCompile(`Usage: reet (terminal [a-z]+) on`).FindAllStringSubmatch(terminal, -1) {
		public = append(public, m[1])
	}
	settings := help(func(w io.Writer) error { return setup.Run([]string{"--help"}, w) })
	for _, m := range regexp.MustCompile(`(?m)reet (setup [a-z]+) `).FindAllStringSubmatch(settings, -1) {
		public = append(public, m[1])
	}
	for _, group := range []string{"profile", "remote"} {
		usage := help(func(w io.Writer) error { return setup.Run([]string{group, "--help"}, w) })
		for _, m := range regexp.MustCompile(`reet (setup `+group+` [a-z]+) `).FindAllStringSubmatch(usage, -1) {
			public = append(public, m[1])
		}
	}
	unknown := exec.Command(os.Args[0], "-test.run=^TestCLIProbe$", "--", "no-such-command")
	unknown.Env = append(cleanHomeEnvironment(os.Environ()), "REET_CLI_PROBE=1")
	top, _ := unknown.CombinedOutput()
	for _, m := range regexp.MustCompile(`reet ([a-z-]+)`).FindAllStringSubmatch(string(top), -1) {
		public = append(public, m[1])
	}
	if len(public) < 90 {
		t.Fatalf("read only %d commands", len(public))
	}

	var listed []string
	var visit func([]cliui.Command)
	visit = func(commands []cliui.Command) {
		for _, c := range commands {
			listed = append(listed, strings.Join(c.Args, " ")+" ")
			visit(c.Children)
		}
	}
	visit(cliui.Commands())
	for _, command := range public {
		found := leftOut[command] != ""
		for _, args := range listed {
			found = found || strings.HasPrefix(args, command+" ")
		}
		if !found {
			t.Errorf("home does not list reet %s; add it to internal/cliui/commands.go, or to leftOut with the reason", command)
		}
	}
}
