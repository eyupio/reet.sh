package gaffer

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// noYolo turns No YOLO on or off for a project, as its form does.
func (r *outcomeRig) noYolo(t *testing.T, id string, on bool) {
	t.Helper()
	p, err := r.st.FolderProjectFor(r.p.UserID, id)
	if err != nil {
		t.Fatal(err)
	}
	p.NoYolo = on
	if _, err = r.st.UpdateFolderProjectFor(r.p.UserID, p, p.Version); err != nil {
		t.Fatal(err)
	}
}

// unreadableProjects makes every read of the setting fail.
func (r *outcomeRig) unreadableProjects(t *testing.T) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(r.st.Dir(), "reet.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`ALTER TABLE folder_projects RENAME TO folder_projects_away`); err != nil {
		t.Fatal(err)
	}
}

func wantSaid(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || err.Error() != want {
		t.Fatalf("refused with %v, want %q", err, want)
	}
}

// yoloRun is an outcome of one pipeline on YOLO, whose first stage has started and is followed.
func yoloRun(t *testing.T, r *outcomeRig, stages ...OutcomeStageInput) (store.GafferOutcome, store.GafferOutcomeSession) {
	t.Helper()
	in := pipelineInput(r, false)
	in.Yolo = true
	if len(stages) > 0 {
		in.Sessions[0].Stages = stages
	}
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	p := r.piece(t, created.ID, isFollowed)
	return r.settle(t, created.ID), p
}

func stopped(p store.GafferOutcomeSession) bool {
	return p.State == "failed" || p.State == "unfollowed"
}

// No plan, dry run or template puts work on YOLO in a project that does not allow it. A request answered before still
// is, and Ask me goes ahead.
func TestNoPlanStartsOnYoloWhereItsProjectForbidsIt(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	template, err := r.s.SaveTemplate(r.p.UserID, TemplateSaveInput{RequestID: request(1), OutcomeID: finishedOutcome(t, r).ID, Name: "CSV export"})
	if err != nil {
		t.Fatal(err)
	}
	in := r.in
	in.Yolo, in.RequestID = true, request(2)
	before, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	r.noYolo(t, r.project.ID, true)
	if again, err := r.s.CreateOutcome(r.p.UserID, in); err != nil || again.ID != before.ID {
		t.Fatalf("the same request again: %v", err)
	}
	const want = "billing does not allow YOLO. Choose Ask me under Approvals."
	in.RequestID = request(3)
	_, err = r.s.CreateOutcome(r.p.UserID, in)
	wantSaid(t, err, want)
	_, err = r.s.DryRunOutcome(r.p.UserID, in)
	wantSaid(t, err, want)
	launch := TemplateLaunchInput{RequestID: request(4), Version: 1, ProjectID: r.project.ID, Tool: "opencode", Yolo: true, Confirmed: true}
	skills := skillsAt(map[string]string{"library:review": "rev-1"})
	_, _, err = r.s.LaunchTemplate(r.p.UserID, template.ID, launch, skills)
	wantSaid(t, err, want)
	if rows, err := r.st.GafferOutcomesFor(r.p.UserID); err != nil || len(rows) != 2 {
		t.Fatalf("%d outcomes saved, %v", len(rows), err)
	}
	launch.Yolo = false
	if _, _, err = r.s.LaunchTemplate(r.p.UserID, template.ID, launch, skills); err != nil {
		t.Fatal(err)
	}
}

// A run is put on YOLO only where its project allows it, and is always taken off. One on YOLO already may still have
// its merges confirmed.
func TestARunIsPutOnYoloOnlyWhereItsProjectAllowsIt(t *testing.T) {
	r := outcomeFixture(t)
	r.noYolo(t, r.project.ID, true)
	r.s.goalCancel = func() {} // counts as ready, with no supervisor
	o, err := r.s.CreateOutcome(r.p.UserID, pipelineInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = switchYolo(t, r, o.ID, true)
	wantSaid(t, err, "billing does not allow YOLO. Nothing was changed.")
	if now := mustOutcome(t, r, o.ID); now.Yolo || now.Revision != o.Revision {
		t.Fatalf("yolo %v at revision %d", now.Yolo, now.Revision)
	}
	r.noYolo(t, r.project.ID, false)
	if _, _, err = switchYolo(t, r, o.ID, true); err != nil {
		t.Fatal(err)
	}
	r.noYolo(t, r.project.ID, true)
	if got, _, err := r.s.SetOutcomeYolo(context.Background(), r.p.UserID, o.ID, mustOutcome(t, r, o.ID).Revision, true, true); err != nil || !MergesByItself(got, got.Sessions[0]) {
		t.Fatalf("its merges confirmed: %v", err)
	}
	r.unreadableProjects(t)
	if got, _, err := switchYolo(t, r, o.ID, false); err != nil || got.Yolo {
		t.Fatalf("taken off: %v", err)
	}
	_, _, err = switchYolo(t, r, o.ID, true)
	wantSaid(t, err, "reet could not read whether this project allows YOLO, so nothing was changed. Try again.")
}

// The agent in control is not let ask for YOLO there, and a request made before is only declined.
func TestAnAgentAsksForYoloOnlyWhereTheProjectAllowsIt(t *testing.T) {
	r := outcomeFixture(t)
	r.s.goalCancel = func() {}
	o, err := r.s.CreateOutcome(r.p.UserID, pipelineInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	r.change(t, o.ID, func(o *store.GafferOutcome) { o.ControllerID = 7 })
	if o, err = r.s.RequestOutcomeApproval(r.p.UserID, o.ID, 7, "yolo", "It stops at every command."); err != nil || o.ApprovalAsk == nil {
		t.Fatal(err)
	}
	r.noYolo(t, r.project.ID, true)
	for _, reason := range []string{"It stops at every command.", "It still stops."} {
		_, err = r.s.RequestOutcomeApproval(r.p.UserID, o.ID, 7, "yolo", reason)
		wantSaid(t, err, "billing does not allow YOLO. Nothing was asked.")
	}
	_, err = r.s.RequestOutcomeApproval(r.p.UserID, o.ID, 8, "yolo", "Mine.")
	wantSaid(t, err, "Only the agent controlling this outcome can ask for its approval. Nothing was asked.")
	_, _, err = r.s.AnswerOutcomeApproval(context.Background(), r.p.UserID, o.ID, o.Revision, true)
	wantSaid(t, err, "billing does not allow YOLO. Nothing was changed.")
	if o, _, err = r.s.AnswerOutcomeApproval(context.Background(), r.p.UserID, o.ID, o.Revision, false); err != nil || o.ApprovalAsk != nil || o.Yolo {
		t.Fatalf("declined: %v %+v", err, o.ApprovalAsk)
	}
	r.unreadableProjects(t)
	_, err = r.s.RequestOutcomeApproval(r.p.UserID, o.ID, 7, "yolo", "Again.")
	wantSaid(t, err, "reet could not read whether this project allows YOLO, so nothing was asked. Try again.")
}

// Following a run on YOLO puts a stage on it as much as YOLO of its own does. A change that puts none on it goes ahead,
// even while the setting cannot be read.
func TestAStageIsPutOnYoloOnlyWhereItsProjectAllowsIt(t *testing.T) {
	r := outcomeFixture(t)
	r.s.goalCancel = func() {}
	in := pipelineInput(r, false)
	in.Yolo = true
	o, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	mode := func(at int, mode string) error {
		_, _, err := setStageMode(t, r, o.ID, "a", at, mode)
		return err
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(mode(0, "ask"))
	r.noYolo(t, r.project.ID, true)
	for _, to := range []string{"yolo", ""} {
		wantSaid(t, mode(0, to), "billing does not allow YOLO. Nothing was changed.")
		if got := mustOutcome(t, r, o.ID).Sessions[0].Stages[0].Mode; got != "ask" {
			t.Fatalf("the refused stage is on %q", got)
		}
	}
	must(mode(1, "ask"))
	must(mode(2, "yolo")) // on YOLO by the run already
	r.unreadableProjects(t)
	wantSaid(t, mode(0, ""), "reet could not read whether this project allows YOLO, so nothing was changed. Try again.")
	_, _, err = switchYolo(t, r, o.ID, false)
	must(err)
	must(mode(2, "")) // off YOLO, by following a run that asks
	must(mode(0, ""))
}

func TestNoPipelineJoinsARunOnYoloWhereItsProjectForbidsIt(t *testing.T) {
	r := outcomeFixture(t)
	r.s.goalCancel = func() {}
	in := r.in
	in.Yolo = true
	o, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	r.noYolo(t, r.project.ID, true)
	add := AddPipelinesInput{Confirmed: true, Sessions: []OutcomeSession{{Title: "Export history", Prompt: "Add an export history page."}}}
	_, err = r.s.AddPipelines(r.p.UserID, o.ID, add)
	wantSaid(t, err, "billing does not allow YOLO, and this run is on it. Put the run on Ask me, then add them.")
	if _, _, err = switchYolo(t, r, o.ID, false); err != nil {
		t.Fatal(err)
	}
	if o, err = r.s.AddPipelines(r.p.UserID, o.ID, add); err != nil || len(o.Sessions) != 3 {
		t.Fatalf("on Ask me: %v, %d pipelines", err, len(o.Sessions))
	}
}

// The setting turned on while a stage works leaves that stage alone. The next is not started, what is done stays done,
// and on Ask me it is tried again.
func TestTheNextStageIsNotStartedOnYoloWhereItsProjectForbidsIt(t *testing.T) {
	r := outcomeFixture(t)
	o, code := yoloRun(t, r)
	r.noYolo(t, r.project.ID, true)
	if !r.s.sessionRunning(r.p.UserID, code.SessionID) {
		t.Fatal("the running stage was ended")
	}
	r.s.stageHandedOver(r.p.UserID, code.ConversationID, "The endpoint is written.", "gaffer")
	p := r.piece(t, o.ID, stopped)
	if p.State != "unfollowed" || p.Note != "The review stage was not started: billing does not allow YOLO. Set this stage to Ask me, then try again." {
		t.Fatalf("%s %q", p.State, p.Note)
	}
	if done := p.Stages[0]; done.State != "done" || done.Summary != "The endpoint is written." || p.UnsureRequest != "" {
		t.Fatalf("the finished stage: %+v", done)
	}
	r.startsNothingMore(t, 1)
	if _, _, err := setStageMode(t, r, o.ID, "a", 1, "ask"); err != nil {
		t.Fatal(err)
	}
	r.retry(t, o.ID)
	r.piece(t, o.ID, func(p store.GafferOutcomeSession) bool { return p.Stage == 1 && isFollowed(p) })
	if asked := r.starter.asked(); len(asked) != 2 || asked[1].Yolo {
		t.Fatalf("tried again: %+v", asked)
	}
}

// A first stage, and a pipeline with none, each say how to go on.
func TestAFirstSessionIsNotStartedOnYoloWhereItsProjectForbidsIt(t *testing.T) {
	r := outcomeFixture(t)
	r.s.goalCancel = func() {}
	staged := pipelineInput(r, false)
	for want, in := range map[string]OutcomeInput{
		"Not started: billing does not allow YOLO. Set this stage to Ask me, then try again.": staged,
		"Not started: billing does not allow YOLO. Put this run on Ask me, then try again.":   r.in,
	} {
		r.noYolo(t, r.project.ID, false)
		in.Yolo = true
		o, err := r.s.CreateOutcome(r.p.UserID, in)
		if err != nil {
			t.Fatal(err)
		}
		r.noYolo(t, r.project.ID, true)
		if !r.s.runOutcomeSession(t.Context(), o, o.Sessions[0]) {
			t.Fatal("left for the next start")
		}
		if p := mustOutcome(t, r, o.ID).Sessions[0]; p.State != "failed" || p.Note != want {
			t.Fatalf("%s %q, want %q", p.State, p.Note, want)
		}
	}
	r.noYolo(t, r.project.ID, false)
	staged.Yolo = true
	o, err := r.s.CreateOutcome(r.p.UserID, staged)
	if err != nil {
		t.Fatal(err)
	}
	r.unreadableProjects(t)
	r.s.runOutcomeSession(t.Context(), o, o.Sessions[0])
	if p := mustOutcome(t, r, o.ID).Sessions[0]; p.State != "failed" || p.Note != "Not started: reet could not read whether this project allows YOLO, so nothing was started. Try again." {
		t.Fatalf("unread: %s %q", p.State, p.Note)
	}
	if n := len(r.starter.asked()); n != 0 {
		t.Fatalf("%d launches", n)
	}
}

// A merge stage that starts no agent runs nothing on YOLO, so the setting changes nothing about it: it waits for its
// approval, and a merge GitHub already has is taken as done. Only one that would start an agent is refused, and its
// approval is taken back.
func TestTheMergeGatesComeBeforeTheProjectsYoloSetting(t *testing.T) {
	for _, merged := range []bool{false, true} {
		t.Run(map[bool]string{false: "to merge", true: "merged already"}[merged], func(t *testing.T) {
			r := outcomeFixture(t)
			o, code := yoloRun(t, r, OutcomeStageInput{Kind: "code", Tool: "opencode"}, OutcomeStageInput{Kind: "merge", Tool: "opencode"})
			r.noYolo(t, r.project.ID, true)
			r.s.stageHandedOver(r.p.UserID, code.ConversationID, "Done.", "gaffer")
			if p := r.mergeWaits(t, o.ID, 1); p.Note != mergeWaitNote(p) {
				t.Fatalf("waiting: %q", p.Note)
			}
			if merged {
				r.setWork(func(_ string, github bool) (terminalproto.InspectResult, error) {
					got := terminalproto.InspectResult{Repo: true, Branch: "reet/export", Remote: "acme/billing", Head: fixedHead}
					if github {
						got.Pull = &terminalproto.InspectPull{Number: 7, URL: "https://github.com/acme/billing/pull/7", State: "MERGED", MergedAt: time.Now().UnixMilli(), HeadOID: fixedHead}
					}
					return got, nil
				})
				r.change(t, o.ID, func(o *store.GafferOutcome) { o.Sessions[0].PullNumber = 7 })
			}
			r.approveMerge(t, o.ID)
			p := r.piece(t, o.ID, func(p store.GafferOutcomeSession) bool { return stopped(p) || p.State == "done" })
			r.startsNothingMore(t, 1)
			if merged {
				if p.State != "done" || p.Stages[1].ClosedBy != "github" {
					t.Fatalf("%s %q", p.State, p.Note)
				}
				return
			}
			if p.State != "unfollowed" || p.MergeApproved || p.Note != "The merge stage was not started: billing does not allow YOLO. Set this stage to Ask me, then try again." {
				t.Fatalf("%s %q, approved %v", p.State, p.Note, p.MergeApproved)
			}
			if _, _, err := setStageMode(t, r, o.ID, "a", 1, "ask"); err != nil {
				t.Fatal(err)
			}
			r.retry(t, o.ID)
			r.mergeWaits(t, o.ID, 1)
			r.approveMerge(t, o.ID)
			r.piece(t, o.ID, func(p store.GafferOutcomeSession) bool { return p.Stage == 1 && isFollowed(p) })
		})
	}
}

// Taken off YOLO while GitHub is asked about the pull request, the merge starts on Ask me and keeps its approval.
func TestAMergeTakenOffYoloWhileItIsCheckedStartsOnAskMe(t *testing.T) {
	r := outcomeFixture(t)
	o, code := yoloRun(t, r, OutcomeStageInput{Kind: "code", Tool: "opencode"}, OutcomeStageInput{Kind: "merge", Tool: "opencode"})
	r.noYolo(t, r.project.ID, true)
	r.s.stageHandedOver(r.p.UserID, code.ConversationID, "Done.", "gaffer")
	r.mergeWaits(t, o.ID, 1)
	r.change(t, o.ID, func(o *store.GafferOutcome) { o.Sessions[0].PullNumber = 7 })
	var off sync.Once
	var err error
	r.setWork(func(_ string, github bool) (terminalproto.InspectResult, error) {
		if github && mustOutcome(t, r, o.ID).Sessions[0].MergeApproved {
			off.Do(func() { _, _, err = switchYolo(t, r, o.ID, false) })
		}
		return baseWork(github, mergedPullResult(fixedHead, "OPEN", 0)), nil
	})
	r.approveMerge(t, o.ID)
	p := r.piece(t, o.ID, func(p store.GafferOutcomeSession) bool { return stopped(p) || p.Stage == 1 && isFollowed(p) })
	if asked := r.starter.asked(); err != nil || stopped(p) || !p.MergeApproved || len(asked) != 2 || asked[1].Yolo {
		t.Fatalf("%s %q, approved %v, %d launches, %v", p.State, p.Note, p.MergeApproved, len(asked), err)
	}
}

// What the verify stage finds is recorded and sent back all the same. The stage it goes back to is not started.
func TestAnAutomaticSendBackIsRecordedWhereYoloIsForbiddenSince(t *testing.T) {
	r := outcomeFixture(t)
	verdictModel(r, func() string {
		return `[{"criterion":1,"verdict":"passed","note":"Opened export.csv."},{"criterion":2,"verdict":"needs_work","note":"Refunds show three decimal places."}]`
	})
	r.s.StartGoalSupervisor()
	in := verifyInput(r)
	in.Yolo = true
	o, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	driveStages(t, r, o.ID, func(p store.GafferOutcomeSession) bool { return p.Stage == 1 && isFollowed(p) })
	r.noYolo(t, r.project.ID, true)
	p := driveStages(t, r, o.ID, func(p store.GafferOutcomeSession) bool {
		return stopped(p) || p.State == "delivery_review" && p.Note != "" && strings.Contains(p.Note, "needing work")
	})
	if p.State != "failed" || p.Stage != 0 || p.Note != "Not started: billing does not allow YOLO. Set this stage to Ask me, then try again." {
		t.Fatalf("%s at stage %d: %q", p.State, p.Stage, p.Note)
	}
	if p.VerifyRounds != 1 || len(p.Deliveries) != 1 || p.Deliveries[0].Decision != "send_back" {
		t.Fatalf("round %d, %+v", p.VerifyRounds, p.Deliveries)
	}
	r.startsNothingMore(t, 2)
}

// A project saved inside the outcome's own counts too: its folder goes into the microVM with the rest. The same
// repository saved elsewhere on the machine does not.
func TestNoMicroVMIsMadeForWorkThatMayNotRunOnYolo(t *testing.T) {
	for _, tc := range []struct{ name, dir, refused string }{
		{"its own project", "", "hub"},
		{"a project inside it", "/work/hub/secret", "secret"},
		{"the same repository elsewhere", "/work/other", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := outcomeFixture(t)
			vms := &vmsFake{known: true, free: 5}
			r.s.SetPipelineVMs(vms)
			r.s.goalCancel = func() {}
			hub, err := r.st.CreateFolderProjectFor(r.p.UserID, store.FolderProject{Host: r.project.Host, Dir: "/work/hub", Name: "hub", IsRepo: true, Origin: "acme/hub"})
			if err != nil {
				t.Fatal(err)
			}
			held := hub
			if tc.dir != "" {
				if held, err = r.st.CreateFolderProjectFor(r.p.UserID, store.FolderProject{Host: r.project.Host, Dir: tc.dir, Name: filepath.Base(tc.dir), IsRepo: true, Origin: "acme/hub"}); err != nil {
					t.Fatal(err)
				}
			}
			in := pipelineInput(r, false)
			in.ProjectID, in.Yolo, in.EachInVM = hub.ID, true, true
			o, err := r.s.CreateOutcome(r.p.UserID, in)
			if err != nil {
				t.Fatal(err)
			}
			r.noYolo(t, held.ID, true)
			if _, err = r.s.DryRunOutcome(r.p.UserID, in); (err != nil) != (tc.refused != "") {
				t.Fatalf("planned with the setting on: %v", err)
			}
			r.s.runOutcomeSession(t.Context(), o, o.Sessions[0])
			p := mustOutcome(t, r, o.ID).Sessions[0]
			if tc.refused == "" {
				if vms.made != 1 {
					t.Fatalf("%d microVMs made: %s %q", vms.made, p.State, p.Note)
				}
				return
			}
			if want := "Not started: " + tc.refused + " does not allow YOLO. Set this stage to Ask me, then try again."; vms.made != 0 || p.VM != nil || p.State != "failed" || p.Note != want {
				t.Fatalf("%d microVMs made: %s %q", vms.made, p.State, p.Note)
			}
			if len(r.starter.asked()) != 0 {
				t.Fatal("a session was asked for")
			}
		})
	}
}

// What the machine was asked for before the setting came on is taken up, not refused.
func TestALaunchInFlightIsTakenUpWhereYoloIsForbiddenSince(t *testing.T) {
	r := outcomeFixture(t)
	in := pipelineInput(r, false)
	in.Yolo = true
	r.starter.unanswered = "Export API · code"
	r.s.StartGoalSupervisor()
	o, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	if p := r.piece(t, o.ID, stopped); !Uncertain(p) {
		t.Fatalf("the launch was answered: %+v", p)
	}
	r.noYolo(t, r.project.ID, true)
	r.retry(t, o.ID)
	r.piece(t, o.ID, isFollowed)
	if r.starter.sessions() != 1 {
		t.Fatalf("%d sessions", r.starter.sessions())
	}
}

// A launch recorded before a stop and never sent is no launch in flight. The project moved since, so the folder the
// pipeline works in says nothing: the outcome's own project does.
func TestALaunchNeverSentIsJudgedAgain(t *testing.T) {
	r := outcomeFixture(t)
	r.s.goalCancel = func() {}
	in := pipelineInput(r, false)
	in.Yolo = true
	o, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	o = r.change(t, o.ID, func(o *store.GafferOutcome) {
		p := &o.Sessions[0]
		p.Stages[0].State, p.Stage, p.State = "done", 1, "starting"
		p.WorkDir, p.UnsureRequest = "/home/dev/.reet/worktrees/billing/billing/run", p.Stages[1].RequestID
	})
	p, err := r.st.FolderProjectFor(r.p.UserID, r.project.ID)
	if err != nil {
		t.Fatal(err)
	}
	p.Dir, p.NoYolo = "/srv/billing", true
	if _, err = r.st.UpdateFolderProjectFor(r.p.UserID, p, p.Version); err != nil {
		t.Fatal(err)
	}
	r.s.runOutcomeSession(t.Context(), o, o.Sessions[0])
	if row := mustOutcome(t, r, o.ID).Sessions[0]; row.State != "unfollowed" || row.UnsureRequest != "" || !strings.Contains(row.Note, "billing does not allow YOLO") {
		t.Fatalf("%s %q", row.State, row.Note)
	}
	if len(r.starter.asked()) != 0 {
		t.Fatal("it was sent")
	}
}

// Running a stage again ends the session it has. That is refused first, so the session is left as it is.
func TestAStageIsNotEndedToStartAgainOnYoloWhereItsProjectForbidsIt(t *testing.T) {
	const want = "billing does not allow YOLO, and this stage would start again on it. Nothing was changed. Set the stage to Ask me first."
	ways := map[string]func(r *outcomeRig, o store.GafferOutcome, p store.GafferOutcomeSession) error{
		"restart": func(r *outcomeRig, o store.GafferOutcome, p store.GafferOutcomeSession) error {
			_, err := r.s.RestartPipelineStage(r.p.UserID, o.ID, p.Key, p.SessionID, o.Revision)
			return err
		},
		"send back": func(r *outcomeRig, o store.GafferOutcome, p store.GafferOutcomeSession) error {
			_, err := r.s.SendPipelineBack(r.p.UserID, o.ID, p.Key, "code", "Add the tests.")
			return err
		},
		"send back by MCP": func(r *outcomeRig, o store.GafferOutcome, p store.GafferOutcomeSession) error {
			_, err := r.s.SendPipelineBackByMCP(r.p.UserID, o.ID, p.Key, "code", "Add the tests.")
			return err
		},
	}
	for name, again := range ways {
		t.Run(name, func(t *testing.T) {
			r := outcomeFixture(t)
			o, code := yoloRun(t, r)
			r.needsThePerson(t, code.ConversationID)
			r.noYolo(t, r.project.ID, true)
			wantSaid(t, again(r, o, code), want)
			now := mustOutcome(t, r, o.ID)
			if now.Revision != o.Revision || !r.s.sessionRunning(r.p.UserID, code.SessionID) || len(r.starter.closed()) != 0 {
				t.Fatalf("changed all the same: %+v, ended %v", now.Sessions[0], r.starter.closed())
			}
			if g, err := r.st.GafferGoalFor(r.p.UserID, code.ConversationID); err != nil || g.State != "needs_user" {
				t.Fatalf("its goal: %s %v", g.State, err)
			}
			o, _, err := setStageMode(t, r, o.ID, code.Key, 0, "ask")
			if err != nil {
				t.Fatal(err)
			}
			if err = again(r, o, code); err != nil {
				t.Fatal(err)
			}
			r.piece(t, o.ID, func(p store.GafferOutcomeSession) bool { return isFollowed(p) && p.SessionID != code.SessionID })
			if asked := r.starter.asked(); len(asked) != 2 || asked[1].Yolo {
				t.Fatalf("started again: %+v", asked)
			}
		})
	}
}

// Only the stage that is done again counts: the one in hand may be on YOLO still, and a delivery is sent back likewise.
func TestSendingBackIsJudgedByTheStageDoneAgain(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	in := deliveryInput(r, false)
	in.Yolo = true
	o, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	toReview(t, r, o.ID)
	r.noYolo(t, r.project.ID, true)
	back := func(n byte) error {
		in := decisionFor(r.review(t, o.ID), "send_back", n)
		in.Notes, in.Stage = "Add the tests.", "code"
		_, _, _, _, err := r.s.DecideDelivery(context.Background(), r.p.UserID, o.ID, "a", in)
		return err
	}
	wantSaid(t, back(1), "billing does not allow YOLO, and this stage would start again on it. Nothing was changed. Set the stage to Ask me first.")
	if p := mustOutcome(t, r, o.ID).Sessions[0]; p.State != "delivery_review" || len(p.Deliveries) != 0 {
		t.Fatalf("%s, %d decisions", p.State, len(p.Deliveries))
	}
	if _, _, err := setStageMode(t, r, o.ID, "a", 0, "ask"); err != nil {
		t.Fatal(err)
	}
	if err := back(2); err != nil {
		t.Fatal(err)
	}
	r.piece(t, o.ID, func(p store.GafferOutcomeSession) bool { return p.Stage == 0 && isFollowed(p) })
}

// A worker out of its plan is not replaced on YOLO there, by the person or by itself, and its session stays open.
func TestAWorkerIsNotSwitchedOnYoloWhereItsProjectForbidsIt(t *testing.T) {
	r := outcomeFixture(t)
	in := pipelineInput(r, false)
	in.Yolo, in.Automation = true, true
	in.Sessions[0].Stages[0].Backup = &store.GafferStageAgent{Tool: "opencode", Model: "other/coder"}
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	code := r.piece(t, created.ID, isFollowed)
	o := r.settle(t, created.ID)
	r.noYolo(t, r.project.ID, true)
	if err = r.st.AppendTerminalChatEventFor(r.p.UserID, code.SessionID, 1, time.Now().UnixMilli(), []byte(`{"kind":"status","state":"error","detail":"Free usage limit reached. Free models work in OpenCode."}`)); err != nil {
		t.Fatal(err)
	}
	r.needsThePerson(t, code.ConversationID)
	r.s.rebalanceStopped(t.Context())
	_, err = r.s.RecoverPipelineWorker(r.p.UserID, o.ID, code.Key, code.SessionID, o.Revision, nil)
	wantSaid(t, err, "billing does not allow YOLO, and this stage would start again on it. Nothing was changed. Set the stage to Ask me first.")
	if now := mustOutcome(t, r, o.ID); now.Revision != o.Revision || !r.s.sessionRunning(r.p.UserID, code.SessionID) {
		t.Fatalf("changed all the same: %+v", now.Sessions[0])
	}
	// Allowed again, the switch goes by itself.
	r.noYolo(t, r.project.ID, false)
	r.s.rebalanceStopped(t.Context())
	r.piece(t, o.ID, func(p store.GafferOutcomeSession) bool { return isFollowed(p) && p.SessionID != code.SessionID })
}

// So it is for a stage whose agent stopped with its plan running low.
func TestAStoppedStageIsNotRunAgainOnItsBackupOnYoloWhereItsProjectForbidsIt(t *testing.T) {
	r := outcomeFixture(t)
	now := time.Now()
	r.plans(t, now, planAccount("opencode", now, window("week", 30, ""), window("week", 40, "cheap")))
	o, code := yoloRun(t, r, OutcomeStageInput{Kind: "code", Tool: "opencode", Model: "cheap/coder", Backup: &store.GafferStageAgent{Tool: "opencode", Model: "other/coder"}})
	r.plans(t, now, planAccount("opencode", now, window("week", 30, ""), window("week", 97, "cheap")))
	if err := r.st.AppendTerminalChatEventFor(r.p.UserID, code.SessionID, 1, now.UnixMilli(), []byte(`{"kind":"status","state":"error","detail":"The agent stopped."}`)); err != nil {
		t.Fatal(err)
	}
	r.needsThePerson(t, code.ConversationID)
	r.noYolo(t, r.project.ID, true)
	r.s.rebalanceStopped(t.Context())
	if row := mustOutcome(t, r, o.ID); row.Revision != o.Revision || !r.s.sessionRunning(r.p.UserID, code.SessionID) {
		t.Fatalf("changed all the same: %+v", row.Sessions[0])
	}
	r.noYolo(t, r.project.ID, false)
	r.s.rebalanceStopped(t.Context())
	r.piece(t, o.ID, func(p store.GafferOutcomeSession) bool { return isFollowed(p) && p.SessionID != code.SessionID })
}

// Once a pipeline has its microVM, where that came from counts, as it does for the session asked for there. So does the
// outcome's own project, for a microVM older than the record of where it came from.
func TestAPipelineInItsMicroVMIsJudgedByWhereThatCameFrom(t *testing.T) {
	r := outcomeFixture(t)
	r.s.goalCancel = func() {}
	uid, soon := r.p.UserID, time.Now().Add(time.Minute).UnixMilli()
	enrol := func(code string, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		_, a, _, _, err := r.st.EnrolWithCode(code, "studio", "test", "", "")
		if err != nil {
			t.Fatal(err)
		}
		return a.ID
	}
	host := enrol("host", r.st.CreateEnrolCode(uid, "host", soon, 8))
	project := func(p store.FolderProject) store.FolderProject {
		t.Helper()
		p.Host = host
		p, err := r.st.CreateFolderProjectFor(uid, p)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	hub := project(store.FolderProject{Dir: "/work/hub", Name: "hub", IsRepo: true})
	secret := project(store.FolderProject{Dir: "/work/hub/secret", Name: "secret"})
	vm := func(name, project string) string {
		if err := r.st.VMMaking(uid, host, name, project, ""); err != nil {
			t.Fatal(err)
		}
		_, err := r.st.CreateVMEnrolCode(uid, host, name, name, soon, 8)
		return enrol(name, err)
	}
	recorded, older := vm("vm-1", hub.ID), vm("vm-2", "")
	for _, tc := range []struct {
		vm   string
		held store.FolderProject
	}{{recorded, secret}, {older, hub}} {
		in := pipelineInput(r, false)
		in.ProjectID, in.Yolo = hub.ID, true
		o, err := r.s.CreateOutcome(uid, in)
		if err != nil {
			t.Fatal(err)
		}
		o = r.change(t, o.ID, func(o *store.GafferOutcome) {
			p := &o.Sessions[0]
			o.EachInVM, p.Stages[0].State, p.Stage, p.State, p.WorkDir = true, "done", 1, "starting", "/home/ubuntu/hub"
			p.VM = &store.GafferPipelineVM{Host: host, AgentID: tc.vm, Name: "vm", Dir: p.WorkDir, State: "ready"}
		})
		r.noYolo(t, tc.held.ID, true)
		r.s.runOutcomeSession(t.Context(), o, o.Sessions[0])
		if p := mustOutcome(t, r, o.ID).Sessions[0]; p.State != "unfollowed" || !strings.Contains(p.Note, tc.held.Name+" does not allow YOLO") || len(r.starter.asked()) != 0 {
			t.Errorf("%s: %s %q", tc.held.Name, p.State, p.Note)
		}
		r.noYolo(t, tc.held.ID, false)
	}
}

// allowYolo saves the Allow YOLO setting.
func (r *outcomeRig) allowYolo(t *testing.T, v string) {
	t.Helper()
	if err := r.st.SetSetting("terminal_allow_yolo", v); err != nil {
		t.Fatal(err)
	}
}

// unreadSetting makes only the Allow YOLO setting unreadable, until the answer is called.
func (r *outcomeRig) unreadSetting(t *testing.T) (readable func()) {
	t.Helper()
	exec := func(statements string) {
		t.Helper()
		db, err := sql.Open("sqlite", "file:"+filepath.Join(r.st.Dir(), "reet.db")+"?_pragma=busy_timeout(5000)")
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		if _, err = db.Exec(statements); err != nil {
			t.Fatal(err)
		}
	}
	exec(`BEGIN IMMEDIATE; ALTER TABLE settings RENAME TO settings_away;
		CREATE VIEW settings AS SELECT key, CASE key WHEN 'terminal_allow_yolo' THEN NULL ELSE value END AS value FROM settings_away; COMMIT`)
	return func() {
		t.Helper()
		exec(`BEGIN IMMEDIATE; DROP VIEW settings; ALTER TABLE settings_away RENAME TO settings; COMMIT`)
	}
}

// Allow YOLO turned off in Settings while a stage works is as No YOLO in the project: that stage finishes, the next is
// not even asked for, and it goes on once it is on Ask me.
func TestTheNextStageIsNotStartedOnYoloOnceSettingsForbidsIt(t *testing.T) {
	r := outcomeFixture(t)
	o, code := yoloRun(t, r)
	r.allowYolo(t, "0")
	if !r.s.sessionRunning(r.p.UserID, code.SessionID) {
		t.Fatal("the running stage was ended")
	}
	r.s.stageHandedOver(r.p.UserID, code.ConversationID, "The endpoint is written.", "gaffer")
	const want = "The review stage was not started: YOLO is turned off in Settings. Set this stage to Ask me, then try again."
	refused := func() {
		t.Helper()
		if p := r.piece(t, o.ID, stopped); p.State != "unfollowed" || p.Note != want || p.UnsureRequest != "" || p.Stages[0].State != "done" {
			t.Fatalf("%s %q", p.State, p.Note)
		}
		r.startsNothingMore(t, 1)
	}
	refused()
	r.retry(t, o.ID)
	refused()
	if _, _, err := setStageMode(t, r, o.ID, "a", 1, "ask"); err != nil {
		t.Fatal(err)
	}
	r.retry(t, o.ID)
	r.piece(t, o.ID, func(p store.GafferOutcomeSession) bool { return p.Stage == 1 && isFollowed(p) })
	if asked := r.starter.asked(); len(asked) != 2 || asked[1].Yolo {
		t.Fatalf("tried again: %+v", asked)
	}
}

func TestNoMicroVMIsMadeOnceSettingsForbidsYolo(t *testing.T) {
	r := outcomeFixture(t)
	vms := &vmsFake{known: true, free: 5}
	r.s.SetPipelineVMs(vms)
	r.s.goalCancel = func() {}
	hub, err := r.st.CreateFolderProjectFor(r.p.UserID, store.FolderProject{Host: r.project.Host, Dir: "/work/hub", Name: "hub", IsRepo: true, Origin: "acme/hub"})
	if err != nil {
		t.Fatal(err)
	}
	in := pipelineInput(r, false)
	in.ProjectID, in.Yolo, in.EachInVM = hub.ID, true, true
	o, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	r.allowYolo(t, "0")
	_, err = r.s.DryRunOutcome(r.p.UserID, in)
	wantSaid(t, err, "YOLO is turned off in Settings. Choose Ask me under Approvals.")
	r.s.runOutcomeSession(t.Context(), o, o.Sessions[0])
	p := mustOutcome(t, r, o.ID).Sessions[0]
	if vms.made != 0 || p.VM != nil || p.State != "failed" || p.Note != "Not started: YOLO is turned off in Settings. Set this stage to Ask me, then try again." || len(r.starter.asked()) != 0 {
		t.Fatalf("%d microVMs made: %s %q", vms.made, p.State, p.Note)
	}
}

// What would end a session to start again, add work or put a stage on YOLO is refused before it changes anything. A
// project that forbids YOLO too is named first, as it was.
func TestNothingIsChangedToRunOnYoloOnceSettingsForbidsIt(t *testing.T) {
	r := outcomeFixture(t)
	o, code := yoloRun(t, r)
	r.needsThePerson(t, code.ConversationID)
	o, _, err := setStageMode(t, r, o.ID, "a", 1, "ask")
	if err != nil {
		t.Fatal(err)
	}
	add := AddPipelinesInput{Confirmed: true, Sessions: []OutcomeSession{{Title: "Export history", Prompt: "Add an export history page."}}}
	r.allowYolo(t, "0")
	for _, tc := range []struct {
		noYolo bool
		who    string
	}{{false, "YOLO is turned off in Settings"}, {true, "billing does not allow YOLO"}} {
		r.noYolo(t, r.project.ID, tc.noYolo)
		_, err = r.s.RestartPipelineStage(r.p.UserID, o.ID, code.Key, code.SessionID, o.Revision)
		wantSaid(t, err, tc.who+", and this stage would start again on it. Nothing was changed. Set the stage to Ask me first.")
		_, err = r.s.AddPipelines(r.p.UserID, o.ID, add)
		wantSaid(t, err, tc.who+", and this run is on it. Put the run on Ask me, then add them.")
		_, _, err = setStageMode(t, r, o.ID, "a", 1, "")
		wantSaid(t, err, tc.who+". Nothing was changed.")
	}
	if now := mustOutcome(t, r, o.ID); now.Revision != o.Revision || !r.s.sessionRunning(r.p.UserID, code.SessionID) || len(r.starter.closed()) != 0 {
		t.Fatalf("changed all the same: %+v, ended %v", now.Sessions[0], r.starter.closed())
	}
}

// A setting that could not be read is never taken for off, and never keeps work on YOLO.
func TestYoloIsTurnedOffWhileTheSettingCannotBeRead(t *testing.T) {
	r := outcomeFixture(t)
	o, code := yoloRun(t, r)
	r.needsThePerson(t, code.ConversationID)
	o = r.settle(t, o.ID)
	r.unreadSetting(t)
	_, err := r.s.RestartPipelineStage(r.p.UserID, o.ID, code.Key, code.SessionID, o.Revision)
	wantSaid(t, err, "reet could not read whether Settings allows YOLO, so nothing was changed. Try again.")
	for _, step := range []func() error{
		func() error { _, _, err := setStageMode(t, r, o.ID, "a", 1, "ask"); return err },
		func() error { _, _, err := switchYolo(t, r, o.ID, false); return err },
		func() error { _, _, err := setStageMode(t, r, o.ID, "a", 1, ""); return err },
	} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
}

// A pipeline in line is asked about when its turn comes, not while it waits: a setting off for a moment, or one failed
// read, stops nothing.
func TestAPipelineInLineIsAskedAboutYoloAtItsTurn(t *testing.T) {
	line := func(t *testing.T) (*outcomeRig, store.GafferOutcomeSession, store.GafferOutcome) {
		r := outcomeFixture(t)
		r.atOnce(t, 1)
		r.s.StartGoalSupervisor()
		first := r.at(t, r.one(t, "First").ID, 0, isFollowed)
		r.in.Yolo = true
		second := r.one(t, "Second")
		r.at(t, second.ID, 0, hasNoTurn)
		return r, first, second
	}
	// Its controller looks again every 10 ms here, so it looks many times.
	stillWaits := func(t *testing.T, r *outcomeRig, id string) {
		t.Helper()
		for range 20 {
			time.Sleep(10 * time.Millisecond)
			if p := mustOutcome(t, r, id).Sessions[0]; !hasNoTurn(p) {
				t.Fatalf("no longer in line: %s %q", p.State, p.Note)
			}
		}
	}
	t.Run("off for a moment", func(t *testing.T) {
		r, first, second := line(t)
		r.allowYolo(t, "0")
		stillWaits(t, r, second.ID)
		r.allowYolo(t, "1")
		r.needsThePerson(t, first.ConversationID)
		r.at(t, second.ID, 0, isFollowed)
		if asked := r.starter.asked(); len(asked) != 2 || !asked[1].Yolo {
			t.Fatalf("started %+v", asked)
		}
	})
	t.Run("off at its turn", func(t *testing.T) {
		r, first, second := line(t)
		r.allowYolo(t, "0")
		stillWaits(t, r, second.ID)
		r.needsThePerson(t, first.ConversationID)
		if p := r.at(t, second.ID, 0, stopped); p.Note != "Not started: YOLO is turned off in Settings. Put this run on Ask me, then try again." {
			t.Fatalf("%s %q", p.State, p.Note)
		}
		r.startsNothingMore(t, 1)
		// It gave its place back.
		r.in.Yolo = false
		r.at(t, r.one(t, "Third").ID, 0, isFollowed)
	})
	t.Run("unreadable for a moment", func(t *testing.T) {
		r, first, second := line(t)
		readable := r.unreadSetting(t)
		stillWaits(t, r, second.ID)
		readable()
		r.needsThePerson(t, first.ConversationID)
		r.at(t, second.ID, 0, isFollowed)
	})
}

// So it is for one that waits for a microVM place.
func TestAPipelineWaitingForAMicroVMIsAskedAboutYoloOnceThereIsRoom(t *testing.T) {
	r := outcomeFixture(t)
	vms := &vmsFake{known: true, free: 0}
	r.in.Yolo = true
	o := eachInVM(t, r, vms)
	waits := func(p store.GafferOutcomeSession) bool {
		return strings.Contains(p.Note, "Waiting for a microVM place") && p.Place == ""
	}
	r.at(t, o.ID, 0, waits)
	r.allowYolo(t, "0")
	for range 20 {
		time.Sleep(10 * time.Millisecond)
		if p := mustOutcome(t, r, o.ID).Sessions[0]; stopped(p) {
			t.Fatalf("no longer waits: %s %q", p.State, p.Note)
		}
	}
	vms.mu.Lock()
	vms.free = 1
	vms.mu.Unlock()
	if p := r.at(t, o.ID, 0, stopped); !strings.Contains(p.Note, "YOLO is turned off in Settings") || p.VM != nil {
		t.Fatalf("%s %q, %+v", p.State, p.Note, p.VM)
	}
}

// A worker out of its plan keeps its session while Settings forbids YOLO, and is switched once it is allowed again.
func TestAWorkerIsNotSwitchedOnYoloWhileSettingsForbidsIt(t *testing.T) {
	r := outcomeFixture(t)
	in := pipelineInput(r, false)
	in.Yolo, in.Automation = true, true
	in.Sessions[0].Stages[0].Backup = &store.GafferStageAgent{Tool: "opencode", Model: "other/coder"}
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	code := r.piece(t, created.ID, isFollowed)
	o := r.settle(t, created.ID)
	r.allowYolo(t, "0")
	if err = r.st.AppendTerminalChatEventFor(r.p.UserID, code.SessionID, 1, time.Now().UnixMilli(), []byte(`{"kind":"status","state":"error","detail":"Free usage limit reached. Free models work in OpenCode."}`)); err != nil {
		t.Fatal(err)
	}
	r.needsThePerson(t, code.ConversationID)
	r.s.rebalanceStopped(t.Context())
	if now := mustOutcome(t, r, o.ID); now.Revision != o.Revision || !r.s.sessionRunning(r.p.UserID, code.SessionID) {
		t.Fatalf("changed all the same: %+v", now.Sessions[0])
	}
	r.allowYolo(t, "1")
	r.s.rebalanceStopped(t.Context())
	r.piece(t, o.ID, func(p store.GafferOutcomeSession) bool { return isFollowed(p) && p.SessionID != code.SessionID })
}

// By itself when green takes a merge stage's own Ask me off, which puts it on YOLO where the run is: refused where YOLO
// is not allowed, and nothing is changed. A run on Ask me, or a merge stage that follows the run already, goes ahead.
func TestMergingByItselfPutsNoMergeStageOnYoloWhereItIsForbidden(t *testing.T) {
	r := outcomeFixture(t)
	r.s.goalCancel = func() {}
	in := pipelineInput(r, false)
	in.Yolo = true
	o, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	byItself := func(yoloOK bool) error {
		_, err := r.s.SetPipelineAutoMerge(r.p.UserID, o.ID, "a", true, yoloOK)
		return err
	}
	const then = ", and the merge stage would run on it. Nothing was changed. Put this run on Ask me first."
	r.noYolo(t, r.project.ID, true)
	if err = byItself(true); err != nil {
		t.Fatal("a merge stage that follows the run:", err)
	}
	if _, err = r.s.SetPipelineAutoMerge(r.p.UserID, o.ID, "a", false, false); err != nil {
		t.Fatal(err)
	}
	if _, _, err = setStageMode(t, r, o.ID, "a", 3, "ask"); err != nil {
		t.Fatal(err)
	}
	wantSaid(t, byItself(true), "billing does not allow YOLO"+then)
	r.noYolo(t, r.project.ID, false)
	r.allowYolo(t, "0")
	wantSaid(t, byItself(true), "YOLO is turned off in Settings"+then)
	if p := mustOutcome(t, r, o.ID).Sessions[0]; p.Stages[3].Mode != "ask" || p.AutoMerge || p.YoloMergeOK {
		t.Fatalf("a refused choice changed the pipeline: %+v", p)
	}
	if _, _, err = switchYolo(t, r, o.ID, false); err != nil {
		t.Fatal(err)
	}
	if err = byItself(false); err != nil {
		t.Fatal(err)
	}
	if now := mustOutcome(t, r, o.ID); !MergesByItself(now, now.Sessions[0]) {
		t.Fatalf("%+v", now.Sessions[0])
	}
}
