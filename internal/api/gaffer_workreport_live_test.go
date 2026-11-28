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

func (f *folderMachine) OutcomeWorkState(_ context.Context, _ int64, _, dir string, _ bool) (terminalproto.InspectResult, error) {
	f.mu.Lock()
	f.asked = append(f.asked, dir)
	f.mu.Unlock()
	if head, ok := f.heads[dir]; ok {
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
	st, err := store.Open(t.TempDir())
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
