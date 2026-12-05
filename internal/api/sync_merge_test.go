package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// Merging two machines that each have an installed agent is a refusal the
// person can act on, not a server error.
func TestMergingTwoEnrolledMachinesAnswers409(t *testing.T) {
	srv, st := newAccountsSrvStore(t, "")
	owner := &http.Client{Jar: mustJar(t)}
	if code, body := doClient(t, owner, srv, "POST", "/api/v2/auth/setup", `{"name":"Owner","email":"owner@example.test","password":"password-for-fixture"}`); code != 200 {
		t.Fatalf("setup %d %s", code, body)
	}
	user, _, _ := st.OwnerUser()
	for _, host := range []string{"laptop", "desktop"} {
		if _, _, err := st.EnrollSyncAgent(user.ID, host, "test"); err != nil {
			t.Fatal(err)
		}
	}
	code, body := doClient(t, owner, srv, "POST", "/api/v2/machines/merge", `{"from":"laptop","to":"desktop"}`)
	if code != http.StatusConflict || !strings.Contains(body, "revoke one enrollment before merging two installed agents") {
		t.Fatalf("merge of two enrolments: %d %s", code, body)
	}
	// Coded, so an MCP caller reads the sentence, and still with the error text the web and the scanner read.
	var out struct{ Error, Code, Message string }
	if json.Unmarshal([]byte(body), &out) != nil || out.Code != "merge_two_agents" || out.Message != out.Error || out.Error == "" {
		t.Fatalf("merge of two enrolments carries no code: %s", body)
	}
}

// A reconcile through an alias that belongs to another enrolled machine is
// refused with the reason, and the machine's own reconcile and rename still work.
func TestReconcileThroughAnAliasOfAnEnrolledMachineAnswers409(t *testing.T) {
	srv, st := newAccountsSrvStore(t, "")
	owner := &http.Client{Jar: mustJar(t)}
	if code, body := doClient(t, owner, srv, "POST", "/api/v2/auth/setup", `{"name":"Owner","email":"owner@example.test","password":"password-for-fixture"}`); code != 200 {
		t.Fatalf("setup %d %s", code, body)
	}
	user, _, _ := st.OwnerUser()
	if _, _, err := st.EnrollSyncAgent(user.ID, "A", "test"); err != nil {
		t.Fatal(err)
	}
	for i, step := range []struct {
		body string
		code int
	}{
		{`{"from":"ubuntu","to":"A"}`, 200},
		{`{"from":"ubuntu","to":"B"}`, http.StatusConflict},
		{`{"from":"ubuntu","to":"A"}`, 200},
	} {
		code, body := doClient(t, owner, srv, "POST", "/api/v2/machines/merge", step.body)
		if code != step.code || (code == http.StatusConflict && !strings.Contains(body, "nothing was renamed")) {
			t.Fatalf("merge %d %s: %d %s", i, step.body, code, body)
		}
	}
}
