package gaffer

import (
	"strings"
	"testing"
	"time"
)

func stoppedAt(l *logged) (out []int64) {
	for _, r := range runsIn(l.rows) {
		if !r.done && r.stoodAt != 0 {
			out = append(out, r.stoodAt/minute)
		}
	}
	return
}

func TestAStoppedPipelineIsStoppedUntilItMoves(t *testing.T) {
	start := func() *logged {
		l := &logged{}
		l.gaffer(10, "gaffer-stage-started", "stage", "code", "index", 0, "session", "s1")
		return l
	}
	check := func(name string, l *logged, want ...int64) {
		t.Helper()
		got := stoppedAt(l)
		if len(got) != len(want) || len(want) == 1 && got[0] != want[0] {
			t.Errorf("%s: %v want %v", name, got, want)
		}
	}
	l := start()
	l.gaffer(20, "gaffer-pipeline-stopped", "state", "failed")
	check("failed", l, 20)
	l.gaffer(30, "gaffer-pipeline-retried")
	check("queued again", l, 20)
	l.gaffer(31, "gaffer-stage-started", "session", "s2")
	check("moving", l)
	l.gaffer(39, "gaffer-pipeline-stopped", "state", "failed")
	l.gaffer(40, "gaffer-pipeline-retried")
	check("retry logged after its failure", l, 39)
	l.gaffer(50, "gaffer-pipeline-done")
	check("done", l)
	for name, stop := range map[string]func(*logged){
		"ui": func(l *logged) { l.add(20, "ui", "gaffer-outcome-following-stopped", map[string]any{"outcome": "o1"}) },
		"mcp": func(l *logged) {
			l.add(20, "mcp", "mcp-factory-control", map[string]any{"outcome": "o1", "pipeline": "", "tool": "reet_stop_outcome"})
		},
	} {
		l := start()
		l.add(11, "gaffer", "gaffer-pipeline-done", map[string]any{"outcome": "o1", "pipeline": "p2"})
		l.add(12, "gaffer", "gaffer-stage-started", map[string]any{"outcome": "o2", "pipeline": "p1"})
		l.add(13, "mcp", "mcp-factory-control", map[string]any{"outcome": "o1", "pipeline": "p3", "tool": "reet_set_pipeline_stage"})
		stop(l)
		check(name, l, 20)
	}
}

func TestDeliveriesBelongToThePeriodTheyFinishedIn(t *testing.T) {
	r := outcomeFixture(t)
	uid := r.p.UserID
	o := r.followedOutcome(t, "1", r.liveSession(t, "2"), "following")
	log := func(action, outcome, key string, more map[string]any) int64 {
		d := map[string]any{"outcome": outcome, "pipeline": key}
		for k, v := range more {
			d[k] = v
		}
		if err := r.st.AddEventFor(uid, "gaffer", action, "", d); err != nil {
			t.Fatal(err)
		}
		all, _ := r.st.ActionEventsFor(uid, 0, []string{action})
		return all[len(all)-1].At
	}
	log("gaffer-stage-started", o.ID, o.Sessions[0].Key, map[string]any{"index": 0, "session": "gone"})
	at := log("gaffer-pipeline-done", o.ID, o.Sessions[0].Key, nil)
	log("gaffer-pipeline-done", strings.Repeat("9", 32), "a", map[string]any{"title": "Old"})
	got, err := r.s.DeliveriesIn(uid, 0, at+60_000)
	if err != nil || len(got.Deliveries) != 2 || got.Since == 0 {
		t.Fatalf("%+v %v", got, err)
	}
	if got.Deliveries[0].FinishedAt < got.Deliveries[1].FinishedAt {
		t.Fatal("not newest first")
	}
	byOutcome := map[string]FinishedDelivery{}
	for _, d := range got.Deliveries {
		byOutcome[d.Outcome] = d
	}
	if d := byOutcome[o.ID]; !d.Kept || d.Title != o.Sessions[0].Title || d.Usage.CostFrom != 0 || d.Usage.Sessions != 1 {
		t.Fatalf("%+v", d)
	}
	if d := byOutcome[strings.Repeat("9", 32)]; d.Kept || d.Title != "Old" || d.TookMs != nil {
		t.Fatalf("%+v", d)
	}
	if on, _ := r.s.DeliveriesIn(uid, at, at+1); len(on.Deliveries) == 0 {
		t.Fatal("finished on from")
	}
	if on, _ := r.s.DeliveriesIn(uid, 0, at); len(on.Deliveries) != 0 {
		t.Fatal("finished on to")
	}
	if other, _ := r.s.DeliveriesIn(uid+99, 0, at+60_000); len(other.Deliveries) != 0 || other.Since != 0 {
		t.Fatal("another account")
	}
}

func TestEndingASessionLogsThatItsOutcomeStopped(t *testing.T) {
	for _, mode := range []string{SessionEndArchive, SessionEndDelete} {
		r := outcomeFixture(t)
		n := 0
		r.s.SetAudit(func(_ int64, action string, d map[string]any) {
			if action == "gaffer-outcome-following-stopped" && d["outcome"] != "" {
				n++
			}
		})
		o := r.followedOutcome(t, "1", r.liveSession(t, "2"), "following")
		if err := r.s.EndSessionOutcome(r.p.UserID, o.Sessions[0].SessionID, mode); err != nil || n != 1 {
			t.Fatalf("%s: %d %v", mode, n, err)
		}
	}
}

// The time after the person stopped an outcome is not a wait for them.
func TestStoppingAnOutcomeEndsTheWait(t *testing.T) {
	l := &logged{}
	l.gaffer(10, "gaffer-stage-started", "stage", "code", "index", 0, "session", "s1")
	l.gaffer(20, "gaffer-goal-needs-you", "conversation", "c1")
	l.add(25, "ui", "gaffer-outcome-following-stopped", map[string]any{"outcome": "o1"})
	// A launch in flight at the stop answers after it.
	l.gaffer(26, "gaffer-pipeline-stopped", "state", "unfollowed", "session", "s3")
	l.add(900, "ui", "gaffer-pipeline-retried", map[string]any{"outcome": "o1", "pipeline": "p1"})
	l.gaffer(901, "gaffer-stage-started", "stage", "code", "index", 0, "session", "s2")
	l.gaffer(910, "gaffer-pipeline-done")
	if d := onlyDelivery(t, l); d.WaitedMs != 5*minute || d.Waits != 1 || *d.TookMs != 900*minute {
		t.Fatalf("waited %d min in %d, took %d", d.WaitedMs/minute, d.Waits, *d.TookMs/minute)
	}
}

// A microVM that could not be made is a pipeline that failed, and the log says so once for each try.
func TestAMicroVMThatCouldNotBeMadeIsLogged(t *testing.T) {
	r := outcomeFixture(t)
	log := recordAudit(r.s)
	vms := &vmsFake{known: true, free: 5, on: r.project, refuse: "GitHub said no."}
	created := eachInVM(t, r, vms)
	failures := func() (out []map[string]any) {
		for _, row := range log.all() {
			if row.action == "gaffer-pipeline-stopped" && row.detail["pipeline"] == created.Sessions[0].Key {
				out = append(out, row.detail)
			}
		}
		return
	}
	until := func(n int) {
		t.Helper()
		for end := time.Now().Add(20 * time.Second); len(failures()) < n && time.Now().Before(end); {
			time.Sleep(5 * time.Millisecond)
		}
		if got := failures(); len(got) != n || got[n-1]["state"] != "failed" || got[n-1]["session"] != nil || !strings.Contains(got[n-1]["reason"].(string), "GitHub said no.") {
			t.Fatalf("%d: %+v", n, got)
		}
	}
	r.settle(t, created.ID)
	until(1)
	r.retry(t, created.ID)
	until(2)
}

// A delivery belongs to the period it last finished in, wherever it started, and goes from the list when it is worked on again.
func TestADeliveryFinishedAgainBelongsToItsLastFinish(t *testing.T) {
	l := &logged{}
	l.gaffer(10, "gaffer-stage-started", "stage", "code", "index", 0, "session", "s1")
	l.gaffer(20, "gaffer-pipeline-done")
	l.gaffer(90_000, "gaffer-pipeline-sent-back", "stage", "code")
	l.gaffer(90_001, "gaffer-stage-started", "stage", "code", "index", 0, "session", "s2")
	l.gaffer(90_005, "gaffer-pipeline-done")
	if d := onlyDelivery(t, l); d.FinishedAt != 90_005*minute || *d.TookMs != 15*minute {
		t.Fatalf("%d %d", d.FinishedAt/minute, *d.TookMs/minute)
	}
}
