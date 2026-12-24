package api

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// What a person writes to a chat that is still starting. It is held with the start, and goes to the chat's own queue, in
// order, once the agent is there with its opening prompt.

// maxStartMessages is how many messages one start takes in all, as many as a chat's queue has room for.
const maxStartMessages = 10

var (
	errChatOnly     = &projectRefusal{http.StatusConflict, "chat_only", "", "Messages can wait only for a chat.", ""}
	errMessagesFull = &projectRefusal{http.StatusConflict, "messages_full", "", "Ten messages are waiting already.", ""}
)

// startMessage is one of them, under the id that its page gave it, which the queue knows it by too.
type startMessage struct {
	ID     string `json:"id"`
	Text   string `json:"text"`
	Failed bool   `json:"failed,omitempty"` // the queue refused it
	sent   bool   // the queue has it, and its text. Its id is kept, as it may be posted again.
}

// messageStart holds m for the chat that uid's start id begins, and answers that start as it is then. An id that the
// start had before is the same message, whatever became of the start since. With errStartEnded the start is answered too:
// once it is started, its session is where m can go.
func (s *server) messageStart(uid int64, id string, m startMessage) (startView, error) {
	if !terminalproto.ValidID(m.ID) || !terminalproto.ValidACPPrompt(m.Text, nil) {
		return startView{}, terminalproto.ErrInvalid
	}
	h, err := s.sessionStarts.holdMessage(startKey(uid, id), m)
	if err != nil && err != errStartEnded {
		return startView{}, err
	}
	return s.startViewOf(uid, &h, false), err
}

// holdMessage is messageStart for the start under key. Whether m is in time is decided under the lock that sendMessages
// has the start be started under.
func (r *sessionStarts) holdMessage(key string, m startMessage) (heldStart, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	h := r.starts[key]
	switch {
	case h == nil:
		return heldStart{}, errStartNotHeld
	case slices.ContainsFunc(h.messages, func(held startMessage) bool { return held.ID == m.ID }):
	case h.in.By != "browser" || !h.plan.launch.Structured:
		return heldStart{}, errChatOnly
	case h.phase != startStarting && h.phase != startPaused:
		return h.copied(), errStartEnded
	case len(h.messages) >= maxStartMessages:
		return heldStart{}, errMessagesFull
	default:
		h.messages = append(h.messages, m)
	}
	return h.copied(), nil
}

// sendMessages gives the queue of the session in out what the start under key holds, in order, and has the start be
// started in the moment that none is left: a message is held before that and sent, or is refused. One that the queue
// refuses stays with the start and does not hold back the next.
func (s *server) sendMessages(ctx context.Context, uid int64, key string, out startOutcome) {
	session, _ := out.session["id"].(string)
	there := time.Now()
	last, refused := "", error(nil) // the id of the one that was sent last, and what the queue said to it
	for {
		var next startMessage
		s.sessionStarts.update(key, func(h *heldStart) {
			for i := range h.messages {
				m := &h.messages[i]
				if m.ID == last {
					if m.Failed = refused != nil; !m.Failed {
						m.sent, m.Text = true, ""
					}
				}
				if !m.sent && !m.Failed {
					next = *m
					return
				}
			}
			// The time that the messages took is not the start's.
			h.phase, h.ended, h.session, h.applied, h.already = startStarted, there, out.session, out.applied, out.already
		})
		if next.ID == "" {
			return
		}
		last = next.ID
		answered := make(chan error, 1)
		go func() { answered <- s.terminals.EnqueueChat(uid, session, next.ID, next.Text, nil) }()
		select {
		case refused = <-answered:
		case <-ctx.Done():
			// EnqueueChat may be waiting for the machine to take it, which a server that closes does not. The queue keeps it
			// until the server is back, and it is one message there, whichever of the two calls comes first.
			refused = s.st.EnqueueTerminalFor(uid, session, next.ID, next.Text, nil)
		}
	}
}

// unsentMessages is what the start h holds that its chat's queue does not have.
func (h *heldStart) unsentMessages() []startMessage {
	return slices.DeleteFunc(slices.Clone(h.messages), func(m startMessage) bool { return m.sent })
}

// lostMessage reports whether the queue refused one of the messages of the start h, which is then nowhere else.
func (h *heldStart) lostMessage() bool {
	return slices.ContainsFunc(h.messages, func(m startMessage) bool { return m.Failed })
}

// terminalStartMessage takes a message for the chat that one of the account's starts begins.
func (s *server) terminalStartMessage(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	}
	if !terminalJSON(w, r, &in) {
		return
	}
	uid := s.uid(r)
	view, err := s.messageStart(uid, r.PathValue("id"), startMessage{ID: in.ID, Text: in.Text})
	switch err {
	case nil:
		writeJSON(w, http.StatusOK, view)
	case errStartEnded:
		writeJSON(w, errStartEnded.status, map[string]any{"error": errStartEnded.sentence, "code": errStartEnded.code, "message": errStartEnded.sentence, "start": view})
	default:
		s.terminalCreateError(w, err, uid, "", "")
	}
}
