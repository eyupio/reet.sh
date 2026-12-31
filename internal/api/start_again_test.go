package api

import (
	"database/sql"
	"encoding/json"
	"maps"
	"net/http"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const cannotRetry = "This start can't be tried again."

// again tries start id again under the request id next, as its page does. A refusal's code is read into the view's, and
// what it says into the view's sentence.
func (f *launchAPI) again(t *testing.T, id, next, from string) (status int, view startView, raw string) {
	t.Helper()
	body := map[string]any{"requestId": next}
	if from != "" {
		body["from"] = from
	}
	status, out, raw := f.do(t, f.cookie, "POST", startsPath+"/"+id+"/retry", body)
	if err := json.Unmarshal([]byte(raw), &view); err != nil {
		t.Fatal(status, raw, err)
	}
	if status >= 400 {
		view.Sentence, _ = out["error"].(string)
	}
	return status, view, raw
}

// triedAgain tries start id again, which must be taken and take its place, and returns the new start's request id.
func (f *launchAPI) triedAgain(t *testing.T, id, from string) string {
	t.Helper()
	next := cloneID()
	status, view, raw := f.again(t, id, next, from)
	if status != http.StatusAccepted || view.RequestID != next || view.State != "starting" || view.Launch != nil {
		t.Fatalf("the retry: %d %s", status, raw)
	}
	if f.srv.s.startKnown(f.uid, id) {
		t.Fatal("the start that was tried again is still held")
	}
	return next
}

// cannotBeTriedAgain checks that start id is refused another try, and is left as it was.
func (f *launchAPI) cannotBeTriedAgain(t *testing.T, id, from string) {
	t.Helper()
	next := cloneID()
	if status, view, raw := f.again(t, id, next, from); status != http.StatusConflict || view.Code != "retry_unavailable" || view.Sentence != cannotRetry {
		t.Fatalf("the retry: %d %s", status, raw)
	}
	if !f.srv.s.startKnown(f.uid, id) || f.srv.s.startKnown(f.uid, next) {
		t.Fatal("a refused retry changed what is held")
	}
}

// fails reads start id until it has failed with code, as one that can be tried again.
func (f *launchAPI) fails(t *testing.T, id, code string) startView {
	t.Helper()
	got := f.startEnds(t, id)
	if got.State != "failed" || got.Code != code || !got.CanRetry {
		t.Fatalf("the start did not fail with %q: %+v", code, got)
	}
	return got
}

// neverHears reads start id until it has failed without knowing what became of its session, and checks that it says so.
func (f *launchAPI) neverHears(t *testing.T, id string) startView {
	t.Helper()
	got := f.fails(t, id, "machine_unavailable")
	if !got.Uncertain || got.Sentence != "That machine did not say in time what became of the session, so reet does not know whether it runs. Try again finds out." {
		t.Fatalf("the start: %+v", got)
	}
	return got
}

// starts reads start id until it has started on agent.
func (f *launchAPI) starts(t *testing.T, id, agent string) startView {
	t.Helper()
	got := f.startEnds(t, id)
	if got.State != "started" || got.Session == nil || got.Session.AgentID != agent || got.CanRetry || got.Uncertain {
		t.Fatalf("the start: %+v", got)
	}
	return got
}

// creating has the machines answer a create as answer does, or run it at once for nil.
func (f *browseAPI) creating(answer func(terminalproto.Create) terminalproto.Body) {
	f.mu.Lock()
	f.create = answer
	f.mu.Unlock()
}

func refusesTheLaunch(terminalproto.Create) terminalproto.Body {
	return terminalproto.Result{Code: terminalproto.LaunchFailed}
}

// launchedAs is what a start was asked with, under another request id.
func launchedAs(view startView, id string) terminalLaunch {
	launch := *view.Launch
	launch.RequestID = id
	return launch
}

func TestTryAgainUsesTheVMThatIsThere(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady})
	b := f.browser()
	f.creating(refusesTheLaunch)
	id := b.startBegins(t, f.agent, inVM())
	first := b.fails(t, id, "folder_unavailable")
	vm := f.onlyVM(t)
	// The clone is let go of after ten minutes, long before the start is.
	f.srv.s.clones.mu.Lock()
	f.srv.s.clones.now = func() time.Time { return time.Now().Add(cloneKept + time.Minute) }
	f.srv.s.clones.mu.Unlock()
	// A second try keeps to it as the first does.
	id = b.triedAgain(t, id, "")
	b.fails(t, id, "folder_unavailable")
	f.creating(nil)
	next := cloneID()
	if status, view, raw := b.again(t, id, next, ""); status != http.StatusAccepted || stepsOf(view) != "machine done, code done, skills done, agent running" {
		t.Fatal(status, raw)
	}
	id = next
	got := b.starts(t, id, vm.ID)
	if steps := stepsOf(got); !strings.HasPrefix(steps, "machine done, code done, skills done, agent done") {
		t.Errorf("its steps: %s", steps)
	}
	if got.Where != "vm" || got.From != "github" || got.Repo != "acme/site" || got.Machine != first.Machine || got.VM == nil || *got.VM != *first.VM ||
		got.ProjectID != first.ProjectID || got.ProjectID == "" || got.VMRemade || got.Title != first.Title || !reflect.DeepEqual(*got.Launch, launchedAs(first, id)) {
		t.Errorf("the start: %+v\nfirst it was %+v", got, first)
	}
	if h, _ := f.srv.s.sessionStarts.get(startKey(f.uid, id)); h.session["machine"] != vm.Host {
		t.Errorf("its session: %+v", h.session)
	}
	if makes, clones := f.vmMakesSent(), f.clonesSent(); len(makes) != 1 || len(clones) != 1 {
		t.Errorf("studio was asked for %+v and the VMs to clone %+v", makes, clones)
	}
	creates := f.createsSent()
	if len(creates) != 3 || creates[2].Dir != browseTestHome+"/reet/repos/acme/site" || creates[2].Prompt != launchTestPrompt || creates[2].Worktree != worktreeRunToken(id) {
		t.Errorf("asked for %+v", creates)
	}
}

// Code that is in place on the machine itself, or in a VM the person named, is used as well.
func TestTryAgainUsesTheCloneThatIsThere(t *testing.T) {
	for name, inside := range map[string]bool{"on the machine itself": false, "in a VM it names": true} {
		t.Run(name, func(t *testing.T) {
			f := serverStarts(t, vmCloneHost{caps: func(caps *terminalproto.Capabilities) { caps.RepoClone = true }})
			b, agent, steps := f.browser(), f.agent, "machine done, code done, agent done"
			if inside {
				vm := f.addVM(t, f.agent, "vm-1")
				f.connect(t, vm.ID, repoCloneCaps())
				agent = vm.ID
			}
			f.creating(refusesTheLaunch)
			id := b.startBegins(t, agent, map[string]any{"where": "machine", "repo": "acme/site", "tool": "claude"})
			first := b.fails(t, id, "folder_unavailable")
			f.creating(nil)
			got := b.starts(t, b.triedAgain(t, id, ""), agent)
			if !strings.HasPrefix(stepsOf(got), steps) || got.Where != "machine" || got.Repo != "acme/site" || got.Machine != first.Machine || got.VM != nil || got.ProjectID != first.ProjectID {
				t.Errorf("the start: %+v\nfirst it was %+v", got, first)
			}
			if clones := f.clonesSent(); len(clones) != 1 {
				t.Errorf("asked to clone %+v", clones)
			}
		})
	}
}

// A start that failed before its create was recorded has nothing to be unsure of, and what made it fail is refused at the
// press until it is put right.
func TestTryAgainOnceTheVMCanOpenATerminal(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady})
	b := f.browser()
	id := b.startBegins(t, f.agent, map[string]any{"where": "vm", "repo": "acme/site"})
	first := b.fails(t, id, "shell_dir_unsupported")
	if sent := f.createsSent(); first.Uncertain || len(sent) != 0 {
		t.Fatalf("the start: %+v, asked for %+v", first, sent)
	}
	next := cloneID()
	if status, view, raw := b.again(t, id, next, ""); status != http.StatusConflict || view.Code != first.Code || view.Sentence != first.Sentence || f.srv.s.startKnown(f.uid, next) {
		t.Fatal(status, raw)
	}
	vm, newer := f.onlyVM(t), repoCloneCaps()
	newer.ShellDir = true
	f.connect(t, vm.ID, newer)
	got := b.starts(t, b.triedAgain(t, id, ""), vm.ID)
	if steps := stepsOf(got); !strings.HasPrefix(steps, "machine done, code done, shell done") || len(f.vmMakesSent()) != 1 {
		t.Fatalf("its steps: %s, studio was asked for %+v", steps, f.vmMakesSent())
	}
}

// The VM made for it was shut down with its disk kept: it is started again, and the Machine step is the wait for it.
func TestTryAgainWakesTheVMThatWasKept(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: func(caps *terminalproto.Capabilities) { vmReady(caps); caps.VMAgain = true }})
	b := f.browser()
	f.creating(refusesTheLaunch)
	id := b.startBegins(t, f.agent, inVM())
	b.fails(t, id, "folder_unavailable")
	vm := f.onlyVM(t)
	f.peers[vm.ID].Close()
	if err := f.st.MarkVMKept(f.uid, vm.ID, vmKeptBecause, 1<<30, time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	f.creating(nil)
	f.answering(func(terminalproto.Body) terminalproto.Body { return nil })
	id = b.triedAgain(t, id, "")
	f.waitHeld(t, 1)
	time.Sleep(5 * time.Millisecond) // so that the step's end is not its beginning
	f.connect(t, vm.ID, repoCloneCaps())
	f.release(t, terminalproto.VMMakeResult{})
	got := b.starts(t, id, vm.ID)
	if steps := stepsOf(got); !strings.HasPrefix(steps, "machine done timed, code done, skills done, agent done") {
		t.Errorf("its steps: %s", steps)
	}
	if makes := f.vmMakesSent(); len(makes) != 2 || !makes[1].Again {
		t.Errorf("studio was asked for %+v", makes)
	}
}

func TestTryAgainAfterTheVMWentMakesANewOne(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady})
	b := f.browser()
	f.creating(refusesTheLaunch)
	id := b.startBegins(t, f.agent, inVM())
	b.fails(t, id, "folder_unavailable")
	gone := f.onlyVM(t)
	if code, out := f.destroy(t, gone.ID); code != http.StatusOK {
		t.Fatal(code, out)
	}
	next := cloneID()
	// Until it has a VM of its own it names none, and least of all the one that went.
	status, view, raw := b.again(t, id, next, "")
	if status != http.StatusAccepted || !view.VMRemade || view.VM != nil || view.ProjectID != "" {
		t.Fatal(status, raw)
	}
	id = next
	got := b.fails(t, id, "folder_unavailable")
	if !got.VMRemade || got.VM == nil || got.VM.AgentID == gone.ID || got.Repo != "acme/site" || len(f.vmMakesSent()) != 2 {
		t.Fatalf("the start: %+v, studio was asked for %+v", got, f.vmMakesSent())
	}
	// That one is there, so the next try makes none and says so.
	f.creating(nil)
	if again := b.starts(t, b.triedAgain(t, id, ""), got.VM.AgentID); again.VMRemade || len(f.vmMakesSent()) != 2 {
		t.Fatalf("the start: %+v, studio was asked for %+v", again, f.vmMakesSent())
	}
}

// Its project there was removed by hand, so there is nothing to start in. The VM itself has not gone, and none is said to.
func TestTryAgainWhenTheProjectWasRemoved(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady})
	b := f.browser()
	f.creating(refusesTheLaunch)
	id := b.startBegins(t, f.agent, inVM())
	first := b.fails(t, id, "folder_unavailable")
	p, err := f.st.FolderProjectFor(f.uid, first.ProjectID)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.st.DeleteFolderProjectFor(f.uid, p.ID, p.Version); err != nil {
		t.Fatal(err)
	}
	f.creating(nil)
	// While the account's machines cannot be read, the VM is not called gone.
	db, err := sql.Open("sqlite", "file:"+filepath.Join(f.st.Path(), "reet.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	keptBytes := func(to string) {
		t.Helper()
		if _, err := db.Exec(`UPDATE sync_agents SET kept_bytes=? WHERE id=?`, to, first.VM.AgentID); err != nil {
			t.Fatal(err)
		}
	}
	keptBytes("torn")
	old, _ := f.srv.s.sessionStarts.get(startKey(f.uid, id))
	if h, err := f.srv.s.planRetry(f.uid, &old, cloneID(), ""); err == nil || h.vmRemade {
		t.Fatalf("it is planned as %+v %v", h, err)
	}
	keptBytes("0")
	got := b.startEnds(t, b.triedAgain(t, id, ""))
	if got.State != "started" || got.VMRemade || got.Session.AgentID == first.VM.AgentID || len(f.vmMakesSent()) != 2 {
		t.Fatalf("the start: %+v, studio was asked for %+v", got, f.vmMakesSent())
	}
}

// One that failed before there was a VM has nothing to use again, and lost nothing either.
func TestTryAgainWhenNoVMWasMade(t *testing.T) {
	refused := true
	var f *browseAPI
	f = serverStarts(t, vmCloneHost{caps: vmReady, refuse: func(name string) terminalproto.Body {
		if refused {
			return terminalproto.VMMakeResult{Reason: terminalproto.VMMakeFailed, Detail: "No space left."}
		}
		f.connect(t, f.addVM(t, f.agent, name).ID, repoCloneCaps())
		return terminalproto.VMMakeResult{}
	}})
	b := f.browser()
	id := b.startBegins(t, f.agent, inVM())
	b.fails(t, id, "vm_failed")
	refused = false
	id = b.triedAgain(t, id, "")
	if got := b.startEnds(t, id); got.State != "started" || got.VMRemade || got.VM == nil || got.VM.AgentID != f.onlyVM(t).ID || len(f.vmMakesSent()) != 2 {
		t.Fatalf("the start: %+v, studio was asked for %+v", got, f.vmMakesSent())
	}
}

// waitCreates waits until n creates have reached a machine.
func (f *browseAPI) waitCreates(t *testing.T, n int) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); len(f.createsSent()) < n; time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%d of %d creates reached a machine", len(f.createsSent()), n)
		}
	}
}

// Whatever became of the create, there is one agent in the end: the machine is asked about the create it was sent, and
// for another only once it has said that the first came to nothing.
func TestTryAgainAfterALostReplyKeepsOneAgent(t *testing.T) {
	const over = "The session that was asked for before is not running. Try again starts a new one."
	for _, place := range []struct {
		name string
		ask  func() map[string]any
		vm   bool
	}{
		{"in a VM made for it", inVM, true},
		{"on the machine itself", func() map[string]any {
			return map[string]any{"where": "machine", "tool": "claude", "dir": "/home/tester/site", "prompt": launchTestPrompt}
		}, false},
	} {
		// lost is a start whose create reached its machine, agent, and whose reply went with the connection.
		lost := func(t *testing.T) (f *browseAPI, b *launchAPI, id, agent string) {
			t.Helper()
			f = serverStarts(t, vmCloneHost{caps: vmReady})
			b, agent = f.browser(), f.agent
			f.creating(func(terminalproto.Create) terminalproto.Body { return nil })
			id = b.startBegins(t, f.agent, place.ask())
			f.waitCreates(t, 1)
			if place.vm {
				agent = f.onlyVM(t).ID
			}
			f.peers[agent].Close()
			b.neverHears(t, id)
			f.creating(nil)
			return f, b, id, agent
		}
		session := func(t *testing.T, f *browseAPI) store.TerminalSession {
			t.Helper()
			sessions, err := f.st.TerminalSessionsFor(f.uid)
			if err != nil || len(sessions) != 1 {
				t.Fatal(sessions, err)
			}
			return sessions[0]
		}
		back := func(t *testing.T, f *browseAPI, agent string, running ...terminalproto.SessionSnapshot) {
			t.Helper()
			f.mu.Lock()
			f.alive = running
			f.mu.Unlock()
			f.connect(t, agent, repoCloneCaps())
		}
		oneAgent := func(t *testing.T, f *browseAPI, got startView, creates int) {
			t.Helper()
			if one := session(t, f); got.Session.ID != one.ID || one.State != terminalproto.Running {
				t.Errorf("the session %+v, the start %+v", one, got.Session)
			}
			if sent := f.createsSent(); len(sent) != creates {
				t.Errorf("asked for %+v", sent)
			}
			if makes := f.vmMakesSent(); place.vm && len(makes) != 1 || !place.vm && len(makes) != 0 {
				t.Errorf("studio was asked for %+v", makes)
			}
		}
		t.Run(place.name+", which started the agent", func(t *testing.T) {
			f, b, id, agent := lost(t)
			first := b.startEnds(t, id)
			back(t, f, agent, terminalproto.SessionSnapshot{ID: session(t, f).ID, Title: "Agent", State: terminalproto.Running})
			next := cloneID()
			// Its agent may be running, so no stop could be in time.
			if status, view, raw := b.again(t, id, next, ""); status != http.StatusAccepted || view.CanStop {
				t.Fatal(status, raw)
			}
			id = next
			got := b.starts(t, id, agent)
			oneAgent(t, f, got, 1)
			if steps := strings.TrimSuffix(stepsOf(got), " timed"); steps != "machine done, code done, agent done" && steps != "machine done, code done, skills done, agent done" {
				t.Errorf("its steps: %s", steps)
			}
			if got.RequestID != id || got.Repo != first.Repo || got.Machine != first.Machine || got.ProjectID != first.ProjectID || !reflect.DeepEqual(got.VM, first.VM) || !reflect.DeepEqual(*got.Launch, launchedAs(first, id)) {
				t.Errorf("the start: %+v\nfirst it was %+v", got, first)
			}
			// It has its agent, so another press makes none.
			b.cannotBeTriedAgain(t, id, "")
		})
		t.Run(place.name+", which never had the request", func(t *testing.T) {
			f, b, id, agent := lost(t)
			back(t, f, agent)
			id = b.triedAgain(t, id, "")
			if got := b.fails(t, id, ""); got.Uncertain || got.Sentence != over || !strings.HasSuffix(strings.ReplaceAll(stepsOf(got), " timed", ""), "code done, agent failed") && !place.vm {
				t.Fatalf("the start: %+v", got)
			}
			if sent := f.createsSent(); len(sent) != 1 {
				t.Fatalf("asked for another before it was known that there is none: %+v", sent)
			}
			// It is known now that there is no agent, so the next try asks for one of its own.
			id = b.triedAgain(t, id, "")
			got := b.starts(t, id, agent)
			sessions, err := f.st.TerminalSessionsFor(f.uid)
			open := slices.DeleteFunc(sessions, func(s store.TerminalSession) bool { return s.State.Closed() })
			if err != nil || len(open) != 1 || open[0].ID != got.Session.ID || len(f.createsSent()) != 2 {
				t.Fatalf("the sessions %+v %v, asked for %+v", sessions, err, f.createsSent())
			}
			if makes := f.vmMakesSent(); place.vm && len(makes) != 1 {
				t.Errorf("studio was asked for %+v", makes)
			}
		})
		t.Run(place.name+", which is offline at the next two tries", func(t *testing.T) {
			f, b, id, agent := lost(t)
			for range 2 {
				id = b.triedAgain(t, id, "")
				b.neverHears(t, id)
			}
			if sent := f.createsSent(); len(sent) != 1 {
				t.Fatalf("asked for %+v", sent)
			}
			back(t, f, agent, terminalproto.SessionSnapshot{ID: session(t, f).ID, Title: "Agent", State: terminalproto.Running})
			oneAgent(t, f, b.starts(t, b.triedAgain(t, id, ""), agent), 1)
		})
		t.Run(place.name+", tried again from two tabs at once", func(t *testing.T) {
			f, b, id, agent := lost(t)
			back(t, f, agent, terminalproto.SessionSnapshot{ID: session(t, f).ID, Title: "Agent", State: terminalproto.Running})
			ids := [2]string{cloneID(), cloneID()}
			var codes [2]int
			var both sync.WaitGroup
			for i := range ids {
				both.Go(func() {
					codes[i], _, _ = b.do(t, b.cookie, "POST", startsPath+"/"+id+"/retry", map[string]any{"requestId": ids[i]})
				})
			}
			both.Wait()
			won := slices.Index(codes[:], http.StatusAccepted)
			if won < 0 || codes[1-won] < 400 {
				t.Fatalf("the retries: %v", codes)
			}
			oneAgent(t, f, b.starts(t, ids[won], agent), 1)
		})
		// The connection holds, and the machine answers that it cannot say: tmux may have started the agent all the same.
		t.Run(place.name+", which answered that it cannot say", func(t *testing.T) {
			f := serverStarts(t, vmCloneHost{caps: vmReady})
			b, agent := f.browser(), f.agent
			f.creating(func(terminalproto.Create) terminalproto.Body {
				return terminalproto.Result{Code: terminalproto.Unavailable}
			})
			id := b.startBegins(t, f.agent, place.ask())
			b.neverHears(t, id)
			if place.vm {
				agent = f.onlyVM(t).ID
			}
			f.creating(nil)
			f.mu.Lock()
			f.alive = []terminalproto.SessionSnapshot{{ID: session(t, f).ID, Title: "Agent", State: terminalproto.Running}}
			f.mu.Unlock()
			oneAgent(t, f, b.starts(t, b.triedAgain(t, id, ""), agent), 1)
		})
	}
	// Its VM is destroyed, and the agent with it if there was one: that is known, so the try after it has a new VM.
	t.Run("the VM it was sent to went", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: vmReady})
		b := f.browser()
		f.creating(func(terminalproto.Create) terminalproto.Body { return nil })
		id := b.startBegins(t, f.agent, inVM())
		f.waitCreates(t, 1)
		gone := f.onlyVM(t)
		f.peers[gone.ID].Close()
		b.neverHears(t, id)
		if err := f.st.MarkVMGone(f.uid, gone.ID); err != nil {
			t.Fatal(err)
		}
		f.creating(nil)
		id = b.triedAgain(t, id, "")
		if got := b.startEnds(t, id); got.State != "failed" || got.Uncertain || len(f.vmMakesSent()) != 1 {
			t.Fatalf("the start: %+v", got)
		}
		id = b.triedAgain(t, id, "")
		if got := b.startEnds(t, id); got.State != "started" || !got.VMRemade || got.Session.AgentID == gone.ID || len(f.vmMakesSent()) != 2 || len(f.createsSent()) != 2 {
			t.Fatalf("the start: %+v", got)
		}
	})
}

// reports has every machine say, from the next time it is asked, that the account's one session is there in state, or
// that no session is when state is empty.
func (f *browseAPI) reports(t *testing.T, state terminalproto.SessionState) {
	t.Helper()
	sessions, err := f.st.TerminalSessionsFor(f.uid)
	if err != nil || len(sessions) != 1 {
		t.Fatal(sessions, err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.alive = nil
	if state != "" {
		f.alive = []terminalproto.SessionSnapshot{{ID: sessions[0].ID, Title: "Agent", State: state}}
	}
}

// losesTheReply begins what ask says on studio, whose connection goes once it has the create, and returns its id.
func (f *browseAPI) losesTheReply(t *testing.T, ask map[string]any) string {
	t.Helper()
	f.creating(func(terminalproto.Create) terminalproto.Body { return nil })
	id := f.browser().startBegins(t, f.agent, ask)
	f.waitCreates(t, 1)
	f.peers[f.agent].Close()
	f.browser().neverHears(t, id)
	f.creating(nil)
	return id
}

// The listing shows a session from the moment that it is asked for, so its start names it from then on, for a reader to
// tell that the two are one.
func TestAStartNamesItsSessionOnceItIsAskedFor(t *testing.T) {
	listed := func(t *testing.T, b *launchAPI) startView {
		t.Helper()
		starts := b.listed(t)
		if len(starts) != 1 {
			t.Fatalf("the starts listed: %+v", starts)
		}
		return starts[0]
	}
	only := func(t *testing.T, f *browseAPI) store.TerminalSession {
		t.Helper()
		sessions, err := f.st.TerminalSessionsFor(f.uid)
		if err != nil || len(sessions) != 1 {
			t.Fatal(sessions, err)
		}
		return sessions[0]
	}
	named := func(t *testing.T, f *browseAPI, got startView, agent string) {
		t.Helper()
		if one := only(t, f); got.Session == nil || *got.Session != (startSession{one.ID, agent, one.Title}) {
			t.Errorf("%s, it names %+v, and its session is %+v", got.State, got.Session, one)
		}
	}
	for name, c := range map[string]struct {
		ask func() map[string]any
		vm  bool
	}{
		"on the machine itself": {onStudio, false},
		"in a VM made for it":   {inVM, true},
	} {
		t.Run(name, func(t *testing.T) {
			f := serverStarts(t, vmCloneHost{caps: vmReady})
			b, agent := f.browser(), f.agent
			goOn := f.createsWait(t, func(terminalproto.Create) terminalproto.Body { return nil })
			id := b.startBegins(t, f.agent, c.ask())
			f.waitCreates(t, 1)
			if c.vm {
				agent = f.onlyVM(t).ID
			}
			if got := listed(t, b); got.State != "starting" {
				t.Fatalf("the start: %+v", got)
			} else {
				named(t, f, got, agent)
			}
			goOn()
			f.peers[agent].Close()
			if got := b.startEnds(t, id); !got.Uncertain {
				t.Fatalf("the start: %+v", got)
			}
			named(t, f, listed(t, b), agent)
			// The machine is back with its agent before anybody pressed Try again, whose start names it from the first.
			f.reports(t, terminalproto.Running)
			f.connect(t, agent, repoCloneCaps())
			named(t, f, listed(t, b), agent)
			next := cloneID()
			if status, view, raw := b.again(t, id, next, ""); status != http.StatusAccepted {
				t.Fatal(status, raw)
			} else {
				named(t, f, view, agent)
			}
			named(t, f, b.starts(t, next, agent), agent)
		})
	}
	t.Run("one that came to nothing", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{})
		b := f.browser()
		id := f.losesTheReply(t, onStudio())
		f.reports(t, "")
		f.connect(t, f.agent, repoCloneCaps())
		for deadline := time.Now().Add(5 * time.Second); only(t, f).State != terminalproto.Lost; time.Sleep(time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatal("its machine never said that it has no such session")
			}
		}
		if got := listed(t, b); got.RequestID != id {
			t.Fatalf("the start: %+v", got)
		} else {
			named(t, f, got, f.agent)
		}
	})
	t.Run("one that its machine refused", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{})
		b := f.browser()
		f.creating(refusesTheLaunch)
		if got := b.fails(t, b.startBegins(t, f.agent, onStudio()), "folder_unavailable"); got.Session != nil {
			t.Fatalf("the start: %+v", got)
		}
	})
}

// The create that was sent before was answered: its session is not there any more, or never was. Which of the two is not
// always known, so what is said is true of both.
func TestTryAgainSaysThatTheSessionBeforeIsNotRunning(t *testing.T) {
	const over = "The session that was asked for before is not running. Try again starts a new one."
	shell := func() map[string]any { return map[string]any{"where": "machine"} }
	for name, c := range map[string]struct {
		ask     func() map[string]any
		became  terminalproto.SessionState
		removed bool // and its person removed it from history, with its prompt
	}{
		"it never ran":                    {onStudio, "", false},
		"it ran, and has ended":           {onStudio, terminalproto.Running, false},
		"it ran, and is gone altogether":  {onStudio, terminalproto.Running, true},
		"a terminal that was never there": {shell, "", false},
	} {
		t.Run(name, func(t *testing.T) {
			f := serverStarts(t, vmCloneHost{})
			b := f.browser()
			id := f.losesTheReply(t, c.ask())
			f.reports(t, c.became)
			f.connect(t, f.agent, repoCloneCaps())
			if c.became != "" {
				sessions, err := f.st.TerminalSessionsFor(f.uid)
				if err != nil || len(sessions) != 1 {
					t.Fatal(sessions, err)
				}
				if code, _, raw := b.do(t, b.cookie, "POST", "/api/v2/terminal/sessions/"+sessions[0].ID+"/end", map[string]any{"requestId": cloneID(), "removeHistory": c.removed}); code != http.StatusOK {
					t.Fatal(code, raw)
				}
				if err := f.st.ObserveTerminalStateFor(f.uid, f.agent, sessions[0].ID, f.peers[f.agent].Generation, terminalproto.Ended, nil); err != nil {
					t.Fatal(err)
				}
			}
			id = b.triedAgain(t, id, "")
			if got := b.fails(t, id, ""); got.Uncertain || got.Session == nil || got.Sentence != over || len(f.createsSent()) != 1 {
				t.Fatalf("the start: %+v, asked for %+v", got, f.createsSent())
			}
			b.starts(t, b.triedAgain(t, id, ""), f.agent)
			if sent := f.createsSent(); len(sent) != 2 {
				t.Fatalf("asked for %+v", sent)
			}
		})
	}
	// Its person ended it and removed it from history, and its machine has not said yet that it is over.
	t.Run("not while it may be running", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{})
		b := f.browser()
		id := f.losesTheReply(t, onStudio())
		f.reports(t, terminalproto.Running)
		session := f.alive[0].ID
		f.connect(t, f.agent, repoCloneCaps())
		if code, _, raw := b.do(t, b.cookie, "POST", "/api/v2/terminal/sessions/"+session+"/end", map[string]any{"requestId": cloneID()}); code != http.StatusOK {
			t.Fatal(code, raw)
		}
		if code, _, raw := b.do(t, b.cookie, "POST", "/api/v2/terminal/sessions/"+session+"/archive", map[string]any{}); code != http.StatusOK {
			t.Fatal(code, raw)
		}
		b.neverHears(t, b.triedAgain(t, id, ""))
	})
}

// A machine that has the create and is still busy with it has not said what became of it: the start is not started, and
// can be tried again, until it has.
func TestTryAgainIsNotStartedWhileItsSessionIsStarting(t *testing.T) {
	chat := func(t *testing.T) (f *browseAPI, b *launchAPI, id string) {
		t.Helper()
		f = serverStarts(t, vmCloneHost{})
		id = f.losesTheReply(t, map[string]any{"where": "machine", "tool": "opencode", "structured": true, "dir": "/home/tester/site", "prompt": launchTestPrompt})
		f.reports(t, terminalproto.Creating)
		caps := repoCloneCaps()
		chatting(&caps)
		f.connect(t, f.agent, caps)
		b = f.browser()
		for range 2 {
			id = b.triedAgain(t, id, "")
			b.neverHears(t, id)
		}
		return f, b, id
	}
	t.Run("a chat that then runs", func(t *testing.T) {
		f, b, id := chat(t)
		f.reports(t, terminalproto.Running)
		got := b.starts(t, b.triedAgain(t, id, ""), f.agent)
		if sessions, err := f.st.TerminalSessionsFor(f.uid); err != nil || len(sessions) != 1 || sessions[0].ID != got.Session.ID || len(f.createsSent()) != 1 {
			t.Fatalf("the sessions %+v %v, asked for %+v", sessions, err, f.createsSent())
		}
	})
	t.Run("a chat that comes to nothing", func(t *testing.T) {
		f, b, id := chat(t)
		f.reports(t, "")
		id = b.triedAgain(t, id, "")
		if got := b.fails(t, id, ""); got.Uncertain || got.Sentence != sentenceSessionOver || len(f.createsSent()) != 1 {
			t.Fatalf("the start: %+v, asked for %+v", got, f.createsSent())
		}
		b.starts(t, b.triedAgain(t, id, ""), f.agent)
	})
	// The call for it gave up first, on a connection that holds, so its refusal answers nobody.
	t.Run("an agent that is refused late", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: vmReady})
		b, ordinary := f.browser(), terminalbroker.WorktreeCallTimeout
		t.Cleanup(func() { terminalbroker.WorktreeCallTimeout = ordinary })
		terminalbroker.WorktreeCallTimeout = 50 * time.Millisecond
		f.creating(func(terminalproto.Create) terminalproto.Body { return nil })
		id := b.startBegins(t, f.agent, inVM())
		if got := b.neverHears(t, id); len(f.createsSent()) != 1 {
			t.Fatalf("the start: %+v", got)
		}
		terminalbroker.WorktreeCallTimeout = ordinary
		f.creating(nil)
		vm, create := f.onlyVM(t), id
		id = b.triedAgain(t, id, "")
		time.Sleep(50 * time.Millisecond) // It waits for the answer to the create by now, or is about to.
		sessions, err := f.st.TerminalSessionsFor(f.uid)
		if err != nil || len(sessions) != 1 {
			t.Fatal(sessions, err)
		}
		p := f.peers[vm.ID]
		if err := p.Receive(terminalproto.Message{Version: terminalproto.Version, Generation: p.Generation, RequestID: create, SessionID: sessions[0].ID, Body: &terminalproto.Result{Code: terminalproto.LaunchFailed}}); err != nil {
			t.Fatal(err)
		}
		// The broker keeps no late refusal. That the agent is not there is what the machine says when it is asked next.
		got := b.startEnds(t, id)
		if got.Uncertain {
			b.neverHears(t, id)
			id = b.triedAgain(t, id, "")
			got = b.fails(t, id, "")
		}
		if got.Uncertain || got.Sentence != sentenceSessionOver || len(f.createsSent()) != 1 {
			t.Fatalf("the start: %+v, asked for %+v", got, f.createsSent())
		}
		b.starts(t, b.triedAgain(t, id, ""), vm.ID)
	})
}

// An account that is switched off, or may only view, while its create is out reads no sessions meanwhile. Its machine
// may have started the agent all the same.
func TestAStartIsUncertainWhenItsAccountWasSwitchedOff(t *testing.T) {
	for name, off := range map[string]func(*browseAPI, bool) error{
		"disabled": func(f *browseAPI, off bool) error { return f.st.SetUserDisabled(f.uid, off) },
		"a viewer": func(f *browseAPI, off bool) error {
			return f.st.UpdateUserRole(f.uid, map[bool]string{true: "viewer", false: "owner"}[off])
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := serverStarts(t, vmCloneHost{})
			b := f.browser()
			switched := func(to bool) {
				t.Helper()
				if err := off(f, to); err != nil {
					t.Fatal(err)
				}
			}
			f.creating(func(terminalproto.Create) terminalproto.Body { return nil })
			id := b.startBegins(t, f.agent, inNamedVM())
			f.waitCreates(t, 1)
			switched(true)
			f.peers[f.agent].Close()
			f.srv.s.sessionStarts.active.Wait()
			// It cannot be tried again meanwhile, and one that was pressed just before asks for nothing and learns nothing.
			if code, _, raw := b.do(t, b.cookie, "POST", startsPath+"/"+id+"/retry", map[string]any{"requestId": cloneID()}); code != http.StatusForbidden && code != http.StatusUnauthorized || !f.srv.s.startKnown(f.uid, id) {
				t.Fatal(code, raw)
			}
			old, _ := f.srv.s.sessionStarts.get(startKey(f.uid, id))
			h, err := f.srv.s.planRetry(f.uid, &old, cloneID(), "")
			if err != nil {
				t.Fatal(err)
			}
			if h, _, err = f.srv.s.hold(f.uid, h); err != nil {
				t.Fatal(err)
			}
			f.srv.s.sessionStarts.active.Wait()
			switched(false)
			id = h.in.RequestID
			b.neverHears(t, id)
			f.creating(nil)
			f.reports(t, terminalproto.Running)
			f.connect(t, f.agent, repoCloneCaps())
			got := b.starts(t, b.triedAgain(t, id, ""), f.agent)
			if sessions, err := f.st.TerminalSessionsFor(f.uid); err != nil || len(sessions) != 1 || sessions[0].ID != got.Session.ID || len(f.createsSent()) != 1 {
				t.Fatalf("the sessions %+v %v, asked for %+v", sessions, err, f.createsSent())
			}
		})
	}
}

// A desk pane's terminal is asked for again as it was, whatever its machine can do with a desk pane by now.
func TestTryAgainKeepsTheDeskPaneThatWasSent(t *testing.T) {
	for name, had := range map[string]bool{"its machine learnt desk panes since": false, "its machine lost them since": true} {
		t.Run(name, func(t *testing.T) {
			f := serverStarts(t, vmCloneHost{caps: func(caps *terminalproto.Capabilities) { caps.DeskShell = had }})
			id := f.losesTheReply(t, map[string]any{"where": "machine", "deskPane": cloneID()})
			f.reports(t, terminalproto.Running)
			caps := repoCloneCaps()
			caps.DeskShell = !had
			f.connect(t, f.agent, caps)
			got := f.browser().starts(t, f.browser().triedAgain(t, id, ""), f.agent)
			if creates := f.createsSent(); len(creates) != 1 || (creates[0].Desk.Pane != "") != had || got.Session.ID != f.alive[0].ID {
				t.Fatalf("the start: %+v, asked for %+v", got, creates)
			}
		})
	}
}

// A start whose create was sent once has nothing left to stop, and dismissing it asks its machine nothing.
func TestAnUncertainStartIsLetGoOf(t *testing.T) {
	f := serverStarts(t, vmCloneHost{})
	b := f.browser()
	f.creating(func(terminalproto.Create) terminalproto.Body { return nil })
	id := b.startBegins(t, f.agent, inNamedVM())
	f.waitCreates(t, 1)
	f.peers[f.agent].Close()
	b.neverHears(t, id)
	f.creating(nil)
	f.connect(t, f.agent, repoCloneCaps())
	before := len(f.sentRequests())
	// A server that closes before the create is sent again has heard nothing of it either.
	old, _ := f.srv.s.sessionStarts.get(startKey(f.uid, id))
	h, err := f.srv.s.planRetry(f.uid, &old, cloneID(), "")
	if err != nil {
		t.Fatal(err)
	}
	f.srv.s.cancel()
	if h, _, err = f.srv.s.hold(f.uid, h); err != nil {
		t.Fatal(err)
	}
	id = h.in.RequestID
	if got := b.fails(t, id, ""); !got.Uncertain || got.Sentence != sentenceShuttingDown {
		t.Fatalf("the start: %+v", got)
	}
	b.dismissed(t, id)
	if sent := f.sentRequests(); f.srv.s.startKnown(f.uid, id) || len(sent) != before {
		t.Fatalf("asked for %+v", sent[before:])
	}
	// What cannot be read is not taken for an answer.
	f.st.Close()
	if !f.srv.s.createUnanswered(f.uid, &terminalLaunch{AgentID: f.agent, RequestID: id}) {
		t.Fatal("a create that cannot be looked for is taken for none")
	}
}

// An answer to that was about the start it was given to: a new one looks again, and asks again if there are still none.
func TestTryAgainAsksAboutSkillsAgain(t *testing.T) {
	expired := func(t *testing.T) (*browseAPI, *launchAPI, string) {
		t.Helper()
		skillsLate(t)
		f := skillsVMFixture(t)
		b := f.browser()
		id := b.startBegins(t, f.agent, inVM())
		b.pausesOn(t, id, "skills", "Its skills had not arrived.", "machine done, code done, skills paused, agent waiting")
		f.creating(refusesTheLaunch)
		if status, _, raw := b.replies(t, id, "skills"); status != http.StatusOK {
			t.Fatal(status, raw)
		}
		b.fails(t, id, "folder_unavailable")
		f.creating(nil)
		return f, b, id
	}
	t.Run("still none", func(t *testing.T) {
		f, b, id := expired(t)
		id = b.triedAgain(t, id, "")
		b.pausesOn(t, id, "skills", "Its skills had not arrived.", "machine done, code done, skills paused, agent waiting")
		if status, _, raw := b.replies(t, id, "skills"); status != http.StatusOK {
			t.Fatal(status, raw)
		}
		if got := b.starts(t, id, f.onlyVM(t).ID); !strings.Contains(stepsOf(got), "skills skipped") {
			t.Fatalf("its steps: %s", stepsOf(got))
		}
	})
	t.Run("they have arrived", func(t *testing.T) {
		f, b, id := expired(t)
		f.reportsSkills(t, f.onlyVM(t))
		if got := b.starts(t, b.triedAgain(t, id, ""), f.onlyVM(t).ID); !strings.HasPrefix(stepsOf(got), "machine done, code done, skills done, agent done") {
			t.Fatalf("its steps: %s", stepsOf(got))
		}
	})
	// The create that was sent was sent without them, and is sent again as it was: it is not asked about twice.
	lost := func(t *testing.T, f *browseAPI, id string) {
		t.Helper()
		b := f.browser()
		b.startEnds(t, id) // It asks first.
		f.creating(func(terminalproto.Create) terminalproto.Body { return nil })
		if status, _, raw := b.replies(t, id, "skills"); status != http.StatusOK {
			t.Fatal(status, raw)
		}
		f.waitCreates(t, 1)
		vm := f.onlyVM(t)
		f.peers[vm.ID].Close()
		b.neverHears(t, id)
		f.reports(t, terminalproto.Running)
		f.connect(t, vm.ID, repoCloneCaps())
		got := b.starts(t, b.triedAgain(t, id, ""), vm.ID)
		if !strings.HasPrefix(stepsOf(got), "machine done, code done, skills skipped, agent done") || len(f.createsSent()) != 1 {
			t.Fatalf("its steps: %s, asked for %+v", stepsOf(got), f.createsSent())
		}
	}
	t.Run("the reply was lost", func(t *testing.T) {
		skillsLate(t)
		f := skillsVMFixture(t)
		lost(t, f, f.browser().startBegins(t, f.agent, inVM()))
	})
	t.Run("the reply was lost, in a VM it names", func(t *testing.T) {
		f, vm := followsLibraryVM(t)
		lost(t, f, f.browser().startBegins(t, vm.ID, inNamedVM()))
	})
}

// A VM that was woken for the start is shut down again before anything was heard of the create, and cannot be woken now:
// that says nothing about the create.
func TestAStartIsUncertainWhileItsVMCannotBeWoken(t *testing.T) {
	quickLooks(t)
	f, vm, _ := keptVM(t, vmAgainCaps())
	b := f.browser()
	f.answering(func(terminalproto.Body) terminalproto.Body {
		f.connect(t, vm.ID, cloneRemoveCaps())
		return terminalproto.VMMakeResult{}
	})
	f.creating(func(terminalproto.Create) terminalproto.Body { return nil })
	ask := inNamedVM()
	ask["dir"] = "/home/tester/app"
	id := b.startBegins(t, vm.ID, ask)
	f.waitCreates(t, 1)
	f.peers[vm.ID].Close()
	b.neverHears(t, id)
	if err := f.st.MarkVMKept(f.uid, vm.ID, vmKeptBecause, 1<<30, time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	f.answering(func(terminalproto.Body) terminalproto.Body {
		return terminalproto.VMMakeResult{Reason: terminalproto.VMMakeFailed, Detail: "No space left."}
	})
	if got := b.fails(t, b.triedAgain(t, id, ""), "vm_not_started"); !got.Uncertain {
		t.Fatalf("the start: %+v", got)
	}
}

// YOLO that its person let go of stays off, in the VM that is there and in the one made once that has gone.
func TestTryAgainGoesOnWithoutTheYOLOThatWasLetGo(t *testing.T) {
	f, id := pausedOnYOLO(t)
	b := f.browser()
	f.creating(refusesTheLaunch)
	if status, _, raw := b.replies(t, id, "yolo"); status != http.StatusOK {
		t.Fatal(status, raw)
	}
	b.fails(t, id, "folder_unavailable")
	id = b.triedAgain(t, id, "")
	b.fails(t, id, "folder_unavailable")
	if code, out := f.destroy(t, f.onlyVM(t).ID); code != http.StatusOK {
		t.Fatal(code, out)
	}
	f.creating(nil)
	id = b.triedAgain(t, id, "")
	got := b.startEnds(t, id)
	if got.State != "started" || !got.VMRemade || got.Launch.Yolo {
		t.Fatalf("the start: %+v", got)
	}
	for _, c := range f.createsSent() {
		if c.Yolo {
			t.Errorf("asked for %+v", c)
		}
	}
	// What it was first asked for is held as it was.
	if h, _ := f.srv.s.sessionStarts.get(startKey(f.uid, id)); !h.in.Launch.Yolo || h.in.RequestID != id || h.in.Launch.RequestID != id || h.in.Repo != "acme/site" || h.in.Where != "vm" {
		t.Errorf("it holds %+v", h.in)
	}
}

// A start in a VM says which folder its project had at the post, whatever the project is by now. A try in the VM that has that
// code says the same, and one that gets the code anew says the folder that it gets it from.
func TestAStartSaysWhichFolderItWasAskedFor(t *testing.T) {
	for _, from := range []string{"github", "folder"} {
		t.Run(from, func(t *testing.T) {
			f := serverStarts(t, vmCloneHost{caps: copying})
			f.creating(refusesTheLaunch)
			b, like := f.browser(), f.savedLike(t, "acme/site")
			id := b.startBegins(t, "", map[string]any{"where": "vm", "from": from, "projectId": like.ID, "tool": "claude", "prompt": launchTestPrompt})
			first := b.fails(t, id, "folder_unavailable")
			was := like.Dir
			like.Dir = browseTestHome + "/other"
			if _, err := f.st.UpdateFolderProjectFor(f.uid, like, 0); err != nil {
				t.Fatal(err)
			}
			if err := f.st.SetFolderProjectRemoteFor(f.uid, like.ID, like.Host, like.Dir, "acme/site", time.Now().Unix()); err != nil {
				t.Fatal(err)
			}
			if got := b.startEnds(t, id); first.AskedDir != was || got.AskedDir != was {
				t.Errorf("it was asked for %q, and once the project is another for %q", first.AskedDir, got.AskedDir)
			}
			id = b.triedAgain(t, id, "")
			got := b.fails(t, id, "folder_unavailable")
			if got.AskedDir != was {
				t.Errorf("a try in its VM: %q", got.AskedDir)
			}
			if err := f.st.MarkVMGone(f.uid, got.VM.AgentID); err != nil {
				t.Fatal(err)
			}
			if got = b.fails(t, b.triedAgain(t, id, ""), "folder_unavailable"); got.AskedDir != like.Dir {
				t.Errorf("a try in another VM: %q", got.AskedDir)
			}
			if got := b.listed(t); len(got) != 1 || got[0].AskedDir != "" {
				t.Errorf("the listing: %+v", got)
			}
		})
	}
}

// A page reads its projects every so often, so its form can show code that the project no longer has, or a machine it is no longer
// on. A yes was given for what the form showed, which the post names: with anything else by now it is refused, and nothing is held.
func TestAStartTakesNoYesToCodeThatItsFormDidNotShow(t *testing.T) {
	for _, from := range []string{"github", "folder"} {
		for _, yes := range []string{"yolo", "trust", ""} {
			t.Run(from+" "+yes, func(t *testing.T) {
				f := serverStarts(t, vmCloneHost{refuse: func(string) terminalproto.Body {
					return terminalproto.VMMakeResult{Reason: terminalproto.VMMakeFailed}
				}, caps: func(caps *terminalproto.Capabilities) { copying(caps); takesYOLO(caps) }})
				b, like := f.browser(), f.savedLike(t, "acme/site")
				attic, _, err := f.st.EnrollSyncAgentVia(f.uid, "attic", "test", "", store.EnrolledBySession)
				if err != nil {
					t.Fatal(err)
				}
				b.allowYOLO(t)
				gets, shown, other := "acme/site", "https://github.com/Acme/Site", "acme/other"
				if from == "folder" {
					gets, shown, other = like.Dir, like.Dir, like.Dir+"-other"
				}
				for _, c := range []struct {
					code    any
					machine string
					now     string // what refuses a yes
				}{
					{shown, f.agent, ""}, {other, f.agent, "The code is now " + gets},
					{shown, attic.ID, "The project is now on " + f.srv.s.machineHost(f.uid, f.agent)}, // which the form showed on the other
					{"", attic.ID, ""}, {nil, f.agent, ""}, // A page from before this names no code.
				} {
					ask := map[string]any{"where": "vm", "from": from, "projectId": like.ID, "tool": "opencode", "structured": true, "prompt": launchTestPrompt}
					if yes != "" {
						ask[yes] = true
					}
					if c.code != nil {
						ask["code"] = c.code
					}
					id := cloneID()
					status, out, raw := b.do(t, b.cookie, "POST", startsPath, launchBody(c.machine, id, ask))
					if taken := yes == "" || c.now == ""; taken && status == http.StatusAccepted {
						b.fails(t, id, "vm_failed")
					} else if taken || status != http.StatusConflict || out["code"] != "other_code" || out["error"] != c.now+": press Start again if that is right." || f.srv.s.startKnown(f.uid, id) {
						t.Errorf("shown %v on %s: %d %s", c.code, c.machine, status, raw)
					}
				}
			})
		}
	}
}

// A yes to YOLO and a folder's trust were given for some code. When its project has other code by now, a try that would get that
// is refused, and the start stays as it was. With neither, the try takes the code as it is.
func TestTryAgainTakesNoYesToOtherCode(t *testing.T) {
	for _, from := range []string{"github", "folder"} {
		for _, yes := range []string{"yolo", "trust", ""} {
			t.Run(from+" "+yes, func(t *testing.T) {
				f := serverStarts(t, vmCloneHost{refuse: func(string) terminalproto.Body {
					return terminalproto.VMMakeResult{Reason: terminalproto.VMMakeFailed}
				}, caps: func(caps *terminalproto.Capabilities) { copying(caps); takesYOLO(caps) }})
				b, like := f.browser(), f.savedLike(t, "acme/site")
				caps := vmCloneCaps()
				chatting(&caps)
				copying(&caps)
				attic, _, err := f.st.EnrollSyncAgentVia(f.uid, "attic", "test", "", store.EnrolledBySession)
				if err != nil {
					t.Fatal(err)
				}
				f.connect(t, attic.ID, caps)
				b.allowYOLO(t)
				ask := map[string]any{"where": "vm", "from": from, "projectId": like.ID, "tool": "opencode", "structured": true, "prompt": launchTestPrompt}
				if yes != "" {
					ask[yes] = true
				}
				id := b.startBegins(t, "", ask)
				b.fails(t, id, "vm_failed")
				type edit struct {
					what, host, dir, remote string
					same                    bool
				}
				edited := func(c edit) {
					t.Helper()
					p := like
					p.Host, p.Dir = c.host, c.dir
					if _, err := f.st.UpdateFolderProjectFor(f.uid, p, 0); err != nil {
						t.Fatal(err)
					}
					if err := f.st.SetFolderProjectRemoteFor(f.uid, p.ID, c.host, c.dir, c.remote, time.Now().Unix()); err != nil {
						t.Fatal(err)
					}
				}
				was := edit{"nothing", like.Host, like.Dir, "acme/site", true}
				for _, c := range []edit{was,
					{"its repository", like.Host, like.Dir, "acme/other", from == "folder"},
					{"its folder", like.Host, browseTestHome + "/other", "Acme/Site", from == "github"},
					{"its machine", attic.ID, like.Dir, "acme/site", false},
				} {
					edited(c)
					what := c.what
					if yes != "" && !c.same {
						next := cloneID()
						if status, got, raw := b.again(t, id, next, ""); status != http.StatusConflict || got.Code != "other_code" || got.Sentence != "This project has other code by now. Change the setup to start again." {
							t.Errorf("%s was edited: %d %s", what, status, raw)
						}
						if !f.srv.s.startKnown(f.uid, id) || f.srv.s.startKnown(f.uid, next) {
							t.Fatalf("%s was edited: a refused retry changed what is held", what)
						}
						c = was // It can be tried again once the project is back as it was.
						edited(c)
					}
					id = b.triedAgain(t, id, "")
					got, want := b.fails(t, id, "vm_failed"), c.remote
					if from == "folder" {
						want = ""
					}
					if got.AskedDir != c.dir || got.Repo != want || got.Machine.AgentID != c.host || got.Launch.Yolo != (yes == "yolo") || got.Launch.Trust != (yes == "trust") {
						t.Errorf("%s was edited: %+v", what, got)
					}
				}
				if from == "folder" {
					return
				}
				edited(was)
				if yes == "" {
					b.triedAgain(t, id, "folder")
				} else if status, got, raw := b.again(t, id, cloneID(), "folder"); status != http.StatusConflict || got.Code != "other_code" || !f.srv.s.startKnown(f.uid, id) {
					t.Errorf("a copy in place of the clone: %d %s", status, raw)
				}
			})
		}
	}
	// The VM that has the code has the code that the yes was for, whatever the project is by now. One made anew would not.
	t.Run("in the VM that has the code", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: copying, guest: takesYOLO})
		f.creating(refusesTheLaunch)
		b, like := f.browser(), f.savedLike(t, "acme/site")
		b.allowYOLO(t)
		id := b.startBegins(t, "", map[string]any{"where": "vm", "from": "folder", "projectId": like.ID, "tool": "claude", "yolo": true, "prompt": launchTestPrompt})
		b.fails(t, id, "folder_unavailable")
		like.Dir = browseTestHome + "/other"
		if _, err := f.st.UpdateFolderProjectFor(f.uid, like, 0); err != nil {
			t.Fatal(err)
		}
		id = b.triedAgain(t, id, "")
		got := b.fails(t, id, "folder_unavailable")
		if creates := f.createsSent(); len(creates) != 2 || !creates[1].Yolo {
			t.Errorf("asked for %+v", creates)
		}
		if err := f.st.MarkVMGone(f.uid, got.VM.AgentID); err != nil {
			t.Fatal(err)
		}
		if status, got, raw := b.again(t, id, cloneID(), ""); status != http.StatusConflict || got.Code != "other_code" {
			t.Errorf("once it has gone: %d %s", status, raw)
		}
	})
	// On the machine itself the start names its folder, which its project must still have, yes or no.
	t.Run("on the machine", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: takesYOLO})
		f.creating(refusesTheLaunch)
		b, like := f.browser(), f.savedLike(t, "acme/site")
		b.allowYOLO(t)
		id := b.startBegins(t, f.agent, map[string]any{"where": "machine", "projectId": like.ID, "dir": like.Dir, "tool": "claude", "yolo": true, "prompt": launchTestPrompt})
		b.fails(t, id, "folder_unavailable")
		attic, was := f.addMachine(t, "attic", vmCloneCaps()), like
		for want, p := range map[string]func(*store.FolderProject){
			"project_folder_mismatch":  func(p *store.FolderProject) { p.Dir = browseTestHome + "/other" },
			"project_machine_mismatch": func(p *store.FolderProject) { p.Host = attic },
		} {
			like = was
			p(&like)
			if _, err := f.st.UpdateFolderProjectFor(f.uid, like, 0); err != nil {
				t.Fatal(err)
			}
			if status, got, raw := b.again(t, id, cloneID(), ""); status != http.StatusUnprocessableEntity || got.Code != want || !f.srv.s.startKnown(f.uid, id) {
				t.Errorf("%s: %d %s", want, status, raw)
			}
		}
		if _, err := f.st.UpdateFolderProjectFor(f.uid, was, 0); err != nil {
			t.Fatal(err)
		}
		b.triedAgain(t, id, "")
	})
}

// The project that reet made for a start's code is that code only where reet put it. Once a person has moved it, a try with a yes is
// refused, and the start stays as it was. One without goes where the project is.
func TestTryAgainTakesNoYesToWhereItsCodeWasMoved(t *testing.T) {
	kinds := map[string]map[string]any{
		"a clone on the machine": {"where": "machine", "repo": "acme/site"},
		"a clone in a VM":        {"where": "vm", "repo": "acme/site"},
		"a copy in a VM":         {"where": "vm", "from": "folder"},
	}
	for kind, place := range kinds {
		for _, yes := range []string{"yolo", "trust", ""} {
			for _, moved := range []string{"", "folder", "machine"} {
				t.Run(strings.Join([]string{kind, yes, moved}, " "), func(t *testing.T) {
					f := serverStarts(t, vmCloneHost{guest: takesYOLO, caps: func(caps *terminalproto.Capabilities) {
						copying(caps)
						takesYOLO(caps)
						caps.RepoClone = true
					}})
					f.creating(refusesTheLaunch)
					b := f.browser()
					b.allowYOLO(t)
					ask := map[string]any{"tool": "opencode", "structured": true, "prompt": launchTestPrompt}
					maps.Copy(ask, place)
					if place["from"] == "folder" {
						ask["projectId"] = f.savedLike(t, "acme/site").ID
					}
					if yes != "" {
						ask[yes] = true
					}
					id := b.startBegins(t, f.agent, ask)
					first := b.fails(t, id, "folder_unavailable")
					p, err := f.st.FolderProjectFor(f.uid, first.ProjectID)
					if err != nil {
						t.Fatal(err)
					}
					switch moved {
					case "folder":
						p.Dir = browseTestHome + "/other"
					case "machine":
						caps := repoCloneCaps()
						chatting(&caps)
						takesYOLO(&caps)
						p.Host = f.addMachine(t, "attic", caps)
					}
					if _, err := f.st.UpdateFolderProjectFor(f.uid, p, 0); err != nil {
						t.Fatal(err)
					}
					f.creating(nil)
					if yes != "" && moved != "" {
						next := cloneID()
						if status, got, raw := b.again(t, id, next, ""); status != http.StatusConflict || got.Code != "other_code" || got.Sentence != "This project has other code by now. Change the setup to start again." {
							t.Errorf("the retry: %d %s", status, raw)
						}
						if !f.srv.s.startKnown(f.uid, id) || f.srv.s.startKnown(f.uid, next) || len(f.createsSent()) != 1 {
							t.Errorf("a refused retry changed what is held, or was sent: %+v", f.createsSent())
						}
						return
					}
					b.starts(t, b.triedAgain(t, id, ""), p.Host)
					if creates := f.createsSent(); len(creates) != 2 || creates[1].Dir != p.Dir || creates[1].Yolo != (yes == "yolo") || creates[1].Trust != (yes == "trust") {
						t.Errorf("asked for %+v", creates)
					}
				})
			}
		}
	}
}

func TestTryAgainWithTheFolderCopied(t *testing.T) {
	unreadable := func() terminalproto.Body {
		return terminalproto.RepoCloneResult{Reason: terminalproto.RepoCloneNoAccess}
	}
	saved := func(f *browseAPI, t *testing.T) map[string]any {
		return map[string]any{"where": "vm", "projectId": f.savedLike(t, "acme/site").ID, "tool": "claude", "base": "main", "prompt": launchTestPrompt}
	}
	t.Run("in place of a clone that failed", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: copying, clone: unreadable})
		b := f.browser()
		id := b.startBegins(t, f.agent, saved(f, t))
		first := b.fails(t, id, "no_access")
		if !first.CanCopy {
			t.Fatalf("the start: %+v", first)
		}
		b.cannotBeTriedAgain(t, id, "github") // That is what a plain retry does.
		b.cannotBeTriedAgain(t, id, "elsewhere")
		f.creating(refusesTheLaunch)
		id = b.triedAgain(t, id, "folder")
		got := b.fails(t, id, "folder_unavailable")
		if got.From != "folder" || got.Repo != "" || got.Where != "vm" || got.CanCopy || got.VMRemade {
			t.Fatalf("the start: %+v", got)
		}
		if makes := f.vmMakesSent(); len(makes) != 2 || makes[0].Copy != nil || makes[1].Copy == nil || makes[1].Copy.Dir != browseTestHome+"/site" {
			t.Fatalf("studio was asked for %+v", makes)
		}
		// Its folder is what it goes on with, also in another VM. A copy has no worktree, so it has no base either.
		if err := f.st.MarkVMGone(f.uid, got.VM.AgentID); err != nil {
			t.Fatal(err)
		}
		f.creating(nil)
		got = b.startEnds(t, b.triedAgain(t, id, ""))
		makes, creates := f.vmMakesSent(), f.createsSent()
		if got.State != "started" || got.From != "folder" || len(makes) != 3 || makes[2].Copy == nil || len(creates) != 2 || creates[1].Base != "" || creates[1].Worktree != "" {
			t.Fatalf("the start: %+v, studio was asked for %+v, the VM for %+v", got, makes, creates)
		}
	})
	cannot := func(name string, host vmCloneHost, code string, ask func(*browseAPI, *testing.T) map[string]any) {
		t.Run(name, func(t *testing.T) {
			f := serverStarts(t, host)
			f.creating(refusesTheLaunch)
			id := f.browser().startBegins(t, f.agent, ask(f, t))
			if got := f.browser().fails(t, id, code); got.CanCopy {
				t.Errorf("the start: %+v", got)
			}
			f.browser().cannotBeTriedAgain(t, id, "folder")
		})
	}
	cannot("a machine that cannot copy", vmCloneHost{caps: vmReady, clone: unreadable}, "no_access", saved)
	cannot("a repository that is no project", vmCloneHost{caps: copying, clone: unreadable}, "no_access", func(*browseAPI, *testing.T) map[string]any { return inVM() })
	cannot("one whose code was in place", vmCloneHost{caps: copying, guest: takesYOLO}, "folder_unavailable", saved)
	cannot("one that copied it already", vmCloneHost{caps: copying, refuse: func(string) terminalproto.Body {
		return terminalproto.VMMakeResult{Reason: terminalproto.VMMakeFailed}
	}}, "vm_failed", func(f *browseAPI, t *testing.T) map[string]any {
		ask := saved(f, t)
		ask["from"] = "folder"
		delete(ask, "base")
		return ask
	})
	t.Run("only once it has failed, and while the machine can host VMs", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: copying, clone: unreadable})
		id := f.browser().startBegins(t, f.agent, saved(f, t))
		f.browser().fails(t, id, "no_access")
		h, _ := f.srv.s.sessionStarts.get(startKey(f.uid, id))
		if h.phase = startStarting; f.srv.s.canCopy(&h) {
			t.Error("it can be tried again while it runs")
		}
		caps := vmCloneCaps()
		copying(&caps)
		caps.VMHost.Missing = []string{"It has no KVM"}
		f.connect(t, f.agent, caps)
		f.browser().cannotBeTriedAgain(t, id, "folder")
	})
	t.Run("a project that was removed since", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: copying, clone: unreadable})
		ask := saved(f, t)
		id := f.browser().startBegins(t, f.agent, ask)
		f.browser().fails(t, id, "no_access")
		p, err := f.st.FolderProjectFor(f.uid, ask["projectId"].(string))
		if err != nil {
			t.Fatal(err)
		}
		if err := f.st.DeleteFolderProjectFor(f.uid, p.ID, p.Version); err != nil {
			t.Fatal(err)
		}
		if got := f.browser().startEnds(t, id); got.CanCopy {
			t.Errorf("the start: %+v", got)
		}
		f.browser().cannotBeTriedAgain(t, id, "folder")
	})
}

func TestTryAgainTwiceIsOneStart(t *testing.T) {
	failed := func(t *testing.T) (*browseAPI, *launchAPI, string) {
		t.Helper()
		f := serverStarts(t, vmCloneHost{caps: vmReady})
		f.creating(refusesTheLaunch)
		id := f.browser().startBegins(t, f.agent, inVM())
		f.browser().fails(t, id, "folder_unavailable")
		f.creating(nil)
		return f, f.browser(), id
	}
	t.Run("under one id, at once", func(t *testing.T) {
		f, b, id := failed(t)
		f.creating(refusesTheLaunch)
		const rounds = 30 // the second may come at any moment of the first
		for range rounds {
			next := cloneID()
			var codes [2]int
			var views [2]map[string]any
			var both sync.WaitGroup
			for i := range codes {
				both.Go(func() {
					codes[i], views[i], _ = b.do(t, b.cookie, "POST", startsPath+"/"+id+"/retry", map[string]any{"requestId": next})
				})
			}
			both.Wait()
			slices.Sort(codes[:])
			if codes != [2]int{200, 202} || views[0]["requestId"] != next || views[1]["requestId"] != next {
				t.Fatalf("%v\n%v\n%v", codes, views[0], views[1])
			}
			b.fails(t, next, "folder_unavailable")
			// And once more, when the start it names has gone.
			if status, view, raw := b.again(t, id, next, ""); status != http.StatusOK || view.RequestID != next {
				t.Fatal(status, raw)
			}
			id = next
		}
		if makes, creates := f.vmMakesSent(), f.createsSent(); len(makes) != 1 || len(creates) != 1+rounds {
			t.Fatalf("studio was asked for %+v, the VM for %d sessions", makes, len(creates))
		}
	})
	// The new start is held before its clone is asked for, and the old one goes only after that.
	t.Run("under two ids", func(t *testing.T) {
		f, b, id := failed(t)
		if code, out := f.destroy(t, f.onlyVM(t).ID); code != http.StatusOK {
			t.Fatal(code, out)
		}
		next := cloneID()
		holds := func() (posted chan int, begin func()) {
			t.Helper()
			f.srv.s.clones.mu.Lock() // no clone can begin
			begin = sync.OnceFunc(f.srv.s.clones.mu.Unlock)
			t.Cleanup(begin)
			time.AfterFunc(5*time.Second, begin) // or a second retry that is held as well would wait here for ever
			posted = make(chan int, 1)
			go func() {
				code, _, _ := b.do(t, b.cookie, "POST", startsPath+"/"+id+"/retry", map[string]any{"requestId": next})
				posted <- code
			}()
			for deadline := time.Now().Add(5 * time.Second); !f.srv.s.startKnown(f.uid, next); time.Sleep(time.Millisecond) {
				if time.Now().After(deadline) {
					t.Fatal("the retry was never held")
				}
			}
			return posted, begin
		}
		// One that cannot be held after all lets go of what it was to replace.
		f.srv.s.clones.closed = true
		posted, begin := holds()
		b.cannotBeTriedAgain(t, id, "")
		if status, view, raw := b.again(t, id, next, ""); status != http.StatusOK || view.RequestID != next {
			t.Fatal(status, raw)
		}
		begin()
		if code := <-posted; code != http.StatusServiceUnavailable || f.srv.s.startKnown(f.uid, next) {
			t.Fatal(code)
		}
		b.fails(t, id, "folder_unavailable")
		f.srv.s.clones.mu.Lock()
		f.srv.s.clones.closed = false
		f.srv.s.clones.mu.Unlock()

		posted, begin = holds()
		b.cannotBeTriedAgain(t, id, "")
		b.dismissed(t, id) // It is held until then, and its going is no matter to the start that takes its place.
		begin()
		if code := <-posted; code != http.StatusAccepted {
			t.Fatal(code)
		}
		if got := b.startEnds(t, next); got.State != "started" {
			t.Fatalf("the start: %+v", got)
		}
		if status, view, raw := b.again(t, id, cloneID(), ""); status != http.StatusNotFound || view.Code != "start_not_held" {
			t.Fatal(status, raw)
		}
		if makes := f.vmMakesSent(); len(makes) != 2 {
			t.Fatalf("studio was asked for %+v", makes)
		}
	})
	// The second had read the start before the first took its place, and that one has been tried again in its turn.
	t.Run("under two ids, one after the other was planned", func(t *testing.T) {
		f, b, id := failed(t)
		old, _ := f.srv.s.sessionStarts.get(startKey(f.uid, id))
		f.creating(refusesTheLaunch)
		id = b.triedAgain(t, id, "")
		b.fails(t, id, "folder_unavailable")
		b.triedAgain(t, id, "")
		late, err := f.srv.s.planRetry(f.uid, &old, cloneID(), "")
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := f.srv.s.hold(f.uid, late); err != errRetryUnavailable {
			t.Fatalf("held as well: %v", err)
		}
	})
}

// A retry that is refused leaves the start as it was, to be tried again once that is put right.
func TestARetryThatIsRefusedLeavesTheStart(t *testing.T) {
	newer := func(caps *terminalproto.Capabilities) { caps.AgentsV2 = true }
	f := serverStarts(t, vmCloneHost{caps: func(caps *terminalproto.Capabilities) { vmReady(caps); newer(caps) }, guest: newer})
	b := f.browser()
	f.creating(refusesTheLaunch)
	ask := inVM()
	ask["effort"] = "high"
	id := b.startBegins(t, f.agent, ask)
	first := b.fails(t, id, "folder_unavailable")
	vm := f.onlyVM(t)
	f.creating(nil)
	refused := func(name string, status int, code, sentence string) {
		t.Helper()
		next := cloneID()
		if got, view, raw := b.again(t, id, next, ""); got != status || view.Code != code || view.Sentence != sentence {
			t.Errorf("%s: %d %s", name, got, raw)
		}
		if got := b.startEnds(t, id); !got.CanRetry || !reflect.DeepEqual(got.Steps, first.Steps) || got.Sentence != first.Sentence {
			t.Errorf("%s: the start is now %+v", name, got)
		}
		if _, _, raw := b.do(t, b.cookie, "GET", "/api/v2/terminal/sessions", ""); !strings.Contains(raw, `"starts":[{"requestId":"`+id) {
			t.Errorf("%s: the listing: %s", name, raw)
		}
		if reserved, err := f.st.SessionStartReservedFor(f.uid, next); reserved || err != nil || f.srv.s.startKnown(f.uid, next) {
			t.Errorf("%s: the refused retry is held (%v)", name, err)
		}
	}
	f.peers[vm.ID].Close()
	refused("the VM is offline", 503, "machine_unavailable", "That machine is reconnecting. Try again in a moment.")
	// It is the VM's reet that is too old, not its machine's.
	f.connect(t, vm.ID, repoCloneCaps())
	refused("the VM has an older reet", 409, "launch_option_unsupported", "Update reet on that machine to use that option.")
	caps := repoCloneCaps()
	newer(&caps)
	caps.Tools = []string{"codex"}
	f.connect(t, vm.ID, caps)
	refused("its agent was removed from the VM", 422, "tool_not_installed", "That agent isn't installed on that machine.")
	caps.Tools = repoCloneCaps().Tools
	f.connect(t, vm.ID, caps)
	for i := range maxStartsRunning {
		key := startKey(f.uid, strconv.Itoa(i))
		if _, fresh, err := f.srv.s.sessionStarts.add(key, heldStart{phase: startStopping}); !fresh || err != nil {
			t.Fatal(fresh, err)
		}
		defer f.srv.s.sessionStarts.drop(key)
	}
	refused("the account's starts are all running", 429, "start_limit", sentenceStartLimit())
	// Its project may be there yet, so no other VM is made for it.
	db, err := sql.Open("sqlite", "file:"+filepath.Join(f.st.Path(), "reet.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`UPDATE folder_projects SET version='torn'`); err != nil {
		t.Fatal(err)
	}
	refused("its project cannot be read", 500, "server_error", "reet couldn't do that just now. Try again.")
	if makes := f.vmMakesSent(); len(makes) != 1 {
		t.Errorf("studio was asked for %+v", makes)
	}
}

func TestOnlyABrowsersStartIsTriedAgain(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady, refuse: func(string) terminalproto.Body {
		return terminalproto.VMMakeResult{Reason: terminalproto.VMMakeFailed, Detail: "No space left."}
	}})
	b := f.browser()
	for _, by := range []string{"mcp", "gaffer", "machine"} {
		in := sessionStartInput{RequestID: cloneID(), Machine: f.agent, Repo: "acme/site", Where: "vm", Tool: "opencode", Prompt: "Hi", By: by}
		f.startAndWait(t, in)
		if view := b.startEnds(t, in.RequestID); view.State != "failed" || view.CanRetry || view.CanCopy {
			t.Errorf("%s: %+v", by, view)
		}
		b.cannotBeTriedAgain(t, in.RequestID, "")
	}
	// A browser's own can be only once it has failed.
	onIt := map[string]any{"where": "machine", "tool": "claude", "dir": "/home/tester/app"}
	started := b.startBegins(t, f.agent, onIt)
	b.starts(t, started, f.agent)
	b.cannotBeTriedAgain(t, started, "")
	for phase, want := range map[string]bool{startStarting: false, startPaused: false, startStopping: false, startStopped: false, startFailed: true} {
		id := cloneID()
		if _, _, err := f.srv.s.sessionStarts.add(startKey(f.uid, id), heldStart{in: sessionStartInput{RequestID: id, By: "browser"}, phase: phase, ended: time.Now()}); err != nil {
			t.Fatal(err)
		}
		if _, out, raw := b.do(t, b.cookie, "GET", startsPath+"/"+id, ""); out["canRetry"] != want {
			t.Errorf("%s: %s", phase, raw)
		}
		if !want {
			b.cannotBeTriedAgain(t, id, "")
		}
		f.srv.s.sessionStarts.drop(startKey(f.uid, id))
	}
	if status, view, raw := b.again(t, cloneID(), cloneID(), ""); status != http.StatusNotFound || view.Code != "start_not_held" {
		t.Error(status, raw)
	}
	if status, _, raw := b.again(t, started, "not an id", ""); status != http.StatusBadRequest {
		t.Error(status, raw)
	}
}

// The VM made for a start may be asleep when it is tried again. A stop while it is woken removes it like any other, also
// when it will not wake, or says that it is still there.
func TestStopWhileTryAgainWakesTheVM(t *testing.T) {
	const machine = "machine stopped, code waiting, skills waiting, agent waiting"
	wakes := func(t *testing.T) (f *browseAPI, vm store.SyncAgent, id string) {
		t.Helper()
		answersWithin(t, 20*time.Millisecond)
		f, id = pausedOnYOLO(t)
		f.srv.s.sessionStarts.active.Wait()
		vm = f.onlyVM(t)
		f.peers[vm.ID].Close()
		if err := f.st.MarkVMKept(f.uid, vm.ID, vmKeptBecause, 1<<30, time.Now().UnixMilli()); err != nil {
			t.Fatal(err)
		}
		caps := vmCloneCaps()
		vmReady(&caps)
		caps.VMAgain = true
		f.connect(t, f.agent, caps)
		f.answering(func(body terminalproto.Body) terminalproto.Body {
			if _, ok := body.(terminalproto.VMEnd); ok {
				return terminalproto.VMEndResult{}
			}
			return nil
		})
		id = f.browser().triedAgain(t, id, "")
		f.waitHeld(t, 1)
		f.browser().stopBegins(t, id)
		return f, vm, id
	}
	t.Run("and it will not wake", func(t *testing.T) {
		f, _, id := wakes(t)
		f.release(t, terminalproto.VMMakeResult{Reason: terminalproto.VMMakeFailed, Detail: "No space left."})
		f.stoppedWithNothingLeft(t, id, machine)
	})
	t.Run("and it wakes", func(t *testing.T) {
		f, vm, id := wakes(t)
		f.connect(t, vm.ID, repoCloneCaps())
		f.release(t, terminalproto.VMMakeResult{})
		f.stoppedWithNothingLeft(t, id, "machine done, code done, skills done, agent stopped")
	})
	t.Run("and its machine goes", func(t *testing.T) {
		f, vm, id := wakes(t)
		f.peers[f.agent].Close()
		name, _, _ := strings.Cut(vm.Host, ".")
		if got := f.browser().stopEnds(t, id); got.State != "stopped" || got.Sentence != sentenceVMLeft(name, "studio") {
			t.Fatalf("the start: %+v", got)
		}
	})
}

// The VM made for a start is its own in every try, and goes when the last of them is stopped.
func TestStopAfterTryAgainRemovesTheVM(t *testing.T) {
	skillsLate(t)
	answersWithin(t, 20*time.Millisecond)
	f := skillsVMFixture(t)
	b := f.browser()
	id := b.startBegins(t, f.agent, inVM())
	f.srv.s.sessionStarts.active.Wait()
	b.fails(t, id, "pause_expired")
	id = b.triedAgain(t, id, "")
	f.srv.s.sessionStarts.active.Wait()
	b.fails(t, id, "pause_expired")
	answersWithin(t, time.Hour)
	id = b.triedAgain(t, id, "")
	asks := b.pausesOn(t, id, "skills", "Its skills had not arrived.", "machine done, code done, skills paused, agent waiting")
	if vm := f.onlyVM(t); asks.VM == nil || *asks.VM != (startMachine{vm.ID, vm.Host}) {
		t.Fatalf("the start: %+v", asks)
	}
	b.stopBegins(t, id)
	f.stoppedWithNothingLeft(t, id, "machine done, code done, skills stopped, agent waiting")
}

// dismisses asks for a start to be let go of, as its page does.
func (f *launchAPI) dismisses(t *testing.T, id string) (int, map[string]any) {
	t.Helper()
	code, out, _ := f.do(t, f.cookie, "POST", startsPath+"/"+id+"/dismiss", "")
	return code, out
}

func (f *launchAPI) dismissed(t *testing.T, id string) {
	t.Helper()
	if code, out := f.dismisses(t, id); code != http.StatusNoContent {
		t.Fatal(code, out)
	}
}

func TestDismissForgetsAStart(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady, refuse: func(string) terminalproto.Body { return nil }})
	b := f.browser()
	listed := func() int {
		t.Helper()
		_, out, _ := b.do(t, b.cookie, "GET", "/api/v2/terminal/sessions", "")
		return len(out["starts"].([]any))
	}
	noSpace := terminalproto.VMMakeResult{Reason: terminalproto.VMMakeFailed, Detail: "No space left."}
	running := func(id string) {
		t.Helper()
		if code, out := b.dismisses(t, id); code != http.StatusConflict || out["code"] != "start_running" || out["error"] != "This start is still running. Stop it first." {
			t.Fatal(code, out)
		}
	}
	t.Run("a browser's", func(t *testing.T) {
		id := b.startBegins(t, f.agent, inVM())
		f.waitHeld(t, 1)
		running(id)
		f.release(t, noSpace)
		b.fails(t, id, "vm_failed")
		if n := listed(); n != 1 {
			t.Fatalf("%d are listed", n)
		}
		// Also once terminals are switched off, as archiving a session is.
		off := false
		f.srv.s.terminalOverride.Store(&off)
		b.dismissed(t, id)
		b.dismissed(t, id)
		f.srv.s.terminalOverride.Store(nil)
		if code, out, _ := b.do(t, b.cookie, "GET", startsPath+"/"+id, ""); code != http.StatusNotFound || out["code"] != "start_not_held" || listed() != 0 {
			t.Fatal(code, out)
		}
	})
	t.Run("one that waits for an answer", func(t *testing.T) {
		f, id := pausedOnYOLO(t)
		if code, out := f.browser().dismisses(t, id); code != http.StatusConflict || out["code"] != "start_running" {
			t.Fatal(code, out)
		}
	})
	// Its caller asks again with its request id until it hears how the start ended.
	t.Run("one that MCP asked for", func(t *testing.T) {
		in := sessionStartInput{RequestID: cloneID(), Machine: f.agent, Repo: "acme/site", Where: "vm", Tool: "opencode", Prompt: "Hi", By: "mcp"}
		if _, err := f.srv.s.startAgentSession(f.uid, in); err != nil {
			t.Fatal(err)
		}
		f.waitHeld(t, 1)
		running(in.RequestID)
		f.release(t, noSpace)
		want := f.startAndWait(t, in)
		if n := listed(); want.State != "failed" || n != 1 {
			t.Fatalf("%d are listed, the start %+v", n, want)
		}
		b.dismissed(t, in.RequestID)
		b.dismissed(t, in.RequestID)
		if got, err := f.srv.s.startAgentSession(f.uid, in); err != nil || !reflect.DeepEqual(got, want) || listed() != 0 {
			t.Fatalf("its caller is told %+v %v", got, err)
		}
		f.srv.s.sessionStarts.sweep(time.Now().Add(9 * time.Minute))
		if !f.srv.s.startKnown(f.uid, in.RequestID) {
			t.Fatal("it went before its ten minutes")
		}
		f.srv.s.sessionStarts.sweep(time.Now().Add(11 * time.Minute))
		if f.srv.s.startKnown(f.uid, in.RequestID) {
			t.Fatal("it is held after ten minutes")
		}
	})
	t.Run("another account's", func(t *testing.T) {
		id := b.startBegins(t, f.agent, inVM())
		f.waitHeld(t, 1)
		f.release(t, noSpace)
		b.fails(t, id, "vm_failed")
		other, err := f.st.CreateUser("dismiss-other@example.test", "Other", "member", "hash")
		if err != nil {
			t.Fatal(err)
		}
		stranger := terminalLogin(t, f.st, other.ID)
		if code, _, raw := b.do(t, stranger, "POST", startsPath+"/"+id+"/dismiss", ""); code != http.StatusNoContent || !f.srv.s.startKnown(f.uid, id) {
			t.Error(code, raw)
		}
		if code, out, raw := b.do(t, stranger, "POST", startsPath+"/"+id+"/retry", map[string]any{"requestId": cloneID()}); code != http.StatusNotFound || out["code"] != "start_not_held" || !f.srv.s.startKnown(f.uid, id) {
			t.Error(code, raw)
		}
	})
}
