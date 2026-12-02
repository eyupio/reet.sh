package terminalhost

import (
	"context"
	"reflect"
	"testing"
)

func TestRunCommandSendsALiteralCommandAndOneEnter(t *testing.T) {
	m, _ := managerFixture(t)
	calls := recordingTmux(t, m)
	s := createManaged(t, m, 1)
	if err := m.RunCommand(context.Background(), s.ID, "printf 'a  b' -- -l"); err != nil {
		t.Fatal(err)
	}
	var sent [][]string
	for _, call := range calls() {
		if len(call) > 2 && call[2] == "send-keys" {
			sent = append(sent, call[3:])
		}
	}
	want := [][]string{{"-t", s.PaneID, "-l", "--", "printf 'a  b' -- -l"}, {"-t", s.PaneID, "Enter"}}
	if !reflect.DeepEqual(sent, want) {
		t.Fatalf("send-keys:\n got %q\nwant %q", sent, want)
	}
}
