package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestTheFactoryFiguresOfAPeriodAreReadByTheirOwner(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	now, day := time.Now().UnixMilli(), 24*time.Hour.Milliseconds()
	url := func(from, to int64) string { return fmt.Sprintf("/api/v2/usage/factory?from=%d&to=%d", from, to) }
	week := url(now-day, now+day)
	// Nothing finished is an empty list, never null.
	if code, _, body := f.do(t, f.cookie, "GET", week, nil); code != 200 || !strings.Contains(body, `"deliveries":[]`) || !strings.Contains(body, `"stopped":0`) {
		t.Fatalf("%d %s", code, body)
	}
	f.srv.s.event(f.uid, "gaffer", "gaffer-pipeline-done", "", map[string]any{"outcome": "x", "pipeline": "a", "title": "Import retry"})
	f.srv.s.event(f.uid, "gaffer", "gaffer-pipeline-stopped", "", map[string]any{"outcome": "x", "pipeline": "b"})
	code, out, body := f.do(t, f.cookie, "GET", week, nil)
	if code != 200 || len(out["deliveries"].([]any)) != 1 || out["stopped"] != float64(1) || out["since"] == float64(0) {
		t.Fatalf("%d %s", code, body)
	}
	row := out["deliveries"].([]any)[0].(map[string]any)
	if _, timed := row["tookMs"]; timed || row["title"] != "Import retry" || row["kept"] != false || row["finishedAt"] == nil || row["usage"] == nil {
		t.Fatalf("%s", body)
	}
	for _, bad := range []string{"/api/v2/usage/factory", url(now, now), url(now-93*day, now)} {
		if code, _, _ := f.do(t, f.cookie, "GET", bad, nil); code != http.StatusBadRequest {
			t.Errorf("%s: %d", bad, code)
		}
	}
	if code, _, _ := f.do(t, "", "GET", week, nil); code != http.StatusUnauthorized {
		t.Errorf("anonymous: %d", code)
	}
	if code, _, _ := f.doSite(t, f.cookie, week, "cross-site"); code != http.StatusForbidden {
		t.Errorf("cross-site: %d", code)
	}
	for role, want := range map[string]int{"viewer": http.StatusForbidden, "admin": 200} {
		u, err := f.st.CreateUser("factory-"+role+"@example.test", role, role, "hash")
		if err != nil {
			t.Fatal(err)
		}
		if code, _, body := f.do(t, terminalLogin(t, f.st, u.ID), "GET", week, nil); code != want || strings.Contains(body, "Import retry") {
			t.Errorf("%s: %d %s", role, code, body)
		}
	}
	off := false
	f.srv.s.terminalOverride.Store(&off)
	if code, _, _ := f.do(t, f.cookie, "GET", week, nil); code != 200 {
		t.Errorf("with remote terminals off: %d", code)
	}
}
