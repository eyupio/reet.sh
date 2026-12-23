package api

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func TestSetupSavedKeepsAReadWithoutReturningItsText(t *testing.T) {
	f := setupFleetFixture(t, 2)
	f.connect(t, 0, machine(planFor(false)))
	f.connect(t, 1, machine(planFor(false)))
	review := f.review(t, 0, 1)
	save := func(body string) *httpRecord {
		w := f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/saved", body)
		return &httpRecord{Code: w.Code, Body: w.Body.String()}
	}
	w := save(fmt.Sprintf(`{"readId":%q,"name":" work "}`, review.ReadID))
	if w.Code != http.StatusCreated || strings.Contains(w.Body, "British") {
		t.Fatalf("save: %d %s", w.Code, w.Body)
	}
	var saved store.SavedSetup
	if err := json.Unmarshal([]byte(w.Body), &saved); err != nil || saved.Name != "work" || saved.SourceHost != "machine0" || saved.ID == "" {
		t.Fatalf("saved: %+v %v", saved, err)
	}
	list := f.request(t, f.cookie, http.MethodGet, "/api/v2/setup/saved", "")
	if list.Code != http.StatusOK || strings.Contains(list.Body.String(), "British") || !strings.Contains(list.Body.String(), `"saved":[`) || !strings.Contains(list.Body.String(), "CLAUDE.md") {
		t.Fatalf("list: %d %s", list.Code, list.Body.String())
	}
	// The read is still held, so the person can start a copy from it.
	if code, _, body := f.start(t, "setup_request_00200", review.ReadID, "", 1); code != http.StatusCreated {
		t.Fatalf("start after save: %d %s", code, body)
	}
	// The name is taken (without regard to case) until the person chooses to save over it.
	w = save(fmt.Sprintf(`{"readId":%q,"name":"WORK"}`, review.ReadID))
	if w.Code != http.StatusGone {
		t.Fatalf("the copy used the read up: %d %s", w.Code, w.Body)
	}
	review = f.review(t, 0, 1)
	w = save(fmt.Sprintf(`{"readId":%q,"name":"WORK"}`, review.ReadID))
	if w.Code != http.StatusConflict || !strings.Contains(w.Body, `"setup_saved_exists"`) || !strings.Contains(w.Body, "A saved setup called WORK already exists. Save over it, or choose another name.") {
		t.Fatalf("clash: %d %s", w.Code, w.Body)
	}
	w = save(fmt.Sprintf(`{"readId":%q,"name":"WORK","replace":true}`, review.ReadID))
	var replaced store.SavedSetup
	_ = json.Unmarshal([]byte(w.Body), &replaced)
	if w.Code != http.StatusCreated || replaced.ID != saved.ID {
		t.Fatalf("replace: %d %s", w.Code, w.Body)
	}
	for _, name := range []string{"", strings.Repeat("a", 65)} {
		w = save(fmt.Sprintf(`{"readId":%q,"name":%q}`, review.ReadID, name))
		if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body, "Give the setup a name of up to 64 characters.") {
			t.Fatalf("name %q: %d %s", name, w.Code, w.Body)
		}
	}
	if w = save(`{"readId":"nope","name":"x"}`); w.Code != http.StatusGone || !strings.Contains(w.Body, `"setup_read_expired"`) {
		t.Fatalf("expired: %d %s", w.Code, w.Body)
	}
	// No event carries setup text.
	events, err := f.st.ListEventsFor(f.uid, 100, "")
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, e := range events {
		if e.Action == "setup-saved" {
			found++
		}
		if strings.Contains(fmt.Sprint(e), "British") {
			t.Fatalf("an event holds setup text: %+v", e)
		}
	}
	if found != 2 {
		t.Fatalf("setup-saved events: %d", found)
	}
	del := f.request(t, f.cookie, http.MethodDelete, "/api/v2/setup/saved/"+saved.ID, "")
	if del.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", del.Code, del.Body.String())
	}
	del = f.request(t, f.cookie, http.MethodDelete, "/api/v2/setup/saved/"+saved.ID, "")
	if del.Code != http.StatusNotFound || !strings.Contains(del.Body.String(), "That saved setup doesn't exist any more.") {
		t.Fatalf("second delete: %d %s", del.Code, del.Body.String())
	}
}

func TestSetupSavedIsForWritersOnly(t *testing.T) {
	f := setupFleetFixture(t, 2)
	viewer, err := f.st.CreateUser("saved-viewer@example.test", "Viewer", "viewer", "hash")
	if err != nil {
		t.Fatal(err)
	}
	cookie := terminalLogin(t, f.st, viewer.ID)
	for _, c := range []struct{ method, path string }{
		{http.MethodPost, "/api/v2/setup/saved"}, {http.MethodGet, "/api/v2/setup/saved"}, {http.MethodDelete, "/api/v2/setup/saved/x"},
	} {
		if w := f.request(t, cookie, c.method, c.path, `{}`); w.Code != http.StatusForbidden {
			t.Fatalf("viewer %s %s: %d", c.method, c.path, w.Code)
		}
	}
}

type httpRecord struct {
	Code int
	Body string
}

// saveReview saves the held read of review under name and returns the saved setup.
func saveReview(t *testing.T, f *setupFleetAPI, review setupReview, name string) store.SavedSetup {
	t.Helper()
	w := f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/saved", fmt.Sprintf(`{"readId":%q,"name":%q}`, review.ReadID, name))
	if w.Code != http.StatusCreated {
		t.Fatalf("save %q: %d %s", name, w.Code, w.Body.String())
	}
	var saved store.SavedSetup
	if err := json.Unmarshal(w.Body.Bytes(), &saved); err != nil || saved.ID == "" {
		t.Fatalf("saved: %+v %v", saved, err)
	}
	return saved
}

func TestSetupFleetCopiesASavedSetupWithoutReadingItsSource(t *testing.T) {
	f := setupFleetFixture(t, 3)
	f.connect(t, 0, machine(planFor(false)))
	f.connect(t, 1, machine(planFor(false)))
	saved := saveReview(t, f, f.review(t, 0, 1), "work")
	f.mu.Lock()
	before := len(f.calls)
	f.mu.Unlock()
	w := f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/fleet/source", fmt.Sprintf(`{"savedId":%q}`, saved.ID))
	if w.Code != http.StatusOK {
		t.Fatalf("source: %d %s", w.Code, w.Body.String())
	}
	f.mu.Lock()
	calls := append([]string(nil), f.calls[before:]...)
	f.mu.Unlock()
	for _, c := range calls {
		if c == "machine0/read" {
			t.Fatalf("the source was read: %v", calls)
		}
	}
	var review struct {
		setupReview
		Source struct {
			AgentID   string `json:"agentId"`
			Host      string `json:"host"`
			SavedID   string `json:"savedId"`
			SavedName string `json:"savedName"`
			ReadAt    int64  `json:"readAt"`
		} `json:"source"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &review); err != nil {
		t.Fatal(err)
	}
	if review.Source.SavedID != saved.ID || review.Source.SavedName != "work" || review.Source.Host != "machine0" || review.Source.ReadAt != saved.ReadAt {
		t.Fatalf("source: %+v", review.Source)
	}
	states := map[string]setupMachine{}
	for _, m := range review.Machines {
		states[m.Host] = m
	}
	if len(states) != 3 || states["machine0"].State != "ready" || states["machine0"].Code == "same_machine" ||
		states["machine1"].State != "ready" || states["machine2"].State != "excluded" || states["machine2"].Code != "offline" {
		t.Fatalf("machines: %+v", review.Machines)
	}
	// A batch from the held read applies to the machine the setup came from as well.
	code, batch, body := f.start(t, "setup_request_00300", review.ReadID, "", 0, 1)
	if code != http.StatusCreated || len(batch.Members) != 2 {
		t.Fatalf("start: %d %s", code, body)
	}
	for _, m := range batch.Members {
		if m.State == "excluded" {
			t.Fatalf("a member was left out: %+v", m)
		}
	}
	if batch.SourceHost != "machine0" || batch.ReadAt != saved.ReadAt || batch.SourceAgentID != "" {
		t.Fatalf("batch source: %+v", batch)
	}
	f.wait(t, batch.ID, "done")
	// Exactly one of agentId and savedId.
	for _, body := range []string{`{}`, fmt.Sprintf(`{"agentId":%q,"savedId":%q}`, f.agents[0].ID, saved.ID)} {
		if w := f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/fleet/source", body); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"setup_request_invalid"`) {
			t.Fatalf("body %s: %d %s", body, w.Code, w.Body.String())
		}
	}
	if w := f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/fleet/source", `{"savedId":"nope"}`); w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), `"setup_saved_not_found"`) {
		t.Fatalf("unknown saved setup: %d %s", w.Code, w.Body.String())
	}
}

func TestSetupFleetRefusesASavedSetupTodaysCheckRejects(t *testing.T) {
	f := setupFleetFixture(t, 2)
	f.connect(t, 1, machine(planFor(false)))
	items := []terminalproto.SetupItem{setupTestItem("claude", "settings", "settings.json", "json", `{"model":"x"}`)}
	raw, err := json.Marshal(items)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := f.st.SaveSetupFor(f.uid, "old", store.SetupBatchSource{Host: "machine0", ReadAt: 1}, raw, []byte(`[]`), false)
	if err != nil {
		t.Fatal(err)
	}
	before := len(f.calls)
	w := f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/fleet/source", fmt.Sprintf(`{"savedId":%q}`, saved.ID))
	if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), `"setup_saved_invalid"`) ||
		!strings.Contains(w.Body.String(), "That saved setup holds something this version of reet won't copy. Read the machine again and save it afresh.") {
		t.Fatalf("old saved setup: %d %s", w.Code, w.Body.String())
	}
	if len(f.calls) != before {
		t.Fatalf("a machine was asked: %v", f.calls[before:])
	}
}

// unchangedPlan is a machine whose files already match: every file is unchanged.
func unchangedPlan() terminalproto.SetupFleetResult {
	plan := planFor(false)
	plan.Files[0].State = "unchanged"
	plan.Files[0].Fields = nil
	return plan
}

// savedMachines reads the saved setup's machine rows as the page does, by host.
func savedMachines(t *testing.T, f *setupFleetAPI, id string) map[string]store.SavedSetupMachine {
	t.Helper()
	w := f.request(t, f.cookie, http.MethodGet, "/api/v2/setup/saved", "")
	if w.Code != http.StatusOK {
		t.Fatalf("list: %d %s", w.Code, w.Body.String())
	}
	var list struct {
		Saved []store.SavedSetup `json:"saved"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	out := map[string]store.SavedSetupMachine{}
	for _, v := range list.Saved {
		if v.ID != id {
			continue
		}
		for _, m := range v.Machines {
			out[m.Host] = m
		}
		return out
	}
	t.Fatalf("saved setup %s is not listed: %s", id, w.Body.String())
	return nil
}

func TestSavedSetupRemembersWhichMachinesDiffer(t *testing.T) {
	f := setupFleetFixture(t, 4)
	f.connect(t, 0, machine(unchangedPlan())) // the source: its own files are the same
	f.connect(t, 1, machine(planFor(false)))  // would merge
	f.connect(t, 2, machine(unchangedPlan()))
	saved := saveReview(t, f, f.review(t, 0, 1), "work")
	// Straight after the save: the source is the same, the machine reviewed differs, the others were never compared.
	got := savedMachines(t, f, saved.ID)
	if len(got) != 2 || got["machine0"].State != "same" || got["machine1"].State != "differs" || got["machine0"].AgentID != f.agents[0].ID || got["machine1"].CheckedAt == 0 {
		t.Fatalf("after the save: %+v", got)
	}
	if w := f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/fleet/source", fmt.Sprintf(`{"savedId":%q}`, saved.ID)); w.Code != http.StatusOK {
		t.Fatalf("review: %d %s", w.Code, w.Body.String())
	}
	got = savedMachines(t, f, saved.ID)
	if len(got) != 4 || got["machine0"].State != "same" || got["machine1"].State != "differs" || got["machine2"].State != "same" ||
		got["machine3"].State != "left_out" || got["machine3"].Code != "offline" {
		t.Fatalf("after the review: %+v", got)
	}
	// Reviewing one machine again updates that machine and leaves the others.
	if w := f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/fleet/source", fmt.Sprintf(`{"savedId":%q,"targets":[%q]}`, saved.ID, f.agents[2].ID)); w.Code != http.StatusOK {
		t.Fatalf("review one: %d %s", w.Code, w.Body.String())
	}
	if got = savedMachines(t, f, saved.ID); len(got) != 4 {
		t.Fatalf("a partial review dropped rows: %+v", got)
	}
	// Saving over "work" from a review of machine2 only answers for the source and machine2; the others' answers no longer hold.
	over := f.review(t, 0, 2)
	if w := f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/saved", fmt.Sprintf(`{"readId":%q,"name":"work","replace":true}`, over.ReadID)); w.Code != http.StatusCreated {
		t.Fatalf("replace: %d %s", w.Code, w.Body.String())
	}
	got = savedMachines(t, f, saved.ID)
	if len(got) != 4 || got["machine0"].State != "same" || got["machine2"].State != "same" || got["machine1"].Code != store.SavedSetupSavedOver || got["machine3"].Code != store.SavedSetupSavedOver {
		t.Fatalf("after saving over: %+v", got)
	}
}

// Saving over a setup does not make the machines it remembered new again. Their
// answers no longer hold, and carry no date until they are compared.
func TestSetupSavedOverKeepsItsMachines(t *testing.T) {
	f := setupFleetFixture(t, 4)
	for i := range 4 {
		f.connect(t, i, machine(planFor(false)))
	}
	saved := saveReview(t, f, f.review(t, 0, 1, 2), "work")
	if w := f.request(t, f.cookie, http.MethodPatch, "/api/v2/setup/saved/"+saved.ID, `{"forNewMachines":true}`); w.Code != http.StatusOK {
		t.Fatalf("offer: %d %s", w.Code, w.Body.String())
	}
	over := f.review(t, 0, 0)
	if w := f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/saved", fmt.Sprintf(`{"readId":%q,"name":"work","replace":true}`, over.ReadID)); w.Code != http.StatusCreated {
		t.Fatalf("replace: %d %s", w.Code, w.Body.String())
	}
	body := f.request(t, f.cookie, http.MethodGet, "/api/v2/setup/saved", "").Body.String()
	var list struct{ Saved []store.SavedSetup }
	if err := json.Unmarshal([]byte(body), &list); err != nil || len(list.Saved) != 1 {
		t.Fatalf("list: %v %s", err, body)
	}
	if got := list.Saved[0].NewMachines; len(got) != 1 || got[0].Host != "machine3" {
		t.Fatalf("new machines: %+v", got)
	}
	got := savedMachines(t, f, saved.ID)
	for _, host := range []string{"machine1", "machine2"} {
		if m := got[host]; m.State != "left_out" || m.Code != store.SavedSetupSavedOver || m.CheckedAt != 0 {
			t.Fatalf("%s: %+v", host, m)
		}
	}
	if strings.Contains(body, `"checkedAt":0`) {
		t.Fatalf("a date that is none was sent: %s", body)
	}
	listed, err := setupMCPAs(t, f, f.uid, "reet_list_setups", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(listed)
	if strings.Contains(string(raw), `"checked_at":0`) || !strings.Contains(string(raw), `"code":"saved_over"`) {
		t.Fatalf("mcp: %s", raw)
	}
	// Saved over from a review that takes in the new machine, the answer no longer calls it new as well.
	over = f.review(t, 0, 3)
	w := f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/saved", fmt.Sprintf(`{"readId":%q,"name":"work","replace":true}`, over.ReadID))
	var answer store.SavedSetup
	if err := json.Unmarshal(w.Body.Bytes(), &answer); err != nil || w.Code != http.StatusCreated {
		t.Fatalf("replace again: %d %s", w.Code, w.Body.String())
	}
	if len(answer.Machines) != 4 || len(answer.NewMachines) != 0 {
		t.Fatalf("answer: %d machines, new %+v", len(answer.Machines), answer.NewMachines)
	}
}

// A caller who leaves part way through a comparison says nothing about the
// machines that had not answered, so what was remembered stays.
func TestSetupFleetComparisonLeftPartWayKeepsTheAnswers(t *testing.T) {
	f := setupFleetFixture(t, 2)
	leave := func() {}
	f.connect(t, 0, machine(planFor(false)))
	f.connect(t, 1, func(in terminalproto.SetupFleet) terminalproto.SetupFleetResult {
		leave()
		return machine(planFor(false))(in)
	})
	saved := saveReview(t, f, f.review(t, 0, 1), "work")
	before := savedMachines(t, f, saved.ID)

	ctx, cancel := context.WithCancel(context.Background())
	leave = func() { cancel(); time.Sleep(200 * time.Millisecond) }
	r := httptest.NewRequest(http.MethodPost, "/api/v2/setup/fleet/source", strings.NewReader(fmt.Sprintf(`{"savedId":%q,"compare":true}`, saved.ID))).WithContext(ctx)
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://reet.example")
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: f.cookie})
	f.srv.ServeHTTP(httptest.NewRecorder(), r)
	if after := savedMachines(t, f, saved.ID); !maps.Equal(before, after) {
		t.Fatalf("page: %+v, was %+v", after, before)
	}

	// The same over MCP, where the call's context ends with its caller's: the
	// browser's tool route and Gaffer. (The /mcp transport lets the call finish.)
	user, ok, err := f.st.UserByID(f.uid)
	if err != nil || !ok {
		t.Fatalf("user: %v %v", ok, err)
	}
	ctx, cancel = context.WithCancel(context.Background())
	called := false
	leave = func() { called = true; cancel(); time.Sleep(200 * time.Millisecond) }
	access := mcpAccess{User: user, Connection: store.MCPConnection{ID: 7, Scope: "read"}}
	if _, err := f.srv.s.executeMCP(ctx, nil, access, "", "reet_compare_setup", map[string]any{"setup_id": saved.ID}); err != nil {
		t.Fatal(err)
	}
	if after := savedMachines(t, f, saved.ID); !called || !maps.Equal(before, after) {
		t.Fatalf("mcp: called %v: %+v, was %+v", called, after, before)
	}
}

// The page's Compare remembers how the machines stand without taking the place of
// the review the person has open, which would make its Copy and Save answer 410.
func TestSetupFleetComparisonLeavesTheOpenReviewAlone(t *testing.T) {
	f := setupFleetFixture(t, 2)
	f.connect(t, 0, machine(unchangedPlan()))
	f.connect(t, 1, machine(planFor(false)))
	saved := saveReview(t, f, f.review(t, 0, 1), "work")
	open := f.review(t, 0, 1)
	w := f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/fleet/source", fmt.Sprintf(`{"savedId":%q,"compare":true}`, saved.ID))
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "readId") {
		t.Fatalf("compare: %d %s", w.Code, w.Body.String())
	}
	if got := savedMachines(t, f, saved.ID); got["machine1"].State != "differs" || got["machine0"].State != "same" {
		t.Fatalf("after the comparison: %+v", got)
	}
	saveReview(t, f, open, "writing")
	if code, _, body := f.start(t, "setup_request_00130", open.ReadID, "", 1); code != http.StatusCreated {
		t.Fatalf("copy after a comparison: %d %s", code, body)
	}
	// A comparison is of a saved setup.
	if w := f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/fleet/source", fmt.Sprintf(`{"agentId":%q,"compare":true}`, f.agents[0].ID)); w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"setup_request_invalid"`) {
		t.Fatalf("compare without a saved setup: %d %s", w.Code, w.Body.String())
	}
}

// What a machine answered about the files a setup used to hold must not pass for how it stands against the new ones, so a
// comparison is dated from before the setup was read.
func TestAComparisonIsOlderThanASetupSavedOverWhileItRan(t *testing.T) {
	f := setupFleetFixture(t, 2)
	over := func() {}
	f.connect(t, 0, machine(unchangedPlan()))
	f.connect(t, 1, func(in terminalproto.SetupFleet) terminalproto.SetupFleetResult {
		over()
		return machine(unchangedPlan())(in)
	})
	saved := saveReview(t, f, f.review(t, 0, 1), "work")
	_, raw, err := f.st.SavedSetupItemsFor(f.uid, saved.ID)
	if err != nil {
		t.Fatal(err)
	}
	over = func() {
		time.Sleep(2 * time.Millisecond) // the dates are in milliseconds
		if _, err := f.st.SaveSetupFor(f.uid, "work", store.SetupBatchSource{Host: "machine0", ReadAt: 1}, raw, []byte(`[]`), true); err != nil {
			t.Error(err)
		}
	}
	for name, compare := range map[string]func(){
		"the page": func() {
			if w := f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/fleet/source", fmt.Sprintf(`{"savedId":%q}`, saved.ID)); w.Code != http.StatusOK {
				t.Fatalf("review: %d %s", w.Code, w.Body.String())
			}
		},
		"MCP": func() {
			if _, err := setupMCPAs(t, f, f.uid, "reet_compare_setup", map[string]any{"setup_id": saved.ID}); err != nil {
				t.Fatal(err)
			}
		},
	} {
		compare()
		got, _, err := f.st.SavedSetupItemsFor(f.uid, saved.ID)
		if err != nil || len(got.Machines) != 2 {
			t.Fatalf("%s: %+v %v", name, got.Machines, err)
		}
		for _, m := range got.Machines {
			if m.CheckedAt >= got.UpdatedAt {
				t.Errorf("%s: a comparison from before the save is dated %d, after it at %d", name, m.CheckedAt, got.UpdatedAt)
			}
		}
	}
}

// A comparison can still be out when another one, a save or a copy finishes. It answers last, but it looked first: what is
// known since stays.
func TestAComparisonThatAnswersLateDoesNotReplaceANewerAnswer(t *testing.T) {
	f := setupFleetFixture(t, 2)
	now := unchangedPlan()
	var during func()
	f.connect(t, 0, machine(unchangedPlan()))
	f.connect(t, 1, func(in terminalproto.SetupFleet) terminalproto.SetupFleetResult {
		if do := during; do != nil {
			during = nil
			do()
			return machine(planFor(false))(in) // how it was before
		}
		return machine(now)(in)
	})
	saved := saveReview(t, f, f.review(t, 0, 1), "work")
	for _, tc := range []struct {
		name, state, code string
		newer             func()
	}{
		{"another comparison", "same", "", func() {
			if _, err := setupMCPAs(t, f, f.uid, "reet_compare_setup", map[string]any{"setup_id": saved.ID}); err != nil {
				t.Error(err)
			}
		}},
		{"a save from its own review", "same", "", func() {
			if w := f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/saved", fmt.Sprintf(`{"readId":%q,"name":"work","replace":true}`, f.review(t, 0, 1).ReadID)); w.Code != http.StatusCreated {
				t.Errorf("save: %d %s", w.Code, w.Body.String())
			}
		}},
		{"a copy", "left_out", "files_changed", func() {
			now = planFor(false)
			code, batch, body := f.start(t, "setup_request_00110", f.review(t, 0, 1).ReadID, "", 1)
			if code != http.StatusCreated {
				t.Errorf("start: %d %s", code, body)
				return
			}
			f.wait(t, batch.ID, store.SoftwareBatchDone)
		}},
	} {
		during = func() {
			time.Sleep(2 * time.Millisecond) // the dates are in milliseconds
			tc.newer()
		}
		if w := f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/fleet/source", fmt.Sprintf(`{"savedId":%q}`, saved.ID)); w.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", tc.name, w.Code, w.Body.String())
		}
		if got := savedMachines(t, f, saved.ID)["machine1"]; got.State != tc.state || got.Code != tc.code {
			t.Errorf("%s finished while an older comparison was out, and the setup says %+v", tc.name, got)
		}
	}
}

// A copy or an undo can change what any saved setup says of a machine, so until the next comparison none of them says how
// it stands: on the page, in another tab or over MCP.
func TestACopyOrAnUndoEndsWhatSavedSetupsSayOfTheMachine(t *testing.T) {
	f := setupFleetFixture(t, 3)
	var undo []terminalproto.SetupFleetResult
	f.connect(t, 0, machine(planFor(false)))
	f.connect(t, 1, func(in terminalproto.SetupFleet) terminalproto.SetupFleetResult {
		if in.Op == terminalproto.SetupOpRollback {
			answer := undo[0]
			undo = undo[1:]
			return answer
		}
		return machine(planFor(false))(in)
	})
	f.connect(t, 2, machine(planFor(false)))
	work := saveReview(t, f, f.review(t, 0, 1, 2), "work")
	review := f.review(t, 0, 1, 2)
	writing := saveReview(t, f, review, "writing")
	says := func(what, state, code string) {
		t.Helper()
		for _, saved := range []store.SavedSetup{work, writing} {
			got := savedMachines(t, f, saved.ID)
			if m := got["machine1"]; m.State != state || m.Code != code {
				t.Errorf("%s: %s says %+v of the machine", what, saved.Name, m)
			}
			if m := got["machine2"]; m.State != "differs" {
				t.Errorf("%s: %s says %+v of a machine that was left alone", what, saved.Name, m)
			}
		}
	}
	compare := func() {
		t.Helper()
		for _, saved := range []store.SavedSetup{work, writing} {
			if _, err := setupMCPAs(t, f, f.uid, "reet_compare_setup", map[string]any{"setup_id": saved.ID}); err != nil {
				t.Fatal(err)
			}
		}
		says("compared", "differs", "")
	}
	says("saved", "differs", "")
	// The review it was saved from is copied too.
	code, batch, body := f.start(t, "setup_request_00120", review.ReadID, "", 1)
	if code != http.StatusCreated {
		t.Fatalf("start: %d %s", code, body)
	}
	f.wait(t, batch.ID, store.SoftwareBatchDone)
	says("copied", "left_out", "files_changed")
	list, err := setupMCPAs(t, f, f.uid, "reet_list_setups", map[string]any{})
	if text := fmt.Sprint(list); err != nil || strings.Count(text, "code:files_changed") != 2 {
		t.Errorf("over MCP: %s %v", text, err)
	}

	answer := func(state, reason string) terminalproto.SetupFleetResult {
		return terminalproto.SetupFleetResult{Op: terminalproto.SetupOpRollback, State: state, Reason: reason}
	}
	for _, tc := range []struct {
		name        string
		answer      terminalproto.SetupFleetResult
		http        int
		state, code string
	}{
		{"an undo the machine refused", answer(terminalproto.SetupRefused, terminalproto.SetupReasonChanged), http.StatusConflict, "differs", ""},
		{"an undo that stopped part way", answer(terminalproto.SetupFailed, terminalproto.SetupReasonWrite), http.StatusBadGateway, "left_out", "files_changed"},
		{"an undo that was answered with something else", terminalproto.SetupFleetResult{Op: terminalproto.SetupOpApply, State: terminalproto.SetupRefused, Reason: terminalproto.SetupReasonBusy}, http.StatusServiceUnavailable, "left_out", "files_changed"},
		{"an undo", answer(terminalproto.SetupOK, ""), http.StatusOK, "left_out", "files_changed"},
	} {
		compare()
		undo = append(undo, tc.answer)
		if w := f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/fleet/batches/"+batch.ID+"/members/0/undo", ""); w.Code != tc.http {
			t.Fatalf("%s: %d %s", tc.name, w.Code, w.Body.String())
		}
		says(tc.name, tc.state, tc.code)
	}
}

func TestSavedSetupIsOfferedToMachinesItWasNeverComparedWith(t *testing.T) {
	f := setupFleetFixture(t, 3)
	f.connect(t, 0, machine(planFor(false)))
	f.connect(t, 1, machine(planFor(false)))
	saved := saveReview(t, f, f.review(t, 0, 1), "work") // rows for machine0 (the source) and machine1
	list := func() map[string]store.SavedSetup {
		t.Helper()
		w := f.request(t, f.cookie, http.MethodGet, "/api/v2/setup/saved", "")
		if w.Code != http.StatusOK {
			t.Fatalf("list: %d %s", w.Code, w.Body.String())
		}
		var out struct {
			Saved []store.SavedSetup `json:"saved"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		byName := map[string]store.SavedSetup{}
		for _, v := range out.Saved {
			byName[v.Name] = v
		}
		return byName
	}
	if v := list()["work"]; v.ForNewMachines || len(v.NewMachines) != 0 {
		t.Fatalf("before: %+v", v)
	}
	w := f.request(t, f.cookie, http.MethodPatch, "/api/v2/setup/saved/"+saved.ID, `{"forNewMachines":true}`)
	if w.Code != http.StatusOK {
		t.Fatalf("patch: %d %s", w.Code, w.Body.String())
	}
	v := list()["work"]
	if !v.ForNewMachines || len(v.NewMachines) != 1 || v.NewMachines[0].Host != "machine2" || v.NewMachines[0].AgentID != f.agents[2].ID {
		t.Fatalf("after: %+v", v)
	}
	// The JSON name is newMachines, and the text never comes back.
	if !strings.Contains(w.Body.String(), `"newMachines"`) || strings.Contains(w.Body.String(), `"content"`) {
		t.Fatalf("patch body: %s", w.Body.String())
	}
	// A second saved setup turned on takes the offer from the first.
	other := saveReview(t, f, f.review(t, 0, 1), "other")
	if w := f.request(t, f.cookie, http.MethodPatch, "/api/v2/setup/saved/"+other.ID, `{"forNewMachines":true}`); w.Code != http.StatusOK {
		t.Fatalf("patch other: %d %s", w.Code, w.Body.String())
	}
	got := list()
	if got["work"].ForNewMachines || len(got["work"].NewMachines) != 0 || !got["other"].ForNewMachines {
		t.Fatalf("one at a time: %+v", got)
	}
	// Refusals: unknown id, unknown field, a viewer.
	if w := f.request(t, f.cookie, http.MethodPatch, "/api/v2/setup/saved/nope", `{"forNewMachines":true}`); w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), "setup_saved_not_found") {
		t.Fatalf("unknown: %d %s", w.Code, w.Body.String())
	}
	if w := f.request(t, f.cookie, http.MethodPatch, "/api/v2/setup/saved/"+saved.ID, `{"nickname":"x"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("unknown field: %d %s", w.Code, w.Body.String())
	}
	viewer, err := f.st.CreateUser("offer-viewer@example.test", "Viewer", "viewer", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if w := f.request(t, terminalLogin(t, f.st, viewer.ID), http.MethodPatch, "/api/v2/setup/saved/"+saved.ID, `{"forNewMachines":true}`); w.Code != http.StatusForbidden {
		t.Fatalf("viewer: %d", w.Code)
	}
}

func TestSetupFleetCopiesOnlyTheChosenFilesOfASavedSetupAndSavesOnlyThose(t *testing.T) {
	f := setupFleetFixture(t, 2)
	f.connect(t, 0, machine(planFor(false)))
	f.connect(t, 1, machine(planFor(false)))
	saved := saveReview(t, f, f.review(t, 0, 1), "work")
	chosen := `[{"agent":"claude","kind":"settings","name":"settings.json"}]`
	w := f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/fleet/source", fmt.Sprintf(`{"savedId":%q,"items":%s}`, saved.ID, chosen))
	if w.Code != http.StatusOK {
		t.Fatalf("source: %d %s", w.Code, w.Body.String())
	}
	var review setupReview
	if err := json.Unmarshal(w.Body.Bytes(), &review); err != nil {
		t.Fatal(err)
	}
	if len(review.Items) != 1 || review.Items[0].Name != "settings.json" {
		t.Fatalf("items: %+v", review.Items)
	}
	// Saving from the filtered review keeps only the chosen file.
	again := saveReview(t, f, review, "just settings")
	var held []terminalproto.SetupItem
	_, raw, err := f.st.SavedSetupItemsFor(f.uid, again.ID)
	if err != nil || json.Unmarshal(raw, &held) != nil || len(held) != 1 || held[0].Name != "settings.json" {
		t.Fatalf("saved items: %+v %v", held, err)
	}
	// The original keeps both files.
	_, raw, err = f.st.SavedSetupItemsFor(f.uid, saved.ID)
	if err != nil || json.Unmarshal(raw, &held) != nil || len(held) != 2 {
		t.Fatalf("original items: %+v %v", held, err)
	}
	if w := f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/fleet/source", fmt.Sprintf(`{"savedId":%q,"items":[]}`, saved.ID)); w.Code != http.StatusBadRequest {
		t.Fatalf("empty choice: %d %s", w.Code, w.Body.String())
	}
}

func TestSetupSavedRefusesANewSetupPastFifty(t *testing.T) {
	f := setupFleetFixture(t, 2)
	f.connect(t, 0, machine(planFor(false)))
	f.connect(t, 1, machine(planFor(false)))
	for i := 0; i < store.SavedSetupMax; i++ {
		if _, err := f.st.SaveSetupFor(f.uid, fmt.Sprintf("setup %d", i), store.SetupBatchSource{AgentID: "a", Host: "box", ReadAt: 1}, []byte(`[]`), []byte(`[]`), false); err != nil {
			t.Fatal(err)
		}
	}
	review := f.review(t, 0, 1)
	w := f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/saved", fmt.Sprintf(`{"readId":%q,"name":"one more"}`, review.ReadID))
	if w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), `"setup_saved_limit"`) || !strings.Contains(w.Body.String(), "You have 50 saved setups. Delete one to save another.") {
		t.Fatalf("save past the limit: %d %s", w.Code, w.Body.String())
	}
	w = f.request(t, f.cookie, http.MethodPost, "/api/v2/setup/saved", fmt.Sprintf(`{"readId":%q,"name":"setup 7","replace":true}`, review.ReadID))
	if w.Code != http.StatusCreated {
		t.Fatalf("saving over one at the limit: %d %s", w.Code, w.Body.String())
	}
}

func TestSetupSavedIsRenamed(t *testing.T) {
	f := setupFleetFixture(t, 2)
	f.connect(t, 0, machine(planFor(false)))
	f.connect(t, 1, machine(planFor(false)))
	saved := saveReview(t, f, f.review(t, 0, 1), "work")
	saveReview(t, f, f.review(t, 0, 1), "home")
	patch := func(id, body string) *httpRecord {
		w := f.request(t, f.cookie, http.MethodPatch, "/api/v2/setup/saved/"+id, body)
		return &httpRecord{Code: w.Code, Body: w.Body.String()}
	}
	machines := savedMachines(t, f, saved.ID)
	w := patch(saved.ID, `{"name":" Work "}`)
	var renamed store.SavedSetup
	if err := json.Unmarshal([]byte(w.Body), &renamed); err != nil || w.Code != http.StatusOK || renamed.Name != "Work" || renamed.ForNewMachines || strings.Contains(w.Body, "British") {
		t.Fatalf("rename: %d %s", w.Code, w.Body)
	}
	if got := savedMachines(t, f, saved.ID); !reflect.DeepEqual(got, machines) {
		t.Fatalf("machines changed: %+v, were %+v", got, machines)
	}
	for _, c := range []struct {
		id, body string
		code     int
		want     string
	}{
		{saved.ID, `{"name":"HOME"}`, http.StatusConflict, `"setup_saved_exists"`},
		{saved.ID, `{"name":"HOME"}`, http.StatusConflict, "A saved setup called HOME already exists. Choose another name."},
		{saved.ID, `{"name":""}`, http.StatusUnprocessableEntity, `"setup_saved_name"`},
		{saved.ID, fmt.Sprintf(`{"name":%q}`, strings.Repeat("a", 65)), http.StatusUnprocessableEntity, "Give the setup a name of up to 64 characters."},
		{"nope", `{"name":"x"}`, http.StatusNotFound, `"setup_saved_not_found"`},
		{saved.ID, `{}`, http.StatusBadRequest, `"setup_request_invalid"`},
		{saved.ID, `{"name":"x","forNewMachines":true}`, http.StatusBadRequest, "Choose one change: a new name, or the offer to new machines."},
	} {
		if w := patch(c.id, c.body); w.Code != c.code || !strings.Contains(w.Body, c.want) {
			t.Fatalf("%s: %d %s", c.body, w.Code, w.Body)
		}
	}
	other, err := f.st.CreateUser("rename-other@example.test", "Other", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if w := f.request(t, terminalLogin(t, f.st, other.ID), http.MethodPatch, "/api/v2/setup/saved/"+saved.ID, `{"name":"theirs"}`); w.Code != http.StatusNotFound {
		t.Fatalf("another person's rename: %d %s", w.Code, w.Body.String())
	}
	events, err := f.st.ListEventsFor(f.uid, 100, "")
	if err != nil {
		t.Fatal(err)
	}
	renames := 0
	for _, e := range events {
		if e.Action == "setup-saved" && strings.Contains(fmt.Sprintf("%s", e.Detail), "rename") && strings.Contains(fmt.Sprintf("%s", e.Detail), "Work") {
			renames++
		}
	}
	if renames != 1 {
		t.Fatalf("rename events: %d %+v", renames, events)
	}
}
