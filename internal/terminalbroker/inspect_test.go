package terminalbroker

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func TestInspectSessionOwnershipCapabilitiesAndPaths(t *testing.T) {
	caps := modelsCapabilities()
	caps.Inspect = true
	f := modelsFixture(t, caps)
	s, _, err := f.st.ReserveTerminalCreateFor(f.uid, f.agent, ID(), f.peer.Generation, terminalproto.Create{Title: "test", Cols: 80, Rows: 24, Tool: "opencode", Dir: "/home/dev/project"})
	if err != nil {
		t.Fatal(err)
	}
	f.answering(func(body terminalproto.Body) terminalproto.Body {
		req := body.(terminalproto.Inspect)
		if req.Dir != "/home/dev/project" || req.View != "file" || req.Path != "src/main.go" {
			t.Errorf("unbound request %+v", req)
		}
		return terminalproto.InspectResult{Text: "content"}
	})
	r, err := f.b.InspectSession(t.Context(), f.uid, s.ID, "file", "src/main.go")
	if err != nil || r.Text != "content" {
		t.Fatal(r, err)
	}
	if _, err = f.b.InspectSession(t.Context(), f.uid+1, s.ID, "file", "src/main.go"); !errors.Is(err, ErrDenied) {
		t.Fatal("other account", err)
	}
	if _, err = f.b.InspectSession(t.Context(), f.uid, s.ID, "file", "../secret"); !errors.Is(err, terminalproto.ErrInvalid) {
		t.Fatal("traversal", err)
	}
	if len(f.sentRequests()) != 1 {
		t.Fatal("refused operation reached machine")
	}
	old := modelsFixture(t, modelsCapabilities())
	s, _, err = old.st.ReserveTerminalCreateFor(old.uid, old.agent, ID(), old.peer.Generation, terminalproto.Create{Title: "old", Cols: 80, Rows: 24, Tool: "opencode", Dir: "/home/dev/project"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = old.b.InspectSession(t.Context(), old.uid, s.ID, "status", ""); !errors.Is(err, ErrInspectUnsupported) {
		t.Fatal("old connector", err)
	}
	if len(old.sentRequests()) != 0 {
		t.Fatal("sent unsupported request")
	}
}

// A machine reads one inspect view at a time and answers busy while another
// read holds its slot. An inspect asks again rather than showing that busy
// answer to the panel.
func TestInspectAsksAgainWhileTheMachineIsBusy(t *testing.T) {
	caps := modelsCapabilities()
	caps.Inspect = true
	f := modelsFixture(t, caps)
	original := inspectBusyWait
	inspectBusyWait = time.Millisecond
	t.Cleanup(func() { inspectBusyWait = original })
	var asks atomic.Int32
	s, _, err := f.st.ReserveTerminalCreateFor(f.uid, f.agent, ID(), f.peer.Generation, terminalproto.Create{Title: "test", Cols: 80, Rows: 24, Tool: "opencode", Dir: "/home/dev/project"})
	if err != nil {
		t.Fatal(err)
	}
	f.answering(func(terminalproto.Body) terminalproto.Body {
		if asks.Add(1) < 3 {
			return terminalproto.InspectResult{Reason: "busy"}
		}
		return terminalproto.InspectResult{Repo: true, Branch: "main"}
	})
	got, err := f.b.InspectSession(t.Context(), f.uid, s.ID, "github", "")
	if err != nil || got.Reason != "" || got.Branch != "main" {
		t.Fatalf("inspect after busy: %+v %v", got, err)
	}
	if asks.Load() != 3 || len(f.sentRequests()) != 3 {
		t.Fatalf("asked %d times, sent %d, want 3", asks.Load(), len(f.sentRequests()))
	}
}
