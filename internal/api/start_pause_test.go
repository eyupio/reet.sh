package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const (
	noYOLOThere   = "That machine doesn't accept YOLO sessions."
	noYOLOAllowed = "An owner or admin can allow YOLO for this account in Settings."
)

// replies answers what start id asks, as its page does. A refusal's code is read into the view's.
func (f *launchAPI) replies(t *testing.T, id, pause string) (status int, view startView, raw string) {
	t.Helper()
	status, _, raw = f.do(t, f.cookie, "POST", startsPath+"/"+id+"/answer", map[string]any{"pause": pause})
	if err := json.Unmarshal([]byte(raw), &view); err != nil {
		t.Fatal(status, raw, err)
	}
	return status, view, raw
}

// pausesOn reads a start until it asks about kind.
func (f *launchAPI) pausesOn(t *testing.T, id, kind, sentence, steps string) startView {
	t.Helper()
	view := f.startEnds(t, id)
	if view.State != "paused" || view.Pause == nil || view.Pause.Kind != kind || view.Pause.Sentence != sentence {
		t.Fatalf("the start does not ask about %s: %+v, asks %+v", kind, view, view.Pause)
	}
	if !view.CanStop || view.Session != nil || view.Code != "" || view.Sentence != "" {
		t.Fatalf("the paused start: %+v", view)
	}
	if said := strings.ReplaceAll(stepsOf(view), " timed", ""); said != steps {
		t.Fatalf("its steps: %s\nwant %s", said, steps)
	}
	return view
}

// skillsLate has a new VM's skills waited for only briefly.
func skillsLate(t *testing.T) {
	t.Helper()
	old := vmSkillsWait
	vmSkillsWait = 20 * time.Millisecond
	t.Cleanup(func() { vmSkillsWait = old })
}

// guestCaps has the VMs that studio makes from now on report what change makes of a plain VM's.
func (f *browseAPI) guestCaps(t *testing.T, change func(*terminalproto.Capabilities)) {
	t.Helper()
	made := f.answer
	f.answering(func(body terminalproto.Body) terminalproto.Body {
		answer := made(body)
		if _, ok := body.(terminalproto.VMMake); ok {
			vm, guest := f.onlyVM(t), repoCloneCaps()
			change(&guest)
			f.peers[vm.ID].Close()
			f.connect(t, vm.ID, guest)
		}
		return answer
	})
}

// answersWithin gives a start's person this long to answer it.
func answersWithin(t *testing.T, wait time.Duration) {
	t.Helper()
	old := startPauseWait
	startPauseWait = wait
	t.Cleanup(func() { startPauseWait = old })
}

// pausedOnYOLO is a start with YOLO in a new VM that does not take it, which asks about that.
func pausedOnYOLO(t *testing.T) (*browseAPI, string) {
	t.Helper()
	f := serverStarts(t, vmCloneHost{caps: vmReady})
	f.browser().allowYOLO(t)
	ask := inVM()
	ask["yolo"] = true
	id := f.browser().startBegins(t, f.agent, ask)
	f.browser().pausesOn(t, id, "yolo", noYOLOThere, "machine done, code done, skills done, agent paused")
	return f, id
}

// followsLibraryVM is a VM of the person's own that has reported no skills yet, on a studio that follows the library.
func followsLibraryVM(t *testing.T) (*browseAPI, store.SyncAgent) {
	t.Helper()
	f := skillsVMFixture(t)
	vm := f.addVM(t, f.agent, "vm-1")
	if err := f.st.SetAgentSkillsProtocolFor(f.uid, vm.ID, store.CurrentSkillsProtocol); err != nil {
		t.Fatal(err)
	}
	f.connect(t, vm.ID, repoCloneCaps())
	return f, vm
}

func (f *browseAPI) reportsSkills(t *testing.T, vm store.SyncAgent) {
	t.Helper()
	if err := f.st.RecordSkillReportFor(f.uid, vm.ID, store.SkillReport{Version: "v1"}, time.Now()); err != nil {
		t.Fatal(err)
	}
}

// inNamedVM asks for Claude in a folder of a VM that is there.
func inNamedVM() map[string]any {
	return map[string]any{"where": "machine", "tool": "claude", "dir": "/home/tester/site", "prompt": launchTestPrompt}
}

func TestAVMWithoutItsSkillsWaitsForAnAnswer(t *testing.T) {
	const missing = "Its skills had not arrived."
	t.Run("a VM made for it", func(t *testing.T) {
		skillsLate(t)
		f := skillsVMFixture(t)
		b, before := f.browser(), time.Now()
		id := b.startBegins(t, f.agent, inVM())
		view := b.pausesOn(t, id, "skills", missing, "machine done, code done, skills paused, agent waiting")
		if until := time.UnixMilli(view.Pause.Until); until.Before(before.Add(2*time.Hour-time.Second)) || until.After(time.Now().Add(2*time.Hour)) {
			t.Errorf("it waits until %v, and began at %v", until, before)
		}
		_, out, raw := b.do(t, b.cookie, "GET", "/api/v2/terminal/sessions", "")
		if starts, _ := out["starts"].([]any); len(starts) != 1 || !strings.Contains(raw, `"pause":{"kind":"skills","sentence":"Its skills had not arrived.","until":`) || strings.Contains(raw, launchTestPrompt) {
			t.Errorf("the listing: %s", raw)
		}
		// They came after all: what was asked stays asked, and the answer finds them.
		f.reportsSkills(t, f.onlyVM(t))
		time.Sleep(30 * time.Millisecond)
		b.pausesOn(t, id, "skills", missing, "machine done, code done, skills paused, agent waiting")
		if creates := f.createsSent(); len(creates) != 0 {
			t.Fatalf("it started before it was answered: %+v", creates)
		}
		status, view, raw := b.replies(t, id, "skills")
		if status != http.StatusOK || view.Pause != nil || !strings.Contains(stepsOf(view), "skills done timed, agent") || view.Launch != nil {
			t.Fatal(status, raw)
		}
		if got := b.startEnds(t, id); got.State != "started" || !strings.Contains(stepsOf(got), "skills done timed, agent done") {
			t.Fatalf("once answered: %+v", got)
		}
		if creates := f.createsSent(); len(creates) != 1 {
			t.Fatalf("asked for %+v", creates)
		}
	})
	t.Run("a VM it names", func(t *testing.T) {
		f, vm := followsLibraryVM(t)
		b := f.browser()
		id := b.startBegins(t, vm.ID, inNamedVM())
		view := b.pausesOn(t, id, "skills", missing, "machine done, code done, skills paused, agent waiting")
		if strings.Contains(stepsOf(view), "timed") {
			t.Errorf("a VM that was there, with its code, says how long that took: %s", stepsOf(view))
		}
		if status, _, raw := b.replies(t, id, "skills"); status != http.StatusOK {
			t.Fatal(status, raw)
		}
		if got := b.startEnds(t, id); got.State != "started" || !strings.Contains(stepsOf(got), "skills skipped timed, agent done") || len(f.createsSent()) != 1 {
			t.Fatalf("once answered: %+v, asked for %+v", got, f.createsSent())
		}
		// With its skills there, it is a machine like any other.
		f.reportsSkills(t, vm)
		if got := b.startEnds(t, b.startBegins(t, vm.ID, inNamedVM())); got.State != "started" || stepsOf(got) != "machine done, code done, agent done" {
			t.Fatalf("with its skills there: %+v", got)
		}
	})
	t.Run("a repository cloned into a VM it names", func(t *testing.T) {
		f, vm := followsLibraryVM(t)
		id := f.browser().startBegins(t, vm.ID, map[string]any{"where": "machine", "repo": "acme/site", "tool": "claude", "prompt": launchTestPrompt})
		f.browser().pausesOn(t, id, "skills", missing, "machine done, code done, skills paused, agent waiting")
	})
	t.Run("a VM that has to wake", func(t *testing.T) {
		f, vm := followsLibraryVM(t)
		f.peers[f.agent].Close()
		f.connect(t, f.agent, vmAgainCaps())
		if err := f.st.MarkVMKept(f.uid, vm.ID, "It holds work.", 0, time.Now().UnixMilli()); err != nil {
			t.Fatal(err)
		}
		f.peers[vm.ID].Close()
		f.answering(func(terminalproto.Body) terminalproto.Body {
			f.connect(t, vm.ID, cloneRemoveCaps())
			return terminalproto.VMMakeResult{}
		})
		id := f.browser().startBegins(t, vm.ID, inNamedVM())
		f.browser().pausesOn(t, id, "skills", missing, "machine done, code done, skills paused, agent waiting")
	})
	t.Run("a VM it names whose skills came meanwhile", func(t *testing.T) {
		f, vm := followsLibraryVM(t)
		plan, err := f.srv.s.planBrowserStart(f.uid, sessionStartInput{RequestID: cloneID(), Where: "machine", By: "browser",
			Launch: terminalLaunch{AgentID: vm.ID, Title: "Agent", Cols: 80, Rows: 24, Tool: "claude", Dir: "/home/tester/site"}})
		if err != nil {
			t.Fatal(err)
		}
		f.reportsSkills(t, vm)
		id := plan.launch.RequestID
		if _, _, err := f.srv.s.hold(f.uid, heldStart{in: sessionStartInput{RequestID: id, By: "browser"}, plan: plan, created: time.Now().Add(-time.Minute)}); err != nil {
			t.Fatal(err)
		}
		// Nothing had to be waited for, so only the agent says how long it took.
		if got := f.browser().startEnds(t, id); got.State != "started" || stepsOf(got) != "machine done, code done, skills done, agent done timed" {
			t.Fatalf("the start: %+v", got)
		}
	})
	t.Run("a VM it names whose reports cannot be read", func(t *testing.T) {
		f, vm := followsLibraryVM(t)
		f.reportsSkills(t, vm)
		db, err := sql.Open("sqlite", "file:"+filepath.Join(f.st.Path(), "reet.db")+"?_pragma=busy_timeout(5000)")
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if _, err := db.Exec(`ALTER TABLE machine_skill_reports RENAME TO unreadable`); err != nil {
			t.Fatal(err)
		}
		id := f.browser().startBegins(t, vm.ID, inNamedVM())
		f.browser().pausesOn(t, id, "skills", missing, "machine done, code done, skills paused, agent waiting")
	})
	t.Run("a terminal, which uses none", func(t *testing.T) {
		f, vm := followsLibraryVM(t)
		b := f.browser()
		if got := b.startEnds(t, b.startBegins(t, vm.ID, map[string]any{"where": "machine"})); got.State != "started" || stepsOf(got) != "machine done, shell done timed" {
			t.Fatalf("the start: %+v", got)
		}
	})
}

func TestYOLOAVMWillNotTakeWaitsForAnAnswer(t *testing.T) {
	// answered has the start go on without YOLO, and checks that it is the start's own create that says so.
	answered := func(t *testing.T, f *browseAPI, id, agent string) {
		t.Helper()
		b := f.browser()
		if creates := f.createsSent(); len(creates) != 0 {
			t.Fatalf("it started before it was answered: %+v", creates)
		}
		if _, _, raw := b.do(t, b.cookie, "GET", startsPath+"/"+id, ""); !strings.Contains(raw, `"yolo":true`) {
			t.Errorf("before the answer: %s", raw)
		}
		if status, _, raw := b.replies(t, id, "yolo"); status != http.StatusOK {
			t.Fatal(status, raw)
		}
		got := b.startEnds(t, id)
		if creates := f.createsSent(); got.State != "started" || len(creates) != 1 || creates[0].Yolo || creates[0].Prompt != launchTestPrompt {
			t.Fatalf("once answered: %+v, asked for %+v", got, creates)
		}
		if got.Launch == nil || got.Launch.Yolo {
			t.Errorf("it says it was started with %+v", got.Launch)
		}
		if op, err := f.st.TerminalOperationFor(f.uid, agent, "create", id); err != nil || op.State == "failed" {
			t.Errorf("its create is not under its own id: %+v %v", op, err)
		}
	}
	t.Run("a VM that refuses it", func(t *testing.T) {
		f, id := pausedOnYOLO(t)
		answered(t, f, id, f.onlyVM(t).ID)
	})
	t.Run("the account's setting changed while the VM was made", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: vmReady, refuse: func(string) terminalproto.Body { return nil }})
		b := f.browser()
		b.allowYOLO(t)
		ask := inVM()
		ask["yolo"] = true
		id := b.startBegins(t, f.agent, ask)
		f.waitHeld(t, 1)
		if status, view, raw := b.replies(t, id, "yolo"); status != http.StatusConflict || view.Code != "pause_over" {
			t.Fatalf("answered before it was asked: %d %s", status, raw)
		}
		if err := f.st.SetSetting("terminal_allow_yolo", "0"); err != nil {
			t.Fatal(err)
		}
		vm, guest := f.addVM(t, f.agent, f.vmAsked(t)), repoCloneCaps()
		takesYOLO(&guest)
		f.connect(t, vm.ID, guest)
		f.release(t, terminalproto.VMMakeResult{})
		b.pausesOn(t, id, "yolo", noYOLOAllowed, "machine done, code done, skills done, agent paused")
		answered(t, f, id, vm.ID)
	})
	t.Run("a VM it names", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{})
		b := f.browser()
		b.allowYOLO(t)
		vm := f.addVM(t, f.agent, "vm-1")
		f.connect(t, vm.ID, repoCloneCaps())
		ask := inNamedVM()
		ask["yolo"] = true
		id := b.startBegins(t, vm.ID, ask)
		if got := stepsOf(b.pausesOn(t, id, "yolo", noYOLOThere, "machine done, code done, agent paused")); strings.Contains(got, "timed") {
			t.Errorf("a VM that was there, with its code, says how long that took: %s", got)
		}
		answered(t, f, id, vm.ID)
	})
	t.Run("a VM that has to wake", func(t *testing.T) {
		quickLooks(t)
		f, vm, _ := keptVM(t, vmAgainCaps())
		b := f.browser()
		b.allowYOLO(t)
		f.answering(func(terminalproto.Body) terminalproto.Body {
			f.connect(t, vm.ID, cloneRemoveCaps())
			return terminalproto.VMMakeResult{}
		})
		ask := inNamedVM()
		ask["dir"], ask["yolo"] = "/home/tester/app", true
		id := b.startBegins(t, vm.ID, ask)
		if got := stepsOf(b.pausesOn(t, id, "yolo", noYOLOThere, "machine done, code done, agent paused")); got != "machine done timed, code done, agent paused" {
			t.Errorf("only the VM took any time: %s", got)
		}
		answered(t, f, id, vm.ID)
	})
	// What is known at the press, and what a person cannot answer, is refused there.
	t.Run("what is refused at once", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{})
		b := f.browser()
		vm := f.addVM(t, f.agent, "vm-1")
		f.connect(t, vm.ID, repoCloneCaps())
		refused := func(name, agent, tool, code string) {
			t.Helper()
			ask := inNamedVM()
			ask["yolo"], ask["tool"] = true, tool
			if status, out, raw := b.do(t, b.cookie, "POST", startsPath, launchBody(agent, cloneID(), ask)); status < 400 || out["code"] != code {
				t.Errorf("%s: %d %s", name, status, raw)
			}
		}
		refused("a VM, with YOLO switched off for the account", vm.ID, "claude", "yolo_not_allowed")
		b.allowYOLO(t)
		refused("a VM without the agent", vm.ID, "codex", "tool_not_installed")
		refused("a machine that is no VM", f.agent, "claude", "yolo_refused")
	})
}

// Its person is asked only what an answer can settle: what the VM refuses in any case fails the start, unasked.
func TestNothingIsAskedThatNoAnswerSettles(t *testing.T) {
	failed := func(t *testing.T, f *browseAPI, id, code, sentence, steps string) {
		t.Helper()
		got := f.browser().startEnds(t, id)
		if got.State != "failed" || got.Code != code || got.Sentence != sentence || got.Pause != nil || got.CanStop {
			t.Fatalf("the start: %+v, asks %+v", got, got.Pause)
		}
		if said := strings.ReplaceAll(stepsOf(got), " timed", ""); said != steps {
			t.Fatalf("its steps: %s\nwant %s", said, steps)
		}
		f.srv.s.sessionStarts.active.Wait()
		if vm := f.onlyVM(t); len(f.createsSent()) != 0 || len(f.ended()) != 0 || vm.GoneAt != 0 {
			t.Fatalf("the VM: %+v, asked %+v", vm, f.sentRequests())
		}
	}
	// A VM whose reet is from before chats had worktrees.
	const old = "Update reet on that machine to start chats in isolated worktrees."
	noWorktrees := func(caps *terminalproto.Capabilities) { caps.ACPWorktree = false }
	chat := inVM()
	chat["tool"], chat["structured"] = "opencode", true
	t.Run("about YOLO", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: vmReady, guest: noWorktrees})
		f.browser().allowYOLO(t)
		ask := maps.Clone(chat)
		ask["yolo"] = true
		failed(t, f, f.browser().startBegins(t, f.agent, ask), "acp_worktree_unsupported", old, "machine done, code done, skills done, agent failed")
	})
	t.Run("about skills", func(t *testing.T) {
		skillsLate(t)
		f := skillsVMFixture(t)
		f.guestCaps(t, func(caps *terminalproto.Capabilities) {
			chatting(caps)
			noWorktrees(caps)
		})
		failed(t, f, f.browser().startBegins(t, f.agent, chat), "acp_worktree_unsupported", old, "machine done, code done, skills skipped, agent failed")
	})
	t.Run("about YOLO, once skills were answered", func(t *testing.T) {
		skillsLate(t)
		f := skillsVMFixture(t)
		b := f.browser()
		b.allowYOLO(t)
		ask := inVM()
		ask["yolo"] = true
		id := b.startBegins(t, f.agent, ask)
		b.pausesOn(t, id, "skills", "Its skills had not arrived.", "machine done, code done, skills paused, agent waiting")
		f.peers[f.onlyVM(t).ID].Close()
		if err := f.st.SetSetting("terminal_allow_yolo", "0"); err != nil {
			t.Fatal(err)
		}
		if status, _, raw := b.replies(t, id, "skills"); status != http.StatusOK {
			t.Fatal(status, raw)
		}
		failed(t, f, id, "machine_unavailable", "That machine is reconnecting. Try again in a moment.", "machine done, code done, skills skipped, agent failed")
	})
	t.Run("a stop that came first", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{})
		vm := f.addVM(t, f.agent, "vm-1")
		f.connect(t, vm.ID, repoCloneCaps())
		starts, key := &f.srv.s.sessionStarts, startKey(f.uid, cloneID())
		if _, _, err := starts.add(key, heldStart{phase: startStopping}); err != nil {
			t.Fatal(err)
		}
		defer starts.drop(key)
		f.srv.s.askFirst(t.Context(), f.uid, key, &terminalLaunch{AgentID: vm.ID, Tool: "claude", ProjectID: "nope"}, true)
		if h, _ := starts.get(key); h.phase != startStopping || len(h.marks) != 0 {
			t.Fatalf("the start: %s %+v %+v", h.phase, h.failure, h.marks)
		}
	})
}

// How long reet looked before it asked or gave up is not how long the code or the skills took.
func TestWhatWasThereBeforeAStartShowsNoTime(t *testing.T) {
	f := serverStarts(t, vmCloneHost{})
	b, s := f.browser(), f.srv.s
	b.allowYOLO(t)
	vm := f.addVM(t, f.agent, "vm-1")
	f.connect(t, vm.ID, repoCloneCaps())
	for _, c := range []struct {
		name, tool, project string
		yolo, unskilled     bool
		steps               string
	}{
		{"asked about YOLO", "claude", "", true, false, "machine done, code done, agent paused"},
		{"whose project is gone", "claude", "gone", false, false, "machine done, code done, agent failed timed"},
		{"without the agent", "codex", "", false, false, "machine done, code done, agent failed timed"},
		{"without the agent or skills", "codex", "", false, true, "machine done, code done, skills skipped, agent failed timed"},
	} {
		t.Run(c.name, func(t *testing.T) {
			id, since := cloneID(), time.Now().Add(-time.Minute)
			plan := sessionPlan{agent: vm.ID, host: vm.Host, where: "machine", asks: true, unskilled: c.unskilled,
				launch: terminalLaunch{AgentID: vm.ID, RequestID: id, Title: "Agent", Cols: 80, Rows: 24, Tool: c.tool, ProjectID: c.project, Dir: "/home/tester/site", Yolo: c.yolo}}
			h, _, err := s.sessionStarts.add(startKey(f.uid, id), heldStart{in: sessionStartInput{RequestID: id, By: "browser"}, plan: plan, created: since, marks: plan.there(since), phase: startStarting})
			if err != nil {
				t.Fatal(err)
			}
			go s.runSessionStart(f.uid, startKey(f.uid, id), "", h)
			if got := stepsOf(b.startEnds(t, id)); got != c.steps {
				t.Errorf("its steps: %s\nwant %s", got, c.steps)
			}
		})
	}
}

// Two tabs may answer the same question, or one may be answered twice: the next question is not theirs to answer.
func TestAnAnswerAnswersOnlyItsOwnPause(t *testing.T) {
	skillsLate(t)
	f := skillsVMFixture(t)
	b := f.browser()
	b.allowYOLO(t)
	ask := inVM()
	ask["yolo"] = true
	id := b.startBegins(t, f.agent, ask)
	over := func(pause string) {
		t.Helper()
		status, view, raw := b.replies(t, id, pause)
		if status != http.StatusConflict || view.Code != "pause_over" || !strings.Contains(raw, "That question has been answered or is no longer asked.") {
			t.Fatal(status, raw)
		}
	}
	const onSkills, onYOLO = "machine done, code done, skills paused, agent waiting", "machine done, code done, skills skipped, agent paused"
	b.pausesOn(t, id, "skills", "Its skills had not arrived.", onSkills)
	over("yolo")
	over("")
	other, err := f.st.CreateUser("answers-other@example.test", "Other", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if code, out, raw := b.do(t, terminalLogin(t, f.st, other.ID), "POST", startsPath+"/"+id+"/answer", map[string]any{"pause": "skills"}); code != http.StatusNotFound || out["code"] != "start_not_held" {
		t.Fatal(code, raw)
	}
	b.pausesOn(t, id, "skills", "Its skills had not arrived.", onSkills)
	if status, _, raw := b.replies(t, id, "skills"); status != http.StatusOK {
		t.Fatal(status, raw)
	}
	b.pausesOn(t, id, "yolo", noYOLOThere, onYOLO)
	over("skills")
	b.pausesOn(t, id, "yolo", noYOLOThere, onYOLO)
	if creates := f.createsSent(); len(creates) != 0 {
		t.Fatalf("it started before both were answered: %+v", creates)
	}
	if status, _, raw := b.replies(t, id, "yolo"); status != http.StatusOK {
		t.Fatal(status, raw)
	}
	if got := b.startEnds(t, id); got.State != "started" {
		t.Fatalf("once both were answered: %+v", got)
	}
	over("yolo")
	if creates := f.createsSent(); len(creates) != 1 || creates[0].Yolo {
		t.Fatalf("asked for %+v", creates)
	}
	if status, view, raw := b.replies(t, cloneID(), "yolo"); status != http.StatusNotFound || view.Code != "start_not_held" {
		t.Fatal(status, raw)
	}
}

// Nothing the clean-up does to a VM is done while a start in it waits for its person: not a destroy, and no work is
// brought back from it. Once nobody answered, the VM is the clean-up's as any other.
func TestAPausedStartsVMOutlivesTheCleanUp(t *testing.T) {
	for _, c := range []struct {
		name  string
		ask   func(*browseAPI) map[string]any
		clone terminalproto.RepoCloneState
		end   terminalproto.VMEnd // what studio is asked once nobody answered, but for the name
	}{
		{"a clone with nothing in it to lose", func(*browseAPI) map[string]any { return inVM() }, cleanClone(), terminalproto.VMEnd{}},
		{"a clone that holds work", func(*browseAPI) map[string]any { return inVM() }, unpushedClone(), terminalproto.VMEnd{}},
		{"a copied folder", func(f *browseAPI) map[string]any {
			return map[string]any{"where": "vm", "projectId": f.savedLike(t, "").ID, "from": "folder", "tool": "claude", "prompt": launchTestPrompt}
		}, terminalproto.RepoCloneState{}, terminalproto.VMEnd{Bring: &terminalproto.VMBring{Dir: browseTestHome + "/site"}}},
	} {
		sweeps := func(f *browseAPI) {
			for _, after := range []time.Duration{0, temporaryGrace, 2 * temporaryGrace} { // the last is an hour and a half on
				f.srv.s.sweepTemporaryProjects(later().Add(after))
			}
			f.srv.s.sweepUnfinishedVMs(time.Now().Add(vmMakingWait + time.Minute))
		}
		begins := func(t *testing.T) (*browseAPI, string) {
			f := serverStarts(t, vmCloneHost{caps: copying, guest: func(caps *terminalproto.Capabilities) { caps.RepoCloneRemove = true }})
			made := f.answer
			f.answering(func(body terminalproto.Body) terminalproto.Body {
				if _, ok := body.(terminalproto.RepoCloneStatus); ok {
					return c.clone
				}
				return made(body)
			})
			f.browser().allowYOLO(t)
			ask := c.ask(f)
			ask["yolo"] = true
			return f, f.browser().startBegins(t, f.agent, ask)
		}
		t.Run(c.name+", while it waits", func(t *testing.T) {
			f, id := begins(t)
			if view := f.browser().startEnds(t, id); view.State != "paused" {
				t.Fatalf("the start: %+v", view)
			}
			sweeps(f)
			if ended := f.ended(); len(ended) != 0 {
				t.Fatalf("studio was asked %+v", ended)
			}
			if status, _, raw := f.browser().replies(t, id, "yolo"); status != http.StatusOK {
				t.Fatal(status, raw)
			}
			if got := f.browser().startEnds(t, id); got.State != "started" {
				t.Fatalf("once answered: %+v", got)
			}
		})
		t.Run(c.name+", once nobody answered", func(t *testing.T) {
			answersWithin(t, time.Millisecond)
			f, id := begins(t)
			f.srv.s.sessionStarts.active.Wait()
			if view := f.browser().startEnds(t, id); view.State != "failed" {
				t.Fatalf("the start: %+v", view)
			}
			sweeps(f)
			want := c.end
			want.Name = f.vmAsked(t)
			if ended := f.ended(); len(ended) == 0 || !reflect.DeepEqual(ended[0], want) {
				t.Fatalf("studio was asked %+v, not %+v", ended, want)
			}
		})
	}
	t.Run("a VM it names", func(t *testing.T) {
		f, vm, _ := vmWithProject(t, cleanClone(), terminalproto.VMEndResult{})
		f.browser().allowYOLO(t)
		ask := inNamedVM()
		ask["dir"], ask["yolo"] = siteCloneDir, true
		id := f.browser().startBegins(t, vm.ID, ask)
		f.browser().pausesOn(t, id, "yolo", noYOLOThere, "machine done, code done, agent paused")
		f.srv.s.sweepTemporaryProjects(later())
		f.srv.s.sweepTemporaryProjects(later().Add(time5))
		if ended := f.ended(); len(ended) != 0 {
			t.Fatalf("studio was asked %+v", ended)
		}
	})
}

func TestAPauseNobodyAnswersBecomesAFailure(t *testing.T) {
	skillsLate(t)
	answersWithin(t, 10*time.Millisecond)
	f := skillsVMFixture(t)
	b := f.browser()
	id := b.startBegins(t, f.agent, inVM())
	f.srv.s.sessionStarts.active.Wait()
	got := b.startEnds(t, id)
	if got.State != "failed" || got.Code != "pause_expired" || got.Sentence != "Nobody answered within two hours, so nothing was started." || got.Pause != nil || got.CanStop {
		t.Fatalf("the start: %+v", got)
	}
	if said := strings.ReplaceAll(stepsOf(got), " timed", ""); said != "machine done, code done, skills failed, agent waiting" {
		t.Fatalf("its steps: %s", said)
	}
	if status, view, raw := b.replies(t, id, "skills"); status != http.StatusConflict || view.Code != "pause_over" {
		t.Fatal(status, raw)
	}
	if status, view, raw := b.stop(t, id); status != http.StatusConflict || view.Code != "start_ended" {
		t.Fatal(status, raw)
	}
	// The VM stays, to try again in.
	if vm := f.onlyVM(t); len(f.ended()) != 0 || got.VM == nil || got.VM.AgentID != vm.ID || len(f.createsSent()) != 0 {
		t.Fatalf("asked %+v, the start %+v", f.sentRequests(), got)
	}
}

func TestStopDuringAPauseRemovesTheVM(t *testing.T) {
	t.Run("asking about skills", func(t *testing.T) {
		skillsLate(t)
		f := skillsVMFixture(t)
		id := f.browser().startBegins(t, f.agent, inVM())
		f.browser().pausesOn(t, id, "skills", "Its skills had not arrived.", "machine done, code done, skills paused, agent waiting")
		f.browser().stopBegins(t, id)
		f.stoppedWithNothingLeft(t, id, "machine done, code done, skills stopped, agent waiting")
		if status, view, raw := f.browser().replies(t, id, "skills"); status != http.StatusConflict || view.Code != "pause_over" {
			t.Fatal(status, raw)
		}
	})
	t.Run("asking about YOLO", func(t *testing.T) {
		f, id := pausedOnYOLO(t)
		f.browser().stopBegins(t, id)
		f.stoppedWithNothingLeft(t, id, "machine done, code done, skills done, agent stopped")
	})
	// A VM the start did not make is the person's, and stays.
	named := func(t *testing.T, more map[string]any, sentence string, meanwhile func(*browseAPI)) {
		t.Helper()
		f := serverStarts(t, vmCloneHost{})
		b := f.browser()
		b.allowYOLO(t)
		vm := f.addVM(t, f.agent, "vm-1")
		f.connect(t, vm.ID, repoCloneCaps())
		ask := map[string]any{"where": "machine", "tool": "claude", "yolo": true}
		for k, v := range more {
			ask[k] = v
		}
		id := b.startBegins(t, vm.ID, ask)
		b.pausesOn(t, id, "yolo", noYOLOThere, "machine done, code done, agent paused")
		meanwhile(f)
		if status, view, raw := b.stop(t, id); status != http.StatusOK || view.State != "stopped" || view.Sentence != sentence || view.Pause != nil || view.CanStop {
			t.Fatal(status, raw)
		}
		f.srv.s.sessionStarts.active.Wait()
		if left := f.enrolled(t); !reflect.DeepEqual(left, []string{"studio", vm.Host}) || len(f.ended()) != 0 || len(f.createsSent()) != 0 {
			t.Fatalf("enrolled: %v, asked %+v", left, f.sentRequests())
		}
	}
	t.Run("in a VM it names", func(t *testing.T) {
		named(t, map[string]any{"dir": "/home/tester/site"}, "", func(*browseAPI) {})
	})
	t.Run("in a VM it names, once a repository was cloned there", func(t *testing.T) {
		named(t, map[string]any{"repo": "acme/site"}, "The clone of acme/site stays on vm-1.studio. reet removes it once it has been unused for a while.", func(f *browseAPI) {
			// The clone is let go of after ten minutes, and the question stands for two hours.
			f.srv.s.clones.mu.Lock()
			f.srv.s.clones.now = func() time.Time { return time.Now().Add(cloneKept + time.Minute) }
			f.srv.s.clones.mu.Unlock()
		})
	})
	t.Run("in a VM it names, once the project cloned there was removed", func(t *testing.T) {
		named(t, map[string]any{"repo": "acme/site"}, "", func(f *browseAPI) {
			projects, err := f.st.ListFolderProjectsFor(f.uid)
			if err != nil || len(projects) != 1 {
				t.Fatal(projects, err)
			}
			if err := f.st.DeleteFolderProjectFor(f.uid, projects[0].ID, projects[0].Version); err != nil {
				t.Fatal(err)
			}
		})
	})
}

func TestAVMDestroyedWhileItsStartWaits(t *testing.T) {
	destroyed := func(t *testing.T) (*browseAPI, string) {
		t.Helper()
		f, id := pausedOnYOLO(t)
		if code, out := f.destroy(t, f.onlyVM(t).ID); code != http.StatusOK {
			t.Fatal(code, out)
		}
		return f, id
	}
	t.Run("then answered", func(t *testing.T) {
		f, id := destroyed(t)
		if status, _, raw := f.browser().replies(t, id, "yolo"); status != http.StatusOK {
			t.Fatal(status, raw)
		}
		got := f.browser().startEnds(t, id)
		if got.State != "failed" || got.Code != "project_not_found" || len(f.createsSent()) != 0 { // its project went with it
			t.Fatalf("the start: %+v, asked for %+v", got, f.createsSent())
		}
	})
	t.Run("then stopped", func(t *testing.T) {
		f, id := destroyed(t)
		f.browser().stopBegins(t, id)
		got := f.browser().stopEnds(t, id)
		if got.State != "stopped" || got.Sentence != "" || len(f.ended()) != 1 || len(f.createsSent()) != 0 {
			t.Fatalf("the start: %+v, asked %+v", got, f.sentRequests())
		}
	})
}

func TestAStartFromMCPNeverPauses(t *testing.T) {
	skillsLate(t)
	f := skillsVMFixture(t)
	f.peers[f.agent].Close()
	caps := vmCloneCaps()
	vmReady(&caps)
	f.connect(t, f.agent, caps)
	f.guestCaps(t, chatting)
	for _, by := range []string{"mcp", "gaffer", "machine"} {
		in := sessionStartInput{RequestID: cloneID(), Machine: f.agent, Repo: "acme/site", Where: "vm", Tool: "opencode", Prompt: "Hi", By: by,
			Launch: terminalLaunch{Yolo: true}}
		got := f.startAndWait(t, in)
		if view := f.browser().startEnds(t, in.RequestID); got.State != "started" || view.State != "started" || !strings.Contains(stepsOf(view), "skills skipped") {
			t.Fatalf("%s: %+v, on its page %+v", by, got, view)
		}
		if status, view, raw := f.browser().replies(t, in.RequestID, "skills"); status != http.StatusConflict || view.Code != "pause_over" {
			t.Fatal(status, raw)
		}
		if err := f.st.MarkVMGone(f.uid, f.onlyVM(t).ID); err != nil { // so that the next is again the only one
			t.Fatal(err)
		}
	}
}

func TestAVMWithoutTheAgentIsKept(t *testing.T) {
	failed := func(t *testing.T, f *browseAPI, id, missing, steps string) {
		t.Helper()
		got := f.browser().startEnds(t, id)
		if got.State != "failed" || got.Code != "tool_not_installed" || got.Field != "tool" || got.Sentence != "The microVM is ready, but it has no "+missing+"." || got.CanStop {
			t.Fatalf("the start: %+v, asks %+v", got, got.Pause)
		}
		if said := strings.ReplaceAll(stepsOf(got), " timed", ""); said != steps {
			t.Fatalf("its steps: %s\nwant %s", said, steps)
		}
		f.srv.s.sessionStarts.active.Wait()
		if creates := f.createsSent(); len(creates) != 0 {
			t.Fatalf("asked for %+v", creates)
		}
	}
	// Neither its skills nor YOLO are asked about, as no answer would help. A chat is told the same as a terminal.
	for tool, structured := range map[string]bool{"codex": false, "opencode": true} {
		t.Run(fmt.Sprintf("a VM made for it, a chat %v", structured), func(t *testing.T) {
			skillsLate(t)
			f := skillsVMFixture(t)
			f.browser().allowYOLO(t)
			ask := inVM()
			ask["tool"], ask["yolo"], ask["structured"] = tool, true, structured
			failed(t, f, f.browser().startBegins(t, f.agent, ask), terminalproto.ToolName(tool), "machine done, code done, skills skipped, agent failed")
			if vm := f.onlyVM(t); len(f.ended()) != 0 || vm.GoneAt != 0 {
				t.Fatalf("the VM: %+v, asked %+v", vm, f.sentRequests())
			}
		})
	}
	t.Run("a stop that came first", func(t *testing.T) {
		f := skillsVMFixture(t)
		ask := inVM()
		ask["tool"] = "codex"
		id := f.browser().startBegins(t, f.agent, ask)
		f.browser().startAt(t, id, stageSkills)
		f.browser().stopBegins(t, id)
		f.stoppedWithNothingLeft(t, id, "machine done, code done, skills stopped, agent waiting")
	})
	// What cannot be read is not said to be missing: the create says what is wrong.
	t.Run("a VM whose agents cannot be read", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{})
		starts, key := &f.srv.s.sessionStarts, startKey(f.uid, cloneID())
		if _, _, err := starts.add(key, heldStart{phase: startStarting}); err != nil {
			t.Fatal(err)
		}
		defer starts.drop(key)
		f.srv.s.askFirst(t.Context(), f.uid, key, &terminalLaunch{AgentID: "nope", Tool: "claude"}, false)
		if h, _ := starts.get(key); h.phase != startStarting {
			t.Fatalf("the start: %s %+v", h.phase, h.failure)
		}
	})
	t.Run("a VM that has to wake", func(t *testing.T) {
		quickLooks(t)
		f, vm, _ := keptVM(t, vmAgainCaps())
		ended := len(f.ended())
		f.answering(func(terminalproto.Body) terminalproto.Body {
			f.connect(t, vm.ID, cloneRemoveCaps())
			return terminalproto.VMMakeResult{}
		})
		ask := inNamedVM()
		ask["dir"], ask["tool"] = "/home/tester/app", "codex"
		failed(t, f, f.browser().startBegins(t, vm.ID, ask), "Codex", "machine done, code done, agent failed")
		if len(f.ended()) != ended {
			t.Fatalf("asked %+v", f.sentRequests())
		}
	})
}

// A server that closes does not wait two hours for an answer, and leaves the VM to the clean-up of the next.
func TestAServerThatClosesEndsAPause(t *testing.T) {
	f, id := pausedOnYOLO(t)
	done := make(chan struct{})
	go func() { _ = f.srv.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Close waited for an answer")
	}
	got, _ := f.srv.s.sessionStarts.get(startKey(f.uid, id))
	if got.phase != startFailed || got.failure.Sentence != "reet is shutting down." || got.pause != nil || len(f.ended()) != 0 || len(f.createsSent()) != 0 {
		t.Fatalf("the start: %+v, asked %+v", got, f.sentRequests())
	}
}

// An answer, a stop, the time running out and the server closing may all come at once: one of them decides, and the
// others are told so.
func TestOneThingEndsAPause(t *testing.T) {
	f := serverStarts(t, vmCloneHost{})
	s := f.srv.s
	answersWithin(t, time.Hour)
	won := map[string]int{}
	for i := range 600 {
		closing, stopping, plan, stop := i%2 == 0, i%3 == 0, sessionPlan{}, startStopped
		if i%5 == 0 { // It made a VM, which its runner has yet to see to when it is stopped.
			plan.job, stop = &cloneJob{vm: true}, startStopping
		}
		startPauseWait = time.Hour
		if !closing {
			startPauseWait = 50 * time.Microsecond
		}
		id := cloneID()
		key := startKey(f.uid, id)
		if _, _, err := s.sessionStarts.add(key, heldStart{in: sessionStartInput{RequestID: id}, plan: plan, phase: startStarting}); err != nil {
			t.Fatal(err)
		}
		s.sessionStarts.active.Done() // The server's close must not wait for it when this test fails.
		ctx, closeServer := context.WithCancel(t.Context())
		var goesOn bool
		var answered, stopped error
		var runner, all sync.WaitGroup
		runner.Go(func() { goesOn = s.pauseStart(ctx, f.uid, key, "yolo", noYOLOThere) })
		for deadline := time.Now().Add(5 * time.Second); ; {
			if h, _ := s.sessionStarts.get(key); h.phase != startStarting {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("it never asked")
			}
		}
		all.Go(func() { _, answered = s.answerStart(f.uid, id, "yolo") })
		if closing {
			all.Go(closeServer)
		}
		if stopping {
			all.Go(func() { _, stopped = s.stopStart(f.uid, id) })
		}
		all.Wait()
		runner.Wait()
		closeServer()
		h, _ := s.sessionStarts.get(key)
		begins := s.sessionStarts.beginLaunch(key)
		s.sessionStarts.update(key, func(h *heldStart) { h.phase = startStopped }) // the account may have only so many
		won[h.phase]++
		switch {
		case h.pause != nil:
			t.Fatalf("it still asks %+v", h.pause)
		case stopping && stopped == nil: // it may have stopped what an answer had just let go on
			if h.phase != stop || begins || goesOn && answered != nil {
				t.Fatalf("stopped: %s, goes on %v, begins %v, the answer: %v", h.phase, goesOn, begins, answered)
			}
		case answered == nil:
			if h.phase != startStarting || !goesOn {
				t.Fatalf("answered: %s, goes on %v, failed with %+v, the stop: %v", h.phase, goesOn, h.failure, stopped)
			}
		case h.phase != startFailed || goesOn || h.failure.Sentence == "":
			t.Fatalf("nobody answered: %s, goes on %v, failed with %+v", h.phase, goesOn, h.failure)
		}
	}
	t.Logf("how they ended: %v", won)
}
