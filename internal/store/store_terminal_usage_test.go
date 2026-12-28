package store

import (
	"reflect"
	"strings"
	"testing"
)

func TestTerminalSessionUsageAddsTokensAndKeepsTheLastContextReport(t *testing.T) {
	st, err := openTemplateStore(t)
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
	st, err := openTemplateStore(t)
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

func recordUsage(t *testing.T, s *Store, uid int64, id string, r TerminalUsageReport) {
	t.Helper()
	if err := s.RecordTerminalSessionUsage(uid, id, r); err != nil {
		t.Fatalf("%+v: %v", r, err)
	}
}

// A cost is the agent's running total, so each report replaces the last; reasoning tokens are per turn, so they add.
func TestSessionCostReplacesAndReasoningTokensAdd(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	session := usageSession(t, s, uid, a, c, "claude", "made-up-small", "Cost")
	read := func() TerminalSessionUsage {
		u, err := s.TerminalSessionUsageFor(uid, session.ID)
		if err != nil {
			t.Fatal(err)
		}
		return u
	}

	// Tokens with no cost: reasoning is kept, and the session reads as having reported no cost.
	recordUsage(t, s, uid, session.ID, TerminalUsageReport{Input: 10, Output: 5, Thought: 2})
	if u := read(); u.ThoughtTokens != 2 || u.CostCurrency != "" || u.CostMicros != 0 {
		t.Fatalf("no cost reported: %+v", u)
	}
	recordUsage(t, s, uid, session.ID, TerminalUsageReport{CostMicros: 40_000, CostCurrency: "USD", ContextUsed: 100, ContextSize: 1000})
	recordUsage(t, s, uid, session.ID, TerminalUsageReport{Output: 3, Thought: 4})
	if u := read(); u.ThoughtTokens != 6 || u.CostMicros != 40_000 || u.CostCurrency != "USD" || u.OutputTokens != 8 {
		t.Fatalf("a report with no cost changed it, or reasoning did not add: %+v", u)
	}

	// The second figure is the new total, not an amount to add.
	recordUsage(t, s, uid, session.ID, TerminalUsageReport{CostMicros: 120_000, CostCurrency: "USD"})
	if u := read(); u.CostMicros != 120_000 || u.CostCurrency != "USD" {
		t.Fatalf("a second cost was added to the first: %+v", u)
	}
	// A total that falls (the agent started counting again) is the new figure too.
	recordUsage(t, s, uid, session.ID, TerminalUsageReport{CostMicros: 50_000, CostCurrency: "USD"})
	if u := read(); u.CostMicros != 50_000 {
		t.Fatalf("a lower total did not replace: %+v", u)
	}
	// Another currency replaces both; the two are never added.
	recordUsage(t, s, uid, session.ID, TerminalUsageReport{CostMicros: 3_000, CostCurrency: "GBP"})
	if u := read(); u.CostMicros != 3_000 || u.CostCurrency != "GBP" {
		t.Fatalf("a currency change did not replace both: %+v", u)
	}
	// Nothing else a report carries was disturbed.
	if u := read(); u.InputTokens != 10 || u.ThoughtTokens != 6 || u.ContextSize != 1000 {
		t.Fatalf("totals after the cost reports: %+v", u)
	}
}

// A cost of zero the agent reported is not the same as none reported.
func TestAReportedZeroCostIsNotNoCost(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	free := usageSession(t, s, uid, a, c, "opencode", "made-up-free", "Free")
	silent := usageSession(t, s, uid, a, c, "claude", "made-up-small", "Silent")
	recordUsage(t, s, uid, free.ID, TerminalUsageReport{Input: 5, CostCurrency: "USD"})
	recordUsage(t, s, uid, silent.ID, TerminalUsageReport{Input: 5})
	if u, _ := s.TerminalSessionUsageFor(uid, free.ID); u.CostCurrency != "USD" || u.CostMicros != 0 {
		t.Fatalf("a reported zero: %+v", u)
	}
	if u, _ := s.TerminalSessionUsageFor(uid, silent.ID); u.CostCurrency != "" || u.CostMicros != 0 {
		t.Fatalf("no cost reported: %+v", u)
	}
	// The same distinction reaches the dated totals: a currency with nothing in it, and no currency at all.
	from, to := now()-usageDay, now()+usageDay
	got, err := s.UsageFor(uid, from, to, 200)
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range got.Tools {
		switch tool.Tool {
		case "opencode":
			if len(tool.Costs) != 1 || tool.Costs[0] != (UsageCost{Currency: "USD"}) {
				t.Fatalf("the free agent's costs: %+v", tool.Costs)
			}
		case "claude":
			if tool.Costs != nil {
				t.Fatalf("the silent agent's costs: %+v", tool.Costs)
			}
		}
	}
}

func TestACostNeedsACurrencyAndNeverGoesNegative(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	session := usageSession(t, s, uid, a, c, "claude", "made-up-small", "Bad")
	for name, r := range map[string]TerminalUsageReport{
		"an amount with no currency": {Input: 1, CostMicros: 5},
		"a bad currency":             {Input: 1, CostMicros: 5, CostCurrency: "usd"},
		"a negative amount":          {Input: 1, CostMicros: -5, CostCurrency: "USD"},
		"negative reasoning":         {Input: 1, Thought: -1},
	} {
		if err := s.RecordTerminalSessionUsage(uid, session.ID, r); err == nil {
			t.Errorf("%s was kept", name)
		}
	}
	if u, _ := s.TerminalSessionUsageFor(uid, session.ID); u.Reported {
		t.Fatalf("a refused report left a row: %+v", u)
	}
}

// Usage kept before the cost and reasoning columns existed still reads: it has no reasoning tokens and no cost.
func TestUsageKeptBeforeCostAndReasoningStillReads(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	session := usageSession(t, s, uid, a, c, "claude", "made-up-small", "Old")
	recordUsage(t, s, uid, session.ID, TerminalUsageReport{Input: 100, Output: 20, Cached: 7})
	for _, table := range []string{"terminal_session_usage", "terminal_usage_events"} {
		for _, column := range []string{"thought_tokens", "cost_micros", "cost_currency"} {
			if _, err := s.db.Exec(`ALTER TABLE ` + table + ` DROP COLUMN ` + column); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := s.db.Exec(`ALTER TABLE terminal_session_usage DROP COLUMN cost_tool`); err != nil {
		t.Fatal(err)
	}
	if err := s.migrateTerminalUsage(); err != nil {
		t.Fatal(err)
	}
	if err := s.migrateUsageEvents(); err != nil {
		t.Fatal(err)
	}
	// Running it again changes nothing.
	if err := s.migrateTerminalUsage(); err != nil {
		t.Fatal(err)
	}
	if err := s.migrateUsageEvents(); err != nil {
		t.Fatal(err)
	}
	u, err := s.TerminalSessionUsageFor(uid, session.ID)
	if err != nil || u.InputTokens != 100 || u.OutputTokens != 20 || u.CachedTokens != 7 || u.ThoughtTokens != 0 || u.CostCurrency != "" || !u.Reported {
		t.Fatalf("an old session row: %+v %v", u, err)
	}
	got, err := s.UsageFor(uid, now()-usageDay, now()+usageDay, 200)
	if err != nil || len(got.Tools) != 1 || got.Tools[0].Input != 100 || got.Tools[0].Thought != 0 || got.Tools[0].Costs != nil {
		t.Fatalf("an old event: %+v %v", got.Tools, err)
	}
	// And a new report on top of the old row adds to it.
	recordUsage(t, s, uid, session.ID, TerminalUsageReport{Input: 1, Thought: 3, CostMicros: 9, CostCurrency: "USD"})
	if u, _ := s.TerminalSessionUsageFor(uid, session.ID); u.InputTokens != 101 || u.ThoughtTokens != 3 || u.CostMicros != 9 {
		t.Fatalf("after a new report: %+v", u)
	}
}

// A delivery's cost names what it leaves out, and a session removed from the history is still counted from its dated reports.
func TestSessionsUsageSaysHowManyReportedAndKeepsARemovedSession(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	paid := usageSession(t, s, uid, a, c, "claude", "made-up-small", "Paid")
	removed := usageSession(t, s, uid, a, c, "claude", "made-up-small", "Removed")
	unpriced := usageSession(t, s, uid, a, c, "codex", "made-up-small", "No cost")
	other := usageSession(t, s, uid, a, c, "opencode", "made-up-free", "Pounds, and free")
	silent := usageSession(t, s, uid, a, c, "claude", "made-up-small", "Silent")
	recordUsage(t, s, uid, paid.ID, TerminalUsageReport{Input: 10, Output: 1, Cached: 3, CostMicros: 40_000, CostCurrency: "USD"})
	recordUsage(t, s, uid, removed.ID, TerminalUsageReport{Input: 20, Output: 2, CostMicros: 100_000, CostCurrency: "USD"})
	recordUsage(t, s, uid, removed.ID, TerminalUsageReport{Input: 5, CostMicros: 160_000, CostCurrency: "USD"})
	recordUsage(t, s, uid, unpriced.ID, TerminalUsageReport{Input: 100, Output: 50, Thought: 400})
	recordUsage(t, s, uid, other.ID, TerminalUsageReport{Input: 1, CostCurrency: "GBP"})
	if _, err := s.db.Exec(`UPDATE terminal_sessions SET state='ended' WHERE id=?`, removed.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.ArchiveTerminalFor(uid, removed.ID); err != nil {
		t.Fatal(err)
	}
	if u, err := s.TerminalSessionUsageFor(uid, removed.ID); err != nil || u.Reported {
		t.Fatalf("the removed session keeps its total: %+v %v", u, err)
	}
	ids := []string{paid.ID, removed.ID, unpriced.ID, other.ID, silent.ID}
	got, err := s.SessionsUsageFor(uid, ids)
	want := SessionsUsage{Sessions: 5, TokensFrom: 4, InputTokens: 136, OutputTokens: 53, CachedTokens: 3, ThoughtTokens: 400, CostFrom: 3, Costs: []SessionCost{{"GBP", 0}, {"USD", 200_000}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v %v", got, want, err)
	}
	if other, err := s.SessionsUsageFor(uid+99, ids); err != nil || other.TokensFrom != 0 || other.CostFrom != 0 || len(other.Costs) != 0 {
		t.Fatalf("another account read them: %+v %v", other, err)
	}
}

// The log is read oldest first, for one account, and only the events asked for.
func TestActionEventsForReadsOnlyWhatItWasAskedFor(t *testing.T) {
	s, uid, _, _ := terminalFixture(t)
	for _, ev := range []struct {
		uid    int64
		action string
	}{{uid, "first"}, {uid, "other"}, {uid + 99, "first"}, {uid, "second"}} {
		if err := s.AddEventFor(ev.uid, "test", ev.action, "", map[string]any{}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.ActionEventsFor(uid, 0, []string{"second", "first"})
	if err != nil || len(got) != 2 || got[0].Action != "first" || got[1].Action != "second" {
		t.Fatalf("%+v %v", got, err)
	}
	if late, err := s.ActionEventsFor(uid, got[1].At+1, []string{"first", "second"}); err != nil || len(late) != 0 {
		t.Fatalf("before the time asked for: %+v %v", late, err)
	}
}

// The total holds only the agent's last count, so a count that began again is found in the dated reports.
func TestSessionsUsageCountsACostThatBeganAgain(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	one := usageSession(t, s, uid, a, c, "claude", "made-up-small", "Began again")
	costs := func() []SessionCost {
		t.Helper()
		u, err := s.SessionsUsageFor(uid, []string{one.ID})
		if err != nil || u.CostFrom > 1 {
			t.Fatalf("%+v %v", u, err)
		}
		return u.Costs
	}
	recordUsage(t, s, uid, one.ID, TerminalUsageReport{Input: 10, CostMicros: 5_000_000, CostCurrency: "USD"})
	recordUsage(t, s, uid, one.ID, TerminalUsageReport{Input: 10, CostMicros: 100_000, CostCurrency: "USD"})
	recordUsage(t, s, uid, one.ID, TerminalUsageReport{Input: 10, CostMicros: 30_000, CostCurrency: "GBP"})
	if got := costs(); !reflect.DeepEqual(got, []SessionCost{{"GBP", 30_000}, {"USD", 5_100_000}}) {
		t.Fatalf("%+v", got)
	}
	// Removed while its machine still had reports queued: they neither hide the earlier ones nor date a total twice.
	two := usageSession(t, s, uid, a, c, "claude", "made-up-small", "Late")
	recordUsage(t, s, uid, two.ID, TerminalUsageReport{Input: 100, CostMicros: 1_000_000, CostCurrency: "USD"})
	if _, err := s.db.Exec(`UPDATE terminal_sessions SET state='ended' WHERE id=?`, two.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.ArchiveTerminalFor(uid, two.ID); err != nil {
		t.Fatal(err)
	}
	recordUsage(t, s, uid, two.ID, TerminalUsageReport{Input: 7})
	recordUsage(t, s, uid, two.ID, TerminalUsageReport{CostMicros: 1_200_000, CostCurrency: "USD"})
	u, err := s.SessionsUsageFor(uid, []string{two.ID})
	if err != nil || u.InputTokens != 107 || !reflect.DeepEqual(u.Costs, []SessionCost{{"USD", 1_200_000}}) {
		t.Fatalf("late: %+v %v", u, err)
	}
	// The last count was in another currency, so the late one began again.
	four := usageSession(t, s, uid, a, c, "claude", "made-up-small", "Two currencies")
	recordUsage(t, s, uid, four.ID, TerminalUsageReport{CostMicros: 1_000_000, CostCurrency: "USD"})
	recordUsage(t, s, uid, four.ID, TerminalUsageReport{CostMicros: 2_000_000, CostCurrency: "GBP"})
	if _, err := s.db.Exec(`UPDATE terminal_sessions SET state='ended' WHERE id=?`, four.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.ArchiveTerminalFor(uid, four.ID); err != nil {
		t.Fatal(err)
	}
	recordUsage(t, s, uid, four.ID, TerminalUsageReport{CostMicros: 3_000_000, CostCurrency: "USD"})
	if u, err := s.SessionsUsageFor(uid, []string{four.ID}); err != nil || !reflect.DeepEqual(u.Costs, []SessionCost{{"GBP", 2_000_000}, {"USD", 4_000_000}}) {
		t.Fatalf("two currencies: %+v %v", u, err)
	}
	// Older than the dated reports are kept, and removed: what is left may be a part, so it is not given.
	three := usageSession(t, s, uid, a, c, "claude", "made-up-small", "Old")
	recordUsage(t, s, uid, three.ID, TerminalUsageReport{Input: 5, CostMicros: 9, CostCurrency: "USD"})
	if _, err := s.db.Exec(`UPDATE terminal_sessions SET state='ended',created_at=? WHERE id=?`, now()-usageEventsKeep.Milliseconds()-1, three.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.ArchiveTerminalFor(uid, three.ID); err != nil {
		t.Fatal(err)
	}
	if u, err := s.SessionsUsageFor(uid, []string{three.ID}); err != nil || u.Sessions != 1 || u.CostFrom != 0 || u.TokensFrom != 0 {
		t.Fatalf("old: %+v %v", u, err)
	}
}

func TestEventsSinceIsTheAccountsOwnOldest(t *testing.T) {
	s, uid, _, _ := terminalFixture(t)
	other, err := s.CreateUser("since-other@example.test", "Other", "admin", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if at, err := s.EventsSinceFor(other.ID); err != nil || at != 0 {
		t.Fatalf("no events: %d %v", at, err)
	}
	for _, at := range []int64{500, 900} {
		if err := s.AddEventFor(uid, "ui", "first", "", nil); err != nil {
			t.Fatal(err)
		}
		if _, err := s.db.Exec(`UPDATE events SET at=? WHERE id=(SELECT MAX(id) FROM events)`, at); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.AddEventFor(other.ID, "ui", "first", "", nil); err != nil {
		t.Fatal(err)
	}
	if at, err := s.EventsSinceFor(uid); err != nil || at != 500 {
		t.Fatalf("%d %v", at, err)
	}
	if at, err := s.EventsSinceFor(other.ID); err != nil || at <= 900 {
		t.Fatalf("another account: %d %v", at, err)
	}
}

// Every delivery of a period reads each of its sessions, so that read must not go through every report.
func TestASessionsDatedUsageIsFoundByItsIndex(t *testing.T) {
	s, uid, _, _ := terminalFixture(t)
	var plan string
	if err := s.db.QueryRow(`EXPLAIN QUERY PLAN SELECT SUM(input_tokens) FROM terminal_usage_events WHERE user_id=? AND session_id=?`, uid, "x").Scan(new(int), new(int), new(int), &plan); err != nil || !strings.Contains(plan, "terminal_usage_events_session") {
		t.Fatalf("%s %v", plan, err)
	}
}
