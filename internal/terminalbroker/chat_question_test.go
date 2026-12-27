package terminalbroker

import (
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const brokerQuestionID = "question-0123456789abcdef"

func brokerQuestion() *terminalproto.ACPQuestion {
	return &terminalproto.ACPQuestion{Message: "Which option?", Fields: []terminalproto.ACPQuestionField{
		{Key: "question_0", Kind: "single", Required: true, Options: []terminalproto.ACPQuestionOption{{Value: "a", Label: "A"}, {Value: "b", Label: "B"}}},
	}}
}

// offerQuestions marks the machine and its opencode agent as question capable.
func offerQuestions(t *testing.T, b *Broker, p *Peer, uid int64, agent string) {
	t.Helper()
	record, err := b.st.RemoteCapabilitiesFor(uid, agent)
	if err != nil {
		t.Fatal(err)
	}
	caps := record.Capabilities
	caps.ACPQuestions = true
	entries := []terminalproto.ACPAgent{{Tool: "opencode", Adapter: "opencode", MinimumVersion: "1.19.5", State: "available",
		History: true, Model: true, Approval: true, Questions: true}}
	caps.ACPAgents = &entries
	if err := b.st.UpdateRemoteCapabilitiesFor(uid, agent, record.InstanceID, p.Generation, caps); err != nil {
		t.Fatal(err)
	}
}

func receive(t *testing.T, p *Peer, session string, event terminalproto.ACPEvent) {
	t.Helper()
	if err := p.Receive(terminalproto.Message{Version: 1, RequestID: ID(), SessionID: session, Generation: p.Generation, Body: &event}); err != nil {
		t.Fatal(err)
	}
}

func TestQuestionEventsMakeTheChatWaitAndClear(t *testing.T) {
	b, p, uid, agent := chatFixture(t)
	s := chatSession(t, b, uid, agent)
	snapshot, _, sub, cancel := b.SubscribeChat(uid, s.ID)
	defer cancel()
	if len(snapshot) != 0 {
		t.Fatalf("new chat has %d events", len(snapshot))
	}
	question := terminalproto.ACPEvent{Kind: "question", QuestionID: brokerQuestionID, Question: brokerQuestion()}
	receive(t, p, s.ID, question)
	receive(t, p, s.ID, question) // a replay must not duplicate the card
	if event := <-sub; event.Kind != "question" || event.QuestionID != brokerQuestionID || event.Question == nil {
		t.Fatalf("event %+v", event)
	}
	select {
	case event := <-sub:
		t.Fatalf("duplicate question event %+v", event)
	default:
	}
	record, err := b.st.TerminalSessionFor(uid, s.ID)
	if err != nil {
		t.Fatal(err)
	}
	b.ApplyChatAttention(uid, &record)
	if record.Attention != "waiting" {
		t.Fatalf("attention %q while a question waits", record.Attention)
	}
	receive(t, p, s.ID, terminalproto.ACPEvent{Kind: "question_resolved", QuestionID: brokerQuestionID, Reason: "accept"})
	record, _ = b.st.TerminalSessionFor(uid, s.ID)
	b.ApplyChatAttention(uid, &record)
	if record.Attention == "waiting" {
		t.Fatal("the chat kept waiting after the question was answered")
	}
}

func TestAnswerQuestionNeedsTheMachineAndAgentToOfferQuestions(t *testing.T) {
	b, _, uid, agent := chatFixture(t)
	s := chatSession(t, b, uid, agent)
	if err := b.AnswerQuestionChat(t.Context(), uid, s.ID, brokerQuestionID, "decline", nil); !errors.Is(err, ErrACPQuestionUnsupported) {
		t.Fatalf("got %v", err)
	}
}

func TestAnswerQuestionDeliversAndMapsTheMachinesReply(t *testing.T) {
	var mu sync.Mutex
	var seen []*terminalproto.ACPQuestionAnswer
	reply := terminalproto.Result{Code: terminalproto.OK}
	b, p, uid, agent := chatFixtureWith(t, func(a *terminalproto.ACPQuestionAnswer) terminalproto.Result {
		mu.Lock()
		defer mu.Unlock()
		seen = append(seen, a)
		return reply
	})
	s := chatSession(t, b, uid, agent)
	offerQuestions(t, b, p, uid, agent)
	answers := json.RawMessage(`{"question_0":"a"}`)

	if err := b.AnswerQuestionChat(t.Context(), uid, s.ID, brokerQuestionID, "accept", answers); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	if len(seen) != 1 || seen[0].QuestionID != brokerQuestionID || seen[0].Action != "accept" || string(seen[0].Answers) != `{"question_0":"a"}` {
		t.Fatalf("machine received %+v", seen)
	}
	mu.Unlock()
	events, err := b.st.ListEventsFor(uid, 100, "")
	if err != nil {
		t.Fatal(err)
	}
	audited := false
	for _, event := range events {
		if event.Action == "question-answer" {
			audited = true
			if raw, _ := json.Marshal(event); json.Valid(raw) && containsText(raw, "question_0") {
				t.Fatalf("the answer content was logged: %s", raw)
			}
		}
	}
	if !audited {
		t.Fatal("the answer was not audited")
	}

	mu.Lock()
	reply = terminalproto.Result{Code: terminalproto.QuestionInvalid, Detail: "answer rejected for question_0: that choice was not offered"}
	mu.Unlock()
	var invalid *QuestionInvalidError
	if err := b.AnswerQuestionChat(t.Context(), uid, s.ID, brokerQuestionID, "accept", answers); !errors.As(err, &invalid) || invalid.Detail == "" {
		t.Fatalf("got %v", err)
	}
	mu.Lock()
	reply = terminalproto.Result{Code: terminalproto.Conflict}
	mu.Unlock()
	if err := b.AnswerQuestionChat(t.Context(), uid, s.ID, brokerQuestionID, "decline", nil); !errors.Is(err, ErrQuestionGone) {
		t.Fatalf("got %v", err)
	}
	mu.Lock()
	reply = terminalproto.Result{Code: terminalproto.Failed}
	mu.Unlock()
	if err := b.AnswerQuestionChat(t.Context(), uid, s.ID, brokerQuestionID, "decline", nil); !errors.Is(err, ErrACPClosed) {
		t.Fatalf("got %v", err)
	}
}

func TestAnswerQuestionIsScopedAndShapeChecked(t *testing.T) {
	b, p, uid, agent := chatFixture(t)
	s := chatSession(t, b, uid, agent)
	offerQuestions(t, b, p, uid, agent)
	if err := b.AnswerQuestionChat(t.Context(), uid+1, s.ID, brokerQuestionID, "decline", nil); err == nil {
		t.Fatal("another account answered the question")
	}
	for name, call := range map[string]func() error{
		"bad id":         func() error { return b.AnswerQuestionChat(t.Context(), uid, s.ID, "x", "decline", nil) },
		"bad action":     func() error { return b.AnswerQuestionChat(t.Context(), uid, s.ID, brokerQuestionID, "allow", nil) },
		"accept no body": func() error { return b.AnswerQuestionChat(t.Context(), uid, s.ID, brokerQuestionID, "accept", nil) },
		"decline w/ body": func() error {
			return b.AnswerQuestionChat(t.Context(), uid, s.ID, brokerQuestionID, "decline", json.RawMessage(`{}`))
		},
	} {
		if err := call(); !errors.Is(err, terminalproto.ErrInvalid) {
			t.Fatalf("%s: got %v", name, err)
		}
	}
}

func containsText(raw []byte, text string) bool {
	return len(text) > 0 && string(raw) != "" && indexOf(string(raw), text) >= 0
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}

func attentionOf(t *testing.T, b *Broker, uid int64, id string) store.TerminalSession {
	t.Helper()
	record, err := b.st.TerminalSessionFor(uid, id)
	if err != nil {
		t.Fatal(err)
	}
	b.ApplyChatAttention(uid, &record)
	return record
}

func TestWaitingQuestionsAreSummarizedForNeedsYou(t *testing.T) {
	b, p, uid, agent := chatFixture(t)
	s := chatSession(t, b, uid, agent)
	if got := attentionOf(t, b, uid, s.ID); got.PendingQuestion != nil {
		t.Fatalf("a session with no question has a summary: %+v", got.PendingQuestion)
	}
	first := brokerQuestion()
	first.Message = "Which approach should I take for the failing build?"
	receive(t, p, s.ID, terminalproto.ACPEvent{Kind: "question", QuestionID: brokerQuestionID, Question: first})
	got := attentionOf(t, b, uid, s.ID)
	if got.Attention != "waiting" || got.PendingQuestion == nil || got.PendingQuestion.QuestionID != brokerQuestionID ||
		got.PendingQuestion.Message != first.Message || got.PendingQuestion.Queued != 0 || got.PendingQuestion.Truncated {
		t.Fatalf("summary: %+v attention %q", got.PendingQuestion, got.Attention)
	}
	if got.PendingPermission != nil {
		t.Fatalf("a question became an approval: %+v", got.PendingPermission)
	}

	// A second question queues behind the first; the earliest is the one shown.
	second := brokerQuestion()
	second.Message = "Second?"
	receive(t, p, s.ID, terminalproto.ACPEvent{Kind: "question", QuestionID: "question-second0123456789", Question: second})
	got = attentionOf(t, b, uid, s.ID)
	if got.PendingQuestion.QuestionID != brokerQuestionID || got.PendingQuestion.Queued != 1 {
		t.Fatalf("queue: %+v", got.PendingQuestion)
	}
	// Answering the first moves the summary to the second.
	receive(t, p, s.ID, terminalproto.ACPEvent{Kind: "question_resolved", QuestionID: brokerQuestionID, Reason: "accept"})
	got = attentionOf(t, b, uid, s.ID)
	if got.PendingQuestion == nil || got.PendingQuestion.QuestionID != "question-second0123456789" || got.PendingQuestion.Queued != 0 {
		t.Fatalf("after the first was answered: %+v", got.PendingQuestion)
	}
	// A turn that stops closes whatever is still waiting.
	receive(t, p, s.ID, terminalproto.ACPEvent{Kind: "status", State: "idle"})
	if got = attentionOf(t, b, uid, s.ID); got.PendingQuestion != nil || got.Attention == "waiting" {
		t.Fatalf("after the turn stopped: %+v attention %q", got.PendingQuestion, got.Attention)
	}
	// The closed question must not come back when the session next waits for something else.
	receive(t, p, s.ID, terminalproto.ACPEvent{Kind: "permission", PermissionID: "permission-0123456789", Title: "run tests", ToolKind: "execute", Command: "go test ./..."})
	got = attentionOf(t, b, uid, s.ID)
	if got.Attention != "waiting" || got.PendingPermission == nil || got.PendingQuestion != nil {
		t.Fatalf("a stale question resurfaced: question %+v permission %+v", got.PendingQuestion, got.PendingPermission)
	}
}

// The card says when a request closes: five minutes after it first came, whatever sends it again.
func TestAWaitingRequestSaysWhenItCloses(t *testing.T) {
	b, p, uid, agent := chatFixture(t)
	s := chatSession(t, b, uid, agent)
	limit := terminalproto.RequestAnswerLimit.Milliseconds()
	permission := terminalproto.ACPEvent{Kind: "permission", PermissionID: "permission-0123456789", Title: "run tests", ToolKind: "execute", Command: "go test ./..."}
	question := terminalproto.ACPEvent{Kind: "question", QuestionID: brokerQuestionID, Question: brokerQuestion()}
	before := time.Now().UnixMilli()
	receive(t, p, s.ID, permission)
	receive(t, p, s.ID, question)
	after := time.Now().UnixMilli()
	first := attentionOf(t, b, uid, s.ID)
	for name, at := range map[string]int64{"approval": first.PendingPermission.ClosesAt, "question": first.PendingQuestion.ClosesAt} {
		if at < before+limit || at > after+limit {
			t.Fatalf("the %s closes at %d, asked between %d and %d", name, at, before, after)
		}
	}

	same := func(when string) {
		t.Helper()
		time.Sleep(5 * time.Millisecond)
		receive(t, p, s.ID, permission)
		receive(t, p, s.ID, question)
		got := attentionOf(t, b, uid, s.ID)
		if got.PendingPermission == nil || got.PendingQuestion == nil {
			t.Fatalf("%s lost a request: %+v %+v, attention %q", when, got.PendingPermission, got.PendingQuestion, got.Attention)
		}
		if got.PendingPermission.ClosesAt != first.PendingPermission.ClosesAt || got.PendingQuestion.ClosesAt != first.PendingQuestion.ClosesAt {
			t.Fatalf("%s moved the closing time: approval %d to %d, question %d to %d", when, first.PendingPermission.ClosesAt, got.PendingPermission.ClosesAt, first.PendingQuestion.ClosesAt, got.PendingQuestion.ClosesAt)
		}
	}
	same("a machine that reconnected")
	// A controller that restarts knows only what is stored.
	b.chatLog(uid, s.ID).close()
	b.mu.Lock()
	delete(b.chats, chatKey{uid, s.ID})
	b.mu.Unlock()
	attentionOf(t, b, uid, s.ID)
	same("a restarted controller")

	// The same request answered and asked anew has its own five minutes.
	allow := true
	receive(t, p, s.ID, terminalproto.ACPEvent{Kind: "permission_resolved", PermissionID: permission.PermissionID, Allow: &allow})
	receive(t, p, s.ID, permission)
	if got := attentionOf(t, b, uid, s.ID); got.PendingPermission.ClosesAt <= first.PendingPermission.ClosesAt {
		t.Fatalf("a new request kept the old closing time %d", got.PendingPermission.ClosesAt)
	}
}

func TestLongQuestionPreviewIsBoundedAndMarked(t *testing.T) {
	b, p, uid, agent := chatFixture(t)
	s := chatSession(t, b, uid, agent)
	long := brokerQuestion()
	long.Message = strings.Repeat("é", 400) // multibyte, so the cut must land on a rune boundary
	receive(t, p, s.ID, terminalproto.ACPEvent{Kind: "question", QuestionID: brokerQuestionID, Question: long})
	got := attentionOf(t, b, uid, s.ID)
	if got.PendingQuestion == nil || !got.PendingQuestion.Truncated || len(got.PendingQuestion.Message) > 250 || !utf8.ValidString(got.PendingQuestion.Message) {
		t.Fatalf("preview: %+v", got.PendingQuestion)
	}
}

func TestQuestionSummaryIsNotShownToAnotherAccount(t *testing.T) {
	b, p, uid, agent := chatFixture(t)
	s := chatSession(t, b, uid, agent)
	receive(t, p, s.ID, terminalproto.ACPEvent{Kind: "question", QuestionID: brokerQuestionID, Question: brokerQuestion()})
	if _, err := b.st.TerminalSessionFor(uid+1, s.ID); err == nil {
		t.Fatal("another account can read the session record that carries the summary")
	}
}

// An older machine or connector offers only half of the contract. A machine
// without its agent flag is refused before anything is sent; the opposite
// combination is refused when the capabilities are stored. Either way an
// answer never reaches a peer that cannot parse it.
func TestAnswerQuestionIsRefusedWhenOnlyHalfIsOffered(t *testing.T) {
	for name, tc := range map[string]struct{ machine, agent bool }{
		"machine only": {true, false},
		"agent only":   {false, true},
	} {
		t.Run(name, func(t *testing.T) {
			sent := 0
			b, p, uid, agent := chatFixtureWith(t, func(*terminalproto.ACPQuestionAnswer) terminalproto.Result {
				sent++
				return terminalproto.Result{Code: terminalproto.OK}
			})
			s := chatSession(t, b, uid, agent)
			record, err := b.st.RemoteCapabilitiesFor(uid, agent)
			if err != nil {
				t.Fatal(err)
			}
			caps := record.Capabilities
			caps.ACPQuestions = tc.machine
			entries := []terminalproto.ACPAgent{{Tool: "opencode", Adapter: "opencode", MinimumVersion: "1.19.5", State: "available",
				History: true, Model: true, Approval: true, Questions: tc.agent}}
			caps.ACPAgents = &entries
			err = b.st.UpdateRemoteCapabilitiesFor(uid, agent, record.InstanceID, p.Generation, caps)
			if !tc.machine {
				// An agent claiming questions on a machine that offers none is not even stored.
				if err == nil {
					t.Fatal("an inconsistent capability set was stored")
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if err := b.AnswerQuestionChat(t.Context(), uid, s.ID, brokerQuestionID, "decline", nil); !errors.Is(err, ErrACPQuestionUnsupported) {
				t.Fatalf("got %v", err)
			}
			if sent != 0 {
				t.Fatalf("%d answers reached the machine", sent)
			}
		})
	}
}

// The controller can read the question a chat waits on, whole, and whether it
// is the only thing waiting: an approval or a second question beside it means
// it is not.
func TestThePendingQuestionIsReadWithWhetherItWaitsAlone(t *testing.T) {
	b, p, uid, agent := chatFixture(t)
	s := chatSession(t, b, uid, agent)
	if _, _, _, ok := b.PendingQuestionChat(uid, s.ID); ok {
		t.Fatal("a chat with no question has one")
	}
	first := brokerQuestion()
	receive(t, p, s.ID, terminalproto.ACPEvent{Kind: "question", QuestionID: brokerQuestionID, Question: first})
	id, question, alone, ok := b.PendingQuestionChat(uid, s.ID)
	if !ok || id != brokerQuestionID || question.Message != first.Message || len(question.Fields) != len(first.Fields) || !alone {
		t.Fatalf("one question: %q %+v alone=%v ok=%v", id, question, alone, ok)
	}
	receive(t, p, s.ID, terminalproto.ACPEvent{Kind: "permission", PermissionID: "permission-0123456789", Title: "run tests", ToolKind: "execute", Command: "go test ./..."})
	if _, _, alone, ok = b.PendingQuestionChat(uid, s.ID); !ok || alone {
		t.Fatalf("with an approval beside it: alone=%v ok=%v", alone, ok)
	}
	// Another account cannot read it.
	if _, _, _, ok = b.PendingQuestionChat(uid+1, s.ID); ok {
		t.Fatal("another account read the question")
	}
	receive(t, p, s.ID, terminalproto.ACPEvent{Kind: "question_resolved", QuestionID: brokerQuestionID, Reason: "accept"})
	if _, _, _, ok = b.PendingQuestionChat(uid, s.ID); ok {
		t.Fatal("an answered question is still pending")
	}
}
