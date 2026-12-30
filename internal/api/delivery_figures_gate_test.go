package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/notify"
	"github.com/eyupio/reet.sh/internal/sealed"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// The ship gate for stage 6: one delivery that a launch failure stops, the
// person tries again, sends back and then accepts, with one agent that reports
// no cost. The server and its controller run it, the person acts through the
// page's own routes, and each figure is the sum of the events it came from.
func TestEveryFigureOfADeliveryIsTracedToItsEvents(t *testing.T) {
	t.Parallel()
	caps := startCaps()
	caps.Inspect, caps.Worktree, caps.ACPWorktree = true, true, true
	f := browseAPIFixture(t, caps)
	seal, err := sealed.NewSealer(strings.Repeat("gaffer-test-", 8), "test")
	if err != nil {
		t.Fatal(err)
	}
	f.srv.Close()
	f.srv = New(f.st, deadFetcher(t), "", WithAuthMode(AuthAccounts), WithRemoteTerminals(true), WithPublicURL("https://reet.example"), WithNotify(&notify.Service{Store: f.st}), WithGafferProviders(seal))
	t.Cleanup(func() { f.srv.Close() })
	var refused atomic.Bool
	f.create = func(in terminalproto.Create) terminalproto.Body {
		if in.Model == "fake/verify" && refused.CompareAndSwap(false, true) {
			return terminalproto.Result{Code: terminalproto.Unavailable}
		}
		running := terminalproto.SessionChanged{State: terminalproto.Running, ACPSessionID: modeTestACPID}
		if in.Worktree != "" {
			running.WorktreePath, running.WorktreeRepo = "/home/tester/.reet/worktrees/"+in.Project+"/site/"+in.Worktree, "site"
		}
		return running
	}
	f.answering(func(body terminalproto.Body) terminalproto.Body {
		return terminalproto.InspectResult{Repo: true, Head: strings.Repeat("a", 40), CheckedAt: time.Now().UnixMilli()}
	})
	f.connect(t, f.agent, caps)
	brains := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(brains.Close)
	if _, err := f.srv.s.gafferProviders.Save(gaffer.Principal{UserID: f.uid, CanUseLocal: true}, gaffer.Input{Name: "Brains", Kind: "openai_compatible", BaseURL: brains.URL, LocalOnly: true, Enabled: true, MakeDefault: true, Model: "fake-model"}); err != nil {
		t.Fatal(err)
	}
	project, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent, Dir: "/home/dev/site", Name: "site", IsRepo: true})
	if err != nil {
		t.Fatal(err)
	}

	send := func(path string, body any) map[string]any {
		t.Helper()
		raw, _ := json.Marshal(body)
		code, out := f.ask(t, "POST", path, string(raw))
		if code/100 != 2 {
			t.Fatal(path, code, out)
		}
		return out
	}
	// Each stage has a model of its own, so each has a session of its own.
	stage := func(kind string) any {
		return map[string]any{"kind": kind, "tool": "opencode", "model": "fake/" + kind}
	}
	made := send("/api/v2/gaffer/outcomes", map[string]any{"requestId": strings.Repeat("a", 32), "objective": "Ship CSV export.", "projectId": project.ID, "tool": "opencode", "maxReviews": 8, "hours": 24, "confirmed": true,
		"sessions": []any{map[string]any{"title": "Export", "prompt": "Add CSV export.", "criteria": []string{"It downloads as CSV."}, "stages": []any{stage("code"), stage("verify")}}}})
	id := made["id"].(string)
	pipeline := "/api/v2/gaffer/outcomes/" + id + "/sessions/a"
	at := func(state string, stage int) store.GafferOutcomeSession {
		t.Helper()
		for deadline := time.Now().Add(time.Minute); ; time.Sleep(5 * time.Millisecond) {
			o, err := f.st.GafferOutcomeFor(f.uid, id)
			if err != nil {
				t.Fatal(err)
			}
			if p := o.Sessions[0]; p.State == state && p.Stage == stage {
				time.Sleep(30 * time.Millisecond) // the person looks first, so that a wait has a length
				return p
			}
			if time.Now().After(deadline) {
				t.Fatalf("not %s at %d: %+v", state, stage, o.Sessions[0])
			}
		}
	}
	type spent struct {
		tokens, micros int64
		currency       string
	}
	var reported []spent
	work := func(stage int, u spent) {
		t.Helper()
		p := at("following", stage)
		if err := f.st.RecordTerminalSessionUsage(f.uid, p.SessionID, store.TerminalUsageReport{Input: u.tokens, CostMicros: u.micros, CostCurrency: u.currency}); err != nil {
			t.Fatal(err)
		}
		reported = append(reported, u)
		send(pipeline+"/advance", map[string]any{"confirmed": true, "stage": p.Stages[stage].Kind})
	}
	decide := func(request, decision string, more map[string]any) {
		t.Helper()
		at("delivery_review", 1)
		_, v, raw := f.get(t, f.cookie, pipeline+"/delivery")
		criterion := v["criteria"].([]any)[0].(map[string]any)["id"].(string)
		if decision == "accept" {
			v = send(pipeline+"/delivery/evidence", map[string]any{"requestId": strings.Repeat("e", 32), "reviewRevision": v["reviewRevision"], "criterionId": criterion, "kind": "note", "verdict": "passed", "text": "Opened it."})
		}
		status := v["criteria"].([]any)[0].(map[string]any)["status"]
		if v["commit"] == "" {
			t.Fatal(raw)
		}
		in := map[string]any{"requestId": strings.Repeat(request, 32), "decision": decision, "criteriaRevision": v["criteriaRevision"], "reviewRevision": v["reviewRevision"], "commit": v["commit"], "statuses": map[string]any{criterion: status}, "confirmed": true}
		for k, value := range more {
			in[k] = value
		}
		send(pipeline+"/delivery/decision", in)
	}

	work(0, spent{1000, 41_200, "USD"})
	at("unfollowed", 1)
	o, err := f.st.GafferOutcomeFor(f.uid, id)
	if err != nil {
		t.Fatal(err)
	}
	send(pipeline+"/retry", map[string]any{"revision": o.Revision})
	work(1, spent{200, 0, ""}) // this agent reports no cost
	decide("b", "send_back", map[string]any{"stage": "code", "notes": "The header is missing."})
	work(0, spent{3000, 8_800, "USD"})
	work(1, spent{40, 0, ""})
	decide("c", "accept", nil)
	at("done", 1)

	// The log holds what was done above and nothing else that a figure is made from.
	want := []string{
		"gaffer-stage-started", "gaffer-stage-handed-over",
		"gaffer-pipeline-stopped", "gaffer-pipeline-retried", "gaffer-stage-started", "gaffer-stage-handed-over",
		"gaffer-pipeline-waiting-delivery", "gaffer-delivery-sent-back",
		"gaffer-stage-started", "gaffer-stage-handed-over", "gaffer-stage-started", "gaffer-stage-handed-over",
		"gaffer-pipeline-waiting-delivery", "gaffer-delivery-accepted", "gaffer-pipeline-done",
	}
	var events []store.Event
	for deadline := time.Now().Add(20 * time.Second); len(events) < len(want) && time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if events, err = f.st.ActionEventsFor(f.uid, 0, want); err != nil {
			t.Fatal(err)
		}
	}
	var got []string
	for _, ev := range events {
		got = append(got, ev.Action)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("the log:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	between := func(from, to int) int64 { return events[to].At - events[from].At }

	read := func(path string) (map[string]any, string) {
		t.Helper()
		code, out, raw := f.get(t, f.cookie, path)
		if code != 200 || len(out["deliveries"].([]any)) != 1 {
			t.Fatal(path, code, raw)
		}
		return out["deliveries"].([]any)[0].(map[string]any), raw
	}
	now := time.Now().UnixMilli()
	period := fmt.Sprintf("/api/v2/usage/factory?from=%d&to=%d", now-time.Hour.Milliseconds(), now+time.Hour.Milliseconds())
	var tokens, micros int64
	costFrom := 0
	for _, u := range reported {
		tokens, micros = tokens+u.tokens, micros+u.micros
		if u.currency != "" {
			costFrom++
		}
	}
	for _, path := range []string{"/api/v2/gaffer/outcomes/" + id + "/deliveries", period} {
		d, raw := read(path)
		waits := between(2, 3) + between(6, 7) + between(12, 13)
		if d["tookMs"] != float64(between(0, 14)) || d["waitedMs"] != float64(waits) || d["waits"] != 3.0 || waits < 90 || d["finishedAt"] != float64(events[14].At) {
			t.Errorf("%s: took %d, waited %d in 3, finished %d; got %s", path, between(0, 14), waits, events[14].At, raw)
		}
		if !reflect.DeepEqual(d["sentBack"], map[string]any{"you": 1.0, "agent": 0.0, "gaffer": 0.0, "gate": 0.0}) || d["title"] != "Export" {
			t.Errorf("%s: sent back: %s", path, raw)
		}
		u := d["usage"].(map[string]any)
		if u["sessions"] != float64(len(reported)) || u["tokensFrom"] != float64(len(reported)) || u["inputTokens"] != float64(tokens) || u["costFrom"] != float64(costFrom) ||
			!reflect.DeepEqual(u["costs"], []any{map[string]any{"currency": "USD", "micros": float64(micros)}}) {
			t.Errorf("%s: %d tokens and %d of USD from %d of %d: %s", path, tokens, micros, costFrom, len(reported), raw)
		}
	}

	// With its start gone from the log there is no time to finish, which is not a time of nothing, and the waits are those since the next start.
	if err := f.st.PruneEvents(events[1].At); err != nil {
		t.Fatal(err)
	}
	if d, raw := read(period); d["tookMs"] != nil || strings.Contains(raw, "tookMs") || d["waits"] != 2.0 || d["waitedMs"] != float64(between(6, 7)+between(12, 13)) {
		t.Errorf("without its start: %s", raw)
	}
}
