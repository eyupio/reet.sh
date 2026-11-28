package acpagent

import (
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// Every thinking level a built-in chat agent advertises, and so every effort
// the crew options hand an outside agent, reads as the effort of a work
// order's crew member. "default" is the effort left out, never an effort word.
func TestEveryAdvertisedEffortIsACrewEffortWord(t *testing.T) {
	seen := 0
	for _, tool := range terminalproto.LaunchTools() {
		spec, ok := Lookup(tool)
		if !ok {
			continue
		}
		for _, option := range spec.Options {
			if option.Category != terminalproto.AgentOptionThoughtLevel {
				continue
			}
			for _, level := range option.Values {
				if level == "default" {
					continue
				}
				seen++
				if !terminalproto.CrewEffortWord(level) {
					t.Errorf("%s offers the effort %q, which a crew member would read as part of its model; add it to CrewEffortWord", tool, level)
				}
			}
		}
	}
	if seen == 0 {
		t.Fatal("no built-in agent advertised a thinking level")
	}
	if terminalproto.CrewEffortWord("default") || terminalproto.CrewEffortWord("") {
		t.Fatal("default, or nothing, read as an effort word")
	}
}
