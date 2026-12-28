package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/eyupio/reet.sh/internal/meta"
	"github.com/eyupio/reet.sh/internal/sealed"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/store/storetest"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// folderMachine answers the delivery review's read for the folders it knows
// and fails for any other, as an offline machine does. It records which
// folders were asked.
type folderMachine struct {
	outcomeStarter
	heads map[string]string
	mu    sync.Mutex
	asked []string
}

func (f *folderMachine) OutcomeWorkState(_ context.Context, _ int64, _, dir string, _ bool, _ []string, _ int) (terminalproto.InspectResult, error) {
	f.mu.Lock()
	f.asked = append(f.asked, dir)
	f.mu.Unlock()
	if head, ok := f.heads[dir]; ok && head == "" {
		return terminalproto.InspectResult{Reason: "not_repo"}, nil // a plain folder
	} else if ok {
		return terminalproto.InspectResult{Repo: true, Branch: "reet/export", Head: head}, nil
	}
	return terminalproto.InspectResult{}, errors.New("offline")
}

// liveReportOutcome has three pipelines with one criterion each, passed on
// the commit the branch is at: two waiting for the delivery review (one on a
// folder the machine answers for, one it does not) and one still at work.
func liveReportOutcome(t *testing.T, st *store.Store, uid int64) store.GafferOutcome {
	t.Helper()
	head := strings.Repeat("a", 40)
	piece := func(key, title, dir string) store.GafferOutcomeSession {
		return store.GafferOutcomeSession{Key: key, Title: title, Prompt: "Do it.", RequestID: strings.Repeat(key, 32), WorkDir: dir,
			Criteria: []store.GafferCriterion{{ID: strings.Repeat(key, 32), Text: "It works for " + title + ".", Revision: 1}}, CriteriaRevision: 1,
			Evidence: []store.GafferEvidence{{ID: strings.Repeat("e", 31) + key, CriterionID: strings.Repeat(key, 32), Kind: "note", Verdict: "passed", Text: "Tried it.", CriteriaRevision: 1, Commit: head}},
			Stages:   []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", State: "done"}}}
	}
	o, err := st.CreateGafferOutcomeFor(uid, store.GafferOutcome{ID: strings.Repeat("f", 32), Objective: "Ship CSV export.", AgentID: "machine-1", ProjectID: "project-1", Dir: "/work/billing", Tool: "opencode", MaxReviews: 8, Hours: 24,
		Sessions: []store.GafferOutcomeSession{piece("a", "Online", "/work/online"), piece("b", "Offline", "/work/offline"), piece("c", "Working", "/work/working")}})
	if err != nil {
		t.Fatal(err)
	}
	o, err = st.UpdateGafferOutcomeFor(uid, o.ID, o.Revision, func(o *store.GafferOutcome) bool {
		o.State = "following"
		o.Sessions[0].State, o.Sessions[1].State, o.Sessions[2].State = "delivery_review", "delivery_review", "following"
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// checkLiveReport is the rule of Review Focus 3: the pipeline the machine
// answers for prints live statuses and the live footer; the one it fails for
// prints what was recorded, with the recorded footer; the one still at work is
// not asked at all.
func checkLiveReport(t *testing.T, report string, machine *folderMachine) {
	t.Helper()
	section := func(title string) string {
		_, rest, _ := strings.Cut(report, "## Pipeline: "+title+"\n")
		rest, _, _ = strings.Cut(rest, "\n## Pipeline:")
		return rest
	}
	if s := section("Online"); !strings.Contains(s, "- [passed] It works for Online.\nStatuses are live, read from the branch just now.\n") {
		t.Errorf("online:\n%s", s)
	}
	if s := section("Offline"); !strings.Contains(s, "\nStatuses are as last recorded; the delivery review in reet is the live view.\n") || strings.Contains(s, "are live") {
		t.Errorf("offline:\n%s", s)
	}
	if s := section("Working"); !strings.Contains(s, "as last recorded") {
		t.Errorf("working:\n%s", s)
	}
	machine.mu.Lock()
	defer machine.mu.Unlock()
	if strings.Join(machine.asked, ",") != "/work/offline,/work/online" && strings.Join(machine.asked, ",") != "/work/online,/work/offline" {
		t.Errorf("asked: %v", machine.asked)
	}
	machine.asked = nil
}

func TestWorkReportRouteReadsCriteriaLive(t *testing.T) {
	st, err := storetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	seal, _ := sealed.NewSealer(strings.Repeat("gaffer-test-", 8), "test")
	h := New(st, meta.Fetcher{}, "bootstrap", WithAuthMode(AuthAccounts), WithPublicURL("http://localhost:8080"), WithGafferProviders(seal))
	srv := httptest.NewServer(h)
	t.Cleanup(func() { srv.Close(); h.Close(); st.Close() })
	owner := &http.Client{Jar: mustJar(t)}
	if code, _ := gafferClient(t, owner, srv, "POST", "/api/v2/auth/setup", `{"name":"Owner","email":"owner@example.test","password":"long-enough-password"}`, "X-Reet-Token", "bootstrap"); code != 200 {
		t.Fatalf("setup %d", code)
	}
	machine := &folderMachine{outcomeStarter: outcomeStarter{h.s}, heads: map[string]string{"/work/online": strings.Repeat("a", 40)}}
	h.s.gafferProviders.SetSessionStarter(machine)
	o := liveReportOutcome(t, st, 1)
	code, report := gafferClient(t, owner, srv, "GET", "/api/v2/gaffer/outcomes/"+o.ID+"/work-report", "")
	if code != 200 {
		t.Fatalf("%d %s", code, report)
	}
	checkLiveReport(t, report, machine)
}

func TestMCPWorkReportReadsCriteriaLive(t *testing.T) {
	t.Parallel()
	s, user, write, _, _ := factoryMCPPathways(t)
	machine := &folderMachine{outcomeStarter: outcomeStarter{s}, heads: map[string]string{"/work/online": strings.Repeat("a", 40)}}
	s.gafferProviders.SetSessionStarter(machine)
	o := liveReportOutcome(t, s.st, user.ID)
	out, err := s.executeMCPFactory(context.Background(), write, "reet_get_work_report", map[string]any{"outcome_id": o.ID})
	if err != nil {
		t.Fatal(err)
	}
	checkLiveReport(t, out["report"].(string), machine)
}

// recordedReportOutcome has pipelines no machine is asked about or can answer
// for, each with one criterion and recorded evidence: one waiting for its
// delivery review with nothing started since its pass, one at work with a
// needs_work verdict, and one whose work started again after its pass.
func recordedReportOutcome(t *testing.T, st *store.Store, uid int64) store.GafferOutcome {
	t.Helper()
	piece := func(key, title, verdict string, startedAt int64) store.GafferOutcomeSession {
		return store.GafferOutcomeSession{Key: key, Title: title, Prompt: "Do it.", RequestID: strings.Repeat(key, 32), WorkDir: "/work/" + key,
			Criteria: []store.GafferCriterion{{ID: strings.Repeat(key, 32), Text: "It works for " + title + ".", Revision: 1}}, CriteriaRevision: 1,
			Evidence: []store.GafferEvidence{{ID: strings.Repeat("e", 31) + key, CriterionID: strings.Repeat(key, 32), Kind: "note", Verdict: verdict, Text: "Tried it.", CriteriaRevision: 1, Commit: strings.Repeat("a", 40), At: 100}},
			Stages:   []store.GafferOutcomeStage{{Kind: "code", Tool: "opencode", StartedAt: startedAt}}}
	}
	o, err := st.CreateGafferOutcomeFor(uid, store.GafferOutcome{ID: strings.Repeat("d", 32), Objective: "Ship CSV export.", AgentID: "machine-1", ProjectID: "project-1", Dir: "/work/billing", Tool: "opencode", MaxReviews: 8, Hours: 24,
		Sessions: []store.GafferOutcomeSession{piece("a", "Waiting", "passed", 50), piece("b", "Needs work", "needs_work", 200), piece("c", "Resumed", "passed", 200)}})
	if err != nil {
		t.Fatal(err)
	}
	o, err = st.UpdateGafferOutcomeFor(uid, o.ID, o.Revision, func(o *store.GafferOutcome) bool {
		o.State = "following"
		o.Sessions[0].State, o.Sessions[1].State, o.Sessions[2].State = "delivery_review", "following", "following"
		for i := range o.Sessions {
			o.Sessions[i].Stages[0].StartedAt = []int64{50, 200, 200}[i]
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	return o
}

// The recorded statuses follow the report's own rule, read from the evidence
// saved for the outcome: the ordinary outcome read leaves the evidence out.
func checkRecordedReport(t *testing.T, report string) {
	t.Helper()
	for _, want := range []string{"- [passed] It works for Waiting.\n", "- [needs_work] It works for Needs work.\n", "- [unverified] It works for Resumed.\n"} {
		if !strings.Contains(report, want) {
			t.Errorf("the report lacks %q:\n%s", want, report)
		}
	}
	if strings.Contains(report, "are live") || strings.Count(report, "Statuses are as last recorded") != 3 {
		t.Errorf("footers:\n%s", report)
	}
}

func TestWorkReportRoutePrintsRecordedStatuses(t *testing.T) {
	st, srv, owner := templateServer(t)
	o := recordedReportOutcome(t, st, 1)
	code, report := gafferClient(t, owner, srv, "GET", "/api/v2/gaffer/outcomes/"+o.ID+"/work-report", "")
	if code != 200 {
		t.Fatalf("%d %s", code, report)
	}
	checkRecordedReport(t, report)
	// The outcome as the Factory page reads it still carries no evidence.
	if code, body := gafferClient(t, owner, srv, "GET", "/api/v2/gaffer/outcomes/"+o.ID, ""); code != 200 || strings.Contains(body, "Tried it.") {
		t.Fatalf("the outcome read: %d %.200s", code, body)
	}
}

func TestMCPWorkReportPrintsRecordedStatuses(t *testing.T) {
	t.Parallel()
	s, user, write, _, _ := factoryMCPPathways(t)
	o := recordedReportOutcome(t, s.st, user.ID)
	out, err := s.executeMCPFactory(context.Background(), write, "reet_get_work_report", map[string]any{"outcome_id": o.ID})
	if err != nil {
		t.Fatal(err)
	}
	checkRecordedReport(t, out["report"].(string))
}

// A project folder that is not a repository has no branch: its review is
// decided without a commit, and the report does not call its statuses live.
func TestWorkReportOfAPlainFolderIsNotLive(t *testing.T) {
	st, err := storetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	seal, _ := sealed.NewSealer(strings.Repeat("gaffer-test-", 8), "test")
	h := New(st, meta.Fetcher{}, "bootstrap", WithAuthMode(AuthAccounts), WithPublicURL("http://localhost:8080"), WithGafferProviders(seal))
	srv := httptest.NewServer(h)
	t.Cleanup(func() { srv.Close(); h.Close(); st.Close() })
	owner := &http.Client{Jar: mustJar(t)}
	if code, _ := gafferClient(t, owner, srv, "POST", "/api/v2/auth/setup", `{"name":"Owner","email":"owner@example.test","password":"long-enough-password"}`, "X-Reet-Token", "bootstrap"); code != 200 {
		t.Fatalf("setup %d", code)
	}
	machine := &folderMachine{outcomeStarter: outcomeStarter{h.s}, heads: map[string]string{"/work/online": ""}}
	h.s.gafferProviders.SetSessionStarter(machine)
	project, err := st.CreateFolderProjectFor(1, store.FolderProject{Host: "machine-1", Dir: "/work/notes", Name: "notes", IsRepo: false})
	if err != nil {
		t.Fatal(err)
	}
	o := liveReportOutcome(t, st, 1)
	if _, err := st.UpdateGafferOutcomeFor(1, o.ID, o.Revision, func(o *store.GafferOutcome) bool { o.ProjectID = project.ID; return true }); err != nil {
		t.Fatal(err)
	}
	code, report := gafferClient(t, owner, srv, "GET", "/api/v2/gaffer/outcomes/"+o.ID+"/work-report", "")
	if code != 200 || strings.Contains(report, "are live") || strings.Count(report, "Statuses are as last recorded") != 3 {
		t.Fatalf("%d %s", code, report)
	}
	if machine.asked == nil {
		t.Fatal("the plain folder was not asked")
	}
}

// Over MCP the criteria go where reet_get_factory_outcome gives them: to a
// management connection, which also has them read live. Another connection
// is told they exist and is given neither their wording nor their statuses.
func TestMCPWorkReportGivesCriteriaToAManagementConnectionOnly(t *testing.T) {
	t.Parallel()
	s, user, write, _, _ := factoryMCPPathways(t)
	machine := &folderMachine{outcomeStarter: outcomeStarter{s}, heads: map[string]string{"/work/online": strings.Repeat("a", 40)}}
	s.gafferProviders.SetSessionStarter(machine)
	o := liveReportOutcome(t, s.st, user.ID)
	read := mcpAccess{User: write.User, Connection: store.MCPConnection{ID: 3, Name: "reader", Scope: "read"}}
	out, err := s.executeMCPFactory(context.Background(), read, "reet_get_work_report", map[string]any{"outcome_id": o.ID})
	if err != nil {
		t.Fatal(err)
	}
	report := out["report"].(string)
	if strings.Contains(report, "It works for") || strings.Contains(report, "Statuses are") || strings.Count(report, "### Criteria\nThis pipeline has acceptance criteria; they are given only to a connection with management scope.\n") != 3 {
		t.Fatalf("read connection:\n%s", report)
	}
	if len(machine.asked) != 0 {
		t.Fatalf("the machine was asked for a read connection: %v", machine.asked)
	}
	out, err = s.executeMCPFactory(context.Background(), write, "reet_get_work_report", map[string]any{"outcome_id": o.ID})
	if err != nil {
		t.Fatal(err)
	}
	checkLiveReport(t, out["report"].(string), machine)
}
