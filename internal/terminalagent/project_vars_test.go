package terminalagent

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// Refused, not stripped: a session started without its secrets would say nothing.
func TestProjectVarsNeedTheirFeature(t *testing.T) {
	const vms = terminalproto.VMMakeFeature + "," + terminalproto.VMAgainFeature
	agreed := terminalproto.ParseFeatures(vms + "," + terminalproto.ProjectVarsFeature + "," + terminalproto.ProjectVarsStartFeature)
	for _, c := range []struct {
		body terminalproto.Body
		old  string
	}{
		{&terminalproto.ProjectVars{}, vms},
		{&terminalproto.Create{Vars: "project-000000001", VarNames: "TOKEN"}, vms + "," + terminalproto.ProjectVarsFeature},
		{&terminalproto.VMMake{Name: "vm-a", Project: "project-000000001", VarNames: "TOKEN"}, vms + "," + terminalproto.ProjectVarsFeature},
		{&terminalproto.VMMake{Name: "vm-a", Again: true, Project: "project-000000001", VarNames: "TOKEN"}, vms + "," + terminalproto.ProjectVarsFeature},
	} {
		body := c.body
		if bodyFeatureError(body, terminalproto.ParseFeatures(c.old)) == nil {
			t.Errorf("%T served without the feature", body)
		}
		if err := bodyFeatureError(body, agreed); err != nil {
			t.Errorf("%T: %v", body, err)
		}
	}
}

// Chats do not read these ids yet, so one that names a project is refused rather than run without its secrets.
func TestAChatNamingAProjectIsRefusedUntilItsVariablesAreServed(t *testing.T) {
	const project = "project-000000001"
	r := newChatDispatchRig(t)
	headers := http.Header{terminalproto.FeatureHeader: {swapFeatures() + "," + terminalproto.ProjectVarsFeature + "," + terminalproto.ProjectVarsStartFeature}}
	handle, cleanup := FactoryWithChats(r.sup.opts, &ChatSupervisor{s: r.sup})(r.ctx, http.DefaultClient, headers, 1, r.out.send)
	t.Cleanup(cleanup)
	r.handle = handle
	shell := terminalproto.Create{Title: "Shell", Cols: 100, Rows: 30}
	launch := terminalproto.Create{Title: "Agent", Cols: 100, Rows: 30, Tool: "opencode"}
	chat := terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode", Structured: true, Trust: true, Dir: r.home}
	// Terminal access off, so that a terminal answers denied, with Vars as without, without starting tmux.
	r.off.Store(true)
	for i, c := range []terminalproto.Create{shell, launch} {
		id := []string{"request-shell-00001", "request-launch-0001"}[i]
		if got := r.ask(t, id, "session-shell-000001", &c).Body; got == (terminalproto.Result{Code: terminalproto.LaunchOptionUnsupported}) {
			t.Errorf("%s without variables answered %+v", c.Title, got)
		}
		c.Vars, c.VarNames = project, "TOKEN"
		if got := r.ask(t, id+"v", "session-shell-000001", &c).Body; got == (terminalproto.Result{Code: terminalproto.LaunchOptionUnsupported}) {
			t.Errorf("%s with variables answered %+v", c.Title, got)
		}
	}
	r.off.Store(false)
	withVars := chat
	withVars.Vars, withVars.VarNames = project, "TOKEN"
	if got := r.ask(t, "request-chat-000001", lockedChat, &withVars).Body; got != (terminalproto.Result{Code: terminalproto.LaunchOptionUnsupported}) {
		t.Errorf("a chat with variables answered %+v", got)
	}
	if n := r.starts.Load(); n != 0 {
		t.Fatalf("%d chats started", n)
	}
	r.ask(t, "request-chat-000002", lockedChat, &chat)
	r.out.waitFor(t, func(m terminalproto.Message) bool {
		changed, ok := m.Body.(terminalproto.SessionChanged)
		return ok && changed.State == terminalproto.Running
	})
	if n := r.starts.Load(); n != 1 {
		t.Fatalf("%d chats started", n)
	}
}

func TestAVMNamingAProjectIsRefusedUntilItsVariablesAreServed(t *testing.T) {
	h := holdVM(t, terminalproto.VMMakeResult{})
	h.open()
	handle, got, _ := browseConnector(t, vmAgainFeatures+","+terminalproto.ProjectVarsFeature+","+terminalproto.ProjectVarsStartFeature, h.uses)
	ask := func(id string, body *terminalproto.VMMake) terminalproto.VMMakeResult {
		t.Helper()
		if err := handle(context.Background(), message(id, body)); err != nil {
			t.Fatal(err)
		}
		return next(t, got, id).Body.(terminalproto.VMMakeResult)
	}
	for id, again := range map[string]bool{"vm-request-0000001": false, "vm-request-0000002": true} {
		result := ask(id, &terminalproto.VMMake{Name: "vm-a", Again: again, Project: "project-000000001", VarNames: "TOKEN"})
		if result.Reason != terminalproto.VMMakeFailed || !strings.Contains(result.Detail, "Update reet") {
			t.Errorf("again %v: %+v", again, result)
		}
	}
	if h.calls() != 0 {
		t.Fatal("made", h.calls())
	}
	if result := ask("vm-request-0000003", &terminalproto.VMMake{Name: "vm-a"}); result != (terminalproto.VMMakeResult{}) || h.calls() != 1 {
		t.Fatal(result, h.calls())
	}
}

// An agreed ProjectVars is answered; falling through dispatch would drop the connection.
func TestProjectVarsAreAnsweredThroughDispatch(t *testing.T) {
	var asked []string
	off := false
	handle, got, _ := browseConnector(t, terminalproto.ProjectVarsFeature, func(o *terminalhost.ManagerOptions) {
		o.Consent = func() error {
			if off {
				return errors.New("off")
			}
			return nil
		}
		o.SetProjectVars = func(v terminalproto.ProjectVars) terminalproto.ProjectVarsResult {
			asked = append(asked, v.Name)
			return terminalproto.ProjectVarsResult{}
		}
	})
	ask := func(id, name string) terminalproto.Body {
		t.Helper()
		body := &terminalproto.ProjectVars{Project: "project-000000001", Name: name, Remove: true}
		if err := handle(context.Background(), message(id, body)); err != nil {
			t.Fatal(err)
		}
		return next(t, got, id).Body
	}
	for _, id := range []string{"vars-request-000001", "vars-request-000002"} {
		if r := ask(id, "TOKEN"); r != (terminalproto.ProjectVarsResult{}) {
			t.Fatalf("%+v", r)
		}
	}
	off = true
	if r := ask("vars-request-000003", "OTHER"); r != (terminalproto.ProjectVarsResult{Reason: terminalproto.VMMakeDenied}) {
		t.Fatalf("%+v", r)
	}
	if strings.Join(asked, ",") != "TOKEN,TOKEN" {
		t.Fatal(asked)
	}
}

// The person is told which project it was and what to do, in the machine's own words.
func TestATerminalWithoutItsVariablesSaysWhy(t *testing.T) {
	refused := terminalhost.ProjectVarsError{Project: "project-000000001", Err: errors.New("This machine has no value for TOKEN. Add it again.")}
	got := resultFor(refused, terminalproto.ACPFeature)
	if got.Code != terminalproto.ACPUnavailable || got.Detail != refused.Error() || !strings.Contains(got.Detail, "project-000000001") || !strings.Contains(got.Detail, "Add it again") {
		t.Errorf("%+v", got)
	}
	if got := resultFor(refused, ""); got != (terminalproto.Result{Code: terminalproto.LaunchFailed}) {
		t.Errorf("a controller that does not know the code got %+v", got)
	}
}
