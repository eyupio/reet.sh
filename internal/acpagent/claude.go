//go:build linux || darwin

package acpagent

import "github.com/eyupio/reet.sh/internal/terminalproto"

// ClaudeCandidate is the measured launch profile for the Claude Code ACP
// adapter (SC2 probe, 31 October 2026). Lookup returns it beside the agents
// registry, and the descriptor and launch gates admit the tool.
//
// The command is the adapter, not the Claude CLI: the CLI does not take ACP
// arguments. The adapter pulls in its own native binary.
var ClaudeCandidate = Spec{
	Key:          "claude",
	Command:      "claude-agent-acp",
	DisplayName:  "Claude Code",
	ExpectedName: "@agentclientprotocol/claude-agent-acp",
	MinVersion:   "0.99.1",
	UpdateHint:   "The Gaffer chat runs through the claude-agent-acp adapter, and the version above is the adapter's, not the Claude CLI's. Update it on that machine with: npm install --global @agentclientprotocol/claude-agent-acp@0.99.1",
	// default is the adapter's Manual mode, which asks before changes. From 0.101.0
	// the adapter can start in auto; reet switches to default and refuses the chat
	// unless the adapter confirms it.
	StartMode:   "default",
	RequireMode: "default",
	// Measured from claude-agent-acp 0.99.1 (2 November 2026). These are
	// what the descriptor reports as the chat's controls. The effort values are
	// the ones that adapter reported for its default model, and can differ for
	// another model. The adapter's fast and ultracode options are not listed:
	// reet has no control for either.
	Options: []terminalproto.ACPAgentOption{
		{ID: "effort", Category: terminalproto.AgentOptionThoughtLevel, Values: []string{"default", "low", "medium", "high", "xhigh", "max"}},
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
