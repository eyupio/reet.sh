package gaffer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/eyupio/reet.sh/internal/elicore"
	"github.com/eyupio/reet.sh/internal/sealed"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// outcomeStarterFake starts real session rows on one enrolled machine, the
// way the launch path would, and keeps what it was asked for.
type outcomeStarterFake struct {
	t        *testing.T
	st       *store.Store
	agent    string
	gen      int64
	mu       sync.Mutex
	launches []OutcomeLaunch
	ended    []string
	refuse   map[string]string
	hold     chan struct{}
	holdOnly string
	entered  chan struct{}
	once     sync.Once
	// started is what each session was launched with; choice, when set, is
	// what the machine reads back for a session instead of that.
	started map[string]OutcomeLaunch
	choice  func(session string, asked OutcomeLaunch) (SessionChoice, error)
	// late names a title whose first launch starts its session on the
	// machine and then never answers in time.
	late string
	// offline answers every launch as a machine that cannot be reached: the
	// request says nothing about whether an earlier one started anything.
	offline bool
	// unanswered names a title whose first launch reaches the machine, which
	// records it and then never reports the session started.
	unanswered string
	// noFolder leaves out the worktree's folder, as a machine whose report of
	// it was lost with a connection.
	noFolder bool
	// refusal, when set, is the machine's answer to the nth launch (from 0):
	// a non-nil error refuses it and nothing starts.
	refusal func(n int, in OutcomeLaunch) error
	// work, when set, is what the machine says about the folder a pipeline
	// works in; worked counts how often it was asked. Without it the folder
	// is a repository at one fixed commit with no pull request.
	work   func(dir string, github bool) (terminalproto.InspectResult, error)
	worked int
	// required is the named checks the last read asked to have first.
	required []string
	// pull is the pull request number the last GitHub read named.
	pull int
}

// fixedHead is the commit a pipeline's folder is at unless a test says otherwise.
var fixedHead = strings.Repeat("a", 40)

// OutcomeWorkState reads a pipeline folder's Git state, as the machine would.
func (f *outcomeStarterFake) OutcomeWorkState(_ context.Context, _ int64, _, dir string, github bool, required []string, pull int) (terminalproto.InspectResult, error) {
	f.mu.Lock()
	f.worked++
	if github {
		f.required, f.pull = required, pull
	}
	work := f.work
	f.mu.Unlock()
	if work != nil {
		return work(dir, github)
	}
	return terminalproto.InspectResult{Repo: true, Branch: "reet/export", Remote: "acme/billing", Head: fixedHead, Reason: map[bool]string{true: "no_pr"}[github]}, nil
}

// sessions is how many sessions were really started.
func (f *outcomeStarterFake) sessions() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.started)
}

// OutcomeSessionChoice reads back what a session runs. By default the machine
// applied exactly what the launch asked for.
func (f *outcomeStarterFake) OutcomeSessionChoice(_ context.Context, _ int64, session string) (SessionChoice, error) {
	f.mu.Lock()
	asked, choice := f.started[session], f.choice
	f.mu.Unlock()
	if choice != nil {
		return choice(session, asked)
	}
	return SessionChoice{Tool: asked.Tool, Model: asked.Model, Effort: asked.Effort}, nil
}

func (f *outcomeStarterFake) StartOutcomeSession(ctx context.Context, uid int64, in OutcomeLaunch) (string, string, error) {
	f.mu.Lock()
	f.launches = append(f.launches, in)
	hold, refusal, answer, n := f.hold, f.refuse[in.Title], f.refusal, len(f.launches)-1
	f.mu.Unlock()
	if answer != nil {
		if err := answer(n, in); err != nil {
			return "", "", err
		}
	}
	if f.entered != nil {
		f.once.Do(func() { close(f.entered) })
	}
	f.mu.Lock()
	offline := f.offline
	f.mu.Unlock()
	if offline {
		return "", "", LaunchUnknown("That machine is offline.")
	}
	if hold != nil && (f.holdOnly == "" || f.holdOnly == in.Title) {
		select {
		case <-hold:
		case <-ctx.Done():
			// The real starter reports a deadline or a cancel as unknown.
			return "", "", LaunchUnknown("That machine did not answer.")
		}
	}
	if refusal != "" {
		return "", "", errors.New(refusal)
	}
	// The whole launch is recorded, as the real starter does: the store
	// answers a request asked again with anything changed as a conflict.
	create := terminalproto.Create{Title: in.Title, Tool: in.Tool, Model: in.Model, Effort: in.Effort, Provider: in.Provider, Structured: true, Trust: in.Trust, Yolo: in.Yolo, PullLatest: in.PullLatest, Dir: in.Dir, Prompt: OutcomePromptImages(in.Prompt, in.Images), Cols: 100, Rows: 30}
	// The first launch of a project gets a worktree where a machine makes one:
	// under the home folder, by project, repository and run. Later stages are sent there.
	work := in.Dir
	if in.ProjectID != "" {
		create.ProjectID, create.Project, create.Worktree = in.ProjectID, "billing", in.RequestID[:32]
		work = "/home/dev/.reet/worktrees/" + create.Project + "/billing/" + create.Worktree
	}
	row, _, err := f.st.ReserveTerminalCreateFor(uid, in.AgentID, in.RequestID, f.gen, create)
	if err != nil {
		return "", "", err
	}
	if create.Worktree != "" && !f.noFolder {
		if err = f.st.RecordTerminalWorktreeFor(uid, in.AgentID, row.ID, work, "billing"); err != nil {
			return "", "", err
		}
	}
	f.mu.Lock()
	unanswered := f.unanswered == in.Title
	if unanswered {
		f.unanswered = ""
	}
	f.mu.Unlock()
	if unanswered {
		return "", "", LaunchUnknown("That machine did not answer.")
	}
	if row.State != terminalproto.Running {
		if err = f.st.ObserveTerminalStateFor(uid, in.AgentID, row.ID, f.gen, terminalproto.Running, nil); err != nil {
			return "", "", err
		}
	}
	f.mu.Lock()
	if f.started == nil {
		f.started = map[string]OutcomeLaunch{}
	}
	_, replay := f.started[row.ID]
	f.started[row.ID] = in
	slow := f.late == in.Title && !replay
	f.mu.Unlock()
	if slow {
		<-ctx.Done()
		return "", "", LaunchUnknown("That machine did not answer.")
	}
	return row.ID, work, nil
}

// EndOutcomeSession ends a session as the person's own End does, history kept.
func (f *outcomeStarterFake) EndOutcomeSession(_ context.Context, uid int64, session string) error {
	if _, err := f.st.RequestTerminalEndFor(uid, f.agent, session, session[:32]); err != nil {
		return err
	}
	f.mu.Lock()
	generation := f.gen
	f.mu.Unlock()
	if err := f.st.ObserveTerminalStateFor(uid, f.agent, session, generation, terminalproto.Ended, nil); err != nil {
		return err
	}
	f.mu.Lock()
	f.ended = append(f.ended, session)
	f.mu.Unlock()
	return nil
}

func (f *outcomeStarterFake) closed() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.ended...)
}

func (f *outcomeStarterFake) asked() []OutcomeLaunch {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]OutcomeLaunch(nil), f.launches...)
}

type outcomeRig struct {
	s       *Service
	st      *store.Store
	p       Principal
	starter *outcomeStarterFake
	project store.FolderProject
	in      OutcomeInput
	reply   func(http.ResponseWriter, *http.Request)
}

// Set once, before any test: a service another rig of the same test started reads them.
func init() {
	outcomeFollowEvery = 10 * time.Millisecond
	// A machine that cannot be reached is given up at once, unless a test waits for it.
	outcomeResumeWait = 0
	checksEvery = 10 * time.Millisecond
}

func outcomeFixture(t *testing.T) *outcomeRig {
	t.Helper()
	s, st, p := settingsFixture(t)
	// An absent setting is off, and most runs on YOLO here are not about it.
	if err := st.SetSetting("terminal_allow_yolo", "1"); err != nil {
		t.Fatal(err)
	}
	rig := &outcomeRig{}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if rig.reply == nil {
			t.Error("an outcome must not call the provider to start sessions")
			return
		}
		rig.reply(w, r)
	}))
	t.Cleanup(provider.Close)
	if _, err := s.Save(p, Input{Name: "Outcome brains", Kind: "openai_compatible", BaseURL: provider.URL, LocalOnly: true, Enabled: true, MakeDefault: true, Model: "fake-model"}); err != nil {
		t.Fatal(err)
	}
	agent, _, err := st.EnrollSyncAgent(p.UserID, "outcome-machine", "test")
	if err != nil {
		t.Fatal(err)
	}
	caps, err := st.BeginRemoteConnectionFor(p.UserID, agent.ID, strings.Repeat("1", 32), terminalproto.Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "test", TerminalEnabled: true, TerminalControl: true, Readiness: terminalproto.Ready, ACP: true, ACPLiveControls: true, ACPStartOptions: true})
	if err != nil {
		t.Fatal(err)
	}
	project, err := st.CreateFolderProjectFor(p.UserID, store.FolderProject{Host: agent.ID, Dir: "/work/billing", Name: "billing", IsRepo: true})
	if err != nil {
		t.Fatal(err)
	}
	starter := &outcomeStarterFake{t: t, st: st, agent: agent.ID, gen: caps.Generation, refuse: map[string]string{}}
	s.SetWorker(&goalWorker{fakeWorker: fakeWorker{st: st}})
	s.SetSessionStarter(starter)
	in := OutcomeInput{Objective: "Ship CSV export for billing.", ProjectID: project.ID, Tool: "opencode", MaxReviews: 8, Hours: 24, Confirmed: true, Sessions: []OutcomeSession{
		{Title: "Export API", Prompt: "Add the CSV export endpoint with tests. Raise a pull request. Do not merge."},
		{Title: "Export button", Prompt: "Add the export button to the billing page. Raise a pull request. Do not merge."},
	}}
	rig.s, rig.st, rig.p, rig.starter, rig.project, rig.in = s, st, p, starter, project, in
	return rig
}

func (r *outcomeRig) settle(t *testing.T, id string) store.GafferOutcome {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		o, err := r.s.Outcome(r.p.UserID, id)
		if err != nil {
			t.Fatal(err)
		}
		if o.State != "starting" {
			return o
		}
		if time.Now().After(deadline) {
			t.Fatalf("outcome never settled: %+v", o)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestOutcomeKeepsTheImagesThePersonAttached(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	r.in.Images = []string{"/home/dev/launch-uploads/one.png", "/home/dev/launch-uploads/two.webp"}
	created, err := r.s.CreateOutcome(r.p.UserID, r.in)
	if err != nil {
		t.Fatal(err)
	}
	if len(created.Images) != 2 || created.Images[0] != "/home/dev/launch-uploads/one.png" {
		t.Fatalf("created images: %+v", created.Images)
	}
	// Read back from the store: the record, not the request, is what a later
	// start reads.
	saved, err := r.s.Outcome(r.p.UserID, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Images) != 2 || saved.Images[1] != "/home/dev/launch-uploads/two.webp" {
		t.Fatalf("saved images: %+v", saved.Images)
	}
}

// Every session the outcome starts is given all of its images, not only the
// first, and the record read at a later start is where they come from.
func TestOutcomeStartsEveryAgentWithAllItsImages(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	r.in.Images = []string{"/home/dev/launch-uploads/one.png", "/home/dev/launch-uploads/two.webp", "/home/dev/launch-uploads/three.png"}
	created, err := r.s.CreateOutcome(r.p.UserID, r.in)
	if err != nil {
		t.Fatal(err)
	}
	r.settle(t, created.ID)
	asked := r.starter.asked()
	if len(asked) != len(r.in.Sessions) {
		t.Fatalf("launches: %+v", asked)
	}
	for _, launch := range asked {
		if len(launch.Images) != 3 || launch.Images[0] != r.in.Images[0] || launch.Images[1] != r.in.Images[1] || launch.Images[2] != r.in.Images[2] {
			t.Fatalf("launch images: %+v", launch.Images)
		}
	}
}

func TestOutcomeRefusesMoreImagesThanAPromptCanCarry(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	r.in.Images = make([]string, MaxOutcomeImages+1)
	for i := range r.in.Images {
		r.in.Images[i] = "/home/dev/launch-uploads/" + strconv.Itoa(i) + ".png"
	}
	if _, err := r.s.CreateOutcome(r.p.UserID, r.in); err == nil || !strings.Contains(err.Error(), "images") {
		t.Fatalf("too many images: %v", err)
	}
	r.in.Images = []string{"relative.png"}
	if _, err := r.s.CreateOutcome(r.p.UserID, r.in); err == nil || !strings.Contains(err.Error(), "images") {
		t.Fatalf("relative image: %v", err)
	}
}

// An unstaged brief is checked with the image line it will be launched with,
// so approval cannot save a pipeline whose opening prompt the machine would
// refuse as too long.
func TestOutcomeRefusesABriefAndItsImagesThatCannotFitTogether(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	r.in.Images = []string{"/home/dev/launch-uploads/one.png"}
	r.in.Sessions[0].Prompt = strings.Repeat("a", MaxOutcomePromptBytes-1)
	if _, err := r.s.CreateOutcome(r.p.UserID, r.in); err == nil || !strings.Contains(err.Error(), "images") {
		t.Fatalf("a brief plus its images over the limit: %v", err)
	}
	// The same brief without an image is unchanged: it fits on its own.
	r.in.Images = nil
	if _, err := r.s.CreateOutcome(r.p.UserID, r.in); err != nil {
		t.Fatalf("a brief at the limit with no images: %v", err)
	}
}

// A added pipeline is held to the same combined limit as an approved one.
func TestAddedPipelinesRefuseABriefAndImagesThatCannotFitTogether(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	r.in.Images = []string{"/home/dev/launch-uploads/one.png"}
	created, err := r.s.CreateOutcome(r.p.UserID, r.in)
	if err != nil {
		t.Fatal(err)
	}
	add := AddPipelinesInput{Revision: mustOutcome(t, r, created.ID).Revision, Confirmed: true, Sessions: []OutcomeSession{{Title: "Long", Prompt: strings.Repeat("a", MaxOutcomePromptBytes-1)}}}
	if _, err := r.s.AddPipelines(r.p.UserID, created.ID, add); err == nil || !strings.Contains(err.Error(), "images") {
		t.Fatalf("an added brief plus the outcome's images over the limit: %v", err)
	}
}

func TestOutcomeStartsAndFollowsItsApprovedSessionsWithoutABrowser(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	r.in.Model, r.in.Trust = "provider/model-a", true
	created, err := r.s.CreateOutcome(r.p.UserID, r.in)
	if err != nil {
		t.Fatal(err)
	}
	if created.State != "starting" || len(created.Sessions) != 2 || created.AgentID != r.project.Host || created.Dir != "/work/billing" {
		t.Fatalf("created: %+v", created)
	}
	o := r.settle(t, created.ID)
	if o.State != "settled" {
		t.Fatalf("outcome: %+v", o)
	}
	asked := r.starter.asked()
	if len(asked) != 2 {
		t.Fatalf("launches: %+v", asked)
	}
	for i, launch := range asked {
		want := r.in.Sessions[i]
		// The machine, folder, project and agent are the approved ones; the model chose none of them.
		if launch.Title != want.Title || launch.Prompt != want.Prompt || launch.AgentID != r.project.Host || launch.Dir != "/work/billing" || launch.ProjectID != r.project.ID || launch.Tool != "opencode" || launch.Model != "provider/model-a" || !launch.Trust || !terminalproto.ValidID(launch.RequestID) {
			t.Fatalf("launch %d: %+v", i, launch)
		}
		item := o.Sessions[i]
		if item.State != "following" || item.SessionID == "" || item.ConversationID == "" {
			t.Fatalf("session %d: %+v", i, item)
		}
		goal, err := r.st.GafferGoalFor(r.p.UserID, item.ConversationID)
		if err != nil || goal.State != "active" || goal.SessionID != item.SessionID || goal.MaxReviews != 8 {
			t.Fatalf("goal %d: %+v %v", i, goal, err)
		}
		if !strings.HasPrefix(goal.Text, "Outcome: Ship CSV export for billing.\nThis session’s part: "+want.Title+"\n") || !strings.HasSuffix(goal.Text, "Do not merge.") || len(goal.Text) > 2000 {
			t.Fatalf("goal text %d: %q", i, goal.Text)
		}
	}
	if asked[0].RequestID == asked[1].RequestID {
		t.Fatal("sessions shared a request ID")
	}
	list, err := r.s.Outcomes(r.p.UserID)
	if err != nil || len(list) != 1 || list[0].ID != created.ID {
		t.Fatalf("list: %+v %v", list, err)
	}
	// Another account sees and stops nothing.
	other, err := r.st.CreateUser("other-outcome@example.test", "Other", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if rows, err := r.s.Outcomes(other.ID); err != nil || len(rows) != 0 {
		t.Fatalf("other account's list: %+v %v", rows, err)
	}
	if _, err := r.s.Outcome(other.ID, created.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("other account's read: %v", err)
	}
}

// A Cline stage carries the billing source the person chose all the way to the launch, and the record keeps it.
func TestOutcomeCarriesAClineBillingSourceToItsLaunch(t *testing.T) {
	r := outcomeFixture(t)
	r.alsoRuns(t, effortCaps(true), "cline")
	r.s.StartGoalSupervisor()
	r.in.Tool, r.in.Model, r.in.Provider = "cline", "", "cline-pass"
	r.in.Sessions = []OutcomeSession{{Title: "Export API", Prompt: "Add the CSV export endpoint with tests. Do not merge.", Stages: []OutcomeStageInput{
		{Kind: "code", Tool: "cline", Model: "cline-pass/deepseek-v4", Provider: "cline-pass"},
	}}}
	created, err := r.s.CreateOutcome(r.p.UserID, r.in)
	if err != nil {
		t.Fatal(err)
	}
	if created.Sessions[0].Stages[0].Provider != "cline-pass" || created.Provider != "cline-pass" {
		t.Fatalf("stored source: %+v", created)
	}
	deadline := time.Now().Add(15 * time.Second)
	for len(r.starter.asked()) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	asked := r.starter.asked()
	if len(asked) != 1 || asked[0].Tool != "cline" || asked[0].Provider != "cline-pass" || asked[0].Model != "cline-pass/deepseek-v4" {
		t.Fatalf("launch carried no source: %+v", asked)
	}
}

func TestOutcomeRefusesABillingSourceAnotherAgentCannotTake(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	refused := func(label string) {
		t.Helper()
		var ref *Invalid
		if _, err := r.s.CreateOutcome(r.p.UserID, r.in); !errors.As(err, &ref) || ref.Field != "provider" {
			t.Fatalf("%s: %v", label, err)
		}
	}
	r.in.Provider = "cline-pass"
	refused("a source on OpenCode")
	r.in.Tool, r.in.Provider = "cline", "bad value"
	refused("an invalid source")
	r.in.Provider = ""
	r.in.Sessions = []OutcomeSession{{Title: "Export API", Prompt: "Add it. Do not merge.", Stages: []OutcomeStageInput{{Kind: "code", Tool: "opencode", Provider: "cline-pass"}}}}
	refused("a stage source on OpenCode")
}

func TestOutcomeReportsEachSessionAndCarriesOnPastARefusal(t *testing.T) {
	r := outcomeFixture(t)
	r.starter.refuse["Export API"] = "That agent isn't installed on that machine."
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, r.in)
	if err != nil {
		t.Fatal(err)
	}
	o := r.settle(t, created.ID)
	first, second := o.Sessions[0], o.Sessions[1]
	if first.State != "failed" || first.SessionID != "" || first.Note != "Not started: That agent isn't installed on that machine." {
		t.Fatalf("refused session: %+v", first)
	}
	if second.State != "following" || second.SessionID == "" {
		t.Fatalf("second session: %+v", second)
	}
	if len(r.starter.asked()) != 2 {
		t.Fatal("a refused launch was retried or the next was skipped")
	}
}

func TestOutcomeIsRefusedWholeBeforeAnythingStarts(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	change := func(f func(*OutcomeInput)) OutcomeInput {
		in := r.in
		in.Sessions = append([]OutcomeSession(nil), r.in.Sessions...)
		f(&in)
		return in
	}
	six := make([]OutcomeSession, 6)
	for i := range six {
		six[i] = OutcomeSession{Title: "Part " + string(rune('A'+i)), Prompt: "Do the work. Do not merge."}
	}
	cases := map[string]OutcomeInput{
		"not approved":        change(func(in *OutcomeInput) { in.Confirmed = false }),
		"empty objective":     change(func(in *OutcomeInput) { in.Objective = "  " }),
		"unknown project":     change(func(in *OutcomeInput) { in.ProjectID = "missing" }),
		"terminal tool":       change(func(in *OutcomeInput) { in.Tool = "bash" }),
		"model as a flag":     change(func(in *OutcomeInput) { in.Model = "--yolo" }),
		"trust for no reason": change(func(in *OutcomeInput) { in.Tool, in.Trust = "claude", true }),
		"fractional reviews":  change(func(in *OutcomeInput) { in.MaxReviews = 0 }),
		"too many hours":      change(func(in *OutcomeInput) { in.Hours = 169 }),
		"no sessions":         change(func(in *OutcomeInput) { in.Sessions = nil }),
		"six sessions":        change(func(in *OutcomeInput) { in.Sessions = six }),
		"repeated title":      change(func(in *OutcomeInput) { in.Sessions[1].Title = " Export API " }),
		"empty prompt":        change(func(in *OutcomeInput) { in.Sessions[1].Prompt = " " }),
		"prompt as a flag":    change(func(in *OutcomeInput) { in.Sessions[1].Prompt = "--dangerously-skip-permissions" }),
		"control in a prompt": change(func(in *OutcomeInput) { in.Sessions[1].Prompt = "Do it\x00now" }),
	}
	for name, in := range cases {
		var bad *Invalid
		if _, err := r.s.CreateOutcome(r.p.UserID, in); !errors.As(err, &bad) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	other, err := r.st.CreateUser("viewer-outcome@example.test", "Viewer", "viewer", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.CreateOutcome(other.ID, r.in); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("viewer: %v", err)
	}
	time.Sleep(50 * time.Millisecond)
	if rows, _ := r.s.Outcomes(r.p.UserID); len(rows) != 0 || len(r.starter.asked()) != 0 {
		t.Fatalf("a refused outcome left %d records and %d launches", len(rows), len(r.starter.asked()))
	}
	// Without the launch path or the worker channel there is nothing to hand an outcome to.
	bare, _, p := settingsFixture(t)
	bare.StartGoalSupervisor()
	if _, err := bare.CreateOutcome(p.UserID, r.in); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("no starter: %v", err)
	}
}

func TestStoppingAnOutcomeLeavesUnstartedSessionsUnstarted(t *testing.T) {
	r := outcomeFixture(t)
	r.starter.hold, r.starter.entered = make(chan struct{}), make(chan struct{})
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, r.in)
	if err != nil {
		t.Fatal(err)
	}
	<-r.starter.entered
	if _, err := r.s.StopOutcome(r.p.UserID, created.ID, created.Revision); !errors.Is(err, store.ErrGafferOutcomeBusy) {
		t.Fatalf("stale stop: %v", err)
	}
	current, err := r.s.Outcome(r.p.UserID, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	stopped, err := r.s.StopOutcome(r.p.UserID, created.ID, current.Revision)
	if err != nil || stopped.State != "stopped" {
		t.Fatalf("stop: %+v %v", stopped, err)
	}
	close(r.starter.hold)
	// The session already being started finishes and is followed; the next is never asked for.
	deadline := time.Now().Add(10 * time.Second)
	for {
		o, err := r.s.Outcome(r.p.UserID, created.ID)
		if err != nil {
			t.Fatal(err)
		}
		if o.Sessions[0].State == "following" {
			if o.State != "stopped" || o.Sessions[1].State != "cancelled" || o.Sessions[1].SessionID != "" {
				t.Fatalf("stopped outcome: %+v", o)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("first session never settled: %+v", o)
		}
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	if n := len(r.starter.asked()); n != 1 {
		t.Fatalf("launches after stop: %d", n)
	}
}

func TestOutcomeResumesAfterAControllerRestartWithTheSameRequest(t *testing.T) {
	r := outcomeFixture(t)
	r.starter.hold, r.starter.entered = make(chan struct{}), make(chan struct{})
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, r.in)
	if err != nil {
		t.Fatal(err)
	}
	<-r.starter.entered
	// The controller stops while the first launch is in flight: nothing is marked failed.
	r.s.Close()
	mid, err := r.st.GafferOutcomeFor(r.p.UserID, created.ID)
	if err != nil || mid.State != "starting" || mid.Sessions[0].State != "starting" || mid.Sessions[1].State != "waiting" {
		t.Fatalf("after shutdown: %+v %v", mid, err)
	}
	seal, err := sealed.NewSealer(strings.Repeat("test-key-", 8), "test")
	if err != nil {
		t.Fatal(err)
	}
	next := New(r.st, seal)
	t.Cleanup(next.Close)
	starter := &outcomeStarterFake{t: t, st: r.st, agent: r.starter.agent, gen: r.starter.gen, refuse: map[string]string{}}
	next.SetWorker(&goalWorker{fakeWorker: fakeWorker{st: r.st}})
	next.SetSessionStarter(starter)
	next.StartGoalSupervisor()
	r.s = next
	o := r.settle(t, created.ID)
	if o.State != "settled" || o.Sessions[0].State != "following" || o.Sessions[1].State != "following" {
		t.Fatalf("after restart: %+v", o)
	}
	before, after := r.starter.asked(), starter.asked()
	if len(before) != 1 || len(after) != 2 || after[0].RequestID != before[0].RequestID {
		t.Fatalf("the in-flight launch was not retried under its own request: %+v then %+v", before, after)
	}
}

func TestARestoredCopyStartsNoMoreSessions(t *testing.T) {
	r := outcomeFixture(t)
	// No supervisor: the record waits, as it would in a copy taken mid-start.
	if _, err := r.s.CreateOutcome(r.p.UserID, r.in); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("create without a running supervisor: %v", err)
	}
	o, err := r.st.CreateGafferOutcomeFor(r.p.UserID, store.GafferOutcome{ID: strings.Repeat("9", 32), Objective: "Ship it.", Sessions: []store.GafferOutcomeSession{{Key: "a", Title: "Part", Prompt: "Do it. Do not merge.", RequestID: strings.Repeat("8", 32)}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = r.st.UpdateGafferOutcomeFor(r.p.UserID, o.ID, o.Revision, func(o *store.GafferOutcome) bool {
		o.State, o.Note = "stopped", "This controller was restored from a copy."
		return true
	}); err != nil {
		t.Fatal(err)
	}
	r.s.StartGoalSupervisor()
	time.Sleep(100 * time.Millisecond)
	view, err := r.s.Outcome(r.p.UserID, o.ID)
	if err != nil || view.State != "stopped" || view.Sessions[0].State != "cancelled" || len(r.starter.asked()) != 0 {
		t.Fatalf("restored outcome: %+v %v launches=%d", view, err, len(r.starter.asked()))
	}
}

func TestOutcomeGoalFitsTheGoalLimitAndKeepsItsLastSentence(t *testing.T) {
	goal := OutcomeGoal(strings.Repeat("é", 4000), strings.Repeat("T", 500))
	if len(goal) > 2000 || !strings.HasSuffix(goal, "Do not merge.") || !strings.HasPrefix(goal, "Outcome: é") || !store.ValidWorkerText(goal) {
		t.Fatalf("goal: %d bytes %q", len(goal), goal[len(goal)-40:])
	}
	if got := OutcomeGoal("Ship  it\n now", "API"); !strings.HasPrefix(got, "Outcome: Ship it now\nThis session’s part: API\n") {
		t.Fatalf("goal: %q", got)
	}
}

func (r *outcomeRig) piece(t *testing.T, id string, want func(store.GafferOutcomeSession) bool) store.GafferOutcomeSession {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		o, err := r.st.GafferOutcomeFor(r.p.UserID, id)
		if err != nil {
			t.Fatal(err)
		}
		if want(o.Sessions[0]) {
			return o.Sessions[0]
		}
		if time.Now().After(deadline) {
			t.Fatalf("pipeline never got there: %+v", o.Sessions[0])
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func pipelineInput(r *outcomeRig, auto bool) OutcomeInput {
	in := r.in
	in.AutoMerge = auto
	in.Sessions = []OutcomeSession{{Title: "Export API", Prompt: "Add the CSV export endpoint with tests.", Stages: []OutcomeStageInput{
		{Kind: "code", Tool: "opencode", Model: "cheap/coder"},
		{Kind: "review", Tool: "opencode", Model: "strong/reviewer"},
		{Kind: "test", Tool: "opencode", Model: "strong/reviewer"},
		{Kind: "merge", Tool: "opencode", Model: "strong/reviewer"},
	}}}
	return in
}

// A pipeline moves through its stages on hand-overs: a stage done by another
// agent or model gets its own session in the same folder, one done by the same
// keeps the session, and the merge stage waits for the person.
func TestPipelineHandsOverStageByStageAndWaitsForTheMerge(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, pipelineInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	code := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" })
	if code.Stage != 0 || code.Stages[0].State != "running" || code.WorkDir == "" || !strings.Contains(code.WorkDir, "/.reet/worktrees/") {
		t.Fatalf("code stage: %+v", code)
	}
	goal, err := r.st.GafferGoalFor(r.p.UserID, code.ConversationID)
	if err != nil || !strings.Contains(goal.Text, "\nStage: code\n") || !strings.HasSuffix(goal.Text, "Nothing is merged in this stage.") || len(goal.Text) > 2000 {
		t.Fatalf("code goal: %q %v", goal.Text, err)
	}
	if !r.s.pipelineStage(r.p.UserID, code.ConversationID) {
		t.Fatal("the stage goal was not recognised as a pipeline stage")
	}
	// Code is handed over to a different model: a new session in the first one's folder, with the handover.
	r.s.stageHandedOver(r.p.UserID, code.ConversationID, "Endpoint and tests are committed on the branch.", "gaffer")
	review := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == 1 })
	asked := r.starter.asked()
	if len(asked) != 2 || review.SessionID == code.SessionID || review.Stages[0].State != "done" || review.Stages[0].Summary == "" {
		t.Fatalf("review stage: %+v launches=%d", review, len(asked))
	}
	second := asked[1]
	if second.Dir != code.WorkDir || second.ProjectID != "" || second.Model != "strong/reviewer" || second.RequestID != review.Stages[1].RequestID || !strings.Contains(second.Prompt, "Handover from the code stage: Endpoint and tests are committed") || !strings.HasPrefix(second.Prompt, "You are doing ONE stage of a staged piece of work: the review stage.") || !strings.Contains(second.Prompt, "The later stages (test, merge) are done separately") || !strings.HasSuffix(second.Prompt, "Do not merge.") {
		t.Fatalf("review launch: %+v", second)
	}
	if old, err := r.st.GafferGoalFor(r.p.UserID, code.ConversationID); err != nil || old.State != "stopped" {
		t.Fatalf("the finished stage's goal: %+v %v", old, err)
	}
	// Review to test is the same agent and model, and still a session of its own, under its own goal.
	r.s.stageHandedOver(r.p.UserID, review.ConversationID, "Two fixes committed; nothing needs a decision.", "gaffer")
	test := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == 2 })
	if test.SessionID == review.SessionID || test.ConversationID == review.ConversationID || len(r.starter.asked()) != 3 {
		t.Fatalf("test stage should have its own session: %+v", test)
	}
	if g, err := r.st.GafferGoalFor(r.p.UserID, test.ConversationID); err != nil || g.State != "active" || !strings.Contains(g.Text, "\nStage: test\n") || g.UsedReviews != 0 {
		t.Fatalf("test goal: %+v %v", g, err)
	}
	// Test is done. Merge was not allowed, so nothing more starts until the person says so.
	r.s.stageHandedOver(r.p.UserID, test.ConversationID, "All checks pass locally.", "gaffer")
	ready := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "ready_to_merge" })
	time.Sleep(60 * time.Millisecond)
	if ready.Stage != 3 || ready.Stages[3].State != "pending" || len(r.starter.asked()) != 3 {
		t.Fatalf("ready to merge: %+v", ready)
	}
	o, _ := r.s.Outcome(r.p.UserID, created.ID)
	if o.State != "settled" {
		t.Fatalf("outcome while waiting for the merge decision: %s", o.State)
	}
	other, err := r.st.CreateUser("merge-other@example.test", "Other", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.ApproveMerge(other.ID, created.ID, ready.Key, o.Revision, ""); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("another account's approval: %v", err)
	}
	if _, err := r.s.ApproveMerge(r.p.UserID, created.ID, ready.Key, o.Revision-1, ""); !errors.Is(err, store.ErrGafferOutcomeBusy) {
		t.Fatalf("stale approval: %v", err)
	}
	if _, err := r.s.ApproveMerge(r.p.UserID, created.ID, ready.Key, o.Revision, ""); err != nil {
		t.Fatal(err)
	}
	merge := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == 3 })
	g, err := r.st.GafferGoalFor(r.p.UserID, merge.ConversationID)
	if err != nil || !strings.Contains(g.Text, "\nStage: merge\n") || strings.Contains(g.Text, "Do not merge") || !strings.Contains(g.Text, "only once every check passes") {
		t.Fatalf("merge goal: %q %v", g.Text, err)
	}
	if merge.SessionID == test.SessionID || len(r.starter.asked()) != 4 {
		t.Fatalf("merge should have its own session: %+v", merge)
	}
	r.s.stageHandedOver(r.p.UserID, merge.ConversationID, "Merged.", "gaffer")
	done := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "done" })
	if done.Stages[3].State != "done" {
		t.Fatalf("done: %+v", done)
	}
	if _, err := r.s.ApproveMerge(r.p.UserID, created.ID, done.Key, mustOutcome(t, r, created.ID).Revision, ""); err == nil {
		t.Fatal("a finished pipeline accepted a merge approval")
	}
}

func mustOutcome(t *testing.T, r *outcomeRig, id string) store.GafferOutcome {
	t.Helper()
	o, err := r.st.GafferOutcomeFor(r.p.UserID, id)
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func TestAPipelineAllowedToMergeGoesStraightToItsMergeStage(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	in := pipelineInput(r, true)
	in.Sessions[0].Stages = []OutcomeStageInput{{Kind: "code", Tool: "opencode"}, {Kind: "merge", Tool: "opencode"}}
	created, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	code := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" })
	r.s.stageHandedOver(r.p.UserID, code.ConversationID, "Done.", "gaffer")
	merge := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == 1 })
	if !merge.AutoMerge || merge.MergeApproved {
		t.Fatalf("merge: %+v", merge)
	}
	// One pipeline can still refuse what the outcome allows.
	no := false
	in.Sessions[0].AutoMerge = &no
	in.Sessions[0].Title = "Second"
	second, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	c2 := r.piece(t, second.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" })
	r.s.stageHandedOver(r.p.UserID, c2.ConversationID, "Done.", "gaffer")
	r.piece(t, second.ID, func(p store.GafferOutcomeSession) bool { return p.State == "ready_to_merge" })
}

func TestPipelineStagesMustBeInOrderWithAnAgentThatCanChat(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	bad := map[string][]OutcomeStageInput{
		"out of order":  {{Kind: "review", Tool: "opencode"}, {Kind: "code", Tool: "opencode"}},
		"twice":         {{Kind: "code", Tool: "opencode"}, {Kind: "code", Tool: "opencode"}},
		"unknown stage": {{Kind: "deploy", Tool: "opencode"}},
		"terminal tool": {{Kind: "code", Tool: "bash"}},
		"model flag":    {{Kind: "code", Tool: "opencode", Model: "--yolo"}},
	}
	for name, stages := range bad {
		in := pipelineInput(r, false)
		in.Sessions[0].Stages = stages
		var invalid *Invalid
		if _, err := r.s.CreateOutcome(r.p.UserID, in); !errors.As(err, &invalid) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if len(r.starter.asked()) != 0 {
		t.Fatal("a refused pipeline started a session")
	}
}

// Gaffer's own review hands a stage over: its model says the stage is done,
// and the controller, not the model, starts what the person approved next.
func TestAGoalReviewHandsAPipelineStageOver(t *testing.T) {
	r := outcomeFixture(t)
	var mu sync.Mutex
	var sent []string
	seen := func() []string { mu.Lock(); defer mu.Unlock(); return append([]string(nil), sent...) }
	r.reply = func(w http.ResponseWriter, req *http.Request) {
		raw, _ := io.ReadAll(req.Body)
		mu.Lock()
		sent = append(sent, string(raw))
		mu.Unlock()
		call, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"tool_calls": []any{map[string]any{"index": 0, "id": "h1", "type": "function", "function": map[string]any{"name": "hand_over", "arguments": `{"summary":"Endpoint and tests are in."}`}}}}, "finish_reason": "tool_calls"}}})
		fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", call)
	}
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, pipelineInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	code := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" })
	if err := r.st.AppendTerminalChatEventFor(r.p.UserID, code.SessionID, 1, time.Now().UnixMilli(), []byte(`{"kind":"agent","text":"Implemented the endpoint; tests pass."}`)); err != nil {
		t.Fatal(err)
	}
	// The supervisor may already have looked and found nothing new; make the goal due again.
	deadline := time.Now().Add(10 * time.Second)
	for len(seen()) == 0 && time.Now().Before(deadline) {
		if g, err := r.st.GafferGoalFor(r.p.UserID, code.ConversationID); err == nil && g.State == "active" && g.ActiveTurnID == "" {
			_ = r.st.ObserveGafferGoal(g, "active", "", 0)
		}
		r.s.wakeGoals()
		time.Sleep(50 * time.Millisecond)
	}
	review := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == 1 })
	tools := seen()
	// What Gaffer's model used on the stage is kept with the stage.
	if review.Stages[0].Reviews != 1 {
		t.Fatalf("stage usage: %+v", review.Stages[0])
	}
	if review.Stages[0].Summary != "Endpoint and tests are in." || len(tools) == 0 || !strings.Contains(tools[0], `"hand_over"`) {
		t.Fatalf("handed over: %+v", review.Stages[0])
	}
	// An ordinary goal is never offered the tool.
	if strings.Contains(tools[0], `"propose_sessions"`) {
		t.Fatal("a review was offered the planning tool")
	}
}

func TestAStoppedPipelineIsTriedAgainOnlyWhenAsked(t *testing.T) {
	r := outcomeFixture(t)
	r.starter.refuse["Export API"] = "That agent isn't installed on that machine."
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, r.in)
	if err != nil {
		t.Fatal(err)
	}
	o := r.settle(t, created.ID)
	failed := o.Sessions[0]
	if failed.State != "failed" || len(r.starter.asked()) != 2 {
		t.Fatalf("before retry: %+v", failed)
	}
	if _, err := r.s.RetryPipeline(r.p.UserID, created.ID, o.Sessions[1].Key, o.Revision); err == nil {
		t.Fatal("a followed pipeline was tried again")
	}
	if _, err := r.s.RetryPipeline(r.p.UserID, created.ID, failed.Key, o.Revision-1); !errors.Is(err, store.ErrGafferOutcomeBusy) {
		t.Fatalf("stale retry: %v", err)
	}
	r.starter.mu.Lock()
	delete(r.starter.refuse, "Export API")
	r.starter.mu.Unlock()
	if _, err := r.s.RetryPipeline(r.p.UserID, created.ID, failed.Key, o.Revision); err != nil {
		t.Fatal(err)
	}
	again := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" })
	asked := r.starter.asked()
	// The retry is a new request: the refused one is not replayed.
	if len(asked) != 3 || asked[2].Title != "Export API" || asked[2].RequestID == asked[0].RequestID || again.SessionID == "" {
		t.Fatalf("after retry: %+v launches=%+v", again, asked)
	}
}

func TestPipelinesAreAddedToAnOutcomeOnlyWithApproval(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, r.in)
	if err != nil {
		t.Fatal(err)
	}
	o := r.settle(t, created.ID)
	more := AddPipelinesInput{Revision: o.Revision, Confirmed: true, Sessions: []OutcomeSession{{Title: "Export docs", Prompt: "Document the export. Do not merge.", Stages: []OutcomeStageInput{{Kind: "code"}, {Kind: "pr"}}}}}
	unapproved := more
	unapproved.Confirmed = false
	var bad *Invalid
	if _, err := r.s.AddPipelines(r.p.UserID, created.ID, unapproved); !errors.As(err, &bad) {
		t.Fatalf("unapproved: %v", err)
	}
	repeat := more
	repeat.Sessions = []OutcomeSession{{Title: "Export API", Prompt: "Again. Do not merge."}}
	if _, err := r.s.AddPipelines(r.p.UserID, created.ID, repeat); !errors.As(err, &bad) {
		t.Fatalf("repeated title: %v", err)
	}
	if len(r.starter.asked()) != 2 {
		t.Fatal("a refused addition started a session")
	}
	added, err := r.s.AddPipelines(r.p.UserID, created.ID, more)
	if err != nil || len(added.Sessions) != 3 || added.State != "starting" || added.Sessions[2].Key == added.Sessions[1].Key {
		t.Fatalf("added: %+v %v", added, err)
	}
	final := r.settle(t, created.ID)
	docs := final.Sessions[2]
	// A stage with no agent of its own takes the outcome's.
	if docs.State != "following" || len(docs.Stages) != 2 || docs.Stages[0].Tool != "opencode" || docs.Stages[0].State != "running" {
		t.Fatalf("added pipeline: %+v", docs)
	}
	many := AddPipelinesInput{Revision: final.Revision, Confirmed: true}
	for i := 0; i < 5; i++ {
		many.Sessions = append(many.Sessions, OutcomeSession{Title: "More " + string(rune('A'+i)), Prompt: "Do it. Do not merge."})
	}
	if _, err := r.s.AddPipelines(r.p.UserID, created.ID, many); err != nil {
		t.Fatal(err)
	}
	over := AddPipelinesInput{Revision: mustOutcome(t, r, created.ID).Revision, Confirmed: true}
	for i := 0; i < 3; i++ {
		over.Sessions = append(over.Sessions, OutcomeSession{Title: "Over " + string(rune('A'+i)), Prompt: "Do it. Do not merge."})
	}
	if _, err := r.s.AddPipelines(r.p.UserID, created.ID, over); !errors.As(err, &bad) {
		t.Fatalf("more than an outcome holds: %v", err)
	}
}

// An added pipeline stops at Ready to merge even when the request asks for it
// to merge by itself.
func TestAnAddedPipelineNeverMergesByItself(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, pipelineInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" })
	yes := true
	o, err := r.s.AddPipelines(r.p.UserID, created.ID, AddPipelinesInput{Confirmed: true, Sessions: []OutcomeSession{{Title: "Extra", Prompt: "Do the extra thing.", AutoMerge: &yes, Stages: []OutcomeStageInput{{Kind: "code", Tool: "opencode"}, {Kind: "merge", Tool: "opencode"}}}}})
	if err != nil {
		t.Fatal(err)
	}
	if added := o.Sessions[len(o.Sessions)-1]; added.Title != "Extra" || added.AutoMerge || MergesByItself(o, added) {
		t.Fatalf("the added pipeline: %+v", added)
	}
}

// One report across an outcome goes to the outcome's own provider, carries
// only what Gaffer already recorded, and proposes pipelines without starting any.
func TestOutcomeReviewReportsAcrossPipelinesAndOnlyProposes(t *testing.T) {
	r := outcomeFixture(t)
	var mu sync.Mutex
	var sent []string
	r.reply = func(w http.ResponseWriter, req *http.Request) {
		raw, _ := io.ReadAll(req.Body)
		mu.Lock()
		sent = append(sent, string(raw))
		mu.Unlock()
		args := `{"summary":"The endpoint is in review; nothing covers the docs.","proposals":[{"title":"Export docs","prompt":"Document the export in the README. Do not merge.","why":"No pipeline covers documentation.","stages":["code","pr"]},{"title":"Export API","prompt":"Repeat. Do not merge."}]}`
		call, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"tool_calls": []any{map[string]any{"index": 0, "id": "r1", "type": "function", "function": map[string]any{"name": "report_outcome", "arguments": args}}}}, "finish_reason": "tool_calls"}}})
		fmt.Fprintf(w, "data: %s\n\ndata: {\"choices\":[],\"usage\":{\"prompt_tokens\":300,\"completion_tokens\":80}}\n\ndata: [DONE]\n\n", call)
	}
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, pipelineInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	code := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" })
	r.s.stageHandedOver(r.p.UserID, code.ConversationID, "Endpoint and tests are committed on the branch.", "gaffer")
	r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == 1 })
	// The supervisor may still be recording the hand-over: wait until the record stops changing.
	before := r.settle(t, created.ID)
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
		time.Sleep(300 * time.Millisecond)
		again := mustOutcome(t, r, created.ID)
		if again.Revision == before.Revision {
			break
		}
		before = again
	}
	launches := len(r.starter.asked())
	// One cut off at the length limit says so, and does not blame the model for having no tools.
	whole := r.reply
	r.reply = func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `data: {"choices":[{"delta":{},"finish_reason":"length"}]}`+"\n\ndata: [DONE]\n\n")
	}
	if _, err = r.s.ReviewOutcome(context.Background(), r.p, created.ID, before.Revision); err == nil || !strings.Contains(err.Error(), "cut the report off at its length limit") {
		t.Fatalf("a report cut short: %v", err)
	}
	r.reply = func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, refusedAnswer) }
	if _, err = r.s.ReviewOutcome(context.Background(), r.p, created.ID, before.Revision); err == nil || !strings.HasPrefix(err.Error(), providerRefused+", so there is no report.") {
		t.Fatalf("a report the provider refused: %v", err)
	}
	r.reply = whole
	// Pipelines keep moving while a report is asked for, so an older revision is not a reason to refuse one.
	got, err := r.s.ReviewOutcome(context.Background(), r.p, created.ID, before.Revision-1)
	if err != nil {
		t.Fatal(err)
	}
	rep := got.Report
	if rep == nil || rep.Text != "The endpoint is in review; nothing covers the docs." || rep.InputTokens != 300 || rep.OutputTokens != 80 || !rep.UsageReported || rep.At == 0 {
		t.Fatalf("report: %+v", rep)
	}
	// The proposal that repeats an existing pipeline is dropped; the other waits for the person.
	if len(rep.Proposals) != 1 || rep.Proposals[0].Title != "Export docs" || strings.Join(rep.Proposals[0].Stages, ",") != "code,pr" || rep.Proposals[0].Why == "" {
		t.Fatalf("proposals: %+v", rep.Proposals)
	}
	if len(got.Sessions) != 1 || len(r.starter.asked()) != launches {
		t.Fatal("a report added or started a pipeline")
	}
	mu.Lock()
	body := sent[len(sent)-1]
	mu.Unlock()
	for _, want := range []string{"Ship CSV export for billing.", "Pipeline 1: Export API", "Handover: Endpoint and tests are committed", "report_outcome", "review: running (in hand)"} {
		if !strings.Contains(body, want) {
			t.Fatalf("evidence lacks %q: %s", want, body)
		}
	}
	// Approving the proposal is a separate, explicit step that clears it.
	added, err := r.s.AddPipelines(r.p.UserID, created.ID, AddPipelinesInput{Revision: got.Revision, Confirmed: true, Sessions: []OutcomeSession{{Title: rep.Proposals[0].Title, Prompt: rep.Proposals[0].Prompt, Stages: []OutcomeStageInput{{Kind: "code"}, {Kind: "pr"}}}}})
	if err != nil || len(added.Sessions) != 2 || added.Report == nil || len(added.Report.Proposals) != 0 || added.Report.Text == "" {
		t.Fatalf("after approval: %+v %v", added, err)
	}
	// A provider no longer allowed session text is not sent the evidence.
	row, err := r.st.GafferProviderFor(r.p.UserID, created.ProviderID)
	if err != nil {
		t.Fatal(err)
	}
	in := inputFrom(row)
	in.AllowCode = false
	if _, err = r.s.Save(r.p, in); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	calls := len(sent)
	mu.Unlock()
	// The pipeline just approved is being started in the background, which
	// moves the outcome on. A revision read a moment ago can be stale by the
	// time it is used, so reload and ask again, as the page does, until the
	// answer is about the provider and not about the revision.
	var bad *Invalid
	deadline := time.Now().Add(10 * time.Second)
	for {
		_, err = r.s.ReviewOutcome(context.Background(), r.p, created.ID, mustOutcome(t, r, created.ID).Revision)
		if !errors.Is(err, store.ErrGafferOutcomeBusy) || time.Now().After(deadline) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !errors.As(err, &bad) {
		t.Fatalf("review with session text revoked: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(sent) != calls {
		t.Fatal("the evidence was sent to a provider that may no longer read session text")
	}
}

func TestALaterStageSessionIsListedUnderItsProject(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, pipelineInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	code := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" })
	r.s.stageHandedOver(r.p.UserID, code.ConversationID, "Done.", "gaffer")
	review := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == 1 })
	if asked := r.starter.asked(); asked[1].LinkProjectID != r.project.ID || asked[1].ProjectID != "" {
		t.Fatalf("later stage launch: %+v", asked[1])
	}
	// The link holds only for a session working in the project's folder or in a worktree one of its sessions was given.
	if !strings.HasPrefix(review.WorkDir, "/home/dev/.reet/worktrees/billing/billing/") {
		t.Fatalf("work dir: %q", review.WorkDir)
	}
	if err := r.st.LinkTerminalSessionProjectFor(r.p.UserID, review.SessionID, r.project.ID); err != nil {
		t.Fatal(err)
	}
	row, err := r.st.TerminalSessionFor(r.p.UserID, review.SessionID)
	if err != nil || row.ProjectID == nil || *row.ProjectID != r.project.ID {
		t.Fatalf("linked session: %+v %v", row.ProjectID, err)
	}
	elsewhere, _, err := r.st.ReserveTerminalCreateFor(r.p.UserID, r.project.Host, strings.Repeat("7", 32), r.starter.gen, terminalproto.Create{Title: "Elsewhere", Tool: "opencode", Structured: true, Dir: "/work/other", Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.st.LinkTerminalSessionProjectFor(r.p.UserID, elsewhere.ID, r.project.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("a session outside the project was linked: %v", err)
	}
}

func TestYoloIsThePersonsChoiceAndReachesEveryStageLaunch(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	// Left unchosen, no launch asks for it.
	plain, err := r.s.CreateOutcome(r.p.UserID, pipelineInput(r, false))
	if err != nil || plain.Yolo {
		t.Fatalf("plain outcome: %+v %v", plain, err)
	}
	r.piece(t, plain.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" })
	for _, launch := range r.starter.asked() {
		if launch.Yolo {
			t.Fatalf("a launch asked for YOLO unasked: %+v", launch)
		}
	}
	before := len(r.starter.asked())
	in := pipelineInput(r, false)
	in.Yolo = true
	created, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil || !created.Yolo {
		t.Fatalf("yolo outcome: %+v %v", created, err)
	}
	code := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" })
	r.s.stageHandedOver(r.p.UserID, code.ConversationID, "Committed.", "gaffer")
	r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == 1 })
	asked := r.starter.asked()[before:]
	if len(asked) != 2 || !asked[0].Yolo || !asked[1].Yolo {
		t.Fatalf("yolo launches: %+v", asked)
	}
}

func TestAStageRunsAtItsOwnEffort(t *testing.T) {
	r := outcomeFixture(t)
	r.alsoRuns(t, effortCaps(true), "claude")
	r.s.StartGoalSupervisor()
	in := pipelineInput(r, false)
	for i := range in.Sessions[0].Stages {
		in.Sessions[0].Stages[i].Tool, in.Sessions[0].Stages[i].Model = "claude", ""
	}
	in.Sessions[0].Stages[0].Effort = "high"
	created, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for len(r.starter.asked()) == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	asked := r.starter.asked()
	if len(asked) != 1 || asked[0].Effort != "high" || asked[0].Tool != "claude" {
		t.Fatalf("effort launch: %+v", asked)
	}
	if view, err := r.s.Outcome(r.p.UserID, created.ID); err != nil || view.Sessions[0].Stages[0].Effort != "high" || view.Sessions[0].Stages[1].Effort != "" {
		t.Fatalf("saved efforts: %+v %v", view, err)
	}
	// An effort the agent cannot take, or one reet does not know, is refused before anything is saved.
	for _, bad := range []struct{ tool, effort string }{{"opencode", "--yolo"}, {"claude", "high effort"}} {
		in := pipelineInput(r, false)
		in.Sessions[0].Stages[0].Tool, in.Sessions[0].Stages[0].Model, in.Sessions[0].Stages[0].Effort = bad.tool, "", bad.effort
		if _, err := r.s.CreateOutcome(r.p.UserID, in); err == nil {
			t.Fatalf("%+v was accepted", bad)
		}
	}
}

func TestGafferChatIsToldWhereItsSessionSitsInThePipeline(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, pipelineInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	code := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" })
	r.s.stageHandedOver(r.p.UserID, code.ConversationID, "Endpoint and tests are committed. token=abcdefgh12345678", "gaffer")
	review := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == 1 })
	full := r.s.contextPipeline(r.p.UserID, review.SessionID, store.ContextFlags{Status: true, Text: true})
	if full == nil || full.StageInHand != "review" || full.State != "following" || len(full.Stages) != 4 || full.Outcome == "" || full.Title != "Export API" || full.Merge != "waits for the person's approval" || full.GoalState != "active" || full.HowItMovesOn == "" {
		t.Fatalf("pipeline context: %+v", full)
	}
	if full.Stages[0].State != "done" || full.Stages[0].ThisSession || !full.Stages[1].ThisSession || !strings.Contains(full.Stages[0].Handover, "committed") || strings.Contains(full.Stages[0].Handover, "abcdefgh12345678") {
		t.Fatalf("stages: %+v", full.Stages)
	}
	// The first stage's own session is still part of the pipeline.
	if earlier := r.s.contextPipeline(r.p.UserID, code.SessionID, store.ContextFlags{Status: true}); earlier == nil || !earlier.Stages[0].ThisSession || earlier.StageInHand != "review" {
		t.Fatalf("earlier stage session: %+v", earlier)
	}
	// Status sharing alone carries the stages and states, and none of the words.
	bare := r.s.contextPipeline(r.p.UserID, review.SessionID, store.ContextFlags{Status: true})
	if bare == nil || bare.Outcome != "" || bare.Title != "" || bare.Note != "" || bare.GoalNote != "" || bare.Stages[0].Handover != "" || bare.StageInHand != "review" {
		t.Fatalf("status-only pipeline context: %+v", bare)
	}
	if r.s.contextPipeline(r.p.UserID, "not-a-pipeline-session", store.ContextFlags{Status: true, Text: true}) != nil {
		t.Fatal("a session outside any pipeline was given one")
	}
	// The pipeline's stages and states are status: sharing history or text without status leaves them out.
	for _, flags := range []store.ContextFlags{{History: true}, {Text: true}} {
		if x, err := r.s.contextSnapshot(r.p.UserID, review.SessionID, flags); err != nil || x.Pipeline != nil {
			t.Fatalf("pipeline shared without status: %+v, %v", x.Pipeline, err)
		}
	}
	if x, err := r.s.contextSnapshot(r.p.UserID, review.SessionID, store.ContextFlags{Status: true}); err != nil || x.Pipeline == nil {
		t.Fatalf("pipeline not shared with status: %v", err)
	}
}

func TestAnAddedPipelineCanRunOnItsOwnAgentModelAndEffort(t *testing.T) {
	r := outcomeFixture(t)
	r.alsoRuns(t, effortCaps(true), "claude")
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, r.in)
	if err != nil {
		t.Fatal(err)
	}
	created = r.settle(t, created.ID)
	stages := []OutcomeStageInput{{Kind: "code", Tool: "claude", Model: "opus", Effort: "high"}, {Kind: "pr", Tool: "claude", Model: "opus", Effort: "high"}}
	added, err := r.s.AddPipelines(r.p.UserID, created.ID, AddPipelinesInput{Revision: 1, Confirmed: true, Sessions: []OutcomeSession{{Title: "Docs", Prompt: "Document it. Do not merge.", Stages: stages}}})
	if err != nil {
		t.Fatal(err)
	}
	docs := added.Sessions[len(added.Sessions)-1]
	if len(docs.Stages) != 2 || docs.Stages[0].Tool != "claude" || docs.Stages[0].Model != "opus" || docs.Stages[1].Effort != "high" || docs.AutoMerge {
		t.Fatalf("added pipeline: %+v", docs)
	}
	// What it is given is checked like a new outcome's: an effort the agent cannot take is refused and nothing is added.
	bad := []OutcomeStageInput{{Kind: "code", Tool: "opencode", Effort: "--yolo"}}
	var refused *Invalid
	if _, err := r.s.AddPipelines(r.p.UserID, created.ID, AddPipelinesInput{Revision: mustOutcome(t, r, created.ID).Revision, Confirmed: true, Sessions: []OutcomeSession{{Title: "More", Prompt: "Do it. Do not merge.", Stages: bad}}}); !errors.As(err, &refused) && !errors.Is(err, store.ErrGafferOutcomeBusy) {
		t.Fatalf("an effort that is not a name: %v", err)
	}
	if now := mustOutcome(t, r, created.ID); len(now.Sessions) != len(added.Sessions) {
		t.Fatalf("a refused pipeline was added: %+v", now.Sessions)
	}
}

func TestGafferReportsByItselfOncePerPipelineEventWhenAsked(t *testing.T) {
	r := outcomeFixture(t)
	var calls atomic.Int32
	r.reply = func(w http.ResponseWriter, req *http.Request) {
		calls.Add(1)
		args := `{"summary":"One pipeline did not start.","proposals":[]}`
		call, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"tool_calls": []any{map[string]any{"index": 0, "id": "r1", "type": "function", "function": map[string]any{"name": "report_outcome", "arguments": args}}}}, "finish_reason": "tool_calls"}}})
		fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", call)
	}
	r.starter.refuse["Export API"] = "That agent isn't installed on that machine."
	r.s.StartGoalSupervisor()
	// Not asked for: a pipeline that did not start brings no report.
	plain, err := r.s.CreateOutcome(r.p.UserID, r.in)
	if err != nil {
		t.Fatal(err)
	}
	r.settle(t, plain.ID)
	r.s.autoReports(context.Background())
	in := r.in
	in.AutoReport = true
	created, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil || !created.AutoReport {
		t.Fatalf("created: %+v %v", created, err)
	}
	r.settle(t, created.ID)
	deadline := time.Now().Add(10 * time.Second)
	var got store.GafferOutcome
	for time.Now().Before(deadline) {
		r.s.autoReports(context.Background())
		got = mustOutcome(t, r, created.ID)
		if got.Report != nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if got.Report == nil || !got.Report.Auto || got.Report.Text != "One pipeline did not start." || got.AutoReports != 1 || got.AutoReportedFor != "a:failed" {
		t.Fatalf("auto report: %+v", got)
	}
	// The same event is not reported twice, and the other outcome was never reported on.
	r.s.autoReports(context.Background())
	r.s.autoReports(context.Background())
	time.Sleep(200 * time.Millisecond)
	if calls.Load() != 1 || mustOutcome(t, r, plain.ID).Report != nil {
		t.Fatalf("model requests: %d", calls.Load())
	}
	if len(r.starter.asked()) != 4 {
		t.Fatalf("a report started something: %d launches", len(r.starter.asked()))
	}
}

// An approval asked for again under the same request ID, after its answer was
// lost, is answered with the outcome the first one started.
func TestAnOutcomeAskedForAgainUnderTheSameRequestIDStartsOnlyOne(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	r.in.RequestID = strings.Repeat("c", 32)
	first, err := r.s.CreateOutcome(r.p.UserID, r.in)
	if err != nil {
		t.Fatal(err)
	}
	r.settle(t, first.ID)
	again, err := r.s.CreateOutcome(r.p.UserID, r.in)
	if err != nil || again.ID != first.ID || first.ID != r.in.RequestID {
		t.Fatalf("asked again: %+v, %v", again, err)
	}
	if rows, err := r.st.GafferOutcomesFor(r.p.UserID); err != nil || len(rows) != 1 {
		t.Fatalf("outcomes: %d, %v", len(rows), err)
	}
	var in OutcomeInput
	if err := json.Unmarshal([]byte(`{"requestId":"`+r.in.RequestID+`"}`), &in); err != nil || in.RequestID != r.in.RequestID {
		t.Fatalf("a browser's request ID is not read: %+v, %v", in, err)
	}
}

// A report the provider's gate refused was never made, so its event is not
// marked as reported: it is asked for again once the gate is free.
func TestABusyProviderDoesNotUseUpAnAutomaticReport(t *testing.T) {
	r := outcomeFixture(t)
	r.reply = func(w http.ResponseWriter, req *http.Request) {
		args := `{"summary":"One pipeline did not start.","proposals":[]}`
		call, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"tool_calls": []any{map[string]any{"index": 0, "id": "r1", "type": "function", "function": map[string]any{"name": "report_outcome", "arguments": args}}}}, "finish_reason": "tool_calls"}}})
		fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", call)
	}
	r.starter.refuse["Export API"] = "That agent isn't installed on that machine."
	r.s.StartGoalSupervisor()
	in := r.in
	in.AutoReport = true
	// Busy from the start: the supervisor also asks for the report, as soon as the outcome settles.
	release := r.busyGate()
	defer release()
	created, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	r.settle(t, created.ID)
	for i := 0; i < 3; i++ {
		r.s.autoReports(context.Background())
		time.Sleep(50 * time.Millisecond)
	}
	if o := mustOutcome(t, r, created.ID); o.Report != nil || o.AutoReports > 1 {
		t.Fatalf("a refused report was counted or made: %+v", o)
	}
	release()
	deadline := time.Now().Add(10 * time.Second)
	var got store.GafferOutcome
	for time.Now().Before(deadline) && got.Report == nil {
		r.s.autoReports(context.Background())
		got = mustOutcome(t, r, created.ID)
		time.Sleep(50 * time.Millisecond)
	}
	if got.Report == nil || got.AutoReports != 1 || got.AutoReportedFor != "a:failed" {
		t.Fatalf("the report was not asked for again: %+v", got)
	}
}

func TestTheFirstStageIsToldItsBoundaryBeforeTheWholeBrief(t *testing.T) {
	item := store.GafferOutcomeSession{Title: "UI pass", Prompt: "Work in two phases: review the UI, then change it and raise a pull request.", Stages: []store.GafferOutcomeStage{{Kind: "plan"}, {Kind: "code"}, {Kind: "pr"}}}
	got, _ := stagePrompt(store.GafferOutcome{}, item, 0)
	at := strings.Index(got, item.Prompt)
	if !strings.HasPrefix(got, "You are doing ONE stage of a staged piece of work: the plan stage.") || at < 0 || strings.Index(got, "Change no code yet.") > at || !strings.Contains(got, "for context only") || !strings.Contains(got, "the written plan, as text in this session") || !strings.Contains(got, "The later stages (code, pr) are done separately") || !strings.HasSuffix(got, "Do not merge.") {
		t.Fatalf("plan prompt: %q", got)
	}
	last, _ := stagePrompt(store.GafferOutcome{}, store.GafferOutcomeSession{Prompt: "p", Stages: []store.GafferOutcomeStage{{Kind: "merge"}}}, 0)
	if strings.Contains(last, "later stages") || strings.HasSuffix(last, "Do not merge.") {
		t.Fatalf("merge prompt: %q", last)
	}
}

func TestThePersonMovesAPipelineOnWhateverTheStageGoalSays(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, pipelineInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	code := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" })
	// The stage's goal is stuck needing the person, as a drifted stage leaves it.
	g, err := r.st.GafferGoalFor(r.p.UserID, code.ConversationID)
	if err != nil {
		t.Fatal(err)
	}
	if err = r.st.ObserveGafferGoal(g, "needs_user", "Gaffer brought a question back to you.", 0); err != nil {
		t.Fatal(err)
	}
	if _, err = r.s.MovePipelineOn(r.p.UserID, created.ID, "zz", ""); err == nil {
		t.Fatal("an unknown pipeline was moved on")
	}
	if _, err = r.s.MovePipelineOn(r.p.UserID, created.ID, code.Key, ""); err != nil {
		t.Fatal(err)
	}
	review := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == 1 })
	if review.Stages[0].State != "done" || !strings.Contains(review.Stages[0].Summary, "The person moved this pipeline on") {
		t.Fatalf("moved on: %+v", review.Stages[0])
	}
	if next, err := r.st.GafferGoalFor(r.p.UserID, review.ConversationID); err != nil || next.State != "active" || !strings.Contains(next.Text, "\nStage: review\n") {
		t.Fatalf("next stage goal: %+v %v", next, err)
	}
	// The merge setting is theirs to change, per pipeline, at any time before it is done.
	on, err := r.s.SetPipelineAutoMerge(r.p.UserID, created.ID, code.Key, true, false)
	if err != nil || !on.Sessions[0].AutoMerge {
		t.Fatalf("auto-merge on: %+v %v", on, err)
	}
	off, err := r.s.SetPipelineAutoMerge(r.p.UserID, created.ID, code.Key, false, false)
	if err != nil || off.Sessions[0].AutoMerge {
		t.Fatalf("auto-merge off: %+v %v", off, err)
	}
	if _, err = r.s.SetPipelineAutoMerge(r.p.UserID, created.ID, "zz", true, false); err == nil {
		t.Fatal("an unknown pipeline's merge setting was changed")
	}
}

// Approving the plan allows the outcome's provider its sessions' text and
// code. Switched off afterwards they stay off: the next stage's session is
// started but not followed, and its pipeline says why.
func TestAStageStartDoesNotSwitchProviderAccessBackOn(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, pipelineInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	code := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" })
	o := r.settle(t, created.ID)
	allowed, err := r.st.GafferProviderFor(r.p.UserID, o.ProviderID)
	if err != nil || !allowed.AllowSessions || !allowed.AllowCode {
		t.Fatalf("approving the plan allows the provider: %+v %v", allowed, err)
	}
	in := inputFrom(allowed)
	in.AllowSessions, in.AllowCode, in.MakeDefault = false, false, true
	if _, err = r.s.Save(r.p, in); err != nil {
		t.Fatal(err)
	}
	if _, err = r.s.MovePipelineOn(r.p.UserID, created.ID, code.Key, "code"); err != nil {
		t.Fatal(err)
	}
	review := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool {
		return p.Stage == 1 && p.State != "advancing" && p.State != "starting"
	})
	if review.State != "unfollowed" || review.SessionID == "" || !strings.Contains(review.Note, "no longer allowed session text and code") {
		t.Fatalf("the next stage: %+v", review)
	}
	if after, err := r.st.GafferProviderFor(r.p.UserID, o.ProviderID); err != nil || after.AllowSessions || after.AllowCode {
		t.Fatalf("the provider after the next stage started: %+v %v", after, err)
	}
}

// A message sent again after its answer was lost is answered with the turn
// already saved, in a pipeline's own chat too, where the turn carries the
// messaging grant although the request asked for no relay.
func TestAMessageSentAgainInAPipelineChatGetsTheSavedTurnBack(t *testing.T) {
	r := outcomeFixture(t)
	r.reply = func(w http.ResponseWriter, req *http.Request) {
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Still on the plan.\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, pipelineInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	code := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" })
	c, err := r.st.GafferConversationFor(r.p.UserID, code.ConversationID)
	if err != nil {
		t.Fatal(err)
	}
	in := TurnInput{ID: strings.Repeat("8", 32), Revision: c.Revision, Text: "How is it going?"}
	if _, err = r.s.StartTurn(r.p.UserID, c.ID, in); err != nil {
		t.Fatal(err)
	}
	first := waitTurn(t, r.s, r.p.UserID, c.ID, in.ID)
	if first.State != "completed" || first.WorkerGrantRevision == 0 {
		t.Fatalf("first turn: %+v", first)
	}
	again, err := r.s.StartTurn(r.p.UserID, c.ID, in)
	if err != nil || again.ID != first.ID || again.Answer != first.Answer {
		t.Fatalf("the same message sent again: %+v, %v", again, err)
	}
}

func TestGafferChatMovesThePipelineOnWhenThePersonSaysContinue(t *testing.T) {
	r := outcomeFixture(t)
	log := recordAudit(r.s)
	var mu sync.Mutex
	var tools [][]string
	round := 0
	r.reply = func(w http.ResponseWriter, req *http.Request) {
		raw, _ := io.ReadAll(req.Body)
		var body struct {
			Tools []struct {
				Function struct {
					Name string `json:"name"`
				} `json:"function"`
			} `json:"tools"`
		}
		_ = json.Unmarshal(raw, &body)
		var names []string
		for _, tool := range body.Tools {
			names = append(names, tool.Function.Name)
		}
		mu.Lock()
		tools = append(tools, names)
		round++
		n := round
		mu.Unlock()
		if n == 1 {
			call, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"tool_calls": []any{map[string]any{"index": 0, "id": "m1", "type": "function", "function": map[string]any{"name": "move_on", "arguments": `{"note":"The plan text is missing; the person accepted that."}`}}}}, "finish_reason": "tool_calls"}}})
			fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", call)
			return
		}
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Moved on to review.\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	}
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, pipelineInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	code := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" })
	c, err := r.st.GafferConversationFor(r.p.UserID, code.ConversationID)
	if err != nil {
		t.Fatal(err)
	}
	id := strings.Repeat("9", 32)
	if _, err = r.s.StartTurn(r.p.UserID, c.ID, TurnInput{ID: id, Revision: c.Revision, Text: "Continue to next stage"}); err != nil {
		t.Fatal(err)
	}
	turn := waitTurn(t, r.s, r.p.UserID, c.ID, id)
	if turn.State != "completed" || !strings.Contains(turn.Answer, "Moved on to review.") {
		t.Fatalf("turn: %+v", turn)
	}
	review := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == 1 })
	if review.Stages[0].State != "done" || !strings.Contains(review.Stages[0].Summary, "The plan text is missing; the person accepted that.") {
		t.Fatalf("stage after the chat: %+v", review.Stages[0])
	}
	// A move made from the chat is in the activity log, and says it was the person's word.
	log.wait(t, "gaffer-stage-started code", "gaffer-stage-handed-over code chat", "gaffer-stage-started review", "gaffer-session-ended")
	mu.Lock()
	defer mu.Unlock()
	// The person's chat in a pipeline session is given both ways to act; the reporting round has none.
	if len(tools) < 2 || strings.Join(tools[0], ",") != "move_on,message_worker" || len(tools[1]) != 0 {
		t.Fatalf("tools offered: %v", tools)
	}
}

func TestThePersonSendsAPipelineBackAndTheStageIsDoneAgainInTheSameFolder(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, pipelineInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	code := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" })
	r.s.stageHandedOver(r.p.UserID, code.ConversationID, "Endpoint committed.", "gaffer")
	review := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == 1 })
	for name, bad := range map[string][2]string{"later stage": {"test", "Needs it."}, "no reason": {"code", "  "}, "unknown stage": {"deploy", "Why not."}} {
		if _, err := r.s.SendPipelineBack(r.p.UserID, created.ID, review.Key, bad[0], bad[1]); err == nil {
			t.Fatalf("%s was accepted", name)
		}
	}
	before := len(r.starter.asked())
	if _, err := r.s.SendPipelineBack(r.p.UserID, created.ID, review.Key, "code", "The export leaks other tenants' rows."); err != nil {
		t.Fatal(err)
	}
	again := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool {
		return p.State == "following" && p.Stage == 0 && p.SessionID != ""
	})
	asked := r.starter.asked()
	if len(asked) != before+1 {
		t.Fatalf("launches after sending back: %d, was %d", len(asked), before)
	}
	last := asked[len(asked)-1]
	if last.Dir != code.WorkDir || last.ProjectID != "" || last.RequestID == code.Stages[0].RequestID || again.SessionID == code.SessionID || again.SessionID == review.SessionID {
		t.Fatalf("stage done again: %+v piece %+v", last, again)
	}
	if !strings.Contains(last.Prompt, "sent back to it. Why: Sent back from the review stage. The export leaks other tenants' rows.") || !strings.HasPrefix(last.Prompt, "You are doing ONE stage of a staged piece of work: the code stage.") {
		t.Fatalf("prompt: %q", last.Prompt)
	}
	if again.Stages[0].State != "running" || again.Stages[1].State != "pending" || again.Stages[1].Summary != "" || again.Stages[1].RequestID == review.Stages[1].RequestID {
		t.Fatalf("stages after sending back: %+v", again.Stages)
	}
	// The stage it left has its goal closed; the stage done again has its own.
	if old, err := r.st.GafferGoalFor(r.p.UserID, review.ConversationID); err != nil || old.State != "stopped" {
		t.Fatalf("left stage goal: %+v %v", old, err)
	}
	if g, err := r.st.GafferGoalFor(r.p.UserID, again.ConversationID); err != nil || g.State != "active" || !strings.Contains(g.Text, "\nStage: code\n") {
		t.Fatalf("goal of the stage done again: %+v %v", g, err)
	}
}

func TestAStageKeepsWhatItsAgentReportedUsing(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	in := pipelineInput(r, false)
	created, err := r.s.CreateOutcome(r.p.UserID, in)
	if err != nil {
		t.Fatal(err)
	}
	code := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" })
	// Nothing reported yet: the stage says so rather than showing a zero.
	if o, err := r.s.Outcome(r.p.UserID, created.ID); err != nil || o.Sessions[0].Stages[0].AgentUsageReported {
		t.Fatalf("before any report: %+v %v", o.Sessions[0].Stages[0], err)
	}
	if err = r.st.AddTerminalSessionUsage(r.p.UserID, code.SessionID, 1000, 200, 5000, 40000, 200000); err != nil {
		t.Fatal(err)
	}
	live, err := r.s.Outcome(r.p.UserID, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if s := live.Sessions[0].Stages[0]; !s.AgentUsageReported || s.AgentInputTokens != 1000 || s.AgentOutputTokens != 200 || s.AgentCachedTokens != 5000 || s.ContextUsed != 40000 || s.ContextSize != 200000 {
		t.Fatalf("live stage usage: %+v", s)
	}
	r.s.stageHandedOver(r.p.UserID, code.ConversationID, "Committed.", "gaffer")
	review := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" && p.Stage == 1 })
	if review.SessionID == code.SessionID {
		t.Fatalf("the second stage has no session of its own: %+v", review)
	}
	if s := review.Stages[0]; !s.AgentUsageReported || s.AgentInputTokens != 1000 || s.AgentOutputTokens != 200 || s.AgentCachedTokens != 5000 {
		t.Fatalf("kept at hand-over: %+v", s)
	}
	// The second stage counts what its own session reports, from nothing.
	if err = r.st.AddTerminalSessionUsage(r.p.UserID, review.SessionID, 300, 50, 0, 90000, 200000); err != nil {
		t.Fatal(err)
	}
	after, err := r.s.Outcome(r.p.UserID, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if s := after.Sessions[0].Stages[1]; !s.AgentUsageReported || s.AgentInputTokens != 300 || s.AgentOutputTokens != 50 || s.AgentCachedTokens != 0 || s.ContextUsed != 90000 {
		t.Fatalf("second stage usage: %+v", s)
	}
	if s := after.Sessions[0].Stages[0]; s.AgentInputTokens != 1000 || s.ContextSize != 0 {
		t.Fatalf("first stage changed after its hand-over: %+v", s)
	}
}

func TestAFinishedOutcomeCanBeArchivedRestoredAndDeletedButARunningOneCannot(t *testing.T) {
	r := outcomeFixture(t)
	uid := r.p.UserID
	create := func(id string, state string) store.GafferOutcome {
		o, err := r.st.CreateGafferOutcomeFor(uid, store.GafferOutcome{ID: strings.Repeat(id, 32), Objective: "Ship it.", Sessions: []store.GafferOutcomeSession{{Key: "a", Title: "Part", Prompt: "Do it. Do not merge.", RequestID: strings.Repeat("8", 32)}}})
		if err != nil {
			t.Fatal(err)
		}
		o, err = r.st.UpdateGafferOutcomeFor(uid, o.ID, o.Revision, func(o *store.GafferOutcome) bool {
			o.State, o.Sessions[0].State = "settled", state
			return true
		})
		if err != nil {
			t.Fatal(err)
		}
		return o
	}
	running := create("1", "following")
	if _, err := r.s.ArchiveOutcome(uid, running.ID, running.Revision, true); !errors.Is(err, store.ErrGafferOutcomeActive) {
		t.Fatalf("archive of a running outcome: %v", err)
	}
	if err := r.s.DeleteOutcome(uid, running.ID, running.Revision); !errors.Is(err, store.ErrGafferOutcomeActive) {
		t.Fatalf("delete of a running outcome: %v", err)
	}
	done := create("2", "done")
	if _, err := r.s.ArchiveOutcome(uid, done.ID, done.Revision-1, true); !errors.Is(err, store.ErrGafferOutcomeBusy) {
		t.Fatalf("archive from a stale revision: %v", err)
	}
	archived, err := r.s.ArchiveOutcome(uid, done.ID, done.Revision, true)
	if err != nil || archived.ArchivedAt == 0 || archived.Report != done.Report {
		t.Fatalf("archive: %+v %v", archived, err)
	}
	restored, err := r.s.ArchiveOutcome(uid, done.ID, archived.Revision, false)
	if err != nil || restored.ArchivedAt != 0 {
		t.Fatalf("restore: %+v %v", restored, err)
	}
	if err := r.s.DeleteOutcome(uid, done.ID, restored.Revision); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.Outcome(uid, done.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("deleted outcome still readable: %v", err)
	}
	if _, err := r.s.Outcome(uid, running.ID); err != nil {
		t.Fatalf("the running outcome was lost: %v", err)
	}
}

// "Stop starting sessions" leaves a pipeline that was never started stored as
// waiting, which the page shows as not started. An outcome that reads as
// finished there can be archived and deleted.
func TestAStoppedOutcomeThatReadsFinishedCanBeArchivedAndDeleted(t *testing.T) {
	for _, put := range []string{"archive", "delete"} {
		t.Run(put, func(t *testing.T) {
			r := outcomeFixture(t)
			r.starter.hold, r.starter.entered = make(chan struct{}), make(chan struct{})
			r.starter.refuse["Export API"] = "No agent of that name on this machine."
			r.s.StartGoalSupervisor()
			created, err := r.s.CreateOutcome(r.p.UserID, r.in)
			if err != nil {
				t.Fatal(err)
			}
			<-r.starter.entered
			if _, err = r.s.StopOutcome(r.p.UserID, created.ID, mustOutcome(t, r, created.ID).Revision); err != nil {
				t.Fatal(err)
			}
			close(r.starter.hold)
			r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool {
				return p.State == "cancelled" && strings.Contains(p.Note, "No agent of that name")
			})
			view, err := r.s.Outcome(r.p.UserID, created.ID)
			if err != nil || !view.Finished() || view.Sessions[1].State != "cancelled" {
				t.Fatalf("the stopped outcome as the page reads it: %+v %v", view, err)
			}
			if put == "delete" {
				err = r.s.DeleteOutcome(r.p.UserID, created.ID, view.Revision)
			} else {
				_, err = r.s.ArchiveOutcome(r.p.UserID, created.ID, view.Revision, true)
			}
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestALongHandoverAndBriefKeepTheStagesBoundary(t *testing.T) {
	handover := strings.Repeat("Step: change web/src/lib/ClineSourceSelect.svelte. ", maxHandoverBytes/52)
	brief := strings.Repeat("The whole brief, for context. ", 7000/30)
	item := store.GafferOutcomeSession{Prompt: brief, Stage: 1, Stages: []store.GafferOutcomeStage{{Kind: "plan", State: "done", Summary: handover}, {Kind: "design"}, {Kind: "code"}}}
	got, _ := stagePrompt(store.GafferOutcome{}, item, 1)
	if len(got) > MaxOutcomePromptBytes || !utf8.ValidString(got) {
		t.Fatalf("prompt is %d bytes", len(got))
	}
	// The handover and the brief share the room, neither starving the other.
	if !strings.Contains(got, handover[:3000]) || !strings.Contains(got, brief[:3000]) {
		t.Fatal("the handover or the brief was cut to less than a fair share")
	}
	if !strings.Contains(got, "for context only") || !strings.Contains(got, "The later stages (code) are done separately") || !strings.HasSuffix(got, "Do not merge.") {
		t.Fatalf("the boundary was lost: …%q", got[len(got)-400:])
	}
}

// The images are added after the stage prompt is built, so the stage prompt
// must leave room for their line: at the limit the boundary and the images
// both still reach the machine.
func TestAStageAtTheLimitLeavesRoomForItsImages(t *testing.T) {
	brief := strings.Repeat("The whole brief, for context. ", MaxOutcomePromptBytes/31+1)
	item := store.GafferOutcomeSession{Prompt: brief, Stage: 1, Stages: []store.GafferOutcomeStage{{Kind: "plan", State: "done", Summary: "Plan done."}, {Kind: "code"}, {Kind: "pr"}}}
	images := []string{"/home/dev/launch-uploads/one.png", "/home/dev/launch-uploads/two.webp"}
	prompt, _ := stagePrompt(store.GafferOutcome{Images: images}, item, 1)
	if len(prompt) > MaxOutcomePromptBytes || !utf8.ValidString(prompt) {
		t.Fatalf("prompt is %d bytes", len(prompt))
	}
	if !strings.Contains(prompt, "Images: /home/dev/launch-uploads/one.png /home/dev/launch-uploads/two.webp") {
		t.Fatalf("the images were left out: …%q", prompt[len(prompt)-300:])
	}
	if !strings.Contains(prompt, "Do not merge.") {
		t.Fatalf("the boundary was lost: …%q", prompt[len(prompt)-400:])
	}
	if full := OutcomePromptImages(prompt, images); full != prompt {
		t.Fatalf("the launch would add the images again: %d bytes", len(full))
	}
}

func TestAHandoverMayCarryAWholePlan(t *testing.T) {
	plan := strings.Repeat("1. Change web/src/lib/ClineSourceSelect.svelte to list every source. ", 80)[:maxHandoverBytes-1]
	args, _ := json.Marshal(map[string]string{"summary": plan})
	summary, _, err := goalQuestion(elicore.ToolCall{ID: "h1", Name: "hand_over", Arguments: args})
	if err != nil || summary != plan {
		t.Fatalf("a %d-byte handover was refused: %v", len(plan), err)
	}
	// A question has less room, and one that overshoots still reaches the person.
	summary, _, err = goalQuestion(elicore.ToolCall{ID: "q1", Name: "ask_user", Arguments: args})
	if err != nil || len(summary) > 2000 || len(summary) < 1990 || !strings.HasPrefix(plan, strings.TrimSuffix(summary, "…")) || summary == plan {
		t.Fatalf("an over-long question was not clipped: %d bytes, %v", len(summary), err)
	}
	// Too long, and ending mid-character: clipped to fit, not refused.
	long, _ := json.Marshal(map[string]string{"summary": strings.Repeat("é", maxHandoverBytes)})
	summary, _, err = goalQuestion(elicore.ToolCall{ID: "h2", Name: "hand_over", Arguments: long})
	if err != nil || len(summary) > maxHandoverBytes || !strings.HasSuffix(summary, "…") || !utf8.ValidString(summary) {
		t.Fatalf("an over-long handover was not clipped: %d bytes, %v", len(summary), err)
	}
}

// Moving a pipeline on stays the person's call while the stage's agent still
// has work running, and the stage's record says that work stops with it.
func TestMovingOnWithBackgroundWorkSaysTheWorkStops(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, pipelineInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	code := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" })
	if err := r.st.SetTerminalChatAttentionFor(r.p.UserID, code.SessionID, time.Now().UnixMilli(), 0, "background", 0); err != nil {
		t.Fatal(err)
	}
	if _, err = r.s.MovePipelineOn(r.p.UserID, created.ID, code.Key, ""); err != nil {
		t.Fatal(err)
	}
	next := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.Stage == 1 })
	if summary := next.Stages[0].Summary; !strings.Contains(summary, "The person moved this pipeline on") || !strings.Contains(summary, "still running") {
		t.Fatalf("moved on with work running: %q", summary)
	}
}

// A review that ends in a hand-over while the stage's agent has work running
// (an instruction it relayed started a turn that left work going) does not end
// the stage: that would end the session and the work. It waits, and says so.
func TestAReviewDoesNotHandOverAStageWhoseWorkStillRuns(t *testing.T) {
	r := outcomeFixture(t)
	var mu sync.Mutex
	reviews := 0
	var held func()
	r.reply = func(w http.ResponseWriter, req *http.Request) {
		_, _ = io.ReadAll(req.Body)
		mu.Lock()
		reviews++
		hold := held
		mu.Unlock()
		if hold != nil {
			hold()
		}
		call, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"tool_calls": []any{map[string]any{"index": 0, "id": "h1", "type": "function", "function": map[string]any{"name": "hand_over", "arguments": `{"summary":"Endpoint and tests are in."}`}}}}, "finish_reason": "tool_calls"}}})
		fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", call)
	}
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, pipelineInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	code := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" })
	mu.Lock()
	held = func() {
		_ = r.st.SetTerminalChatAttentionFor(r.p.UserID, code.SessionID, time.Now().UnixMilli(), 0, "background", 0)
	}
	mu.Unlock()
	if err := r.st.AppendTerminalChatEventFor(r.p.UserID, code.SessionID, 1, time.Now().UnixMilli(), []byte(`{"kind":"agent","text":"Implemented the endpoint; tests pass."}`)); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		g, err := r.st.GafferGoalFor(r.p.UserID, code.ConversationID)
		mu.Lock()
		done := reviews > 0
		mu.Unlock()
		if done && err == nil && g.ActiveTurnID == "" && g.Note == workerBackgroundNote {
			break
		}
		if err == nil && g.State == "active" && g.ActiveTurnID == "" && !done {
			_ = r.st.ObserveGafferGoal(g, "active", "", 0)
		}
		r.s.wakeGoals()
		time.Sleep(50 * time.Millisecond)
	}
	g, _ := r.st.GafferGoalFor(r.p.UserID, code.ConversationID)
	if g.Note != workerBackgroundNote || g.State != "active" {
		t.Fatalf("goal after the review: %q %q", g.State, g.Note)
	}
	o, _ := r.st.GafferOutcomeFor(r.p.UserID, created.ID)
	for _, piece := range o.Sessions {
		if piece.Key == code.Key && (piece.Stage != 0 || piece.Stages[0].State == "done") {
			t.Fatalf("the stage was handed over with its work running: %+v", piece)
		}
	}
}

// Gaffer moving a pipeline on for the person, given the outcome's decisions,
// never stops work the stage's agent still has running: only the person may.
func TestGafferDoesNotMoveOnAStageWhoseWorkStillRuns(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, pipelineInput(r, false))
	if err != nil {
		t.Fatal(err)
	}
	code := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" })
	if err := r.st.SetTerminalChatAttentionFor(r.p.UserID, code.SessionID, time.Now().UnixMilli(), 0, "background", 0); err != nil {
		t.Fatal(err)
	}
	if err := r.s.movePipelineOn(r.p.UserID, code.ConversationID, "The decisions say carry on.", "auto"); err == nil || !strings.Contains(err.Error(), "still has work running") {
		t.Fatalf("auto move-on with work running: %v", err)
	}
	if piece := r.piece(t, created.ID, func(p store.GafferOutcomeSession) bool { return p.Key == code.Key }); piece.Stage != 0 || piece.Stages[0].State == "done" {
		t.Fatalf("moved on: %+v", piece)
	}
}

// follow starts n single-session pipelines, five to an outcome, and waits until
// Gaffer follows each of them. It returns the conversation of each goal.
func (r *outcomeRig) follow(t *testing.T, n int) []string {
	t.Helper()
	var cids []string
	for len(cids) < n {
		in := r.in
		in.Sessions = nil
		for i := 0; i < min(5, n-len(cids)); i++ {
			in.Sessions = append(in.Sessions, OutcomeSession{Title: fmt.Sprintf("Piece %d", len(cids)+i), Prompt: "Do this piece of the work. Do not merge."})
		}
		o, err := r.s.CreateOutcome(r.p.UserID, in)
		if err != nil {
			t.Fatal(err)
		}
		for _, piece := range r.settle(t, o.ID).Sessions {
			if piece.State != "following" {
				t.Fatalf("pipeline not followed: %+v", piece)
			}
			cids = append(cids, piece.ConversationID)
		}
	}
	return cids
}

// control pauses or resumes the goal of a conversation, as its owner does.
func (r *outcomeRig) control(t *testing.T, cid, action string) {
	t.Helper()
	v, err := r.s.Goal(r.p.UserID, cid)
	if err != nil || v.Goal == nil {
		t.Fatal(v, err)
	}
	if _, err = r.s.ControlGoal(r.p.UserID, cid, v.Goal.Revision, action, v.Pins, true); err != nil {
		t.Fatal(err)
	}
}

// Gaffer follows at most ten sessions at once. A plan with more pipelines than
// the account has room for is refused when it is approved, not after its
// agents have started with nobody looking after them.
func TestAPlanWithMorePipelinesThanRoomIsRefusedAndOneThatFitsIsNot(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	r.follow(t, store.MaxActiveGafferGoals-1)
	_, err := r.s.CreateOutcome(r.p.UserID, r.in)
	var bad *Invalid
	if !errors.As(err, &bad) || bad.Field != "sessions" || !strings.Contains(bad.Message, "no room for 2 more") {
		t.Fatalf("two pipelines with room for one: %v", err)
	}
	if rows, err := r.st.GafferOutcomesFor(r.p.UserID); err != nil || len(rows) != 2 {
		t.Fatalf("a refused plan left an outcome behind: %d, %v", len(rows), err)
	}
	r.in.Sessions = r.in.Sessions[:1]
	o, err := r.s.CreateOutcome(r.p.UserID, r.in)
	if err != nil {
		t.Fatalf("one pipeline with room for one: %v", err)
	}
	o = r.settle(t, o.ID)
	// Every place is taken now: a pipeline added to the outcome has none.
	_, err = r.s.AddPipelines(r.p.UserID, o.ID, AddPipelinesInput{Revision: o.Revision, Sessions: []OutcomeSession{{Title: "One more", Prompt: "Do one more piece."}}, Confirmed: true})
	if !errors.As(err, &bad) || bad.Field != "sessions" || !strings.Contains(bad.Message, "no room for 1 more") {
		t.Fatalf("a pipeline added with no room left: %v", err)
	}
}

// A pipeline that finds Gaffer full does not start an agent nobody would
// follow: it says why and waits, and starts when a goal is paused.
func TestAPipelineWithNoRoomWaitsInsteadOfStartingAnAgentNobodyFollows(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	goals := r.follow(t, store.MaxActiveGafferGoals)
	r.control(t, goals[0], "pause")
	// The controller starts nothing while fenced, so the plan is approved with
	// room and finds it taken by the time it is carried on.
	if _, err := r.st.SetFence(""); err != nil {
		t.Fatal(err)
	}
	r.in.Sessions = r.in.Sessions[:1]
	o, err := r.s.CreateOutcome(r.p.UserID, r.in)
	if err != nil {
		t.Fatal(err)
	}
	r.control(t, goals[0], "resume")
	asked := len(r.starter.asked())
	if _, err := r.st.LiftFence(); err != nil {
		t.Fatal(err)
	}
	r.s.wakeOutcomes()
	waiting := r.piece(t, o.ID, func(p store.GafferOutcomeSession) bool { return strings.HasPrefix(p.Note, "Waiting for room") })
	time.Sleep(100 * time.Millisecond)
	if waiting.State != "waiting" || len(r.starter.asked()) != asked {
		t.Fatalf("a pipeline with no room: %+v, %d launches, was %d", waiting, len(r.starter.asked()), asked)
	}
	r.control(t, goals[0], "pause")
	r.piece(t, o.ID, func(p store.GafferOutcomeSession) bool { return p.State == "following" })
}

func TestAFinishedPipelineCanBePutAwayWhileItsOutcomeStillWorks(t *testing.T) {
	r := outcomeFixture(t)
	uid := r.p.UserID
	o, err := r.st.CreateGafferOutcomeFor(uid, store.GafferOutcome{ID: strings.Repeat("7", 32), Objective: "Ship it.", Sessions: []store.GafferOutcomeSession{
		{Key: "a", Title: "Done part", Prompt: "Do it. Do not merge.", RequestID: strings.Repeat("8", 32)},
		{Key: "b", Title: "Working part", Prompt: "Do it. Do not merge.", RequestID: strings.Repeat("9", 32)},
	}})
	if err != nil {
		t.Fatal(err)
	}
	o, err = r.st.UpdateGafferOutcomeFor(uid, o.ID, o.Revision, func(o *store.GafferOutcome) bool {
		o.State, o.Sessions[0].State, o.Sessions[1].State = "settled", "done", "following"
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.ArchivePipeline(uid, o.ID, "b", o.Revision, true); !errors.Is(err, store.ErrGafferOutcomeActive) {
		t.Fatalf("archive of a moving pipeline: %v", err)
	}
	archived, err := r.s.ArchivePipeline(uid, o.ID, "a", o.Revision, true)
	if err != nil || archived.Sessions[0].ArchivedAt == 0 || archived.Sessions[1].ArchivedAt != 0 {
		t.Fatalf("archive: %+v %v", archived, err)
	}
	restored, err := r.s.ArchivePipeline(uid, o.ID, "a", archived.Revision, false)
	if err != nil || restored.Sessions[0].ArchivedAt != 0 {
		t.Fatalf("restore: %+v %v", restored, err)
	}
	if err := r.s.DeletePipeline(uid, o.ID, "b", restored.Revision); !errors.Is(err, store.ErrGafferOutcomeActive) {
		t.Fatalf("delete of a moving pipeline: %v", err)
	}
	if err := r.s.DeletePipeline(uid, o.ID, "a", restored.Revision); err != nil {
		t.Fatal(err)
	}
	gone, err := r.s.Outcome(uid, o.ID)
	if err != nil || len(gone.Sessions) != 1 || gone.Sessions[0].Key != "b" {
		t.Fatalf("after deleting one pipeline: %+v %v", gone, err)
	}
	// Deleting the last pipeline takes the now-empty outcome with it.
	if _, err := r.st.UpdateGafferOutcomeFor(uid, o.ID, gone.Revision, func(o *store.GafferOutcome) bool {
		o.Sessions[0].State = "done"
		return true
	}); err != nil {
		t.Fatal(err)
	}
	last, err := r.s.Outcome(uid, o.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.s.DeletePipeline(uid, o.ID, "b", last.Revision); err != nil {
		t.Fatal(err)
	}
	if _, err := r.s.Outcome(uid, o.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("empty outcome was kept: %v", err)
	}
}

func TestAnAddedPipelineGetsAKeyNoPipelineHasUsed(t *testing.T) {
	r := outcomeFixture(t)
	r.s.StartGoalSupervisor()
	created, err := r.s.CreateOutcome(r.p.UserID, r.in)
	if err != nil {
		t.Fatal(err)
	}
	created = r.settle(t, created.ID)
	o, err := r.st.UpdateGafferOutcomeFor(r.p.UserID, created.ID, created.Revision, func(o *store.GafferOutcome) bool {
		o.State = "settled"
		for i := range o.Sessions {
			o.Sessions[i].State = "done"
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(o.UsedKeys) != 2 || o.UsedKeys[0] != "a" || o.UsedKeys[1] != "b" {
		t.Fatalf("keys handed out by creation: %v", o.UsedKeys)
	}
	if err := r.s.DeletePipeline(r.p.UserID, o.ID, "a", o.Revision); err != nil {
		t.Fatal(err)
	}
	after := mustOutcome(t, r, o.ID)
	added, err := r.s.AddPipelines(r.p.UserID, o.ID, AddPipelinesInput{Revision: after.Revision, Confirmed: true, Sessions: []OutcomeSession{{Title: "Third part", Prompt: "Do it. Do not merge."}}})
	if err != nil {
		t.Fatal(err)
	}
	keys := outcomeSessionKeys(added.Sessions)
	if len(keys) != 2 || keys[0] != "b" || keys[1] != "c" {
		t.Fatalf("a key was reused: %v (used %v)", keys, added.UsedKeys)
	}
	if len(added.UsedKeys) != 3 || added.UsedKeys[0] != "a" || added.UsedKeys[1] != "b" || added.UsedKeys[2] != "c" {
		t.Fatalf("used keys after add: %v", added.UsedKeys)
	}
}
