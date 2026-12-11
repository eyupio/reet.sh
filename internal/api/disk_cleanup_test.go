package api

import (
	"net/http"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func TestDiskCleanupAPIBindsApplyToReviewedToken(t *testing.T) {
	caps := launchCaps("opencode")
	caps.SoftwareApply, caps.DiskCleanup = true, true
	f := launchAPIFixture(t, caps)
	token := strings.Repeat("a", 80)
	path := "/api/v2/machines/" + f.agent.ID + "/disk-cleanup"
	var calls []string
	f.mu.Lock()
	f.diskCleanup = func(in terminalproto.DiskCleanup) terminalproto.DiskCleanupResult {
		calls = append(calls, in.Token)
		if in.Token == "" {
			return terminalproto.DiskCleanupResult{State: "preview", Token: token, Candidates: []terminalproto.CleanupCandidate{{Name: ".opencode-abcdef0123456789.part", Bytes: 512, ModifiedAt: 100}}}
		}
		if in.Token != token {
			return terminalproto.DiskCleanupResult{State: "changed"}
		}
		return terminalproto.DiskCleanupResult{State: "applied", Removed: 1, RemovedBytes: 512}
	}
	f.mu.Unlock()
	if code, _, _ := f.do(t, "", http.MethodGet, path, nil); code != 401 {
		t.Fatalf("unauthenticated read: %d", code)
	}
	if code, _, _ := f.do(t, f.cookie, http.MethodPost, path, map[string]any{"path": "/", "token": token}); code != 400 {
		t.Fatalf("free-form target: %d", code)
	}
	if code, _, _ := f.do(t, f.cookie, http.MethodPost, path, map[string]any{}); code != 400 {
		t.Fatalf("missing token: %d", code)
	}
	if len(calls) != 0 {
		t.Fatal("a rejected request reached the connector")
	}
	if code, body, raw := f.do(t, f.cookie, http.MethodGet, path, nil); code != 200 || body["token"] != token || body["state"] != "preview" {
		t.Fatalf("preview: %d %s", code, raw)
	}
	if code, body, raw := f.do(t, f.cookie, http.MethodPost, path, map[string]any{"token": token}); code != 200 || body["state"] != "applied" {
		t.Fatalf("apply: %d %s", code, raw)
	}
	if len(calls) != 2 || calls[0] != "" || calls[1] != token {
		t.Fatalf("requests: %+v", calls)
	}
}
