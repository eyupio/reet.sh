package api

import (
	"context"
	"github.com/coder/websocket"
	"github.com/eyupio/reet.sh/internal/privateconn"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestCreateNewFieldsRefusedToOldPeer(t *testing.T) {
	for _, fields := range []map[string]any{{"effort": "high"}, {"base": "main", "worktree": "0123456789abcdef0123456789abcdef", "project": "reet"}} {
		f := launchAPIFixture(t, launchCaps("claude"))
		body := launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"tool": "claude", "dir": "/home/tester/reet"})
		for k, v := range fields {
			body[k] = v
		}
		status, out, _ := f.create(t, body)
		if status != 409 || out["code"] != "launch_option_unsupported" {
			t.Fatalf("fields %v: status=%d body=%v", fields, status, out)
		}
		if len(f.sent()) != 0 {
			t.Fatal("old peer received extended create")
		}
	}
}
func TestCreateBaseMissingSentence(t *testing.T) {
	caps := launchCaps("claude")
	caps.Worktree = true
	caps.AgentsV2 = true
	f := launchAPIFixture(t, caps)
	f.reply = func(terminalproto.Create) terminalproto.Body {
		return terminalproto.Result{Code: terminalproto.WorktreeRefused, Reason: terminalproto.WorktreeBaseMissing}
	}
	status, out, _ := f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"tool": "claude", "dir": "/home/tester/reet", "worktree": "0123456789abcdef0123456789abcdef", "project": "reet", "base": "main"}))
	if status != 422 || out["code"] != "base_missing" || !strings.Contains(out["error"].(string), "That branch isn't in the repository on ") {
		t.Fatalf("%d %v", status, out)
	}
	// A start from GitHub's latest is refused for want of GitHub's branch: the machine may have one of that name, which it is not started from unasked.
	// Asked again under the same request, it is told the same.
	again := launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"tool": "claude", "dir": "/home/tester/reet", "worktree": "1123456789abcdef0123456789abcdef", "project": "reet", "base": "origin/release/2.0"})
	for range 2 {
		status, out, _ = f.create(t, again)
		if says, _ := out["error"].(string); status != 422 || out["code"] != "base_missing" || out["field"] != "base" || !strings.HasPrefix(says, "“release/2.0” could not be read from GitHub on ") || !strings.HasSuffix(says, ", so nothing was started. Push that branch if GitHub does not have it yet, or start from this machine's copy.") {
			t.Fatalf("%d %v", status, out)
		}
	}
}
func TestLaunchAuditCarriesEffortBaseYolo(t *testing.T) {
	caps := launchCaps("cline")
	caps.AgentsV2 = true
	caps.Yolo = true
	f := launchAPIFixture(t, caps)
	if err := f.st.SetSetting(yoloSettingKey, "1"); err != nil {
		t.Fatal(err)
	}
	status, out, _ := f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"tool": "cline", "effort": "high", "yolo": true, "prompt": "private prompt text"}))
	if status != 200 {
		t.Fatalf("%d %v", status, out)
	}
	if out["effort"] != "high" || out["yolo"] != true {
		t.Fatalf("session launch metadata not retained: %v", out)
	}
	if _, exists := out["prompt"]; exists {
		t.Fatal("session response exposed the opening prompt")
	}
	events := launchEvents(t, f.st, f.uid)
	if len(events) != 1 {
		t.Fatalf("%v", events)
	}
	detail := events[0].Detail
	if !strings.Contains(detail, `"effort":"high"`) || !strings.Contains(detail, `"base":""`) || !strings.Contains(detail, `"yolo":"true"`) || strings.Contains(detail, "private prompt") {
		t.Fatalf("%s", detail)
	}
	all, _ := f.st.ListEventsFor(f.uid, 100, "")
	found := false
	for _, e := range all {
		if e.Action == "yolo-launch" {
			found = true
			if !strings.Contains(e.Detail, `"machine":"`+f.agent.ID+`"`) || !strings.Contains(e.Detail, `"tool":"cline"`) || !strings.Contains(e.Detail, `"session":"`) {
				t.Fatalf("%s", e.Detail)
			}
		}
	}
	if !found {
		t.Fatal("no yolo-launch audit row")
	}
}

// Claude Code's terminal launch takes a thinking level and, once the account and machine allow it, YOLO.
func TestCreateClaudeTakesEffortAndYolo(t *testing.T) {
	caps := launchCaps("claude")
	caps.AgentsV2, caps.Yolo = true, true
	f := launchAPIFixture(t, caps)
	status, out, _ := f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"tool": "claude", "effort": "high"}))
	if status != 200 {
		t.Fatalf("claude with an effort: %d %v", status, out)
	}
	status, out, _ = f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"tool": "claude", "yolo": true}))
	if status != 403 || out["code"] != "yolo_not_allowed" {
		t.Fatalf("claude yolo with the account setting off: %d %v", status, out)
	}
	if err := f.st.SetSetting(yoloSettingKey, "1"); err != nil {
		t.Fatal(err)
	}
	status, out, _ = f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"tool": "claude", "yolo": true}))
	if status != 200 {
		t.Fatalf("claude yolo with both gates open: %d %v", status, out)
	}
}

func TestCreateYoloGates(t *testing.T) {
	// The account setting is off by default: 403 before the machine is asked.
	caps := launchCaps("cline")
	caps.AgentsV2 = true
	f := launchAPIFixture(t, caps)
	status, out, _ := f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"tool": "cline", "yolo": true}))
	if status != 403 || out["code"] != "yolo_not_allowed" || len(f.sent()) != 0 {
		t.Fatalf("account gate: %d %v", status, out)
	}
	if err := f.st.SetSetting(yoloSettingKey, "1"); err != nil {
		t.Fatal(err)
	}
	// Every started agent now has a reviewed option, so Claude Code meets the machine's gate next, not an option refusal.
	// The "no reviewed option" refusal is unreachable through any enabled agent and is not covered here until one exists
	// (terminalproto.TestEveryStartedAgentTakesYolo says when that changes).
	status, out, _ = f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"tool": "claude", "yolo": true}))
	if status != 409 || out["code"] != "yolo_refused" || len(f.sent()) != 0 {
		t.Fatalf("claude on a machine that does not advertise yolo: %d %v", status, out)
	}
	// A machine that does not advertise yolo is refused before any reservation.
	status, out, _ = f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"tool": "cline", "yolo": true}))
	if status != 409 || out["code"] != "yolo_refused" || len(f.sent()) != 0 {
		t.Fatalf("machine gate: %d %v", status, out)
	}
}

func TestMachineYoloGate(t *testing.T) {
	caps := launchCaps("cline")
	caps.AgentsV2 = true
	f := launchAPIFixture(t, caps)
	status, out, _ := f.do(t, f.cookie, "GET", "/api/v2/machines/"+f.agent.ID+"/yolo", nil)
	if status != 200 || out["accepts"] != false {
		t.Fatalf("%d %v", status, out)
	}
}

// TestCreateUnsupportedAgentOptionsRefusedBeforeReserving checks every refusal
// leaves no session, no create operation and nothing sent to the machine.
func TestCreateUnsupportedAgentOptionsRefusedBeforeReserving(t *testing.T) {
	t.Parallel()
	const updateSentence = "Update reet on that machine to use that option."
	const optionSentence = "That agent doesn't take that option."
	const disabledSentence = "reet doesn't start this agent yet."
	for _, tc := range []struct {
		name         string
		v2           bool
		fields       map[string]any
		status       int
		code, errMsg string
	}{
		{"effort on opencode", true, map[string]any{"tool": "opencode", "effort": "high"}, 409, "launch_option_unsupported", optionSentence},
		{"effort on claude old peer", false, map[string]any{"tool": "claude", "effort": "low"}, 409, "launch_option_unsupported", updateSentence},
		{"tool pi", true, map[string]any{"tool": "pi"}, 422, "tool_unavailable", disabledSentence},
		{"tool cursor", true, map[string]any{"tool": "cursor"}, 422, "tool_unavailable", disabledSentence},
		{"tool pi old peer", false, map[string]any{"tool": "pi"}, 422, "tool_unavailable", disabledSentence},
		{"unknown tool", true, map[string]any{"tool": "nonesuch"}, 422, "tool_unavailable", disabledSentence},
		{"cline without agents-v2", false, map[string]any{"tool": "cline"}, 409, "launch_option_unsupported", updateSentence},
		{"antigravity without agents-v2", false, map[string]any{"tool": "antigravity"}, 409, "launch_option_unsupported", updateSentence},
		{"antigravity not advertised", true, map[string]any{"tool": "antigravity"}, 422, "tool_not_installed", "That agent isn't installed on that machine."},
		{"copilot without agents-v2", false, map[string]any{"tool": "copilot"}, 409, "launch_option_unsupported", updateSentence},
		// A connector whose catalogue predates GitHub Copilot never reports the id, so it is never sent one.
		{"copilot not advertised", true, map[string]any{"tool": "copilot"}, 422, "tool_not_installed", "That agent isn't installed on that machine."},
		{"copilot with options not advertised", true, map[string]any{"tool": "copilot", "effort": "high", "model": "m", "prompt": "update"}, 422, "tool_not_installed", "That agent isn't installed on that machine."},
		{"tool not advertised", true, map[string]any{"tool": "opencode"}, 422, "tool_not_installed", "That agent isn't installed on that machine."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			caps := launchCaps("claude", "codex")
			if tc.v2 {
				caps = launchCaps("claude", "cline", "codex")
				caps.AgentsV2 = true
			}
			f := launchAPIFixture(t, caps)
			request := terminalbroker.ID()
			status, out, _ := f.create(t, launchBody(f.agent.ID, request, tc.fields))
			if status != tc.status || out["code"] != tc.code || out["error"] != tc.errMsg {
				t.Fatalf("status=%d body=%v", status, out)
			}
			if len(f.sent()) != 0 {
				t.Fatalf("machine received %v", f.sent())
			}
			sessions, err := f.st.TerminalSessionsFor(f.uid)
			if err != nil || len(sessions) != 0 {
				t.Fatalf("session reserved: %v %v", sessions, err)
			}
			if op, err := f.st.TerminalOperationFor(f.uid, f.agent.ID, "create", request); err == nil {
				t.Fatalf("operation reserved: %+v", op)
			}
		})
	}
}

func TestCreateAntigravityAcceptedOnAgentsV2(t *testing.T) {
	caps := launchCaps("antigravity")
	caps.AgentsV2 = true
	f := launchAPIFixture(t, caps)
	status, out, _ := f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"tool": "antigravity", "effort": "high", "model": "custom-model", "prompt": "update"}))
	if status != 200 || out["tool"] != "antigravity" || out["effort"] != "high" {
		t.Fatalf("%d %v", status, out)
	}
	if sent := f.sent(); len(sent) != 1 || sent[0].Tool != "antigravity" || sent[0].Effort != "high" || sent[0].Model != "custom-model" || sent[0].Prompt != "update" || sent[0].Yolo {
		t.Fatalf("%v", sent)
	}
}

func TestCreateCopilotAcceptedOnAgentsV2(t *testing.T) {
	caps := launchCaps("copilot")
	caps.AgentsV2 = true
	f := launchAPIFixture(t, caps)
	status, out, _ := f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"tool": "copilot", "effort": "medium", "model": "custom-model", "prompt": "update"}))
	if status != 200 || out["tool"] != "copilot" || out["effort"] != "medium" {
		t.Fatalf("%d %v", status, out)
	}
	if sent := f.sent(); len(sent) != 1 || sent[0].Tool != "copilot" || sent[0].Effort != "medium" || sent[0].Model != "custom-model" || sent[0].Prompt != "update" || sent[0].Yolo || sent[0].Structured {
		t.Fatalf("%v", sent)
	}
	// GitHub Copilot starts in a terminal session only: a Gaffer chat for it is refused as having no chat, and
	// nothing is reserved or sent.
	request := terminalbroker.ID()
	status, out, _ = f.create(t, launchBody(f.agent.ID, request, map[string]any{"tool": "copilot", "structured": true}))
	if status != 422 || out["code"] != "no_chat_for_tool" || len(f.sent()) != 1 {
		t.Fatalf("copilot chat: %d %v sent=%v", status, out, f.sent())
	}
	if op, err := f.st.TerminalOperationFor(f.uid, f.agent.ID, "create", request); err == nil {
		t.Fatalf("a copilot chat reserved an operation: %+v", op)
	}
}

func TestCreateClineEffortAcceptedOnAgentsV2(t *testing.T) {
	caps := launchCaps("claude", "cline")
	caps.AgentsV2 = true
	f := launchAPIFixture(t, caps)
	status, out, _ := f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"tool": "cline", "effort": "medium", "model": "sonnet"}))
	if status != 200 || out["effort"] != "medium" {
		t.Fatalf("%d %v", status, out)
	}
	if sent := f.sent(); len(sent) != 1 || sent[0].Tool != "cline" || sent[0].Effort != "medium" {
		t.Fatalf("%v", sent)
	}
}

// A generic machine refusal marks the session lost but is not a worktree
// refusal, so it leaves refusal nil. It must not count as a started launch.
func TestCreateGenericMachineRefusalIsNotAudited(t *testing.T) {
	caps := launchCaps("cline")
	caps.AgentsV2 = true
	caps.Yolo = true
	f := launchAPIFixture(t, caps)
	if err := f.st.SetSetting(yoloSettingKey, "1"); err != nil {
		t.Fatal(err)
	}
	f.reply = func(terminalproto.Create) terminalproto.Body {
		return terminalproto.Result{Code: terminalproto.Denied}
	}
	status, out, raw := f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"tool": "cline", "yolo": true}))
	if status != 200 || out["state"] != "lost" {
		t.Fatalf("create: %d %s", status, raw)
	}
	if len(launchEvents(t, f.st, f.uid)) != 0 || len(worktreeEvents(t, f.st, f.uid, "yolo-launch")) != 0 {
		t.Fatal("a refused launch was audited")
	}
}

// A machine at its cap of live sessions answers a create with the session
// limit, not with a session that reads as a start the machine refused.
func TestCreateOnAFullMachineSaysTheSessionLimit(t *testing.T) {
	f := launchAPIFixture(t, launchCaps("claude"))
	f.reply = func(terminalproto.Create) terminalproto.Body {
		return terminalproto.Result{Code: terminalproto.Capacity}
	}
	status, out, raw := f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"tool": "claude"}))
	if status != 409 || out["error"] != "terminal session limit reached" {
		t.Fatalf("create: %d %s", status, raw)
	}
	if len(launchEvents(t, f.st, f.uid)) != 0 {
		t.Fatal("a refused launch was audited")
	}
}

// TestLaunchRefusalSentences: a launch option refused for the machine's reet,
// for the agent's version or for the agent having no such option each has its
// own code and sentence, all 409.
func TestLaunchRefusalSentences(t *testing.T) {
	// A refusal the machine itself sends is the agent's version floor.
	current := launchCaps("codex")
	current.AgentsV2 = true
	f := launchAPIFixture(t, current)
	f.reply = func(terminalproto.Create) terminalproto.Body {
		return terminalproto.Result{Code: terminalproto.LaunchOptionUnsupported}
	}
	status, out, _ := f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"tool": "codex", "model": "gpt-5"}))
	if status != 409 || out["code"] != "launch_tool_too_old" || out["error"] != "Update Codex on that machine to use that option." {
		t.Fatalf("tool too old: %d %v", status, out)
	}
	if got := memberSentence(store.RunMember{Tool: "codex", State: store.RunMemberFailed, Code: "launch_tool_too_old"}); got != "Update Codex on that machine to use that option." {
		t.Fatal(got)
	}
	// A machine without agents-v2 that refuses keeps asking for a reet update.
	old := launchCaps("claude")
	old.AgentsV2 = false
	f = launchAPIFixture(t, old)
	f.reply = func(terminalproto.Create) terminalproto.Body {
		return terminalproto.Result{Code: terminalproto.LaunchOptionUnsupported}
	}
	status, out, _ = f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"tool": "claude", "model": "sonnet"}))
	if status != 409 || out["code"] != "launch_option_unsupported" || out["error"] != "Update reet on that machine to use that option." {
		t.Fatalf("old machine: %d %v", status, out)
	}
	// Effort beyond high needs a machine with effort-levels-v1.
	caps := launchCaps("claude")
	caps.AgentsV2, caps.EffortLevels = true, false
	f = launchAPIFixture(t, caps)
	status, out, _ = f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"tool": "claude", "effort": "max"}))
	if status != 409 || out["code"] != "launch_option_needs_update" || out["error"] != "Update reet on that machine to use that option." {
		t.Fatalf("needs reet: %d %v", status, out)
	}
	// An agent with no mapping for the option.
	caps = launchCaps("opencode")
	caps.AgentsV2 = true
	f = launchAPIFixture(t, caps)
	status, out, _ = f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"tool": "opencode", "effort": "high"}))
	if status != 409 || out["code"] != "launch_option_unsupported" || out["error"] != "That agent doesn't take that option." {
		t.Fatalf("no option: %d %v", status, out)
	}
	// A Gaffer chat for an agent with no chat is not a reet update.
	caps = launchCaps("copilot")
	caps.AgentsV2 = true
	f = launchAPIFixture(t, caps)
	status, out, _ = f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"tool": "copilot", "structured": true}))
	if status != 422 || out["code"] != "no_chat_for_tool" || out["error"] != "GitHub Copilot has no Gaffer chat. Start it in its TUI." {
		t.Fatalf("no chat: %d %v", status, out)
	}
}

func TestCreateNegotiationCannotUpgradeOnLaterHello(t *testing.T) {
	srv, st, agent, secret, _ := privateFixture(t, AuthAccounts, "")
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		srv.s.privateHandler().ServeHTTP(w, r.WithContext(privateconn.WithPrivateTransport(r.Context())))
	}))
	defer ts.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, strings.Replace(ts.URL, "http://", "ws://", 1)+"/private/v1/control", &websocket.DialOptions{HTTPHeader: http.Header{"X-Reet-Agent": {agent.ID}, "X-Reet-Agent-Key": {secret}, "X-Reet-Version": {"test"}}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	instance := "instance0123456789abcdef"
	handshake, err := terminalproto.EncodeHandshake(terminalproto.Handshake{ProtocolVersion: terminalproto.Version, RequestID: terminalbroker.ID(), AgentInstanceID: instance, Capabilities: healthOnlyCapabilities()})
	if err != nil {
		t.Fatal(err)
	}
	if err = conn.Write(ctx, websocket.MessageText, handshake); err != nil {
		t.Fatal(err)
	}
	_, data, err := conn.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	reply, err := terminalproto.DecodeHandshakeReply(data)
	if err != nil {
		t.Fatal(err)
	}
	upgraded := healthOnlyCapabilities()
	upgraded.AgentsV2 = true
	upgraded.OSVersion = "1.0"
	hello, err := terminalproto.Encode(terminalproto.Message{Version: terminalproto.Version, RequestID: terminalbroker.ID(), Generation: reply.Generation, Body: terminalproto.Hello{AgentInstanceID: instance, Capabilities: upgraded}})
	if err != nil {
		t.Fatal(err)
	}
	if err = conn.Write(ctx, websocket.MessageText, hello); err != nil {
		t.Fatal(err)
	}
	for {
		if _, _, err = conn.Read(ctx); err != nil {
			break
		}
	}
	if ctx.Err() != nil {
		t.Fatal("connection did not close when later Hello changed negotiated features")
	}
	uid, _ := st.DefaultOwner()
	caps, err := st.RemoteCapabilitiesFor(uid, agent.ID)
	if err != nil {
		t.Fatal(err)
	}
	if caps.Capabilities.AgentsV2 || caps.Capabilities.OSVersion != "" {
		t.Fatalf("later Hello upgraded negotiated capabilities: %+v", caps)
	}
}

func TestAgreedControlFeaturesTrackAgentsClaim(t *testing.T) {
	without := agreedControlFeatures(terminalproto.Capabilities{})
	with := agreedControlFeatures(terminalproto.Capabilities{AgentsV2: true})
	if terminalproto.SupportsAgents(without) || !terminalproto.SupportsAgents(with) {
		t.Fatalf("agents-v2 negotiation wrong: without=%q with=%q", without, with)
	}
	if with != privateControlFeatures || !strings.HasPrefix(with, without) {
		t.Fatalf("advertised features drifted: %q vs %q", with, privateControlFeatures)
	}
}

// The strict decoder refuses a v2 claim made without agentsV2 before the
// agreed-feature check runs; this pins that observable behaviour and reason.
func TestHandshakeWithoutAgentsV2IsRefusedAsInvalidHandshake(t *testing.T) {
	for name, mutate := range map[string]func(*terminalproto.Capabilities){
		"tool": func(c *terminalproto.Capabilities) {
			c.Launch, c.TerminalControl, c.Tools = true, true, []string{"cline"}
		},
		"osVersion": func(c *terminalproto.Capabilities) { c.OSVersion = "Ubuntu 24.04" },
	} {
		t.Run(name, func(t *testing.T) {
			srv, st, agent, secret, _ := privateFixture(t, AuthAccounts, "")
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				srv.s.privateHandler().ServeHTTP(w, r.WithContext(privateconn.WithPrivateTransport(r.Context())))
			}))
			defer ts.Close()
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			conn, _, err := websocket.Dial(ctx, strings.Replace(ts.URL, "http://", "ws://", 1)+"/private/v1/control", &websocket.DialOptions{HTTPHeader: http.Header{"X-Reet-Agent": {agent.ID}, "X-Reet-Agent-Key": {secret}, "X-Reet-Version": {"test"}}})
			if err != nil {
				t.Fatal(err)
			}
			defer conn.CloseNow()
			caps := healthOnlyCapabilities()
			caps.AgentsV2 = true
			mutate(&caps)
			handshake, err := terminalproto.EncodeHandshake(terminalproto.Handshake{ProtocolVersion: terminalproto.Version, RequestID: terminalbroker.ID(), AgentInstanceID: "instance0123456789abcdef", Capabilities: caps})
			if err != nil {
				t.Fatal(err)
			}
			// The encoder would refuse a v2 claim without agents-v2, so strip the
			// flag from the wire form: this is what a hostile peer would send.
			raw := strings.Replace(string(handshake), `"agentsV2":true,`, "", 1)
			if raw == string(handshake) {
				t.Fatal("agentsV2 flag not found in handshake")
			}
			if err = conn.Write(ctx, websocket.MessageText, []byte(raw)); err != nil {
				t.Fatal(err)
			}
			_, _, err = conn.Read(ctx)
			if websocket.CloseStatus(err) != websocket.StatusPolicyViolation || !strings.Contains(err.Error(), "invalid handshake") {
				t.Fatalf("handshake not refused as an invalid handshake: %v", err)
			}
			uid, _ := st.DefaultOwner()
			if got, err := st.RemoteCapabilitiesFor(uid, agent.ID); err == nil && (len(got.Capabilities.Tools) > 0 || got.Capabilities.OSVersion != "") {
				t.Fatalf("stored v2 capabilities: %+v", got)
			}
		})
	}
}

// The controller applies the per-account chat setting, so it advertises the feature that lets a connector report the
// gated agents.
func TestControllerAdvertisesTheChatGate(t *testing.T) {
	if !terminalproto.SupportsChatGate(privateControlFeatures) || !terminalproto.SupportsChatGate(agreedControlFeatures(terminalproto.Capabilities{})) {
		t.Fatalf("the chat gate is not advertised: %q", privateControlFeatures)
	}
}
