package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/store"
)

const policyPath = "/api/v2/sync/skills/policy"

func TestMachineSkillPolicyStopsCachedLegacyDesiredAndKeepsOtherEnrolments(t *testing.T) {
	e := newReconcileEnv(t)
	e.writtenSkill(t, "read-logs")
	original, _ := e.poll(t, "", true)
	if original.Desired == nil || original.Agent.SkillPolicy != store.SkillPolicyLegacy {
		t.Fatalf("existing policy changed: %+v", original)
	}
	newcomer, secret, err := e.st.EnrollSyncAgentVia(e.uid, "laptop", "test", "", store.EnrolledByToken)
	if err != nil || newcomer.SkillPolicy != store.SkillPolicyScan {
		t.Fatalf("new enrolment: %+v / %v", newcomer, err)
	}
	laptop := e
	laptop.agent, laptop.secret = newcomer, secret
	if reply, _ := laptop.poll(t, "", true); reply.Desired != nil || reply.Agent.Paused || reply.Agent.SkillsProtocol == store.CurrentSkillsProtocol {
		t.Fatalf("new enrolment received skill changes or stopped scanning: %+v", reply)
	}
	write := func(agent string, from, to store.SkillPolicy, token string, want int) string {
		t.Helper()
		body, _ := json.Marshal(map[string]any{"agentId": agent, "expected": from, "policy": to})
		code, raw := doClient(t, e.srv.Client(), e.srv, http.MethodPatch, policyPath, string(body), "X-Reet-Token", token)
		if code != want {
			t.Fatalf("set %s to %s: %d %s", agent, to, code, raw)
		}
		return strings.TrimSpace(raw)
	}
	for _, role := range []string{"viewer", "member"} {
		u, err := e.st.CreateUser(role+"@policy.invalid", role, role, "")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.st.CreateAPIToken(u.ID, role, auth.HashToken(role+"-policy")); err != nil {
			t.Fatal(err)
		}
	}
	write(e.agent.ID, store.SkillPolicyLegacy, store.SkillPolicyBackup, "viewer-policy", 403)
	write(e.agent.ID, store.SkillPolicyLegacy, store.SkillPolicyBackup, "member-policy", 404)
	write(newcomer.ID, store.SkillPolicyScan, store.SkillPolicyCore, "fixture-owner", 200)
	if reply, _ := e.poll(t, "", true); reply.Desired == nil {
		t.Fatal("changing laptop affected existing enrolment")
	}
	for _, policy := range []store.SkillPolicy{store.SkillPolicyBackup, store.SkillPolicyScan, store.SkillPolicyCore} {
		agents, err := e.st.SyncAgentsFor(e.uid)
		if err != nil || len(agents) != 2 || agents[0].ID != e.agent.ID {
			t.Fatalf("agents: %+v / %v", agents, err)
		}
		write(e.agent.ID, agents[0].SkillPolicy, policy, "fixture-owner", 200)
		reply, raw := e.poll(t, original.Desired.Version, true)
		if reply.Desired != nil || reply.Agent.SkillPolicy != policy || reply.Agent.Paused ||
			reply.Agent.SkillsProtocol == store.CurrentSkillsProtocol || strings.Contains(raw, `"retry"`) {
			t.Fatalf("cached desired can still be applied, scanning stops, or a retry leaked: %s", raw)
		}
	}
	write(e.agent.ID, store.SkillPolicyLegacy, store.SkillPolicyBackup, "fixture-owner", 409)
	write(e.agent.ID, store.SkillPolicyCore, "follow-library", "fixture-owner", 400)
	write(e.agent.ID, store.SkillPolicyCore, store.SkillPolicyLegacy, "member-policy", 404)
	if code, raw := doClient(t, e.srv.Client(), e.srv, http.MethodPatch, policyPath,
		`{"agentId":"`+e.agent.ID+`","expected":"follow-core","policy":"scan-only"}`,
		"X-Reet-Agent", e.agent.ID, "X-Reet-Agent-Key", e.secret); code == 200 {
		t.Fatalf("agent unexpectedly wrote a policy: %s", raw)
	}
	// Both are on Follow Core here: one enrolled following the library, one that never did.
	for _, m := range []reconcileEnv{e, laptop} {
		if body := write(m.agent.ID, store.SkillPolicyCore, store.SkillPolicyLegacy, "fixture-owner", 200); body != `{"policy":"legacy"}` {
			t.Fatalf("follow the library: %s", body)
		}
		if reply, raw := m.poll(t, "", true); reply.Desired == nil || reply.Desired.Version != original.Desired.Version || reply.Agent.SkillsProtocol != store.CurrentSkillsProtocol {
			t.Fatalf("a machine set to follow the library was not sent it: %s", raw)
		}
	}
}
