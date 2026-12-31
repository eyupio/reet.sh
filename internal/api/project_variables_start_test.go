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

func TestARunSaysWhyAMemberGotNoVariables(t *testing.T) {
	if sentence := runMemberSentence(store.RunMemberFailed, projectrun.CodeProjectVariables); !strings.Contains(sentence, "variables") {
		t.Errorf("%q", sentence)
	}
}
