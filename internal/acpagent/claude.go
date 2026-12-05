//go:build linux || darwin

package acpagent

import "github.com/eyupio/reet.sh/internal/terminalproto"

// ClaudeCandidate is the measured launch profile for the Claude Code ACP
// adapter (SC2 probe, 31 October 2026). It is deliberately NOT in the agents
// registry: Claude stays disabled until the remaining gates in the probe report
// are closed and the descriptor/launch gates admit the tool.
//
// The command is the adapter, not the Claude CLI: the CLI does not take ACP
// arguments. The adapter pulls in its own native binary.
var ClaudeCandidate = Spec{
	Key:          "claude",
	Command:      "claude-agent-acp",
	DisplayName:  "Claude Code",
	ExpectedName: "@agentclientprotocol/claude-agent-acp",
	MinVersion:   "0.99.1",
	// "default" is the adapter's Manual mode, which asks before changes. A
	// session that starts in any other mode (acceptEdits, plan, auto) is refused
	// rather than switched, so a profile can never weaken the approval contract.
	RequireMode: "default",
	// Measured from claude-agent-acp 0.99.1 (2 November 2026). These are
	// descriptive only; no effort or model-config control is offered yet. The
	// effort values are the ones that adapter reported for its default model,
	// and can differ for another model.
	Options: []terminalproto.ACPAgentOption{
		{ID: "effort", Category: terminalproto.AgentOptionThoughtLevel, Values: []string{"default", "low", "medium", "high", "xhigh", "max"}},
		{ID: "fast", Category: terminalproto.AgentOptionModelConfig, Values: []string{"on", "off"}},
		{ID: "ultracode", Category: terminalproto.AgentOptionModelConfig, Values: []string{"on", "off"}},
	},
	// Only the variables the probe and the adapter source show it reads.
	// Credentials are forwarded, along with the two Claude Code variables an
	// organisation-scoped API key and the interactive client need: the custom
	// headers carry the anthropic-workspace-id header such a key requires, and
	// the entrypoint sets the client classification. Provider redirects
	// (ANTHROPIC_BASE_URL, ANTHROPIC_AUTH_TOKEN, CLAUDE_CODE_USE_BEDROCK,
	// CLAUDE_CODE_USE_VERTEX, CLAUDE_CONFIG_DIR, ANTHROPIC_MODEL) are still never
	// inherited, so an ambient variable cannot send credentials to another host
	// or change the configuration directory.
	EnvAllowlist: []string{
		"ANTHROPIC_API_KEY", "CLAUDE_CODE_OAUTH_TOKEN",
		"ANTHROPIC_CUSTOM_HEADERS", "CLAUDE_CODE_ENTRYPOINT",
	},
	SessionMeta: ClaudeSessionMeta,
	ConfigEnv:   claudeConfigEnv,
	// A chosen model is applied by switching to it and reading the switch back.
	// The adapter resets a model it does not know to "default" and says so in the
	// reply, so the read-back catches that instead of trusting the request.
	ConfirmModelBySwitch: true,
	// session/load reopens a stored conversation and an unstored one is refused
	// with the adapter's "Resource not found" error (measured in the probe).
	Reattach: true,
}

// claudeConfigEnv is the reet-owned part of the adapter environment. Each
// variable was removed and restored in the probe without changing a turn, so
// these only turn background behaviour off.
func claudeConfigEnv(LaunchEnv) map[string]string {
	return map[string]string{
		"DISABLE_AUTOUPDATER":                      "1",
		"DISABLE_TELEMETRY":                        "1",
		"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1",
		"CLAUDE_CODE_ENABLE_PROMPT_SUGGESTION":     "false",
	}
}
