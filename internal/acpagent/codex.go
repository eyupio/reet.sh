//go:build linux || darwin

package acpagent

import (
	"encoding/json"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// CodexCandidate is the launch profile for the Codex ACP adapter (SC2 probes and
// the 1 November 2026 gate re-run, then read again for the 2.x line). Whether an
// account is offered its chat is the controller's per-account setting, never an
// environment variable.
//
// What was measured and what was only read. The mode ids were measured signed
// out on 1.13.1 and 2.6.0 (probe report, "Codex parity probes", 9 November):
// 2.6.0 reports read-only, workspace-write, agent and agent-full-access, and each
// reads back when set. What each mode asks for was measured on 1.13.1 only (probe
// report, "Codex gates, re-run", 1 November: read-only asks only to leave the
// sandbox, agent raises nothing). The 2.x meanings below were only read, from the
// source of codex-acp 2.13.0 (dist/index.js, class AgentMode). The 9 November
// lifecycle probes did run turns on 2.6.0 against a loopback stand-in (a stored
// conversation after one turn, an image turn that ended end_turn, a chosen model
// and effort reaching the provider, a follow-up prompt on a loaded session), but
// no turn with tool calls, an approval, usage or a steer, and no signed-in or
// real-model turn, on any 2.x adapter; 2.13.0 itself has not been run at all. In 2.x:
//   - "read-only" is a real read-only sandbox, and the person is asked before an
//     edit or any use of the network. In 1.x the same id was an ask-for-approval
//     mode inside a workspace-write sandbox, which is 2.x's "workspace-write".
//   - "workspace-write" edits files in the workspace without asking, and asks
//     before writing outside it or reaching the network.
//   - "agent" ("Auto review"; "Approve for me" in 1.x) is the adapter's own start
//     mode: an automatic reviewer decides, and the person is asked only for what
//     it judged unsafe.
//   - "agent-full-access" never asks and is never offered.
//
// reet starts every chat in "read-only", the mode that asks the most, and refuses
// the chat if the adapter does not confirm it. Moving a live chat to
// "workspace-write" or "agent" is a later, explicit step in the browser, never
// the default.
//
// MinVersion 2.6.0 is the first 2.x release probed here. By source it answers a
// steer that finds no running turn as "promptRequired" and reports a prompt's
// usage for the whole prompt, where 1.13.1 started a turn and counted only the last
// model request. The package brings its own Codex CLI; reet sets no CODEX_PATH.
//
// The adapter uses the person's existing Codex folder, never an ACP authenticate
// call. The signed-in runtime check remains a release gate.
var CodexCandidate = Spec{
	Key:          "codex",
	Command:      "codex-acp",
	DisplayName:  "Codex",
	ExpectedName: "@agentclientprotocol/codex-acp",
	MinVersion:   "2.6.0",
	UpdateHint:   "The Gaffer chat runs through the codex-acp adapter, and the version above is the adapter's, not the Codex CLI's. Update it on that machine with: npm install --global @agentclientprotocol/codex-acp@2.13.0",
	LoginHomeEnv: "CODEX_HOME",
	LoginHomeDir: ".codex",
	// codex refuses to start when CODEX_HOME names a folder that does not exist,
	// which is what a person who has never used Codex has (probe report, "Codex
	// parity probes").
	LoginFolderMustExist: true,
	RequireMode:          "read-only",
	StartMode:            "read-only",
	// A person may move a chat between the modes that ask them and the one where
	// an automatic reviewer decides. The first is the start mode, and the
	// controller opens a chat in the first mode a descriptor lists. Never
	// "agent-full-access".
	ChoosableModes: []string{"read-only", "workspace-write", "agent"},
	// Measured from codex-acp 1.13.1 (2 November 2026); reasoning_effort was
	// measured on 2.6.0 too (9 November), and the same ids are read in the 2.13.0
	// source (fast-mode's category there is "speed"; this row only describes it
	// and nothing offers it). These are what the descriptor reports
	// as the chat's controls. The effort values depend on the model (probe
	// report, "Codex parity probes"); the adapters measured on 9 November carry
	// no effort in a model id.
	Options: []terminalproto.ACPAgentOption{
		{ID: "collaboration_mode", Category: terminalproto.AgentOptionCollaborationMode, Values: []string{"default", "plan"}},
		{ID: "reasoning_effort", Category: terminalproto.AgentOptionThoughtLevel, Values: []string{"low", "medium", "high", "xhigh", "max", "ultra"}},
		{ID: "fast-mode", Category: terminalproto.AgentOptionModelConfig, Values: []string{"off", "on"}},
	},
	// session/cancel ends a turn in about a second but leaves a running command
	// alive (probe report, "Codex gates, re-run"). Stop therefore ends the chat
	// when a command is running, so nothing keeps running behind a stopped chat.
	EndChatOnStopWhileToolRuns: true,
	// A chosen model is applied by switching to it and reading the switch back
	// (measured: every listed model reads back). The effort list follows the
	// model, so a model is always applied before an effort.
	ConfirmModelBySwitch: true,
	// session/load reopens a stored conversation. One the adapter never stored
	// was refused by 1.13.1 and by 2.6.0 with a -32603 whose details name the
	// thread (measured, signed out), and the connector maps it to the missing
	// stored conversation. The 2.13.0 source also has -32002 "Session not found:
	// <id>", for other session calls and not shown for a v1 session/load, so that
	// is mapped too; 2.13.0 itself has not been run.
	Reattach: true,
}

// handleAuthStatus forwards only the adapter's bounded public label. The
// account/email and gateway detail are deliberately never decoded or retained.
// A notice uses the existing bounded chat ring and works with older peers.
func (s *Session) handleAuthStatus(raw json.RawMessage) {
	if s.opts.Agent.Key != CodexCandidate.Key {
		return
	}
	var params struct {
		AuthStatus struct {
			Kind  string `json:"kind"`
			Label string `json:"label"`
		} `json:"authStatus"`
	}
	if json.Unmarshal(raw, &params) != nil {
		return
	}
	status := params.AuthStatus
	switch status.Kind {
	case "none", "account", "api_key", "gateway", "external":
	default:
		return
	}
	label := strings.TrimSpace(status.Label)
	valid := label != "" && len(label) <= 256 && utf8.ValidString(label) &&
		!strings.Contains(label, "@") && !strings.ContainsFunc(status.Label, unicode.IsControl)
	if !valid {
		return
	}
	s.emit(Event{Kind: "notice", Text: "Codex sign-in: " + label})
}
