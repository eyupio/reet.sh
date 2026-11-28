package api

import (
	"net/http"
	"path/filepath"
	"testing"
)

func TestClineUsageReadsConfiguredHistory(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "clineusage", "testdata", "root"))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLINE_DATA_DIR", root)
	f := launchAPIFixture(t, chatCaps())
	code, out, body := f.do(t, f.cookie, "GET", "/usage/cline", nil)
	if code != http.StatusOK {
		t.Fatalf("cline usage %d %s", code, body)
	}
	totals, _ := out["totals"].(map[string]any)
	for key, want := range map[string]float64{"input": 100, "output": 10, "cacheWrite": 0, "cacheRead": 0, "total": 110} {
		if totals[key] != want {
			t.Fatalf("total %s = %v, want %v (%s)", key, totals[key], want, body)
		}
	}
	if out["tasks"] != float64(2) || out["skipped"] != float64(0) {
		t.Fatalf("tasks/skipped: %s", body)
	}
	if out["from"] != "2026-11-06" || out["to"] != "2026-11-06" {
		t.Fatalf("range: %s", body)
	}
	dirs, _ := out["directories"].([]any)
	if len(dirs) != 1 || dirs[0] != root {
		t.Fatalf("directories: %s", body)
	}
	models, _ := out["models"].([]any)
	if len(models) != 2 || models[0].(map[string]any)["model"] != "root-model" || models[1].(map[string]any)["model"] != "root-ext" {
		t.Fatalf("models: %s", body)
	}
}

func TestClineUsageRefusesViewersAndNoAccount(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	if code, _, _ := f.do(t, "", "GET", "/usage/cline", nil); code != http.StatusForbidden {
		t.Fatalf("anonymous read: %d", code)
	}
	viewer, err := f.st.CreateUser("cline-usage-viewer@example.test", "Viewer", "viewer", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if code, _, _ := f.do(t, terminalLogin(t, f.st, viewer.ID), "GET", "/usage/cline", nil); code != http.StatusForbidden {
		t.Fatalf("viewer read: %d", code)
	}
	if code, _, _ := f.doSite(t, f.cookie, "/usage/cline", "cross-site"); code != http.StatusForbidden {
		t.Fatalf("cross-site read: %d", code)
	}
}
