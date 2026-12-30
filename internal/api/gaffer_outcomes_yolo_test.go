package api

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// The outcomes say whether Settings allows YOLO, so the pages that read them offer what can work. One that cannot be read
// is left out, which is not off, and the outcomes are still listed.
func TestOutcomesSayWhetherSettingsAllowsYolo(t *testing.T) {
	t.Parallel()
	st, srv, owner, _, _ := pathwayStart(t)
	said := func() any {
		t.Helper()
		code, body := gafferClient(t, owner, srv, "GET", "/api/v2/gaffer/outcomes", "")
		var out map[string]any
		if err := json.Unmarshal([]byte(body), &out); code != 200 || err != nil || out["outcomes"] == nil {
			t.Fatalf("list: %d %s %v", code, body, err)
		}
		return out["yoloAllowed"]
	}
	for value, want := range map[string]bool{"1": true, "0": false} {
		if err := st.SetSetting(yoloSettingKey, value); err != nil {
			t.Fatal(err)
		}
		if got := said(); got != want {
			t.Fatalf("%q reads as %v", value, got)
		}
	}
	db, err := sql.Open("sqlite", "file:"+filepath.Join(st.Dir(), "reet.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err = db.Exec(`BEGIN IMMEDIATE; ALTER TABLE settings RENAME TO settings_away;
		CREATE VIEW settings AS SELECT key, CASE key WHEN 'terminal_allow_yolo' THEN NULL ELSE value END AS value FROM settings_away; COMMIT`); err != nil {
		t.Fatal(err)
	}
	if got := said(); got != nil {
		t.Fatalf("unread reads as %v", got)
	}
	// YOLO is not refused as if an owner had it off, either: trying again can help.
	id := strings.Repeat("a", 32)
	for path, body := range map[string]string{
		"/yolo":                     `{"revision":1,"on":true,"confirmed":true}`,
		"/approval":                 `{"revision":1,"approve":true}`,
		"/sessions/a/stages/0/mode": `{"revision":1,"mode":"yolo","confirmed":true}`,
	} {
		code, answer := gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/outcomes/"+id+path, body)
		if code != 409 || !strings.Contains(answer, `"project_no_yolo_unread"`) || !strings.Contains(answer, "reet could not read whether Settings allows YOLO, so nothing was changed. Try again.") {
			t.Errorf("%s: %d %s", path, code, answer)
		}
	}
}
