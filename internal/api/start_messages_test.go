package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// takesMessages has a machine take messages for its chats' queues.
func takesMessages(caps *terminalproto.Capabilities) { caps.ACPLiveControls = true }

// aChat asks for an OpenCode chat in a folder of studio, which is there.
func aChat() map[string]any {
	return map[string]any{"where": "machine", "tool": "opencode", "structured": true, "dir": "/home/tester/site", "prompt": launchTestPrompt}
}

// says posts a message to start id, as its page does.
func (f *launchAPI) says(t *testing.T, id, message, text string) (int, map[string]any, string) {
	t.Helper()
	return f.do(t, f.cookie, "POST", startsPath+"/"+id+"/messages", map[string]any{"id": message, "text": text})
}

// told posts a message to start id, which must be taken, and returns the message's id.
func (f *launchAPI) told(t *testing.T, id, text string) string {
	t.Helper()
	message := cloneID()
	if code, out, raw := f.says(t, id, message, text); code != http.StatusOK || out["requestId"] != id || strings.Contains(raw, text) {
		t.Fatalf("the message %q: %d %s", text, code, raw)
	}
	return message
}

// holds is the text of each message that start id shows, with a ! after one that its chat's queue refused.
func (f *launchAPI) holds(t *testing.T, id string) []string {
	t.Helper()
	code, _, raw := f.do(t, f.cookie, "GET", startsPath+"/"+id, "")
	var view startView
	if err := json.Unmarshal([]byte(raw), &view); code != http.StatusOK || err != nil {
		t.Fatalf("the start: %d %s %v", code, raw, err)
	}
	texts := []string{}
	for _, m := range view.Messages {
		if m.Failed {
			m.Text += "!"
		}
		texts = append(texts, m.Text)
	}
	return texts
}

func (f *launchAPI) mustHold(t *testing.T, id string, want ...string) {
	t.Helper()
	if got := f.holds(t, id); !slices.Equal(got, want) {
		t.Fatalf("the start holds %q, not %q", got, want)
	}
}

// queue is what waits for the chat session's agent, in order. No message leaves it while its machine is busy.
func (f *browseAPI) queue(t *testing.T, session string) []store.TerminalQueuedMessage {
	t.Helper()
	queue, err := f.st.TerminalQueueFor(f.uid, session)
	if err != nil {
		t.Fatal(err)
	}
	return queue
}

func (f *browseAPI) mustQueue(t *testing.T, session string, want ...string) {
	t.Helper()
	got := []string{}
	for _, m := range f.queue(t, session) {
		got = append(got, m.Text)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("the chat's queue has %q, not %q", got, want)
	}
}

// createsWait has machines answer a create, as answer does or by running it, once the returned function is called. It is
// called by the end of the test at the latest.
func (f *browseAPI) createsWait(t *testing.T, answer func(terminalproto.Create) terminalproto.Body) (goOn func()) {
	t.Helper()
	wait := make(chan struct{})
	goOn = sync.OnceFunc(func() { close(wait) })
	t.Cleanup(goOn)
	f.creating(func(c terminalproto.Create) terminalproto.Body {
		<-wait
		if answer != nil {
			return answer(c)
		}
		return terminalproto.SessionChanged{State: terminalproto.Running}
	})
	return goOn
}

// controlled has machines answer what a chat's queue asks before it hands a message over as answer does.
func (f *browseAPI) controlled(answer func() terminalproto.Body) {
	f.mu.Lock()
	f.chatControl = answer
	f.mu.Unlock()
}

// isAsked waits until a chat's queue has asked a machine whether its agent is free, which asked is told.
func isAsked(t *testing.T, asked <-chan struct{}) {
	t.Helper()
	select {
	case <-asked:
	case <-time.After(5 * time.Second):
		t.Fatal("no message reached the chat's queue")
	}
}

func TestHeldMessagesFollowTheOpeningPrompt(t *testing.T) {
	t.Run("in a VM made for it", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: vmReady, guest: takesMessages})
		b, goOn := f.browser(), f.createsWait(t, nil)
		ask := inVM()
		ask["tool"], ask["structured"] = "opencode", true
		id := b.startBegins(t, f.agent, ask)
		b.told(t, id, "then the docs")
		f.waitCreates(t, 1)
		b.told(t, id, "then the changelog") // too late to stop it, and not to write to it
		b.told(t, id, "then rest")
		b.mustHold(t, id, "then the docs", "then the changelog", "then rest")
		if _, _, raw := b.do(t, b.cookie, "GET", "/api/v2/terminal/sessions", ""); !strings.Contains(raw, id) || strings.Contains(raw, "then the") {
			t.Fatalf("listed as %s", raw)
		}
		goOn()
		got := b.starts(t, id, f.onlyVM(t).ID)
		f.mustQueue(t, got.Session.ID, "then the docs", "then the changelog", "then rest")
		if creates := f.createsSent(); len(creates) != 1 || creates[0].Prompt != launchTestPrompt {
			t.Fatalf("asked for %+v", creates)
		}
		b.mustHold(t, id)
	})
	t.Run("written while it asked about YOLO", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: vmReady, guest: takesMessages})
		b := f.browser()
		b.allowYOLO(t)
		ask := inVM()
		ask["tool"], ask["structured"], ask["yolo"] = "opencode", true, true
		id := b.startBegins(t, f.agent, ask)
		b.pausesOn(t, id, "yolo", noYOLOThere, "machine done, code done, skills done, agent paused")
		b.told(t, id, "then the docs")
		b.mustHold(t, id, "then the docs")
		if status, _, raw := b.replies(t, id, "yolo"); status != http.StatusOK {
			t.Fatal(status, raw)
		}
		f.mustQueue(t, b.starts(t, id, f.onlyVM(t).ID).Session.ID, "then the docs")
	})
}

// A message that comes as the start becomes started is in the chat's queue once, or its page is told where to send it.
func TestAMessageAtTheMomentItStartsIsNeverLost(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: takesMessages})
	b := f.browser()
	// settled checks what became of a message, which was refused or not, once its start has the session.
	settled := func(t *testing.T, session, message string, refused bool) {
		t.Helper()
		times := 0
		for _, q := range f.queue(t, session) {
			if q.ID == message {
				times++
			}
		}
		if refused && times != 0 || !refused && times != 1 {
			t.Fatalf("a message is in the queue %d times, refused: %v", times, refused)
		}
	}
	t.Run("while its create is answered", func(t *testing.T) {
		lates := 0
		for range 10 {
			goOn, before := f.createsWait(t, nil), len(f.createsSent())
			id := b.startBegins(t, f.agent, aChat())
			f.waitCreates(t, before+1)
			var messages [10]string
			var late [10]map[string]any // what each that came late was answered
			var all sync.WaitGroup
			for i := range messages {
				messages[i] = cloneID()
				all.Go(func() {
					time.Sleep(time.Duration(i) * 2 * time.Millisecond) // spread over the time that it takes
					code, out, raw := b.says(t, id, messages[i], fmt.Sprint("message ", i))
					if code == http.StatusConflict && out["code"] == "start_ended" {
						late[i] = out
					} else if code != http.StatusOK {
						t.Error(code, raw)
					}
				})
			}
			goOn()
			all.Wait()
			session := b.starts(t, id, f.agent).Session.ID
			for i, message := range messages {
				settled(t, session, message, late[i] != nil)
				if late[i] == nil {
					continue
				}
				lates++
				start, _ := late[i]["start"].(map[string]any)
				if at, _ := start["session"].(map[string]any); at["id"] != session || at["agentId"] != f.agent {
					t.Fatalf("a message that came late is told of %v, not of %s", at, session)
				}
			}
		}
		t.Logf("%d of 100 came late", lates)
	})
	// The same with little but that moment in it: one message is being sent, and it was the last.
	t.Run("as the last is sent", func(t *testing.T) {
		late := 0
		f.creating(nil)
		session := b.starts(t, b.startBegins(t, f.agent, aChat()), f.agent).Session.ID
		out := startOutcome{session: map[string]any{"id": session, "agent_id": f.agent}}
		starts := &f.srv.s.sessionStarts
		wait := 3 * time.Millisecond // drawn to the moment itself by where each message fell
		for range 60 {
			id, message := cloneID(), cloneID()
			key := startKey(f.uid, id)
			h := heldStart{in: sessionStartInput{RequestID: id, By: "browser"}, plan: sessionPlan{launch: terminalLaunch{Structured: true}},
				phase: startStarting, messages: []startMessage{{ID: cloneID(), Text: "first"}}}
			if _, _, err := starts.add(key, h); err != nil {
				t.Fatal(err)
			}
			var err error
			var view startView
			var both sync.WaitGroup
			began := time.Now()
			both.Go(func() { f.srv.s.sendMessages(t.Context(), f.uid, key, out) })
			for range 3 {
				// Whoever looks sees one of its messages left or a start that has its session, and nothing between the two: a
				// message that came there would be held by a start that sends no more. They are also in the way of the lock.
				both.Go(func() {
					for h, _ := starts.get(key); h.phase != startStarted; h, _ = starts.get(key) {
						if len(h.unsentMessages()) == 0 {
							t.Error("nothing is left to send, and it takes messages yet")
							return
						}
					}
				})
			}
			both.Go(func() {
				for time.Since(began) < wait {
				}
				view, err = f.srv.s.messageStart(f.uid, id, startMessage{ID: message, Text: "just now"})
			})
			both.Wait()
			starts.drop(key) // before anything can end the test: a server waits for what is held to end
			if err != nil && (err != errStartEnded || view.Session == nil || view.Session.ID != session) {
				t.Fatalf("a message that came late: %v, told of %+v", err, view.Session)
			}
			settled(t, session, message, err != nil)
			switch {
			case err != nil:
				late++
				wait -= wait / 20
			case late == 0:
				wait *= 2
			default:
				wait += wait / 20
			}
			for _, q := range f.queue(t, session) { // so that ten never wait
				if err := f.st.ChangeTerminalQueueFor(f.uid, session, q.ID, q.Revision, "remove", "", false); err != nil {
					t.Fatal(err)
				}
			}
		}
		t.Logf("%d of 60 came late", late)
	})
}

// While its messages are sent the start is still starting: it takes another, and is neither stopped nor let go of.
func TestAMessageWhileOthersAreSent(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: takesMessages})
	b, goOn := f.browser(), f.createsWait(t, nil)
	asked, answered := make(chan struct{}, 100), make(chan struct{})
	end := sync.OnceFunc(func() { close(answered) })
	t.Cleanup(end)
	f.controlled(func() terminalproto.Body {
		asked <- struct{}{}
		<-answered
		return terminalproto.Result{Code: terminalproto.Conflict}
	})
	id := b.startBegins(t, f.agent, aChat())
	first := b.told(t, id, "first")
	goOn()
	isAsked(t, asked) // The queue has the first by now.
	b.told(t, id, "second")
	if code, _, raw := b.says(t, id, first, "first again"); code != http.StatusOK {
		t.Fatal(code, raw)
	}
	if status, view, raw := b.stop(t, id); status != http.StatusConflict || view.Code != "start_too_late" {
		t.Fatal(status, raw)
	}
	if code, out := b.dismisses(t, id); code != http.StatusConflict || out["code"] != "start_running" {
		t.Fatal(code, out)
	}
	if h, _ := f.srv.s.sessionStarts.get(startKey(f.uid, id)); h.phase != startStarting || h.session != nil {
		t.Fatalf("it has started before its messages went: %+v", h)
	}
	end()
	f.mustQueue(t, b.starts(t, id, f.agent).Session.ID, "first", "second")
	b.mustHold(t, id)
}

func TestAStartTakesNoMessageForATerminal(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: takesMessages})
	b, goOn := f.browser(), f.createsWait(t, nil)
	for name, ask := range map[string]map[string]any{
		"a plain terminal":       {"where": "machine"},
		"an agent in a terminal": onStudio(),
	} {
		id := b.startBegins(t, f.agent, ask)
		if code, out, raw := b.says(t, id, cloneID(), "then the docs"); code != http.StatusConflict || out["code"] != "chat_only" || out["error"] != "Messages can wait only for a chat." {
			t.Errorf("%s: %d %s", name, code, raw)
		}
		b.mustHold(t, id)
	}
	// Another caller's chat asks its person nothing and is told nothing here.
	in := sessionStartInput{RequestID: cloneID(), Machine: f.agent, Folder: "/home/tester/site", Where: "machine", Tool: "opencode", Prompt: "Hi", By: "mcp"}
	if _, err := f.srv.s.startAgentSession(f.uid, in); err != nil {
		t.Fatal(err)
	}
	if code, out, raw := b.says(t, in.RequestID, cloneID(), "then the docs"); code != http.StatusConflict || out["code"] != "chat_only" {
		t.Errorf("one that MCP asked for: %d %s", code, raw)
	}
	b.mustHold(t, in.RequestID)
	goOn()
}

func TestTheEleventhMessageIsRefused(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: takesMessages})
	b, goOn := f.browser(), f.createsWait(t, nil)
	id := b.startBegins(t, f.agent, aChat())
	var ids, ten []string
	for i := range 10 {
		ten = append(ten, fmt.Sprint("message ", i))
		ids = append(ids, b.told(t, id, ten[i]))
	}
	if code, out, raw := b.says(t, id, cloneID(), "one more"); code != http.StatusConflict || out["code"] != "messages_full" || out["error"] != "Ten messages are waiting already." {
		t.Fatal(code, raw)
	}
	if code, _, raw := b.says(t, id, ids[0], ten[0]); code != http.StatusOK {
		t.Fatal("one of the ten, sent again:", code, raw)
	}
	b.mustHold(t, id, ten...)
	goOn()
	// None that was taken is refused by the queue for having no room.
	f.mustQueue(t, b.starts(t, id, f.agent).Session.ID, ten...)
	b.mustHold(t, id)
}

func TestAMessageTheQueueRefusesStays(t *testing.T) {
	t.Run("and the next one goes", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: takesMessages})
		b, goOn := f.browser(), f.createsWait(t, nil)
		id := b.startBegins(t, f.agent, aChat())
		b.told(t, id, "first")
		// The route takes none that the queue refuses for what it says, so this one is put there.
		f.srv.s.sessionStarts.update(startKey(f.uid, id), func(h *heldStart) {
			h.messages = append(h.messages, startMessage{ID: cloneID(), Text: " "})
		})
		b.told(t, id, "third")
		goOn()
		f.mustQueue(t, b.starts(t, id, f.agent).Session.ID, "first", "third")
		b.mustHold(t, id, " !")
	})
	t.Run("as when its agent ends meanwhile", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: takesMessages})
		b, goOn := f.browser(), f.createsWait(t, nil)
		f.controlled(func() terminalproto.Body {
			sessions, err := f.st.TerminalSessionsFor(f.uid)
			if err == nil && sessions[0].State == terminalproto.Running {
				err = f.st.ObserveTerminalStateFor(f.uid, f.agent, sessions[0].ID, f.peers[f.agent].Generation, terminalproto.Exited, nil)
			}
			if err != nil {
				t.Error(err)
			}
			return terminalproto.Result{Code: terminalproto.NotFound}
		})
		id := b.startBegins(t, f.agent, aChat())
		b.told(t, id, "first")
		b.told(t, id, "second")
		b.told(t, id, "third")
		goOn()
		session := b.starts(t, id, f.agent).Session.ID
		// The chat says it of the one that it had, and the start of the others.
		if queue := f.queue(t, session); len(queue) != 1 || queue[0].Text != "first" || queue[0].State != "failed" || queue[0].Note == "" {
			t.Fatalf("the chat's queue: %+v", queue)
		}
		b.mustHold(t, id, "second!", "third!")
	})
	t.Run("for a day, as on a machine whose chats have no queue", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{})
		b, goOn := f.browser(), f.createsWait(t, nil)
		id := b.startBegins(t, f.agent, aChat())
		message := b.told(t, id, "first")
		goOn()
		f.mustQueue(t, b.starts(t, id, f.agent).Session.ID)
		// Sent again, it is the same message, and nothing tries it again.
		if code, _, raw := b.says(t, id, message, "first"); code != http.StatusOK {
			t.Fatal(code, raw)
		}
		f.srv.s.sessionStarts.sweep(time.Now().Add(23 * time.Hour))
		b.mustHold(t, id, "first!")
		if starts := b.listed(t); len(starts) != 1 || starts[0].RequestID != id || starts[0].State != "started" || starts[0].Messages != nil {
			t.Fatalf("the starts listed: %+v", starts)
		}
		f.srv.s.sessionStarts.sweep(time.Now().Add(25 * time.Hour))
		if f.srv.s.startKnown(f.uid, id) {
			t.Fatal("it is held after a day")
		}
	})
}

// What its person wrote is all there is to see of it, so it is listed until they have seen that.
func TestAStartedStartIsListedOnlyForAMessage(t *testing.T) {
	f := serverStarts(t, vmCloneHost{})
	b, goOn := f.browser(), f.createsWait(t, nil)
	id := b.startBegins(t, f.agent, aChat())
	b.told(t, id, "first")
	goOn()
	b.starts(t, id, f.agent)
	b.starts(t, b.startBegins(t, f.agent, aChat()), f.agent) // which has none
	if starts := b.listed(t); len(starts) != 1 || starts[0].RequestID != id {
		t.Fatalf("the starts listed: %+v", starts)
	}
	b.dismissed(t, id)
	if starts := b.listed(t); len(starts) != 0 {
		t.Fatalf("listed once it was dismissed: %+v", starts)
	}
}

// The time that its messages take is the chat's, whose queue hands them over, and not the start's.
func TestAStartEndsOnceItsSessionIsThere(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: takesMessages})
	b, goOn := f.browser(), f.createsWait(t, nil)
	asked, answered := make(chan struct{}, 100), make(chan struct{})
	end := sync.OnceFunc(func() { close(answered) })
	t.Cleanup(end)
	f.controlled(func() terminalproto.Body {
		asked <- struct{}{}
		<-answered
		return terminalproto.Result{Code: terminalproto.Conflict}
	})
	ask := aChat()
	ask["structured"] = true
	id := b.startBegins(t, f.agent, ask)
	b.told(t, id, "first")
	if starts := b.listed(t); len(starts) != 1 || starts[0].EndedAt != 0 {
		t.Fatalf("before it has ended: %+v", starts)
	}
	goOn()
	isAsked(t, asked)
	there := time.Now().UnixMilli()
	time.Sleep(20 * time.Millisecond)
	end()
	got := b.starts(t, id, f.agent)
	if last := got.Steps[len(got.Steps)-1]; got.EndedAt < got.CreatedAt || got.EndedAt > there || last.Ended != 0 && last.Ended != got.EndedAt {
		t.Fatalf("its session was there by %d: %+v", there, got)
	}
	f.creating(refusesTheLaunch)
	if got := b.fails(t, b.startBegins(t, f.agent, ask), "folder_unavailable"); got.EndedAt < got.CreatedAt || got.EndedAt > got.Now {
		t.Fatalf("a failed one: %+v", got)
	}
}

func TestMessagesGoWithARetry(t *testing.T) {
	t.Run("and with the one after it", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: takesMessages})
		b := f.browser()
		goOn := f.createsWait(t, refusesTheLaunch)
		id := b.startBegins(t, f.agent, aChat())
		first := b.told(t, id, "first")
		goOn()
		if got := b.startEnds(t, id); got.State != "failed" || got.Uncertain {
			t.Fatalf("the start: %+v", got)
		}
		b.mustHold(t, id, "first")
		goOn = f.createsWait(t, refusesTheLaunch)
		id = b.triedAgain(t, id, "")
		b.told(t, id, "second")
		if code, _, raw := b.says(t, id, first, "first again"); code != http.StatusOK {
			t.Fatal(code, raw)
		}
		goOn()
		if got := b.startEnds(t, id); got.State != "failed" {
			t.Fatalf("the start: %+v", got)
		}
		b.mustHold(t, id, "first", "second")
		f.creating(nil)
		id = b.triedAgain(t, id, "")
		f.mustQueue(t, b.starts(t, id, f.agent).Session.ID, "first", "second")
		b.mustHold(t, id)
	})
	// lost is a chat whose create reached its machine, which has a message, and whose reply went with the connection.
	lost := func(t *testing.T) (f *browseAPI, id string) {
		t.Helper()
		f = serverStarts(t, vmCloneHost{caps: takesMessages})
		f.creating(func(terminalproto.Create) terminalproto.Body { return nil })
		id = f.browser().startBegins(t, f.agent, aChat())
		f.waitCreates(t, 1)
		f.browser().told(t, id, "first")
		f.peers[f.agent].Close()
		if got := f.browser().fails(t, id, ""); !got.Uncertain {
			t.Fatalf("the start: %+v", got)
		}
		f.browser().mustHold(t, id, "first")
		f.creating(nil)
		return f, id
	}
	back := func(t *testing.T, f *browseAPI, state terminalproto.SessionState) {
		t.Helper()
		f.reports(t, state)
		caps := repoCloneCaps()
		chatting(&caps)
		takesMessages(&caps)
		f.connect(t, f.agent, caps)
	}
	t.Run("of a create that had started its agent", func(t *testing.T) {
		f, id := lost(t)
		back(t, f, terminalproto.Running)
		id = f.browser().triedAgain(t, id, "")
		f.mustQueue(t, f.browser().starts(t, id, f.agent).Session.ID, "first")
		if creates := f.createsSent(); len(creates) != 1 {
			t.Fatalf("asked for %+v", creates)
		}
	})
	t.Run("of a create that had come to nothing", func(t *testing.T) {
		f, id := lost(t)
		sessions, err := f.st.TerminalSessionsFor(f.uid)
		if err != nil || len(sessions) != 1 {
			t.Fatal(sessions, err)
		}
		back(t, f, "")
		b := f.browser()
		id = b.triedAgain(t, id, "")
		if got := b.fails(t, id, ""); got.Uncertain {
			t.Fatalf("the start: %+v", got)
		}
		b.mustHold(t, id, "first")
		f.mustQueue(t, sessions[0].ID)
		got := b.starts(t, b.triedAgain(t, id, ""), f.agent)
		if got.Session.ID == sessions[0].ID {
			t.Fatal("it started in the session that came to nothing")
		}
		f.mustQueue(t, got.Session.ID, "first")
	})
}

// A page whose post was not answered sends it again, whatever became of the start since. That is the same message.
func TestTheSameMessageTwiceIsOne(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: func(caps *terminalproto.Capabilities) { vmReady(caps); takesMessages(caps) }})
	b := f.browser()
	// ended checks what start id, which has a message under each of ids and has ended in state, says to these and to another.
	ended := func(t *testing.T, id, state string, ids []string) map[string]any {
		t.Helper()
		for _, message := range ids {
			if code, out, raw := b.says(t, id, message, "sent again"); code != http.StatusOK || out["state"] != state {
				t.Fatal("sent again:", code, raw)
			}
		}
		code, out, raw := b.says(t, id, cloneID(), "a wombat")
		start, _ := out["start"].(map[string]any)
		if code != http.StatusConflict || out["code"] != "start_ended" || out["error"] != "This start has already ended." || start["requestId"] != id || start["state"] != state {
			t.Fatal("a new one:", code, raw)
		}
		if strings.Contains(raw, "wombat") || start["launch"] != nil || start["messages"] != nil {
			t.Fatalf("the refusal repeats what was written: %s", raw)
		}
		return start
	}
	t.Run("at the same moment, and once it has started", func(t *testing.T) {
		goOn := f.createsWait(t, nil)
		id := b.startBegins(t, f.agent, aChat())
		var ids, texts []string
		for i := range 5 {
			message := cloneID()
			ids = append(ids, message)
			var both sync.WaitGroup
			for _, tab := range []string{"left", "right"} {
				both.Go(func() {
					if code, _, raw := b.says(t, id, message, fmt.Sprint(tab, " ", i)); code != http.StatusOK {
						t.Error(code, raw)
					}
				})
			}
			both.Wait()
			texts = b.holds(t, id)
			if len(texts) != i+1 || !strings.HasSuffix(texts[i], fmt.Sprint(" ", i)) {
				t.Fatalf("it holds %q", texts)
			}
		}
		goOn()
		session := b.starts(t, id, f.agent).Session.ID
		start := ended(t, id, "started", ids)
		if want := map[string]any{"id": session, "agentId": f.agent, "title": "Agent"}; !reflect.DeepEqual(start["session"], want) {
			t.Fatalf("a message that came late is told of %v", start["session"])
		}
		f.mustQueue(t, session, texts...)
		b.mustHold(t, id)
	})
	t.Run("once it has failed", func(t *testing.T) {
		goOn := f.createsWait(t, refusesTheLaunch)
		id := b.startBegins(t, f.agent, aChat())
		message := b.told(t, id, "first")
		goOn()
		b.startEnds(t, id)
		ended(t, id, "failed", []string{message})
		b.mustHold(t, id, "first")
	})
	t.Run("once it stops, and was stopped", func(t *testing.T) {
		f.answering(func(terminalproto.Body) terminalproto.Body { return nil })
		ask := inVM()
		ask["tool"], ask["structured"] = "opencode", true
		id := b.startBegins(t, f.agent, ask)
		f.waitHeld(t, 1)
		message := b.told(t, id, "first")
		b.stopBegins(t, id)
		ended(t, id, "stopping", []string{message})
		f.release(t, terminalproto.VMMakeResult{Reason: terminalproto.VMMakeFailed, Detail: "No space left."})
		if got := b.stopEnds(t, id); got.State != "stopped" {
			t.Fatalf("the start: %+v", got)
		}
		ended(t, id, "stopped", []string{message})
	})
}

func TestAMessageThatCannotBeSentIsRefused(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: takesMessages})
	b := f.browser()
	f.createsWait(t, nil)
	id := b.startBegins(t, f.agent, aChat())
	for name, m := range map[string][2]string{
		"no id":              {"", "then the docs"},
		"an id of its own":   {"message one", "then the docs"},
		"nothing in it":      {cloneID(), " \n"},
		"too much in it":     {cloneID(), strings.Repeat("a", terminalproto.MaxLongChatPromptBytes+1)},
		"what no agent gets": {cloneID(), "then\x00the docs"},
	} {
		if code, _, raw := b.says(t, id, m[0], m[1]); code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, code, raw)
		}
	}
	if code, _, raw := b.do(t, b.cookie, "POST", startsPath+"/"+id+"/messages", map[string]any{"id": cloneID(), "text": "see this", "images": []string{"/tmp/a.png"}}); code != http.StatusBadRequest {
		t.Error("with an image:", code, raw)
	}
	other, err := f.st.CreateUser("messages-other@example.test", "Other", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string][2]string{"another account's start": {terminalLogin(t, f.st, other.ID), id}, "no start": {b.cookie, cloneID()}} {
		code, out, raw := b.do(t, c[0], "POST", startsPath+"/"+c[1]+"/messages", map[string]any{"id": cloneID(), "text": "then the docs"})
		if code != http.StatusNotFound || out["code"] != "start_not_held" {
			t.Errorf("%s: %d %s", name, code, raw)
		}
	}
	b.mustHold(t, id)
}

// A server that closes while messages are sent does not wait for the machine, and the chat has them all once it is back.
func TestAServerThatClosesWhileMessagesAreSent(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: takesMessages})
	b, goOn, asked := f.browser(), f.createsWait(t, nil), make(chan struct{}, 100)
	f.controlled(func() terminalproto.Body { asked <- struct{}{}; return nil })
	id := b.startBegins(t, f.agent, aChat())
	b.told(t, id, "first")
	b.told(t, id, "second")
	goOn()
	isAsked(t, asked)
	done := make(chan struct{})
	go func() { _ = f.srv.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Close waited for the machine to take a message")
	}
	sessions, err := f.st.TerminalSessionsFor(f.uid)
	if err != nil || len(sessions) != 1 {
		t.Fatal(sessions, err)
	}
	f.mustQueue(t, sessions[0].ID, "first", "second")
}
