package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/meta"
	"github.com/eyupio/reet.sh/internal/sealed"
	"github.com/eyupio/reet.sh/internal/store/storetest"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func TestGafferTerminalPermissionRouteIsRevisionedAndFailsClosed(t *testing.T) {
	t.Parallel()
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
	uid, err := st.DefaultOwner()
	if err != nil {
		t.Fatal(err)
	}
	agent, _, err := st.EnrollSyncAgent(uid, "terminal-machine", "test")
	if err != nil {
		t.Fatal(err)
	}
	caps, err := st.BeginRemoteConnectionFor(uid, agent.ID, strings.Repeat("1", 32), terminalproto.Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "test", TerminalEnabled: true, TerminalControl: true, Readiness: terminalproto.Ready})
	if err != nil {
		t.Fatal(err)
	}
	raw, _, err := st.ReserveTerminalCreateFor(uid, agent.ID, strings.Repeat("2", 32), caps.Generation, terminalproto.Create{Title: "Raw", Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	structured, _, err := st.ReserveTerminalCreateFor(uid, agent.ID, strings.Repeat("3", 32), caps.Generation, terminalproto.Create{Title: "Chat", Tool: "opencode", Structured: true, Cols: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/v2/gaffer/terminal/sessions/" + raw.ID + "/permission"
	code, body := gafferClient(t, owner, srv, "GET", path, "")
	if code != 200 {
		t.Fatalf("get %d %s", code, body)
	}
	var perm gaffer.TerminalPermission
	if err = json.Unmarshal([]byte(body), &perm); err != nil {
		t.Fatal(err)
	}
	if perm.Mode != gaffer.TerminalRead || perm.Revision != 0 || perm.SessionID != raw.ID {
		t.Fatalf("default: %+v", perm)
	}
	code, body = gafferClient(t, owner, srv, "PUT", path, `{"mode":"propose","revision":0}`)
	if code != 200 {
		t.Fatalf("put %d %s", code, body)
	}
	if err = json.Unmarshal([]byte(body), &perm); err != nil || perm.Mode != gaffer.TerminalPropose || perm.Revision != 1 || perm.UpdatedAt == 0 {
		t.Fatalf("propose: %+v %v", perm, err)
	}
	code, body = gafferClient(t, owner, srv, "PUT", path, `{"mode":"update","revision":0}`)
	if code != 409 || !strings.Contains(body, `"code":"permission_changed"`) {
		t.Fatalf("stale put %d %s", code, body)
	}
	if code, _ = gafferClient(t, owner, srv, "PUT", path, `{"mode":"loud","revision":1}`); code != 400 {
		t.Fatalf("bad mode %d", code)
	}
	if code, _ = gafferClient(t, owner, srv, "GET", "/api/v2/gaffer/terminal/sessions/not-an-id/permission", ""); code != 400 {
		t.Fatalf("bad id %d", code)
	}
	if code, _ = gafferClient(t, owner, srv, "GET", "/api/v2/gaffer/terminal/sessions/"+structured.ID+"/permission", ""); code != 404 {
		t.Fatalf("structured %d", code)
	}
	if code, _ = gafferClient(t, &http.Client{Jar: mustJar(t)}, srv, "GET", path, ""); code != 401 {
		t.Fatalf("signed-out %d", code)
	}
}
