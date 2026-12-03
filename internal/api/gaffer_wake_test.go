package api

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// The broker tells Gaffer about a chat through the server's own wiring (newServer). The pieces are tested where they
// are; this is the one test that fails if that wiring is removed. The end of a followed session's turn brings its
// goal's next look forward, and the start of a turn leaves an active goal alone.
func TestTheEndOfAFollowedSessionsTurnBringsItsGoalsLookForward(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	code, out, body := f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{
		"tool": "opencode", "structured": true, "trust": true, "dir": "/tmp",
	}))
	if code != http.StatusOK {
		t.Fatalf("create: %d %s", code, body)
	}
	session, _ := out["id"].(string)
	n := 0
	next := func() string { n++; return fmt.Sprintf("%032x", n) }
	provider, err := f.st.SaveGafferProviderFor(f.uid, store.GafferProvider{ID: next(), Name: "operator", Kind: "openai", BaseURL: "http://127.0.0.1:1/v1", Model: "fake", Enabled: true, AllowSessions: true, AllowCode: true})
	if err != nil {
		t.Fatal(err)
	}
	c, err := f.st.CreateGafferConversationFor(f.uid, store.GafferConversation{ID: next(), SessionID: session, ProviderID: provider.ID})
	if err != nil {
		t.Fatal(err)
	}
	worker, err := f.st.SetWorkerGrantFor(f.uid, "gaffer", c.ID, 0, store.WorkerGrant{SessionID: session, Enabled: true, ProviderID: provider.ID, ProviderRevision: provider.Revision, Model: provider.Model})
	if err != nil {
		t.Fatal(err)
	}
	grant, err := f.st.SetContextGrantFor(f.uid, "gaffer", c.ID, 0, store.ContextGrant{SessionID: session, ContextFlags: store.ContextFlags{History: true, Text: true}, ProviderID: provider.ID, ProviderRevision: provider.Revision, Model: provider.Model})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.st.SaveGafferGoal(f.uid, 0, store.GafferGoal{ID: next(), ConversationID: c.ID, Text: "Outcome: ship it", MaxReviews: 12, ExpiresAt: time.Now().Add(time.Hour).UnixMilli(), ProviderID: provider.ID, ProviderRevision: provider.Revision, Model: provider.Model, ContextRevision: grant.Revision, WorkerRevision: worker.Revision}); err != nil {
		t.Fatal(err)
	}
	g, err := f.st.GafferGoalFor(f.uid, c.ID)
	if err != nil {
		t.Fatal(err)
	}
	far := time.Now().Add(time.Hour).UnixMilli()
	if err = f.st.ObserveGafferGoal(g, "active", "Waiting for new worker progress.", far); err != nil {
		t.Fatal(err)
	}
	send := func(ev terminalproto.ACPEvent) {
		t.Helper()
		if err := f.peer.Receive(terminalproto.Message{Version: 1, RequestID: terminalbroker.ID(), SessionID: session, Generation: f.peer.Generation, Body: &ev}); err != nil {
			t.Fatal(err)
		}
	}
	look := func() int64 {
		t.Helper()
		g, err := f.st.GafferGoalFor(f.uid, c.ID)
		if err != nil {
			t.Fatal(err)
		}
		return g.NextAt
	}

	send(terminalproto.ACPEvent{Kind: "status", State: "working"})
	if look() != far {
		t.Fatal("a turn starting moved an active goal's look", look(), far)
	}
	send(terminalproto.ACPEvent{Kind: "status", State: "idle"})
	// Told as the event is stored; the goal supervisor's own review comes only after the settle.
	deadline := time.Now().Add(time.Second)
	for look() == far && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if got := look(); got > time.Now().Add(3*time.Second).UnixMilli() {
		t.Fatal("the end of the turn did not bring the goal's look forward", got, far)
	}
}
