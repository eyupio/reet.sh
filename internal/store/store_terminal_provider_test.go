package store

import (
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func TestRecordTerminalProviderIsKeptOnAChatRowOnly(t *testing.T) {
	st, uid, a, c := terminalFixture(t)
	chat, _, err := st.ReserveTerminalCreateFor(uid, a.ID, syncID(), c.Generation, terminalproto.Create{Title: "Chat", Cols: 80, Rows: 24, Tool: "cline", Structured: true, Dir: "/tmp", Provider: "anthropic"})
	if err != nil || chat.Provider != "anthropic" {
		t.Fatalf("create did not record the source: %+v %v", chat, err)
	}
	shell := createTerminal(t, st, uid, a, c)
	if err := st.RecordTerminalProviderFor(uid, chat.ID, "openrouter"); err != nil {
		t.Fatal(err)
	}
	_ = st.RecordTerminalProviderFor(uid, shell.ID, "openrouter")
	if s, _ := st.TerminalSessionFor(uid, chat.ID); s.Provider != "openrouter" {
		t.Fatalf("chat provider = %q", s.Provider)
	}
	if s, _ := st.TerminalSessionFor(uid, shell.ID); s.Provider != "" {
		t.Fatalf("terminal provider = %q, want none", s.Provider)
	}
	if err := st.RecordTerminalProviderFor(uid, chat.ID, "bad provider!"); err == nil {
		t.Fatal("an invalid provider was accepted")
	}
}
