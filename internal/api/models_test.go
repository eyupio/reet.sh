package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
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

// modelsAPI is a server with machines connected in memory that answer models
// requests with answer (nil holds the request, as a lost answer).
type modelsAPI struct {
	srv    *Server
	st     *store.Store
	uid    int64
	agent  string
	cookie string
	peers  map[string]*terminalbroker.Peer
	mu     sync.Mutex
	asked  []terminalproto.Body
	answer func(terminalproto.Body) terminalproto.Body
	silent string // a machine that never answers
}

func modelsCaps() terminalproto.Capabilities {
	caps := launchCaps("opencode")
	caps.Models = true
	return caps
}

func modelsRefreshCaps() terminalproto.Capabilities {
	caps := modelsCaps()
	caps.ModelsRefresh = true
	return caps
}

func modelsDetailCaps() terminalproto.Capabilities {
	caps := modelsRefreshCaps()
	caps.ModelsDetail = true
	return caps
}

// answerNamed lists one model with every detail, for whichever agent was asked.
func answerNamed(body terminalproto.Body) terminalproto.Body {
	return terminalproto.ModelsResult{Tool: body.(terminalproto.Models).Tool, Models: []terminalproto.ModelEntry{
		{ID: "new", Name: "New", Efforts: []string{"low", "high"}},
	}}
}

func modelsAPIFixture(t *testing.T, caps terminalproto.Capabilities) *modelsAPI {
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
	// These tests count what a page asks for; the fill on connecting has its own, below.
	srv.s.terminals.OnPeerReady(nil)
	f := &modelsAPI{srv: srv, st: st, uid: uid, cookie: terminalLogin(t, st, uid), peers: map[string]*terminalbroker.Peer{}}
	f.agent = f.addMachine(t, "studio", caps)
	f.answering(func(terminalproto.Body) terminalproto.Body { return modelsListed() })
	return f
}

func (f *modelsAPI) addMachine(t *testing.T, host string, caps terminalproto.Capabilities) string {
	t.Helper()
	agent, _, err := f.st.EnrollSyncAgent(f.uid, host, "test")
	if err != nil {
		t.Fatal(err)
	}
	return f.connectMachine(t, agent, caps)
}

func (f *modelsAPI) connectMachine(t *testing.T, agent store.SyncAgent, caps terminalproto.Capabilities) string {
	t.Helper()
	record, err := f.st.BeginRemoteConnectionFor(f.uid, agent.ID, terminalbroker.ID(), caps)
	if err != nil {
		t.Fatal(err)
	}
	var p *terminalbroker.Peer
	p, err = f.srv.s.terminals.Connect(f.uid, agent.ID, record.Generation, true, func(ctx context.Context, m terminalproto.Message) error {
		reply := m
		switch op := m.Body.(type) {
		case terminalproto.Reconcile:
			reply.Body = terminalproto.Reconcile{Complete: true, Sessions: []terminalproto.SessionSnapshot{}}
		case terminalproto.Models, terminalproto.Accounts:
			f.mu.Lock()
			f.asked = append(f.asked, op)
			answer, silent := f.answer, f.silent
			f.mu.Unlock()
			if answer == nil || silent == agent.ID {
				return nil
			}
			reply.Body = answer(op)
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
		return p.Receive(decoded)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = p.Synchronize(t.Context()); err != nil {
		t.Fatal(err)
	}
	f.peers[agent.ID] = p
	return agent.ID
}

func (f *modelsAPI) answering(fn func(terminalproto.Body) terminalproto.Body) {
	f.mu.Lock()
	f.answer = fn
	f.mu.Unlock()
}

func (f *modelsAPI) sentRequests() []terminalproto.Body {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]terminalproto.Body(nil), f.asked...)
}

func modelsListed() terminalproto.ModelsResult {
	return terminalproto.ModelsResult{Tool: "opencode", Models: []terminalproto.ModelEntry{
		{ID: "anthropic/claude-sonnet-4-5", Provider: "anthropic"},
		{ID: "openai/gpt-5", Provider: "openai"},
	}, Version: "1.19.5"}
}

func modelsPath(agent, tool string) string {
	q := url.Values{}
	if tool != "" {
		q.Set("tool", tool)
	}
	return "/api/v2/machines/" + agent + "/models?" + q.Encode()
}

func modelsRefreshPath(agent string) string {
	return "/api/v2/machines/" + agent + "/models/refresh"
}

func (f *modelsAPI) get(t *testing.T, cookie, path string, headers ...string) (int, map[string]any, string) {
	t.Helper()
	r := httptest.NewRequest("GET", path, nil)
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	for i := 0; i+1 < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
	}
	w := httptest.NewRecorder()
	f.srv.ServeHTTP(w, r)
	out := map[string]any{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out, w.Body.String()
}

func (f *modelsAPI) refresh(t *testing.T, cookie, agent, body string) (int, map[string]any, string) {
	t.Helper()
	r := httptest.NewRequest("POST", modelsRefreshPath(agent), strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Origin", "https://reet.example")
	if cookie != "" {
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
	}
	w := httptest.NewRecorder()
	f.srv.ServeHTTP(w, r)
	out := map[string]any{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out, w.Body.String()
}

func modelsField(t *testing.T, out map[string]any, name string) []any {
	t.Helper()
	v, ok := out[name].([]any)
	if !ok {
		t.Fatalf("%s is %T, want an array: %v", name, out[name], out)
	}
	return v
}

func TestMachineModelsCacheHitNeedsNoMachineRead(t *testing.T) {
	f := modelsAPIFixture(t, modelsCaps())
	at := time.Now().Add(-time.Hour).UnixMilli()
	if err := f.st.UpsertMachineModelsFor(f.uid, store.MachineModels{
		AgentID: f.agent, Tool: "opencode", State: store.MachineModelsListed,
		Models: []terminalproto.ModelEntry{{ID: "cached/model", Provider: "cached"}},
		More:   true, Source: "opencode models", AgentVersion: "1.0.0", FetchedAt: at, CheckedAt: at + 100,
	}); err != nil {
		t.Fatal(err)
	}
	code, out, raw := f.get(t, f.cookie, modelsPath(f.agent, "opencode"))
	if code != 200 {
		t.Fatal(code, raw)
	}
	if out["tool"] != "opencode" || out["state"] != store.MachineModelsListed {
		t.Fatal(raw)
	}
	models := modelsField(t, out, "models")
	if len(models) != 1 || models[0].(map[string]any)["id"] != "cached/model" {
		t.Fatal(raw)
	}
	if out["fetchedAt"] != float64(at) || out["checkedAt"] != float64(at+100) || out["version"] != "1.0.0" || out["more"] != true {
		t.Fatal(raw)
	}
	if out["sentence"] != "Models read from studio." {
		t.Fatal(raw)
	}
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Fatal("a cache hit reached the machine", sent)
	}
}

func TestMachineModelsFirstReadIsSynchronousAndStored(t *testing.T) {
	f := modelsAPIFixture(t, modelsCaps())
	code, out, raw := f.get(t, f.cookie, modelsPath(f.agent, "opencode"))
	if code != 200 || out["state"] != store.MachineModelsListed {
		t.Fatal(code, raw)
	}
	if models := modelsField(t, out, "models"); len(models) != 2 {
		t.Fatal(raw)
	}
	if out["reason"] != "" || out["sentence"] != "Models read from studio." {
		t.Fatal(raw)
	}
	if out["fetchedAt"] == nil || out["checkedAt"] == nil {
		t.Fatal("a listed read has timestamps", raw)
	}
	sent := f.sentRequests()
	if len(sent) != 1 || sent[0] != (terminalproto.Models{Tool: "opencode"}) {
		t.Fatal("request", sent)
	}
	row, ok, err := f.st.MachineModelsFor(f.uid, f.agent, "opencode")
	if err != nil || !ok || row.State != store.MachineModelsListed || len(row.Models) != 2 || row.FetchedAt == 0 {
		t.Fatal("not stored", row, ok, err)
	}
	// The next read is from the cache.
	if code, _, raw := f.get(t, f.cookie, modelsPath(f.agent, "opencode")); code != 200 {
		t.Fatal(code, raw)
	}
	if sent := f.sentRequests(); len(sent) != 1 {
		t.Fatal("a second read reached the machine", sent)
	}
}

func TestMachineModelsStatesWithoutACache(t *testing.T) {
	t.Run("offline", func(t *testing.T) {
		f := modelsAPIFixture(t, modelsCaps())
		f.peers[f.agent].Close()
		code, out, raw := f.get(t, f.cookie, modelsPath(f.agent, "opencode"))
		if code != 200 || out["state"] != "offline" || out["sentence"] != sentenceMachineOffline || out["fetchedAt"] != nil {
			t.Fatal(code, raw)
		}
		if len(f.sentRequests()) != 0 {
			t.Fatal("an offline machine was sent a read")
		}
	})
	t.Run("update", func(t *testing.T) {
		caps := modelsCaps()
		caps.Models = false
		f := modelsAPIFixture(t, caps)
		code, out, raw := f.get(t, f.cookie, modelsPath(f.agent, "opencode"))
		if code != 200 || out["state"] != "update" || out["sentence"] != "Update reet on that machine to read its models." {
			t.Fatal(code, raw)
		}
		if len(f.sentRequests()) != 0 {
			t.Fatal("an old connector was sent a read")
		}
	})
	t.Run("off", func(t *testing.T) {
		caps := modelsCaps()
		caps.Models, caps.ModelsOff = false, true
		f := modelsAPIFixture(t, caps)
		code, out, raw := f.get(t, f.cookie, modelsPath(f.agent, "opencode"))
		if code != 200 || out["state"] != "off" || out["sentence"] != "Models are switched off on that machine." {
			t.Fatal(code, raw)
		}
	})
	t.Run("unsupported", func(t *testing.T) {
		f := modelsAPIFixture(t, modelsCaps())
		f.answering(func(terminalproto.Body) terminalproto.Body {
			return terminalproto.ModelsResult{Tool: "opencode", Reason: terminalproto.ModelsUnsupported}
		})
		code, out, raw := f.get(t, f.cookie, modelsPath(f.agent, "opencode"))
		if code != 200 || out["state"] != store.MachineModelsUnsupported || out["reason"] != "unsupported" ||
			out["sentence"] != "reet can’t read this agent’s models; showing suggestions." {
			t.Fatal(code, raw)
		}
		row, ok, err := f.st.MachineModelsFor(f.uid, f.agent, "opencode")
		if err != nil || !ok || row.State != store.MachineModelsUnsupported || row.FetchedAt != 0 {
			t.Fatal("unsupported not cached", row, ok, err)
		}
	})
	t.Run("timeout", func(t *testing.T) {
		f := modelsAPIFixture(t, modelsCaps())
		f.answering(func(terminalproto.Body) terminalproto.Body {
			return terminalproto.ModelsResult{Tool: "opencode", Reason: terminalproto.ModelsTimedOut}
		})
		code, out, raw := f.get(t, f.cookie, modelsPath(f.agent, "opencode"))
		if code != 200 || out["state"] != store.MachineModelsFailed || out["reason"] != "timed_out" ||
			out["sentence"] != "That machine didn't answer in time. Try again." {
			t.Fatal(code, raw)
		}
	})
	t.Run("broker timeout", func(t *testing.T) {
		old := terminalbroker.ModelsCallTimeout
		terminalbroker.ModelsCallTimeout = 50 * time.Millisecond
		t.Cleanup(func() { terminalbroker.ModelsCallTimeout = old })
		f := modelsAPIFixture(t, modelsCaps())
		f.answering(nil)
		code, out, raw := f.get(t, f.cookie, modelsPath(f.agent, "opencode"))
		if code != 200 || out["state"] != store.MachineModelsFailed || out["reason"] != "timed_out" ||
			out["sentence"] != "That machine didn't answer in time. Try again." || out["fetchedAt"] != nil {
			t.Fatal(code, raw)
		}
		row, ok, err := f.st.MachineModelsFor(f.uid, f.agent, "opencode")
		if err != nil || !ok || row.State != store.MachineModelsFailed || row.Reason != terminalproto.ModelsTimedOut || row.FetchedAt != 0 {
			t.Fatal("timeout not cached", row, ok, err)
		}
	})
	t.Run("failed", func(t *testing.T) {
		f := modelsAPIFixture(t, modelsCaps())
		f.answering(func(terminalproto.Body) terminalproto.Body {
			return terminalproto.ModelsResult{Tool: "opencode", Reason: terminalproto.ModelsExited}
		})
		code, out, raw := f.get(t, f.cookie, modelsPath(f.agent, "opencode"))
		if code != 200 || out["state"] != store.MachineModelsFailed || out["reason"] != "exited" ||
			out["sentence"] != "That machine couldn't read its models." {
			t.Fatal(code, raw)
		}
		if models := modelsField(t, out, "models"); len(models) != 0 {
			t.Fatal(raw)
		}
	})
}

func TestMachineModelsRefreshOfflineKeepsTheCachedList(t *testing.T) {
	f := modelsAPIFixture(t, modelsCaps())
	if err := f.st.UpsertMachineModelsFor(f.uid, store.MachineModels{
		AgentID: f.agent, Tool: "opencode", State: store.MachineModelsListed,
		Models: []terminalproto.ModelEntry{{ID: "cached/model", Provider: "cached"}},
		Source: "opencode models", FetchedAt: 1000, CheckedAt: 1100,
	}); err != nil {
		t.Fatal(err)
	}
	f.peers[f.agent].Close()
	code, out, raw := f.refresh(t, f.cookie, f.agent, `{"tool":"opencode"}`)
	if code != 200 || out["state"] != "offline" || out["sentence"] != sentenceMachineOffline {
		t.Fatal(code, raw)
	}
	if models := modelsField(t, out, "models"); len(models) != 1 || models[0].(map[string]any)["id"] != "cached/model" {
		t.Fatal("the cached list was dropped", raw)
	}
	if out["fetchedAt"] != float64(1000) {
		t.Fatal("the last good fetchedAt was lost", raw)
	}
}

func TestMachineModelsRefreshAsksForAFreshList(t *testing.T) {
	f := modelsAPIFixture(t, modelsRefreshCaps())
	if code, _, raw := f.refresh(t, f.cookie, f.agent, `{"tool":"opencode"}`); code != 200 {
		t.Fatal(code, raw)
	}
	sent := f.sentRequests()
	if len(sent) != 1 || sent[0] != (terminalproto.Models{Tool: "opencode", Refresh: true}) {
		t.Fatal("refresh did not ask the machine for a fresh list", sent)
	}
}

func TestMachineModelsRefreshOnAnOlderMachine(t *testing.T) {
	f := modelsAPIFixture(t, modelsCaps())
	if code, _, raw := f.refresh(t, f.cookie, f.agent, `{"tool":"opencode"}`); code != 200 {
		t.Fatal(code, raw)
	}
	sent := f.sentRequests()
	if len(sent) != 1 || sent[0] != (terminalproto.Models{Tool: "opencode"}) {
		t.Fatal("refresh field sent to a machine that did not negotiate it", sent)
	}
}

func TestMachineModelsRefreshKeepsLastGoodOnFailure(t *testing.T) {
	f := modelsAPIFixture(t, modelsCaps())
	code, out, raw := f.refresh(t, f.cookie, f.agent, `{"tool":"opencode"}`)
	if code != 200 || out["state"] != store.MachineModelsListed {
		t.Fatal(code, raw)
	}
	firstFetched := out["fetchedAt"]
	if models := modelsField(t, out, "models"); len(models) != 2 {
		t.Fatal(raw)
	}
	f.answering(func(terminalproto.Body) terminalproto.Body {
		return terminalproto.ModelsResult{Tool: "opencode", Reason: terminalproto.ModelsExited}
	})
	code, out, raw = f.refresh(t, f.cookie, f.agent, `{"tool":"opencode"}`)
	if code != 200 || out["state"] != store.MachineModelsFailed || out["reason"] != "exited" || out["sentence"] != "That machine couldn't read its models." {
		t.Fatal(code, raw)
	}
	if models := modelsField(t, out, "models"); len(models) != 2 || models[0].(map[string]any)["id"] != "anthropic/claude-sonnet-4-5" {
		t.Fatal("failed refresh lost the last good list", raw)
	}
	if out["fetchedAt"] != firstFetched || out["checkedAt"] == nil {
		t.Fatal("failed refresh changed fetchedAt", raw)
	}
	// The cache also keeps the last good list.
	code, out, raw = f.get(t, f.cookie, modelsPath(f.agent, "opencode"))
	if code != 200 || out["state"] != store.MachineModelsFailed || len(modelsField(t, out, "models")) != 2 {
		t.Fatal(code, raw)
	}
}

// A person may refresh every agent's list at once: each agent has its own allowance.
func TestMachineModelsRefreshLimitIsPerAgent(t *testing.T) {
	f := modelsAPIFixture(t, modelsDetailCaps())
	f.answering(answerNamed)
	for range 2 {
		for _, tool := range terminalproto.LaunchTools() {
			if code, _, raw := f.refresh(t, f.cookie, f.agent, `{"tool":"`+tool+`"}`); code != 200 {
				t.Fatal(tool, code, raw)
			}
		}
	}
}

func TestMachineModelsRefreshRateLimit(t *testing.T) {
	f := modelsAPIFixture(t, modelsCaps())
	for i := 0; i < 6; i++ {
		if code, _, raw := f.refresh(t, f.cookie, f.agent, `{"tool":"opencode"}`); code != 200 {
			t.Fatal(i, code, raw)
		}
	}
	code, out, raw := f.refresh(t, f.cookie, f.agent, `{"tool":"opencode"}`)
	if code != http.StatusTooManyRequests || out["code"] != "models_rate_limited" {
		t.Fatal("7th refresh", code, raw)
	}
	if sent := f.sentRequests(); len(sent) != 6 {
		t.Fatal("the rate-limited refresh reached the machine", sent)
	}
	second := f.addMachine(t, "laptop", modelsCaps())
	if code, _, raw := f.refresh(t, f.cookie, second, `{"tool":"opencode"}`); code != 200 {
		t.Fatal("another machine", code, raw)
	}
}

func TestMachineModelsRefreshBusy(t *testing.T) {
	f := modelsAPIFixture(t, modelsCaps())
	f.answering(func(terminalproto.Body) terminalproto.Body {
		return terminalproto.ModelsResult{Tool: "opencode", Reason: terminalproto.ModelsConflict}
	})
	code, out, raw := f.refresh(t, f.cookie, f.agent, `{"tool":"opencode"}`)
	if code != http.StatusConflict || out["code"] != "models_busy" ||
		out["error"] != "That machine is already reading its models. Try again in a moment." {
		t.Fatal(code, raw)
	}
}

func TestMachineModelsRefreshIsStrict(t *testing.T) {
	f := modelsAPIFixture(t, modelsCaps())
	for name, body := range map[string]string{
		"unknown field": `{"tool":"opencode","extra":true}`,
		"invalid tool":  `{"tool":"pi"}`,
		"trailing":      `{"tool":"opencode"} {}`,
	} {
		if code, _, raw := f.refresh(t, f.cookie, f.agent, body); code != http.StatusBadRequest {
			t.Fatal(name, code, raw)
		}
	}
	if len(f.sentRequests()) != 0 {
		t.Fatal("an invalid refresh reached the machine")
	}
}

func TestModelsListReadsMachinesWithNoCachedRowOnce(t *testing.T) {
	f := modelsAPIFixture(t, modelsCaps())
	for i := 0; i < 2; i++ {
		code, out, raw := f.get(t, f.cookie, "/api/v2/models?tool=opencode")
		if code != 200 {
			t.Fatal(code, raw)
		}
		machines := modelsField(t, out, "machines")
		if len(machines) != 1 {
			t.Fatal("machines", raw)
		}
		m := machines[0].(map[string]any)
		if m["host"] != "studio" || m["state"] != store.MachineModelsListed || len(modelsField(t, m, "models")) != 2 {
			t.Fatal(raw)
		}
	}
	if sent := f.sentRequests(); len(sent) != 1 {
		t.Fatal("models list asked the machine more than once", len(sent))
	}
}

func TestModelsListRefusesCrossSiteReads(t *testing.T) {
	f := modelsAPIFixture(t, modelsCaps())
	code, out, raw := f.get(t, f.cookie, "/api/v2/models?tool=opencode", "Sec-Fetch-Site", "cross-site")
	if code != http.StatusForbidden || out["code"] != "origin_refused" {
		t.Fatal(code, raw)
	}
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Fatal("a cross-site read reached the machine", sent)
	}
}

func TestModelsListServesCurrentRowsAndMapsHosts(t *testing.T) {
	f := modelsAPIFixture(t, modelsCaps())
	second := f.addMachine(t, "laptop", modelsCaps())
	at := time.Now().UnixMilli()
	for _, row := range []struct {
		agent string
		host  string
	}{
		{f.agent, "studio"},
		{second, "laptop"},
	} {
		if err := f.st.UpsertMachineModelsFor(f.uid, store.MachineModels{
			AgentID: row.agent, Tool: "opencode", State: store.MachineModelsListed,
			Models: []terminalproto.ModelEntry{{ID: "provider/model", Provider: "provider"}},
			Source: "opencode models", FetchedAt: at, CheckedAt: at,
		}); err != nil {
			t.Fatal(err)
		}
	}
	other, err := f.st.CreateUser("models-list-other@example.test", "Other", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	otherAgent, _, err := f.st.EnrollSyncAgent(other.ID, "other-host", "test")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.st.UpsertMachineModelsFor(other.ID, store.MachineModels{
		AgentID: otherAgent.ID, Tool: "opencode", State: store.MachineModelsListed,
		Models: []terminalproto.ModelEntry{{ID: "other/model", Provider: "other"}}, FetchedAt: 2000, CheckedAt: 2000,
	}); err != nil {
		t.Fatal(err)
	}
	code, out, raw := f.get(t, f.cookie, "/api/v2/models?tool=opencode")
	if code != 200 {
		t.Fatal(code, raw)
	}
	machines := modelsField(t, out, "machines")
	if len(machines) != 2 {
		t.Fatal("cache rows", raw)
	}
	hosts := map[string]bool{}
	for _, item := range machines {
		m := item.(map[string]any)
		hosts[m["host"].(string)] = true
		if m["agentId"] != f.agent && m["agentId"] != second {
			t.Fatal("another account's row leaked", raw)
		}
		if m["state"] != store.MachineModelsListed || m["fetchedAt"] != float64(at) || m["sentence"] == "" {
			t.Fatal(raw)
		}
	}
	if !hosts["studio"] || !hosts["laptop"] {
		t.Fatal("hosts", raw)
	}
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Fatal("the list read the machine", sent)
	}
	if code, _, _ := f.get(t, f.cookie, "/api/v2/models?tool=pi"); code != http.StatusBadRequest {
		t.Fatal("invalid tool", code)
	}
}

func TestModelsRoutesAreOwnerScoped(t *testing.T) {
	f := modelsAPIFixture(t, modelsCaps())
	other, err := f.st.CreateUser("models-scope-other@example.test", "Other", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	otherCookie := terminalLogin(t, f.st, other.ID)
	code, out, raw := f.get(t, otherCookie, modelsPath(f.agent, "opencode"))
	if code != 200 || out["state"] != "offline" || out["sentence"] != sentenceMachineOffline {
		t.Fatal(code, raw)
	}
	if code, out, raw := f.get(t, otherCookie, "/api/v2/models?tool=opencode"); code != 200 || len(modelsField(t, out, "machines")) != 0 {
		t.Fatal("another account saw a cache row", code, raw)
	}
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Fatal("another account reached the machine", sent)
	}
}

func TestModelsRoutesRefuseQueryCredentials(t *testing.T) {
	f := modelsAPIFixture(t, modelsCaps())
	for _, path := range []string{
		modelsPath(f.agent, "opencode") + "&t=fixture-owner",
		modelsRefreshPath(f.agent) + "?t=fixture-owner",
	} {
		method := "GET"
		if strings.HasSuffix(path, "/refresh?t=fixture-owner") {
			method = "POST"
		}
		r := httptest.NewRequest(method, path, strings.NewReader(`{"tool":"opencode"}`))
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		r.Header.Set("Origin", "https://reet.example")
		r.Header.Set("Content-Type", "application/json")
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: f.cookie})
		w := httptest.NewRecorder()
		f.srv.ServeHTTP(w, r)
		if w.Code != http.StatusBadRequest && w.Code != http.StatusForbidden {
			t.Fatal(path, w.Code, w.Body.String())
		}
	}
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Fatal("a URL credential reached the machine", sent)
	}
}

func TestModelsAuditIsRefreshOnlyAndMetadataOnly(t *testing.T) {
	f := modelsAPIFixture(t, modelsCaps())
	if code, _, raw := f.get(t, f.cookie, modelsPath(f.agent, "opencode")); code != 200 {
		t.Fatal(code, raw)
	}
	if events := worktreeEvents(t, f.st, f.uid, "machine-models-read"); len(events) != 0 {
		t.Fatal("a cache read was audited", events)
	}
	if code, _, raw := f.refresh(t, f.cookie, f.agent, `{"tool":"opencode"}`); code != 200 {
		t.Fatal(code, raw)
	}
	events := worktreeEvents(t, f.st, f.uid, "machine-models-read")
	if len(events) != 1 {
		t.Fatal("refresh audit", events)
	}
	if strings.Contains(events[0].Detail, "anthropic/claude") || strings.Contains(events[0].Detail, "openai/gpt") {
		t.Fatal("audit detail carried model ids", events[0].Detail)
	}
	detail := map[string]any{}
	if err := json.Unmarshal([]byte(events[0].Detail), &detail); err != nil {
		t.Fatal(err)
	}
	if len(detail) != 4 || detail["machine"] != f.agent || detail["tool"] != "opencode" || detail["state"] != store.MachineModelsListed || detail["count"] != float64(2) {
		t.Fatal("audit detail", detail)
	}
	if code, _, raw := f.get(t, f.cookie, modelsPath(f.agent, "opencode")); code != 200 {
		t.Fatal(code, raw)
	}
	if events := worktreeEvents(t, f.st, f.uid, "machine-models-read"); len(events) != 1 {
		t.Fatal("a cache read was audited", events)
	}
}

// Which cached rows are answered as they are, and which are read again.
func TestMachineModelsReadsAgainWhatIsNotCurrent(t *testing.T) {
	ago := func(d time.Duration) int64 { return time.Now().Add(-d).UnixMilli() }
	old := []terminalproto.ModelEntry{{ID: "old"}}
	const listed, failed, unsupported, off = store.MachineModelsListed, store.MachineModelsFailed, store.MachineModelsUnsupported, store.MachineModelsOff
	own, before := modelsSource("codex", true), modelsSource("opencode", false)
	for name, tc := range map[string]struct {
		caps    terminalproto.Capabilities
		offline bool
		row     store.MachineModels
		asked   bool
		state   string
		model   string
	}{
		"fresh":                         {caps: modelsDetailCaps(), row: store.MachineModels{Tool: "codex", State: listed, Models: old, Source: own, FetchedAt: ago(time.Hour)}, state: listed, model: "old"},
		"a day old":                     {caps: modelsDetailCaps(), row: store.MachineModels{Tool: "codex", State: listed, Models: old, Source: own, FetchedAt: ago(25 * time.Hour)}, asked: true, state: listed, model: "new"},
		"a day old, offline":            {caps: modelsDetailCaps(), offline: true, row: store.MachineModels{Tool: "codex", State: listed, Models: old, Source: own, FetchedAt: ago(25 * time.Hour)}, state: listed, model: "old"},
		"unsupported before the update": {caps: modelsDetailCaps(), row: store.MachineModels{Tool: "codex", State: unsupported, Reason: terminalproto.ModelsUnsupported, CheckedAt: ago(time.Second)}, asked: true, state: listed, model: "new"},
		"unsupported, not updated yet":  {caps: modelsCaps(), row: store.MachineModels{Tool: "codex", State: unsupported, Reason: terminalproto.ModelsUnsupported, CheckedAt: ago(time.Second)}, state: "update"},
		"switched back on":              {caps: modelsDetailCaps(), row: store.MachineModels{Tool: "codex", State: off, Reason: terminalproto.ModelsOff, CheckedAt: ago(time.Second)}, asked: true, state: listed, model: "new"},
		"opencode, before details":      {caps: modelsDetailCaps(), row: store.MachineModels{Tool: "opencode", State: listed, Models: old, Source: before, FetchedAt: ago(time.Hour)}, asked: true, state: listed, model: "new"},
		"opencode, not updated yet":     {caps: modelsCaps(), row: store.MachineModels{Tool: "opencode", State: listed, Models: old, Source: before, FetchedAt: ago(time.Hour)}, state: listed, model: "old"},
		"failed just now":               {caps: modelsDetailCaps(), row: store.MachineModels{Tool: "codex", State: failed, Reason: terminalproto.ModelsTimedOut, CheckedAt: ago(time.Minute)}, state: failed},
		"failed a while ago":            {caps: modelsDetailCaps(), row: store.MachineModels{Tool: "codex", State: failed, Reason: terminalproto.ModelsTimedOut, CheckedAt: ago(10 * time.Minute)}, asked: true, state: listed, model: "new"},
		"signed out just now":           {caps: modelsDetailCaps(), row: store.MachineModels{Tool: "codex", State: failed, Reason: terminalproto.ModelsSignedOut, CheckedAt: ago(time.Second)}, asked: true, state: listed, model: "new"},
	} {
		t.Run(name, func(t *testing.T) {
			// One machine and both routes: each is asked on its own server.
			for _, route := range []string{"machine", "account"} {
				f := modelsAPIFixture(t, tc.caps)
				f.answering(answerNamed)
				if tc.offline {
					f.peers[f.agent].Close()
				}
				row := tc.row
				row.AgentID = f.agent
				if err := f.st.UpsertMachineModelsFor(f.uid, row); err != nil {
					t.Fatal(err)
				}
				path := modelsPath(f.agent, row.Tool)
				if route == "account" {
					path = "/api/v2/models?tool=" + row.Tool
				}
				code, out, raw := f.get(t, f.cookie, path)
				if route == "account" {
					out = modelsField(t, out, "machines")[0].(map[string]any)
					if out["agentId"] != f.agent {
						t.Fatal("agentId", raw)
					}
				}
				if code != 200 || out["state"] != tc.state || (len(f.sentRequests()) == 1) != tc.asked {
					t.Fatal(route, code, raw, f.sentRequests())
				}
				models := modelsField(t, out, "models")
				if tc.model == "" && len(models) != 0 || tc.model != "" && (len(models) != 1 || models[0].(map[string]any)["id"] != tc.model) {
					t.Fatal(route, raw)
				}
				if tc.model == "new" && (models[0].(map[string]any)["name"] != "New" || len(models[0].(map[string]any)["efforts"].([]any)) != 2) {
					t.Fatal("details lost", route, raw)
				}
			}
		})
	}
}

// A stale list outlives the read that failed to replace it, and a busy machine changes nothing.
func TestMachineModelsNeverLosesAGoodList(t *testing.T) {
	for _, reason := range []terminalproto.ModelsReason{terminalproto.ModelsTimedOut, terminalproto.ModelsConflict} {
		f := modelsAPIFixture(t, modelsDetailCaps())
		f.answering(func(terminalproto.Body) terminalproto.Body {
			return terminalproto.ModelsResult{Tool: "codex", Reason: reason}
		})
		kept := store.MachineModels{AgentID: f.agent, Tool: "codex", State: store.MachineModelsListed, Models: []terminalproto.ModelEntry{{ID: "old"}}, Source: modelsSource("codex", true), FetchedAt: 1000, CheckedAt: 1000}
		if err := f.st.UpsertMachineModelsFor(f.uid, kept); err != nil {
			t.Fatal(err)
		}
		code, out, raw := f.get(t, f.cookie, modelsPath(f.agent, "codex"))
		want := store.MachineModelsFailed
		if reason == terminalproto.ModelsConflict {
			want = store.MachineModelsListed
		}
		if code != 200 || out["state"] != want || len(modelsField(t, out, "models")) != 1 || out["fetchedAt"] != float64(1000) {
			t.Fatal(reason, code, raw)
		}
		row, _, err := f.st.MachineModelsFor(f.uid, f.agent, "codex")
		if err != nil || row.State != want || len(row.Models) != 1 {
			t.Fatal(reason, "stored", row, err)
		}
	}
}

func TestMachineModelsConflictIsNotStored(t *testing.T) {
	f := modelsAPIFixture(t, modelsDetailCaps())
	f.answering(func(terminalproto.Body) terminalproto.Body {
		return terminalproto.ModelsResult{Tool: "codex", Reason: terminalproto.ModelsConflict}
	})
	code, out, raw := f.get(t, f.cookie, modelsPath(f.agent, "codex"))
	if code != 200 || out["sentence"] != sentenceModelsBusy {
		t.Fatal(code, raw)
	}
	if _, found, err := f.st.MachineModelsFor(f.uid, f.agent, "codex"); found || err != nil {
		t.Fatal("busy was stored", err)
	}
}

func TestMachineModelsSignedOutNamesTheAgent(t *testing.T) {
	f := modelsAPIFixture(t, modelsDetailCaps())
	f.answering(func(body terminalproto.Body) terminalproto.Body {
		return terminalproto.ModelsResult{Tool: body.(terminalproto.Models).Tool, Reason: terminalproto.ModelsSignedOut}
	})
	for tool, want := range map[string]string{
		"codex":   "Sign in to Codex on that machine to read its models.",
		"copilot": "Sign in to GitHub Copilot on that machine to read its models.",
	} {
		if code, out, raw := f.get(t, f.cookie, modelsPath(f.agent, tool)); code != 200 || out["reason"] != "signed_out" || out["sentence"] != want {
			t.Fatal(code, raw)
		}
	}
}

// Machines are read side by side, each answer names its machine, and one that
// holds up its answer does not take the others' lists with it.
func TestModelsListNamesEveryMachine(t *testing.T) {
	old := terminalbroker.ModelsCallTimeout
	terminalbroker.ModelsCallTimeout = 300 * time.Millisecond
	t.Cleanup(func() { terminalbroker.ModelsCallTimeout = old })
	f := modelsAPIFixture(t, modelsDetailCaps())
	older, gone := f.addMachine(t, "older", modelsCaps()), f.addMachine(t, "gone", modelsDetailCaps())
	f.peers[gone].Close()
	switchedOff := modelsCaps()
	switchedOff.Models, switchedOff.ModelsOff = false, true
	off := f.addMachine(t, "off", switchedOff)
	silent := f.addMachine(t, "silent", modelsDetailCaps())
	f.mu.Lock()
	f.silent = silent
	f.mu.Unlock()
	f.answering(answerNamed)
	code, out, raw := f.get(t, f.cookie, "/api/v2/models?tool=codex")
	if code != 200 {
		t.Fatal(code, raw)
	}
	got := map[string]any{}
	for _, one := range modelsField(t, out, "machines") {
		m := one.(map[string]any)
		got[m["agentId"].(string)] = m["state"]
	}
	want := map[string]any{f.agent: "listed", older: "update", gone: "offline", off: "off", silent: "failed"}
	if !reflect.DeepEqual(got, want) {
		t.Fatal(raw)
	}
}

// A model list reet cannot read is worded one way: the sentence the controller
// sends, the one the web client falls back to and the one a machine's settings
// show are the same words.
func TestShowingSuggestionsIsWordedOneWay(t *testing.T) {
	for _, file := range []string{"../../web/src/lib/models.ts", "../../web/src/lib/MachineSettings.svelte"} {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(src), sentenceModelsUnsupported) {
			t.Errorf("%s does not say %q", file, sentenceModelsUnsupported)
		}
	}
}

// waitForModels waits until the machine has a row for each of these agents.
func (f *modelsAPI) waitForModels(t *testing.T, state string, tools ...string) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		missing := ""
		for _, tool := range tools {
			if row, ok, err := f.st.MachineModelsFor(f.uid, f.agent, tool); err != nil || !ok || row.State != state {
				missing = tool
			}
		}
		if missing == "" {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("no %s row for %s", state, missing)
		}
	}
}

func modelsFillCaps() terminalproto.Capabilities {
	caps := modelsDetailCaps()
	caps.Tools = []string{"claude", "opencode"}
	return caps
}

// reconnect synchronizes the machine's connection again, with the server's own hook in place.
func (f *modelsAPI) reconnect(t *testing.T) {
	t.Helper()
	f.srv.s.terminals.OnPeerReady(f.srv.s.onPeerReady)
	if err := f.peers[f.agent].Synchronize(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestAConnectedMachinesModelsAreReadWithNoPageOpen(t *testing.T) {
	f := modelsAPIFixture(t, modelsFillCaps())
	f.answering(answerNamed)
	f.reconnect(t)
	f.waitForModels(t, store.MachineModelsListed, "claude", "opencode")
	// Only the agents it has, once each; a later connection finds the lists current.
	f.reconnect(t)
	time.Sleep(100 * time.Millisecond)
	if sent := f.sentRequests(); len(sent) != 2 {
		t.Fatal("asked for", sent)
	}
}

func TestAnOlderMachineIsAskedForNoModelsItCannotList(t *testing.T) {
	caps := modelsCaps()
	caps.Tools = []string{"claude", "opencode"}
	f := modelsAPIFixture(t, caps)
	f.reconnect(t)
	f.waitForModels(t, store.MachineModelsListed, "opencode")
	time.Sleep(50 * time.Millisecond)
	if sent := f.sentRequests(); len(sent) != 1 || sent[0] != (terminalproto.Models{Tool: "opencode"}) {
		t.Fatal("asked for", sent)
	}
}

func TestAskingForCrewOptionsFillsTheModels(t *testing.T) {
	caps := modelsFillCaps()
	caps.ACP = true
	f := modelsAPIFixture(t, caps)
	signedOut := func(body terminalproto.Body) terminalproto.Body {
		return terminalproto.ModelsResult{Tool: body.(terminalproto.Models).Tool, Reason: terminalproto.ModelsSignedOut}
	}
	f.answering(signedOut)
	ask := func() {
		t.Helper()
		if _, _, err := f.srv.s.crewOptionsOn(f.uid, f.agent); err != nil {
			t.Fatal(err)
		}
	}
	ask()
	f.waitForModels(t, store.MachineModelsFailed, "claude", "opencode")
	// An agent that asks often does not start a signed-out one each time.
	ask()
	time.Sleep(100 * time.Millisecond)
	if sent := f.sentRequests(); len(sent) != 2 {
		t.Fatal("asked for", sent)
	}
	// After a while it is tried again, and the list is there with no page opened.
	for _, tool := range []string{"claude", "opencode"} {
		old := time.Now().Add(-modelsRetryAfter - time.Second).UnixMilli()
		if err := f.st.UpsertMachineModelsFor(f.uid, store.MachineModels{AgentID: f.agent, Tool: tool, State: store.MachineModelsFailed, Reason: terminalproto.ModelsSignedOut, CheckedAt: old}); err != nil {
			t.Fatal(err)
		}
	}
	f.answering(answerNamed)
	ask()
	f.waitForModels(t, store.MachineModelsListed, "claude", "opencode")
}

func TestAPageSharesTheReadThatIsFillingTheModels(t *testing.T) {
	f := modelsAPIFixture(t, modelsFillCaps())
	started, release := f.holdModels()
	f.reconnect(t)
	<-started
	type answer struct {
		out map[string]any
		raw string
	}
	got := make(chan answer, 1)
	go func() {
		_, out, raw := f.get(t, f.cookie, modelsPath(f.agent, "claude"))
		got <- answer{out, raw}
	}()
	time.Sleep(100 * time.Millisecond)
	close(release)
	if a := <-got; a.out["state"] != store.MachineModelsListed {
		t.Fatal(a.raw)
	}
	f.waitForModels(t, store.MachineModelsListed, "claude", "opencode")
	if sent := f.sentRequests(); len(sent) != 2 {
		t.Fatal("a page asked for a list that was being read", sent)
	}
}

// holdModels makes the machine hold each answer until release is closed, and says when it is asked.
func (f *modelsAPI) holdModels() (started, release chan struct{}) {
	started, release = make(chan struct{}, 8), make(chan struct{})
	f.answering(func(body terminalproto.Body) terminalproto.Body {
		started <- struct{}{}
		<-release
		return answerNamed(body)
	})
	return started, release
}

func TestAnAgentInstalledWhileTheModelsFillIsReadToo(t *testing.T) {
	f := modelsAPIFixture(t, modelsFillCaps())
	started, release := f.holdModels()
	f.reconnect(t)
	<-started
	kept, err := f.st.RemoteCapabilitiesFor(f.uid, f.agent)
	if err != nil {
		t.Fatal(err)
	}
	caps := kept.Capabilities
	caps.Tools = []string{"claude", "codex", "opencode"}
	if err := f.st.UpdateRemoteCapabilitiesFor(f.uid, f.agent, kept.InstanceID, kept.Generation, caps); err != nil {
		t.Fatal(err)
	}
	f.reconnect(t)
	time.Sleep(100 * time.Millisecond) // the second call joins the fill
	close(release)
	f.waitForModels(t, store.MachineModelsListed, "claude", "codex", "opencode")
}

func TestCloseWaitsForTheModelsItIsReading(t *testing.T) {
	f := modelsAPIFixture(t, modelsFillCaps())
	started, release := f.holdModels()
	f.reconnect(t)
	<-started
	closed := make(chan struct{})
	go func() { f.srv.Close(); close(closed) }()
	select {
	case <-closed:
		t.Error("closed with a read still running, which stores its answer later")
	case <-time.After(200 * time.Millisecond):
	}
	close(release)
	<-closed
}

func TestAMicroVMsModelsAreReadOnlyWhenAsked(t *testing.T) {
	caps := modelsFillCaps()
	caps.ACP = true
	f := modelsAPIFixture(t, caps)
	if err := f.st.CreateEnrolCode(f.uid, "host-code", time.Now().Add(time.Minute).UnixMilli(), 8); err != nil {
		t.Fatal(err)
	}
	_, host, _, _, err := f.st.EnrolWithCode("host-code", "host", "test", "", "")
	if err != nil {
		t.Fatal(err)
	}
	f.agent = f.connectMachine(t, vmOf(t, f.st, f.uid, host), caps)
	f.answering(answerNamed)
	f.reconnect(t)
	time.Sleep(100 * time.Millisecond)
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Fatal("a VM that connected was asked for", sent)
	}
	if _, _, err := f.srv.s.crewOptionsOn(f.uid, f.agent); err != nil {
		t.Fatal(err)
	}
	f.waitForModels(t, store.MachineModelsListed, "claude", "opencode")
}
