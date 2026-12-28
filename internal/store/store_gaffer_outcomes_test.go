package store

import (
	"fmt"
	"strings"
	"testing"
)

// The controller's regular look reads only the outcomes it may still have
// work for. A finished outcome drops out of it, one set going again comes
// back, and a start puts right a column that an older reet left behind the
// record.
func TestTheControllersLookReadsOnlyOutcomesItMayStillHaveWorkFor(t *testing.T) {
	s, uid, _, _ := terminalFixture(t)
	o, err := s.CreateGafferOutcomeFor(uid, GafferOutcome{ID: strings.Repeat("1", 32), Objective: "Ship it.", Sessions: []GafferOutcomeSession{{Key: "a", Title: "Part", Prompt: "Do it.", RequestID: strings.Repeat("8", 32), SessionID: "s1"}}})
	if err != nil {
		t.Fatal(err)
	}
	// looked reports the live column and how many outcomes each look reads.
	looked := func(outcome, piece string) (live, starting, followed int) {
		t.Helper()
		if outcome != "" {
			if o, err = s.UpdateGafferOutcomeFor(uid, o.ID, o.Revision, func(o *GafferOutcome) bool {
				o.State, o.Sessions[0].State = outcome, piece
				return true
			}); err != nil {
				t.Fatal(err)
			}
		}
		if err := s.db.QueryRow(`SELECT live FROM gaffer_outcomes WHERE id=?`, o.ID).Scan(&live); err != nil {
			t.Fatal(err)
		}
		start, err := s.StartingGafferOutcomes()
		if err != nil {
			t.Fatal(err)
		}
		follow, err := s.FollowedGafferOutcomes()
		if err != nil {
			t.Fatal(err)
		}
		return live, len(start), len(follow)
	}
	if live, starting, followed := looked("settled", "following"); live != 1 || starting != 0 || followed != 1 {
		t.Fatalf("a followed outcome: live=%d starting=%d followed=%d", live, starting, followed)
	}
	if live, starting, followed := looked("settled", "done"); live != 0 || starting != 0 || followed != 0 {
		t.Fatalf("a finished outcome: live=%d starting=%d followed=%d", live, starting, followed)
	}
	if live, starting, _ := looked("starting", "advancing"); live != 1 || starting != 1 {
		t.Fatalf("an outcome set going again: live=%d starting=%d", live, starting)
	}
	if _, err = s.db.Exec(`UPDATE gaffer_outcomes SET live=0`); err != nil {
		t.Fatal(err)
	}
	if err = s.migrateGafferOutcomes(); err != nil {
		t.Fatal(err)
	}
	if live, starting, _ := looked("", ""); live != 1 || starting != 1 {
		t.Fatalf("after a start: live=%d starting=%d", live, starting)
	}
	var plan string
	if err = s.db.QueryRow(`EXPLAIN QUERY PLAN SELECT user_id,data FROM gaffer_outcomes WHERE live=1 AND (json_extract(data,'$.autoReport'))`).Scan(new(int), new(int), new(int), &plan); err != nil || !strings.Contains(plan, "gaffer_outcomes_live") {
		t.Fatalf("the look does not use the live index: %q %v", plan, err)
	}
}

func TestMachineForIsTheOutcomesUntilThePipelineHasAVM(t *testing.T) {
	o := GafferOutcome{AgentID: "host", ProjectID: "p-host", Dir: "/work/site"}
	vm := func(state string) GafferOutcomeSession {
		return GafferOutcomeSession{VM: &GafferPipelineVM{State: state, AgentID: "vm1", ProjectID: "p-vm", Dir: "/vm/site"}}
	}
	for name, item := range map[string]GafferOutcomeSession{"none": {}, "preparing": vm("preparing"), "failed": vm("failed")} {
		if a, p, d := o.MachineFor(item); a != "host" || p != "p-host" || d != "/work/site" {
			t.Fatalf("%s: got %q %q %q", name, a, p, d)
		}
	}
	if a, p, d := o.MachineFor(vm("ready")); a != "vm1" || p != "p-vm" || d != "/vm/site" {
		t.Fatalf("ready: got %q %q %q", a, p, d)
	}
}

// saysSteps is a VM's steps in a line: "machine done 10-20, code running 20-". A time that the store set is "now".
func saysSteps(vm *GafferPipelineVM) string {
	when := func(ms int64) string {
		switch {
		case ms == 0:
			return ""
		case ms > 1000:
			return "now"
		}
		return fmt.Sprint(ms)
	}
	var out []string
	for _, step := range vm.Steps {
		line := step.Name + " " + step.State
		if step.Began != 0 || step.Ended != 0 {
			line += " " + when(step.Began) + "-" + when(step.Ended)
		}
		if step.Stage != "" {
			line += " (" + step.Stage + ")"
		}
		out = append(out, line)
	}
	return strings.Join(out, ", ")
}

func TestGafferVMStepsEndAndBeginAgainWithTheirPipeline(t *testing.T) {
	s, uid, _, _ := terminalFixture(t)
	// The steps of a VM that is being made, and of one that is ready, with the step at work as given.
	making := func(state string, ended int64) []StartStep {
		return []StartStep{{Name: "machine", State: "done", Began: 10, Ended: 20}, {Name: "code", State: state, Stage: "clone", Began: 20, Ended: ended}, {Name: "skills", State: "waiting"}, {Name: "agent", State: "waiting"}}
	}
	ready := func(agent StartStep) []StartStep {
		agent.Name = "agent"
		return []StartStep{{Name: "machine", State: "done"}, {Name: "code", State: "done"}, {Name: "skills", State: "skipped"}, agent}
	}
	const made = "machine done, code done, skills skipped, "
	for _, c := range []struct {
		name           string
		vm             string // the VM's state
		steps          []StartStep
		outcome, state string // what the change makes of the outcome and its pipeline, which may be "waiting in line"
		session        string
		want, wantVM   string
	}{
		{"its session is there", "ready", ready(StartStep{State: "running", Began: 30, Stage: "starting"}), "starting", "starting", "s1", made + "agent done 30-now", "ready"},
		{"its session is there after a stop", "ready", ready(StartStep{State: "stopped", Began: 30, Ended: 40}), "stopped", "unfollowed", "s1", made + "agent done 30-now", "ready"},
		{"it failed", "failed", making("running", 0), "starting", "failed", "", "machine done 10-20, code failed 20-now (clone), skills waiting, agent waiting", "failed"},
		{"it failed, with an end", "failed", making("failed", 30), "starting", "failed", "", "machine done 10-20, code failed 20-30 (clone), skills waiting, agent waiting", "failed"},
		{"it is not followed", "ready", ready(StartStep{State: "running", Began: 30}), "starting", "unfollowed", "", made + "agent failed 30-now", "ready"},
		{"it failed in a stopped outcome", "failed", making("failed", 30), "stopped", "failed", "", "machine done 10-20, code failed 20-30 (clone), skills waiting, agent waiting", "failed"},
		{"it was cancelled", "preparing", making("running", 0), "starting", "cancelled", "", "machine done 10-20, code stopped 20-now (clone), skills waiting, agent waiting", "preparing"},
		{"its outcome was stopped", "preparing", making("running", 0), "stopped", "waiting", "", "machine done 10-20, code stopped 20-now (clone), skills waiting, agent waiting", "preparing"},
		{"it was stopped before", "preparing", making("stopped", 30), "stopped", "waiting", "", "machine done 10-20, code stopped 20-30 (clone), skills waiting, agent waiting", "preparing"},
		{"tried again after its agent failed", "ready", ready(StartStep{State: "failed", Began: 30, Ended: 40, Stage: "starting"}), "starting", "waiting", "", made + "agent waiting", "ready"},
		{"tried again after a stop", "ready", ready(StartStep{State: "stopped", Began: 30, Ended: 40}), "starting", "waiting", "", made + "agent waiting", "ready"},
		{"its agent is started", "ready", ready(StartStep{State: "waiting"}), "starting", "starting", "", made + "agent running now-", "ready"},
		{"its agent was at work", "ready", ready(StartStep{State: "running", Began: 30}), "starting", "starting", "", made + "agent running 30-", "ready"},
		{"its microVM is being made", "preparing", making("running", 0), "starting", "waiting", "", "machine done 10-20, code running 20- (clone), skills waiting, agent waiting", "preparing"},
		{"tried again after its microVM failed", "failed", making("failed", 30), "starting", "waiting", "", "", "failed"},
		{"tried again while its microVM is made", "preparing", making("stopped", 30), "starting", "waiting", "", "", "waiting"},
		{"started again while its microVM is made", "preparing", making("stopped", 30), "starting", "starting", "", "", "waiting"},
		{"tried again after its session ended", "ready", ready(StartStep{State: "done", Began: 30, Ended: 40}), "starting", "waiting", "", made + "agent waiting", "ready"},
		{"started again after its session ended", "ready", ready(StartStep{State: "done", Began: 30, Ended: 40}), "starting", "starting", "", made + "agent running now-", "ready"},
		{"its session is still there", "ready", ready(StartStep{State: "done", Began: 30, Ended: 40}), "starting", "starting", "s1", made + "agent done 30-40", "ready"},
		{"put back in line with its microVM ready", "ready", ready(StartStep{State: "running", Began: 30, Stage: "starting"}), "starting", "waiting in line", "", made + "agent waiting", "ready"},
		{"held for its plan with its microVM ready", "ready", ready(StartStep{State: "running", Began: 30, Stage: "starting"}), "starting", "waiting for its plan", "", made + "agent waiting", "ready"},
		{"put back in line while its microVM is made", "preparing", making("running", 0), "starting", "waiting in line", "", "", "waiting"},
		{"its outcome was stopped as it went back in line", "ready", ready(StartStep{State: "running", Began: 30}), "stopped", "waiting in line", "", made + "agent stopped 30-now", "ready"},
		{"it has no steps", "ready", nil, "starting", "starting", "", "", "ready"},
	} {
		t.Run(c.name, func(t *testing.T) {
			// Only three outcomes may start at once.
			if _, err := s.db.Exec(`DELETE FROM gaffer_outcomes`); err != nil {
				t.Fatal(err)
			}
			o, err := s.CreateGafferOutcomeFor(uid, GafferOutcome{ID: strings.Repeat("1", 32), Objective: "Ship it.", Sessions: []GafferOutcomeSession{{Key: "a", VM: &GafferPipelineVM{Name: "vm-1", State: c.vm, Steps: c.steps}}}})
			if err != nil {
				t.Fatal(err)
			}
			o, err = s.UpdateGafferOutcomeFor(uid, o.ID, o.Revision, func(o *GafferOutcome) bool {
				state, inLine := strings.CutSuffix(c.state, " in line")
				if o.State, o.Sessions[0].State, o.Sessions[0].SessionID = c.outcome, state, c.session; inLine {
					o.Sessions[0].Place = "waiting"
				}
				if held, ok := strings.CutSuffix(state, " for its plan"); ok {
					o.Sessions[0].State, o.Sessions[0].Place = held, "plan"
				}
				return true
			})
			if err != nil {
				t.Fatal(err)
			}
			if o, err = s.GafferOutcomeFor(uid, o.ID); err != nil {
				t.Fatal(err)
			}
			vm := o.Sessions[0].VM
			if got := saysSteps(vm); got != c.want || vm.State != c.wantVM || vm.Name != "vm-1" {
				t.Fatalf("%s is %s: %s\nwant %s: %s", vm.Name, vm.State, got, c.wantVM, c.want)
			}
		})
	}
}

// Only the first stage's session starts with the microVM. A later one leaves the steps over.
func TestGafferVMStepsStayOverAtALaterStage(t *testing.T) {
	row := GafferOutcomeSession{State: "starting", Stage: 1, VM: &GafferPipelineVM{State: "ready", Steps: []StartStep{{Name: "agent", State: "done", Began: 30, Ended: 40}}}}
	row.settleSteps(false, 50)
	if got := saysSteps(row.VM); got != "agent done 30-40" {
		t.Fatal(got)
	}
}

// A pipeline that has its place again starts its agent afresh: the time it was in line is no part of the step.
func TestGafferVMStepBeginsWithThePlaceOfItsPipeline(t *testing.T) {
	row := GafferOutcomeSession{VM: &GafferPipelineVM{State: "ready", Steps: []StartStep{{Name: "agent", State: "running", Began: 30}}}}
	for at, c := range []struct{ state, place, want string }{
		{"waiting", "waiting", "agent waiting"}, {"waiting", "held", "agent waiting"}, {"starting", "held", "agent running 502-"}, {"starting", "held", "agent running 502-"},
	} {
		row.State, row.Place = c.state, c.place
		row.settleSteps(false, int64(500+at))
		if got := saysSteps(row.VM); got != c.want {
			t.Fatalf("%s with place %s: %s, want %s", c.state, c.place, got, c.want)
		}
	}
}

// The page's buttons send the revision they saw, so a step that is saved leaves it alone.
func TestGafferVMStepsAreSavedWithoutANewRevision(t *testing.T) {
	s, uid, _, _ := terminalFixture(t)
	steps := func(code string) []StartStep {
		return []StartStep{{Name: "machine", State: "done", Began: 10, Ended: 20}, {Name: "code", State: code, Began: 20}}
	}
	o, err := s.CreateGafferOutcomeFor(uid, GafferOutcome{ID: strings.Repeat("1", 32), Objective: "Ship it.", Sessions: []GafferOutcomeSession{{Key: "a"}, {Key: "b", VM: &GafferPipelineVM{Name: "vm-1", State: "preparing"}}}})
	if err != nil {
		t.Fatal(err)
	}
	// saved is the outcome after a save of code's step, and what pipeline b's VM then says.
	saved := func(code string) (GafferOutcome, string) {
		t.Helper()
		if err := s.SaveGafferVMStepsFor(uid, o.ID, "b", GafferPipelineVM{Repo: "acme/site", Steps: steps(code)}); err != nil {
			t.Fatal(err)
		}
		got, err := s.GafferOutcomeFor(uid, o.ID)
		if err != nil {
			t.Fatal(err)
		}
		return got, saysSteps(got.Sessions[1].VM)
	}
	got, says := saved("running")
	if vm := got.Sessions[1].VM; says != "machine done 10-20, code running 20-" || vm.Repo != "acme/site" || vm.Name != "vm-1" || vm.State != "preparing" || got.Sessions[0].VM != nil {
		t.Fatalf("saved %s: %+v", says, vm)
	}
	if got.Revision != o.Revision || got.UpdatedAt != o.UpdatedAt {
		t.Fatalf("a step moved the revision from %d to %d, and when it changed from %d to %d", o.Revision, got.Revision, o.UpdatedAt, got.UpdatedAt)
	}
	change := func(change func(*GafferOutcome)) {
		t.Helper()
		if o, err = s.UpdateGafferOutcomeFor(uid, o.ID, got.Revision, func(o *GafferOutcome) bool { change(o); return true }); err != nil {
			t.Fatal(err)
		}
	}
	change(func(o *GafferOutcome) { o.State = "stopped" })
	if got, says = saved("done"); says != "machine done 10-20, code stopped 20-now" {
		t.Fatalf("saved for a stopped outcome: %s", says)
	}
	// Tried again after that stop, it waits without steps until the next is told.
	change(func(o *GafferOutcome) { o.State = "starting" })
	if vm := o.Sessions[1].VM; vm.State != "waiting" || len(vm.Steps) != 0 {
		t.Fatalf("tried again: %+v", vm)
	}
	if got, says = saved("running"); says != "machine done 10-20, code running 20-" || got.Sessions[1].VM.State != "preparing" || got.Sessions[1].VM.Name != "vm-1" {
		t.Fatalf("saved %s after another try: %+v", says, got.Sessions[1].VM)
	}
	for _, state := range []string{"ready", "failed"} {
		change(func(o *GafferOutcome) { o.Sessions[1].VM.State = state })
		if got, says = saved("done"); says != "machine done 10-20, code running 20-" || got.Sessions[1].VM.State != state {
			t.Fatalf("saved for a VM that is %s: %s", state, says)
		}
	}
	// A stopped pipeline stays stopped in an outcome that starts another one.
	change(func(o *GafferOutcome) { o.Sessions[1].State, o.Sessions[1].VM.State = "cancelled", "preparing" })
	if got, says = saved("done"); got.State != "starting" || says != "machine done 10-20, code stopped 20-now" {
		t.Fatalf("saved for a cancelled pipeline: %s", says)
	}
	if err := s.SaveGafferVMStepsFor(uid, strings.Repeat("2", 32), "b", GafferPipelineVM{}); err != nil {
		t.Fatalf("an outcome that is gone: %v", err)
	}
}
