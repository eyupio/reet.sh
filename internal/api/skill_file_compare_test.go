package api

import (
	"strings"
	"testing"
)

func TestSharedSkillCompareIsScopedToTheAccount(t *testing.T) {
	e := newReconcileEnv(t)
	path := "/api/v2/sync/skills/compare?agentId="
	code, raw := e.owner(t, "GET", path+e.agent.ID, "")
	if code != 200 || !strings.Contains(raw, `"state":"not_reported"`) {
		t.Fatalf("owner: %d %s", code, raw)
	}
	if code, _ := e.owner(t, "GET", path+strings.Repeat("a", 48), ""); code != 404 {
		t.Fatalf("unknown enrolment: %d", code)
	}
	if code, _ := e.owner(t, "GET", path+"laptop", ""); code != 400 {
		t.Fatalf("hostname instead of enrolment: %d", code)
	}
}
