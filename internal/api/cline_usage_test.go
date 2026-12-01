package api

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestClineUsageReadsConfiguredHistory(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "clineusage", "testdata", "root"))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLINE_DATA_DIR", root)
	f := launchAPIFixture(t, chatCaps())
	code, out, body := f.do(t, f.cookie, "GET", "/api/v2/usage/cline", nil)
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
	end := time.Date(2026, 11, 6, 0, 0, 0, 0, time.UTC)
	path := fmt.Sprintf("/api/v2/usage/cline?from=%d&to=%d&tz=Europe%%2FLondon", end.Add(-24*time.Hour).UnixMilli(), end.UnixMilli())
	if status, bounded, raw := f.do(t, f.cookie, "GET", path, nil); status != http.StatusOK || bounded["tasks"] != float64(0) {
		t.Fatalf("range outside history: %d %s", status, raw)
	}
}

func TestClineUsageRefusesViewersAndNoAccount(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	if code, _, _ := f.do(t, "", "GET", "/api/v2/usage/cline", nil); code != http.StatusUnauthorized {
		t.Fatalf("anonymous read: %d", code)
	}
	viewer, err := f.st.CreateUser("cline-usage-viewer@example.test", "Viewer", "viewer", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if code, _, _ := f.do(t, terminalLogin(t, f.st, viewer.ID), "GET", "/api/v2/usage/cline", nil); code != http.StatusForbidden {
		t.Fatalf("viewer read: %d", code)
	}
	if code, _, _ := f.doSite(t, f.cookie, "/api/v2/usage/cline", "cross-site"); code != http.StatusForbidden {
		t.Fatalf("cross-site read: %d", code)
	}
}

// The data route must sit under /api/, which the server mounts to the API
// before WithHostedPages. A route on /usage/cline (an SPA page) is sent to the
// SPA, so the page would get HTML instead of JSON.
func TestClineUsageRouteIsNotShadowedByTheSPA(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "clineusage", "testdata", "root"))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("CLINE_DATA_DIR", root)
	f := launchAPIFixture(t, chatCaps())
	spa := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "<!doctype html>") })
	mux := http.NewServeMux()
	mux.Handle("/api/", f.srv)
	mux.Handle("/", WithHostedPages(f.srv, spa))
	r := httptest.NewRequest("GET", "/api/v2/usage/cline", nil)
	r.Header.Set("Origin", "https://reet.example")
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: f.cookie})
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusOK || !strings.HasPrefix(strings.TrimSpace(w.Body.String()), "{") {
		t.Fatalf("data route returned %d %q, want JSON 200", w.Code, w.Body.String())
	}
}
