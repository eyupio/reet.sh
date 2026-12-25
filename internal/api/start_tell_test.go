package api

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/notify"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// tellsAfter has a person told of a start that nobody has read for this long. It comes before the fixture, whose server
// reads it until it closes.
func tellsAfter(t *testing.T, unread time.Duration) {
	t.Helper()
	old := startUnread
	startUnread = unread
	t.Cleanup(func() { startUnread = old })
}

// inTime is long enough for a page to do something with a start before its person is told.
const inTime = time.Second

// toldOf is what the account's person was told of their starts, in order.
func (f *browseAPI) toldOf(t *testing.T) []string {
	t.Helper()
	rows, err := f.st.NotificationsFor(f.uid, false, 50)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, row := range slices.Backward(rows) {
		if row.Kind == "session_not_started" {
			out = append(out, row.Title+" | "+row.Body+" | "+row.Link+" | "+row.Tone)
		}
	}
	return out
}

// tells checks what the account's person was told of their starts, once each has ended and nobody is still to be told.
func (f *browseAPI) tells(t *testing.T, want ...string) {
	t.Helper()
	f.srv.s.sessionStarts.active.Wait()
	f.srv.s.sessionStarts.tells.Wait()
	if got := f.toldOf(t); !slices.Equal(got, want) {
		t.Fatalf("told %q\nwant %q", got, want)
	}
}

// asksUnread waits until start id asks about kind, and reads it as no page does.
func (f *browseAPI) asksUnread(t *testing.T, id, kind string) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(2 * time.Millisecond) {
		h, _ := f.srv.s.sessionStarts.get(startKey(f.uid, id))
		if h.pause != nil && h.pause.Kind == kind {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the start never asked about %s: %s %+v", kind, h.phase, h.failure)
		}
	}
}

func (f *launchAPI) goesOnWithout(t *testing.T, id, pause string) {
	t.Helper()
	if status, _, raw := f.replies(t, id, pause); status != http.StatusOK {
		t.Fatal(status, raw)
	}
}

// asksTwice is a start in a new VM that has no skills and does not take the YOLO it was asked for, which nobody reads.
func asksTwice(t *testing.T) (*browseAPI, string) {
	t.Helper()
	skillsLate(t)
	f := skillsVMFixture(t)
	f.browser().allowYOLO(t)
	ask := inVM()
	ask["yolo"] = true
	return f, f.browser().startBegins(t, f.agent, ask)
}

func startLink(agent, id string) string {
	return "/sessions?view=terminal&agent=" + agent + "&start=" + id + " | warning"
}

func TestAStartThatFailsUnreadTellsItsPerson(t *testing.T) {
	if kind, _ := notify.Lookup("session_not_started"); kind.Audience != notify.User || kind.Group != "Sessions" || kind.Template != "" {
		t.Fatalf("the kind, which is never emailed: %+v", kind)
	}
	tellsAfter(t, 20*time.Millisecond)
	f := serverStarts(t, vmCloneHost{caps: vmReady})
	f.creating(refusesTheLaunch)
	id := f.browser().startBegins(t, f.agent, inVM())
	starts, key := &f.srv.s.sessionStarts, startKey(f.uid, id)
	starts.active.Wait()
	h, _ := starts.get(key)
	if h.failure.Sentence == "" || h.vm == nil {
		t.Fatalf("the start: %+v", h)
	}
	// Its link names the machine it was asked for, not the VM that was made there.
	want := "“Claude Code · site” could not start | " + h.failure.Sentence + " | " + startLink(f.agent, id)
	f.tells(t, want)
	f.srv.s.tellOfStart(f.uid, key)
	f.tells(t, want)

	silent := cloneID()
	h = heldStart{in: sessionStartInput{RequestID: silent, By: "browser"}, phase: startFailed, ended: time.Now(), plan: sessionPlan{agent: f.agent, launch: terminalLaunch{Title: "Agent"}}}
	if _, _, err := starts.add(startKey(f.uid, silent), h); err != nil {
		t.Fatal(err)
	}
	f.srv.s.tellOfStart(f.uid, startKey(f.uid, silent))
	starts.active.Done()
	f.tells(t, want, "“Terminal” could not start | Open it to see why. | "+startLink(f.agent, silent))
}

// Its machine never said what became of its session, so its agent may be running.
func TestAnUncertainStartTellsItsPersonThatItMayNotHaveStarted(t *testing.T) {
	tellsAfter(t, 20*time.Millisecond)
	f := serverStarts(t, vmCloneHost{})
	f.creating(func(terminalproto.Create) terminalproto.Body { return nil })
	id := f.browser().startBegins(t, f.agent, onStudio())
	f.waitCreates(t, 1)
	f.peers[f.agent].Close()
	f.tells(t, "“Claude Code · site” may not have started | "+sentenceNeverHeard+" | "+startLink(f.agent, id))
}

// What a person is told is kept in the database, where nothing of a start's prompt may go. A session is named after it.
func TestWhatAStartTellsHasNothingOfItsPrompt(t *testing.T) {
	const prompt = "Zebras outnumber quokkas"
	folder := onStudio()
	folder["dir"], folder["title"], folder["titleOrigin"] = "/home/tester/app", terminalproto.PromptTitle(prompt), "prompt"
	repo := inVM()
	repo["title"] = ""
	for name, c := range map[string]struct {
		ask   map[string]any
		title string
	}{
		"untitled, from a repository":          {repo, "“Claude Code · site” could not start"},
		"titled after its prompt, in a folder": {folder, "“Claude Code · app” could not start"},
	} {
		t.Run(name, func(t *testing.T) {
			tellsAfter(t, 20*time.Millisecond)
			f := serverStarts(t, vmCloneHost{caps: vmReady})
			f.creating(refusesTheLaunch)
			c.ask["prompt"] = prompt
			id := f.browser().startBegins(t, f.agent, c.ask)
			f.srv.s.sessionStarts.active.Wait()
			f.srv.s.sessionStarts.tells.Wait()
			row, err := f.st.NotificationByKey(f.uid, "start:"+id+":failed")
			if err != nil {
				t.Fatal(err)
			}
			for _, word := range strings.Fields(prompt) {
				if kept := fmt.Sprintf("%+v", row); strings.Contains(strings.ToLower(kept), strings.ToLower(word)) {
					t.Errorf("%q is kept in %s", word, kept)
				}
			}
			if row.Title != c.title {
				t.Errorf("the title is %q, not %q", row.Title, c.title)
			}
			// The start itself is still named after it, for its page.
			if view := f.browser().fails(t, id, "folder_unavailable"); view.Title != prompt {
				t.Errorf("its page calls it %q", view.Title)
			}
		})
	}
}

func TestAStartThatWaitsUnreadTellsItsPerson(t *testing.T) {
	asks := func(f *browseAPI, id, sentence string) string {
		return "“Claude Code · site” is waiting for an answer | " + sentence + " | " + startLink(f.agent, id)
	}
	told := func(t *testing.T, f *browseAPI, want ...string) {
		t.Helper()
		for deadline := time.Now().Add(5 * time.Second); !slices.Equal(f.toldOf(t), want); time.Sleep(5 * time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatalf("told %q\nwant %q", f.toldOf(t), want)
			}
		}
	}
	t.Run("each time it asks", func(t *testing.T) {
		tellsAfter(t, 20*time.Millisecond)
		f, id := asksTwice(t)
		skills, yolo := asks(f, id, "Its skills had not arrived."), asks(f, id, noYOLOThere)
		told(t, f, skills)
		f.browser().goesOnWithout(t, id, pauseSkills)
		told(t, f, skills, yolo)
		f.browser().goesOnWithout(t, id, pauseYOLO)
		f.tells(t, skills, yolo)
	})
	t.Run("not of a question that was answered in time", func(t *testing.T) {
		tellsAfter(t, inTime)
		f, id := asksTwice(t)
		f.asksUnread(t, id, pauseSkills)
		f.browser().goesOnWithout(t, id, pauseSkills)
		yolo := asks(f, id, noYOLOThere)
		told(t, f, yolo)
		f.browser().goesOnWithout(t, id, pauseYOLO)
		f.tells(t, yolo)
	})
}

// Only its page reads a start, and only what it read since says that somebody knows.
func TestAStartThatWasReadSinceItFailedTellsNobody(t *testing.T) {
	tellsAfter(t, inTime)
	f := serverStarts(t, vmCloneHost{})
	b := f.browser()
	reads := func(id string) {
		t.Helper()
		if code, _, raw := b.do(t, b.cookie, "GET", startsPath+"/"+id, ""); code != http.StatusOK {
			t.Fatal(code, raw)
		}
	}
	goOn := f.createsWait(t, refusesTheLaunch)
	read := b.startBegins(t, f.agent, onStudio())
	left := b.startBegins(t, f.agent, onStudio())
	f.waitCreates(t, 2)
	reads(left)
	goOn()
	f.srv.s.sessionStarts.active.Wait()
	reads(read)
	if starts := b.listed(t); len(starts) != 2 || starts[0].State != "failed" || starts[1].State != "failed" {
		t.Fatalf("listed: %+v", starts)
	}
	h, _ := f.srv.s.sessionStarts.get(startKey(f.uid, left))
	f.tells(t, "“Claude Code · site” could not start | "+h.failure.Sentence+" | "+startLink(f.agent, left))
}

func TestOtherEndsTellNobody(t *testing.T) {
	const soon = 20 * time.Millisecond
	noSpace := terminalproto.VMMakeResult{Reason: terminalproto.VMMakeFailed, Detail: "No space left."}
	ends := func(t *testing.T, f *browseAPI, id, phase string) {
		t.Helper()
		f.srv.s.sessionStarts.active.Wait()
		if h, _ := f.srv.s.sessionStarts.get(startKey(f.uid, id)); h.phase != phase {
			t.Fatalf("the start is %q, not %s: %+v", h.phase, phase, h.failure)
		}
	}
	t.Run("started", func(t *testing.T) {
		tellsAfter(t, soon)
		f := serverStarts(t, vmCloneHost{})
		ends(t, f, f.browser().startBegins(t, f.agent, onStudio()), startStarted)
		f.tells(t)
	})
	t.Run("stopped", func(t *testing.T) {
		tellsAfter(t, soon)
		f := serverStarts(t, vmCloneHost{caps: vmReady, refuse: func(string) terminalproto.Body { return nil }})
		id := f.browser().startBegins(t, f.agent, inVM())
		f.waitHeld(t, 1)
		f.browser().stopBegins(t, id)
		f.release(t, noSpace)
		ends(t, f, id, startStopped)
		f.tells(t)
	})
	t.Run("asked for outside the browser", func(t *testing.T) {
		tellsAfter(t, soon)
		f := serverStarts(t, vmCloneHost{caps: vmReady, refuse: func(string) terminalproto.Body { return noSpace }})
		for _, by := range []string{"mcp", "gaffer", "machine"} {
			in := sessionStartInput{RequestID: cloneID(), Machine: f.agent, Repo: "acme/site", Where: "vm", Tool: "opencode", Prompt: "Hi", By: by}
			if _, err := f.srv.s.startAgentSession(f.uid, in); err != nil {
				t.Fatal(by, err)
			}
			ends(t, f, in.RequestID, startFailed)
		}
		f.tells(t)
	})
	t.Run("answered in time", func(t *testing.T) {
		tellsAfter(t, inTime)
		f, id := asksTwice(t)
		for _, pause := range []string{pauseSkills, pauseYOLO} {
			f.asksUnread(t, id, pause)
			f.browser().goesOnWithout(t, id, pause)
		}
		ends(t, f, id, startStarted)
		f.tells(t)
	})
	t.Run("dismissed or tried again in time", func(t *testing.T) {
		tellsAfter(t, inTime)
		f := serverStarts(t, vmCloneHost{})
		b := f.browser()
		f.creating(refusesTheLaunch)
		dismissed, again := b.startBegins(t, f.agent, onStudio()), b.startBegins(t, f.agent, onStudio())
		ends(t, f, dismissed, startFailed)
		ends(t, f, again, startFailed)
		f.creating(nil)
		b.dismissed(t, dismissed)
		ends(t, f, b.triedAgain(t, again, ""), startStarted)
		f.tells(t)
	})
	t.Run("of an account that was switched off", func(t *testing.T) {
		tellsAfter(t, soon)
		f := serverStarts(t, vmCloneHost{})
		goOn := f.createsWait(t, refusesTheLaunch)
		id := f.browser().startBegins(t, f.agent, onStudio())
		f.waitCreates(t, 1)
		if err := f.st.SetUserDisabled(f.uid, true); err != nil {
			t.Fatal(err)
		}
		goOn()
		ends(t, f, id, startFailed)
		f.tells(t)
	})
	// One that waits has two waits to end: for its question, and for its failure as the server closed. Its page was open.
	t.Run("as the server closes", func(t *testing.T) {
		tellsAfter(t, time.Hour)
		f, id := pausedOnYOLO(t)
		done := make(chan struct{})
		go func() { _ = f.srv.Close(); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("Close waited to tell a person")
		}
		ends(t, f, id, startFailed)
		f.tells(t)
	})
}

// A server that closes takes its starts with it. Whoever is not looking at one is told, as nothing is there of it afterwards:
// the link goes to Sessions, not to the start.
func TestAStartThatARestartEndsTellsItsPerson(t *testing.T) {
	const soon = 20 * time.Millisecond
	const sessions = "/sessions | warning"
	const lost = "reet restarted before it had started. Its prompt was not kept, so start it again."
	t.Run("while it waited for an answer", func(t *testing.T) {
		tellsAfter(t, soon)
		f, id := asksTwice(t)
		f.asksUnread(t, id, pauseSkills)
		var asked []string
		for deadline := time.Now().Add(5 * time.Second); len(asked) == 0; time.Sleep(2 * time.Millisecond) {
			if asked = f.toldOf(t); time.Now().After(deadline) {
				t.Fatal("nobody was told of its question")
			}
		}
		_ = f.srv.Close()
		f.tells(t, asked[0], "“Claude Code · site” could not start | "+lost+" | "+sessions)
	})
	t.Run("before its question was told", func(t *testing.T) {
		tellsAfter(t, time.Hour)
		f, id := asksTwice(t)
		f.asksUnread(t, id, pauseSkills)
		_ = f.srv.Close()
		f.tells(t, "“Claude Code · site” could not start | "+lost+" | "+sessions)
	})
	t.Run("of a plain terminal, which has no prompt", func(t *testing.T) {
		tellsAfter(t, soon)
		f := serverStarts(t, vmCloneHost{caps: vmReady, silent: true})
		f.browser().startBegins(t, f.agent, map[string]any{"where": "vm", "empty": true, "tool": "", "prompt": ""})
		for deadline := time.Now().Add(5 * time.Second); len(f.vmMakesSent()) == 0; time.Sleep(time.Millisecond) {
			if time.Now().After(deadline) {
				t.Fatal("studio was not asked for a microVM")
			}
		}
		_ = f.srv.Close()
		f.tells(t, "“Terminal · ubuntu” could not start | reet restarted before it had started, so start it again. | "+sessions)
	})
	t.Run("once its session was asked for", func(t *testing.T) {
		tellsAfter(t, soon)
		f := serverStarts(t, vmCloneHost{})
		f.creating(func(terminalproto.Create) terminalproto.Body { return nil })
		f.browser().startBegins(t, f.agent, onStudio())
		f.waitCreates(t, 1)
		_ = f.srv.Close()
		f.tells(t, "“Claude Code · site” may not have started | reet restarted while it was starting. If its session began, it is under Sessions. | "+sessions)
	})
	// Why it failed is still what its person is told, though the start itself has gone. Its page was open until a while before.
	t.Run("just after it failed", func(t *testing.T) {
		tellsAfter(t, time.Hour)
		f := serverStarts(t, vmCloneHost{})
		f.creating(refusesTheLaunch)
		id := f.browser().startBegins(t, f.agent, onStudio())
		f.srv.s.sessionStarts.active.Wait()
		r := &f.srv.s.sessionStarts
		h, _ := r.get(startKey(f.uid, id))
		r.mu.Lock()
		r.starts[startKey(f.uid, id)].read = h.ended.Add(50*time.Millisecond - time.Hour)
		r.mu.Unlock()
		time.Sleep(100 * time.Millisecond)
		_ = f.srv.Close()
		f.tells(t, "“Claude Code · site” could not start | "+h.failure.Sentence+" | "+sessions)
	})
}
