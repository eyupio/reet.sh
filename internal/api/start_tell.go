package api

import (
	"context"
	"net/url"
	"time"

	"github.com/eyupio/reet.sh/internal/notify"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// A person may leave the page of a start while it runs. When it then needs them, they are told in reet.

// startUnread is how long a start that needs its person stays unread before they are told.
var startUnread = 10 * time.Second

// needs is what the start h needs its person for: startFailed, the kind of its pause, or "" for nothing.
func (h *heldStart) needs() string {
	switch h.phase {
	case startFailed:
		return startFailed
	case startPaused:
		return h.pause.Kind
	}
	return ""
}

// tellOfStart is called as uid's start under key fails or pauses, by the start's own goroutine, and returns at once.
// It tells them when startUnread has passed, if the start needs them for the same yet and its page has not read it
// since. Whoever starts one outside the browser asks for the outcome themselves.
//
// A server that closes takes every start with it, so it tells of the failed ones at once.
//
// shortcut: a server that is killed tells nobody; keep the running starts in the store if that is ever wanted.
func (s *server) tellOfStart(uid int64, key string) {
	r, since := &s.sessionStarts, time.Now()
	closing := func() bool { return s.baseContext().Err() != nil }
	h, _ := r.get(key)
	need, restarted := h.needs(), closing()
	if need == "" || h.in.By != "browser" {
		return
	}
	r.tells.Go(func() {
		wait, stop := context.WithTimeout(s.baseContext(), startUnread)
		defer stop()
		<-wait.Done()
		over := closing()
		if over {
			if need != startFailed {
				return // It fails now, which is told in its turn.
			}
			since = time.Now().Add(-startUnread) // A page that is open read it a moment ago, and says itself that reet restarted.
		}
		h, _ := r.get(key)
		if h.needs() != need || !h.read.Before(since) {
			return
		}
		u, ok, err := s.st.UserByID(uid)
		if err != nil || !ok || u.DisabledAt != 0 {
			return
		}
		// Not its title, which is mostly made from its prompt: a start's prompt stays in memory, and this is stored.
		name := terminalproto.AutoTitle(h.plan.launch.Tool, "", h.dir())
		title, body := "“"+name+"” could not start", firstOf(h.failure.Sentence, "Open it to see why.")
		if restarted {
			body = "reet restarted before it had started. Its prompt was not kept, so start it again."
			if h.plan.launch.Tool == "" { // A plain terminal has no prompt to lose.
				body = "reet restarted before it had started, so start it again."
			}
		}
		switch {
		case h.pause != nil:
			title, body = "“"+name+"” is waiting for an answer", h.pause.Sentence
		case h.unanswered != nil: // Its agent may be running.
			title = "“" + name + "” may not have started"
			if restarted {
				body = "reet restarted while it was starting. If its session began, it is under Sessions."
			}
		}
		link := "/sessions?view=terminal&agent=" + url.QueryEscape(h.plan.agent) + "&start=" + h.in.RequestID
		if over { // There is no start to open after that, and its machine alone would open another session there.
			link = "/sessions"
		}
		s.emit(notify.Event{
			Type: "session_not_started", Key: "start:" + h.in.RequestID + ":" + need, Title: title, Body: body,
			Link: link, Tone: "warning",
			To: []notify.Recipient{{UserID: u.ID, Role: u.Role}},
		})
	})
}
