package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/notify"
	"github.com/eyupio/reet.sh/internal/sealed"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// The intake's ship gate for stage 5: one labelled issue is read again and
// again, edited, unlabelled, paused, restarted and cut off from its machine,
// and it is still one outcome, whose one pipeline starts each stage once and
// is told once to raise a pull request that closes the issue.
func TestOneIssueBecomesOneOutcomeThroughEveryFailureOfTheIntake(t *testing.T) {
	t.Parallel() // it waits for the queue's own recheck twice, ten seconds each
	caps := startCaps()
	caps.RepoIssues, caps.Worktree, caps.ACPWorktree, caps.BaseFresh = true, true, true, true
	f := browseAPIFixture(t, caps)
	seal, err := sealed.NewSealer(strings.Repeat("gaffer-test-", 8), "test")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.srv.Close() })
	var project store.FolderProject
	restart := func() {
		t.Helper()
		f.srv.Close()
		f.srv = New(f.st, deadFetcher(t), "", WithAuthMode(AuthAccounts), WithRemoteTerminals(true), WithPublicURL("https://reet.example"), WithNotify(&notify.Service{Store: f.st}), WithGafferProviders(seal))
		// The new server reads at once, before its machine is back: that read is over before the test's own.
		for deadline := time.Now().Add(time.Minute); project.ID != ""; time.Sleep(time.Millisecond) {
			f.srv.s.issues.mu.Lock()
			problem := f.srv.s.issues.last[project.ID].problem
			f.srv.s.issues.mu.Unlock()
			if problem != "" {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("a restarted server read no issues")
			}
		}
		f.connect(t, f.agent, caps)
	}
	f.create = func(in terminalproto.Create) terminalproto.Body {
		running := terminalproto.SessionChanged{State: terminalproto.Running, ACPSessionID: modeTestACPID}
		if in.Worktree != "" {
			running.WorktreePath, running.WorktreeRepo = "/home/tester/.reet/worktrees/"+in.Project+"/site/"+in.Worktree, "site"
		}
		return running
	}

	// GitHub, as the machine's gh reads it.
	var mu sync.Mutex
	issue := terminalproto.RepoIssue{Number: 9, Title: "Export", Author: "ada", UpdatedAt: 5, Open: true, Labelled: true, Text: "Please add it."}
	github := func(change func(*terminalproto.RepoIssue)) {
		mu.Lock()
		defer mu.Unlock()
		issue.UpdatedAt++
		change(&issue)
	}
	f.answering(func(body terminalproto.Body) terminalproto.Body {
		mu.Lock()
		defer mu.Unlock()
		if ask, ok := body.(terminalproto.RepoIssues); !ok {
			return terminalproto.InspectResult{Reason: "not_repo"}
		} else if ask.Number == 0 && !issue.Labelled {
			return terminalproto.RepoIssuesResult{}
		}
		return terminalproto.RepoIssuesResult{Issues: []terminalproto.RepoIssue{issue}}
	})
	restart()
	brains := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(brains.Close)
	if _, err := f.srv.s.gafferProviders.Save(gaffer.Principal{UserID: f.uid, CanUseLocal: true}, gaffer.Input{Name: "Brains", Kind: "openai_compatible", BaseURL: brains.URL, LocalOnly: true, Enabled: true, MakeDefault: true, Model: "fake-model"}); err != nil {
		t.Fatal(err)
	}
	project = issueProject(t, f)

	// read reads GitHub twice, and says which issues wait and what changed.
	read := func() (waiting int, changed string) {
		t.Helper()
		f.srv.s.readIssues(time.Now())
		f.srv.s.readIssues(time.Now())
		v := f.issueList(t)
		for _, c := range v.Changed {
			changed += strings.Join(c.What, " ")
		}
		return len(v.Issues), changed
	}
	is := func(when string, wantWaiting int, wantChanged string) {
		t.Helper()
		if waiting, changed := read(); waiting != wantWaiting || changed != wantChanged {
			t.Fatalf("%s: %d waiting, changed %q; want %d, %q", when, waiting, changed, wantWaiting, wantChanged)
		}
	}
	launches := func() (out []terminalproto.Create) {
		for _, body := range f.sentRequests() {
			if c, ok := body.(terminalproto.Create); ok {
				out = append(out, c)
			}
		}
		return out
	}
	// Each stage has a model of its own, so each has a session of its own.
	stage := func(kind string) map[string]any {
		return map[string]any{"kind": kind, "tool": "opencode", "model": "fake/" + kind}
	}
	// start is the person's own: the issue read whole, and its outcome approved.
	start := func(request string) (int, map[string]any) {
		t.Helper()
		code, whole, raw := f.get(t, f.cookie, "/api/v2/gaffer/issues/9?repo=acme/site")
		if code != 200 {
			t.Fatal(code, raw)
		}
		body, _ := json.Marshal(map[string]any{"requestId": strings.Repeat(request, 32), "objective": whole["title"], "projectId": whole["projectId"], "tool": "opencode", "maxReviews": 8, "hours": 24, "confirmed": true,
			"issue":    map[string]any{"repo": whole["repo"], "number": whole["number"], "title": whole["title"], "revision": whole["revision"]},
			"sessions": []any{map[string]any{"title": "Export", "prompt": whole["text"], "stages": []any{stage("code"), stage("review"), stage("pr")}}}})
		return f.ask(t, "POST", "/api/v2/gaffer/outcomes", string(body))
	}
	pause := func(on string) {
		t.Helper()
		if code, out := f.ask(t, "PUT", "/api/v2/gaffer/queue", `{"paused":`+on+`}`); code != 200 {
			t.Fatal(code, out)
		}
	}
	var id string
	at := func(want func(store.GafferOutcomeSession) bool) store.GafferOutcomeSession {
		t.Helper()
		for deadline := time.Now().Add(time.Minute); ; time.Sleep(10 * time.Millisecond) {
			o, err := f.st.GafferOutcomeFor(f.uid, id)
			if err != nil {
				t.Fatal(err)
			}
			if want(o.Sessions[0]) {
				return o.Sessions[0]
			}
			if time.Now().After(deadline) {
				t.Fatalf("the pipeline stays at %+v", o.Sessions[0])
			}
		}
	}
	working := func(stage int) func(store.GafferOutcomeSession) bool {
		return func(p store.GafferOutcomeSession) bool { return p.Stage == stage && p.State == "following" }
	}
	moveOn := func(stage string) {
		t.Helper()
		if code, out := f.ask(t, "POST", "/api/v2/gaffer/outcomes/"+id+"/sessions/a/advance", `{"confirmed":true,"stage":"`+stage+`"}`); code != 200 {
			t.Fatal(stage, code, out)
		}
	}

	// Read again and again, and after a restart, it waits once and starts nothing.
	is("read", 1, "")
	restart()
	is("after a restart", 1, "")
	if n := len(launches()); n != 0 {
		t.Fatal("reading started", n)
	}

	// Started while the queue is paused, it is an outcome that waits, and is no issue to start any more.
	pause("true")
	code, made := start("a")
	if code/100 != 2 {
		t.Fatal(code, made)
	}
	id, _ = made["id"].(string)
	at(func(p store.GafferOutcomeSession) bool { return p.State == "waiting" })
	is("started", 0, "")
	if code, out := start("b"); code != 409 || !strings.Contains(out["error"].(string), "already started from that GitHub issue") {
		t.Fatal("started twice:", code, out)
	}

	// Edited, then a restart, still paused: the page says so again and nothing starts.
	github(func(i *terminalproto.RepoIssue) { i.Text = "Please add it, as CSV." })
	is("edited", 0, "edited")
	restart()
	is("edited, after a restart", 0, "edited")
	if n := len(launches()); n != 0 {
		t.Fatal("a paused queue started", n)
	}
	pause("false")
	at(working(0))

	// The label goes and comes back: work goes on, and the issue is not offered again.
	github(func(i *terminalproto.RepoIssue) { i.Labelled = false })
	is("unlabelled", 0, "edited unlabelled")
	github(func(i *terminalproto.RepoIssue) { i.Labelled = true })
	is("labelled again", 0, "edited")
	moveOn("code")
	at(working(1))

	// The machine goes away: the next stage waits for it, the page says it cannot read, and what it said stays.
	f.peers[f.agent].Close()
	moveOn("review")
	is("away", 0, "edited")
	if v := f.issueList(t); !strings.Contains(v.Problem, "offline") {
		t.Fatalf("%+v", v)
	}
	at(func(p store.GafferOutcomeSession) bool {
		return p.State == "waiting" && strings.Contains(p.Note, "not connected")
	})
	if n := len(launches()); n != 2 {
		t.Fatal("sessions started with the machine away:", n)
	}
	f.connect(t, f.agent, caps)
	at(working(2))
	restart()
	moveOn("pr")
	at(func(p store.GafferOutcomeSession) bool { return p.State == "done" })

	// One outcome, each stage once, and one agent told to close the issue. Finished, it is still not offered again.
	is("done", 0, "")
	if code, _ := start("c"); code != 409 {
		t.Fatal("started again once done:", code)
	}
	all, err := f.st.GafferOutcomesFor(f.uid)
	if err != nil || len(all) != 1 || len(all[0].Sessions) != 1 || all[0].ProjectID != project.ID {
		t.Fatalf("%+v %v", all, err)
	}
	closes := 0
	for _, c := range launches() {
		closes += strings.Count(c.Prompt, "Closes acme/site#9")
	}
	if n := len(launches()); n != 3 || closes != 1 {
		t.Fatalf("%d sessions started and %d told to close the issue, want 3 and 1", n, closes)
	}
}
