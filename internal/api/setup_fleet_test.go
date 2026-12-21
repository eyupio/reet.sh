package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/store/storetest"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

type setupFleetAPI struct {
	srv         *Server
	st          *store.Store
	uid         int64
	cookie      string
	agents      []store.SyncAgent
	generations []int64
	mu          sync.Mutex
	calls       []string // host/op in the order machines were asked
}

func setupTestCapabilities(apply bool) terminalproto.Capabilities {
	return terminalproto.Capabilities{
		ProtocolVersion: terminalproto.Version, OS: "linux", OSUser: "tester",
		TerminalEnabled: true, TerminalControl: true, HealthEnabled: true, Readiness: terminalproto.Ready,
		SetupRead: true, SetupApply: apply, SetupRollback: apply,
	}
}

// setupFleetFixture enrols machines; machine i supports applying a copy
// unless it is listed in old.
func setupFleetFixture(t *testing.T, machines int, old ...int) *setupFleetAPI {
	t.Helper()
	st, err := storetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	uid, _ := st.DefaultOwner()
	if _, err := st.CreateAPIToken(uid, "owner", auth.HashToken("fixture-owner")); err != nil {
		t.Fatal(err)
	}
	srv := New(st, deadFetcher(t), "", WithAuthMode(AuthAccounts), WithRemoteTerminals(true), WithPublicURL("https://reet.example"))
	t.Cleanup(func() { srv.Close() })
	f := &setupFleetAPI{srv: srv, st: st, uid: uid, cookie: terminalLogin(t, st, uid)}
	for i := 0; i < machines; i++ {
		a, _, err := st.EnrollSyncAgent(uid, fmt.Sprintf("machine%d", i), "test")
		if err != nil {
			t.Fatal(err)
		}
		apply := true
		for _, o := range old {
			apply = apply && o != i
		}
		record, err := st.BeginRemoteConnectionFor(uid, a.ID, terminalbroker.ID(), setupTestCapabilities(apply))
		if err != nil {
			t.Fatal(err)
		}
		f.agents = append(f.agents, a)
		f.generations = append(f.generations, record.Generation)
	}
	return f
}

func setupTestItem(agent, kind, name, format, content string) terminalproto.SetupItem {
	item := terminalproto.SetupItem{Agent: agent, Scope: "global", Kind: kind, Name: name, Format: format, Content: content, Label: "/home/src/" + name}
	item.SHA256 = terminalproto.SetupItemSHA256(content)
	return item
}

func sourceItems() []terminalproto.SetupItem {
	return []terminalproto.SetupItem{
		setupTestItem("claude", "instructions", "CLAUDE.md", "text", "Use British spelling.\n"),
		setupTestItem("claude", "settings", "settings.json", "json", `{"permissions":{"allow":["Read"]}}`),
	}
}

func planFor(widens bool) terminalproto.SetupFleetResult {
	file := terminalproto.SetupFilePlan{Agent: "claude", Kind: "settings", Name: "settings.json", Destination: "/home/t/.claude/settings.json", State: "merge", Fields: []string{"permissions"}}
	if widens {
		file.Widens = []string{"permissions"}
	}
	return terminalproto.SetupFleetResult{Op: terminalproto.SetupOpPlan, State: terminalproto.SetupOK, Fingerprint: strings.Repeat("ab", 32), Files: []terminalproto.SetupFilePlan{file}}
}

// connect answers each setup operation with answer, or a plain default.
func (f *setupFleetAPI) connect(t *testing.T, index int, answer func(terminalproto.SetupFleet) terminalproto.SetupFleetResult) {
	t.Helper()
	agent := f.agents[index]
	var peer *terminalbroker.Peer
	peer, err := f.srv.s.terminals.Connect(f.uid, agent.ID, f.generations[index], true, func(ctx context.Context, m terminalproto.Message) error {
		reply := m
		switch body := m.Body.(type) {
		case terminalproto.Reconcile:
			reply.Body = terminalproto.Reconcile{Complete: true, Sessions: []terminalproto.SessionSnapshot{}}
		case terminalproto.SetupFleet:
			f.mu.Lock()
			f.calls = append(f.calls, agent.Host+"/"+body.Op)
			f.mu.Unlock()
			reply.Body = answer(body)
		default:
			reply.Body = terminalproto.Result{Code: terminalproto.OK}
		}
		data, err := terminalproto.Encode(reply)
		if err != nil {
			return err
		}
		decoded, err := terminalproto.Decode(data)
		if err != nil {
			return err
		}
		return peer.Receive(decoded)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := peer.Synchronize(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(peer.Close)
}

// machine answers like a target whose plan is plan.
func machine(plan terminalproto.SetupFleetResult) func(terminalproto.SetupFleet) terminalproto.SetupFleetResult {
	return func(in terminalproto.SetupFleet) terminalproto.SetupFleetResult {
		switch in.Op {
		case terminalproto.SetupOpRead:
			return terminalproto.SetupFleetResult{Op: in.Op, State: terminalproto.SetupOK, Items: sourceItems()}
		case terminalproto.SetupOpPlan:
			return plan
		case terminalproto.SetupOpApply:
			if in.Fingerprint != plan.Fingerprint {
				return terminalproto.SetupFleetResult{Op: in.Op, State: terminalproto.SetupRefused, Reason: terminalproto.SetupReasonChanged}
			}
			return terminalproto.SetupFleetResult{Op: in.Op, State: terminalproto.SetupOK, Journal: "restore-" + in.Label + "-1", Fingerprint: in.Fingerprint}
		}
		return terminalproto.SetupFleetResult{Op: in.Op, State: terminalproto.SetupOK}
	}
}

func (f *setupFleetAPI) request(t *testing.T, cookie, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if method != http.MethodGet {
		r.Header.Set("Origin", "https://reet.example")
	}
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
	w := httptest.NewRecorder()
	f.srv.ServeHTTP(w, r)
	return w
}

type setupReview struct {
	ReadID string `json:"readId"`
	Source struct {
		AgentID string `json:"agentId"`
		Host    string `json:"host"`
		ReadAt  int64  `json:"readAt"`
	} `json:"source"`
	Items    []setupItemView `json:"items"`
	Machines []setupMachine  `json:"machines"`
}

func (f *setupFleetAPI) review(t *testing.T, source int, targets ...int) setupReview {
	t.Helper()
	ids := make([]string, 0, len(targets))
	for _, i := range targets {
		ids = append(ids, f.agents[i].ID)
	}
	w := f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/fleet/source", fmt.Sprintf(`{"agentId":%q,"targets":%s}`, f.agents[source].ID, quoteList(ids)))
	if w.Code != http.StatusOK {
		t.Fatalf("review: %d %s", w.Code, w.Body.String())
	}
	var out setupReview
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func (f *setupFleetAPI) start(t *testing.T, requestID, readID, confirm string, agents ...int) (int, store.SetupBatch, string) {
	t.Helper()
	ids := make([]string, 0, len(agents))
	for _, i := range agents {
		ids = append(ids, f.agents[i].ID)
	}
	w := f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/fleet/batches", fmt.Sprintf(`{"requestId":%q,"readId":%q,"agents":%s,"confirm":%q}`, requestID, readID, quoteList(ids), confirm))
	var batch store.SetupBatch
	_ = json.Unmarshal(w.Body.Bytes(), &batch)
	return w.Code, batch, w.Body.String()
}

func (f *setupFleetAPI) wait(t *testing.T, id, want string) store.SetupBatch {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		b, err := f.st.SetupBatchFor(f.uid, id)
		if err != nil {
			t.Fatal(err)
		}
		if b.State == want {
			return b
		}
		time.Sleep(5 * time.Millisecond)
	}
	b, _ := f.st.SetupBatchFor(f.uid, id)
	t.Fatalf("batch %s, want %s: %+v", b.State, want, b)
	return b
}

func TestSetupFleetReviewsEachMachineThenAppliesInOrder(t *testing.T) {
	// 0 is the source; 1 and 2 accept; 3 has allow-apply off; 4 is offline;
	// 5 runs an older reet.
	f := setupFleetFixture(t, 6, 5)
	f.connect(t, 0, machine(planFor(false)))
	f.connect(t, 1, machine(planFor(false)))
	f.connect(t, 2, machine(planFor(false)))
	f.connect(t, 3, func(in terminalproto.SetupFleet) terminalproto.SetupFleetResult {
		return terminalproto.SetupFleetResult{Op: in.Op, State: terminalproto.SetupRefused, Reason: terminalproto.SetupReasonNotAllowed}
	})
	f.connect(t, 5, machine(planFor(false)))
	review := f.review(t, 0, 2, 1, 3, 4, 5, 0)
	if review.Source.Host != "machine0" || review.Source.ReadAt == 0 || len(review.Items) != 2 || review.Items[0].Bytes == 0 {
		t.Fatalf("review: %+v", review)
	}
	if strings.Contains(fmt.Sprint(review.Items), "British") {
		t.Fatal("the review returned setup text")
	}
	states := map[string]string{}
	for _, m := range review.Machines {
		states[m.Host] = m.State + "/" + m.Code
	}
	want := map[string]string{"machine1": "ready/", "machine2": "ready/", "machine3": "excluded/not_allowed", "machine4": "excluded/offline", "machine5": "excluded/unsupported", "machine0": "excluded/same_machine"}
	for host, state := range want {
		if states[host] != state {
			t.Fatalf("%s: %s, want %s (%v)", host, states[host], state, states)
		}
	}

	code, batch, body := f.start(t, "setup_request_00001", review.ReadID, "", 2, 1, 3)
	if code != http.StatusCreated {
		t.Fatalf("start: %d %s", code, body)
	}
	if batch.SourceHost != "machine0" || batch.ReadAt != review.Source.ReadAt || batch.Widens || !batch.ContentHeld {
		t.Fatalf("batch: %+v", batch)
	}
	if batch.Members[2].State != store.SoftwareMemberExcluded || !strings.Contains(batch.Members[2].Reason, "allow-apply") {
		t.Fatalf("excluded member: %+v", batch.Members[2])
	}
	done := f.wait(t, batch.ID, store.SoftwareBatchDone)
	if done.ContentHeld || done.Members[0].Journal == "" || done.Members[1].State != store.SoftwareMemberApplied {
		t.Fatalf("done: %+v", done)
	}
	f.mu.Lock()
	var applies []string
	for _, call := range f.calls {
		if strings.HasSuffix(call, "/apply") {
			applies = append(applies, call)
		}
	}
	f.mu.Unlock()
	if len(applies) != 2 || applies[0] != "machine2/apply" || applies[1] != "machine1/apply" {
		t.Fatalf("apply order: %v", applies)
	}
	// The review was used up: the text now lived only in the batch, and is gone.
	if code, _, _ := f.start(t, "setup_request_00002", review.ReadID, "", 1); code != http.StatusGone {
		t.Fatalf("reused review: %d", code)
	}

	// Undo one machine, once.
	w := f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/fleet/batches/"+batch.ID+"/members/0/undo", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"undoneAt"`) {
		t.Fatalf("undo: %d %s", w.Code, w.Body.String())
	}
	w = f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/fleet/batches/"+batch.ID+"/members/0/undo", "")
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "setup_undo_done") {
		t.Fatalf("second undo: %d %s", w.Code, w.Body.String())
	}
	w = f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/fleet/batches/"+batch.ID+"/members/2/undo", "")
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "setup_undo_unavailable") {
		t.Fatalf("undo an excluded machine: %d %s", w.Code, w.Body.String())
	}
}

func TestSetupFleetWideningNeedsTheTypedWordAndRequestIDsAreIdempotent(t *testing.T) {
	f := setupFleetFixture(t, 3)
	f.connect(t, 0, machine(planFor(false)))
	f.connect(t, 1, machine(planFor(true)))
	f.connect(t, 2, machine(planFor(false)))
	review := f.review(t, 0, 1, 2)
	for _, confirm := range []string{"", "yes", "Copy"} {
		code, _, body := f.start(t, "setup_request_00010", review.ReadID, confirm, 1, 2)
		if code != http.StatusUnprocessableEntity || !strings.Contains(body, "setup_confirm_required") {
			t.Fatalf("confirm %q: %d %s", confirm, code, body)
		}
	}
	code, batch, body := f.start(t, "setup_request_00010", review.ReadID, "copy", 1, 2)
	if code != http.StatusCreated || !batch.Widens || !batch.Members[0].Widens || batch.Members[0].Files[0].Widens[0] != "permissions" {
		t.Fatalf("start: %d %s", code, body)
	}
	// The same request id answers the batch it made, even with the review gone.
	code, again, _ := f.start(t, "setup_request_00010", "gone", "", 2)
	if code != http.StatusOK || again.ID != batch.ID {
		t.Fatalf("replay: %d %+v", code, again)
	}
	f.wait(t, batch.ID, store.SoftwareBatchDone)
	// A machine that would not widen needs no word at all.
	review = f.review(t, 0, 2)
	if code, _, body := f.start(t, "setup_request_00011", review.ReadID, "", 2); code != http.StatusCreated {
		t.Fatalf("plain batch: %d %s", code, body)
	}
}

func TestSetupFleetRefusesTheSourceAloneAndCredentials(t *testing.T) {
	f := setupFleetFixture(t, 2)
	token := "ghp_" + strings.Repeat("Z9y8", 9)
	leaky, password := true, false
	var mu sync.Mutex
	f.connect(t, 0, func(in terminalproto.SetupFleet) terminalproto.SetupFleetResult {
		mu.Lock()
		defer mu.Unlock()
		if in.Op == terminalproto.SetupOpRead && leaky && password {
			items := []terminalproto.SetupItem{sourceItems()[0], setupTestItem("claude", "settings", "settings.json", "json", `{"permissions":{"allow":["Bash(PGPASSWORD=Sup3r`+`S3cretPassw0rd psql)"]}}`)}
			return terminalproto.SetupFleetResult{Op: in.Op, State: terminalproto.SetupOK, Items: items}
		}
		if in.Op == terminalproto.SetupOpRead && leaky {
			// A machine that skipped its own check: the controller checks again.
			items := append(sourceItems(), setupTestItem("codex", "instructions", "AGENTS.md", "text", "key "+token))
			return terminalproto.SetupFleetResult{Op: in.Op, State: terminalproto.SetupOK, Items: items}
		}
		return machine(planFor(false))(in)
	})
	f.connect(t, 1, machine(planFor(false)))
	w := f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/fleet/source", fmt.Sprintf(`{"agentId":%q}`, f.agents[0].ID))
	if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), "setup_credential") || !strings.Contains(w.Body.String(), "AGENTS.md") || strings.Contains(w.Body.String(), token) {
		t.Fatalf("credential: %d %s", w.Code, w.Body.String())
	}
	// The same for a password written into an approved command: the refusal
	// names the settings file and holds no read.
	mu.Lock()
	password = true
	mu.Unlock()
	w = f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/fleet/source", fmt.Sprintf(`{"agentId":%q}`, f.agents[0].ID))
	if body := w.Body.String(); w.Code != http.StatusUnprocessableEntity || !strings.Contains(body, "setup_credential") || !strings.Contains(body, "settings.json") ||
		strings.Contains(body, "readId") || strings.Contains(body, "Sup3rS3cret") {
		t.Fatalf("password: %d %s", w.Code, body)
	}
	mu.Lock()
	leaky = false
	mu.Unlock()
	review := f.review(t, 0, 1)
	if code, _, body := f.start(t, "setup_request_00020", review.ReadID, "", 0); code != http.StatusConflict || !strings.Contains(body, "setup_batch_source_only") {
		t.Fatalf("source only: %d %s", code, body)
	}
	if code, _, body := f.start(t, "setup_request_00021", review.ReadID, "", 1, 1); code != http.StatusBadRequest || !strings.Contains(body, "setup_batch_duplicate") {
		t.Fatalf("duplicate: %d %s", code, body)
	}
	w = f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/fleet/batches", `{"requestId":"setup_request_00022","readId":"x","agents":[],"extra":1}`)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("unknown field: %d", w.Code)
	}
}

func TestSetupFleetIsForWritersOnly(t *testing.T) {
	f := setupFleetFixture(t, 2)
	viewer, err := f.st.CreateUser("setup-viewer@example.test", "Viewer", "viewer", "hash")
	if err != nil {
		t.Fatal(err)
	}
	cookie := terminalLogin(t, f.st, viewer.ID)
	for _, path := range []string{"/api/v2/setup/fleet/source", "/api/v2/setup/fleet/batches"} {
		if w := f.request(t, cookie, http.MethodPost, path, `{}`); w.Code != http.StatusForbidden {
			t.Fatalf("viewer %s: %d", path, w.Code)
		}
	}
	if w := f.request(t, cookie, http.MethodGet, "/api/v2/setup/fleet/batches/active", ""); w.Code != http.StatusForbidden {
		t.Fatalf("viewer active: %d", w.Code)
	}
}

func TestSetupFleetStopsOnAChangedMachineAndUndoRefusesAChangedFile(t *testing.T) {
	f := setupFleetFixture(t, 3)
	f.connect(t, 0, machine(planFor(false)))
	changed := planFor(false)
	f.connect(t, 1, func(in terminalproto.SetupFleet) terminalproto.SetupFleetResult {
		if in.Op == terminalproto.SetupOpApply {
			return terminalproto.SetupFleetResult{Op: in.Op, State: terminalproto.SetupRefused, Reason: terminalproto.SetupReasonChanged}
		}
		return machine(changed)(in)
	})
	f.connect(t, 2, func(in terminalproto.SetupFleet) terminalproto.SetupFleetResult {
		if in.Op == terminalproto.SetupOpRollback {
			return terminalproto.SetupFleetResult{Op: in.Op, State: terminalproto.SetupRefused, Reason: terminalproto.SetupReasonChanged}
		}
		return machine(planFor(false))(in)
	})
	review := f.review(t, 0, 1, 2)
	code, batch, body := f.start(t, "setup_request_00030", review.ReadID, "", 1, 2)
	if code != http.StatusCreated {
		t.Fatalf("start: %d %s", code, body)
	}
	stopped := f.wait(t, batch.ID, store.SoftwareBatchStopped)
	if stopped.Members[0].Code != "changed" || stopped.Members[1].State != store.SoftwareMemberPending {
		t.Fatalf("stopped: %+v", stopped)
	}
	w := f.request(t, f.cookie, http.MethodGet, "/api/v2/setup/fleet/batches/active", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), batch.ID) {
		t.Fatalf("active: %d %s", w.Code, w.Body.String())
	}
	w = f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/fleet/batches/"+batch.ID+"/members/0/skip", "")
	if w.Code != http.StatusOK {
		t.Fatalf("skip: %d %s", w.Code, w.Body.String())
	}
	done := f.wait(t, batch.ID, store.SoftwareBatchDone)
	if done.Members[1].State != store.SoftwareMemberApplied {
		t.Fatalf("after skip: %+v", done.Members[1])
	}
	w = f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/fleet/batches/"+batch.ID+"/members/1/undo", "")
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "setup_changed") {
		t.Fatalf("undo of a changed file: %d %s", w.Code, w.Body.String())
	}
	if b, _ := f.st.SetupBatchFor(f.uid, batch.ID); b.Members[1].UndoneAt != 0 {
		t.Fatal("a refused undo was recorded")
	}
	events, err := f.st.ListEventsFor(f.uid, 200, "")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, e := range events {
		seen[e.Action] = true
	}
	for _, action := range []string{"setup-read", "setup-batch", "setup-batch-skip", "setup-batch-undo"} {
		if !seen[action] {
			t.Fatalf("no %s audit: %v", action, seen)
		}
	}
}

func TestSetupFleetListsRecentCopies(t *testing.T) {
	f := setupFleetFixture(t, 3)
	for i := 0; i < 3; i++ {
		f.connect(t, i, machine(planFor(false)))
	}
	var ids []string
	for i, request := range []string{"setup_request_00040", "setup_request_00041"} {
		review := f.review(t, 0, 1, 2)
		code, batch, body := f.start(t, request, review.ReadID, "", 1+i)
		if code != http.StatusCreated {
			t.Fatalf("start: %d %s", code, body)
		}
		f.wait(t, batch.ID, store.SoftwareBatchDone)
		ids = append(ids, batch.ID)
	}
	// Another person's copy is never listed.
	other, err := f.st.CreateUser("copies-other@example.test", "Other", "owner", "hash")
	if err != nil {
		t.Fatal(err)
	}
	agent, _, err := f.st.EnrollSyncAgent(other.ID, "elsewhere", "test")
	if err != nil {
		t.Fatal(err)
	}
	items := []byte(`[]`)
	foreign, _, err := f.st.CreateSetupBatchFor(other.ID, "", store.SetupBatchSource{AgentID: "src", Host: "source"}, items,
		[]store.SetupBatchMemberInput{{Position: 0, AgentID: agent.ID, Host: "elsewhere", Fingerprint: "fp"}})
	if err != nil {
		t.Fatal(err)
	}

	w := f.request(t, f.cookie, http.MethodGet, "/api/v2/setup/fleet/batches", "")
	if w.Code != http.StatusOK {
		t.Fatalf("list: %d %s", w.Code, w.Body.String())
	}
	var out struct {
		Batches []store.SetupBatch `json:"batches"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Batches) != 2 || out.Batches[0].ID != ids[1] || out.Batches[1].ID != ids[0] {
		t.Fatalf("batches: %s", w.Body.String())
	}
	if strings.Contains(w.Body.String(), foreign.ID) {
		t.Fatal("another person's copy was listed")
	}
	if out.Batches[0].Members[0].Journal == "" || out.Batches[0].SourceHost != "machine0" {
		t.Fatalf("a listed copy lacks its journal or source: %+v", out.Batches[0])
	}

	empty := f.request(t, terminalLogin(t, f.st, other.ID), http.MethodGet, "/api/v2/setup/fleet/batches", "")
	if empty.Code != http.StatusOK || strings.Contains(empty.Body.String(), ids[0]) {
		t.Fatalf("another person's list: %d %s", empty.Code, empty.Body.String())
	}
}

// A review nobody comes back to is deleted on schedule: its copied text does
// not wait in memory for a later request.
func TestSetupFleetDeletesAnAbandonedReadWithoutAnotherRequest(t *testing.T) {
	original := setupPurgeEvery
	setupPurgeEvery = 10 * time.Millisecond
	t.Cleanup(func() { setupPurgeEvery = original })
	f := setupFleetFixture(t, 1)
	reads := &f.srv.s.setupReads
	reads.put("kept", setupRead{uid: f.uid + 1, items: sourceItems(), expires: time.Now().Add(time.Hour)})
	reads.put("abandoned", setupRead{uid: f.uid, items: sourceItems(), expires: time.Now().Add(-time.Second)})
	deadline := time.Now().Add(5 * time.Second)
	for {
		reads.mu.Lock()
		_, abandoned := reads.reads["abandoned"]
		_, kept := reads.reads["kept"]
		reads.mu.Unlock()
		if !kept {
			t.Fatal("a read still in its time was deleted")
		}
		if !abandoned {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the abandoned read is still held")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestSetupFleetCopiesOnlyTheChosenFiles(t *testing.T) {
	f := setupFleetFixture(t, 2)
	var mu sync.Mutex
	var planned, applied int
	f.connect(t, 0, machine(planFor(false)))
	f.connect(t, 1, func(in terminalproto.SetupFleet) terminalproto.SetupFleetResult {
		mu.Lock()
		if in.Op == terminalproto.SetupOpPlan {
			planned = len(in.Items)
		}
		if in.Op == terminalproto.SetupOpApply {
			applied = len(in.Items)
		}
		mu.Unlock()
		return machine(planFor(false))(in)
	})
	post := func(body string) *httptest.ResponseRecorder {
		return f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/fleet/source", body)
	}
	w := post(fmt.Sprintf(`{"agentId":%q,"targets":[%q],"items":[{"agent":"claude","kind":"instructions","name":"CLAUDE.md"}]}`, f.agents[0].ID, f.agents[1].ID))
	if w.Code != http.StatusOK {
		t.Fatalf("source: %d %s", w.Code, w.Body.String())
	}
	var review setupReview
	if err := json.Unmarshal(w.Body.Bytes(), &review); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	gotPlanned := planned
	mu.Unlock()
	if len(review.Items) != 1 || review.Items[0].Name != "CLAUDE.md" || gotPlanned != 1 {
		t.Fatalf("review items %+v, planned %d", review.Items, gotPlanned)
	}
	code, batch, body := f.start(t, "setup_request_00700", review.ReadID, "", 1)
	if code != http.StatusCreated {
		t.Fatalf("start: %d %s", code, body)
	}
	f.wait(t, batch.ID, "done")
	mu.Lock()
	gotApplied := applied
	mu.Unlock()
	if gotApplied != 1 {
		t.Fatalf("applied %d files, want 1", gotApplied)
	}
	// A list that matches nothing is refused, as is one with a repeated or unknown field.
	for _, items := range []string{`[]`, `[{"agent":"claude","kind":"instructions","name":"nope.md"}]`} {
		w := post(fmt.Sprintf(`{"agentId":%q,"items":%s}`, f.agents[0].ID, items))
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"setup_request_invalid"`) || !strings.Contains(w.Body.String(), "Choose at least one file to copy.") {
			t.Fatalf("items %s: %d %s", items, w.Code, w.Body.String())
		}
	}
	// Leaving "items" out copies everything, as before.
	if all := f.review(t, 0, 1); len(all.Items) != 2 {
		t.Fatalf("unfiltered review: %+v", all.Items)
	}
}

func TestFilterSetupItemsKeepsOrderAndIgnoresUnknownKeys(t *testing.T) {
	items := sourceItems()
	got := filterSetupItems(items, []setupItemKey{{"claude", "settings", "settings.json"}, {"claude", "settings", "gone.json"}})
	if len(got) != 1 || got[0].Name != "settings.json" {
		t.Fatalf("got %+v", got)
	}
	if got := filterSetupItems(items, []setupItemKey{{"claude", "settings", "settings.json"}, {"claude", "instructions", "CLAUDE.md"}}); len(got) != 2 || got[0].Name != "CLAUDE.md" {
		t.Fatalf("order: %+v", got)
	}
	if got := filterSetupItems(items, nil); len(got) != 0 {
		t.Fatalf("empty keep: %+v", got)
	}
}

func TestSetupFleetReviewNamesFilesTheSourceLeftOut(t *testing.T) {
	f := setupFleetFixture(t, 2)
	nothing := false
	var mu sync.Mutex
	f.connect(t, 0, func(in terminalproto.SetupFleet) terminalproto.SetupFleetResult {
		mu.Lock()
		defer mu.Unlock()
		if in.Op == terminalproto.SetupOpRead {
			left := []terminalproto.SetupFilePlan{
				{Agent: "claude", Kind: "instructions", Name: "CLAUDE.md", State: "blocked", Reason: "too_large"},
				{Agent: "codex", Kind: "settings", Name: "config.toml", State: "blocked", Reason: "unreadable"},
			}
			if nothing {
				return terminalproto.SetupFleetResult{Op: in.Op, State: terminalproto.SetupRefused, Reason: terminalproto.SetupReasonNothing, Agent: "claude", Name: "CLAUDE.md"}
			}
			return terminalproto.SetupFleetResult{Op: in.Op, State: terminalproto.SetupOK, Items: sourceItems()[1:], Files: left}
		}
		return machine(planFor(false))(in)
	})
	f.connect(t, 1, machine(planFor(false)))
	w := f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/fleet/source", fmt.Sprintf(`{"agentId":%q,"targets":[%q]}`, f.agents[0].ID, f.agents[1].ID))
	if w.Code != http.StatusOK {
		t.Fatalf("review: %d %s", w.Code, w.Body.String())
	}
	var out struct {
		LeftOut []struct{ Agent, Kind, Name, Reason string } `json:"leftOut"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.LeftOut) != 2 || out.LeftOut[0].Name != "CLAUDE.md" || out.LeftOut[0].Reason != "too_large" || out.LeftOut[0].Agent != "claude" || out.LeftOut[0].Kind != "instructions" || out.LeftOut[1].Reason != "unreadable" {
		t.Fatalf("leftOut: %s", w.Body.String())
	}
	mu.Lock()
	nothing = true
	mu.Unlock()
	w = f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/fleet/source", fmt.Sprintf(`{"agentId":%q}`, f.agents[0].ID))
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "setup_nothing") || !strings.Contains(w.Body.String(), "reet can't read CLAUDE.md (claude) on that machine, and found nothing else to copy.") {
		t.Fatalf("nothing: %d %s", w.Code, w.Body.String())
	}
}

func TestSetupFleetSaysWhenAMachineRunsWindows(t *testing.T) {
	f := setupFleetFixture(t, 2)
	f.connect(t, 0, machine(planFor(false)))
	f.connect(t, 1, machine(planFor(false)))
	a, _, err := f.st.EnrollSyncAgent(f.uid, "winbox", "test")
	if err != nil {
		t.Fatal(err)
	}
	caps := setupTestCapabilities(true)
	caps.OS, caps.Readiness = "windows", terminalproto.Unsupported // a Windows machine can never report Ready
	record, err := f.st.BeginRemoteConnectionFor(f.uid, a.ID, terminalbroker.ID(), caps)
	if err != nil {
		t.Fatal(err)
	}
	f.agents = append(f.agents, a)
	f.generations = append(f.generations, record.Generation)
	f.connect(t, 2, machine(planFor(false)))
	const sentence = "Setup copies work on Linux and macOS machines. That one runs Windows."
	review := f.review(t, 0, 1, 2)
	for _, m := range review.Machines {
		if m.Host == "winbox" && (m.State != "excluded" || m.Code != "platform" || m.Reason != sentence) {
			t.Fatalf("windows target: %+v", m)
		}
		if m.Host == "machine1" && m.State != "ready" {
			t.Fatalf("linux target: %+v", m)
		}
	}
	w := f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/fleet/source", fmt.Sprintf(`{"agentId":%q}`, a.ID))
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "setup_platform") || !strings.Contains(w.Body.String(), sentence) {
		t.Fatalf("windows source: %d %s", w.Code, w.Body.String())
	}
}

func TestSetupFleetUndoThatStopsPartWayCanBePressedAgain(t *testing.T) {
	f := setupFleetFixture(t, 2)
	f.connect(t, 0, machine(planFor(false)))
	var mu sync.Mutex
	failures := []string{terminalproto.SetupReasonWrite, terminalproto.SetupReasonDamaged}
	f.connect(t, 1, func(in terminalproto.SetupFleet) terminalproto.SetupFleetResult {
		if in.Op == terminalproto.SetupOpRollback {
			mu.Lock()
			defer mu.Unlock()
			if len(failures) > 0 {
				reason := failures[0]
				failures = failures[1:]
				return terminalproto.SetupFleetResult{Op: in.Op, State: terminalproto.SetupFailed, Reason: reason}
			}
		}
		return machine(planFor(false))(in)
	})
	review := f.review(t, 0, 1)
	code, batch, body := f.start(t, "setup_request_00040", review.ReadID, "", 1)
	if code != http.StatusCreated {
		t.Fatalf("start: %d %s", code, body)
	}
	f.wait(t, batch.ID, store.SoftwareBatchDone)
	undo := "/api/v2/setup/fleet/batches/" + batch.ID + "/members/0/undo"
	for i := 0; i < 2; i++ {
		w := f.request(t, f.cookie, http.MethodPost, undo, "")
		if w.Code != http.StatusBadGateway || !strings.Contains(w.Body.String(), "setup_undo_incomplete") ||
			!strings.Contains(w.Body.String(), "Press Undo again to finish. If it keeps failing, run reet setup journals there.") {
			t.Fatalf("undo that stopped part way (%d): %d %s", i, w.Code, w.Body.String())
		}
		if b, _ := f.st.SetupBatchFor(f.uid, batch.ID); b.Members[0].UndoneAt != 0 {
			t.Fatal("an undo that stopped part way was recorded as done")
		}
	}
	if w := f.request(t, f.cookie, http.MethodPost, undo, ""); w.Code != http.StatusOK {
		t.Fatalf("the second press: %d %s", w.Code, w.Body.String())
	}
	if b, _ := f.st.SetupBatchFor(f.uid, batch.ID); b.Members[0].UndoneAt == 0 {
		t.Fatal("the finished undo was not recorded")
	}
}

// A Skip that finds the copy had finished on the machine records it as
// applied, so the audit says the copy landed, not that the machine was skipped.
func TestSetupFleetSkipThatFindsALandedCopyIsAuditedAsLanded(t *testing.T) {
	f := setupFleetFixture(t, 2)
	f.connect(t, 0, machine(planFor(false)))
	var mu sync.Mutex
	applies := 0
	f.connect(t, 1, func(in terminalproto.SetupFleet) terminalproto.SetupFleetResult {
		mu.Lock()
		defer mu.Unlock()
		switch in.Op {
		case terminalproto.SetupOpApply:
			applies++
			if applies == 1 {
				// The files were written, and the answer never came.
				return terminalproto.SetupFleetResult{Op: in.Op, State: terminalproto.SetupFailed, Reason: terminalproto.SetupReasonTimedOut}
			}
			return terminalproto.SetupFleetResult{Op: in.Op, State: terminalproto.SetupOK, Journal: "restore-" + in.Label + "-1", Fingerprint: in.Fingerprint}
		case terminalproto.SetupOpPlan:
			if applies > 0 {
				after := planFor(false)
				after.Fingerprint = strings.Repeat("cd", 32)
				after.Files[0].State, after.Files[0].Fields = "unchanged", nil
				return after
			}
		case terminalproto.SetupOpRollback:
			return terminalproto.SetupFleetResult{Op: in.Op, State: terminalproto.SetupRefused, Reason: terminalproto.SetupReasonNoJournal}
		}
		return machine(planFor(false))(in)
	})
	review := f.review(t, 0, 1)
	code, batch, body := f.start(t, "setup_request_00090", review.ReadID, "", 1)
	if code != http.StatusCreated {
		t.Fatalf("start: %d %s", code, body)
	}
	stopped := f.wait(t, batch.ID, store.SoftwareBatchStopped)
	if stopped.Members[0].Code != "timed_out" {
		t.Fatalf("stopped: %+v", stopped.Members[0])
	}
	w := f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/fleet/batches/"+batch.ID+"/members/0/skip", "")
	if w.Code != http.StatusOK {
		t.Fatalf("skip: %d %s", w.Code, w.Body.String())
	}
	done := f.wait(t, batch.ID, store.SoftwareBatchDone)
	if done.Members[0].State != store.SoftwareMemberApplied || done.Members[0].Journal == "" {
		t.Fatalf("after skip: %+v", done.Members[0])
	}
	events, err := f.st.ListEventsFor(f.uid, 200, "")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, e := range events {
		seen[e.Action] = true
	}
	if !seen["setup-batch-landed"] || seen["setup-batch-skip"] {
		t.Fatalf("the audit should say the copy landed, not that it was skipped: %v", seen)
	}
	// The machine has cleared the journal since: the refusal says how long one is kept.
	w = f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/fleet/batches/"+batch.ID+"/members/0/undo", "")
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), "setup_no_journal") || !strings.Contains(w.Body.String(), "A machine keeps a copy's undo files for 90 days.") {
		t.Fatalf("undo without a journal: %d %s", w.Code, w.Body.String())
	}
}
