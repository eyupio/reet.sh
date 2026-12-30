package terminalbroker

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

var (
	ErrChatOff             = errors.New("this chat is turned off for your account; turn it on in Settings > Agents")
	ErrACPUnsupported      = errors.New("that machine does not support Gaffer chats")
	ErrACPVersion          = errors.New("the machine needs a newer agent for chats")
	ErrACPModelRejected    = errors.New("The agent did not confirm the chosen model. Its current model may have changed. Choose a model configured on this machine and try again.")
	ErrACPModelUnsupported = errors.New("Update reet on this machine to switch models during a session.")
	// ErrACPAgentModeUnsupported means the machine or agent does not offer that mode switch.
	ErrACPAgentModeUnsupported = errors.New("That agent cannot be switched to that mode on this machine. Update reet on the machine, or choose one of the modes it offers.")
	// ErrACPModeUnknown means the chat's agent offers modes and the mode it is in is not confirmed, so a message is refused until the
	// person chooses one. The agent may be in a mode that never asks.
	ErrACPModeUnknown = errors.New("Choose an approvals mode for this chat before sending anything. Its current mode isn't confirmed.")
	// ErrACPAgentModeRejected means the agent did not confirm the new mode. It may or may not have switched, so the message never claims the old mode survived.
	ErrACPAgentModeRejected = errors.New("The agent did not confirm the new mode. Check which mode the chat is in before you send anything else.")
	ErrACPBusy              = errors.New("the chat is already working")
	ErrACPClosed            = errors.New("the chat is not running")
	// ErrACPResumeNotFound means the requested OpenCode session is not one of
	// this account's closed chats on that machine.
	ErrACPResumeNotFound = errors.New("that chat history is not available")
	// ErrACPHistoryUnsupported means the machine's connector predates
	// acp-history-v1, so it cannot report or resume an OpenCode session id.
	ErrACPHistoryUnsupported = errors.New("that machine cannot reopen chat history")
	// ErrACPImagesUnsupported means the machine's connector predates
	// acp-image-v1, so it cannot pass an image to the agent with a prompt.
	ErrACPImagesUnsupported = errors.New("that machine cannot send images with a chat message")
	// ErrACPLongPromptUnsupported means the message is longer than this machine's
	// build accepts. Nothing was sent.
	ErrACPLongPromptUnsupported = errors.New("This message is longer than 2,000 bytes, which this machine's reet cannot take yet. Update reet on the machine, or send a shorter message. Nothing was sent.")
	// ErrACPImageUnavailable means an uploaded image could not be read, for
	// example because the 24-hour sweep removed it before the prompt arrived.
	ErrACPImageUnavailable = errors.New("that image is no longer available on the machine")
	// ErrACPApprovalUnsupported means the machine's connector predates
	// acp-approval-v1, so it cannot switch a live chat's approval mode.
	ErrACPApprovalUnsupported = errors.New("that machine cannot switch a live chat's approval mode")
	// ErrACPQuestionUnsupported means the machine's connector or this agent does
	// not offer typed questions, so there is nothing to answer.
	ErrACPQuestionUnsupported = errors.New("that machine cannot answer this agent's questions")
	// ErrQuestionGone means the question is no longer waiting: it was answered,
	// cancelled, timed out, or never existed for this chat.
	ErrQuestionGone = errors.New("that question is no longer waiting")
	// ErrPermissionTruncated means the card shows only part of what it asks, so
	// it cannot be allowed from here.
	ErrPermissionTruncated = errors.New("This request is too large to review in full here, so it can only be denied.")
)

// QuestionInvalidError is an answer the machine refused. The question is still
// waiting, so the person can correct it. Detail names the field and why.
type QuestionInvalidError struct{ Detail string }

func (e *QuestionInvalidError) Error() string { return "that answer was not accepted: " + e.Detail }

// ACPTrustError means the folder has OpenCode plugins and the start did not
// carry the person's trust confirmation.
type ACPTrustError struct{ Detail string }

func (e *ACPTrustError) Error() string { return "this folder has OpenCode plugins" }

// ACPUnavailableError carries the machine's plain sentence when the agent could
// not start for a reason other than version or trust.
type ACPUnavailableError struct{ Detail string }

func (e *ACPUnavailableError) Error() string { return "the agent could not start the chat" }

// EffortNotConfirmed reports whether the machine refused the chat because the
// agent did not confirm the chosen effort for the model. Machines send that
// refusal under the general ACPUnavailable code and say which it is only in
// their sentence, so the sentence is compared whole; any other wording,
// including a refusal for the model, is not taken for it.
func (e *ACPUnavailableError) EffortNotConfirmed() bool {
	return e != nil && e.Detail == terminalproto.ACPEffortUnconfirmedDetail
}

// ACPVersionError carries the connector's sentence naming the agent and the
// version floor it refused, so the browser does not blame OpenCode for a Cline
// or Claude version.
type ACPVersionError struct{ Detail string }

func (e *ACPVersionError) Error() string {
	if e.Detail != "" {
		return e.Detail
	}
	return ErrACPVersion.Error()
}

func (e *ACPVersionError) Unwrap() error { return ErrACPVersion }

func acpRefusal(code terminalproto.ResultCode, detail string) error {
	switch code {
	case terminalproto.ACPUnavailable:
		if detail == "" {
			return ErrACPUnsupported
		}
		return &ACPUnavailableError{Detail: detail}
	case terminalproto.ACPVersion:
		return &ACPVersionError{Detail: detail}
	case terminalproto.ACPTrustRequired:
		return &ACPTrustError{Detail: detail}
	}
	return nil
}

type chatKey struct {
	uid     int64
	session string
}

// ChatEvent is one bounded event in a chat's controller-side ring. Seq is
// assigned by the controller; the machine's protocol has no sequence number.
type ChatEvent struct {
	Seq int64 `json:"seq"`
	terminalproto.ACPEvent
	// size is the encoded byte length, kept so eviction does not re-marshal.
	size int
}

// chatWrite is one persisted event waiting for the next batch flush.
type chatWrite struct {
	seq  int64
	at   int64
	data []byte
}

type chatLog struct {
	controlMu sync.Mutex
	// settleMu is held while settleYoloRecheck settles the chat, so that two messages at once turn YOLO off once.
	settleMu sync.Mutex
	// categories is each setting id's category from the last controls answer, kept under controlMu.
	categories map[string]string
	mu         sync.Mutex
	st         *store.Store
	uid        int64
	sessionID  string
	// agent is the enrolment id of the machine the session runs on, read once under mu; a session never changes machine.
	agent string
	// loaded says the stored transcript is in the ring. A closed chat's ring is
	// unloaded, and loaded again for its next reader or event.
	loaded bool
	events []ChatEvent
	seq    int64
	// live is set by the first event published in this process. Until then the
	// stored row still describes the chat, even once its transcript is loaded.
	live      bool
	bytes     int
	truncated bool
	subs      map[int]chan ChatEvent
	nextSub   int
	running   bool
	pending   map[string]struct{}
	queue     []terminalproto.ACPEvent
	// questions are the typed questions still waiting, oldest first, for the Needs you summary.
	questions []terminalproto.ACPEvent
	// asked is when each approval and question was asked, as its machine says, or else when it first came, keyed as
	// pending is. A machine that reconnects sends them again, which must not move the time they close.
	asked       map[string]int64
	waitingAt   int64
	updatedAt   int64
	completedAt int64
	lastState   string
	// finishedTurn is set once a turn has ended without an error in this chat, and never cleared.
	finishedTurn bool
	// told is the last state OnChatChange heard of, so one that is stored again unchanged is not told twice.
	told string
	// backgroundAt is when the chat began holding work its ended turn left
	// running; heldTimer ends that hold at the limit if no word comes.
	backgroundAt int64
	heldTimer    *time.Timer
	// gaveUp is set when reet stopped waiting for some held work: the hold then
	// ends as "unwatched", never as finished, since that work may still run.
	gaveUp bool
	// trims counts ring evictions since the last persisted transcript trim.
	trims int
	// writes buffers transcript rows for one batched commit; writeTimer bounds
	// how long a quiet chat leaves its tail unpersisted.
	writes     []chatWrite
	writeTimer *time.Timer
	// writeMu is held from taking a batch until it is committed, so batches are
	// stored in the order they were queued and a rewritten row never goes back
	// to an older state. It is taken before mu.
	writeMu sync.Mutex
	closing bool
}

const (
	maxChatEvents = 1000
	maxChatBytes  = 256 << 10
	maxChatSubs   = 32
	// maxFoldedText is how long one ring event's text may grow by folding, so
	// that a long reply still leaves the ring a part at a time.
	maxFoldedText  = 8 << 10
	chatWriteBatch = 32
	chatWriteDelay = 200 * time.Millisecond
)

func newChatLog() *chatLog {
	return &chatLog{subs: map[int]chan ChatEvent{}, pending: map[string]struct{}{}, asked: map[string]int64{}}
}

// noteAsked keeps when a request first came and forgets one that is answered or closed. The caller holds l.mu.
func (l *chatLog) noteAsked(event terminalproto.ACPEvent, at int64) {
	key := event.PermissionID
	if event.QuestionID != "" {
		key = "q:" + event.QuestionID
	}
	switch event.Kind {
	case "permission", "question":
		if l.asked[key] == 0 || event.WaitingMs > 0 {
			l.asked[key] = at - event.WaitingMs
		}
	case "permission_resolved", "permission_cancelled", "question_resolved", "question_cancelled":
		delete(l.asked, key)
	}
}

// closesAt is when the machine closes a request unanswered, 0 when it is not known when it came.
func (l *chatLog) closesAt(key string) int64 {
	if at := l.asked[key]; at > 0 {
		return at + terminalproto.RequestAnswerLimit.Milliseconds()
	}
	return 0
}

func (l *chatLog) publish(event terminalproto.ACPEvent) { l.publishEvent(event, true) }

// An injected message belongs to the existing turn. Its acknowledgement can
// arrive after idle; displaying the echo must not reopen that completed turn.
func (l *chatLog) publishSteered(text string) {
	l.publishEvent(terminalproto.ACPEvent{Kind: "user", Text: text}, false)
}

func (l *chatLog) publishEvent(event terminalproto.ACPEvent, startsTurn bool) {
	data, err := json.Marshal(event)
	if err != nil || len(data) > maxChatBytes {
		return
	}
	nowMs := time.Now().UnixMilli()
	l.mu.Lock()
	l.loadLocked()
	full := false
	// Persist after unlocking: subscribers and the ring must not wait for a WAL
	// commit, and one batch commit replaces one fsync per streamed event.
	defer func() {
		l.mu.Unlock()
		if full {
			l.flush()
		}
	}()
	l.live = true
	l.updatedAt = nowMs
	l.noteAsked(event, nowMs)
	switch event.Kind {
	case "user":
		if !startsTurn {
			break
		}
		l.updatedAt = nowMs
		l.completedAt = 0
		l.running = true
		l.lastState = "working"
		l.gaveUp = false
	case "status":
		switch event.State {
		case "starting":
			l.running = false
			l.lastState = "starting"
			l.completedAt = 0
		case "working":
			l.running = true
			l.gaveUp = false
			if len(l.pending) == 0 {
				l.lastState = "working"
			}
			l.completedAt = 0
		case "waiting":
			l.running = true
			l.lastState = "waiting"
			if l.waitingAt == 0 {
				l.waitingAt = nowMs
			}
		case "idle":
			wasRunning := l.running
			l.running = false
			clear(l.pending)
			l.queue = nil
			l.questions = nil
			l.waitingAt = 0
			active := l.lastState == "working" || l.lastState == "waiting" || l.lastState == "background"
			if event.Code == terminalproto.ACPCodeUnwatched && (wasRunning || active) {
				l.gaveUp = true
			}
			if event.Background > 0 && (wasRunning || active) {
				// The turn is over but work it started still runs: not finished,
				// so no bell, card or push until that work ends. A stopped or
				// failed turn is never reopened by such a count.
				if l.lastState != "background" {
					l.backgroundAt = nowMs
				}
				l.lastState = "background"
				l.finishedTurn = true
				l.completedAt = 0
			} else if wasRunning || active {
				l.lastState = "finished"
				if l.gaveUp {
					// reet stopped waiting for work it was never told had ended.
					l.lastState = "unwatched"
				}
				l.gaveUp = false
				l.finishedTurn = true
				if l.completedAt == 0 {
					l.completedAt = nowMs
				}
			} else if l.lastState == "finished" || l.lastState == "unwatched" {
				// preserve existing completion
			} else if l.lastState == "" || l.lastState == "starting" {
				l.lastState = "quiet"
			}
		case "cancelled":
			l.running = false
			clear(l.pending)
			l.queue = nil
			l.questions = nil
			l.waitingAt = 0
			l.lastState = "quiet"
		case "error":
			l.running = false
			clear(l.pending)
			l.queue = nil
			l.questions = nil
			l.waitingAt = 0
			l.lastState = "failed"
			if l.completedAt == 0 {
				l.completedAt = nowMs
			}
		case "ended":
			l.running = false
			clear(l.pending)
			l.queue = nil
			l.questions = nil
			l.waitingAt = 0
			if l.lastState != "failed" {
				l.lastState = "finished"
				l.finishedTurn = true
				if l.completedAt == 0 {
					l.completedAt = nowMs
				}
			}
		}
	case "permission":
		if event.PermissionID != "" {
			_, exists := l.pending[event.PermissionID]
			hadPending := len(l.pending) > 0
			l.pending[event.PermissionID] = struct{}{}
			replaced := false
			for i := range l.queue {
				if l.queue[i].PermissionID == event.PermissionID {
					l.queue[i] = event
					replaced = true
					break
				}
			}
			if !replaced {
				l.queue = append(l.queue, event)
			}
			pending := !exists && hadPending
			if l.waitingAt == 0 || pending {
				l.waitingAt = nowMs
			}
			l.lastState = "waiting"
		}
	case "question":
		// A question counts as waiting like an approval card does, so the chat
		// shows as needing the person. It has no queue entry: the Needs you
		// summary for questions is a later stage.
		if event.QuestionID != "" {
			key := "q:" + event.QuestionID
			_, exists := l.pending[key]
			hadPending := len(l.pending) > 0
			l.pending[key] = struct{}{}
			replaced := false
			for i := range l.questions {
				if l.questions[i].QuestionID == event.QuestionID {
					l.questions[i] = event
					replaced = true
					break
				}
			}
			if !replaced {
				l.questions = append(l.questions, event)
			}
			pending := !exists && hadPending
			if l.waitingAt == 0 || pending {
				l.waitingAt = nowMs
			}
			l.lastState = "waiting"
		}
	case "question_resolved", "question_cancelled":
		if event.QuestionID != "" {
			delete(l.pending, "q:"+event.QuestionID)
			kept := l.questions[:0]
			for _, queued := range l.questions {
				if queued.QuestionID != event.QuestionID {
					kept = append(kept, queued)
				}
			}
			l.questions = kept
			if len(l.pending) == 0 {
				l.waitingAt = 0
				if l.lastState == "waiting" {
					if l.running {
						l.lastState = "working"
					} else {
						l.lastState = "quiet"
					}
				}
			}
		}
	case "permission_resolved", "permission_cancelled":
		if event.PermissionID != "" {
			delete(l.pending, event.PermissionID)
			kept := l.queue[:0]
			for _, queued := range l.queue {
				if queued.PermissionID != event.PermissionID {
					kept = append(kept, queued)
				}
			}
			l.queue = kept
			if len(l.pending) == 0 {
				l.waitingAt = 0
				if l.lastState == "waiting" {
					if l.running {
						l.lastState = "working"
					} else {
						l.lastState = "quiet"
					}
				}
			}
		}
	}
	if event.Kind == "permission" && event.PermissionID != "" {
		for i := range l.events {
			if l.events[i].Kind == "permission" && l.events[i].PermissionID == event.PermissionID {
				return
			}
		}
	}
	if event.Kind == "question" && event.QuestionID != "" {
		for i := range l.events {
			if l.events[i].Kind == "question" && l.events[i].QuestionID == event.QuestionID {
				return
			}
		}
	}
	if event.Kind == "status" && len(l.events) > 0 {
		last := l.events[len(l.events)-1]
		same := last.Kind == "status" && last.State == event.State && last.Detail == event.Detail
		if same {
			return
		}
	}
	l.seq++
	published := ChatEvent{Seq: l.seq, ACPEvent: event, size: len(data)}
	// kept is what the ring and the store hold. An event that carries on one the
	// ring has is folded into it under that one's seq, so a reader that replays
	// the ring still sees rising numbers; live subscribers get the event as it is.
	kept := published
	if i, folded := l.foldLocked(event); i >= 0 {
		if whole, err := json.Marshal(folded); err == nil {
			data = whole
			kept = ChatEvent{Seq: l.events[i].Seq, ACPEvent: folded, size: len(whole)}
			l.bytes += kept.size - l.events[i].size
			l.events[i] = kept
		}
	}
	if kept.Seq == published.Seq {
		l.events = append(l.events, kept)
		l.bytes += kept.size
	}
	for len(l.events) > maxChatEvents || l.bytes > maxChatBytes {
		drop := l.oldestHistoryEvent()
		l.bytes -= l.events[drop].size
		if drop == 0 {
			l.events[0] = ChatEvent{}
			l.events = l.events[1:]
		} else {
			copy(l.events[drop:], l.events[drop+1:])
			l.events[len(l.events)-1] = ChatEvent{}
			l.events = l.events[:len(l.events)-1]
		}
		l.truncated = true
	}
	if l.st != nil && !l.closing {
		write := chatWrite{seq: kept.Seq, at: nowMs, data: data}
		if i := slices.IndexFunc(l.writes, func(w chatWrite) bool { return w.seq == write.seq }); i >= 0 {
			l.writes[i] = write
		} else {
			l.writes = append(l.writes, write)
		}
		if l.writeTimer == nil {
			l.writeTimer = time.AfterFunc(chatWriteDelay, func() { l.flush() })
		}
		l.trims++
		full = len(l.writes) >= chatWriteBatch
	}
	for id, ch := range l.subs {
		select {
		case ch <- published:
		default:
			// A subscriber that cannot keep up reconnects and gets a reset,
			// rather than silently missing events.
			delete(l.subs, id)
			close(ch)
		}
	}
}

// foldLocked returns the ring event that event carries on, with the two merged,
// or -1 when it starts something new. It follows the browser's reducer
// (web/src/lib/chat.ts): a message and a thought stream as deltas, a tool call
// reports its latest state and leaves out what has not changed. Text is only
// joined to the last event, since what came between belongs between. What a
// tool call reports after its turn ended stays after that status, which would
// otherwise stop it on replay, and its end outside a turn is an event of its
// own, since Gaffer's goals read the highest seq as progress. The caller holds
// l.mu.
func (l *chatLog) foldLocked(event terminalproto.ACPEvent) (int, terminalproto.ACPEvent) {
	none := terminalproto.ACPEvent{}
	last := len(l.events) - 1
	switch {
	case event.Kind == "agent" && event.MessageID != "" && last >= 0:
		old := l.events[last].ACPEvent
		if old.Kind != "agent" || old.MessageID != event.MessageID || len(old.Text)+len(event.Text) > maxFoldedText {
			return -1, none
		}
		old.Text += event.Text
		old.Bad = old.Bad || event.Bad
		return last, old
	case event.Kind == "tool" && event.ToolCallID != "":
		i := last
		for i >= 0 && (l.events[i].Kind != "tool" || l.events[i].ToolCallID != event.ToolCallID) {
			if l.events[i].Kind == "status" && slices.Contains([]string{"idle", "cancelled", "error", "ended"}, l.events[i].State) {
				return -1, none
			}
			i--
		}
		if i < 0 {
			return -1, none
		}
		old := l.events[i].ACPEvent
		over := func(status string) bool { return status == "completed" || status == "failed" || status == "cancelled" }
		if !l.running && over(event.Status) && !over(old.Status) {
			return -1, none
		}
		if old.ToolKind == "think" || event.ToolKind == "think" {
			if i != last || old.ToolKind != event.ToolKind || len(old.Text)+len(event.Text) > maxFoldedText {
				return -1, none
			}
			event.Text = old.Text + event.Text
		}
		event.MessageID = cmp.Or(event.MessageID, old.MessageID)
		event.Title = cmp.Or(event.Title, old.Title)
		event.ToolKind = cmp.Or(event.ToolKind, old.ToolKind)
		event.Status = cmp.Or(event.Status, old.Status)
		event.Text = cmp.Or(event.Text, old.Text)
		event.Command = cmp.Or(event.Command, old.Command)
		event.Path = cmp.Or(event.Path, old.Path)
		event.Diff = cmp.Or(event.Diff, old.Diff)
		event.Additions = cmp.Or(event.Additions, old.Additions)
		event.Deletions = cmp.Or(event.Deletions, old.Deletions)
		event.DurationMs = cmp.Or(event.DurationMs, old.DurationMs)
		event.Bad = event.Bad || old.Bad
		event.Truncated = event.Truncated || old.Truncated
		if len(event.Locations) == 0 {
			event.Locations = old.Locations
		}
		return i, event
	}
	return -1, none
}

// takeWritesLocked removes the queued rows and, when the ring has evicted
// enough entries, the sequence below which the stored transcript can be
// trimmed. The caller holds l.writeMu and l.mu.
func (l *chatLog) takeWritesLocked() ([]chatWrite, int64) {
	if l.writeTimer != nil {
		l.writeTimer.Stop()
		l.writeTimer = nil
	}
	if len(l.writes) == 0 {
		return nil, 0
	}
	batch := l.writes
	l.writes = nil
	var trimSeq int64
	if l.trims >= 32 && len(l.events) > 0 {
		l.trims = 0
		trimSeq = l.events[0].Seq
	}
	return batch, trimSeq
}

// flush stores the queued rows. It reports whether they are stored.
func (l *chatLog) flush() bool {
	l.writeMu.Lock()
	defer l.writeMu.Unlock()
	return l.flushWriting()
}

// flushWriting is flush for a caller that holds l.writeMu. It never runs while
// l.mu is held.
func (l *chatLog) flushWriting() bool {
	l.mu.Lock()
	batch, trimSeq := l.takeWritesLocked()
	l.mu.Unlock()
	if len(batch) == 0 || l.st == nil {
		return true
	}
	events := make([]store.StoredChatEvent, len(batch))
	for i := range batch {
		events[i] = store.StoredChatEvent{Seq: batch[i].seq, At: batch[i].at, Event: batch[i].data}
	}
	if err := l.st.AppendTerminalChatEventsFor(l.uid, l.sessionID, events); err != nil {
		return false
	}
	if trimSeq > 0 {
		_ = l.st.TrimTerminalChatEventsFor(l.uid, l.sessionID, trimSeq)
	}
	return true
}

// unload frees the ring of a chat that has closed, once it is stored and nobody
// reads it. A long-running controller otherwise keeps every ended chat's
// transcript in memory. The attention state stays.
func (l *chatLog) unload() {
	l.writeMu.Lock()
	defer l.writeMu.Unlock()
	l.mu.Lock()
	keep := !l.loaded || l.closing || len(l.subs) > 0
	l.mu.Unlock()
	if keep || !l.flushWriting() {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.subs) == 0 && len(l.writes) == 0 {
		l.events, l.bytes, l.loaded = nil, 0, false
	}
}

// Keep actionable cards and the latest status ahead of old output, as the
// connector's detached queue does. The hard ceilings still apply if pending
// state alone fills the ring; in that case the oldest record is evicted.
// The caller holds l.mu.
func (l *chatLog) oldestHistoryEvent() int {
	latestStatus := -1
	for i := len(l.events) - 1; i >= 0; i-- {
		if l.events[i].Kind == "status" {
			latestStatus = i
			break
		}
	}
	for i, event := range l.events {
		settled := event.State != "waiting" || len(l.pending) > 0
		if i == latestStatus && settled {
			continue
		}
		if event.Kind == "permission" {
			if _, waiting := l.pending[event.PermissionID]; waiting {
				continue
			}
		}
		if event.Kind == "question" {
			if _, waiting := l.pending["q:"+event.QuestionID]; waiting {
				continue
			}
		}
		return i
	}
	return 0
}

// ApplyChatAttention overlays live structured-chat attention state onto a
// session record when the session is a structured chat.
func (b *Broker) ApplyChatAttention(uid int64, s *store.TerminalSession) {
	if s == nil || !s.Structured {
		return
	}
	s.AttentionSource = "chat"
	var l *chatLog
	if s.State.ReservesQuota() {
		l = b.restoreChat(uid, *s)
	} else {
		// The chat has closed: what was allowed for it is forgotten, and its
		// ring goes once nobody reads it.
		b.mu.Lock()
		l = b.chats[chatKey{uid, s.ID}]
		delete(b.approvals, chatKey{uid, s.ID})
		b.mu.Unlock()
		if l != nil {
			l.unload()
		}
	}
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	waiting := len(l.pending) > 0 || l.lastState == "waiting"
	if waiting && s.State == terminalproto.Running {
		s.Attention = "waiting"
		if len(l.queue) > 0 {
			first := l.queue[0]
			cmd, shortened := previewText(first.Command, 240)
			s.PendingPermission = &store.PendingPermission{
				PermissionID: first.PermissionID, Title: first.Title, ToolKind: first.ToolKind,
				Command: cmd, Path: first.Path, Truncated: first.Truncated || shortened,
				Queued: len(l.queue) - 1, ClosesAt: l.closesAt(first.PermissionID),
			}
		}
		if len(l.questions) > 0 && l.questions[0].Question != nil {
			first := l.questions[0]
			message, shortened := previewText(first.Question.Message, 240)
			s.PendingQuestion = &store.PendingQuestion{QuestionID: first.QuestionID, Message: message, Truncated: shortened, Queued: len(l.questions) - 1, ClosesAt: l.closesAt("q:" + first.QuestionID)}
		}
		if l.waitingAt > s.BellAt {
			s.BellAt = l.waitingAt
		}
		if s.BellAt > 0 {
			s.ChangedSinceSeen = s.BellAt > s.SeenAt
		} else {
			s.ChangedSinceSeen = true
		}
		return
	}
	if l.running && s.State == terminalproto.Running {
		s.Attention = "working"
		if l.updatedAt > s.ActivityAt {
			s.ActivityAt = l.updatedAt
		}
		return
	}
	if l.lastState == "background" && s.State == terminalproto.Running {
		s.Attention = "working"
		s.ChatStatus, s.HeldSince = "background", l.backgroundAt
		if l.updatedAt > s.ActivityAt {
			s.ActivityAt = l.updatedAt
		}
		return
	}
	if l.lastState == "failed" {
		s.Attention = "failed"
		at := l.completedAt
		if at == 0 {
			at = s.UpdatedAt
		}
		s.UpdatedAt = at
		s.ChangedSinceSeen = at > s.SeenAt
		return
	}
	if l.lastState == "finished" || l.lastState == "unwatched" {
		// Stopped waiting reads as a finish that needs a look; its chat status says which.
		s.ChatStatus = l.lastState
		at := l.completedAt
		if at == 0 {
			at = s.UpdatedAt
		}
		s.UpdatedAt = at
		if s.State == terminalproto.Running && at <= s.SeenAt {
			s.Attention = "quiet"
			s.ChangedSinceSeen = false
			return
		}
		s.Attention = "finished"
		s.ChangedSinceSeen = at > s.SeenAt
		return
	}
	if s.State == terminalproto.Running {
		s.Attention = "quiet"
		s.ChangedSinceSeen = false
	}
}

// previewText bounds a command shown on a Home card; the full text stays in the chat.
// It reports whether the preview was shortened so callers can mark it truncated.
func previewText(s string, max int) (string, bool) {
	if len(s) <= max {
		return s, false
	}
	for max > 0 && !utf8.RuneStart(s[max]) {
		max--
	}
	return s[:max] + "…", true
}

func (l *chatLog) subscribe() (snapshot []ChatEvent, truncated bool, events <-chan ChatEvent, cancel func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	snapshot = append([]ChatEvent(nil), l.events...)
	truncated = l.truncated
	ch := make(chan ChatEvent, 256)
	id := l.nextSub
	l.nextSub++
	if len(l.subs) >= maxChatSubs {
		// Oldest subscriber is dropped; its stream reconnects and resets.
		oldest := -1
		for id := range l.subs {
			if oldest < 0 || id < oldest {
				oldest = id
			}
		}
		if oldest >= 0 {
			close(l.subs[oldest])
			delete(l.subs, oldest)
		}
	}
	l.subs[id] = ch
	cancel = func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		if ch, ok := l.subs[id]; ok {
			delete(l.subs, id)
			close(ch)
		}
	}
	return snapshot, truncated, ch, cancel
}

// permissionEvent finds a card still in the ring, so a for-session answer can
// remember exactly what the person saw.
func (l *chatLog) permissionEvent(permissionID string) (terminalproto.ACPEvent, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.loadLocked()
	for i := len(l.events) - 1; i >= 0; i-- {
		event := l.events[i].ACPEvent
		if event.Kind == "permission" && event.PermissionID == permissionID {
			return event, true
		}
	}
	return terminalproto.ACPEvent{}, false
}

func (l *chatLog) close() {
	l.mu.Lock()
	l.closing = true
	if l.heldTimer != nil {
		l.heldTimer.Stop()
		l.heldTimer = nil
	}
	for id, ch := range l.subs {
		delete(l.subs, id)
		close(ch)
	}
	l.mu.Unlock()
	// This also waits for a batch another flush is committing, before the caller
	// deletes the transcript or shuts down.
	l.flush()
}

func (b *Broker) chatLog(uid int64, session string) *chatLog {
	b.mu.Lock()
	defer b.mu.Unlock()
	key := chatKey{uid, session}
	l := b.chats[key]
	if l == nil {
		l = newChatLog()
		l.st, l.uid, l.sessionID = b.st, uid, session
		b.chats[key] = l
	}
	return l
}

// loadLocked restores a chat's stored transcript into the ring, so a controller
// restart, a reboot or an unloaded ring does not lose the conversation the
// browser was showing. A live ring always wins: an event published before this
// runs keeps its seq and the stored rows continue from there. The caller holds
// l.mu, so a reader or an event never sees a ring between unloaded and loaded.
func (l *chatLog) loadLocked() {
	if l.st == nil || l.loaded {
		return
	}
	l.loaded = true
	stored, err := l.st.TerminalChatEventsFor(l.uid, l.sessionID)
	if err != nil || len(stored) == 0 || len(l.events) > 0 {
		return
	}
	for _, e := range stored {
		var event terminalproto.ACPEvent
		if json.Unmarshal(e.Event, &event) != nil {
			continue
		}
		l.events = append(l.events, ChatEvent{Seq: e.Seq, ACPEvent: event, size: len(e.Event)})
		l.bytes += len(e.Event)
		l.noteAsked(event, e.At)
	}
	if len(l.events) == 0 {
		return
	}
	// Never back: an unloaded ring keeps counting from where it was.
	l.seq = max(l.seq, l.events[len(l.events)-1].Seq)
	l.truncated = l.events[0].Seq > 1
}

func (b *Broker) restoreChat(uid int64, s store.TerminalSession) *chatLog {
	if !s.Structured {
		return nil
	}
	l := b.chatLog(uid, s.ID)
	restoredHold := false
	defer func() {
		// The broker's own bound, which also ends a hold restored past it.
		if restoredHold {
			b.holdBackground(uid, s.ID, l)
		}
	}()
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.live {
		if s.BellAt > 0 && l.waitingAt == 0 {
			l.waitingAt = s.BellAt
			l.lastState = "waiting"
			l.running = true
			if s.ActivityAt > l.updatedAt {
				l.updatedAt = s.ActivityAt
			}
			if s.BellAt > l.updatedAt {
				l.updatedAt = s.BellAt
			}
		} else if s.ChatStatus == "finished" || s.ChatStatus == "unwatched" {
			l.lastState = s.ChatStatus
			l.completedAt = s.CompletedAt
			l.finishedTurn = s.CompletedAt != 0
			l.updatedAt = s.CompletedAt
			l.running = false
		} else if s.ChatStatus == "failed" {
			l.lastState = "failed"
			l.completedAt = s.CompletedAt
			l.finishedTurn = s.CompletedAt != 0
			l.updatedAt = s.CompletedAt
			l.running = false
		} else if s.ChatStatus == "background" {
			l.updatedAt = s.ActivityAt
			l.lastState = "background"
			l.backgroundAt = s.HeldSince
			if l.backgroundAt == 0 {
				l.backgroundAt = s.ActivityAt
			}
			restoredHold = true
		} else if s.ChatStatus == "working" {
			l.lastState = "working"
			l.running = true
			if s.ActivityAt > 0 {
				l.updatedAt = s.ActivityAt
			}
		} else if s.ActivityAt > 0 && l.lastState == "" {
			l.updatedAt = s.ActivityAt
			if time.Since(time.UnixMilli(s.ActivityAt)) <= 30*time.Second {
				l.running = true
				l.lastState = "working"
			}
		}
	}
	return l
}

// restoreSwitchedChat makes sure a ring exists for a row a switch (or its late
// answer) has just made a chat. The ring holds the session/load replay. The
// row's attention fields describe the session before the switch (an old turn,
// a terminal bell), so they never mark the new chat running or waiting; only a
// finished or failed outcome is kept for an empty ring.
func (b *Broker) restoreSwitchedChat(uid int64, s store.TerminalSession) {
	l := b.chatLog(uid, s.ID)
	l.mu.Lock()
	defer l.mu.Unlock()
	emptyRing := l.seq == 0 && l.lastState == ""
	finished := s.ChatStatus == "finished" || s.ChatStatus == "failed" || s.ChatStatus == "unwatched"
	if emptyRing && finished {
		l.lastState = s.ChatStatus
		l.completedAt = s.CompletedAt
		l.finishedTurn = s.CompletedAt != 0
		l.updatedAt = s.CompletedAt
	}
}

// chatFinishedATurn reports whether the live chat log has seen a turn end without an error.
func (b *Broker) chatFinishedATurn(uid int64, session string) bool {
	b.mu.Lock()
	l := b.chats[chatKey{uid, session}]
	b.mu.Unlock()
	if l == nil {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.finishedTurn
}

func (b *Broker) restoreAgentChats(uid int64, agent string) {
	if b.st == nil {
		return
	}
	sessions, err := b.st.TerminalSessionsFor(uid)
	if err != nil {
		return
	}
	for _, s := range sessions {
		owns := s.AgentID == agent && s.Structured
		if owns && s.State.ReservesQuota() {
			b.restoreChat(uid, s)
			b.startChatQueue(uid, s.ID)
		}
	}
}

// backgroundHold is the broker's own bound on a held chat. A variable so tests can shorten it.
var backgroundHold = terminalproto.BackgroundHoldLimit

// holdBackground ends a held chat at the limit even when no word comes from
// the machine: a lost connection must not leave it working in the background
// for good. A hold already past the limit ends now, and is stored.
func (b *Broker) holdBackground(uid int64, session string, l *chatLog) {
	l.mu.Lock()
	if l.lastState != "background" || l.heldTimer != nil {
		l.mu.Unlock()
		return
	}
	at := l.backgroundAt
	wait := time.Until(time.UnixMilli(at).Add(backgroundHold))
	l.heldTimer = time.AfterFunc(max(0, wait), func() {
		l.mu.Lock()
		l.heldTimer = nil
		if l.closing {
			// A closed log was replaced or ended; its state is no longer the chat's.
			l.mu.Unlock()
			return
		}
		expired := l.lastState == "background" && l.backgroundAt == at
		if expired {
			// The hold ended when the bound passed, which a restart may only notice later.
			l.completedAt = time.UnixMilli(at).Add(backgroundHold).UnixMilli()
		}
		l.mu.Unlock()
		if expired {
			// The machine said nothing, so the transcript says why the chat stopped waiting, and
			// ends on a status that says so: the open chat and a replay read it, not only the list.
			if row, err := b.st.TerminalSessionFor(uid, session); err == nil {
				l.publish(terminalproto.ACPEvent{Kind: "notice", Text: unwatchedNotice(terminalproto.ToolName(row.Tool), b.machineName(uid, row.AgentID))})
			}
			l.publish(terminalproto.ACPEvent{Kind: "status", State: "idle", Code: terminalproto.ACPCodeUnwatched})
			b.saveChatAttention(uid, session, l)
		} else {
			// A later hold began while this one waited.
			b.holdBackground(uid, session, l)
		}
	})
	l.mu.Unlock()
}

// saveChatAttention stores what the chat log says about the chat's attention.
// A closed log is no longer the chat's, so it stores nothing.
func (b *Broker) saveChatAttention(uid int64, session string, l *chatLog) {
	if b.st == nil {
		return
	}
	l.mu.Lock()
	if l.closing {
		l.mu.Unlock()
		return
	}
	actAt, waitAt := l.updatedAt, l.waitingAt
	st, compAt, held := l.lastState, l.completedAt, l.heldSinceLocked()
	changed := st != l.told
	l.told = st
	l.mu.Unlock()
	_ = b.st.SetTerminalChatStateFor(uid, session, actAt, waitAt, st, compAt, held)
	if !changed {
		return
	}
	// Told after the state is stored, so whoever looks finds it.
	b.mu.Lock()
	hear := b.chatChanged
	b.mu.Unlock()
	if hear != nil {
		hear(uid, session, st)
	}
}

// heldSinceLocked is when the chat began holding work, while it holds any.
func (l *chatLog) heldSinceLocked() int64 {
	if l.lastState == "background" {
		return l.backgroundAt
	}
	return 0
}

// machineName is how the person knows the machine a session runs on.
func (b *Broker) machineName(uid int64, agentID string) string {
	if agents, err := b.st.SyncAgentsWithVMsFor(uid); err == nil {
		for _, a := range agents {
			if a.ID == agentID && a.Host != "" {
				return a.Host
			}
		}
	}
	return "its machine"
}

// unwatchedNotice is the controller's word when its own bound ends a hold the machine never ended.
func unwatchedNotice(agent, machine string) string {
	if agent == "" {
		agent = "The agent"
	}
	after := strconv.Itoa(int(terminalproto.BackgroundHoldLimit/time.Minute)) + " minutes"
	return agent + " never said whether its background work finished, and its machine went quiet. After " + after + " reet stopped waiting; it may still be running on " + machine + "."
}

func (b *Broker) publishChat(uid int64, session string, event terminalproto.ACPEvent) {
	b.mu.Lock()
	l := b.chats[chatKey{uid, session}]
	wake := b.queueWorkers[chatKey{uid, session}]
	b.mu.Unlock()
	if l != nil {
		l.publish(event)
		b.holdBackground(uid, session, l)
		attentionKind := event.Kind == "status" || event.Kind == "permission" ||
			event.Kind == "permission_resolved" || event.Kind == "permission_cancelled" ||
			event.Kind == "question" || event.Kind == "question_resolved" ||
			event.Kind == "question_cancelled" || event.Kind == "user"
		if b.st != nil && attentionKind {
			b.saveChatAttention(uid, session, l)
		}
	}
	if event.Kind == "status" && (event.State == "idle" || event.State == "cancelled") {
		// An error is left to the next pass: it pauses the queue, and more of
		// the turn can still follow it.
		select {
		case wake <- struct{}{}:
		default:
		}
	}
	resolved := event.Kind == "permission_resolved" && event.Allow != nil
	if resolved && *event.Allow {
		if s, err := b.st.TerminalSessionFor(uid, session); err == nil && s.Yolo {
			b.auditYoloAllow(uid, s, event.PermissionID)
		}
	}
	if event.Kind == "user" || event.Kind == "status" && event.State == "idle" {
		// The turn is over: the next approval YOLO gives starts a new audit row.
		b.endYoloRollup(uid, session)
	}
	if event.Kind == "permission" && event.PermissionID != "" {
		// A person can allow one command, file or tool for the rest of the
		// chat. The controller answers that repeat itself; the machine still
		// emits the real permission_resolved, which is what the person sees.
		if key := permissionKey(event); key != "" && b.sessionAllowed(uid, session, key) {
			b.autoAnswer(uid, session, event.PermissionID)
		}
	}
}

// permissionKey names the narrowest repeatable thing a card asks for. It is
// empty when a card has nothing stable to match, so it is never remembered.
// A truncated card shows only the start of what it asks, which a different
// request can share, so it has no key either.
func permissionKey(event terminalproto.ACPEvent) string {
	if event.ToolKind == "" || event.Truncated {
		return ""
	}
	if event.Command != "" {
		return event.ToolKind + "\x00" + event.Command
	}
	if event.Path != "" {
		return event.ToolKind + "\x00" + event.Path
	}
	return ""
}

func (b *Broker) sessionAllowed(uid int64, session, key string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.approvals[chatKey{uid, session}][key]
}

func (b *Broker) allowForSession(uid int64, session, key string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	keys := b.approvals[chatKey{uid, session}]
	if keys == nil {
		keys = map[string]bool{}
		b.approvals[chatKey{uid, session}] = keys
	}
	keys[key] = true
}

func (b *Broker) autoAnswer(uid int64, session, permissionID string) {
	if !b.start() {
		return
	}
	go func() {
		defer b.wg.Done()
		s, err := b.structuredSession(uid, session)
		if err != nil {
			return
		}
		p, err := b.peer(uid, s.AgentID, true)
		if err != nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), chatCallTimeout)
		defer cancel()
		reply, err := p.callWithin(ctx, terminalproto.Message{RequestID: ID(), SessionID: session,
			Body: &terminalproto.ACPPermission{PermissionID: permissionID, Allow: true}}, chatCallTimeout)
		if chatAck(reply, err) != nil {
			return
		}
		_ = b.st.AddEventFor(uid, "machine", "session-allow", "", map[string]string{
			"machine": s.AgentID, "tool": s.Tool, "session": session, "permission": permissionID,
		})
	}()
}

// SubscribeChat returns the current ring and a subscription. The caller must
// cancel it. A reconnecting client always starts from a reset and the full
// current ring; Seq lets it ignore a duplicate it has already shown.
func (b *Broker) SubscribeChat(uid int64, session string) ([]ChatEvent, bool, <-chan ChatEvent, func()) {
	return b.chatLog(uid, session).subscribe()
}

// CloseChat forgets a chat's in-memory history and closes its subscribers.
// The session record remains; an archived chat has no transcript to reopen.
func (b *Broker) CloseChat(uid int64, session string) { b.closeChat(uid, session) }

func (b *Broker) closeChat(uid int64, session string) {
	b.mu.Lock()
	key := chatKey{uid, session}
	l := b.chats[key]
	delete(b.chats, key)
	delete(b.approvals, key)
	st := b.st
	b.mu.Unlock()
	b.endYoloRollup(uid, session)
	if l != nil {
		l.close()
	}
	if st != nil {
		_ = st.DeleteTerminalChatEventsFor(uid, session)
	}
}

func (b *Broker) chatExists(uid int64, session string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, ok := b.chats[chatKey{uid, session}]
	return ok
}

// sessionRunsOn says whether the session runs on the machine with this enrolment id.
func (b *Broker) sessionRunsOn(uid int64, session, agent string) bool {
	s, err := b.st.TerminalSessionFor(uid, session)
	return err == nil && s.AgentID == agent
}

// chatOwnedBy says whether a chat's log is in memory and its session runs on this machine. The machine is read once
// and kept on the log, since a session never changes machine.
func (b *Broker) chatOwnedBy(uid int64, session, agent string) bool {
	b.mu.Lock()
	l := b.chats[chatKey{uid, session}]
	st := b.st
	b.mu.Unlock()
	if l == nil {
		return false
	}
	l.mu.Lock()
	owner := l.agent
	l.mu.Unlock()
	if owner == "" {
		s, err := st.TerminalSessionFor(uid, session)
		if err != nil {
			return false
		}
		owner = s.AgentID
		l.mu.Lock()
		l.agent = owner
		l.mu.Unlock()
	}
	return owner == agent
}

// structuredSession is a running chat the account may still use. A chat whose switch the account has turned off is
// closed to messages, answers and changes with one clear reason, rather than half-working until it ends.
func (b *Broker) structuredSession(uid int64, session string) (store.TerminalSession, error) {
	s, err := b.liveStructuredSession(uid, session)
	if err != nil {
		return s, err
	}
	if b.st.ChatOffFor(uid, s.Tool) {
		return s, ErrChatOff
	}
	return s, nil
}

// liveStructuredSession is a running chat whatever its switch says. Stopping a chat never needs the switch on.
func (b *Broker) liveStructuredSession(uid int64, session string) (store.TerminalSession, error) {
	s, err := b.st.TerminalSessionFor(uid, session)
	if err != nil {
		return s, err
	}
	if !s.Structured || !terminalproto.ReviewedChatTool(s.Tool) {
		return s, ErrACPUnsupported
	}
	if s.State != terminalproto.Running {
		return s, ErrACPClosed
	}
	return s, nil
}

const messageNotSent = "your message was not sent"

func (b *Broker) PromptChat(ctx context.Context, uid int64, session, text string, images []string) error {
	return b.promptChat(ctx, uid, session, text, images, false)
}

// promptChat is PromptChat. queued is a delivery from the queue, whose message
// is shown only once the machine has answered: a busy agent leaves it queued,
// and it would otherwise be shown twice with a false "not sent" in between.
func (b *Broker) promptChat(ctx context.Context, uid int64, session, text string, images []string, queued bool) error {
	if !terminalproto.ValidACPPrompt(text, images) {
		return terminalproto.ErrInvalid
	}
	s, err := b.structuredSession(uid, session)
	if err != nil {
		return err
	}
	p, err := b.peer(uid, s.AgentID, true)
	if err != nil {
		return err
	}
	if len(text) > terminalproto.MaxChatPromptBytes {
		caps, err := b.st.RemoteCapabilitiesFor(uid, s.AgentID)
		if err != nil || caps.Generation != p.Generation {
			return ErrNotSent
		}
		if !caps.Capabilities.ACPLongPrompt {
			return ErrACPLongPromptUnsupported
		}
	}
	if len(images) > 0 {
		caps, err := b.st.RemoteCapabilitiesFor(uid, s.AgentID)
		if err != nil || caps.Generation != p.Generation {
			return ErrOffline
		}
		if chat, ok := caps.Capabilities.ChatAgent(s.Tool); !ok || !chat.Images {
			return ErrACPImagesUnsupported
		}
	}
	// An agent that offers modes does not get a message while its mode is unknown: after a switch that was not
	// confirmed it may be in a mode that never asks, and the person has not yet chosen one.
	if s.AgentMode == "" {
		if caps, err := b.st.RemoteCapabilitiesFor(uid, s.AgentID); err == nil && caps.Generation == p.Generation {
			chat, ok := caps.Capabilities.ChatAgent(s.Tool)
			hasModes := ok && caps.Capabilities.ACPAgentMode && len(chat.Modes) > 0
			if hasModes {
				return ErrACPModeUnknown
			}
		}
	}
	if err := b.settleYoloRecheck(ctx, uid, session, messageNotSent); err != nil {
		return err
	}
	shown := text
	if strings.TrimSpace(shown) == "" && len(images) > 0 {
		shown = "Image attached."
	}
	echo := terminalproto.ACPEvent{Kind: "user", Text: shown}
	if !queued {
		b.chatLog(uid, session).publish(echo)
	}
	reply, err := p.callWithin(ctx, terminalproto.Message{RequestID: ID(), SessionID: session, Body: &terminalproto.ACPPrompt{Text: text, Images: images}}, chatCallTimeout)
	ack := chatAck(reply, err)
	if r, ok := reply.Body.(*terminalproto.Result); ok && r.Code == terminalproto.Failed {
		ack = ErrACPImageUnavailable
	}
	if queued {
		if errors.Is(ack, ErrACPBusy) {
			return ack
		}
		// The turn may be over, or never have begun, by the time of this answer.
		// The machine's own working status is what says one started.
		b.chatLog(uid, session).publishEvent(echo, false)
	}
	if ack != nil {
		name := terminalproto.ToolName(s.Tool)
		text := "That message was not sent to " + name + "."
		var lost errReplyLost
		if errors.As(err, &lost) {
			text = "We didn't hear back. " + name + " may have the message; check the chat before sending it again."
		}
		b.chatLog(uid, session).publish(terminalproto.ACPEvent{Kind: "notice", Text: text, Bad: true})
		return ack
	}
	// The agent took the message, so it is a real task. A naming failure must
	// never fail a send that already went out, hence the ignored error.
	_, _ = b.st.RetitleChatFromPrompt(uid, session, text)
	return nil
}

func chatAck(reply terminalproto.Message, err error) error {
	if err != nil {
		return err
	}
	if r, ok := reply.Body.(*terminalproto.Result); ok {
		switch r.Code {
		case terminalproto.OK:
			return nil
		case terminalproto.Conflict:
			return ErrACPBusy
		case terminalproto.NotFound:
			return ErrACPClosed
		}
	}
	return ErrACPClosed
}

func (b *Broker) CancelChat(ctx context.Context, uid int64, session string) error {
	s, err := b.liveStructuredSession(uid, session)
	if err != nil {
		return err
	}
	// A locked machine still stops a chat when asked: cancelling only ends
	// work, so it is on the lock's allow-list.
	p, err := b.peer(uid, s.AgentID, !b.Locked(uid, s.AgentID))
	if err != nil {
		return err
	}
	reply, err := p.callWithin(ctx, terminalproto.Message{RequestID: ID(), SessionID: session, Body: &terminalproto.ACPCancel{}}, chatCallTimeout)
	return chatAck(reply, err)
}

// PendingPermissionChat is an approval that still waits, with the whole of its command or change. Truncated says the
// machine cut it short.
func (b *Broker) PendingPermissionChat(uid int64, s store.TerminalSession, permissionID string) (terminalproto.ACPEvent, bool) {
	l := b.restoreChat(uid, s)
	if l == nil {
		return terminalproto.ACPEvent{}, false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, event := range l.queue {
		if event.PermissionID == permissionID {
			return event, true
		}
	}
	return terminalproto.ACPEvent{}, false
}

func (b *Broker) PermissionChat(ctx context.Context, uid int64, session, permissionID string, allow, forSession bool) error {
	s, err := b.structuredSession(uid, session)
	if err != nil {
		return err
	}
	p, err := b.peer(uid, s.AgentID, true)
	if err != nil {
		return err
	}
	event, shown := b.chatLog(uid, session).permissionEvent(permissionID)
	if allow && shown && event.Truncated {
		return ErrPermissionTruncated
	}
	reply, err := p.callWithin(ctx, terminalproto.Message{RequestID: ID(), SessionID: session,
		Body: &terminalproto.ACPPermission{PermissionID: permissionID, Allow: allow}}, chatCallTimeout)
	if err != nil {
		return err
	}
	if r, ok := reply.Body.(*terminalproto.Result); ok {
		switch r.Code {
		case terminalproto.OK:
			// Remembered only once the machine took the answer: a card that was
			// already denied or closed must not allow its repeats.
			if allow && forSession && shown {
				if key := permissionKey(event); key != "" {
					b.allowForSession(uid, session, key)
				}
			}
			return nil
		case terminalproto.Conflict:
			return ErrACPBusy
		}
	}
	return ErrACPClosed
}

// PendingQuestionChat returns the earliest typed question a chat is waiting
// on. alone is whether that question is the only thing the chat waits for:
// no approval card and no second question.
func (b *Broker) PendingQuestionChat(uid int64, session string) (id string, question terminalproto.ACPQuestion, alone, ok bool) {
	s, err := b.structuredSession(uid, session)
	if err != nil {
		return "", terminalproto.ACPQuestion{}, false, false
	}
	l := b.restoreChat(uid, s)
	if l == nil {
		return "", terminalproto.ACPQuestion{}, false, false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.questions) == 0 || l.questions[0].Question == nil {
		return "", terminalproto.ACPQuestion{}, false, false
	}
	first := l.questions[0]
	return first.QuestionID, *first.Question, len(l.pending) == 1 && len(l.questions) == 1, true
}

// AnswerQuestionChat delivers the person's answer to a typed agent question. It
// is scoped to the caller's own chat, requires the machine and the agent to
// offer questions, and leaves validation to the machine, which holds the
// question. A rejected answer is a *QuestionInvalidError and the question keeps
// waiting. Answer content is never logged; only the action is audited.
func (b *Broker) AnswerQuestionChat(ctx context.Context, uid int64, session, questionID, action string, answers json.RawMessage) error {
	body := &terminalproto.ACPQuestionAnswer{QuestionID: questionID, Action: action, Answers: answers}
	if !body.Valid() {
		return terminalproto.ErrInvalid
	}
	s, err := b.structuredSession(uid, session)
	if err != nil {
		return err
	}
	p, err := b.peer(uid, s.AgentID, true)
	if err != nil {
		return err
	}
	caps, err := b.st.RemoteCapabilitiesFor(uid, s.AgentID)
	if err != nil || caps.Generation != p.Generation {
		return ErrOffline
	}
	chat, ok := caps.Capabilities.ChatAgent(s.Tool)
	valid := ok && chat.Questions && caps.Capabilities.ACPQuestions
	if !valid {
		return ErrACPQuestionUnsupported
	}
	reply, err := p.callWithin(ctx, terminalproto.Message{RequestID: ID(), SessionID: session, Body: body}, chatCallTimeout)
	if err != nil {
		return err
	}
	result, ok := reply.Body.(*terminalproto.Result)
	if !ok {
		return ErrACPClosed
	}
	switch result.Code {
	case terminalproto.OK:
		_ = b.st.AddEventFor(uid, "machine", "question-answer", "", map[string]string{
			"machine": s.AgentID, "tool": s.Tool, "session": session, "action": action,
		})
		return nil
	case terminalproto.QuestionInvalid:
		return &QuestionInvalidError{Detail: result.Detail}
	case terminalproto.Conflict:
		return ErrQuestionGone
	}
	return ErrACPClosed
}

// SetChatYolo switches a live chat between asking the person and answering
// every permission itself. Turning YOLO on keeps every gate a launch does: the
// account setting, its project's, the agent's reviewed option and the machine's
// acceptance. Turning it off never reads the project's setting.
func (b *Broker) SetChatYolo(ctx context.Context, uid int64, session string, yolo bool) error {
	s, err := b.structuredSession(uid, session)
	if err != nil {
		return err
	}
	if yolo {
		if err := b.yoloAllowed("nothing was changed"); err != nil {
			return err
		}
		if !terminalproto.ToolTakesYolo(s.Tool) {
			return ErrYoloRefused
		}
		if err := b.sessionYoloRefusal(uid, s, ". This chat stays on Ask me."); err != nil {
			return err
		}
	}
	p, err := b.peer(uid, s.AgentID, true)
	if err != nil {
		return err
	}
	caps, err := b.st.RemoteCapabilitiesFor(uid, s.AgentID)
	if err != nil || caps.Generation != p.Generation {
		return ErrOffline
	}
	if chat, ok := caps.Capabilities.ChatAgent(s.Tool); !ok || !chat.Approval {
		return ErrACPApprovalUnsupported
	}
	if yolo && !caps.Capabilities.Yolo {
		return ErrYoloRefused
	}
	reply, err := p.callWithin(ctx, terminalproto.Message{RequestID: ID(), SessionID: session,
		Body: &terminalproto.ACPMode{Yolo: yolo}}, chatCallTimeout)
	var lost errReplyLost
	if yolo && errors.As(err, &lost) {
		// The machine may have switched and be answering cards itself, so the
		// chat must not go on saying Ask me. Turning it off again is one click.
		_ = b.st.SetTerminalYoloFor(uid, session, true)
		_ = b.st.AddEventFor(uid, "machine", "yolo-mode", "", map[string]string{
			"machine": s.AgentID, "tool": s.Tool, "session": session, "mode": "yolo", "reply": "lost",
		})
	}
	if err := chatAck(reply, err); err != nil {
		return err
	}
	if err := b.st.SetTerminalYoloFor(uid, session, yolo); err != nil {
		return err
	}
	mode := "ask"
	if yolo {
		mode = "yolo"
	}
	_ = b.st.AddEventFor(uid, "machine", "yolo-mode", "", map[string]string{
		"machine": s.AgentID, "tool": s.Tool, "session": session, "mode": mode,
	})
	return nil
}

// chatCallTimeout bounds a chat command's acknowledgement. The model turn is
// not waited for; its events arrive on the same control connection.
var chatCallTimeout = 10 * time.Second

// SetAgentMode moves a live chat to one of the modes its machine lists in the
// agent's descriptor. The machine confirms the mode with the agent before it
// answers OK, so a success here means the chat is in that mode.
func (b *Broker) SetAgentMode(ctx context.Context, uid int64, session, mode string) error {
	if !terminalproto.ValidAgentMode(mode) {
		return terminalproto.ErrInvalid
	}
	s, err := b.structuredSession(uid, session)
	if err != nil {
		return err
	}
	p, err := b.peer(uid, s.AgentID, true)
	if err != nil {
		return err
	}
	caps, err := b.st.RemoteCapabilitiesFor(uid, s.AgentID)
	if err != nil || caps.Generation != p.Generation {
		return ErrOffline
	}
	chat, ok := caps.Capabilities.ChatAgent(s.Tool)
	valid := ok && caps.Capabilities.ACPAgentMode && slices.Contains(chat.Modes, mode)
	if !valid {
		return ErrACPAgentModeUnsupported
	}
	reply, err := p.callWithin(ctx, terminalproto.Message{RequestID: ID(), SessionID: session, Body: &terminalproto.ACPAgentMode{Mode: mode}}, chatCallTimeout)
	result, ok := reply.Body.(*terminalproto.Result)
	if ok && err == nil {
		rejected := result.Code != terminalproto.OK && result.Code != terminalproto.Conflict &&
			result.Code != terminalproto.NotFound
		if rejected {
			// The agent may or may not have switched, so the stored mode is no longer known.
			_ = b.st.RecordTerminalAgentModeFor(uid, session, "")
			return ErrACPAgentModeRejected
		}
	}
	// A request that was sent but never answered (the connection closed, the call was
	// cancelled, or the acknowledgement timed out) may have been applied, so the stored
	// mode is no longer known. A failure before anything was sent, and an answer that
	// says the chat was busy or gone, leave it as it was.
	var lost errReplyLost
	if errors.As(err, &lost) {
		_ = b.st.RecordTerminalAgentModeFor(uid, session, "")
	}
	if err := chatAck(reply, err); err != nil {
		return err
	}
	return b.st.RecordTerminalAgentModeFor(uid, session, mode)
}

func (b *Broker) ModelChat(ctx context.Context, uid int64, session, model string) error {
	if model == "" || !terminalproto.ValidModel(model) {
		return terminalproto.ErrInvalid
	}
	s, err := b.structuredSession(uid, session)
	if err != nil {
		return err
	}
	p, err := b.peer(uid, s.AgentID, true)
	if err != nil {
		return err
	}
	caps, err := b.st.RemoteCapabilitiesFor(uid, s.AgentID)
	if err != nil || caps.Generation != p.Generation {
		return ErrOffline
	}
	if chat, ok := caps.Capabilities.ChatAgent(s.Tool); !ok || !chat.Model {
		return ErrACPModelUnsupported
	}
	reply, err := p.callWithin(ctx, terminalproto.Message{RequestID: ID(), SessionID: session, Body: &terminalproto.ACPModel{Model: model}}, chatCallTimeout)
	result, ok := reply.Body.(*terminalproto.Result)
	if ok && err == nil {
		rejected := result.Code != terminalproto.OK && result.Code != terminalproto.Conflict &&
			result.Code != terminalproto.NotFound
		if rejected {
			// A sent switch may have applied without the adapter confirming it.
			_ = b.st.RecordTerminalModelFor(uid, session, "")
			return ErrACPModelRejected
		}
	}
	var lost errReplyLost
	if errors.As(err, &lost) {
		_ = b.st.RecordTerminalModelFor(uid, session, "")
	}
	if err := chatAck(reply, err); err != nil {
		return err
	}
	return b.st.RecordTerminalModelFor(uid, session, model)
}
