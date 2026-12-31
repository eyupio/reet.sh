package terminalagent

import (
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// Refused, not stripped: a session started without its secrets would say nothing.
func TestProjectVarsNeedTheirFeature(t *testing.T) {
	agreed := terminalproto.ParseFeatures(terminalproto.ProjectVarsFeature + "," + terminalproto.VMMakeFeature + "," + terminalproto.VMAgainFeature)
	old := terminalproto.ParseFeatures(terminalproto.VMMakeFeature + "," + terminalproto.VMAgainFeature)
	for _, body := range []terminalproto.Body{
		&terminalproto.ProjectVars{},
		&terminalproto.Create{Vars: "project-000000001"},
		&terminalproto.VMMake{Name: "vm-a", Project: "project-000000001"},
		&terminalproto.VMMake{Name: "vm-a", Again: true, Project: "project-000000001"},
	} {
		if bodyFeatureError(body, old) == nil {
			t.Errorf("%T served without the feature", body)
		}
		if err := bodyFeatureError(body, agreed); err != nil {
			t.Errorf("%T: %v", body, err)
		}
	}
}
