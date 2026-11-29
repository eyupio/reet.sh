//go:build linux || darwin

package terminalagent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// A pane log request is served only on a connection that negotiated
// pane-log-v1: an older controller never sends it, and one that did not agree
// to it is refused.
func TestPaneLogNeedsFeature(t *testing.T) {
	ask := &terminalproto.PaneLog{Action: terminalproto.PaneLogOn}
	if bodyFeatureError(ask, terminalproto.ParseFeatures(terminalproto.DeskShellFeature)) == nil {
		t.Fatal("a pane log accepted without pane-log-v1")
	}
	if err := bodyFeatureError(ask, terminalproto.ParseFeatures(terminalproto.PaneLogFeature)); err != nil {
		t.Fatal(err)
	}
}

// The connector answers a pane log request with the log's state, as a message
// the controller's decoder accepts, and a session it does not run as not found.
func TestPaneLogIsAnsweredWithItsState(t *testing.T) {
	base, err := os.MkdirTemp("/tmp", "reet-log-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(base) })
	if base, err = filepath.EvalSymlinks(base); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", base)
	handle, got := agentWithTmux(t, base, terminalproto.PaneLogFeature, nil)
	session := "session-log-0123456789"
	if changed, ok := deskCall(t, handle, got, "request-create-log-0001", session, &terminalproto.Create{Title: "Shell", Cols: 80, Rows: 24}).(terminalproto.SessionChanged); !ok || changed.State != terminalproto.Running {
		t.Fatalf("create answered %#v", changed)
	}
	body := deskCall(t, handle, got, "request-log-on-00000001", session, &terminalproto.PaneLog{Action: terminalproto.PaneLogOn})
	state, ok := body.(terminalproto.PaneLogState)
	if !ok || !state.On || !strings.HasPrefix(state.Path, filepath.Join(base, ".reet", "desks", "logs")+"/"+session+"-") {
		t.Fatalf("log on answered %#v", body)
	}
	if _, err := terminalproto.Encode(terminalproto.Message{Version: terminalproto.Version, Generation: 1, RequestID: "request-log-on-00000001", SessionID: session, Body: state}); err != nil {
		t.Fatal("the answer is not a valid message:", err)
	}
	body = deskCall(t, handle, got, "request-log-off-0000001", session, &terminalproto.PaneLog{Action: terminalproto.PaneLogOff})
	if state, ok := body.(terminalproto.PaneLogState); !ok || state.On {
		t.Fatalf("log off answered %#v", body)
	}
	body = deskCall(t, handle, got, "request-log-none-000001", "session-none-012345678", &terminalproto.PaneLog{Action: terminalproto.PaneLogOn})
	if result, ok := body.(terminalproto.Result); !ok || result.Code != terminalproto.NotFound {
		t.Fatalf("a session the machine does not run answered %#v", body)
	}
}
