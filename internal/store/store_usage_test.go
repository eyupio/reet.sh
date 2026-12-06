package store

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const usageDay = int64(24 * 60 * 60 * 1000)

// usageSession is a structured chat of the given agent on the fixture's machine.
func usageSession(t *testing.T, s *Store, uid int64, a SyncAgent, c RemoteAgentCapabilities, tool, model, title string) TerminalSession {
	t.Helper()
	session := createTerminal(t, s, uid, a, c)
	if _, err := s.db.Exec(`UPDATE terminal_sessions SET tool=?,model=?,title=?,structured=1 WHERE id=?`, tool, model, title, session.ID); err != nil {
		t.Fatal(err)
	}
	session.Tool, session.Model, session.Title, session.Structured = tool, model, title, true
	return session
}

func usageEventCount(t *testing.T, s *Store, uid int64) int {
	t.Helper()
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM terminal_usage_events WHERE user_id=?`, uid).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestUsageDaysUseTheShortUKDayAndKeepZeroReportDays(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	session := usageSession(t, s, uid, a, c, "opencode", "example-model", "Daily report")
	zone, err := time.LoadLocation("Europe/London")
	if err != nil {
		t.Fatal(err)
	}
	from := time.Date(2026, 3, 28, 0, 0, 0, 0, zone)
	shortDay := from.AddDate(0, 0, 1)
	to := shortDay.AddDate(0, 0, 1)
	for _, at := range []time.Time{shortDay, to.Add(-time.Millisecond), to} {
		if err := s.addTerminalSessionUsageAt(uid, session.ID, 3, 2, 0, 0, 0, at.UnixMilli()); err != nil {
			t.Fatal(err)
		}
	}
	days, err := s.UsageDays(uid, from.UnixMilli(), to.UnixMilli(), zone)
	want := UsageDay{Date: "2026-03-29", Input: 6, Output: 4, Reports: 2}
	if err != nil || len(days) != 2 || days[0] != (UsageDay{Date: "2026-03-28"}) || days[1] != want {
		t.Fatalf("daily usage: %+v, %v", days, err)
	}
}

func TestUsageEventsAreDatedAndOutliveTheSessionAndItsMachine(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	session := usageSession(t, s, uid, a, c, "opencode", "made-up-large", "Fix the login")

	// A report with no tokens (a context report alone) is not an event.
	if err := s.AddTerminalSessionUsage(uid, session.ID, 0, 0, 0, 100, 1000); err != nil {
		t.Fatal(err)
	}
	if n := usageEventCount(t, s, uid); n != 0 {
		t.Fatalf("a report without tokens was dated: %d events", n)
	}
	if err := s.AddTerminalSessionUsage(uid, session.ID, 10, 5, 2, 0, 0); err != nil {
		t.Fatal(err)
	}
	// The latest title is the one kept.
	if err := s.RenameTerminalFor(uid, session.ID, "Fix the sign-in"); err != nil {
		t.Fatal(err)
	}
	if err := s.AddTerminalSessionUsage(uid, session.ID, 1, 1, 0, 200, 1000); err != nil {
		t.Fatal(err)
	}
	if n := usageEventCount(t, s, uid); n != 2 {
		t.Fatalf("events %d, want 2", n)
	}
	from, to := now()-usageDay, now()+usageDay
	got, err := s.UsageFor(uid, from, to, 200)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Tools) != 1 || got.Tools[0].Tool != "opencode" || got.Tools[0].Input != 11 || got.Tools[0].Output != 6 || got.Tools[0].Cached != 2 || got.Tools[0].Sessions != 1 {
		t.Fatalf("tools: %+v", got.Tools)
	}
	if len(got.Sessions) != 1 {
		t.Fatalf("sessions: %+v", got.Sessions)
	}
	row := got.Sessions[0]
	if row.ID != session.ID || row.Title != "Fix the sign-in" || row.Tool != "opencode" || row.Model != "made-up-large" || row.AgentID != a.ID || row.Host != "laptop" || !row.Structured || row.Archived || row.Input != 11 || row.ContextUsed != 200 || row.ContextSize != 1000 {
		t.Fatalf("session row: %+v", row)
	}
	if got.Since == 0 || got.Since > now() {
		t.Fatalf("since: %d", got.Since)
	}

	// Archiving drops the session's running totals but not its dated events.
	if err := s.ObserveTerminalStateFor(uid, a.ID, session.ID, c.Generation, terminalproto.Running, nil); err != nil {
		t.Fatal(err)
	}
	zero := 0
	if err := s.ObserveTerminalStateFor(uid, a.ID, session.ID, c.Generation, terminalproto.Exited, &zero); err != nil {
		t.Fatal(err)
	}
	if err := s.ArchiveTerminalFor(uid, session.ID); err != nil {
		t.Fatal(err)
	}
	got, err = s.UsageFor(uid, from, to, 200)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Sessions) != 1 || !got.Sessions[0].Archived || got.Sessions[0].Title != "Fix the sign-in" || got.Sessions[0].Input != 11 || got.Tools[0].Input != 11 {
		t.Fatalf("after archive: %+v %+v", got.Tools, got.Sessions)
	}

	// Revoking the machine deletes its sessions; the events keep the agent, title and machine name.
	if _, err := s.db.Exec(`DELETE FROM sync_agents WHERE id=?`, a.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.TerminalSessionFor(uid, session.ID); err == nil {
		t.Fatal("the session outlived its machine; the test does not prove anything")
	}
	got, err = s.UsageFor(uid, from, to, 200)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Sessions) != 1 || got.Sessions[0].Tool != "opencode" || got.Sessions[0].Title != "Fix the sign-in" || got.Sessions[0].Host != "laptop" || !got.Sessions[0].Archived || got.Tools[0].Tool != "opencode" || got.Tools[0].Input != 11 {
		t.Fatalf("after the machine went: %+v %+v", got.Tools, got.Sessions)
	}
}

func TestUsageRangesAreHalfOpenAndOldEventsArePruned(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	session := usageSession(t, s, uid, a, c, "claude", "made-up-small", "Tidy")
	base := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC).UnixMilli()
	for i, at := range []int64{base - 1, base, base + 1000, base + usageDay} {
		if err := s.addTerminalSessionUsageAt(uid, session.ID, int64(i+1), 0, 0, 0, 0, at); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.UsageFor(uid, base, base+usageDay, 200)
	if err != nil {
		t.Fatal(err)
	}
	// base and base+1000 are in [base, base+day); base-1 and base+day are not.
	if len(got.Tools) != 1 || got.Tools[0].Input != 2+3 || got.Tools[0].FirstAt != base {
		t.Fatalf("half-open range: %+v", got.Tools)
	}
	if got.Since != base-1 {
		t.Fatalf("since %d, want %d", got.Since, base-1)
	}
	// A write 91 days on prunes what is older than 90 days.
	later := base + 91*usageDay + 1
	if err := s.addTerminalSessionUsageAt(uid, session.ID, 7, 0, 0, 0, 0, later); err != nil {
		t.Fatal(err)
	}
	if n := usageEventCount(t, s, uid); n != 1 {
		t.Fatalf("events after prune %d, want 1", n)
	}
	var titles int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM terminal_usage_sessions WHERE user_id=?`, uid).Scan(&titles); err != nil || titles != 1 {
		t.Fatalf("kept titles %d %v", titles, err)
	}
}

func TestUsageAggregatesPerAgentAndSessionWithGafferAndFactory(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	first := usageSession(t, s, uid, a, c, "claude", "made-up-small", "First")
	second := usageSession(t, s, uid, a, c, "claude", "made-up-large", "Second")
	third := usageSession(t, s, uid, a, c, "codex", "made-up-medium", "Third")
	base := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC).UnixMilli()
	for _, e := range []struct {
		id         string
		in, out, c int64
		at         int64
	}{{first.ID, 100, 10, 50, base + 1}, {second.ID, 200, 20, 0, base + 3}, {first.ID, 1, 1, 1, base + 2}, {third.ID, 7, 3, 0, base + 4}} {
		if err := s.addTerminalSessionUsageAt(uid, e.id, e.in, e.out, e.c, 0, 0, e.at); err != nil {
			t.Fatal(err)
		}
	}
	// The second session is a Factory stage's: an outcome keeps its session id.
	data := `{"id":"o1","state":"done","sessions":[{"key":"k","title":"T","prompt":"p","requestId":"r","state":"done","updatedAt":1,"stage":0,"stages":[{"kind":"build","state":"done","requestId":"r1","sessionId":"` + second.ID + `"}]}]}`
	if _, err := s.db.Exec(`INSERT INTO gaffer_outcomes(id,user_id,created_at,data) VALUES('o1',?,?,?)`, uid, base, data); err != nil {
		t.Fatal(err)
	}
	// Gaffer's own replies: two in range, one outside, one with no usage reported.
	if _, err := s.db.Exec(`INSERT INTO gaffer_conversations(id,user_id,session_id,provider_id,model,created_at,updated_at) VALUES('c1',?,'','p1','made-up-chat',?,?)`, uid, base, base); err != nil {
		t.Fatal(err)
	}
	for i, turn := range []struct {
		at       int64
		reported int
	}{{base + 5, 1}, {base + 6, 1}, {base - 5, 1}, {base + 7, 0}} {
		if _, err := s.db.Exec(`INSERT INTO gaffer_turns(conversation_id,id,request_revision,prompt,state,provider_id,provider_name,model,input_tokens,output_tokens,usage_reported,started_at,updated_at,finished_at) VALUES('c1',?,1,'q','done','p1','Made-up provider','made-up-chat',?,?,?,?,?,?)`,
			string(rune('a'+i)), 30, 4, turn.reported, turn.at, turn.at, turn.at); err != nil {
			t.Fatal(err)
		}
	}

	got, err := s.UsageFor(uid, base, base+usageDay, 200)
	if err != nil {
		t.Fatal(err)
	}
	tools := map[string]UsageToolTotal{}
	for _, tool := range got.Tools {
		tools[tool.Tool] = tool
	}
	if cl := tools["claude"]; cl.Input != 301 || cl.Output != 31 || cl.Cached != 51 || cl.Sessions != 2 || cl.FactoryStages != 1 || cl.FirstAt != base+1 {
		t.Fatalf("claude: %+v", cl)
	}
	if cx := tools["codex"]; cx.Input != 7 || cx.Sessions != 1 || cx.FactoryStages != 0 {
		t.Fatalf("codex: %+v", cx)
	}
	if len(got.Sessions) != 3 || got.Sessions[0].ID != third.ID || got.Sessions[1].ID != second.ID || got.Sessions[2].ID != first.ID {
		t.Fatalf("session order: %+v", got.Sessions)
	}
	if !got.Sessions[1].Factory || got.Sessions[0].Factory || got.Sessions[2].Input != 101 || got.Sessions[2].LastAt != base+2 {
		t.Fatalf("session rows: %+v", got.Sessions)
	}
	if got.More {
		t.Fatal("more with every session listed")
	}
	if len(got.Gaffer) != 1 || got.Gaffer[0].Provider != "Made-up provider" || got.Gaffer[0].Model != "made-up-chat" || got.Gaffer[0].Input != 60 || got.Gaffer[0].Output != 8 || got.Gaffer[0].Replies != 2 {
		t.Fatalf("gaffer: %+v", got.Gaffer)
	}

	// The list is bounded and says so.
	got, err = s.UsageFor(uid, base, base+usageDay, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Sessions) != 2 || !got.More || got.Sessions[0].ID != third.ID {
		t.Fatalf("bounded: %d more=%v", len(got.Sessions), got.More)
	}

	// Another account sees none of it, and a deleted account's events go with it.
	other, err := s.CreateUser("usage-other@example.test", "Other", "admin", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.UsageFor(other.ID, base, base+usageDay, 200); err != nil || len(got.Tools) != 0 || len(got.Sessions) != 0 || len(got.Gaffer) != 0 || got.Since != 0 {
		t.Fatalf("another account: %+v %v", got, err)
	}
	oa, oc := terminalAgent(t, s, other.ID, "desktop")
	theirs := usageSession(t, s, other.ID, oa, oc, "cline", "made-up-tiny", "Theirs")
	if err := s.AddTerminalSessionUsage(other.ID, theirs.ID, 3, 3, 0, 0, 0); err != nil {
		t.Fatal(err)
	}
	if usageEventCount(t, s, other.ID) != 1 {
		t.Fatal("the other account's report was not dated")
	}
	if err := s.DeleteUser(other.ID); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := s.db.QueryRow(`SELECT (SELECT COUNT(*) FROM terminal_usage_events WHERE user_id=?)+(SELECT COUNT(*) FROM terminal_usage_sessions WHERE user_id=?)`, other.ID, other.ID).Scan(&left); err != nil || left != 0 {
		t.Fatalf("a deleted account's usage stayed: %d %v", left, err)
	}
}

// A session whose agent changed reports under each agent it ran, but is one
// session in the period's own count.
func TestUsageCountsASessionOnceThoughItsAgentChanged(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	moved := usageSession(t, s, uid, a, c, "claude", "made-up-small", "Moved")
	other := usageSession(t, s, uid, a, c, "codex", "made-up-medium", "Other")
	base := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC).UnixMilli()
	if err := s.addTerminalSessionUsageAt(uid, moved.ID, 10, 1, 0, 0, 0, base+1); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE terminal_sessions SET tool='codex' WHERE id=?`, moved.ID); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{moved.ID, other.ID} {
		if err := s.addTerminalSessionUsageAt(uid, id, 5, 1, 0, 0, 0, base+2); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.UsageFor(uid, base, base+usageDay, 200)
	if err != nil {
		t.Fatal(err)
	}
	perTool := 0
	for _, tool := range got.Tools {
		perTool += tool.Sessions
	}
	if perTool != 3 || got.SessionCount != 2 {
		t.Fatalf("per agent %d (want 3), sessions in the period %d (want 2)", perTool, got.SessionCount)
	}
	// Outside the range, none.
	if got, err := s.UsageFor(uid, base+usageDay, base+2*usageDay, 200); err != nil || got.SessionCount != 0 {
		t.Fatalf("an empty range: %+v %v", got, err)
	}
}

// A session that changes agent starts a new count: the first cost the new agent reports is all new, even when it is
// above the old agent's total, and the session keeps the new agent's figure. Each agent's own figure is under its name.
func TestACostFromAnotherAgentInTheSameSessionIsAFreshCount(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	moved := usageSession(t, s, uid, a, c, "claude", "made-up-small", "Moved")
	base := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC).UnixMilli()
	for _, e := range []struct {
		tool string
		r    TerminalUsageReport
		at   int64
	}{
		{"claude", TerminalUsageReport{Input: 10, CostMicros: 500_000, CostCurrency: "USD"}, base + 1},
		{"opencode", TerminalUsageReport{Input: 10, CostMicros: 700_000, CostCurrency: "USD"}, base + 2},
		// The same agent rising is one count: only the rise is new.
		{"opencode", TerminalUsageReport{CostMicros: 900_000, CostCurrency: "USD"}, base + 3},
	} {
		if _, err := s.db.Exec(`UPDATE terminal_sessions SET tool=? WHERE id=?`, e.tool, moved.ID); err != nil {
			t.Fatal(err)
		}
		if err := s.recordTerminalSessionUsageAt(uid, moved.ID, e.r, e.at); err != nil {
			t.Fatal(err)
		}
	}
	if u, err := s.TerminalSessionUsageFor(uid, moved.ID); err != nil || u.CostMicros != 900_000 || u.CostCurrency != "USD" {
		t.Fatalf("the session's own cost is the agent's last figure: %+v %v", u, err)
	}
	got, err := s.UsageFor(uid, base, base+usageDay, 200)
	if err != nil {
		t.Fatal(err)
	}
	costs := map[string][]UsageCost{}
	for _, tool := range got.Tools {
		costs[tool.Tool] = tool.Costs
	}
	if !reflect.DeepEqual(costs["claude"], []UsageCost{{"USD", 500_000}}) || !reflect.DeepEqual(costs["opencode"], []UsageCost{{"USD", 900_000}}) {
		t.Fatalf("per agent: %+v, want claude 0.50 and opencode 0.90 (0.70 then 0.20 more)", costs)
	}
}

func TestUsageGroupsByModelMachineAndProject(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	desk, dc := terminalAgent(t, s, uid, "desk")
	proj, err := s.CreateFolderProjectFor(uid, FolderProject{Host: a.ID, Dir: "/work/app", Name: "App"})
	if err != nil {
		t.Fatal(err)
	}
	first := usageSession(t, s, uid, a, c, "claude", "made-up-small", "First")
	second := usageSession(t, s, uid, a, c, "claude", "", "Second")
	third := usageSession(t, s, uid, desk, dc, "codex", "made-up-small", "Third")
	if _, err := s.db.Exec(`UPDATE terminal_sessions SET project_id=? WHERE id=?`, proj.ID, first.ID); err != nil {
		t.Fatal(err)
	}
	base := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC).UnixMilli()
	for _, e := range []struct {
		id         string
		in, out, c int64
		at         int64
	}{{first.ID, 100, 10, 50, base + 1}, {second.ID, 200, 20, 0, base + 3}, {first.ID, 1, 1, 1, base + 2}, {third.ID, 7, 3, 0, base + 4}, {third.ID, 9, 9, 9, base + usageDay}} {
		if err := s.addTerminalSessionUsageAt(uid, e.id, e.in, e.out, e.c, 0, 0, e.at); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.db.Exec(`DELETE FROM terminal_sessions WHERE id=?`, third.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`DELETE FROM sync_agents WHERE id=?`, desk.ID); err != nil {
		t.Fatal(err)
	}
	from, to := time.UnixMilli(base), time.UnixMilli(base+usageDay)
	for by, want := range map[string]map[string]UsageGroup{
		"agent":   {"claude": {Name: "Claude Code", Input: 301, Output: 31, Cached: 51, Turns: 3}, "codex": {Name: "Codex", Input: 7, Output: 3, Turns: 1}},
		"model":   {"made-up-small": {Name: "made-up-small", Input: 108, Output: 14, Cached: 51, Turns: 3}, "": {Name: "No model", Input: 200, Output: 20, Turns: 1}},
		"machine": {a.ID: {Name: "laptop", Input: 301, Output: 31, Cached: 51, Turns: 3}, desk.ID: {Name: "desk", Input: 7, Output: 3, Turns: 1}},
		"project": {proj.ID: {Name: "App", Input: 101, Output: 11, Cached: 51, Turns: 2}, "": {Name: "No project", Input: 207, Output: 23, Turns: 2}},
	} {
		got, err := s.UsageGroupsFor(uid, from, to, by)
		if err != nil {
			t.Fatalf("%s: %v", by, err)
		}
		var in, out, ca, turns int64
		for _, g := range got {
			w, ok := want[g.Key]
			w.Key = g.Key
			if !ok || !reflect.DeepEqual(g, w) {
				t.Errorf("%s: group %+v, want %+v (known %v)", by, g, w, ok)
			}
			in, out, ca, turns = in+g.Input, out+g.Output, ca+g.Cached, turns+g.Turns
		}
		if len(got) != len(want) || in != 308 || out != 34 || ca != 51 || turns != 4 {
			t.Errorf("%s: %d groups, sums %d %d %d %d: %+v", by, len(got), in, out, ca, turns, got)
		}
	}
	if _, err := s.UsageGroupsFor(uid, from, to, "colour"); !errors.Is(err, terminalproto.ErrInvalid) {
		t.Fatalf("unknown grouping: %v", err)
	}
}

// Each dated event keeps what its report added to the session's cost, so a range's cost is the sum of the events in
// it, in each currency on its own. Reasoning tokens add; a report that only moves the cost is not a token report.
func TestUsageSumsCostPerCurrencyAndReasoningPerAgentAndGroup(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	x := usageSession(t, s, uid, a, c, "claude", "made-up-small", "X")
	y := usageSession(t, s, uid, a, c, "claude", "made-up-large", "Y")
	z := usageSession(t, s, uid, a, c, "codex", "made-up-small", "Z")
	base := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC).UnixMilli()
	for _, e := range []struct {
		id string
		r  TerminalUsageReport
		at int64
	}{
		{x.ID, TerminalUsageReport{Input: 100, Thought: 10, CostMicros: 40_000, CostCurrency: "USD"}, base + 1},
		{x.ID, TerminalUsageReport{CostMicros: 100_000, CostCurrency: "USD"}, base + 2},
		// The total has not moved: nothing happened, so nothing is dated.
		{x.ID, TerminalUsageReport{CostMicros: 100_000, CostCurrency: "USD"}, base + 3},
		// The total fell: the agent began again, so all of it is new.
		{x.ID, TerminalUsageReport{Output: 5, CostMicros: 30_000, CostCurrency: "USD"}, base + 4},
		{y.ID, TerminalUsageReport{Input: 1, CostMicros: 7_000, CostCurrency: "GBP"}, base + 5},
		{z.ID, TerminalUsageReport{Input: 1, Thought: 5}, base + 6},
	} {
		if err := s.recordTerminalSessionUsageAt(uid, e.id, e.r, e.at); err != nil {
			t.Fatal(err)
		}
	}
	if n := usageEventCount(t, s, uid); n != 5 {
		t.Fatalf("events %d, want 5: an unchanged total was dated, or a cost-only report was not", n)
	}
	got, err := s.UsageFor(uid, base, base+usageDay, 200)
	if err != nil {
		t.Fatal(err)
	}
	tools := map[string]UsageToolTotal{}
	for _, tool := range got.Tools {
		tools[tool.Tool] = tool
	}
	if !reflect.DeepEqual(tools["claude"].Costs, []UsageCost{{"GBP", 7_000}, {"USD", 130_000}}) || tools["claude"].Thought != 10 || tools["claude"].Input != 101 {
		t.Fatalf("claude: %+v", tools["claude"])
	}
	if tools["codex"].Costs != nil || tools["codex"].Thought != 5 {
		t.Fatalf("codex: %+v", tools["codex"])
	}

	from, to := time.UnixMilli(base), time.UnixMilli(base+usageDay)
	for by, want := range map[string]map[string]UsageGroup{
		"agent": {
			"claude": {Name: "Claude Code", Input: 101, Output: 5, Thought: 10, Turns: 3, Costs: []UsageCost{{"GBP", 7_000}, {"USD", 130_000}}},
			"codex":  {Name: "Codex", Input: 1, Thought: 5, Turns: 1},
		},
		"model": {
			"made-up-small": {Name: "made-up-small", Input: 101, Output: 5, Thought: 15, Turns: 3, Costs: []UsageCost{{"USD", 130_000}}},
			"made-up-large": {Name: "made-up-large", Input: 1, Turns: 1, Costs: []UsageCost{{"GBP", 7_000}}},
		},
	} {
		groups, err := s.UsageGroupsFor(uid, from, to, by)
		if err != nil {
			t.Fatalf("%s: %v", by, err)
		}
		if len(groups) != len(want) {
			t.Fatalf("%s: %+v", by, groups)
		}
		for _, g := range groups {
			w := want[g.Key]
			w.Key = g.Key
			if !reflect.DeepEqual(g, w) {
				t.Errorf("%s: group %+v, want %+v", by, g, w)
			}
		}
	}
	// A cost-only report is not another report of tokens, in a group or on the daily chart.
	days, err := s.UsageDays(uid, base, base+usageDay, time.UTC)
	if err != nil || len(days) != 2 || days[0].Reports != 4 || days[1].Reports != 0 {
		t.Fatalf("days: %+v %v", days, err)
	}
	// The range is half open: a cost reported after it is not in it.
	if err := s.recordTerminalSessionUsageAt(uid, x.ID, TerminalUsageReport{CostMicros: 500_000, CostCurrency: "USD"}, base+usageDay); err != nil {
		t.Fatal(err)
	}
	got, err = s.UsageFor(uid, base, base+usageDay, 200)
	if err != nil || !reflect.DeepEqual(got.Tools[0].Costs, []UsageCost{{"GBP", 7_000}, {"USD", 130_000}}) {
		t.Fatalf("a later cost leaked into the range: %+v %v", got.Tools, err)
	}
}
