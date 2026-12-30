//go:build linux || darwin

package acpagent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// nativeService answers for OpenCode's private service: /event runs stream once per
// connection (numbered from 1) and then holds it open; the rest come from the test.
type nativeService struct {
	status   atomic.Value // JSON of /session/status; empty refuses the read
	messages atomic.Value // JSON of the message list
	stream   func(connection int32, send func(kind string, properties any))
	streams  atomic.Int32
	fetched  atomic.Int32 // single messages read
	asked    func()       // runs before /session/status answers
}

func (n *nativeService) view(t *testing.T) (*nativeView, *Session) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/event":
			w.WriteHeader(http.StatusOK)
			w.(http.Flusher).Flush()
			if n.stream != nil {
				n.stream(n.streams.Add(1), func(kind string, properties any) {
					data, _ := json.Marshal(map[string]any{"type": kind, "properties": properties})
					_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
					w.(http.Flusher).Flush()
				})
			}
			<-r.Context().Done()
		case r.URL.Path == "/session/status":
			if n.asked != nil {
				n.asked()
			}
			status, _ := n.status.Load().(string)
			if status == "" {
				http.Error(w, "busy", http.StatusServiceUnavailable)
				return
			}
			_, _ = io.WriteString(w, status)
		case strings.HasSuffix(r.URL.Path, "/message"):
			messages, _ := n.messages.Load().(string)
			_, _ = io.WriteString(w, messages)
		default:
			n.fetched.Add(1)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	t.Cleanup(cancel) // Release the held streams before the server waits for them.
	old := nativeStatusPoll
	nativeStatusPoll = 20 * time.Millisecond
	v := &nativeView{address: server.URL, ctx: ctx, client: server.Client(), seen: map[string]bool{}, own: map[uint64]nativeOwnPrompt{}}
	v.ready.Store(true)
	s := &Session{acpID: "ses_native_test", native: v, done: make(chan struct{}), pending: map[string]*pendingPermission{},
		opts: Options{ForceStopGrace: 50 * time.Millisecond}}
	t.Cleanup(func() { nativeStatusPoll = old })
	return v, s
}

// run starts the observer and the status watcher and joins both before the poll interval is put back.
func (n *nativeService) run(t *testing.T, v *nativeView, s *Session) {
	t.Helper()
	done := make(chan struct{}, 2)
	ctx, cancel := context.WithCancel(v.ctx)
	v.ctx = ctx
	go func() { v.observe(s, nil); done <- struct{}{} }()
	go func() { v.watchStatus(s); done <- struct{}{} }()
	t.Cleanup(func() { cancel(); <-done; <-done })
}

const nativeIdle = `{}`
const nativeBusyNow = `{"ses_native_test":{"type":"busy"}}`

// A long chat with large edits: one event carries a whole file, and the recent
// messages come to several megabytes. The event must not end the stream.
func TestNativeLargeEventDoesNotEndTheStream(t *testing.T) {
	n := &nativeService{}
	n.status.Store(nativeBusyNow)
	n.messages.Store(`[]`)
	n.stream = func(connection int32, send func(string, any)) {
		if connection > 1 {
			return
		}
		send("session.status", map[string]any{"sessionID": "ses_native_test", "status": map[string]string{"type": "busy"}})
		send("session.diff", map[string]any{"sessionID": "ses_native_test", "diff": strings.Repeat("x", 600<<10)})
		n.status.Store(nativeIdle)
		send("session.status", map[string]any{"sessionID": "ses_native_test", "status": map[string]string{"type": "idle"}})
	}
	v, s := n.view(t)
	nativeStatusPoll = time.Hour // the stream alone has to say the turn ended
	n.run(t, v, s)
	waitUntil(t, func() bool { return n.streams.Load() == 1 && n.status.Load() == nativeIdle && !s.Working() })
	time.Sleep(20 * time.Millisecond)
	if n.streams.Load() != 1 || !v.ready.Load() {
		t.Fatalf("a large event ended the stream: %d connections, ready %v", n.streams.Load(), v.ready.Load())
	}
}

// The view reconnects in a chat whose recent messages come to several megabytes.
func TestNativeViewReconnectsInALongChat(t *testing.T) {
	n := &nativeService{}
	n.status.Store(nativeIdle)
	message := `{"info":{"id":"msg_%d","role":"assistant","sessionID":"ses_native_test"},"parts":[{"type":"tool","text":"` + strings.Repeat("x", 512<<10) + `"}]}`
	var list []string
	for i := range 8 {
		list = append(list, fmt.Sprintf(message, i))
	}
	n.messages.Store("[" + strings.Join(list, ",") + "]")
	v, s := n.view(t)
	if err := v.seed(s.SessionID()); err != nil {
		t.Fatalf("a reopened long chat got no view: %v", err)
	}
	if err := v.reconcile(s); err != nil {
		t.Fatalf("a long chat could not reconnect: %v", err)
	}
}

// While the stream is down its idle event cannot arrive. The status poll is the
// only thing left that can say the turn ended, so it must not wait for the stream.
func TestNativeStaleBusyIsReconciledWhileTheStreamIsDown(t *testing.T) {
	n := &nativeService{}
	n.status.Store(nativeIdle)
	v, s := n.view(t)
	v.ready.Store(false) // as the observer leaves it until it has reconnected
	s.nativeBusy = true
	done := make(chan struct{})
	ctx, cancel := context.WithCancel(v.ctx)
	v.ctx = ctx
	go func() { defer close(done); v.watchStatus(s) }()
	t.Cleanup(func() { cancel(); <-done })
	waitUntil(t, func() bool { return !s.Working() })
}

// A status that was read counts even when the messages could not be.
func TestNativeStatusAppliesWhenTheMessagesCannotBeRead(t *testing.T) {
	n := &nativeService{}
	n.status.Store(nativeIdle)
	n.messages.Store(`[`)
	v, s := n.view(t)
	s.nativeBusy = true
	if v.reconcile(s) == nil {
		t.Fatal("an unreadable message list counted as a sweep")
	}
	if s.Working() {
		t.Fatal("the idle that was read was thrown away with the messages")
	}
}

// The person's message sent while the view reconnects is found by its next
// sweep, and is not a message typed in the terminal.
func TestAMessageSentWhileTheViewReconnectsIsShownOnce(t *testing.T) {
	opts, _ := options(t, "basic", testVersion)
	n := &nativeService{}
	n.status.Store(nativeIdle)
	v, _ := n.view(t)
	v.ready.Store(false)
	s, err := Start(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.native = v
	if err := s.Prompt(t.Context(), "hello"); err != nil {
		t.Fatal(err)
	}
	if len(v.own) != 1 {
		t.Fatalf("%d messages expected back from the view, want the one sent", len(v.own))
	}
}

// Events are read behind the agent, so a busy one can be read after the turn it
// belongs to has been answered. The service's own status decides.
func TestNativeLateBusyEventDoesNotReviveAFinishedTurn(t *testing.T) {
	n := &nativeService{}
	n.status.Store(nativeIdle)
	n.messages.Store(`[]`)
	got := &events{wait: make(chan Event, 32)}
	sent := make(chan struct{})
	n.stream = func(_ int32, send func(string, any)) {
		send("session.status", map[string]any{"sessionID": "ses_native_test", "status": map[string]string{"type": "busy"}})
		send("server.heartbeat", map[string]any{})
		close(sent)
	}
	v, s := n.view(t)
	s.opts.OnEvent = got.add
	nativeStatusPoll = time.Hour
	n.run(t, v, s)
	<-sent
	time.Sleep(50 * time.Millisecond)
	if s.Working() || got.has("status") {
		t.Fatal("a late busy event made a finished chat look busy")
	}
}

// The answer to a status question can be older than the event that overtook it.
func TestNativeOldStatusAnswerChangesNothing(t *testing.T) {
	for _, answer := range []string{nativeBusyNow, nativeIdle} {
		n := &nativeService{}
		n.status.Store(answer)
		v, s := n.view(t)
		s.nativeStatus(true)
		n.asked = func() {
			s.nativeStatus(false) // the turn ends while the answer is on its way
			if answer == nativeIdle {
				s.nativeStatus(true) // and the next one starts
			}
		}
		if err := v.reconcileStatus(s); err != nil {
			t.Fatal(err)
		}
		if s.Working() != (answer == nativeIdle) {
			t.Fatalf("an old answer %s left working %v", answer, s.Working())
		}
	}
}

// Stop on a chat that only looked busy must not end it.
func TestNativeStopDoesNotEndAChatWhoseTurnIsOver(t *testing.T) {
	n := &nativeService{}
	n.status.Store(nativeIdle)
	_, s := n.view(t)
	s.nativeBusy, s.nativeCancelled, s.nativeEpoch = true, true, 1
	s.stdin = nopStdin{}
	got := &events{wait: make(chan Event, 32)}
	s.opts.OnEvent = got.add
	s.armNativeStop(1)
	waitUntil(t, func() bool { return !s.Working() })
	time.Sleep(20 * time.Millisecond)
	if got.has("notice") {
		t.Fatal("the chat was ended although the agent was idle")
	}
}

// Streamed output updates one part of an assistant message again and again.
// Only a person's message is wanted, so none of those reads the message back.
func TestNativeAssistantPartsAreNotReadBack(t *testing.T) {
	n := &nativeService{}
	n.status.Store(nativeIdle)
	n.messages.Store(`[]`)
	sent := make(chan struct{})
	n.stream = func(_ int32, send func(string, any)) {
		info := map[string]string{"id": "msg_1", "role": "assistant", "sessionID": "ses_native_test"}
		send("message.updated", map[string]any{"info": info})
		for range 50 {
			send("message.part.updated", map[string]any{"part": map[string]string{"messageID": "msg_1", "sessionID": "ses_native_test"}})
		}
		send("message.part.updated", map[string]any{"part": map[string]string{"messageID": "msg_2", "sessionID": "ses_native_test"}})
		close(sent)
	}
	v, s := n.view(t)
	n.run(t, v, s)
	<-sent
	waitUntil(t, func() bool { return n.fetched.Load() > 0 })
	if got := n.fetched.Load(); got != 1 {
		t.Fatalf("%d messages read back, want only the one whose author is not known", got)
	}
}

// The agent's answer to a prompt ends the turn, whatever the view last heard.
func TestAnAnsweredPromptEndsTheNativeTurn(t *testing.T) {
	opts, got := options(t, "basic", testVersion)
	var s *Session
	opts.OnEvent = func(e Event) {
		if e.Kind == "status" && e.State == "working" {
			s.nativeStatus(true) // this turn's busy event; its idle is never heard
		}
		got.add(e)
	}
	var err error
	s, err = Start(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Prompt(t.Context(), "hello"); err != nil {
		t.Fatal(err)
	}
	if s.Working() {
		t.Fatal("the chat still looks busy after the agent answered the prompt")
	}
}

// The answer can come well after the turn it ends. A turn typed in the terminal
// in between is still running, and a queued message must wait for it.
func TestALateAnswerDoesNotEndATerminalTurn(t *testing.T) {
	opts, _ := options(t, "basic", testVersion)
	var s *Session
	opts.OnEvent = func(e Event) {
		if e.Kind == "status" && e.State == "working" {
			s.nativeStatus(true)
			s.nativeStatus(false)
			s.nativeStatus(true)
		}
	}
	var err error
	s, err = Start(t.Context(), opts)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Prompt(t.Context(), "hello"); err != nil {
		t.Fatal(err)
	}
	if !s.Working() {
		t.Fatal("the answer to an earlier prompt ended the terminal's turn")
	}
}

// After an undo the last messages reach further back than the seed did.
func TestNativeSweepLeavesOldMessagesAlone(t *testing.T) {
	const old = `{"info":{"id":"msg_old","role":"user","sessionID":"ses_native_test","time":{"created":100}},"parts":[]}`
	const seeded = `{"info":{"id":"msg_seeded","role":"user","sessionID":"ses_native_test","time":{"created":200}},"parts":[]}`
	const fresh = `{"info":{"id":"msg_fresh","role":"user","sessionID":"ses_native_test","time":{"created":300}},"parts":[]}`
	n := &nativeService{}
	n.status.Store(nativeIdle)
	n.messages.Store("[" + seeded + "]")
	v, s := n.view(t)
	if err := v.seed(s.SessionID()); err != nil {
		t.Fatal(err)
	}
	n.messages.Store("[" + old + "," + seeded + "," + fresh + "]")
	if err := v.reconcile(s); err != nil {
		t.Fatal(err)
	}
	if got := n.fetched.Load(); got != 1 {
		t.Fatalf("%d messages read as new, want only the one written since", got)
	}
}

type nopStdin struct{ io.Writer }

func (nopStdin) Write(p []byte) (int, error) { return len(p), nil }
func (nopStdin) Close() error                { return nil }
