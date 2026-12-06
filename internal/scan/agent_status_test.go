package scan

import (
	"strings"
	"testing"
)

func TestAgentStatusProblemsNameTheCause(t *testing.T) {
	if got := (AgentStatus{Connected: true}).Problems(); got != nil {
		t.Fatalf("a working agent reported problems: %v", got)
	}
	refused := strings.Join(AgentStatus{CycleError: "controller 403 Forbidden: machine enrollment is missing or revoked"}.Problems(), "\n")
	if !strings.Contains(refused, "Sync is failing: controller 403") || !strings.Contains(refused, "reet agent enroll") {
		t.Fatalf("refusal lacks its cause or next step:\n%s", refused)
	}
	readOnly := strings.Join(AgentStatus{CycleError: "controller 403 Forbidden: this account is read-only"}.Problems(), "\n")
	if !strings.Contains(readOnly, "The account that enrolled this machine is read-only on the controller now, so the machine can no longer follow its library. Ask an owner or admin to give that account a write role.") || strings.Contains(readOnly, "reet agent enroll") {
		t.Fatalf("read-only account not named:\n%s", readOnly)
	}
	network := strings.Join(AgentStatus{ConfigPath: "/x/agent.json", PrivateError: "dial tcp: lookup reet.example: no such host"}.Problems(), "\n")
	if !strings.Contains(network, "Private connection is failing") || !strings.Contains(network, "/x/agent.json") {
		t.Fatalf("network failure lacks its cause or next step:\n%s", network)
	}
	// A stale private error must not be shown once the connection is back.
	if got := (AgentStatus{Connected: true, PrivateError: "old"}).Problems(); got != nil {
		t.Fatalf("stale private error shown: %v", got)
	}
}
