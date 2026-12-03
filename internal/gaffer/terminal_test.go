package gaffer

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

type fakeTerminalAccess struct {
	mu       sync.Mutex
	commands []string
	history  []string
	views    []string
}

func (f *fakeTerminalAccess) RunTerminalCommand(_ context.Context, _ int64, sessionID, command string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.commands = append(f.commands, sessionID+" "+command)
	return nil
}
func (f *fakeTerminalAccess) TerminalHistory(_ context.Context, _ int64, _ string, _ int) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.history = append(f.history, "LIVE_TERMINAL_TEXT")
	return []byte("LIVE_TERMINAL_TEXT"), nil
}
func (f *fakeTerminalAccess) InspectTerminalSession(_ context.Context, _ int64, _, view, path string) (terminalproto.InspectResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.views = append(f.views, view+" "+path)
	return terminalproto.InspectResult{Text: "INSPECTED " + view}, nil
}

func rawTerminalFixture(t *testing.T, mode TerminalPermissionMode) (*Service, *store.Store, Principal, ConversationView, *fakeTerminalAccess, *toolProvider, store.TerminalSession) {
	t.Helper()
	s, st, p := settingsFixture(t)
	access := &fakeTerminalAccess{}
	s.SetTerminalAccess(access)
	s.SetToolHost(&fakeToolHost{tools: nil, fail: map[string]string{}})
	provider := &toolProvider{}
	fake := httptest.NewServer(http.HandlerFunc(provider.serve))
	t.Cleanup(fake.Close)
	row, err := s.Save(p, Input{Name: "Fake chat", Kind: "openai_compatible", BaseURL: fake.URL, LocalOnly: true, Enabled: true, Model: "fake-model", MakeDefault: true})
	if err != nil {
		t.Fatal(err)
	}
	agent, _, err := st.EnrollSyncAgent(p.UserID, "terminal-machine", "test")
	if err != nil {
		t.Fatal(err)
	}
	caps, err := st.BeginRemoteConnectionFor(p.UserID, agent.ID, strings.Repeat("1", 32), terminalproto.Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "test", TerminalEnabled: true, TerminalControl: true, Readiness: terminalproto.Ready})
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := st.ReserveTerminalCreateFor(p.UserID, agent.ID, strings.Repeat("2", 32), caps.Generation, terminalproto.Create{Title: "Raw shell", Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	if mode != TerminalRead {
		if _, err := s.SetTerminalPermission(p.UserID, session.ID, mode, 0); err != nil {
			t.Fatal(err)
		}
	}
	v, err := s.CreateConversation(p.UserID, ConversationInput{SessionID: session.ID, ProviderID: row.ID})
	if err != nil {
		t.Fatal(err)
	}
	return s, st, p, v, access, provider, session
}

func TestTerminalPermissionDefaultsReadAndRevisionGuardsChanges(t *testing.T) {
	s, _, p, _, _, _, session := rawTerminalFixture(t, TerminalRead)
	got, err := s.TerminalPermissionFor(p.UserID, session.ID)
	if err != nil || got.Mode != TerminalRead || got.Revision != 0 || got.UpdatedAt != 0 || got.SessionID != session.ID {
		t.Fatalf("default: %+v %v", got, err)
	}
	next, err := s.SetTerminalPermission(p.UserID, session.ID, TerminalPropose, 0)
	if err != nil || next.Mode != TerminalPropose || next.Revision != 1 || next.UpdatedAt == 0 {
		t.Fatalf("propose: %+v %v", next, err)
	}
	if _, err := s.SetTerminalPermission(p.UserID, session.ID, TerminalUpdate, 0); !errors.Is(err, ErrTerminalPermissionChanged) {
		t.Fatalf("stale revision: %v", err)
	}
	same, err := s.SetTerminalPermission(p.UserID, session.ID, TerminalPropose, 1)
	if err != nil || same.Revision != 1 {
		t.Fatalf("same mode changed revision: %+v %v", same, err)
	}
	// A fresh service has no grant: controller memory only, failing closed.
	reopened := New(s.store, s.sealer)
	defer reopened.Close()
	gone, err := reopened.TerminalPermissionFor(p.UserID, session.ID)
	if err != nil || gone.Mode != TerminalRead || gone.Revision != 0 {
		t.Fatalf("restart did not revoke: %+v %v", gone, err)
	}
}

func TestTerminalPermissionNeedsAnOwnedUnarchivedRawSession(t *testing.T) {
	s, st, p, _, _, _, session := rawTerminalFixture(t, TerminalRead)
	other, err := st.CreateUser("other-terminal@example.test", "Other", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.TerminalPermissionFor(other.ID, session.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("another account read the grant: %v", err)
	}
	if _, err := s.TerminalPermissionFor(p.UserID, "not-an-id"); err == nil {
		t.Fatal("invalid id accepted")
	}
	structured := contextSessionFixture(t, st, p)
	if _, err := s.TerminalPermissionFor(p.UserID, structured.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("structured session had a terminal grant: %v", err)
	}
}

func TestReadModeDeniesCommandsWithoutAConfirmationCard(t *testing.T) {
	s, _, p, v, access, provider, _ := rawTerminalFixture(t, TerminalRead)
	provider.script = []string{`reet_terminal_run {"command":"rm -rf /tmp/x"}`, "I could not run it."}
	turn := ask(t, s, p, v, "a", "Delete that folder.")
	if turn.State != "completed" || len(turn.Tools) != 1 || turn.Tools[0].State != "denied" || turn.Tools[0].Code != "permission_read" {
		t.Fatalf("turn: %+v", turn)
	}
	access.mu.Lock()
	defer access.mu.Unlock()
	if len(access.commands) != 0 {
		t.Fatalf("read mode ran: %v", access.commands)
	}
}

func TestACommandWithAControlCharacterIsNeverRun(t *testing.T) {
	s, _, p, v, access, provider, _ := rawTerminalFixture(t, TerminalUpdate)
	provider.script = []string{`reet_terminal_run {"command":"echo ok\rgit push --force"}`, "I could not run it."}
	turn := ask(t, s, p, v, "a", "Run it.")
	if !strings.Contains(turn.Error, "no control characters") {
		t.Fatalf("turn: %+v", turn)
	}
	access.mu.Lock()
	defer access.mu.Unlock()
	if len(access.commands) != 0 {
		t.Fatalf("a command with a carriage return ran: %q", access.commands)
	}
}

func TestProposeModeWaitsAndApprovalRunsOnceWithForSession(t *testing.T) {
	s, _, p, v, access, provider, session := rawTerminalFixture(t, TerminalPropose)
	script := []string{`reet_terminal_run {"command":"printf 'hello'"}`, "Asked.", `reet_terminal_run {"command":"true"}`, "Asked again.", `reet_terminal_run {"command":"false"}`, "Asked third."}
	provider.script = script
	c, err := s.store.GafferConversationFor(p.UserID, v.Conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	turn := ask(t, s, p, v, "a", "Say hello.")
	if turn.State != "completed" || len(turn.Tools) != 1 || turn.Tools[0].State != "pending" || turn.Tools[0].TerminalAction == nil {
		t.Fatalf("pending: %+v", turn)
	}
	if turn.Tools[0].TerminalAction.Command != "printf 'hello'" || turn.Tools[0].GrantRevision != 1 {
		t.Fatalf("saved action: %+v", turn.Tools[0])
	}
	access.mu.Lock()
	if len(access.commands) != 0 {
		t.Fatal("a pending command ran")
	}
	access.mu.Unlock()
	if _, err = s.AnswerTool(context.Background(), p.UserID, c.ID, turn.ID, turn.Tools[0].ID, true, false); err != nil {
		t.Fatal(err)
	}
	access.mu.Lock()
	if len(access.commands) != 1 || access.commands[0] != session.ID+" printf 'hello'" {
		t.Fatalf("commands: %v", access.commands)
	}
	access.mu.Unlock()
	if _, err = s.AnswerTool(context.Background(), p.UserID, c.ID, turn.ID, turn.Tools[0].ID, true, false); err == nil {
		t.Fatal("a second approval ran it again")
	}
	// Two more requests wait under the same propose grant.
	second := ask(t, s, p, v, "b", "Again.")
	third := ask(t, s, p, v, "c", "Again again.")
	// Approving for the session raises propose to update.
	if _, err = s.AnswerTool(context.Background(), p.UserID, c.ID, second.ID, second.Tools[0].ID, true, true); err != nil {
		t.Fatal(err)
	}
	perm, err := s.TerminalPermissionFor(p.UserID, session.ID)
	if err != nil || perm.Mode != TerminalUpdate || perm.Revision != 2 {
		t.Fatalf("for-session grant: %+v %v", perm, err)
	}
	// The older pending approval made under revision 1 is now stale.
	if _, err = s.AnswerTool(context.Background(), p.UserID, c.ID, third.ID, third.Tools[0].ID, true, false); !errors.Is(err, ErrTerminalPermissionChanged) {
		t.Fatalf("stale pending approval: %v", err)
	}
}

func TestUpdateModeRunsCommandsAndAChangedGrantInvalidatesAPendingOne(t *testing.T) {
	s, _, p, v, access, provider, session := rawTerminalFixture(t, TerminalUpdate)
	c, err := s.store.GafferConversationFor(p.UserID, v.Conversation.ID)
	if err != nil {
		t.Fatal(err)
	}
	provider.script = []string{`reet_terminal_run {"command":"pwd"}`, "Ran."}
	turn := ask(t, s, p, v, "a", "Where are we?")
	if turn.State != "completed" || len(turn.Tools) != 1 || turn.Tools[0].State != "ran" {
		t.Fatalf("update turn: %+v", turn)
	}
	access.mu.Lock()
	if len(access.commands) != 1 || access.commands[0] != session.ID+" pwd" {
		t.Fatalf("commands: %v", access.commands)
	}
	access.mu.Unlock()

	// A grant change after a pending request makes its approval stale.
	if _, err = s.SetTerminalPermission(p.UserID, session.ID, TerminalPropose, 1); err != nil {
		t.Fatal(err)
	}
	provider.script = []string{`reet_terminal_run {"command":"true"}`, "Asked."}
	second := ask(t, s, p, v, "b", "One more?")
	if len(second.Tools) != 1 || second.Tools[0].State != "pending" || second.Tools[0].GrantRevision != 2 {
		t.Fatalf("pending: %+v", second.Tools)
	}
	if _, err = s.SetTerminalPermission(p.UserID, session.ID, TerminalRead, 2); err != nil {
		t.Fatal(err)
	}
	if _, err = s.AnswerTool(context.Background(), p.UserID, c.ID, second.ID, second.Tools[0].ID, true, false); !errors.Is(err, ErrTerminalPermissionChanged) {
		t.Fatalf("changed grant approved: %v", err)
	}
	if c.ID == "" {
		t.Fatal(c.ID)
	}
}

func TestForSessionApprovalThatLosesTheClaimDoesNotWidenTheGrant(t *testing.T) {
	s, _, p, v, _, provider, session := rawTerminalFixture(t, TerminalPropose)
	provider.script = []string{`reet_terminal_run {"command":"true"}`, "Asked."}
	turn := ask(t, s, p, v, "a", "Run true.")
	pending := turn.Tools[0]
	// Another request claims the call after this approval read it as pending.
	if err := s.store.ResolveGafferTurnToolFor(p.UserID, v.Conversation.ID, turn.ID, pending.ID, "pending", "declined", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.answerTerminalTool(context.Background(), p.UserID, v.Conversation.ID, turn.ID, pending.ID, pending, turn, true); !errors.Is(err, ErrToolClosed) {
		t.Fatalf("stale approval: %v", err)
	}
	perm, err := s.TerminalPermissionFor(p.UserID, session.ID)
	if err != nil || perm.Mode != TerminalPropose || perm.Revision != 1 {
		t.Fatalf("grant widened by a rejected approval: %+v %v", perm, err)
	}
}

func TestTerminalReadsReturnLiveTextButKeepNoRawResult(t *testing.T) {
	s, _, p, v, access, provider, _ := rawTerminalFixture(t, TerminalRead)
	provider.script = []string{`reet_terminal_output {"lines":20}`, `reet_terminal_inspect {"view":"files"}`, "Listed."}
	turn := ask(t, s, p, v, "a", "What is on screen and in the folder?")
	if turn.State != "completed" || len(turn.Tools) != 2 || turn.Tools[0].State != "ran" || turn.Tools[1].State != "ran" {
		t.Fatalf("turn: %+v", turn)
	}
	if strings.Contains(turn.Tools[0].Result, "LIVE_TERMINAL_TEXT") || !strings.Contains(turn.Tools[0].Result, "not kept") {
		t.Fatalf("raw output was retained: %q", turn.Tools[0].Result)
	}
	provider.mu.Lock()
	bodies := strings.Join(provider.bodies, " ")
	provider.mu.Unlock()
	if !strings.Contains(bodies, "LIVE_TERMINAL_TEXT") {
		t.Fatal("the model did not receive the live output")
	}
	access.mu.Lock()
	defer access.mu.Unlock()
	if len(access.history) != 1 || len(access.views) != 1 {
		t.Fatalf("reads: %v %v", access.history, access.views)
	}
}

func TestForSessionIsRejectedForANonTerminalTool(t *testing.T) {
	asking := writeTool
	asking.Mode = "ask"
	s, _, p, v, host, _, _ := hostFixture(t, []HostTool{asking}, `reet_stop_outcome {"outcome_id":"abc"}`, "Asked.")
	turn := ask(t, s, p, v, "a", "Stop abc.")
	if _, err := s.AnswerTool(context.Background(), p.UserID, v.Conversation.ID, turn.ID, turn.Tools[0].ID, true, true); err == nil {
		t.Fatal("forSession was accepted for a non-terminal tool")
	}
	if got := host.made(); len(got) != 0 {
		t.Fatalf("a non-terminal tool ran: %v", got)
	}
	if kept, _ := s.store.GafferTurnFor(p.UserID, v.Conversation.ID, turn.ID); kept.Tools[0].State != "pending" {
		t.Fatalf("refusal changed the request: %+v", kept.Tools)
	}
}
