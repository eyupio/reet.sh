package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// paneLogFixture starts a shell on a machine that does (or does not) offer
// pane logs, and returns the session's log path.
func paneLogFixture(t *testing.T, offer bool) (*launchAPI, string, string) {
	t.Helper()
	caps := launchCaps()
	caps.PaneLog = offer
	f := launchAPIFixture(t, caps)
	code, out, body := f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), nil))
	if code != 200 {
		t.Fatalf("create: %d %s", code, body)
	}
	id := out["id"].(string)
	return f, id, "/api/v2/terminal/sessions/" + id + "/log"
}

const paneLogTestPath = "/home/tester/.reet/desks/logs/session-20261129T100000Z.log"

// Turning a pane's log on or off reaches the machine, answers with what the
// machine said, and is recorded in Activity with the browser as its source; a
// status read is not recorded.
func TestTerminalPaneLogRoute(t *testing.T) {
	f, id, path := paneLogFixture(t, true)
	f.paneLog = func(action string) terminalproto.Body {
		return terminalproto.PaneLogState{On: action != terminalproto.PaneLogOff, Path: paneLogTestPath, Bytes: 12}
	}
	for _, action := range []string{"status", "on", "off"} {
		code, out, raw := f.do(t, f.cookie, "POST", path, map[string]any{"action": action})
		if code != 200 || out["on"] != (action != "off") || out["path"] != paneLogTestPath || out["bytes"] != float64(12) {
			t.Fatalf("%s: %d %s", action, code, raw)
		}
	}
	if strings.Join(f.paneLogs, ",") != "status,on,off" {
		t.Fatalf("the machine was asked %v", f.paneLogs)
	}
	if len(worktreeEvents(t, f.st, f.uid, "terminal-log-status")) != 0 {
		t.Fatal("a status read was recorded")
	}
	for _, action := range []string{"terminal-log-on", "terminal-log-off"} {
		events := worktreeEvents(t, f.st, f.uid, action)
		if len(events) != 1 || events[0].Source != "ui" || !strings.Contains(events[0].Detail, id) || !strings.Contains(events[0].Detail, paneLogTestPath) || !strings.Contains(events[0].Detail, f.agent.ID) {
			t.Fatalf("%s was recorded as %+v", action, events)
		}
	}
}

func TestTerminalPaneLogRefusals(t *testing.T) {
	f, _, path := paneLogFixture(t, true)
	on := map[string]any{"action": "on"}
	for name, body := range map[string]any{
		"no action":      map[string]any{},
		"another action": map[string]any{"action": "tail"},
		"a path":         map[string]any{"action": "on", "path": "/etc/passwd"},
	} {
		if code, _, raw := f.do(t, f.cookie, "POST", path, body); code != http.StatusBadRequest {
			t.Fatalf("%s: %d %s", name, code, raw)
		}
	}
	// A locked machine and one that could not do it say so.
	f.paneLog = func(string) terminalproto.Body { return terminalproto.Result{Code: terminalproto.Locked} }
	if code, out, raw := f.do(t, f.cookie, "POST", path, on); code != http.StatusConflict || out["code"] != "machine_locked" {
		t.Fatalf("locked: %d %s", code, raw)
	}
	f.paneLog = func(string) terminalproto.Body { return terminalproto.Result{Code: terminalproto.Unavailable} }
	if code, out, raw := f.do(t, f.cookie, "POST", path, on); code != http.StatusConflict || out["code"] != "pane_log_failed" {
		t.Fatalf("failed on the machine: %d %s", code, raw)
	}
	// Another account's session is not there; a viewer and a request without
	// a browser session may not touch a terminal.
	other, err := f.st.CreateUser("log-other@example.test", "Other", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if code, _, raw := f.do(t, terminalLogin(t, f.st, other.ID), "POST", path, on); code != http.StatusForbidden {
		t.Fatalf("other account: %d %s", code, raw)
	}
	viewer, err := f.st.CreateUser("log-viewer@example.test", "Viewer", "viewer", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if code, _, raw := f.do(t, terminalLogin(t, f.st, viewer.ID), "POST", path, on); code != http.StatusForbidden {
		t.Fatalf("viewer: %d %s", code, raw)
	}
	if code, _, raw := f.do(t, "", "POST", path, on); code != http.StatusUnauthorized {
		t.Fatalf("no browser session: %d %s", code, raw)
	}
	if len(worktreeEvents(t, f.st, f.uid, "terminal-log-on")) != 0 {
		t.Fatal("a refused request was recorded")
	}
}

// A machine whose reet is too old to log a pane is never asked.
func TestTerminalPaneLogNeedsAMachineThatOffersIt(t *testing.T) {
	f, _, path := paneLogFixture(t, false)
	code, out, raw := f.do(t, f.cookie, "POST", path, map[string]any{"action": "on"})
	if code != http.StatusConflict || out["code"] != "update_required" || out["error"] != "Update reet on that machine to log a pane's output." {
		t.Fatalf("an old machine: %d %s", code, raw)
	}
	if len(f.paneLogs) != 0 {
		t.Fatalf("an old machine was asked %v", f.paneLogs)
	}
}
