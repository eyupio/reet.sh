package terminalbroker

import (
	"fmt"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/store/storetest"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func batchedChatLog(t *testing.T) (*chatLog, *store.Store) {
	t.Helper()
	st, err := storetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	u, err := st.CreateUser("chat-batch@example.com", "chat-batch", "owner", "hash")
	if err != nil {
		t.Fatal(err)
	}
	l := newChatLog()
	l.st, l.uid, l.sessionID = st, u.ID, "chat-session-0001"
	return l, st
}

func waitForChatEvents(t *testing.T, st *store.Store, uid int64, session string, want int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		events, err := st.TerminalChatEventsFor(uid, session)
		if err != nil {
			t.Fatal(err)
		}
		if len(events) >= want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("stored %d events, want %d", len(events), want)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestChatLogFlushesQuietTailAfterDelay(t *testing.T) {
	l, st := batchedChatLog(t)
	l.publish(terminalproto.ACPEvent{Kind: "agent", MessageID: "msg", Text: "one"})
	waitForChatEvents(t, st, l.uid, l.sessionID, 1)
}

func TestChatLogFlushesBatchAtThreshold(t *testing.T) {
	l, st := batchedChatLog(t)
	for i := range chatWriteBatch {
		l.publish(terminalproto.ACPEvent{Kind: "agent", MessageID: fmt.Sprintf("msg %d", i), Text: "one"})
	}
	waitForChatEvents(t, st, l.uid, l.sessionID, chatWriteBatch)
}

func TestChatLogCloseFlushesPendingTail(t *testing.T) {
	l, st := batchedChatLog(t)
	l.publish(terminalproto.ACPEvent{Kind: "agent", MessageID: "msg", Text: "tail"})
	l.close()
	events, err := st.TerminalChatEventsFor(l.uid, l.sessionID)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 {
		t.Fatalf("close left %d events, want 1", len(events))
	}
}

func TestChatLogCloseWaitsForAnotherFlush(t *testing.T) {
	l, st := batchedChatLog(t)
	l.publish(terminalproto.ACPEvent{Kind: "agent", MessageID: "msg", Text: "tail"})

	// Another flush is committing: it holds writeMu until its rows are stored.
	l.writeMu.Lock()

	closed := make(chan struct{})
	go func() {
		l.close()
		close(closed)
	}()
	select {
	case <-closed:
		t.Fatal("close returned while another flush was still committing")
	case <-time.After(50 * time.Millisecond):
	}

	l.writeMu.Unlock()
	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("close did not return after the other flush")
	}
	events, err := st.TerminalChatEventsFor(l.uid, l.sessionID)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 {
		t.Fatalf("stored %d events, want 1", len(events))
	}
}
