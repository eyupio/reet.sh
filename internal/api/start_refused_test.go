package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// rows is what the sidebar has of the account: its sessions and its starts.
func (f *launchAPI) rows(t *testing.T) (sessions []store.TerminalSession, starts []startView) {
	t.Helper()
	var all struct {
		Sessions []store.TerminalSession
		Starts   []startView
	}
	if code, _, raw := f.do(t, f.cookie, "GET", "/api/v2/terminal/sessions", ""); code != 200 || json.Unmarshal([]byte(raw), &all) != nil {
		t.Fatalf("the listing: %d %s", code, raw)
	}
	return all.Sessions, all.Starts
}

// lists checks which sessions, by their states, and how many starts the account's listing has.
func (f *launchAPI) lists(t *testing.T, starts int, states ...terminalproto.SessionState) {
	t.Helper()
	sessions, held := f.rows(t)
	got := []terminalproto.SessionState{}
	for _, s := range sessions {
		got = append(got, s.State)
	}
	if len(held) != starts || !reflect.DeepEqual(got, append([]terminalproto.SessionState{}, states...)) {
		t.Errorf("listed are %d starts and the sessions %v, not %d and %v", len(held), got, starts, states)
	}
}

// failsAlone waits until start id has failed, and checks that at that very moment none of its sessions is listed.
func (f *launchAPI) failsAlone(t *testing.T, id string) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; {
		if h, _ := f.srv.s.sessionStarts.get(startKey(f.uid, id)); h.phase == startFailed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the start never failed")
		}
	}
	f.lists(t, 1)
}

func TestTheSessionOfARefusedStartIsNotListed(t *testing.T) {
	for name, ask := range map[string]func() map[string]any{"on the machine itself": onStudio, "in a VM made for it": inVM} {
		t.Run("a browser's "+name, func(t *testing.T) {
			f := serverStarts(t, vmCloneHost{caps: vmReady})
			b := f.browser()
			f.creating(refusesTheLaunch)
			id := cloneID()
			body := launchBody(f.agent, id, ask())
			if code, _, raw := b.do(t, b.cookie, "POST", startsPath, body); code != http.StatusAccepted {
				t.Fatal(code, raw)
			}
			b.failsAlone(t, id)
			first := b.fails(t, id, "folder_unavailable")
			if first.Session != nil || first.Uncertain || first.Sentence != "That folder isn't available on that machine." {
				t.Errorf("the start: %+v", first)
			}
			h, _ := f.srv.s.sessionStarts.get(startKey(f.uid, id))
			agent := h.agent()
			// Its record stays: only the list is without it.
			if op, err := f.st.TerminalOperationFor(f.uid, agent, "create", id); err != nil || op.State != "failed" || op.Code != terminalproto.LaunchFailed {
				t.Errorf("the create on record: %+v %v", op, err)
			}
			// The same request once more is the same start, and asks for nothing.
			if code, out, raw := b.do(t, b.cookie, "POST", startsPath, body); code != http.StatusOK || out["state"] != "failed" || out["sentence"] != first.Sentence || len(f.createsSent()) != 1 {
				t.Error(code, raw)
			}
			f.creating(nil)
			b.starts(t, b.triedAgain(t, id, ""), agent)
			b.lists(t, 0, terminalproto.Running)
			if sent := f.createsSent(); len(sent) != 2 {
				t.Errorf("asked for %+v", sent)
			}
		})
	}
	t.Run("a terminal's, once it is dismissed", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{})
		b := f.browser()
		f.creating(refusesTheLaunch)
		id := b.startBegins(t, f.agent, map[string]any{"where": "machine"})
		b.failsAlone(t, id)
		b.dismissed(t, id)
		b.lists(t, 0)
	})
	for _, by := range []string{"mcp", "gaffer", "machine"} {
		for _, where := range []string{"machine", "vm"} {
			t.Run(by+"'s, "+where, func(t *testing.T) {
				f := serverStarts(t, vmCloneHost{caps: vmReady})
				f.creating(refusesTheLaunch)
				in := sessionStartInput{RequestID: cloneID(), Machine: f.agent, ProjectID: f.savedLike(t, "acme/site").ID, Where: where, Tool: "opencode", Prompt: "Hi", By: by}
				if _, err := f.srv.s.startAgentSession(f.uid, in); err != nil {
					t.Fatal(err)
				}
				f.browser().failsAlone(t, in.RequestID)
				got := f.startAndWait(t, in)
				if got.State != "failed" || !strings.Contains(got.Sentence, "The session did not start: machine could not start that agent") || got.Session != nil {
					t.Errorf("its caller is told %+v", got)
				}
				if again := f.startAndWait(t, in); !reflect.DeepEqual(again, got) || len(f.createsSent()) != 1 {
					t.Errorf("asked again, its caller is told %+v", again)
				}
			})
		}
	}
	// It is asked for twice: with the starred effort, and then without.
	t.Run("one that was asked for twice", func(t *testing.T) {
		m := newStartMatrix(t)
		m.starDefault(t)
		m.mu.Lock()
		m.reply = func(terminalproto.Create) terminalproto.Body {
			return terminalproto.Result{Code: terminalproto.ACPUnavailable, Detail: terminalproto.ACPEffortUnconfirmedDetail}
		}
		m.mu.Unlock()
		args := map[string]any{"machine": m.agent.ID, "agent": "opencode", "where": "machine", "folder": matrixDir, "prompt": matrixPrompt}
		if out, err := startAsGafferAndWait(gaffer.WithToolCall(context.Background(), "conversation-1", "turn-1"), m.srv.s, m.uid, args); err == nil || len(m.sent()) != 2 {
			t.Fatalf("the start: %v %v, asked for %+v", out, err, m.sent())
		}
		if sessions, err := m.st.TerminalSessionsFor(m.uid); err != nil || len(sessions) != 0 {
			t.Errorf("listed: %+v %v", sessions, err)
		}
	})
	// Its machine refuses the starred effort, and starts it without.
	t.Run("the first of one that started without its effort", func(t *testing.T) {
		m := newStartMatrix(t)
		m.starDefault(t)
		m.mu.Lock()
		m.reply = func(op terminalproto.Create) terminalproto.Body {
			if op.Effort != "" {
				return terminalproto.Result{Code: terminalproto.ACPUnavailable, Detail: terminalproto.ACPEffortUnconfirmedDetail}
			}
			return terminalproto.SessionChanged{State: terminalproto.Running}
		}
		m.mu.Unlock()
		args := map[string]any{"machine": m.agent.ID, "agent": "opencode", "where": "machine", "folder": matrixDir, "prompt": matrixPrompt}
		out, err := startAsGafferAndWait(gaffer.WithToolCall(context.Background(), "conversation-1", "turn-1"), m.srv.s, m.uid, args)
		if err != nil || len(m.sent()) != 2 {
			t.Fatalf("the start: %v %v, asked for %+v", out, err, m.sent())
		}
		if sessions, err := m.st.TerminalSessionsFor(m.uid); err != nil || len(sessions) != 1 || sessions[0].ID != out["session"].(map[string]any)["id"] {
			t.Errorf("listed: %+v %v, and it started %v", sessions, err, out["session"])
		}
	})
	// What became of the create was not known at first. Asked for it again, its machine's refusal is on record.
	t.Run("an uncertain one, tried again", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{})
		b, id := f.browser(), f.losesTheReply(t, onStudio())
		b.lists(t, 1, terminalproto.Creating)
		if err := f.st.FailTerminalCreateFor(f.uid, f.agent, id, f.peers[f.agent].Generation, terminalproto.LaunchFailed); err != nil {
			t.Fatal(err)
		}
		f.connect(t, f.agent, repoCloneCaps())
		id = b.triedAgain(t, id, "")
		b.failsAlone(t, id)
		if got := b.fails(t, id, "folder_unavailable"); got.Uncertain || got.Session != nil || len(f.createsSent()) != 1 {
			t.Errorf("the start: %+v, asked for %+v", got, f.createsSent())
		}
		b.starts(t, b.triedAgain(t, id, ""), f.agent)
		b.lists(t, 0, terminalproto.Running)
	})
}

const mayHaveStarted = "We didn't hear back, so the agent may have started. Check your sessions before retrying."

// Its machine never said what became of a create: whoever asked is not told that nothing started, or would ask for a
// second agent.
func TestACallerIsToldThatItsSessionMayHaveStarted(t *testing.T) {
	starred := func(caps *terminalproto.Capabilities) {
		caps.AgentsV2, caps.ACPLiveControls, caps.ACPStartOptions = true, true, true
	}
	for _, where := range []string{"machine", "vm"} {
		for name, asked := range map[string]int{"the first create": 1, "the second create": 2} {
			t.Run(name+", "+where, func(t *testing.T) {
				f := serverStarts(t, vmCloneHost{guest: starred, caps: func(caps *terminalproto.Capabilities) { starred(caps); vmReady(caps) }})
				b := f.browser()
				(&startMatrix{launchAPI: b}).starDefault(t)
				f.creating(func(c terminalproto.Create) terminalproto.Body {
					if asked == 2 && c.Effort != "" {
						return terminalproto.Result{Code: terminalproto.ACPUnavailable, Detail: terminalproto.ACPEffortUnconfirmedDetail}
					}
					return terminalproto.Result{Code: terminalproto.Unavailable}
				})
				in := sessionStartInput{RequestID: cloneID(), Machine: f.agent, ProjectID: f.savedLike(t, "acme/site").ID, Where: where, Tool: "opencode", Prompt: "Hi", By: "mcp"}
				got, want := f.startAndWait(t, in), mayHaveStarted
				if where == "vm" {
					want = "reet made the reet microVM " + f.onlyVM(t).Host + ". " + want
				}
				if got.State != "failed" || got.Sentence != want || len(f.createsSent()) != asked {
					t.Errorf("its caller is told %+v, and its machine was asked for %+v", got, f.createsSent())
				}
				if view := b.startEnds(t, in.RequestID); !view.Uncertain || view.Session == nil || view.Sentence != want {
					t.Errorf("the start: %+v", view)
				}
				b.lists(t, 1, terminalproto.Creating)
			})
		}
	}
}

// Its machine answered, and no agent runs: whoever asked is told so, and not that it started.
func TestASessionThatIsNotThereHasNotStarted(t *testing.T) {
	const refused = "That machine refused to start the agent. Check the machine, then try again."
	for name, c := range map[string]struct {
		by       string
		answer   terminalproto.Body
		sentence string
		listed   []terminalproto.SessionState
	}{
		"denied":            {"mcp", terminalproto.Result{Code: terminalproto.Denied}, refused, nil},
		"a conflict":        {"gaffer", terminalproto.Result{Code: terminalproto.Conflict}, refused, nil},
		"failed":            {"machine", terminalproto.Result{Code: terminalproto.Failed}, refused, nil},
		"not found":         {"mcp", terminalproto.Result{Code: terminalproto.NotFound}, sentenceAgentLost, []terminalproto.SessionState{terminalproto.Lost}},
		"lost":              {"gaffer", terminalproto.SessionChanged{State: terminalproto.Lost}, sentenceAgentLost, []terminalproto.SessionState{terminalproto.Lost}},
		"still creating it": {"machine", terminalproto.SessionChanged{State: terminalproto.Creating}, mayHaveStarted, []terminalproto.SessionState{terminalproto.Creating}},
	} {
		t.Run(name, func(t *testing.T) {
			f := serverStarts(t, vmCloneHost{caps: vmReady})
			f.creating(func(terminalproto.Create) terminalproto.Body { return c.answer })
			in := sessionStartInput{RequestID: cloneID(), Machine: f.agent, ProjectID: f.savedLike(t, "acme/site").ID, Where: "machine", Tool: "opencode", Prompt: "Hi", By: c.by}
			if got := f.startAndWait(t, in); got.State != "failed" || got.Sentence != c.sentence || got.Session != nil || got.Already {
				t.Errorf("its caller is told %+v", got)
			}
			f.browser().lists(t, 1, c.listed...)
		})
	}
	t.Run("in a VM made for it", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: vmReady})
		f.creating(func(terminalproto.Create) terminalproto.Body { return terminalproto.Result{Code: terminalproto.Denied} })
		in := sessionStartInput{RequestID: cloneID(), Machine: f.agent, ProjectID: f.savedLike(t, "acme/site").ID, Where: "vm", Tool: "opencode", Prompt: "Hi", By: "mcp"}
		if got := f.startAndWait(t, in); got.State != "failed" || !strings.Contains(got.Sentence, "could not start in it. "+refused+" reet removes the VM") {
			t.Errorf("its caller is told %+v", got)
		}
	})
}

// Its machine took the create, or may have: the session can come back when that machine does, and stays in sight.
func TestTheSessionOfACreateThatWasNotRefusedStaysListed(t *testing.T) {
	answers := func(body terminalproto.Body) func(terminalproto.Create) terminalproto.Body {
		return func(terminalproto.Create) terminalproto.Body { return body }
	}
	shell := map[string]any{"where": "machine"}
	for name, c := range map[string]struct {
		ask      map[string]any
		answer   terminalproto.Body
		state    terminalproto.SessionState
		sentence string
	}{
		"an agent that is lost":               {onStudio(), terminalproto.SessionChanged{State: terminalproto.Lost}, terminalproto.Lost, sentenceAgentLost},
		"a chat that is lost":                 {aChat(), terminalproto.SessionChanged{State: terminalproto.Lost}, terminalproto.Lost, sentenceAgentLost},
		"a terminal that is lost":             {shell, terminalproto.SessionChanged{State: terminalproto.Lost}, terminalproto.Lost, sentenceShellLost},
		"its machine could not say":           {onStudio(), terminalproto.Result{Code: terminalproto.Unavailable}, terminalproto.Creating, sentenceNeverHeard},
		"its machine could not say of a chat": {aChat(), terminalproto.Result{Code: terminalproto.Unavailable}, terminalproto.Creating, sentenceNeverHeard},
	} {
		t.Run(name, func(t *testing.T) {
			f := serverStarts(t, vmCloneHost{caps: func(caps *terminalproto.Capabilities) { caps.RepoClone = true }})
			b := f.browser()
			f.creating(answers(c.answer))
			got := b.startEnds(t, b.startBegins(t, f.agent, c.ask))
			if got.State != "failed" || got.Sentence != c.sentence {
				t.Fatalf("the start: %+v", got)
			}
			b.lists(t, 1, c.state)
			if sessions, _ := b.rows(t); got.Session == nil || got.Session.ID != sessions[0].ID {
				t.Errorf("it names %+v, and its session is %+v", got.Session, sessions)
			}
			b.dismissed(t, got.RequestID)
			b.lists(t, 0, c.state)
		})
	}
	t.Run("a chat that comes back", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: func(caps *terminalproto.Capabilities) { caps.RepoClone = true }})
		b := f.browser()
		f.creating(answers(terminalproto.SessionChanged{State: terminalproto.Lost}))
		b.fails(t, b.startBegins(t, f.agent, aChat()), "")
		sessions, _ := b.rows(t)
		if len(sessions) != 1 {
			t.Fatalf("the sessions: %+v", sessions)
		}
		if err := f.st.ObserveTerminalStateFor(f.uid, f.agent, sessions[0].ID, f.peers[f.agent].Generation, terminalproto.Running, nil); err != nil {
			t.Fatal(err)
		}
		b.lists(t, 1, terminalproto.Running)
	})
	for name, ran := range map[string]bool{"it is not there": false, "it ran and has ended": true} {
		t.Run("asked for again, "+name, func(t *testing.T) {
			f := serverStarts(t, vmCloneHost{})
			b, id := f.browser(), f.losesTheReply(t, onStudio())
			state := terminalproto.Lost
			if f.reports(t, ""); ran {
				f.reports(t, terminalproto.Running)
			}
			f.connect(t, f.agent, repoCloneCaps())
			if ran {
				for _, state = range []terminalproto.SessionState{terminalproto.EndRequested, terminalproto.Ended} {
					if err := f.st.ObserveTerminalStateFor(f.uid, f.agent, f.alive[0].ID, f.peers[f.agent].Generation, state, nil); err != nil {
						t.Fatal(err)
					}
				}
			}
			if got := b.fails(t, b.triedAgain(t, id, ""), ""); got.Sentence != sentenceSessionOver {
				t.Fatalf("the start: %+v", got)
			}
			b.lists(t, 1, state)
		})
	}
}

// An agent's start is asked for twice when the starred effort is refused. From then on the second session is its own.
func TestAStartAsksForTheSessionThatItAskedForLast(t *testing.T) {
	asked := func(t *testing.T) (m *startMatrix, id string, answer func(terminalproto.Body)) {
		t.Helper()
		m = newStartMatrix(t)
		m.starDefault(t)
		wait := make(chan terminalproto.Body, 1)
		answer = func(body terminalproto.Body) { wait <- body }
		t.Cleanup(func() { m.peer.Close(); close(wait) })
		m.mu.Lock()
		m.reply = func(op terminalproto.Create) terminalproto.Body {
			if op.Effort != "" {
				return terminalproto.Result{Code: terminalproto.ACPUnavailable, Detail: terminalproto.ACPEffortUnconfirmedDetail}
			}
			return <-wait
		}
		m.mu.Unlock()
		id = cloneID()
		if _, err := m.srv.s.startAgentSession(m.uid, sessionStartInput{RequestID: id, Machine: m.agent.ID, Folder: matrixDir, Where: "machine", Tool: "opencode", Prompt: matrixPrompt, By: "mcp"}); err != nil {
			t.Fatal(err)
		}
		m.waitSent(t, 2)
		return m, id, answer
	}
	// one checks that the start has one row, and that its session is in state.
	one := func(t *testing.T, m *startMatrix, state terminalproto.SessionState) startView {
		t.Helper()
		m.lists(t, 1, state)
		sessions, starts := m.rows(t)
		if len(sessions) != 1 || len(starts) != 1 || starts[0].Session == nil || *starts[0].Session != (startSession{sessions[0].ID, m.agent.ID, sessions[0].Title}) {
			t.Fatalf("the start %+v and the sessions %+v", starts, sessions)
		}
		return starts[0]
	}
	t.Run("while it waits, and once it runs", func(t *testing.T) {
		m, id, answer := asked(t)
		if got := one(t, m, terminalproto.Creating); got.State != "starting" {
			t.Errorf("the start: %+v", got)
		}
		answer(terminalproto.SessionChanged{State: terminalproto.Running})
		if got := m.startEnds(t, id); got.State != "started" {
			t.Errorf("the start: %+v", got)
		}
		m.lists(t, 0, terminalproto.Running)
	})
	t.Run("refused as well", func(t *testing.T) {
		m, id, answer := asked(t)
		answer(terminalproto.Result{Code: terminalproto.LaunchFailed})
		m.failsAlone(t, id)
		if got := m.startEnds(t, id); got.Uncertain || got.Session != nil {
			t.Errorf("the start: %+v", got)
		}
	})
	t.Run("never answered, and then lost", func(t *testing.T) {
		m, id, answer := asked(t)
		m.peer.Close()
		answer(nil)
		if got := m.startEnds(t, id); got.State != "failed" || !got.Uncertain {
			t.Errorf("the start: %+v", got)
		}
		one(t, m, terminalproto.Creating)
		// Only a person at the page tries a start again; its caller asks for it under the same id.
		if code, view, raw := m.again(t, id, cloneID(), ""); code != http.StatusConflict || view.Sentence != errRetryUnavailable.sentence {
			t.Error(code, raw)
		}
		caps, err := m.st.RemoteCapabilitiesFor(m.uid, m.agent.ID)
		if err != nil {
			t.Fatal(err)
		}
		if err := m.connect(t, m.agent, caps.Capabilities).Synchronize(t.Context()); err != nil {
			t.Fatal(err)
		}
		if got := one(t, m, terminalproto.Lost); got.State != "failed" {
			t.Errorf("the start: %+v", got)
		}
		if again, err := m.srv.s.startAgentSession(m.uid, sessionStartInput{RequestID: id, By: "mcp"}); err != nil || again.State != "failed" || again.Sentence != mayHaveStarted || len(m.sent()) != 2 {
			t.Errorf("asked for again: %+v %v, and its machine for %+v", again, err, m.sent())
		}
	})
}

// writes changes the store's own file, for what cannot be had through the store.
func (f *browseAPI) writes(t *testing.T, statement string, args ...any) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(f.st.Path(), "reet.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(statement, args...); err != nil {
		t.Fatal(err)
	}
}

func TestARefusedStartSaysTheSameWhenItsSessionCannotBeRemoved(t *testing.T) {
	for name, c := range map[string]struct{ broken, said string }{
		"its archive cannot be written": {`CREATE TRIGGER full BEFORE INSERT ON terminal_session_archives BEGIN SELECT RAISE(ABORT,'no room'); END`, "no room"},
		"its create cannot be read": {`CREATE TRIGGER torn AFTER UPDATE OF state ON terminal_operations WHEN NEW.state='failed'
			BEGIN UPDATE terminal_operations SET parameters='torn' WHERE request_id=NEW.request_id; END`, terminalproto.ErrInvalid.Error()},
	} {
		t.Run(name, func(t *testing.T) {
			f := serverStarts(t, vmCloneHost{})
			b, logs := f.browser(), captureLog(t)
			f.writes(t, c.broken)
			f.creating(refusesTheLaunch)
			id := b.startBegins(t, f.agent, onStudio())
			if got := b.fails(t, id, "folder_unavailable"); got.Sentence != "That folder isn't available on that machine." || got.Uncertain {
				t.Errorf("the start: %+v", got)
			}
			b.lists(t, 1, terminalproto.Lost)
			if said := logs.String(); !strings.Contains(said, id) || !strings.Contains(said, c.said) {
				t.Errorf("the log: %q", said)
			}
		})
	}
	t.Run("nothing was asked for", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{})
		logs := captureLog(t)
		in := sessionStartInput{RequestID: cloneID(), Machine: f.agent, ProjectID: f.savedLike(t, "acme/site").ID, Where: "machine", Tool: "cline", Prompt: "Hi", By: "mcp"}
		if got := f.startAndWait(t, in); got.State != "failed" || len(f.createsSent()) != 0 {
			t.Errorf("the start: %+v", got)
		}
		if said := logs.String(); strings.Contains(said, "could not remove") {
			t.Errorf("the log: %q", said)
		}
	})
}

// refusedOn has a start on the VM vm refused, whose session is then out of history.
func (f *browseAPI) refusedOn(t *testing.T, vm string) {
	t.Helper()
	f.creating(refusesTheLaunch)
	f.browser().fails(t, f.browser().startBegins(t, vm, inNamedVM()), "folder_unavailable")
	f.srv.s.sessionStarts.active.Wait()
}

// Whether a VM was used cannot be read: it is kept, and looked at again.
func TestAVMWhoseSessionsCannotBeReadIsKept(t *testing.T) {
	const torn, whole = `UPDATE terminal_sessions SET updated_at='torn' WHERE agent_id=?`, `UPDATE terminal_sessions SET updated_at=1 WHERE agent_id=?`
	t.Run("one whose work is all on GitHub", func(t *testing.T) {
		f, vm, _ := vmHoldingWork(t, vmEndCaps(), terminalproto.VMEndResult{})
		f.vmAnswers(cleanClone(), terminalproto.VMEndResult{})
		f.refusedOn(t, vm.ID)
		f.writes(t, torn, vm.ID)
		f.srv.s.sweepTemporaryProjects(later())
		if sent := f.vmEndsSent(); len(sent) != 0 {
			t.Fatalf("its host was asked %+v", sent)
		}
		f.writes(t, whole, vm.ID)
		f.srv.s.sweepTemporaryProjects(later())
		if sent := f.vmEndsSent(); len(sent) != 1 {
			t.Fatalf("its host was asked %+v", sent)
		}
	})
	t.Run("one that a folder was copied into", func(t *testing.T) {
		f, vm, _, _ := copiedVM(t, func(terminalproto.VMEnd) terminalproto.VMEndResult { return terminalproto.VMEndResult{} })
		f.refusedOn(t, vm.ID)
		f.writes(t, torn, vm.ID)
		f.srv.s.sweepTemporaryProjects(later())
		f.srv.s.sweepTemporaryProjects(later().Add(time5))
		if sent := f.vmEndsSent(); len(sent) != 0 {
			t.Fatalf("its host was asked %+v", sent)
		}
		f.writes(t, whole, vm.ID)
		f.idleTwice(t)
		if sent := f.vmEndsSent(); len(sent) != 1 {
			t.Fatalf("its host was asked %+v", sent)
		}
	})
	t.Run("one whose making never finished", func(t *testing.T) {
		f := vmDestroyFixture(t, vmEndCaps())
		f.answering(func(terminalproto.Body) terminalproto.Body { return terminalproto.VMEndResult{} })
		vm := f.addVM(t, f.agent, "vm-left")
		if err := f.st.VMMaking(f.uid, f.agent, "vm-left"); err != nil {
			t.Fatal(err)
		}
		f.connect(t, vm.ID, cloneRemoveCaps())
		f.refusedOn(t, vm.ID)
		f.writes(t, torn, vm.ID)
		f.srv.s.sweepUnfinishedVMs(time.Now().Add(vmMakingWait + time.Minute))
		if sent := f.vmEndsSent(); len(sent) != 0 {
			t.Fatalf("its host was asked %+v", sent)
		}
		if making, err := f.st.VMsMaking(); err != nil || len(making) != 1 {
			t.Errorf("not looked at again: %+v %v", making, err)
		}
	})
}

// A start that was refused in a VM has used it, whether or not its session is listed.
func TestARefusedStartDoesNotHurryTheCleanUpOfItsVM(t *testing.T) {
	t.Run("one that holds work", func(t *testing.T) {
		f, vm, _ := vmHoldingWork(t, vmEndCaps(), terminalproto.VMEndResult{})
		f.srv.s.sweepTemporaryProjects(later())
		f.refusedOn(t, vm.ID)
		f.srv.s.sweepTemporaryProjects(later().Add(temporaryGrace))
		if sent := f.vmEndsSent(); len(sent) != 0 {
			t.Fatalf("shut down at the first look after it was used: %+v", sent)
		}
		f.srv.s.sweepTemporaryProjects(later().Add(2 * temporaryGrace))
		if sent := f.vmEndsSent(); len(sent) != 1 {
			t.Fatalf("not shut down after the whole wait: %+v", f.sentRequests())
		}
	})
	t.Run("while its clone is looked at", func(t *testing.T) {
		f, vm, _ := vmHoldingWork(t, vmEndCaps(), terminalproto.VMEndResult{})
		f.srv.s.sweepTemporaryProjects(later())
		f.answering(func(body terminalproto.Body) terminalproto.Body {
			if _, ok := body.(terminalproto.VMEnd); !ok {
				f.refusedOn(t, vm.ID)
			}
			return cleanClone()
		})
		f.srv.s.sweepTemporaryProjects(later().Add(temporaryGrace))
		if sent := f.vmEndsSent(); len(sent) != 0 {
			t.Fatalf("ended on a look from before it was used: %+v", sent)
		}
	})
	t.Run("one whose making never finished", func(t *testing.T) {
		f := vmDestroyFixture(t, vmEndCaps())
		f.answering(func(terminalproto.Body) terminalproto.Body { return terminalproto.VMEndResult{} })
		vm := f.addVM(t, f.agent, "vm-left")
		if err := f.st.VMMaking(f.uid, f.agent, "vm-left"); err != nil {
			t.Fatal(err)
		}
		f.connect(t, vm.ID, cloneRemoveCaps())
		f.refusedOn(t, vm.ID)
		f.srv.s.sweepUnfinishedVMs(time.Now().Add(vmMakingWait + time.Minute))
		if sent := f.vmEndsSent(); len(sent) != 0 {
			t.Fatalf("its host was asked %+v", sent)
		}
	})
	// Nothing in it can be opened, so its record goes with it, and the start makes another.
	t.Run("one that is destroyed", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: vmReady})
		b := f.browser()
		f.creating(refusesTheLaunch)
		id := b.startBegins(t, f.agent, inVM())
		b.fails(t, id, "folder_unavailable")
		gone := f.onlyVM(t)
		if err := f.st.MarkVMGone(f.uid, gone.ID); err != nil {
			t.Fatal(err)
		}
		if left := f.enrolled(t); !reflect.DeepEqual(left, []string{"studio"}) {
			t.Errorf("still enrolled: %v", left)
		}
		f.creating(nil)
		if got := b.startEnds(t, b.triedAgain(t, id, "")); got.State != "started" || !got.VMRemade || got.Session.AgentID == gone.ID {
			t.Errorf("the start: %+v", got)
		}
	})
}
