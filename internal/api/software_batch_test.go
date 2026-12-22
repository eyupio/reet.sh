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

type softwareBatchAPI struct {
	srv         *Server
	st          *store.Store
	uid         int64
	cookie      string
	agents      []store.SyncAgent
	generations []int64
}

func softwareBatchAPIFixture(t *testing.T, machines int) *softwareBatchAPI {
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
	f := &softwareBatchAPI{srv: srv, st: st, uid: uid, cookie: terminalLogin(t, st, uid)}
	caps := softwareTestCapabilities(softwareTestEntry(terminalproto.SoftwareInstalled, "1.18.0"))
	caps.SoftwareApply = true
	for i := 0; i < machines; i++ {
		a, _, err := st.EnrollSyncAgent(uid, fmt.Sprintf("machine%d", i), "test")
		if err != nil {
			t.Fatal(err)
		}
		record, err := st.BeginRemoteConnectionFor(uid, a.ID, terminalbroker.ID(), caps)
		if err != nil {
			t.Fatal(err)
		}
		f.agents = append(f.agents, a)
		f.generations = append(f.generations, record.Generation)
	}
	return f
}

func (f *softwareBatchAPI) connect(t *testing.T, index int, answer func(terminalproto.SoftwareApply) terminalproto.SoftwareApplyResult) {
	t.Helper()
	agent := f.agents[index]
	var peer *terminalbroker.Peer
	peer, err := f.srv.s.terminals.Connect(f.uid, agent.ID, f.generations[index], true, func(ctx context.Context, m terminalproto.Message) error {
		reply := m
		switch body := m.Body.(type) {
		case terminalproto.Reconcile:
			reply.Body = terminalproto.Reconcile{Complete: true, Sessions: []terminalproto.SessionSnapshot{}}
		case terminalproto.SoftwareApply:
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

func (f *softwareBatchAPI) request(t *testing.T, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	if method != http.MethodGet {
		r.Header.Set("Origin", "https://reet.example")
	}
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: f.cookie})
	w := httptest.NewRecorder()
	f.srv.ServeHTTP(w, r)
	return w
}

func (f *softwareBatchAPI) start(t *testing.T, requestID string, agents ...string) (int, store.SoftwareBatch, string) {
	t.Helper()
	body := fmt.Sprintf(`{"requestId":%q,"tool":"opencode","agents":%s}`, requestID, quoteList(agents))
	w := f.request(t, http.MethodPost, "/api/v2/software/batches", body)
	var batch store.SoftwareBatch
	_ = json.Unmarshal(w.Body.Bytes(), &batch)
	return w.Code, batch, w.Body.String()
}

func quoteList(items []string) string {
	quoted := make([]string, len(items))
	for i, item := range items {
		quoted[i] = fmt.Sprintf("%q", item)
	}
	return "[" + strings.Join(quoted, ",") + "]"
}

func (f *softwareBatchAPI) wait(t *testing.T, batchID string, want ...string) store.SoftwareBatch {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	var last store.SoftwareBatch
	for time.Now().Before(deadline) {
		b, err := f.st.SoftwareBatchFor(f.uid, batchID)
		if err != nil {
			t.Fatal(err)
		}
		last = b
		for _, state := range want {
			if b.State == state {
				return b
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("batch stayed %s, wanted %v: %+v", last.State, want, last)
	return last
}

func appliedSoftware(in terminalproto.SoftwareApply) terminalproto.SoftwareApplyResult {
	entry := softwareTestEntry(terminalproto.SoftwareInstalled, "1.19.5")
	return terminalproto.SoftwareApplyResult{
		Tool: in.Tool, Action: in.Action, State: terminalproto.SoftwareApplyApplied,
		Version: "1.19.5", Previous: "1.18.0", Entry: &entry,
	}
}

func TestSoftwareBatchAppliesInOrder(t *testing.T) {
	f := softwareBatchAPIFixture(t, 3)
	var mu sync.Mutex
	var calls []string
	for i := 0; i < 3; i++ {
		i := i
		f.connect(t, i, func(in terminalproto.SoftwareApply) terminalproto.SoftwareApplyResult {
			mu.Lock()
			calls = append(calls, f.agents[i].ID)
			mu.Unlock()
			return appliedSoftware(in)
		})
	}
	code, batch, body := f.start(t, "batch_request_0001", f.agents[0].ID, f.agents[1].ID, f.agents[2].ID)
	if code != http.StatusCreated {
		t.Fatalf("create: %d %s", code, body)
	}
	if len(batch.Members) != 3 || batch.Members[0].Action != "update" || batch.Members[0].Target != "1.19.5" {
		t.Fatalf("frozen batch: %+v", batch)
	}
	done := f.wait(t, batch.ID, store.SoftwareBatchDone)
	for i, m := range done.Members {
		if m.State != store.SoftwareMemberApplied || m.Version != "1.19.5" {
			t.Fatalf("member %d: %+v", i, m)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(calls) != 3 || calls[0] != f.agents[0].ID || calls[1] != f.agents[1].ID || calls[2] != f.agents[2].ID {
		t.Fatalf("applied order: %v", calls)
	}

	// The controller stores the machine's fresh evidence as the batch applies.
	caps, err := f.st.RemoteCapabilitiesFor(f.uid, f.agents[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	version := ""
	for _, entry := range caps.Capabilities.Software {
		if entry.Tool == "opencode" {
			version = entry.Version
		}
	}
	if version != "1.19.5" {
		t.Fatalf("stored evidence after the batch: %q", version)
	}
}

func TestSoftwareBatchStopsThenSkipContinues(t *testing.T) {
	f := softwareBatchAPIFixture(t, 2)
	f.connect(t, 0, func(in terminalproto.SoftwareApply) terminalproto.SoftwareApplyResult {
		return terminalproto.SoftwareApplyResult{Tool: in.Tool, Action: in.Action, State: terminalproto.SoftwareApplyFailed, Reason: terminalproto.SoftwareApplyInstall}
	})
	f.connect(t, 1, appliedSoftware)

	code, batch, body := f.start(t, "batch_request_0002", f.agents[0].ID, f.agents[1].ID)
	if code != http.StatusCreated {
		t.Fatalf("create: %d %s", code, body)
	}
	stopped := f.wait(t, batch.ID, store.SoftwareBatchStopped)
	if stopped.Members[0].Code != "install_failed" || stopped.Members[1].State != store.SoftwareMemberPending {
		t.Fatalf("stopped: %+v", stopped)
	}

	// Another batch cannot start while this one waits on a decision.
	if code, _, _ := f.start(t, "batch_request_0003", f.agents[0].ID, f.agents[1].ID); code != http.StatusConflict {
		t.Fatalf("second batch: %d", code)
	}

	w := f.request(t, http.MethodPost, "/api/v2/software/batches/"+batch.ID+"/members/0/skip", "")
	if w.Code != http.StatusOK {
		t.Fatalf("skip: %d %s", w.Code, w.Body.String())
	}
	done := f.wait(t, batch.ID, store.SoftwareBatchDone)
	if done.Members[0].State != store.SoftwareMemberSkipped || done.Members[1].State != store.SoftwareMemberApplied {
		t.Fatalf("done: %+v", done)
	}
	if w := f.request(t, http.MethodPost, "/api/v2/software/batches/"+batch.ID+"/abandon", ""); w.Code != http.StatusConflict {
		t.Fatalf("abandon a finished batch: %d %s", w.Code, w.Body.String())
	}
}

func TestSoftwareBatchRetryAndAbandon(t *testing.T) {
	t.Parallel()
	f := softwareBatchAPIFixture(t, 1)
	var mu sync.Mutex
	failedOnce := false
	f.connect(t, 0, func(in terminalproto.SoftwareApply) terminalproto.SoftwareApplyResult {
		mu.Lock()
		defer mu.Unlock()
		if !failedOnce {
			failedOnce = true
			return terminalproto.SoftwareApplyResult{Tool: in.Tool, Action: in.Action, State: terminalproto.SoftwareApplyFailed, Reason: terminalproto.SoftwareApplyDownload}
		}
		return appliedSoftware(in)
	})
	code, batch, body := f.start(t, "batch_request_0004", f.agents[0].ID)
	if code != http.StatusCreated {
		t.Fatalf("create: %d %s", code, body)
	}
	f.wait(t, batch.ID, store.SoftwareBatchStopped)

	w := f.request(t, http.MethodPost, "/api/v2/software/batches/"+batch.ID+"/members/0/retry", "")
	if w.Code != http.StatusOK {
		t.Fatalf("retry: %d %s", w.Code, w.Body.String())
	}
	done := f.wait(t, batch.ID, store.SoftwareBatchDone)
	if done.Members[0].State != store.SoftwareMemberApplied {
		t.Fatalf("retried member: %+v", done.Members[0])
	}

	// A machine that is not connected when its turn comes has not failed: nothing
	// reached it. It is skipped and the batch finishes, so there is nothing to
	// retry, skip or abandon.
	second := softwareBatchAPIFixture(t, 1)
	code, batch, body = second.start(t, "batch_request_0005", second.agents[0].ID)
	if code != http.StatusCreated {
		t.Fatalf("create: %d %s", code, body)
	}
	skipped := second.wait(t, batch.ID, store.SoftwareBatchDone)
	if skipped.Members[0].State != store.SoftwareMemberSkipped || skipped.Members[0].Code != "offline" {
		t.Fatalf("an offline machine should be skipped, not failed: %+v", skipped.Members[0])
	}
	if w := second.request(t, http.MethodPost, "/api/v2/software/batches/"+batch.ID+"/abandon", ""); w.Code != http.StatusConflict {
		t.Fatalf("abandon a finished batch: %d %s", w.Code, w.Body.String())
	}

	// A failure the machine itself reports is what stops a batch, and abandoning
	// it keeps the failure it stopped on.
	third := softwareBatchAPIFixture(t, 1)
	third.connect(t, 0, func(in terminalproto.SoftwareApply) terminalproto.SoftwareApplyResult {
		return terminalproto.SoftwareApplyResult{Tool: in.Tool, Action: in.Action, State: terminalproto.SoftwareApplyFailed, Reason: terminalproto.SoftwareApplyDownload}
	})
	code, batch, body = third.start(t, "batch_request_0105", third.agents[0].ID)
	if code != http.StatusCreated {
		t.Fatalf("create: %d %s", code, body)
	}
	third.wait(t, batch.ID, store.SoftwareBatchStopped)
	if w := third.request(t, http.MethodPost, "/api/v2/software/batches/"+batch.ID+"/abandon", ""); w.Code != http.StatusOK {
		t.Fatalf("abandon: %d %s", w.Code, w.Body.String())
	}
	abandoned := third.wait(t, batch.ID, store.SoftwareBatchAbandoned)
	if abandoned.Members[0].State != store.SoftwareMemberFailed || abandoned.Members[0].Code != string(terminalproto.SoftwareApplyDownload) {
		t.Fatalf("an abandoned batch keeps the failure it stopped on: %+v", abandoned.Members[0])
	}
}

func TestSoftwareBatchExcludesUnknownMachineAndValidatesRequest(t *testing.T) {
	f := softwareBatchAPIFixture(t, 1)
	f.connect(t, 0, appliedSoftware)
	code, batch, body := f.start(t, "batch_request_0006", f.agents[0].ID, "missing_machine")
	if code != http.StatusCreated {
		t.Fatalf("create: %d %s", code, body)
	}
	done := f.wait(t, batch.ID, store.SoftwareBatchDone)
	if done.Members[1].State != store.SoftwareMemberExcluded || done.Members[1].Reason == "" {
		t.Fatalf("excluded member: %+v", done.Members[1])
	}

	if code, _, _ := f.start(t, "", f.agents[0].ID); code != http.StatusUnprocessableEntity {
		t.Fatalf("missing request id: %d", code)
	}
	if w := f.request(t, http.MethodGet, "/api/v2/software/batches/does_not_exist", ""); w.Code != http.StatusNotFound {
		t.Fatalf("unknown batch: %d %s", w.Code, w.Body.String())
	}
}

func TestSoftwareBatchAuditsStartAndFinish(t *testing.T) {
	f := softwareBatchAPIFixture(t, 1)
	f.connect(t, 0, appliedSoftware)
	code, batch, body := f.start(t, "batch_request_0007", f.agents[0].ID)
	if code != http.StatusCreated {
		t.Fatalf("create: %d %s", code, body)
	}
	f.wait(t, batch.ID, store.SoftwareBatchDone)
	// The finish event is written by the driver just after the state commits.
	phases := map[string]bool{}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && !(phases["start"] && phases["finish"]) {
		events, err := f.st.ListEventsFor(f.uid, 50, "")
		if err != nil {
			t.Fatal(err)
		}
		phases = map[string]bool{}
		for _, e := range events {
			if e.Action != "software-batch" {
				continue
			}
			var detail struct {
				Phase   string `json:"phase"`
				BatchID string `json:"batchId"`
			}
			if json.Unmarshal([]byte(e.Detail), &detail) == nil && detail.BatchID == batch.ID {
				phases[detail.Phase] = true
			}
		}
		if !(phases["start"] && phases["finish"]) {
			time.Sleep(10 * time.Millisecond)
		}
	}
	if !phases["start"] || !phases["finish"] {
		t.Fatalf("batch audit phases: %v", phases)
	}
}

func TestSoftwareBatchCarriesTheMirrorPreference(t *testing.T) {
	f := softwareBatchAPIFixture(t, 1)
	caps := softwareTestCapabilities(softwareTestEntry(terminalproto.SoftwareInstalled, "1.18.0"))
	caps.SoftwareApply, caps.SoftwareMirrorFirst = true, true
	record, err := f.st.BeginRemoteConnectionFor(f.uid, f.agents[0].ID, terminalbroker.ID(), caps)
	if err != nil {
		t.Fatal(err)
	}
	f.generations[0] = record.Generation
	for _, key := range []string{softwareMirrorKey, softwareMirrorFirstKey} {
		if err := f.st.SetSetting(key, "1"); err != nil {
			t.Fatal(err)
		}
	}
	var mu sync.Mutex
	var asked []terminalproto.SoftwareApply
	f.connect(t, 0, func(in terminalproto.SoftwareApply) terminalproto.SoftwareApplyResult {
		mu.Lock()
		asked = append(asked, in)
		mu.Unlock()
		return appliedSoftware(in)
	})
	code, batch, body := f.start(t, "batch_request_mirror", f.agents[0].ID)
	if code != http.StatusCreated {
		t.Fatalf("create: %d %s", code, body)
	}
	f.wait(t, batch.ID, store.SoftwareBatchDone)
	mu.Lock()
	defer mu.Unlock()
	if len(asked) != 1 || !asked[0].PreferMirror {
		t.Fatalf("the batch did not carry the preference: %+v", asked)
	}
}

// setEntry replaces one machine's stored OpenCode evidence before it connects.
func (f *softwareBatchAPI) setEntry(t *testing.T, index int, entry terminalproto.SoftwareEntry) {
	t.Helper()
	caps := softwareTestCapabilities(entry)
	caps.SoftwareApply = true
	record, err := f.st.BeginRemoteConnectionFor(f.uid, f.agents[index].ID, terminalbroker.ID(), caps)
	if err != nil {
		t.Fatal(err)
	}
	f.generations[index] = record.Generation
}

func (f *softwareBatchAPI) startBody(t *testing.T, body string) (int, store.SoftwareBatch, string) {
	t.Helper()
	w := f.request(t, http.MethodPost, "/api/v2/software/batches", body)
	var batch store.SoftwareBatch
	_ = json.Unmarshal(w.Body.Bytes(), &batch)
	return w.Code, batch, w.Body.String()
}

// batchAuditAction is the action the start event of a batch recorded.
func (f *softwareBatchAPI) batchAuditAction(t *testing.T, batchID string) string {
	t.Helper()
	events, err := f.st.ListEventsFor(f.uid, 50, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range events {
		var detail struct {
			Phase, BatchID, Action string
		}
		if e.Action == "software-batch" && json.Unmarshal([]byte(e.Detail), &detail) == nil && detail.BatchID == batchID && detail.Phase == "start" {
			return detail.Action
		}
	}
	return ""
}

func TestSoftwareBatchRollbackIncludesOnlyMachinesWithAKeptVersion(t *testing.T) {
	f := softwareBatchAPIFixture(t, 4)
	kept := softwareTestEntry(terminalproto.SoftwareInstalled, "1.19.5")
	kept.Previous = "1.18.0"
	f.setEntry(t, 0, kept)
	f.setEntry(t, 1, softwareTestEntry(terminalproto.SoftwareInstalled, "1.19.5"))
	f.setEntry(t, 2, softwareTestSystemEntry("1.17.0"))
	f.setEntry(t, 3, softwareTestEntry(terminalproto.SoftwareMissing, ""))
	var mu sync.Mutex
	var asked []terminalproto.SoftwareApply
	f.connect(t, 0, func(in terminalproto.SoftwareApply) terminalproto.SoftwareApplyResult {
		mu.Lock()
		asked = append(asked, in)
		mu.Unlock()
		entry := softwareTestEntry(terminalproto.SoftwareInstalled, "1.18.0")
		return terminalproto.SoftwareApplyResult{Tool: in.Tool, Action: in.Action, State: terminalproto.SoftwareApplyApplied, Version: "1.18.0", Entry: &entry}
	})
	agents := quoteList([]string{f.agents[0].ID, f.agents[1].ID, f.agents[2].ID, f.agents[3].ID})
	code, batch, body := f.startBody(t, `{"requestId":"batch_rollback_0001","tool":"opencode","action":"rollback","confirm":"rollback","agents":`+agents+`}`)
	if code != http.StatusCreated {
		t.Fatalf("create: %d %s", code, body)
	}
	m := batch.Members
	if m[0].Action != "rollback" || m[0].Target != "1.18.0" || m[0].ExpectedPrevious != "1.18.0" || m[0].ExpectedVersion != "1.19.5" || !m[0].ExpectedManaged {
		t.Fatalf("the rollback member: %+v", m[0])
	}
	if batch.Action != "rollback" {
		t.Fatalf("batch action: %q", batch.Action)
	}
	for i, want := range []string{"No earlier version is kept on that machine.", "outside reet", "isn't installed"} {
		got := m[i+1]
		if got.State != store.SoftwareMemberExcluded || got.Action != "" || !strings.Contains(got.Reason, want) {
			t.Fatalf("member %d should be left out with %q: %+v", i+1, want, got)
		}
	}
	done := f.wait(t, batch.ID, store.SoftwareBatchDone)
	if done.Members[0].State != store.SoftwareMemberApplied || done.Members[0].Version != "1.18.0" {
		t.Fatalf("rolled back: %+v", done.Members[0])
	}
	mu.Lock()
	defer mu.Unlock()
	if len(asked) != 1 || asked[0].Action != "rollback" || asked[0].ExpectedPrevious != "1.18.0" {
		t.Fatalf("the machine was asked: %+v", asked)
	}
	if got := f.batchAuditAction(t, batch.ID); got != "rollback" {
		t.Fatalf("audit action: %q", got)
	}
}

func TestSoftwareBatchRemoveTouchesOnlyReetsCopy(t *testing.T) {
	f := softwareBatchAPIFixture(t, 3)
	f.setEntry(t, 0, softwareTestEntry(terminalproto.SoftwareInstalled, "1.19.5"))
	f.setEntry(t, 1, softwareTestSystemEntry("1.17.0"))
	f.setEntry(t, 2, softwareTestEntry(terminalproto.SoftwareMissing, ""))
	var mu sync.Mutex
	var asked []terminalproto.SoftwareApply
	f.connect(t, 0, func(in terminalproto.SoftwareApply) terminalproto.SoftwareApplyResult {
		mu.Lock()
		asked = append(asked, in)
		mu.Unlock()
		entry := softwareTestEntry(terminalproto.SoftwareMissing, "")
		return terminalproto.SoftwareApplyResult{Tool: in.Tool, Action: in.Action, State: terminalproto.SoftwareApplyApplied, Entry: &entry}
	})
	agents := quoteList([]string{f.agents[0].ID, f.agents[1].ID, f.agents[2].ID})
	code, batch, body := f.startBody(t, `{"requestId":"batch_remove_0001","tool":"opencode","action":"remove","confirm":"remove","agents":`+agents+`}`)
	if code != http.StatusCreated {
		t.Fatalf("create: %d %s", code, body)
	}
	if batch.Members[0].Action != "remove" || batch.Members[0].ExpectedVersion != "1.19.5" || batch.Action != "remove" {
		t.Fatalf("the remove member: %+v", batch)
	}
	if m := batch.Members[1]; m.State != store.SoftwareMemberExcluded || !strings.Contains(m.Reason, "outside reet") {
		t.Fatalf("a system copy must never be touched: %+v", m)
	}
	if m := batch.Members[2]; m.State != store.SoftwareMemberExcluded || !strings.Contains(m.Reason, "isn't installed") {
		t.Fatalf("nothing to remove: %+v", m)
	}
	f.wait(t, batch.ID, store.SoftwareBatchDone)
	mu.Lock()
	defer mu.Unlock()
	if len(asked) != 1 || asked[0].Action != "remove" || !asked[0].ExpectedManaged {
		t.Fatalf("the machine was asked: %+v", asked)
	}
	if got := f.batchAuditAction(t, batch.ID); got != "remove" {
		t.Fatalf("audit action: %q", got)
	}
}

func TestSoftwareBatchDestructiveActionsNeedTheTypedWord(t *testing.T) {
	f := softwareBatchAPIFixture(t, 1)
	f.setEntry(t, 0, softwareTestEntry(terminalproto.SoftwareInstalled, "1.19.5"))
	agents := quoteList([]string{f.agents[0].ID})
	for i, extra := range []string{
		`"action":"remove"`,
		`"action":"remove","confirm":""`,
		`"action":"remove","confirm":"rollback"`,
		`"action":"remove","confirm":"Remove please"`,
		`"action":"rollback","confirm":"remove"`,
	} {
		code, _, body := f.startBody(t, fmt.Sprintf(`{"requestId":"batch_confirm_%04d","tool":"opencode",%s,"agents":%s}`, i, extra, agents))
		if code != http.StatusUnprocessableEntity || !strings.Contains(body, "software_confirm_required") {
			t.Fatalf("%s: %d %s", extra, code, body)
		}
	}
	code, _, body := f.startBody(t, `{"requestId":"batch_confirm_bad1","tool":"opencode","action":"reinstall","confirm":"reinstall","agents":`+agents+`}`)
	if code != http.StatusBadRequest || !strings.Contains(body, "software_action_invalid") {
		t.Fatalf("unknown action: %d %s", code, body)
	}
	if _, ok, err := f.st.ActiveSoftwareBatchFor(f.uid); err != nil || ok {
		t.Fatalf("a refused start created a batch: %v %v", ok, err)
	}
}

func TestSoftwareBatchDefaultIsTheReviewedUpdate(t *testing.T) {
	f := softwareBatchAPIFixture(t, 1)
	f.connect(t, 0, appliedSoftware)
	agents := quoteList([]string{f.agents[0].ID})
	// An empty action, with no confirmation, is today's reviewed install or update.
	code, batch, body := f.startBody(t, `{"requestId":"batch_default_0001","tool":"opencode","action":"","agents":`+agents+`}`)
	if code != http.StatusCreated || batch.Members[0].Action != "update" || batch.Action != "update" {
		t.Fatalf("default: %d %s", code, body)
	}
	f.wait(t, batch.ID, store.SoftwareBatchDone)
	if got := f.batchAuditAction(t, batch.ID); got != "update" {
		t.Fatalf("audit action: %q", got)
	}
}
