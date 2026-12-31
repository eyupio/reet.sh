package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const (
	noVMVariables     = "reet cannot give a microVM this project's variables yet. Remove them, or open the project on the machine itself."
	unreadVMVariables = "reet could not read whether this project has variables, so nothing was started. Try again."
)

// withVariable gives p a variable on its machine.
func (f *browseAPI) withVariable(t *testing.T, p store.FolderProject) {
	t.Helper()
	if err := f.st.SaveProjectVariableFor(f.uid, store.ProjectVariable{ProjectID: p.ID, Host: p.Host, Name: "TOKEN", Real: true, SetAt: 1}); err != nil {
		t.Fatal(err)
	}
}

// Until a VM can be given its project's variables, none is made for a project that has some, however it is asked for.
func TestNoVMIsMadeForAProjectWithVariables(t *testing.T) {
	copied := map[string]any{"from": "folder"}
	for name, ask := range map[string]map[string]any{"a clone": {}, "a copy": copied, "by its repository's name": {"repo": "acme/site"}} {
		t.Run(name, func(t *testing.T) {
			f := vmCloneFixture(t, vmCloneHost{caps: copying})
			like := f.savedLike(t, "acme/site")
			ask["vm"] = true
			if ask["repo"] == nil {
				ask["like"] = like.ID
			} else {
				ask["host"] = f.agent
			}
			made := func() map[string]any {
				code, out := f.postLike(t, ask)
				if code != http.StatusAccepted {
					t.Fatal(code, out)
				}
				return f.waitClone(t, out["cloneId"].(string))
			}
			f.withVariable(t, like)
			if out := made(); out["state"] != "failed" || out["sentence"] != noVMVariables || len(f.vmMakesSent()) != 0 {
				t.Fatal(out, f.vmMakesSent())
			}
			// One that is only being removed is no reason.
			if err := f.st.RemovingProjectVariablesFor(f.uid, like.ID, "", ""); err != nil {
				t.Fatal(err)
			}
			if out := made(); out["state"] != "done" || len(f.vmMakesSent()) != 1 {
				t.Fatal(out, f.vmMakesSent())
			}
		})
	}
}

func TestNoVMIsMadeWhileVariablesCannotBeRead(t *testing.T) {
	f := vmCloneFixture(t, vmCloneHost{})
	like := f.savedLike(t, "acme/site")
	f.withVariable(t, like)
	f.breakVariables(t)
	code, out := f.postLike(t, map[string]any{"like": like.ID, "vm": true})
	if code != http.StatusAccepted {
		t.Fatal(code, out)
	}
	if out = f.waitClone(t, out["cloneId"].(string)); out["state"] != "failed" || out["sentence"] != unreadVMVariables || len(f.vmMakesSent()) != 0 {
		t.Fatal(out, f.vmMakesSent())
	}
}

// breakVariables makes every read of the variables fail.
func (f *browseAPI) breakVariables(t *testing.T) {
	t.Helper()
	(&varsMachine{browseAPI: f}).inDatabase(t, `ALTER TABLE project_variables RENAME TO hidden`)
}

// A start in a new VM, as the browser, an agent over MCP and Factory ask for one, says why.
func TestAStartInANewVMSaysThatItsProjectHasVariables(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady})
	b := f.browser()
	like := f.savedLike(t, "acme/site")
	f.withVariable(t, like)
	ask := inVM()
	delete(ask, "repo")
	ask["projectId"] = like.ID
	if got := b.startEnds(t, b.startBegins(t, f.agent, ask)); got.State != "failed" || got.Code != "project_variables" || got.Sentence != noVMVariables {
		t.Errorf("a start: %+v", got)
	}
	vm, err := pipelineVMs{f.srv.s}.Make(t.Context(), f.uid, f.agent, like.ID, "", func(store.GafferPipelineVM) {})
	if err == nil || err.Error() != noVMVariables {
		t.Errorf("a pipeline: %+v, %v", vm, err)
	}
	if makes := f.vmMakesSent(); len(makes) != 0 {
		t.Errorf("studio was asked for %+v", makes)
	}
}

// madeFrom is a project on studio with a variable, that vm is on record as made for.
func (f *browseAPI) madeFrom(t *testing.T, vm store.SyncAgent) store.FolderProject {
	t.Helper()
	p, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent, Dir: browseTestHome + "/source", Name: "source", IsRepo: true, Origin: "acme/site"})
	if err != nil {
		t.Fatal(err)
	}
	f.withVariable(t, p)
	(&varsMachine{browseAPI: f}).inDatabase(t, `UPDATE sync_agents SET source_project_id='`+p.ID+`' WHERE id='`+vm.ID+`'`)
	return p
}

// A VM that was shut down is not started again for a project with variables, from Machines or for a session.
func TestAKeptVMOfAProjectWithVariablesIsNotWoken(t *testing.T) {
	for want, breaks := range map[string]bool{noVMVariables: false, unreadVMVariables: true} {
		want += " For work that is still in vm-1, go to studio and run reet agent vm start vm-1."
		f, vm, _ := keptVM(t, vmAgainCaps())
		f.madeFrom(t, vm)
		if breaks {
			f.breakVariables(t)
		}
		if code, out := f.control(t, vm.ID, "start"); code != http.StatusConflict || out["error"] != want {
			t.Error("from Machines:", code, out)
		}
		if code, out := f.start(t, vm.ID); code != http.StatusConflict || out["error"] != want {
			t.Error("for a session:", code, out)
		}
		if makes := f.vmMakesSent(); len(makes) != 0 || f.vmRecord(t, vm.ID).KeptAt == 0 {
			t.Errorf("studio was asked for %+v", makes)
		}
	}
}

// A VM that already ran when its project got its first variable: a new session in it would be without.
func TestASessionInARunningVMOfAProjectWithVariablesIsRefused(t *testing.T) {
	f, vm, _ := vmHoldingWork(t, vmAgainCaps(), terminalproto.VMEndResult{})
	like := f.madeFrom(t, vm)
	code, out := f.start(t, vm.ID)
	sessions, err := f.st.TerminalSessionsFor(f.uid)
	if said, _ := out["error"].(string); err != nil || code != http.StatusConflict || !strings.Contains(said, noVMVariables) || len(sessions) != 0 {
		t.Fatal(code, out, sessions, err)
	}
	if err := f.st.RemovingProjectVariablesFor(f.uid, like.ID, "", ""); err != nil {
		t.Fatal(err)
	}
	// The fixture's VM answers no create: that it was asked for is the point.
	f.start(t, vm.ID)
	if sessions, err := f.st.TerminalSessionsFor(f.uid); err != nil || len(sessions) != 1 {
		t.Fatal("without variables:", sessions, err)
	}
}
