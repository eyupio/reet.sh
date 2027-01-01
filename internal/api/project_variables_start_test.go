package api

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/projectrun"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func varsStartFixture(t *testing.T) *varsMachine {
	t.Helper()
	f := varsFixture(t)
	caps := varsCaps()
	caps.Launch, caps.ShellDir, caps.DeskShell, caps.Tools = true, true, true, []string{"claude"}
	f.connect(t, f.agent, caps)
	return f
}

// start asks for a terminal in the project's folder, of an agent or with tool "" a plain one.
func (f *varsMachine) start(t *testing.T, title, tool string) (int, map[string]any, string) {
	t.Helper()
	body, err := json.Marshal(map[string]any{"agentId": f.agent, "requestId": terminalbroker.ID(), "cols": 80, "rows": 24, "title": title, "tool": tool, "dir": f.project.Dir})
	if err != nil {
		t.Fatal(err)
	}
	return f.do(t, "POST", "/api/v2/terminal/sessions", string(body))
}

func (f *varsMachine) created() (out []terminalproto.Create) {
	for _, body := range f.sentRequests() {
		if c, ok := body.(terminalproto.Create); ok {
			out = append(out, c)
		}
	}
	return out
}

func TestAStartSendsItsProjectsVariablesByIdOnly(t *testing.T) {
	f := varsStartFixture(t)
	logged := captureLog(t)
	f.put(t, "OWTON_TOKEN")
	for i, tool := range []string{"claude", ""} {
		if code, _, raw := f.start(t, "One", tool); code != 200 {
			t.Fatal(code, raw)
		}
		if sent := f.created(); len(sent) != i+1 || sent[i].Vars != f.project.ID || sent[i].VarNames != "OWTON_TOKEN" || strings.Contains(fmt.Sprintf("%+v", sent[i]), varMarker) {
			t.Fatalf("sent %+v", sent)
		}
	}
	f.valueNowhere(t, logged.String())
}

// What was removed while the machine was away is deleted before a start there, or the start does not go ahead.
func TestAStartWaitsForItsProjectsRemovals(t *testing.T) {
	f := varsStartFixture(t)
	f.put(t, "OWTON_TOKEN")
	if err := f.st.RemovingProjectVariablesFor(f.uid, f.project.ID, f.agent, ""); err != nil {
		t.Fatal(err)
	}
	f.answering(func(body terminalproto.Body) terminalproto.Body {
		if _, ok := body.(terminalproto.ProjectVars); ok {
			return terminalproto.ProjectVarsResult{Reason: terminalproto.VMMakeFailed, Detail: "reet could not use this machine's project variables folder."}
		}
		return f.keep(body)
	})
	code, out, raw := f.start(t, "One", "claude")
	if code != 409 || out["code"] != "project_variables" || !strings.Contains(raw, f.project.Name) || !strings.Contains(raw, "studio") || !strings.Contains(raw, "project variables folder") || len(f.created()) != 0 {
		t.Fatal(code, raw, f.created())
	}
	if sessions, err := f.st.TerminalSessionsFor(f.uid); err != nil || len(sessions) != 0 {
		t.Errorf("a refused start left %+v, %v", sessions, err)
	}
	f.answering(f.keep)
	if code, _, raw = f.start(t, "One", "claude"); code != 200 || f.onMachine(f.project.ID) != 0 || len(f.rows(t)) != 0 {
		t.Error(code, raw, f.onMachine(f.project.ID), f.rows(t))
	}
	sent := f.sentRequests()
	if _, last := sent[len(sent)-1].(terminalproto.Create); !last || f.created()[0].Vars != "" {
		t.Errorf("sent %v", sent)
	}
}

func TestAStartThatCannotHaveItsVariablesSaysSo(t *testing.T) {
	f := varsStartFixture(t)
	f.put(t, "OWTON_TOKEN")
	f.create = func(c terminalproto.Create) terminalproto.Body {
		return terminalproto.Result{Code: terminalproto.ACPUnavailable, Detail: "reet could not give this session the variables of project " + c.Vars + ". Add it again."}
	}
	code, out, raw := f.start(t, "One", "claude")
	if want := "reet could not give this session the variables of project " + f.project.Name + ". Add it again."; code != 409 || out["code"] != "project_variables" || out["error"] != want {
		t.Error("the machine's refusal", code, raw)
	}
	old := varsCaps()
	old.Launch, old.ShellDir, old.Tools, old.ProjectVarsStart = true, true, []string{"claude"}, false
	f.connect(t, f.agent, old)
	asked := len(f.created())
	code, out, raw = f.start(t, "One", "")
	if want := "studio's reet is too old to give this session " + f.project.Name + "'s variables. Update it."; code != 409 || out["code"] != "project_variables" || out["error"] != want || len(f.created()) != asked {
		t.Error("an older reet", code, raw)
	}
}

func TestTheVariablesPageNamesTheSessionsThatHoldAnOldValue(t *testing.T) {
	f := varsStartFixture(t)
	f.put(t, "OWTON_TOKEN")
	code, session, raw := f.start(t, "First", "claude")
	if code != 200 {
		t.Fatal(raw)
	}
	held := func(what, want string) {
		t.Helper()
		_, out, raw := f.do(t, "GET", f.path(""), "")
		if got := fmt.Sprint(out["heldBy"]); got != want {
			t.Errorf("%s: held by %s, want %s in %s", what, got, want, raw)
		}
	}
	held("unchanged", "[]")
	first := fmt.Sprintf("[map[id:%s kind:session name:First]]", session["id"])
	if err := f.st.SaveProjectVariableFor(f.uid, store.ProjectVariable{ProjectID: f.project.ID, Host: f.agent, Name: "OWTON_TOKEN", Real: true, SetAt: f.rows(t)[0].SetAt + 1}); err != nil {
		t.Fatal(err)
	}
	held("replaced", first)
	if code, _, raw := f.start(t, "Second", ""); code != 200 {
		t.Fatal(raw)
	}
	held("one started since", first)
	if code, out, raw := f.do(t, "DELETE", f.path("OWTON_TOKEN"), ""); code != 200 || len(out["heldBy"].([]any)) != 2 {
		t.Error("removed", code, raw)
	}
}

// No page is left to list what still runs with the values of a project that is removed, so the answer names it.
func TestRemovingAProjectNamesWhatStillHoldsItsVariables(t *testing.T) {
	remove := func(f *varsMachine) (map[string]any, string) {
		t.Helper()
		code, out, raw := f.do(t, "DELETE", "/api/v2/folder-projects/"+f.project.ID, "")
		if code != 200 {
			t.Fatal(code, raw)
		}
		return out, raw
	}
	f := varsStartFixture(t)
	f.put(t, "OWTON_TOKEN")
	for _, title := range []string{"First", "Second"} {
		if code, _, raw := f.start(t, title, "claude"); code != 200 {
			t.Fatal(raw)
		}
	}
	out, raw := remove(f)
	if said := fmt.Sprint(out["message"]); len(out["heldBy"].([]any)) != 2 || out["warn"] != true || !strings.Contains(said, "Sessions that still run with its variables, until you end them: First, Second.") || strings.Contains(said, "may still hold") || strings.Contains(raw, varMarker) {
		t.Error(raw)
	}

	// With nothing that holds one, nothing is said.
	f = varsStartFixture(t)
	if code, _, raw := f.start(t, "First", "claude"); code != 200 {
		t.Fatal(raw)
	}
	if out, raw := remove(f); out["heldBy"] != nil || out["warn"] != nil || strings.Contains(raw, "variables") {
		t.Error("none", raw)
	}

	b, vm, p, source := keptWithVars(t, givesVars)
	if said := wakes["a session continued on it"](t, b, vm, p); said != "" {
		t.Fatal(said)
	}
	out, raw = remove(&varsMachine{browseAPI: b, project: source})
	if want := `[map[id:` + vm.ID + ` kind:vm name:vm-1]]`; fmt.Sprint(out["heldBy"]) != want || !strings.Contains(raw, "reet microVMs that may still hold them, until you stop them: vm-1.") {
		t.Error("a microVM", raw)
	}
}

// A chat, its switch to the agent's terminal and its reconnect each name the variables, and say why where they cannot.
func TestAChatIsStartedAgainWithItsProjectsVariables(t *testing.T) {
	f := varsFixture(t)
	caps := varsCaps()
	caps.Launch, caps.Tools, caps.ACP, caps.ACPHistory, caps.ACPApproval, caps.ACPModel, caps.SessionMode, caps.ChatReattach = true, []string{"opencode"}, true, true, true, true, true, true
	f.connect(t, f.agent, caps)
	logged := captureLog(t)
	f.put(t, "OWTON_TOKEN")
	const conversation = "ses_fake000000000000000000000001"
	f.create = func(terminalproto.Create) terminalproto.Body {
		return terminalproto.SessionChanged{State: terminalproto.Running, ACPSessionID: conversation}
	}
	body, err := json.Marshal(map[string]any{"agentId": f.agent, "requestId": terminalbroker.ID(), "cols": 80, "rows": 24, "title": "Chat", "tool": "opencode", "structured": true, "trust": true, "dir": f.project.Dir})
	if err != nil {
		t.Fatal(err)
	}
	code, chat, raw := f.do(t, "POST", "/api/v2/terminal/sessions", string(body))
	if sent := f.created(); code != 200 || len(sent) != 1 || !sent[0].Structured || sent[0].Vars != f.project.ID || sent[0].VarNames != "OWTON_TOKEN" {
		t.Fatal(code, raw, sent)
	}
	id := fmt.Sprint(chat["id"])
	refuses, removes := true, true
	f.answering(func(body terminalproto.Body) terminalproto.Body {
		var vars, names string
		switch in := body.(type) {
		case terminalproto.ProjectVars:
			if !removes {
				return terminalproto.ProjectVarsResult{Reason: terminalproto.VMMakeTimedOut}
			}
			return f.keep(body)
		case *terminalproto.SessionMode:
			vars, names = in.Vars, in.VarNames
		case *terminalproto.ChatReattach:
			vars, names = in.Vars, in.VarNames
		}
		if vars != f.project.ID || names != "OWTON_TOKEN" {
			t.Errorf("sent %q, %q", vars, names)
		}
		if refuses {
			return terminalproto.Result{Code: terminalproto.ACPUnavailable, Detail: "reet could not give this session the variables of project " + vars + ". Add it again."}
		}
		return terminalproto.SessionChanged{State: terminalproto.Running, ACPSessionID: conversation}
	})
	refused := "reet could not give this session the variables of project " + f.project.Name + ". Add it again."
	ask := func(route, body, want string) {
		t.Helper()
		code, out, raw := f.do(t, "POST", "/api/v2/terminal/sessions/"+id+route, body)
		if want == "" && code != 204 || want != "" && (code != 409 || out["code"] != "project_variables" || !strings.Contains(fmt.Sprint(out["error"]), want)) {
			t.Errorf("%s: %d %s, want %q", route, code, raw, want)
		}
	}
	// One more, still to be deleted there: nothing is started until it is.
	f.put(t, "OLD")
	if err := f.st.RemovingProjectVariablesFor(f.uid, f.project.ID, f.agent, "OLD"); err != nil {
		t.Fatal(err)
	}
	removes = false
	ask("/mode", `{"mode":"terminal"}`, "may still be on studio")
	removes = true
	ask("/mode", `{"mode":"terminal"}`, refused)
	refuses = false
	ask("/mode", `{"mode":"terminal"}`, "")
	ask("/mode", `{"mode":"chat","trust":true}`, "")
	record, err := f.st.RemoteCapabilitiesFor(f.uid, f.agent)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.st.ObserveTerminalStateFor(f.uid, f.agent, id, record.Generation, terminalproto.Lost, nil); err != nil {
		t.Fatal(err)
	}
	refuses = true
	ask("/reattach", "", refused)
	refuses = false
	ask("/reattach", "", "")
	if f.onMachine(f.project.ID) != 1 {
		t.Errorf("the machine keeps %d", f.onMachine(f.project.ID))
	}
	f.valueNowhere(t, logged.String())
}

func TestARunSaysWhyAMemberGotNoVariables(t *testing.T) {
	if sentence := runMemberSentence(store.RunMemberFailed, projectrun.CodeProjectVariables); !strings.Contains(sentence, "variables") {
		t.Errorf("%q", sentence)
	}
}
