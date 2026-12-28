package gaffer

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// plans keeps what the rig's machine says its agents have used, as read at the given time.
func (r *outcomeRig) plans(t *testing.T, at time.Time, accounts ...terminalproto.AgentAccount) {
	t.Helper()
	if err := r.st.SaveMachineAccountsFor(r.p.UserID, r.project.Host, accounts, at.UnixMilli()); err != nil {
		t.Fatal(err)
	}
}

func usedUntil(used int, resets time.Time) terminalproto.AccountLimit {
	limit := window("session", used, "")
	if limit.ResetsAt = 0; !resets.IsZero() {
		limit.ResetsAt = resets.UnixMilli()
	}
	return limit
}

func waitsForPlan(p store.GafferOutcomeSession) bool { return p.State == "waiting" && p.Place == "plan" }

// oneOn is a pipeline of one code stage on the agent given.
func (r *outcomeRig) oneOn(t *testing.T, title, tool, model string) store.GafferOutcome {
	t.Helper()
	in := r.in
	in.Sessions = []OutcomeSession{{Title: title, Prompt: "Do " + title + ". Do not merge.", Stages: []OutcomeStageInput{{Kind: "code", Tool: tool, Model: model}}}}
	o, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// One plan that ran out stopped every queued pipeline in turn. Now they wait, and start once the plan does.
func TestQueuedWorkWaitsForAPlanThatIsUsedUp(t *testing.T) {
	r := outcomeFixture(t)
	r.atOnce(t, 1)
	now := time.Now()
	resets := now.Add(3 * time.Hour)
	r.plans(t, now, planAccount("opencode", now, usedUntil(100, resets)))
	r.s.StartGoalSupervisor()
	first, second := r.oneOn(t, "Export", "opencode", "opencode/primary"), r.oneOn(t, "Import", "opencode", "opencode/primary")
	for _, o := range []store.GafferOutcome{first, second} {
		row := r.at(t, o.ID, 0, waitsForPlan)
		if row.PlanResets != resets.UnixMilli() || !strings.Contains(row.Note, "plan is used up on this machine") {
			t.Fatalf("%+v", row)
		}
	}
	if n := len(r.starter.asked()); n != 0 {
		t.Fatalf("%d sessions were started on a used-up plan", n)
	}
	// The person may know better, and has one start without waiting.
	o := mustOutcome(t, r, second.ID)
	if _, err := r.s.QueuePipeline(r.p.UserID, o.ID, o.Sessions[0].Key, o.Revision, "start"); err != nil {
		t.Fatal(err)
	}
	if row := r.at(t, second.ID, 0, isFollowed); row.PlanResets != 0 || row.Place == "plan" {
		t.Fatalf("%+v", row)
	}
	if row := mustOutcome(t, r, first.ID).Sessions[0]; !waitsForPlan(row) {
		t.Fatalf("the other was started too: %+v", row)
	}
	r.needsThePerson(t, mustOutcome(t, r, second.ID).Sessions[0].ConversationID)
	r.plans(t, time.Now(), planAccount("opencode", time.Now(), usedUntil(3, resets)))
	r.s.wakeOutcomes()
	r.at(t, first.ID, 0, isFollowed)
}

// A pipeline that waits for its plan is out of line: one on another agent takes the place.
func TestAPipelineWaitingForItsPlanHoldsBackNoOther(t *testing.T) {
	r := outcomeFixture(t)
	r.atOnce(t, 1)
	now := time.Now()
	limit := window("week", 100, "primary")
	r.plans(t, now, planAccount("opencode", now, limit, window("session", 10, "")))
	r.s.StartGoalSupervisor()
	held := r.oneOn(t, "Export", "opencode", "opencode/primary")
	r.at(t, held.ID, 0, waitsForPlan)
	other := r.oneOn(t, "Import", "opencode", "paid/other")
	r.at(t, other.ID, 0, isFollowed)
	o := mustOutcome(t, r, held.ID)
	if _, err := r.s.QueuePipeline(r.p.UserID, o.ID, o.Sessions[0].Key, o.Revision, "stop"); err != nil {
		t.Fatal(err)
	}
	r.at(t, held.ID, 0, func(p store.GafferOutcomeSession) bool { return p.State == "cancelled" })
}

func TestOnlyFreshFiguresForEveryChoiceHoldAStage(t *testing.T) {
	r := outcomeFixture(t)
	now := time.Now()
	soon, late := now.Add(time.Hour), now.Add(4*time.Hour)
	backup := &store.GafferStageAgent{Tool: "codex", Model: "gpt"}
	for _, c := range []struct {
		name     string
		read     time.Time
		accounts []terminalproto.AgentAccount
		stage    store.GafferOutcomeStage
		held     bool
		resets   time.Time
	}{
		{"used up", now, []terminalproto.AgentAccount{planAccount("opencode", now, usedUntil(100, late))}, store.GafferOutcomeStage{}, true, late},
		{"a little left", now, []terminalproto.AgentAccount{planAccount("opencode", now, usedUntil(99, late))}, store.GafferOutcomeStage{}, false, time.Time{}},
		{"two windows used up", now, []terminalproto.AgentAccount{planAccount("opencode", now, usedUntil(100, soon), usedUntil(100, late))}, store.GafferOutcomeStage{}, true, late},
		{"no reset time", now, []terminalproto.AgentAccount{planAccount("opencode", now, usedUntil(100, time.Time{}))}, store.GafferOutcomeStage{}, true, time.Time{}},
		{"reset since", now, []terminalproto.AgentAccount{planAccount("opencode", now, usedUntil(100, now.Add(-time.Minute)))}, store.GafferOutcomeStage{}, false, time.Time{}},
		{"too old", now.Add(-7 * time.Hour), []terminalproto.AgentAccount{planAccount("opencode", now.Add(-7*time.Hour), usedUntil(100, late))}, store.GafferOutcomeStage{}, false, time.Time{}},
		{"another model's window", now, []terminalproto.AgentAccount{planAccount("opencode", now, window("week", 100, "opus"))}, store.GafferOutcomeStage{}, false, time.Time{}},
		{"no figures", now, []terminalproto.AgentAccount{planAccount("opencode", now)}, store.GafferOutcomeStage{}, false, time.Time{}},
		{"a backup with some left", now, []terminalproto.AgentAccount{planAccount("opencode", now, usedUntil(100, late)), planAccount("codex", now, usedUntil(50, soon))}, store.GafferOutcomeStage{Backup: backup}, false, time.Time{}},
		{"a backup without figures", now, []terminalproto.AgentAccount{planAccount("opencode", now, usedUntil(100, late))}, store.GafferOutcomeStage{Backup: backup}, false, time.Time{}},
		{"a backup used up, back first", now, []terminalproto.AgentAccount{planAccount("opencode", now, usedUntil(100, late)), planAccount("codex", now, usedUntil(100, soon))}, store.GafferOutcomeStage{Backup: backup}, true, soon},
		{"already on its backup", now, []terminalproto.AgentAccount{planAccount("opencode", now, usedUntil(100, late))}, store.GafferOutcomeStage{Tool: "codex", Model: "gpt", UsageFailover: true, Backup: backup}, false, time.Time{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r.plans(t, c.read, c.accounts...)
			if c.stage.Tool == "" {
				c.stage.Tool, c.stage.Model = "opencode", "cheap/coder"
			}
			agent, resets := r.s.planUsedUp(store.GafferOutcome{OwnerID: r.p.UserID, AgentID: r.project.Host}, store.GafferOutcomeSession{Stages: []store.GafferOutcomeStage{c.stage}})
			want := int64(0)
			if !c.resets.IsZero() {
				want = c.resets.UnixMilli()
			}
			if (agent != "") != c.held || resets != want {
				t.Fatalf("held for %q until %d, want held %v until %d", agent, resets, c.held, want)
			}
		})
	}
}

// Figures read just before an agent stopped at its limit show something left. They are read again, once for a stop.
func TestAStopAtTheUsageLimitHasTheFiguresReadAgain(t *testing.T) {
	r := outcomeFixture(t)
	now := time.Now()
	r.plans(t, now, planAccount("opencode", now, usedUntil(95, now.Add(time.Hour))))
	var reads atomic.Int32
	r.s.SetAccountRefresher(func(context.Context, int64, string) error {
		reads.Add(1)
		at := time.Now()
		return r.st.SaveMachineAccountsFor(r.p.UserID, r.project.Host, []terminalproto.AgentAccount{planAccount("opencode", at, usedUntil(100, at.Add(time.Hour)))}, at.UnixMilli())
	})
	r.s.StartGoalSupervisor()
	first := r.oneOn(t, "Export", "opencode", "opencode/primary")
	row := r.at(t, first.ID, 0, isFollowed)
	if reads.Load() != 0 {
		t.Fatal("fresh figures were read again")
	}
	time.Sleep(5 * time.Millisecond)
	if err := r.st.AppendTerminalChatEventFor(r.p.UserID, row.SessionID, 1, time.Now().UnixMilli(), []byte(`{"kind":"status","state":"error","detail":"Free usage limit reached. Free models work in OpenCode."}`)); err != nil {
		t.Fatal(err)
	}
	second := r.oneOn(t, "Import", "opencode", "opencode/primary")
	r.at(t, second.ID, 0, waitsForPlan)
	third := r.oneOn(t, "Report", "opencode", "opencode/primary")
	r.at(t, third.ID, 0, waitsForPlan)
	if n := len(r.starter.asked()); n != 1 || reads.Load() != 1 {
		t.Fatalf("%d sessions started, figures read %d times", n, reads.Load())
	}
}
