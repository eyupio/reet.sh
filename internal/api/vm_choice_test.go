package api

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// The Go twin of the web's vmChoice words every refusal the same, by the fixture both read.
func TestVMChoiceForMatchesTheWeb(t *testing.T) {
	raw, err := os.ReadFile("testdata/vm_choice.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name string
		Host string
		// The web's keys are the capabilities' own JSON names, so they decode straight onto them.
		Capabilities terminalproto.Capabilities
		What         struct {
			Repo      string
			Folder    bool
			Pipelines bool
			Shell     bool
			Project   string
		}
		Offer, Only bool
		From, Why   string
		Sources     []string
		Off         map[string]string
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("no cases")
	}
	for _, c := range cases {
		got := vmChoiceFor(c.Host, &c.Capabilities, c.What.Repo, c.What.Folder, c.What.Pipelines, c.What.Shell, c.What.Project)
		want := vmChoiceAnswer{Offer: c.Offer, Only: c.Only, Why: c.Why, Sources: c.Sources, From: c.From, Off: c.Off}
		if want.Sources == nil {
			want.Sources = []string{}
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s:\n got %+v\nwant %+v", c.Name, got, want)
		}
	}
	// A machine reet knows nothing about is never offered one.
	if got := vmChoiceFor("studio", nil, "o/r", false, false, false, ""); got.Offer || got.Why == "" {
		t.Fatalf("no capabilities: %+v", got)
	}
}

// The web words a project named "" as it is given, and so does its Go twin.
func TestVMChoiceForAProjectNamedNothing(t *testing.T) {
	caps := &terminalproto.Capabilities{VMMake: true, VMEnd: true, VMHost: &terminalproto.VMHost{Copy: true}}
	if got := vmChoiceFor("studio", caps, "", true, false, false, "").Off["github"]; got != " has no GitHub remote." {
		t.Fatalf("%q", got)
	}
}
