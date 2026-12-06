package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/notify"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func TestMachineMaintenanceAndLegacyImports(t *testing.T) {
	srv, st := newAccountsSrvStore(t, "")
	owner := &http.Client{Jar: mustJar(t)}
	if code, body := doClient(t, owner, srv, "POST", "/api/v2/auth/setup", `{"name":"Owner","email":"owner@example.test","password":"password-for-fixture"}`); code != 200 {
		t.Fatalf("setup %d %s", code, body)
	}
	for _, host := range []string{"hostname", "PROD"} {
		code, body := doClient(t, owner, srv, "POST", "/api/import", `{"machine":{"host":"`+host+`"},"prune":true,"items":[{"name":"alpha","source":"o/r","host":"`+host+`","agent":"agents"}],"environments":[{"host":"`+host+`","agent":"agents","skills":["alpha"]}]}`)
		if code != 200 {
			t.Fatalf("import %d %s", code, body)
		}
	}
	if code, body := doClient(t, owner, srv, "POST", "/api/v2/machines/merge", `{"from":"hostname","to":"PROD"}`); code != 200 {
		t.Fatalf("merge %d %s", code, body)
	}
	// Old binaries still send their original hostname; pruning and IDs must use the preferred name.
	if code, body := doClient(t, owner, srv, "POST", "/api/import", `{"machine":{"host":"hostname"},"prune":true,"items":[],"environments":[{"host":"hostname","agent":"agents","skills":[]}]}`); code != 200 {
		t.Fatalf("rescan %d %s", code, body)
	}
	user, _, _ := st.OwnerUser()
	envs, _ := st.SyncEnvironmentsFor(user.ID)
	for _, env := range envs {
		if env.Host != "PROD" || env.SkillCount != 0 {
			t.Fatalf("old hostname recreated or failed prune: %+v", env)
		}
	}
	if code, _ := doClient(t, owner, srv, "POST", "/api/v2/machines/merge", `{"from":"","to":"PROD"}`); code != 400 {
		t.Fatalf("invalid name: %d", code)
	}
	code, body := doClient(t, owner, srv, "POST", "/api/v2/admin/invites", `{"email":"viewer@example.test","role":"viewer"}`)
	var invite struct{ Token string }
	if code != 200 || json.Unmarshal([]byte(body), &invite) != nil {
		t.Fatal(body)
	}
	viewer := &http.Client{Jar: mustJar(t)}
	if code, _ := doClient(t, viewer, srv, "POST", "/api/v2/auth/join", `{"token":"`+invite.Token+`","name":"Viewer","password":"password-for-fixture"}`); code != 200 {
		t.Fatalf("join %d", code)
	}
	for _, method := range []string{"POST", "DELETE"} {
		path, body := "/api/v2/machines/merge", `{"from":"hostname","to":"PROD"}`
		if method == "DELETE" {
			path = "/api/v2/machines?host=PROD"
			body = ""
		}
		if code, _ := doClient(t, viewer, srv, method, path, body); code != 403 {
			t.Fatalf("viewer %s %d", method, code)
		}
		if code, _ := do(t, srv, method, path, body); code != 401 {
			t.Fatalf("anonymous %s %d", method, code)
		}
	}
	if code, _ := doClient(t, owner, srv, "DELETE", "/api/v2/machines?host=hostname", ""); code != 200 {
		t.Fatalf("forget %d", code)
	}
	envs, _ = st.SyncEnvironmentsFor(user.ID)
	if len(envs) != 0 {
		t.Fatal("machine reports remain")
	}
}

func TestRemovingAMachineClosesItsLiveConnection(t *testing.T) {
	srv, st, agent, _, _ := privateFixture(t, AuthAccounts, "")
	uid, _ := st.DefaultOwner()
	cookie := terminalLogin(t, st, uid)
	record, _ := st.BeginRemoteConnectionFor(uid, agent.ID, terminalbroker.ID(), worktreeCaps("claude"))
	p, err := srv.s.terminals.Connect(uid, agent.ID, record.Generation, true, func(context.Context, terminalproto.Message) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("DELETE", "/api/v2/machines?host="+agent.Host, nil)
	r.Header.Set("Origin", "https://reet.example")
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, r)
	select {
	case <-p.Done():
	default:
		t.Errorf("%d: the removed machine's control connection is still open", w.Code)
	}
}

func TestRemovingAMachineEndsItsLiveSessionsFirst(t *testing.T) {
	srv, st, agent, _, _ := privateFixture(t, AuthAccounts, "")
	uid, _ := st.DefaultOwner()
	cookie := terminalLogin(t, st, uid)
	srv.s.publicURL = "https://reet.example"
	record, _ := st.BeginRemoteConnectionFor(uid, agent.ID, terminalbroker.ID(), worktreeCaps("claude"))
	var ended []string
	var p *terminalbroker.Peer
	p, _ = srv.s.terminals.Connect(uid, agent.ID, record.Generation, true, func(_ context.Context, m terminalproto.Message) error {
		if _, ok := m.Body.(terminalproto.End); ok { // the machine hears the end and answers it
			ended = append(ended, m.SessionID)
			go p.Receive(terminalproto.Message{Version: terminalproto.Version, Generation: m.Generation, RequestID: m.RequestID, SessionID: m.SessionID, Body: &terminalproto.SessionChanged{State: terminalproto.Ended}})
		}
		return nil
	})
	session, _, _ := st.ReserveTerminalCreateFor(uid, agent.ID, terminalbroker.ID(), record.Generation, terminalproto.Create{Title: "Live", Cols: 80, Rows: 24})
	r := httptest.NewRequest("DELETE", "/api/v2/machines?host="+agent.Host, nil)
	r.Header.Set("Origin", "https://reet.example")
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, r)
	if agents, _ := st.SyncAgentsFor(uid); w.Code != 200 || len(agents) != 0 || len(ended) != 1 || ended[0] != session.ID {
		t.Fatalf("%d, enrolments left %d, ended %v", w.Code, len(agents), ended)
	}
}

// A machine that is switched off cannot answer; removing it must not wait for it.
func TestRemovingAnOfflineMachineStillRemovesIt(t *testing.T) {
	srv, st, agent, _, _ := privateFixture(t, AuthAccounts, "")
	uid, _ := st.DefaultOwner()
	cookie := terminalLogin(t, st, uid)
	srv.s.publicURL = "https://reet.example"
	record, _ := st.BeginRemoteConnectionFor(uid, agent.ID, terminalbroker.ID(), worktreeCaps("claude"))
	if _, _, err := st.ReserveTerminalCreateFor(uid, agent.ID, terminalbroker.ID(), record.Generation, terminalproto.Create{Title: "Live", Cols: 80, Rows: 24}); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	r := httptest.NewRequest("DELETE", "/api/v2/machines?host="+agent.Host, nil)
	r.Header.Set("Origin", "https://reet.example")
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, r)
	agents, _ := st.SyncAgentsFor(uid)
	if w.Code != 200 || len(agents) != 0 || time.Since(start) >= 2*time.Second {
		t.Fatalf("%d, enrolments left %d, took %v", w.Code, len(agents), time.Since(start))
	}
}

// A removed machine is never reported offline, whether it dropped before the
// removal or because of it.
func TestARemovedMachineIsNotReportedOffline(t *testing.T) {
	srv, st, agent, _, _ := privateFixture(t, AuthAccounts, "")
	uid, _ := st.DefaultOwner()
	cookie := terminalLogin(t, st, uid)
	srv.s.notify = &notify.Service{Store: st}
	caps, err := st.BeginRemoteConnectionFor(uid, agent.ID, terminalbroker.ID(), terminalproto.Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "test", TerminalEnabled: true, TerminalControl: true, HealthEnabled: true, Readiness: terminalproto.Ready})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := srv.s.healthHub.Connect(uid, agent.ID, caps.Generation, caps.InstanceID, caps.Capabilities, func(context.Context, terminalproto.Message) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	at := time.Now()
	conn.Close()
	srv.s.machineDisconnected(uid, agent.ID, at)
	r := httptest.NewRequest("DELETE", "/api/v2/machines?host="+agent.Host, nil)
	r.Header.Set("Origin", "https://reet.example")
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	after := at.Add(time.Second)
	srv.s.machineDisconnected(uid, agent.ID, after)
	if srv.s.machineStillOffline(uid, agent.ID, at, at.Add(machineOfflineAfter)) || srv.s.machineStillOffline(uid, agent.ID, after, after.Add(machineOfflineAfter)) {
		t.Fatal("a removed machine was reported offline")
	}
}
