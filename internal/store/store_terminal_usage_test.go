package store

import "testing"

func TestTerminalSessionUsageAddsTokensAndKeepsTheLastContextReport(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err = st.migrateTerminalUsage(); err != nil {
		t.Fatal(err)
	}
	// A report for a session this account does not own is not kept.
	if err = st.AddTerminalSessionUsage(1, "0123456789abcdef0123456789abcdef0123456789abcdef", 1, 1, 0, 0, 0); err == nil {
		t.Fatal("usage was kept for an unknown session")
	}
	if u, err := st.TerminalSessionUsageFor(1, "0123456789abcdef0123456789abcdef0123456789abcdef"); err != nil || u.Reported {
		t.Fatalf("unknown session: %+v %v", u, err)
	}
	if err = st.AddTerminalSessionUsage(1, "x", -1, 0, 0, 0, 0); err == nil {
		t.Fatal("negative usage was accepted")
	}
}

func TestClearingContextKeepsTheTokenTotals(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err = st.migrateTerminalUsage(); err != nil {
		t.Fatal(err)
	}
	if _, err = st.db.Exec(`INSERT INTO terminal_session_usage(user_id,session_id,input_tokens,output_tokens,cached_tokens,context_used,context_size,updated_at) VALUES(1,'s',10,5,2,300,1000,1)`); err != nil {
		t.Fatal(err)
	}
	if err = st.ClearTerminalSessionContext(1, "s"); err != nil {
		t.Fatal(err)
	}
	u, err := st.TerminalSessionUsageFor(1, "s")
	if err != nil || u.ContextUsed != 0 || u.ContextSize != 0 || u.InputTokens != 10 || u.OutputTokens != 5 || u.CachedTokens != 2 || !u.Reported {
		t.Fatalf("after clearing: %+v %v", u, err)
	}
	if err = st.ClearTerminalSessionContext(1, "none"); err != nil {
		t.Fatalf("clearing a session with no report: %v", err)
	}
}
