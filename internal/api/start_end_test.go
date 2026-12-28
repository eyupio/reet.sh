package api

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// stop asks for a start to be stopped, as its page does. A refusal's code is read into the view's.
func (f *launchAPI) stop(t *testing.T, id string) (status int, view startView, raw string) {
	t.Helper()
	status, _, raw = f.do(t, f.cookie, "POST", startsPath+"/"+id+"/stop", "")
	if err := json.Unmarshal([]byte(raw), &view); err != nil {
		t.Fatal(status, raw, err)
	}
	return status, view, raw
}

// stopBegins stops a start whose VM has to go first.
func (f *launchAPI) stopBegins(t *testing.T, id string) {
	t.Helper()
	if status, view, raw := f.stop(t, id); status != http.StatusOK || view.State != "stopping" || view.CanStop {
		t.Fatalf("the stop: %d %s", status, raw)
	}
}

// stopTaken stops a start whose VM is gone already: with nothing to remove, it can have stopped by the time it answers.
func (f *launchAPI) stopTaken(t *testing.T, id string) {
	t.Helper()
	if status, view, raw := f.stop(t, id); status != http.StatusOK || view.State != "stopping" && view.State != "stopped" || view.CanStop {
		t.Fatalf("the stop: %d %s", status, raw)
	}
}

// stopEnds reads a start until its stop has ended.
func (f *launchAPI) stopEnds(t *testing.T, id string) startView {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		view := f.startEnds(t, id)
		if view.State != "stopping" {
			return view
		}
		if time.Now().After(deadline) {
			t.Fatalf("the stop never ended: %+v", view)
		}
	}
}

// startAt reads a start until one of its steps is at stage, where it can be stopped.
func (f *launchAPI) startAt(t *testing.T, id, stage string) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(2 * time.Millisecond) {
		_, _, raw := f.do(t, f.cookie, "GET", startsPath+"/"+id, "")
		var view startView
		if err := json.Unmarshal([]byte(raw), &view); err != nil {
			t.Fatal(raw, err)
		}
		if slices.ContainsFunc(view.Steps, func(s startStep) bool { return s.Stage == stage }) {
			if !view.CanStop {
				t.Fatalf("a start at %s says it cannot be stopped: %s", stage, raw)
			}
			return
		}
		if view.State != "starting" || time.Now().After(deadline) {
			t.Fatalf("the start never came to %s: %s", stage, raw)
		}
	}
}

// inVM asks for Claude in a new VM with acme/site in it.
func inVM() map[string]any {
	return map[string]any{"where": "vm", "repo": "acme/site", "tool": "claude", "prompt": launchTestPrompt}
}

// stoppedWithNothingLeft waits for the stop of start id to end, and checks that its VM was ended once and is gone with
// its project, that nothing is said of it, and that no session was asked for.
func (f *browseAPI) stoppedWithNothingLeft(t *testing.T, id, steps string) {
	t.Helper()
	got := f.browser().stopEnds(t, id)
	f.srv.s.sessionStarts.active.Wait()
	if got.State != "stopped" || got.Sentence != "" || got.Code != "" || got.CanStop || got.Session != nil {
		t.Errorf("the start: %+v", got)
	}
	if said := strings.ReplaceAll(stepsOf(got), " timed", ""); said != steps {
		t.Errorf("its steps: %s\nwant %s", said, steps)
	}
	if ended := f.ended(); !reflect.DeepEqual(ended, []terminalproto.VMEnd{{Name: f.vmAsked(t)}}) {
		t.Errorf("ended %+v", ended)
	}
	if left := f.enrolled(t); !reflect.DeepEqual(left, []string{"studio"}) {
		t.Errorf("still enrolled: %v", left)
	}
	if projects, err := f.st.ListFolderProjectsFor(f.uid); err != nil || len(projects) != 0 {
		t.Errorf("the projects left: %+v %v", projects, err)
	}
	if creates := f.createsSent(); len(creates) != 0 {
		t.Errorf("a stopped start asked for %+v", creates)
	}
	if events := worktreeEvents(t, f.st, f.uid, "vm-destroy"); len(events) != 1 || !strings.Contains(events[0].Detail, `"because":"its start was stopped"`) {
		t.Errorf("the record of it: %+v", events)
	}
}

func TestStopAtEachStep(t *testing.T) {
	hold := func() terminalproto.Body { return nil }
	t.Run("making the VM", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: vmReady, refuse: func(string) terminalproto.Body { return nil }})
		id := f.browser().startBegins(t, f.agent, inVM())
		f.waitHeld(t, 1)
		f.browser().stopBegins(t, id)
		// studio finishes the VM all the same, and only then can it go.
		f.connect(t, f.addVM(t, f.agent, f.vmAsked(t)).ID, repoCloneCaps())
		f.release(t, terminalproto.VMMakeResult{})
		f.stoppedWithNothingLeft(t, id, "machine stopped, code waiting, skills waiting, agent waiting")
		if clones := f.clonesSent(); len(clones) != 0 {
			t.Errorf("it was asked to clone %+v", clones)
		}
	})
	t.Run("connecting", func(t *testing.T) {
		// Its two minutes are not waited out: stopEnds would run out of patience.
		f := serverStarts(t, vmCloneHost{caps: vmReady, silent: true})
		id := f.browser().startBegins(t, f.agent, inVM())
		f.browser().startAt(t, id, stageConnect)
		f.browser().stopBegins(t, id)
		f.stoppedWithNothingLeft(t, id, "machine stopped, code waiting, skills waiting, agent waiting")
	})
	t.Run("cloning in the VM", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: vmReady, clone: hold})
		id := f.browser().startBegins(t, f.agent, inVM())
		f.waitHeld(t, 1)
		f.browser().startAt(t, id, stageClone)
		f.browser().stopBegins(t, id)
		f.stoppedWithNothingLeft(t, id, "machine done, code stopped, skills waiting, agent waiting")
	})
	t.Run("cloning on the machine", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: func(caps *terminalproto.Capabilities) { caps.RepoClone = true }, clone: hold})
		b := f.browser()
		id := b.startBegins(t, f.agent, map[string]any{"where": "machine", "repo": "acme/site", "tool": "claude"})
		f.waitHeld(t, 1)
		const sentence = "The clone of acme/site finishes on studio. reet removes it once it has been unused for a while."
		status, view, raw := b.stop(t, id)
		if status != http.StatusOK || view.State != "stopped" || view.Sentence != sentence || view.CanStop {
			t.Fatal(status, raw)
		}
		f.release(t, cloned("acme", "site"))
		f.srv.s.sessionStarts.active.Wait()
		projects, err := f.st.ListFolderProjectsFor(f.uid)
		if err != nil || len(projects) != 1 || !projects[0].Temporary || projects[0].Host != f.agent {
			t.Fatalf("the projects: %+v %v", projects, err)
		}
		if got := b.startEnds(t, id); got.State != "stopped" || got.Sentence != sentence || !reflect.DeepEqual(got.Steps, view.Steps) {
			t.Fatalf("once its clone had finished: %+v\nas it was stopped: %+v", got, view)
		}
		if creates := f.createsSent(); len(creates) != 0 {
			t.Fatalf("a stopped start asked for %+v", creates)
		}
	})
	t.Run("a clone on the machine that the person asked for", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: func(caps *terminalproto.Capabilities) { caps.RepoClone = true }, clone: hold})
		if code, out := f.post(t, f.cookie, fromGitHubPath, fromGitHubBody(f.agent, "acme/site", "site")); code != http.StatusAccepted {
			t.Fatal(code, out)
		}
		f.waitHeld(t, 1)
		id := f.browser().startBegins(t, f.agent, map[string]any{"where": "machine", "repo": "acme/site", "tool": "claude"})
		// reet does not remove that one, so it does not say so.
		if status, view, raw := f.browser().stop(t, id); status != http.StatusOK || view.State != "stopped" || view.Sentence != "The clone of acme/site finishes on studio." {
			t.Fatal(status, raw)
		}
		f.release(t, cloned("acme", "site"))
		f.srv.s.sessionStarts.active.Wait()
		if projects, err := f.st.ListFolderProjectsFor(f.uid); err != nil || len(projects) != 1 || projects[0].Temporary {
			t.Fatalf("the projects: %+v %v", projects, err)
		}
	})
	t.Run("skills", func(t *testing.T) {
		f := skillsVMFixture(t)
		id := f.browser().startBegins(t, f.agent, inVM())
		f.browser().startAt(t, id, stageSkills)
		if projects, _ := f.st.ListFolderProjectsFor(f.uid); len(projects) != 1 {
			t.Fatalf("the projects before: %+v", projects)
		}
		f.browser().stopBegins(t, id)
		f.stoppedWithNothingLeft(t, id, "machine done, code done, skills stopped, agent waiting")
	})
	t.Run("agent", func(t *testing.T) {
		quickLooks(t)
		f := launchAPIFixture(t, chatCaps())
		asked, answer := make(chan struct{}), make(chan struct{})
		started := sync.OnceFunc(func() { close(answer) })
		t.Cleanup(started)
		f.reply = func(terminalproto.Create) terminalproto.Body {
			close(asked)
			<-answer
			return terminalproto.SessionChanged{State: terminalproto.Running}
		}
		id := f.startBegins(t, f.agent.ID, map[string]any{"where": "machine", "tool": "opencode", "dir": "/tmp", "prompt": "hello there"})
		<-asked
		status, view, raw := f.stop(t, id)
		if status != http.StatusConflict || view.Code != "start_too_late" || !strings.Contains(raw, "The session is already starting, so it is too late to stop it here. End it once it is open.") {
			t.Error(status, raw)
		}
		if _, _, raw := f.do(t, f.cookie, "GET", startsPath+"/"+id, ""); !strings.Contains(raw, `"canStop":false`) {
			t.Error(raw)
		}
		started()
		if got := f.startEnds(t, id); got.State != "started" || got.Session == nil || got.CanStop {
			t.Fatalf("the start: %+v", got)
		}
		if status, view, raw := f.stop(t, id); status != http.StatusConflict || view.Code != "start_ended" || !strings.Contains(raw, "This start has already ended.") {
			t.Fatal(status, raw)
		}
	})
}

func TestStopTwiceIsOneStop(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady, refuse: func(string) terminalproto.Body { return nil }})
	b := f.browser()
	id := b.startBegins(t, f.agent, inVM())
	f.waitHeld(t, 1)
	var both sync.WaitGroup
	var said [2]string
	for i := range said {
		both.Go(func() {
			status, out, _ := b.do(t, b.cookie, "POST", startsPath+"/"+id+"/stop", "")
			said[i] = fmt.Sprintf("%d %v", status, out["state"])
		})
	}
	both.Wait()
	if said != [2]string{"200 stopping", "200 stopping"} {
		t.Fatal(said)
	}
	f.connect(t, f.addVM(t, f.agent, f.vmAsked(t)).ID, repoCloneCaps())
	f.release(t, terminalproto.VMMakeResult{})
	const steps = "machine stopped, code waiting, skills waiting, agent waiting"
	f.stoppedWithNothingLeft(t, id, steps)
	if status, view, raw := b.stop(t, id); status != http.StatusOK || view.State != "stopped" {
		t.Fatal(status, raw)
	}
	f.stoppedWithNothingLeft(t, id, steps)
}

// Only the account's own start is there to stop, and only one that is held and has not ended otherwise.
func TestAStopOfNoStartOfOnesOwnIsRefused(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady, refuse: func(string) terminalproto.Body { return nil }})
	b := f.browser()
	id := b.startBegins(t, f.agent, inVM())
	f.waitHeld(t, 1)
	other, err := f.st.CreateUser("stops-other@example.test", "Other", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if code, out, raw := b.do(t, terminalLogin(t, f.st, other.ID), "POST", startsPath+"/"+id+"/stop", ""); code != http.StatusNotFound || out["code"] != "start_not_held" {
		t.Fatal(code, raw)
	}
	if status, view, raw := b.stop(t, cloneID()); status != http.StatusNotFound || view.Code != "start_not_held" {
		t.Fatal(status, raw)
	}
	f.release(t, terminalproto.VMMakeResult{Reason: terminalproto.VMMakeFailed, Detail: "No space left."})
	if got := b.startEnds(t, id); got.State != "failed" || got.CanStop {
		t.Fatalf("another account stopped it: %+v", got)
	}
	if status, view, raw := b.stop(t, id); status != http.StatusConflict || view.Code != "start_ended" {
		t.Fatal(status, raw)
	}
}

// sessionIn opens a session in a VM, as from Machines, and checks at the end that nothing touched it.
func sessionIn(state terminalproto.SessionState, archived bool) func(*testing.T, *browseAPI, store.SyncAgent) {
	return func(t *testing.T, f *browseAPI, vm store.SyncAgent) {
		t.Helper()
		f.openSession(t, vm.ID, "/home/ubuntu", state, "")
		all, err := f.st.TerminalSessionsFor(f.uid)
		if err != nil || len(all) != 1 {
			t.Fatal(all, err)
		}
		if archived {
			if err := f.st.ArchiveTerminalFor(f.uid, all[0].ID); err != nil {
				t.Fatal(err)
			}
		}
		t.Cleanup(func() {
			if after, err := f.st.TerminalSessionFor(f.uid, all[0].ID); err != nil || after.State != state || after.UpdatedAt != all[0].UpdatedAt {
				t.Errorf("the session there was %+v and is %+v %v", all[0], after, err)
			}
		})
	}
}

// stoppedButLeft waits for the stop of start id to end, and checks that its VM is there, untouched, and why, also once a
// server that restarted has looked for the VMs whose start never finished. It returns the projects that are left.
func (f *browseAPI) stoppedButLeft(t *testing.T, id string, vm store.SyncAgent, why string) []store.FolderProject {
	t.Helper()
	got := f.browser().stopEnds(t, id)
	if want := f.vmAsked(t) + " stays on studio, because " + why; got.State != "stopped" || got.Sentence != want {
		t.Fatalf("the start: %+v\nwant %q", got, want)
	}
	f.srv.s.sweepUnfinishedVMs(time.Now().Add(vmMakingWait + time.Minute))
	if ended := f.ended(); len(ended) != 0 {
		t.Fatalf("the VM was ended: %+v", ended)
	}
	if left := f.enrolled(t); !reflect.DeepEqual(left, []string{"studio", vm.Host}) {
		t.Fatalf("still enrolled: %v", left)
	}
	if creates := f.createsSent(); len(creates) != 0 {
		t.Fatalf("a stopped start asked for %+v", creates)
	}
	projects, err := f.st.ListFolderProjectsFor(f.uid)
	if err != nil {
		t.Fatal(err)
	}
	return projects
}

const (
	sessionWasIn  = "a session was started in it."
	projectIsHere = "you added or kept a project in it."
	outcomeUsesIt = "a Factory outcome is using it."
)

// outcomeOnIt has the Factory work on the start's project.
func outcomeOnIt(t *testing.T, f *browseAPI, vm store.SyncAgent) {
	t.Helper()
	projects, err := f.st.ListFolderProjectsFor(f.uid)
	if err != nil || len(projects) != 1 {
		t.Fatal(projects, err)
	}
	if _, err := f.st.CreateGafferOutcomeFor(f.uid, store.GafferOutcome{Objective: "Ship it", State: "starting", ProjectID: projects[0].ID, AgentID: vm.ID, Dir: projects[0].Dir}); err != nil {
		t.Fatal(err)
	}
}

func TestStopLeavesAVMSomebodyUses(t *testing.T) {
	for _, c := range []struct {
		name     string
		use      func(*testing.T, *browseAPI, store.SyncAgent)
		why      string
		projects int
	}{
		{"a session that runs", sessionIn(terminalproto.Running, false), sessionWasIn, 1},
		{"one that is only being made", sessionIn(terminalproto.Creating, false), sessionWasIn, 1},
		{"one that ended", sessionIn(terminalproto.Ended, false), sessionWasIn, 1},
		{"one that ended and left the list", sessionIn(terminalproto.Ended, true), sessionWasIn, 1},
		{"another start of the account's", func(t *testing.T, f *browseAPI, vm store.SyncAgent) {
			key := startKey(f.uid, cloneID())
			if _, _, err := f.srv.s.sessionStarts.add(key, heldStart{phase: startStarting, plan: sessionPlan{agent: vm.ID}}); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { f.srv.s.sessionStarts.drop(key) })
		}, "another start is using it.", 1},
		{"another project saved in it", func(t *testing.T, f *browseAPI, vm store.SyncAgent) {
			if _, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: vm.ID, Dir: "/home/ubuntu/notes", Name: "notes"}); err != nil {
				t.Fatal(err)
			}
		}, projectIsHere, 2},
		{"its own project kept", func(t *testing.T, f *browseAPI, vm store.SyncAgent) {
			projects, err := f.st.ListFolderProjectsFor(f.uid)
			if err != nil || len(projects) != 1 || !projects[0].Temporary {
				t.Fatal(projects, err)
			}
			if code, out := f.post(t, f.cookie, "/api/v2/folder-projects/"+projects[0].ID+"/keep", `{}`); code != http.StatusOK {
				t.Fatal(code, out)
			}
		}, projectIsHere, 1},
		{"a Factory outcome on its project", outcomeOnIt, outcomeUsesIt, 1},
		{"a session and a Factory outcome", func(t *testing.T, f *browseAPI, vm store.SyncAgent) {
			outcomeOnIt(t, f, vm)
			sessionIn(terminalproto.Running, false)(t, f, vm)
		}, sessionWasIn, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := skillsVMFixture(t)
			b := f.browser()
			id := b.startBegins(t, f.agent, inVM())
			b.startAt(t, id, stageSkills)
			vm := f.onlyVM(t)
			c.use(t, f, vm)
			b.stopBegins(t, id)
			projects := f.stoppedButLeft(t, id, vm, c.why)
			if len(projects) != c.projects || slices.ContainsFunc(projects, func(p store.FolderProject) bool { return p.Host != vm.ID }) {
				t.Fatalf("the projects left: %+v", projects)
			}
		})
	}
}

// The VM is on Machines as soon as it has connected, so somebody may work in it before its code is there.
func TestStopLeavesAVMSomebodyUsesBeforeItsCodeIsIn(t *testing.T) {
	for name, use := range map[string]func(*testing.T, *browseAPI, store.SyncAgent){
		"a session that runs": sessionIn(terminalproto.Running, false),
		// The look after a restart does not see this one by itself.
		"one that ended and left the list": sessionIn(terminalproto.Ended, true),
	} {
		t.Run(name, func(t *testing.T) {
			f := serverStarts(t, vmCloneHost{caps: vmReady, clone: func() terminalproto.Body { return nil }})
			b := f.browser()
			id := b.startBegins(t, f.agent, inVM())
			f.waitHeld(t, 1)
			vm := f.onlyVM(t)
			use(t, f, vm)
			b.stopBegins(t, id)
			if projects := f.stoppedButLeft(t, id, vm, sessionWasIn); len(projects) != 0 {
				t.Fatalf("the projects left: %+v", projects)
			}
		})
	}
}

// A VM that never enrolled has no record to look at, and nobody can have used it: it is ended by its name.
func TestAStopEndsAVMThatNeverEnrolled(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady, refuse: func(string) terminalproto.Body { return nil }})
	id := f.browser().startBegins(t, f.agent, inVM())
	f.waitHeld(t, 1)
	f.browser().stopBegins(t, id)
	f.release(t, terminalproto.VMMakeResult{})
	f.stoppedWithNothingLeft(t, id, "machine stopped, code waiting, skills waiting, agent waiting")
}

// onlyVM is the one VM there is.
func (f *browseAPI) onlyVM(t *testing.T) store.SyncAgent {
	t.Helper()
	vms, err := f.st.VMsOf(f.uid, f.agent)
	if err != nil || len(vms) != 1 {
		t.Fatal(vms, err)
	}
	return vms[0]
}

// A VM that went by itself meanwhile is not asked for again: its name may be another VM's by then.
func TestAStopWhoseVMIsAlreadyGoneAsksNothing(t *testing.T) {
	f := skillsVMFixture(t)
	b := f.browser()
	id := b.startBegins(t, f.agent, inVM())
	b.startAt(t, id, stageSkills)
	vms, _ := f.st.VMsOf(f.uid, f.agent)
	if err := f.st.MarkVMGone(f.uid, vms[0].ID); err != nil {
		t.Fatal(err)
	}
	b.stopTaken(t, id)
	if got := b.stopEnds(t, id); got.State != "stopped" || got.Sentence != "" || len(f.ended()) != 0 {
		t.Fatalf("the start: %+v, ended %+v", got, f.ended())
	}
}

// A busy host is asked again for up to three minutes, and what became of the VM meanwhile counts.
func TestAStopLooksAgainBeforeEachTry(t *testing.T) {
	wait, every := vmBusyWait, vmBusyEvery
	vmBusyWait, vmBusyEvery = time.Hour, time.Millisecond
	t.Cleanup(func() { vmBusyWait, vmBusyEvery = wait, every })
	destroyed := func(f *browseAPI, vm store.SyncAgent) error { return f.st.MarkVMGone(f.uid, vm.ID) }
	for _, c := range []struct {
		name      string
		meanwhile func(*browseAPI, store.SyncAgent) error // while studio is asked for the first time
		answer    terminalproto.VMEndResult               // what it says to that
		sentence  string                                  // after the VM's name
	}{
		{"a project was added to it", func(f *browseAPI, vm store.SyncAgent) error {
			_, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: vm.ID, Dir: "/home/ubuntu/notes", Name: "notes"})
			return err
		}, terminalproto.VMEndResult{Reason: terminalproto.VMMakeBusy}, " stays on studio, because " + projectIsHere},
		{"somebody destroyed it", destroyed, terminalproto.VMEndResult{Reason: terminalproto.VMMakeBusy}, ""},
		{"somebody's destroy ended first", destroyed, terminalproto.VMEndResult{}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := skillsVMFixture(t)
			made := f.answer
			f.answering(func(body terminalproto.Body) terminalproto.Body {
				if _, ok := body.(terminalproto.VMEnd); !ok || len(f.ended()) > 1 {
					return made(body)
				}
				vms, err := f.st.VMsOf(f.uid, f.agent)
				if err != nil || len(vms) != 1 {
					t.Error(vms, err)
				} else if err := c.meanwhile(f, vms[0]); err != nil {
					t.Error(err)
				}
				return c.answer
			})
			id := f.browser().startBegins(t, f.agent, inVM())
			f.browser().startAt(t, id, stageSkills)
			f.browser().stopBegins(t, id)
			want := c.sentence
			if want != "" {
				want = f.vmAsked(t) + want
			}
			if got := f.browser().stopEnds(t, id); got.State != "stopped" || got.Sentence != want {
				t.Fatalf("the start: %+v\nwant %q", got, want)
			}
			if ended := f.ended(); len(ended) != 1 {
				t.Fatalf("studio was asked %+v", ended)
			}
		})
	}
}

// A VM whose record could not be read when it was made has no id to look by, but it may have a record all the same.
func TestAStopNamesAVMWhoseRecordWasNotRead(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady})
	s := f.srv.s
	job := cloneJob{uid: f.uid, agent: f.agent, owner: "acme", repo: "site", temporary: true, vm: true, host: f.agent}
	id, _, _, err := s.clones.start(job)
	if err != nil {
		t.Fatal(err)
	}
	defer s.clones.active.Done()
	s.clones.stop(id)
	f.addVM(t, f.agent, "vm-1234")
	s.vmUnused(id, f.uid, "", "vm-1234", store.SyncAgent{ID: f.agent, Host: "studio"}, "It did not connect.")
	if j, _ := s.clones.lookup(f.uid, id); j.left != "vm-1234 is still on studio: destroy it on Machines." || len(f.ended()) != 0 {
		t.Fatalf("left %q, ended %+v", j.left, f.ended())
	}
}

// Nobody can begin to work in a VM that is about to go, or keep its project, not even while its busy host lets the stop
// wait for a turn.
func TestNobodyTakesUpAVMAStopRemoves(t *testing.T) {
	wait, every := vmBusyWait, vmBusyEvery
	vmBusyWait, vmBusyEvery = time.Hour, time.Hour
	t.Cleanup(func() { vmBusyWait, vmBusyEvery = wait, every })
	busy := terminalproto.VMEndResult{Reason: terminalproto.VMMakeBusy}
	noSessionBegins := func(t *testing.T, f *browseAPI, id string) {
		t.Helper()
		vm := f.onlyVM(t)
		f.browser().stopBegins(t, id)
		for deadline := time.Now().Add(5 * time.Second); len(f.ended()) == 0; time.Sleep(time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatal("studio was never asked to end the VM")
			}
		}
		for range 50 { // the first few may come while studio is still being asked
			began := false
			if err := f.srv.s.startUnlessRemoving(f.uid, vm.ID, "", terminalproto.Create{}, func() { began = true }); err != errProjectRemoving || began {
				t.Fatalf("a session began in it: %v %v", began, err)
			}
			time.Sleep(2 * time.Millisecond)
		}
	}
	t.Run("before its code is in", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: vmReady, clone: func() terminalproto.Body { return nil }, end: busy})
		id := f.browser().startBegins(t, f.agent, inVM())
		f.waitHeld(t, 1)
		noSessionBegins(t, f, id)
	})
	t.Run("after", func(t *testing.T) {
		f := skillsVMFixture(t)
		made := f.answer
		f.answering(func(body terminalproto.Body) terminalproto.Body {
			if _, ok := body.(terminalproto.VMEnd); ok {
				return busy
			}
			return made(body)
		})
		id := f.browser().startBegins(t, f.agent, inVM())
		f.browser().startAt(t, id, stageSkills)
		projects, err := f.st.ListFolderProjectsFor(f.uid)
		if err != nil || len(projects) != 1 {
			t.Fatal(projects, err)
		}
		noSessionBegins(t, f, id)
		if code, out := f.post(t, f.cookie, "/api/v2/folder-projects/"+projects[0].ID+"/keep", `{}`); code != http.StatusConflict || out["code"] != "project_removing" {
			t.Fatalf("its project was kept: %d %v", code, out)
		}
	})
}

// What cannot be looked at is not taken for gone: the VM is named, and nothing is asked of its host on a guess.
func TestAStopThatCannotLookForItsVMNamesIt(t *testing.T) {
	for name, lose := range map[string]func(*testing.T, *browseAPI){
		"the store cannot be read": func(t *testing.T, f *browseAPI) { f.st.Close() },
		// Its VMs' records go with it, and the VMs themselves do not.
		"its host was removed from reet": func(t *testing.T, f *browseAPI) {
			if _, err := f.st.RevokeSyncAgent(f.uid, f.agent); err != nil {
				t.Fatal(err)
			}
		},
	} {
		stopped := func(t *testing.T, f *browseAPI, id string) {
			t.Helper()
			lose(t, f)
			// Not through the route, which reads who asks from the store.
			if view, err := f.srv.s.stopStart(f.uid, id); err != nil || view.State != "stopping" {
				t.Fatal(view, err)
			}
			f.srv.s.sessionStarts.active.Wait()
			got, _ := f.srv.s.sessionStarts.get(startKey(f.uid, id))
			if want := f.vmAsked(t) + " is still on studio: destroy it on Machines."; got.phase != startStopped || got.failure.Sentence != want {
				t.Fatalf("the start: %s %+v\nwant %q", got.phase, got.failure, want)
			}
			if ended := f.ended(); len(ended) != 0 {
				t.Fatalf("a VM was ended on a guess: %+v", ended)
			}
		}
		t.Run(name+", before its code is in", func(t *testing.T) {
			f := serverStarts(t, vmCloneHost{caps: vmReady, clone: func() terminalproto.Body { return nil }})
			id := f.browser().startBegins(t, f.agent, inVM())
			f.waitHeld(t, 1)
			stopped(t, f, id)
		})
		t.Run(name+", after", func(t *testing.T) {
			f := skillsVMFixture(t)
			id := f.browser().startBegins(t, f.agent, inVM())
			f.browser().startAt(t, id, stageSkills)
			stopped(t, f, id)
		})
	}
	t.Run("what the Factory works on cannot be read", func(t *testing.T) {
		f := skillsVMFixture(t)
		b := f.browser()
		id := b.startBegins(t, f.agent, inVM())
		b.startAt(t, id, stageSkills)
		db, err := sql.Open("sqlite", "file:"+filepath.Join(f.st.Path(), "reet.db")+"?_pragma=busy_timeout(5000)")
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if _, err := db.Exec(`ALTER TABLE gaffer_outcomes RENAME TO unreadable`); err != nil {
			t.Fatal(err)
		}
		b.stopBegins(t, id)
		if got, want := b.stopEnds(t, id), f.vmAsked(t)+" is still on studio: destroy it on Machines."; got.Sentence != want || len(f.ended()) != 0 {
			t.Fatalf("the start: %+v, ended %+v\nwant %q", got, f.ended(), want)
		}
	})
}

func TestAStoppedMCPStartSaysSo(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady, refuse: func(string) terminalproto.Body { return nil }})
	access := f.mcpAccess(t, "write")
	in := sessionStartInput{RequestID: cloneID(), Machine: f.agent, ProjectID: f.savedLike(t, "acme/site").ID, Tool: "opencode", Prompt: "Hi", By: "mcp"}
	if got, err := f.srv.s.startAgentSession(f.uid, in); err != nil || got.State != "starting" {
		t.Fatal(got, err)
	}
	f.waitHeld(t, 1)
	f.browser().stopBegins(t, in.RequestID)
	if got, err := f.srv.s.startAgentSession(f.uid, in); err != nil || got.State != "starting" || got.Sentence != "" {
		t.Fatalf("while it stops: %+v %v", got, err)
	}
	// Even what the VM leaves behind is the person's to read, on the start's own page.
	f.answering(func(terminalproto.Body) terminalproto.Body {
		return terminalproto.VMEndResult{Reason: terminalproto.VMMakeFailed, Detail: "It is in use."}
	})
	f.connect(t, f.addVM(t, f.agent, f.vmAsked(t)).ID, repoCloneCaps())
	f.release(t, terminalproto.VMMakeResult{})
	if got := f.startAndWait(t, in); got.State != "failed" || got.Sentence != "This start was stopped." || got.Session != nil {
		t.Fatalf("once stopped: %+v", got)
	}
	out, err := f.mcpStart(t, access, map[string]any{"request_id": in.RequestID})
	if err != nil || out["state"] != "failed" || out["sentence"] != "This start was stopped." {
		t.Fatalf("through the tool: %v %v", out, err)
	}
	if got := f.browser().stopEnds(t, in.RequestID); got.Sentence != f.vmAsked(t)+" is still on studio: destroy it on Machines." {
		t.Fatalf("its page: %+v", got)
	}
}

// What a stop could not remove is named, by itself: why the clone failed as well is not news.
func TestAStopSaysWhatItLeftBehind(t *testing.T) {
	const still = " is still on studio: destroy it on Machines."
	cannot := terminalproto.VMEndResult{Reason: terminalproto.VMMakeFailed, Detail: "It is in use."}
	left := func(t *testing.T, f *browseAPI, id, sentence string) {
		t.Helper()
		if got := f.browser().stopEnds(t, id); got.State != "stopped" || got.Sentence != sentence || got.Code != "" {
			t.Fatalf("the start: %+v\nwant %q", got, sentence)
		}
		if creates := f.createsSent(); len(creates) != 0 {
			t.Fatalf("a stopped start asked for %+v", creates)
		}
	}
	t.Run("before its code was in", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: vmReady, clone: func() terminalproto.Body { return nil }, end: cannot})
		id := f.browser().startBegins(t, f.agent, inVM())
		f.waitHeld(t, 1)
		f.browser().stopBegins(t, id)
		left(t, f, id, f.vmAsked(t)+still)
	})
	t.Run("once its code was in", func(t *testing.T) {
		f := skillsVMFixture(t)
		made := f.answer
		f.answering(func(body terminalproto.Body) terminalproto.Body {
			if _, ok := body.(terminalproto.VMEnd); ok {
				return cannot
			}
			return made(body)
		})
		id := f.browser().startBegins(t, f.agent, inVM())
		f.browser().startAt(t, id, stageSkills)
		f.browser().stopBegins(t, id)
		left(t, f, id, f.vmAsked(t)+still)
	})
	// Its clone fails first, and the stop comes while the VM is being removed for that.
	t.Run("while its VM went for another reason", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: vmReady, clone: func() terminalproto.Body {
			return terminalproto.RepoCloneResult{Reason: terminalproto.RepoCloneNoAccess}
		}})
		made := f.answer
		f.answering(func(body terminalproto.Body) terminalproto.Body {
			if _, ok := body.(terminalproto.VMEnd); ok {
				return nil
			}
			return made(body)
		})
		id := f.browser().startBegins(t, f.agent, inVM())
		f.waitHeld(t, 1)
		f.browser().stopBegins(t, id)
		f.release(t, cannot)
		left(t, f, id, f.vmAsked(t)+still)
	})
	t.Run("a host that never said whether it made the VM", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: vmReady, refuse: func(string) terminalproto.Body { return nil }})
		id := f.browser().startBegins(t, f.agent, inVM())
		f.waitHeld(t, 1)
		f.browser().stopBegins(t, id)
		f.peers[f.agent].Close()
		left(t, f, id, "studio did not answer in time, so "+f.vmAsked(t)+" may still be there. Look under studio on Machines.")
		if ended := f.ended(); len(ended) != 0 {
			t.Fatalf("a VM was ended on a guess: %+v", ended)
		}
	})
	t.Run("a host that made none", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: vmReady, refuse: func(string) terminalproto.Body { return nil }})
		id := f.browser().startBegins(t, f.agent, inVM())
		f.waitHeld(t, 1)
		f.browser().stopBegins(t, id)
		f.release(t, terminalproto.VMMakeResult{Reason: terminalproto.VMMakeFailed, Detail: "No space left."})
		left(t, f, id, "")
	})
}

// A stop ends the wait for a turn on a busy host, and the host is not asked for the VM again.
func TestAStopEndsTheWaitForABusyHost(t *testing.T) {
	wait, every := vmBusyWait, vmBusyEvery
	vmBusyWait, vmBusyEvery = time.Hour, time.Hour
	t.Cleanup(func() { vmBusyWait, vmBusyEvery = wait, every })
	f := serverStarts(t, vmCloneHost{caps: vmReady, refuse: func(string) terminalproto.Body {
		return terminalproto.VMMakeResult{Reason: terminalproto.VMMakeBusy}
	}})
	id := f.browser().startBegins(t, f.agent, inVM())
	for deadline := time.Now().Add(5 * time.Second); len(f.vmMakesSent()) == 0; time.Sleep(2 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("studio was never asked for the VM")
		}
	}
	f.browser().stopBegins(t, id)
	if got := f.browser().stopEnds(t, id); got.State != "stopped" || got.Sentence != "" {
		t.Fatalf("the start: %+v", got)
	}
	if makes, ended := f.vmMakesSent(), f.ended(); len(makes) != 1 || len(ended) != 0 {
		t.Fatalf("studio was asked for %+v and to end %+v", makes, ended)
	}
}

// The clone was answered before the stop could end the call: nothing is saved, and the job removes its VM.
func TestAStopAsTheCloneIsAnswered(t *testing.T) {
	var f *browseAPI
	f = serverStarts(t, vmCloneHost{caps: vmReady, clone: func() terminalproto.Body {
		// What a stop does, but for the cancel, which comes too late here.
		starts, clones := &f.srv.s.sessionStarts, &f.srv.s.clones
		starts.mu.Lock()
		for _, h := range starts.starts {
			h.phase = startStopping
		}
		starts.mu.Unlock()
		clones.mu.Lock()
		for _, j := range clones.jobs {
			j.stopped = true
		}
		clones.mu.Unlock()
		return cloned("acme", "site")
	}})
	id := f.browser().startBegins(t, f.agent, inVM())
	f.stoppedWithNothingLeft(t, id, "machine done, code stopped, skills waiting, agent waiting")
}

// The clone has ended and the start has not seen it yet: there is no session to stop, and the VM goes.
func TestAStopBetweenTheCloneAndTheLaunch(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady})
	s, id := f.srv.s, cloneID()
	job := cloneJob{uid: f.uid, agent: f.agent, owner: "acme", repo: "site", temporary: true, vm: true, host: f.agent}
	clone, _, _, err := s.clones.start(job)
	if err != nil {
		t.Fatal(err)
	}
	s.runClone(clone, job)
	key := startKey(f.uid, id)
	h, _, err := s.sessionStarts.add(key, heldStart{in: sessionStartInput{RequestID: id, By: "browser"}, created: time.Now(), phase: startStarting, clone: clone,
		plan: sessionPlan{agent: f.agent, host: "studio", where: "vm", job: &job, launch: terminalLaunch{Tool: "claude"}}})
	if err != nil {
		t.Fatal(err)
	}
	f.browser().stopBegins(t, id)
	s.runSessionStart(f.uid, key, clone, h)
	f.stoppedWithNothingLeft(t, id, "machine done, code done, skills stopped, agent waiting")
}

// The start is held before its clone is asked for, so a stop can come before there is a clone to end: no VM is made.
func TestAStopBeforeItsCloneHasBegun(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady, silent: true})
	b, id := f.browser(), cloneID()
	f.srv.s.clones.mu.Lock() // no clone can begin
	begin := sync.OnceFunc(f.srv.s.clones.mu.Unlock)
	t.Cleanup(begin)
	posted := make(chan int, 1)
	go func() {
		code, _, _ := b.do(t, b.cookie, "POST", startsPath, launchBody(f.agent, id, inVM()))
		posted <- code
	}()
	for deadline := time.Now().Add(5 * time.Second); !f.srv.s.startKnown(f.uid, id); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the start was never held")
		}
	}
	status, view, raw := b.stop(t, id)
	// The clone is registered, and nobody can tell it of the stop yet: it must not run until somebody has.
	f.srv.s.sessionStarts.mu.Lock()
	tell := sync.OnceFunc(f.srv.s.sessionStarts.mu.Unlock)
	t.Cleanup(tell)
	begin()
	for deadline := time.Now().Add(5 * time.Second); f.srv.s.clones.running(f.uid) == 0; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the clone was never registered")
		}
	}
	time.Sleep(50 * time.Millisecond) // for one that runs all the same to ask studio
	tell()
	if code := <-posted; code != http.StatusAccepted || status != http.StatusOK || view.State != "stopping" {
		t.Fatal(code, status, raw)
	}
	got := b.stopEnds(t, id)
	f.srv.s.sessionStarts.active.Wait()
	if said := strings.ReplaceAll(stepsOf(got), " timed", ""); got.State != "stopped" || got.Sentence != "" || said != "machine stopped, code waiting, skills waiting, agent waiting" {
		t.Fatalf("the start: %+v", got)
	}
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Fatalf("studio was asked %+v", sent)
	}
	if making, err := f.st.VMsMaking(); err != nil || len(making) != 0 {
		t.Fatalf("looked for after a restart: %+v %v", making, err)
	}
}

// A stopped start is let go of after ten minutes. A clone it left running may end after that, and starts nothing.
func TestAStoppedStartThatIsNoLongerHeldStartsNothing(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: func(caps *terminalproto.Capabilities) { caps.RepoClone = true }, clone: func() terminalproto.Body { return nil }})
	b := f.browser()
	id := b.startBegins(t, f.agent, map[string]any{"where": "machine", "repo": "acme/site", "tool": "claude"})
	f.waitHeld(t, 1)
	if status, _, raw := b.stop(t, id); status != http.StatusOK {
		t.Fatal(status, raw)
	}
	f.srv.s.sessionStarts.sweep(time.Now().Add(11 * time.Minute))
	if f.srv.s.startKnown(f.uid, id) {
		t.Fatal("it is held yet")
	}
	f.release(t, cloned("acme", "site"))
	f.srv.s.sessionStarts.active.Wait()
	if creates := f.createsSent(); len(creates) != 0 {
		t.Fatalf("a stopped start asked for %+v", creates)
	}
}

// A VM shut down with its disk kept is the person's own: a stop while it wakes starts nothing in it, and it stays, awake.
func TestAStopWhileAKeptVMWakes(t *testing.T) {
	quickLooks(t)
	f, vm, p := keptVM(t, vmAgainCaps())
	ended := len(f.ended())
	f.answering(func(terminalproto.Body) terminalproto.Body { return nil })
	b := f.browser()
	id := b.startBegins(t, vm.ID, map[string]any{"where": "machine", "tool": "claude", "dir": "/home/tester/app"})
	f.waitHeld(t, 1)
	status, view, raw := b.stop(t, id)
	if status != http.StatusOK || view.State != "stopped" || view.Sentence != "" {
		t.Fatal(status, raw)
	}
	f.connect(t, vm.ID, cloneRemoveCaps())
	f.release(t, terminalproto.VMMakeResult{})
	f.srv.s.sessionStarts.active.Wait()
	if got := b.startEnds(t, id); got.State != "stopped" || !reflect.DeepEqual(got.Steps, view.Steps) {
		t.Fatalf("once it was awake: %+v", got)
	}
	if _, err := f.st.FolderProjectFor(f.uid, p.ID); err != nil || f.vmRecord(t, vm.ID).KeptAt != 0 || len(f.ended()) != ended || len(f.createsSent()) != 0 {
		t.Fatalf("the VM %+v, its project %v, asked %+v", f.vmRecord(t, vm.ID), err, f.sentRequests())
	}
}

// A server that closes while a start stops asks for nothing more, and the start does not become a failure.
func TestAServerThatClosesWhileAStartStops(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady, refuse: func(string) terminalproto.Body { return nil }})
	id := f.browser().startBegins(t, f.agent, inVM())
	f.waitHeld(t, 1)
	f.browser().stopBegins(t, id)
	done := make(chan struct{})
	go func() { _ = f.srv.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Close waited on a start that was stopping")
	}
	if got, _ := f.srv.s.sessionStarts.get(startKey(f.uid, id)); got.phase != startStopped || len(f.ended()) != 0 || len(f.createsSent()) != 0 {
		t.Fatalf("the start: %+v, asked %+v", got, f.sentRequests())
	}
	// The VM it could not wait for is looked for once the server is back.
	if making, err := f.st.VMsMaking(); err != nil || len(making) != 1 {
		t.Fatalf("looked for: %+v %v", making, err)
	}
}

// Whether a stop is in time is decided once: either the session is asked for or the start is stopped, never both.
func TestAStopAndTheLaunchNeverBothWin(t *testing.T) {
	f := serverStarts(t, vmCloneHost{})
	starts := &f.srv.s.sessionStarts
	stops := 0
	for i := range 200 {
		id := cloneID()
		key := startKey(f.uid, id)
		if _, _, err := starts.add(key, heldStart{in: sessionStartInput{RequestID: id}, phase: startStarting}); err != nil {
			t.Fatal(err)
		}
		var launched bool
		var stopped error
		var both sync.WaitGroup
		race := []func(){
			func() { launched = starts.beginLaunch(key) },
			func() { _, stopped = f.srv.s.stopStart(f.uid, id) },
		}
		both.Go(race[i%2]) // each is the first to be ready half of the time
		both.Go(race[1-i%2])
		both.Wait()
		again := starts.beginLaunch(key)
		starts.drop(key)
		if launched == (stopped == nil) || again != launched {
			t.Fatalf("launched %v, then %v, and the stop: %v", launched, again, stopped)
		}
		if stopped == nil {
			stops++
		}
	}
	t.Logf("%d of 200 stops were in time", stops)
}

// deletesAccount has another owner delete the fixture's account.
func (f *browseAPI) deletesAccount(t *testing.T) {
	t.Helper()
	owner, err := f.st.CreateUser("starts-owner@example.test", "Owner", "owner", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.st.UpdateUserRole(f.uid, "member"); err != nil {
		t.Fatal(err)
	}
	if code, _, raw := f.browser().do(t, terminalLogin(t, f.st, owner.ID), "DELETE", "/api/v2/admin/users?id="+strconv.FormatInt(f.uid, 10), ""); code != http.StatusNoContent {
		t.Fatal(code, raw)
	}
}

// disablesAccount has another owner disable f's account, as deletesAccount deletes it.
func (f *browseAPI) disablesAccount(t *testing.T) {
	t.Helper()
	f.changesAccount(t, map[string]any{"id": f.uid, "disabled": true})
}

// changesAccount has another owner make a change to f's account.
func (f *browseAPI) changesAccount(t *testing.T, change map[string]any) {
	t.Helper()
	owner, err := f.st.CreateUser("starts-owner@example.test", "Owner", "owner", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.st.UpdateUserRole(f.uid, "member"); err != nil {
		t.Fatal(err)
	}
	if code, _, raw := f.browser().do(t, terminalLogin(t, f.st, owner.ID), "PATCH", "/api/v2/admin/users", change); code != http.StatusOK {
		t.Fatal(code, raw)
	}
}

// Once an account is disabled nothing can be asked of its machines, so what its starts hold goes before that.
func TestDisablingAnAccountStopsItsStarts(t *testing.T) {
	t.Run("one that makes a VM, which goes too", func(t *testing.T) {
		f := skillsVMFixture(t)
		b := f.browser()
		id := b.startBegins(t, f.agent, inVM())
		b.startAt(t, id, stageSkills)
		f.disablesAccount(t)
		if ended := f.ended(); !reflect.DeepEqual(ended, []terminalproto.VMEnd{{Name: f.vmAsked(t)}}) {
			t.Errorf("ended %+v", ended)
		}
		if h, _ := f.srv.s.sessionStarts.get(startKey(f.uid, id)); h.phase != startStopped {
			t.Errorf("the start is %s: %+v", h.phase, h.failure)
		}
	})
	t.Run("one that waits for an answer, in a VM of the person's own", func(t *testing.T) {
		f, vm := followsLibraryVM(t)
		id := f.browser().startBegins(t, vm.ID, inNamedVM())
		f.browser().pausesOn(t, id, "skills", "Its skills had not arrived.", "machine done, code done, skills paused, agent waiting")
		f.disablesAccount(t)
		if ended := f.ended(); len(ended) != 0 {
			t.Errorf("ended %+v", ended)
		}
		if h, _ := f.srv.s.sessionStarts.get(startKey(f.uid, id)); h.phase != startStopped {
			t.Errorf("the start is %s: %+v", h.phase, h.failure)
		}
	})
}

// A viewer may start nothing, so what an account was starting when it became one stops, and its new VM goes.
func TestMakingAnAccountAViewerStopsItsStarts(t *testing.T) {
	f := skillsVMFixture(t)
	b := f.browser()
	id := b.startBegins(t, f.agent, inVM())
	b.startAt(t, id, stageSkills)
	f.changesAccount(t, map[string]any{"id": f.uid, "role": "viewer"})
	if ended := f.ended(); !reflect.DeepEqual(ended, []terminalproto.VMEnd{{Name: f.vmAsked(t)}}) {
		t.Errorf("ended %+v", ended)
	}
	if h, _ := f.srv.s.sessionStarts.get(startKey(f.uid, id)); h.phase != startStopped {
		t.Errorf("the start is %s: %+v", h.phase, h.failure)
	}
}

// Everything that a start holds goes with its account: nobody can read it, stop it or dismiss it any more.
func TestDeletingAnAccountTakesItsStarts(t *testing.T) {
	gone := func(t *testing.T, f *browseAPI) {
		t.Helper()
		f.srv.s.sessionStarts.active.Wait()
		r := &f.srv.s.sessionStarts
		r.mu.Lock()
		defer r.mu.Unlock()
		for key, h := range r.starts {
			if strings.HasPrefix(key, startKey(f.uid, "")) {
				t.Errorf("still held: %s, %+v", h.phase, h.in)
			}
		}
	}
	t.Run("those that have ended, and images", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: takesUploads})
		f.takesImages(t)
		b := f.browser()
		goOn := f.createsWait(t, nil)
		started := b.startBegins(t, f.agent, aChat())
		b.told(t, started, "first") // which this machine's chats have no queue for
		goOn()
		b.starts(t, started, f.agent)
		f.creating(refusesTheLaunch)
		b.fails(t, b.startsWith(t, f.agent, onStudio(), "a zebra"), "folder_unavailable")
		waiting := b.attached(t, "a quokka")
		other, err := f.st.CreateUser("starts-other@example.test", "Other", "member", "hash")
		if err != nil {
			t.Fatal(err)
		}
		theirs, r := startKey(other.ID, cloneID()), &f.srv.s.sessionStarts
		if err := r.images.put(theirs, 0, "image/png", anImage("an okapi")); err != nil {
			t.Fatal(err)
		}
		if _, _, err := r.add(theirs, heldStart{phase: startFailed, ended: time.Now()}); err != nil {
			t.Fatal(err)
		}
		r.active.Done()
		f.deletesAccount(t)
		gone(t, f)
		if _, held := r.get(theirs); !held {
			t.Error("another account's start went too")
		}
		// One that was on its way comes only now.
		if err := r.images.put(startKey(f.uid, waiting), 1, "image/png", anImage("late")); err == nil {
			t.Error("an image was kept for an account that is gone")
		}
		if kept := f.imagesKept(t); len(kept) != 1 || kept[imageFile(theirs, 0)] != "an okapi" {
			t.Errorf("still kept: %v", kept)
		}
	})
	t.Run("one that makes a VM, which goes too", func(t *testing.T) {
		f := skillsVMFixture(t)
		b := f.browser()
		b.startAt(t, b.startBegins(t, f.agent, inVM()), stageSkills)
		f.deletesAccount(t)
		gone(t, f)
		if ended := f.ended(); !reflect.DeepEqual(ended, []terminalproto.VMEnd{{Name: f.vmAsked(t)}}) {
			t.Errorf("ended %+v", ended)
		}
	})
	t.Run("one that waits for an answer, in a VM of the person's own", func(t *testing.T) {
		f, vm := followsLibraryVM(t)
		id := f.browser().startBegins(t, vm.ID, inNamedVM())
		f.browser().pausesOn(t, id, "skills", "Its skills had not arrived.", "machine done, code done, skills paused, agent waiting")
		f.deletesAccount(t)
		gone(t, f)
		if ended := f.ended(); len(ended) != 0 {
			t.Errorf("ended %+v", ended)
		}
	})
	t.Run("one whose session is asked for", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{})
		f.creating(func(terminalproto.Create) terminalproto.Body { return nil })
		f.browser().startBegins(t, f.agent, onStudio())
		f.waitCreates(t, 1)
		f.deletesAccount(t) // Its machine's connection goes with the account, and the wait for an answer with that.
		gone(t, f)
	})
	t.Run("one that came as the others were stopped", func(t *testing.T) {
		f := skillsVMFixture(t)
		b := f.browser()
		b.startAt(t, b.startBegins(t, f.agent, inVM()), stageSkills)
		f.answering(func(body terminalproto.Body) terminalproto.Body {
			if _, ends := body.(terminalproto.VMEnd); ends {
				f.heldWith(t, startPaused, 10, nil)
			}
			return terminalproto.VMEndResult{}
		})
		f.deletesAccount(t)
		gone(t, f)
		f.keepsNone(t)
	})
	t.Run("with a machine and a sign-in that came as its VM was ended", func(t *testing.T) {
		f := skillsVMFixture(t)
		b := f.browser()
		b.startAt(t, b.startBegins(t, f.agent, inVM()), stageSkills)
		var late, cookie string
		f.answering(func(body terminalproto.Body) terminalproto.Body {
			if _, ends := body.(terminalproto.VMEnd); ends {
				late, cookie = f.addMachine(t, "late", browseCaps()), terminalLogin(t, f.st, f.uid)
			}
			return terminalproto.VMEndResult{}
		})
		var signedOut []string
		f.srv.s.afterSessionsEnded = func(ids []string) { signedOut = ids }
		f.deletesAccount(t)
		gone(t, f)
		if late == "" || f.srv.s.terminals.Ready(f.uid, late) {
			t.Errorf("the machine %q is still connected", late)
		}
		if !slices.Contains(signedOut, auth.HashToken(cookie)) {
			t.Errorf("the late sign-in was not cut: %v", signedOut)
		}
	})
	t.Run("not waiting for ever for a VM that will not go", func(t *testing.T) {
		wait := accountStopWait
		accountStopWait = 20 * time.Millisecond
		t.Cleanup(func() { accountStopWait = wait })
		f := skillsVMFixture(t)
		b := f.browser()
		id := b.startBegins(t, f.agent, inVM())
		b.startAt(t, id, stageSkills)
		f.answering(func(terminalproto.Body) terminalproto.Body { return nil })
		// The end is sent before the account goes: afterwards nothing is asked of its machines.
		b.stopBegins(t, id)
		waitUntil(t, "the VM's end", func() bool { return len(f.ended()) > 0 })
		began := time.Now()
		f.deletesAccount(t)
		if took := time.Since(began); took > 10*time.Second {
			t.Errorf("it took %v", took)
		}
		gone(t, f)
		if ended := f.ended(); len(ended) != 1 {
			t.Errorf("ended %+v", ended)
		}
	})
}
