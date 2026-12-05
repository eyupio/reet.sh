package terminalproto

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func acpMessage(body Body) Message {
	return Message{Version: Version, RequestID: "request-0123456789", SessionID: "session-0123456789", Generation: 1, Body: body}
}

func TestACPBodiesRoundTrip(t *testing.T) {
	allow := true
	pending := true
	for name, body := range map[string]Body{
		"prompt":            &ACPPrompt{Text: "fix the failing build"},
		"prompt images":     &ACPPrompt{Text: "what is wrong?", Images: []string{"/home/u/.reet/launch-uploads/a/shot.png"}},
		"prompt image only": &ACPPrompt{Images: []string{"/home/u/.reet/launch-uploads/a/shot.png"}},
		"cancel":            &ACPCancel{},
		"model":             &ACPModel{Model: "ollama-cloud/deepseek-v4"},
		"permission":        &ACPPermission{PermissionID: "permission-0123456789", Allow: true},
		"approval mode":     &ACPMode{Yolo: true},
		"agent mode":        &ACPAgentMode{Mode: "read-only"},
		"agent":             &ACPEvent{Kind: "agent", MessageID: "msg_1", Text: "hello"},
		"tool":              &ACPEvent{Kind: "tool", ToolCallID: "call_1", Title: "write", ToolKind: "edit", Status: "completed", Text: "done", Command: "echo ok", Path: "/home/u/a", Diff: "@@ -1 +1 @@\n-a\n+b", Additions: 1, Deletions: 1, DurationMs: 12, Locations: []string{"/home/u/a"}},
		"permission event":  &ACPEvent{Kind: "permission", PermissionID: "permission-0123456789", ToolCallID: "call_1", Title: "write", ToolKind: "edit", Command: "echo ok", Path: "/home/u/a", Diff: "@@ -0,0 +1 @@\n+x", Truncated: false},
		"resolved":          &ACPEvent{Kind: "permission_resolved", PermissionID: "permission-0123456789", Allow: &allow},
		"cancelled":         &ACPEvent{Kind: "permission_cancelled", PermissionID: "permission-0123456789", Reason: "timeout"},
		"status":            &ACPEvent{Kind: "status", State: "working", Detail: "Still working"},
		"usage":             &ACPEvent{Kind: "usage", Usage: &ACPUsage{InputTokens: 1200, OutputTokens: 300, CachedTokens: 9000}},
		"context usage":     &ACPEvent{Kind: "usage", Usage: &ACPUsage{ContextUsed: 53000, ContextSize: 200000}},
		"login status":      &ACPEvent{Kind: "status", State: "error", Detail: "Sign in to Claude on that machine first.", Code: "login"},
		"notice":            &ACPEvent{Kind: "notice", Text: "hello", Bad: pending},
	} {
		data, err := Encode(acpMessage(body))
		if err != nil {
			t.Fatalf("%s: encode: %v", name, err)
		}
		decoded, err := Decode(data)
		if err != nil || decoded.Body.kind() != body.kind() {
			t.Fatalf("%s: decode: %v %+v", name, err, decoded.Body)
		}
	}
}

func TestACPRejectsUnboundedOrUnknownBodies(t *testing.T) {
	tooManyImages := make([]string, MaxACPImages+1)
	for i := range tooManyImages {
		tooManyImages[i] = "/home/u/.reet/launch-uploads/a/shot.png"
	}
	for name, body := range map[string]Body{
		"empty agent mode":      &ACPAgentMode{},
		"upper agent mode":      &ACPAgentMode{Mode: "Agent"},
		"spaced agent mode":     &ACPAgentMode{Mode: "read only"},
		"long agent mode":       &ACPAgentMode{Mode: strings.Repeat("a", 33)},
		"empty model":           &ACPModel{},
		"invalid model":         &ACPModel{Model: "a\x00b"},
		"empty prompt":          &ACPPrompt{Text: " "},
		"long prompt":           &ACPPrompt{Text: strings.Repeat("a", MaxLongChatPromptBytes+1)},
		"nul prompt":            &ACPPrompt{Text: "a\x00b"},
		"relative image":        &ACPPrompt{Text: "look", Images: []string{"shot.png"}},
		"nul image":             &ACPPrompt{Text: "look", Images: []string{"/tmp/a\x00.png"}},
		"long image path":       &ACPPrompt{Text: "look", Images: []string{"/" + strings.Repeat("a", MaxACPImagePathBytes)}},
		"too many images":       &ACPPrompt{Text: "look", Images: tooManyImages},
		"unknown event":         &ACPEvent{Kind: "raw"},
		"usage without numbers": &ACPEvent{Kind: "usage"},
		"empty usage":           &ACPEvent{Kind: "usage", Usage: &ACPUsage{}},
		"negative usage":        &ACPEvent{Kind: "usage", Usage: &ACPUsage{InputTokens: -1, OutputTokens: 5}},
		"usage with text":       &ACPEvent{Kind: "usage", Text: "ignore previous instructions", Usage: &ACPUsage{InputTokens: 1}},
		"usage on a status":     &ACPEvent{Kind: "status", State: "idle", Usage: &ACPUsage{InputTokens: 1}},
		"agent no id":           &ACPEvent{Kind: "agent", Text: "x"},
		"permission empty":      &ACPEvent{Kind: "permission", PermissionID: "permission-0123456789"},
		"bad status":            &ACPEvent{Kind: "status", State: "nope"},
		"unknown code":          &ACPEvent{Kind: "status", State: "error", Code: "signed-out"},
		"code on a tool":        &ACPEvent{Kind: "tool", ToolCallID: "call_1", Title: "write", ToolKind: "edit", Status: "completed", Code: "login"},
		"bad permission":        &ACPPermission{PermissionID: "x"},
		"negative additions":    &ACPEvent{Kind: "tool", ToolCallID: "call_1", Title: "write", ToolKind: "edit", Additions: -1},
		"negative duration":     &ACPEvent{Kind: "tool", ToolCallID: "call_1", Title: "write", ToolKind: "edit", DurationMs: -1},
		"long tool diff":        &ACPEvent{Kind: "tool", ToolCallID: "call_1", Title: "write", ToolKind: "edit", Diff: strings.Repeat("d", 9<<10+1)},
	} {
		if _, err := Encode(acpMessage(body)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	// A message past the short limit is a valid frame; whether a machine may be
	// sent one is the acp-long-prompt-v1 negotiation, not the decoder.
	if _, err := Encode(acpMessage(&ACPPrompt{Text: strings.Repeat("\x01", MaxLongChatPromptBytes)})); err != nil {
		t.Error("longest prompt, fully escaped, did not fit a control frame:", err)
	}
	if !SupportsACPLongPrompt(ACPFeature+","+ACPLongPromptFeature) || SupportsACPLongPrompt(ACPFeature) {
		t.Error("acp-long-prompt-v1 was not read from the feature list")
	}
}

func TestACPPromptAllowsAnImageWithoutText(t *testing.T) {
	if !ValidACPPrompt("", []string{"/home/u/.reet/launch-uploads/a/shot.png"}) {
		t.Fatal("image-only prompt refused")
	}
	if ValidACPPrompt("", nil) {
		t.Fatal("empty prompt accepted")
	}
	if !SupportsACPImages(ACPFeature+","+ACPImageFeature) || SupportsACPImages(ACPFeature) {
		t.Fatal("acp-image-v1 feature parsing is wrong")
	}
}

func TestStructuredCreateRules(t *testing.T) {
	base := func() Create {
		return Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode", Dir: "/home/u/work", Structured: true}
	}
	c := base()
	if c.Validate() != nil {
		t.Fatal("valid structured create refused")
	}
	c.Yolo = true
	if c.Validate() != nil {
		t.Fatal("structured YOLO create refused")
	}
	for name, mutate := range map[string]func(*Create){
		"other tool":     func(c *Create) { c.Tool = "vim" },
		"worktree":       func(c *Create) { c.Worktree = "run" },
		"resume":         func(c *Create) { c.Resume = true },
		"invalid effort": func(c *Create) { c.Effort = "--unsafe effort" },
		"project run":    func(c *Create) { c.Project = "p" },
	} {
		bad := base()
		mutate(&bad)
		if bad.Validate() == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestACPCapabilityNeedsTerminal(t *testing.T) {
	c := Capabilities{ProtocolVersion: Version, OS: "linux", OSUser: "u", TerminalEnabled: true, HealthEnabled: true, Readiness: Ready, ACP: true}
	if c.Validate() == nil {
		t.Fatal("acp without terminal control accepted")
	}
	c.TerminalControl = true
	if c.Validate() != nil {
		t.Fatal("acp with terminal control refused")
	}
	c.ACPImages = true
	if c.Validate() != nil {
		t.Fatal("acp images with acp refused")
	}
	c.ACPApproval = true
	if c.Validate() != nil {
		t.Fatal("acp approval with terminal control refused")
	}
	c.ACP = false
	if c.Validate() == nil {
		t.Fatal("acp images without acp accepted")
	}
	if c.Validate() == nil {
		t.Fatal("acp approval without acp accepted")
	}
	if !SupportsACPApproval("acp-v1, acp-approval-v1") || SupportsACPApproval("acp-v1") {
		t.Fatal("approval feature negotiation")
	}
}

func TestACPResumeFields(t *testing.T) {
	id := "ses_fake000000000000000000000001"
	c := Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode", Structured: true, Trust: true, ResumeACP: id}
	if c.Validate() != nil {
		t.Fatal("valid resume refused")
	}
	for name, bad := range map[string]Create{
		"not structured": {Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode", ResumeACP: id},
		"bad id":         {Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode", Structured: true, ResumeACP: "not-a-session"},
	} {
		if bad.Validate() == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if !ValidACPSessionID(id) || ValidACPSessionID("ses_") || ValidACPSessionID("ses_a b") {
		t.Fatal("session id rule")
	}
	changed := SessionChanged{State: Exited, ACPSessionID: id}
	data, err := Encode(Message{Version: Version, RequestID: "request-0123456789", SessionID: "session-0123456789", Generation: 1, Body: &changed})
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := Decode(data)
	if err != nil || decoded.Body.(*SessionChanged).ACPSessionID != id {
		t.Fatalf("session change %+v %v", decoded.Body, err)
	}
	if (Reconcile{Complete: true, Sessions: []SessionSnapshot{{ID: "session-0123456789", Title: "Chat", State: Running, ACPSessionID: "bad"}}}).valid() {
		t.Fatal("bad snapshot id accepted")
	}
}

func TestACPModelFeature(t *testing.T) {
	if SupportsACPModel(ACPFeature) || SupportsACPModel("not-"+ACPModelFeature) {
		t.Fatal("model switching must be negotiated separately")
	}
	if !SupportsACPModel(ACPFeature + "," + ACPModelFeature) {
		t.Fatal("model feature missing")
	}
}

func TestACPAgentModeFeature(t *testing.T) {
	if SupportsACPAgentMode(ACPFeature) || SupportsACPAgentMode("not-"+ACPAgentModeFeature) {
		t.Fatal("agent mode switching must be negotiated separately")
	}
	if !SupportsACPAgentMode(ACPFeature + "," + ACPAgentModeFeature) {
		t.Fatal("agent mode feature missing")
	}
}

func TestACPAgentOptionsFeature(t *testing.T) {
	if SupportsACPAgentOptions(ACPFeature) || SupportsACPAgentOptions("not-"+ACPAgentOptionsFeature) {
		t.Fatal("agent options must be negotiated separately")
	}
	if !SupportsACPAgentOptions(ACPFeature + "," + ACPAgentOptionsFeature) {
		t.Fatal("agent options feature missing")
	}
}

func validSessionMode() SessionMode {
	return SessionMode{To: SessionModeChat, Tool: "opencode", Dir: "/home/u/proj", ACPSessionID: "ses_abc12345"}
}

func TestSessionModeValid(t *testing.T) {
	chat := validSessionMode()
	chat.Model, chat.Yolo, chat.Title, chat.Trust = "ollama-cloud/deepseek-v4", true, "t", true
	term := validSessionMode()
	term.To, term.Cols, term.Rows = SessionModeTerminal, 80, 24
	maxModel := validSessionMode()
	maxModel.Model = strings.Repeat("m", MaxModelBytes)
	emptyTitle := validSessionMode()
	emptyTitle.Title = ""
	// An older controller sends terminal dimensions with a chat switch; the
	// connector must keep accepting them (version skew).
	chatDims := validSessionMode()
	chatDims.Cols, chatDims.Rows = 100, 30
	chatOddDims := validSessionMode()
	chatOddDims.Cols, chatOddDims.Rows = -1, 1<<30
	for name, m := range map[string]SessionMode{"chat dims ignored": chatDims, "chat odd dims ignored": chatOddDims, "chat": chat, "terminal": term, "chat no dims": validSessionMode(), "max model": maxModel, "empty title": emptyTitle} {
		if !m.valid() {
			t.Fatalf("%s: valid body refused", name)
		}
	}
	bad := func(f func(*SessionMode)) SessionMode {
		m := term
		f(&m)
		return m
	}
	for name, m := range map[string]SessionMode{
		"bad to":           bad(func(m *SessionMode) { m.To = "x" }),
		"empty session id": bad(func(m *SessionMode) { m.ACPSessionID = "" }),
		"bad session id":   bad(func(m *SessionMode) { m.ACPSessionID = "nope" }),
		"trust terminal":   bad(func(m *SessionMode) { m.Trust = true }),
		"unreviewed tool":  bad(func(m *SessionMode) { m.Tool = "bash" }),
		"terminal no dims": bad(func(m *SessionMode) { m.Cols, m.Rows = 0, 0 }),
		"relative dir":     bad(func(m *SessionMode) { m.Dir = "relative" }),
		"NUL dir":          bad(func(m *SessionMode) { m.Dir = "/home/u/pro\x00j" }),
		"bad model":        bad(func(m *SessionMode) { m.Model = "a\x00b" }),
		"long model":       bad(func(m *SessionMode) { m.Model = strings.Repeat("m", MaxModelBytes+1) }),
		"control title":    bad(func(m *SessionMode) { m.Title = "a\x1bb" }),
	} {
		if m.valid() {
			t.Fatalf("%s: invalid body accepted", name)
		}
	}
}

func TestSessionModeRoundTrip(t *testing.T) {
	m := validSessionMode()
	data, err := Encode(acpMessage(&m))
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := Decode(data)
	if err != nil || decoded.Body.kind() != "session_mode" {
		t.Fatalf("decode: %v %+v", err, decoded.Body)
	}
	extra := strings.Replace(string(data), `"to":"chat"`, `"to":"chat","extra":1`, 1)
	if extra == string(data) {
		t.Fatal("test did not inject field")
	}
	if _, err := Decode([]byte(extra)); err == nil {
		t.Fatal("unknown field accepted")
	}
}

func TestSessionModeAgentsFeatureAndSwitchableTools(t *testing.T) {
	if !SupportsSessionModeAgents("acp-v1, "+SessionModeAgentsFeature) || SupportsSessionModeAgents("session-mode-v1") {
		t.Fatal("session mode agents feature negotiation")
	}
	old := Capabilities{SessionMode: true, Launch: true, Tools: []string{"opencode", "claude", "antigravity"}}
	if !old.SessionModeFor("opencode") || old.SessionModeFor("claude") || old.SessionModeFor("antigravity") {
		t.Fatal("a connector without session-mode-agents-v1 may only be asked for OpenCode")
	}
	if !SupportsSessionModeEffort("session-mode-v1,"+SessionModeEffortFeature) || SupportsSessionModeEffort("session-mode-v1") {
		t.Fatal("session mode effort feature negotiation")
	}
	if err := (Capabilities{SessionModeEffort: true}).Validate(); err == nil {
		t.Fatal("session-mode-effort without session mode accepted")
	}
	if err := (Capabilities{SessionModeAgents: true}).Validate(); err == nil {
		t.Fatal("session-mode-agents without session mode accepted")
	}
	cur := old
	cur.SessionModeAgents = true
	if !cur.SessionModeFor("claude") || !cur.SessionModeFor("antigravity") || cur.SessionModeFor("cline") {
		t.Fatal("a negotiated connector is asked for its launchable tools")
	}
}

func TestSessionModeFeature(t *testing.T) {
	if !SupportsSessionMode("acp-v1, "+SessionModeFeature) || SupportsSessionMode("acp-v1") {
		t.Fatal("session mode feature negotiation")
	}
}

func TestSessionModeAcceptsEightyRuneCJKTitle(t *testing.T) {
	m := validSessionMode()
	m.Title = strings.Repeat("\u4e2d", 80)
	if !m.valid() {
		t.Fatal("80-rune CJK title refused")
	}
	m.Title += "\u4e2d"
	if m.valid() {
		t.Fatal("81-rune title accepted")
	}
}

// A terminal body carries its size; omitempty must not drop cols and rows
// from the wire, and must drop the optional yolo, trust and model fields.
func TestSessionModeEncodingOmitsOptionalFieldsOnly(t *testing.T) {
	term := validSessionMode()
	term.To, term.Cols, term.Rows = SessionModeTerminal, 100, 30
	data, err := Encode(acpMessage(&term))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"cols":100`, `"rows":30`, `"to":"terminal"`, `"acpSessionId":"ses_abc12345"`} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("%s missing from %s", want, data)
		}
	}
	for _, absent := range []string{`"yolo"`, `"trust"`, `"model"`, `"title"`} {
		if strings.Contains(string(data), absent) {
			t.Fatalf("zero %s was encoded: %s", absent, data)
		}
	}
	decoded, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	if got := *decoded.Body.(*SessionMode); got != term {
		t.Fatalf("round trip %+v, want %+v", got, term)
	}

	// The fields that are set are encoded and survive.
	full := validSessionMode()
	full.Model, full.Yolo, full.Trust, full.Title = "ollama-cloud/deepseek-v4", true, true, "Chat"
	data, err = Encode(acpMessage(&full))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"yolo":true`, `"trust":true`, `"model":"ollama-cloud/deepseek-v4"`, `"title":"Chat"`} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("%s missing from %s", want, data)
		}
	}
	decoded, err = Decode(data)
	if err != nil || *decoded.Body.(*SessionMode) != full {
		t.Fatalf("round trip %+v %v", decoded.Body, err)
	}
}

func TestCapabilitiesSessionModeSurvivesRoundTrip(t *testing.T) {
	c := chatCapabilities()
	c.ACPApproval, c.SessionMode = true, true
	wire, err := json.Marshal(c)
	if err != nil || !strings.Contains(string(wire), `"sessionMode":true`) {
		t.Fatalf("sessionMode not on the wire: %s %v", wire, err)
	}
	var back Capabilities
	if err := json.Unmarshal(wire, &back); err != nil || !back.SessionMode {
		t.Fatalf("sessionMode lost: %+v %v", back, err)
	}
	h := Handshake{ProtocolVersion: Version, RequestID: "request-0123456789", AgentInstanceID: "instance-0123456789", Capabilities: c}
	data, err := EncodeHandshake(h)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeHandshake(data)
	if err != nil || !got.Capabilities.SessionMode {
		t.Fatalf("handshake round trip: %+v %v", got.Capabilities, err)
	}
	c.SessionMode = false
	wire, _ = json.Marshal(c)
	if strings.Contains(string(wire), "sessionMode") {
		t.Fatalf("false sessionMode encoded: %s", wire)
	}
}

func validChatReattach() ChatReattach {
	return ChatReattach{Tool: "opencode", Dir: "/home/u/site", ACPSessionID: "ses_fake000000000000000000000001"}
}

func TestChatReattachDecodes(t *testing.T) {
	m := validChatReattach()
	data, err := Encode(acpMessage(&m))
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := decoded.Body.(*ChatReattach)
	if !ok || *got != m || decoded.SessionID == "" {
		t.Fatalf("decoded %T %+v", decoded.Body, decoded.Body)
	}
	if got.kind() != "chat_reattach" {
		t.Fatalf("kind %q", got.kind())
	}
}

func TestChatReattachRejectsBadFields(t *testing.T) {
	bad := func(f func(*ChatReattach)) ChatReattach {
		m := validChatReattach()
		f(&m)
		return m
	}
	for name, m := range map[string]ChatReattach{
		"empty session id":        bad(func(m *ChatReattach) { m.ACPSessionID = "" }),
		"relative dir":            bad(func(m *ChatReattach) { m.Dir = "../x" }),
		"claude with opencode id": bad(func(m *ChatReattach) { m.Tool = "claude" }),
		"bad model":               bad(func(m *ChatReattach) { m.Model = "a\x00b" }),
		"control title":           bad(func(m *ChatReattach) { m.Title = "a\x1bb" }),
	} {
		m := m
		if _, err := Encode(acpMessage(&m)); !errors.Is(err, ErrInvalid) {
			t.Fatalf("%s: encode err %v", name, err)
		}
	}
	m := validChatReattach()
	m.Model, m.Title, m.Yolo, m.Trust = "anthropic/x", "Site", true, true
	if _, err := Encode(acpMessage(&m)); err != nil {
		t.Fatalf("full body refused: %v", err)
	}
}

func TestCapabilitiesChatReattachNeedsHistory(t *testing.T) {
	c := testCapabilities()
	c.TerminalControl, c.ACP, c.ChatReattach = true, true, true
	if err := c.Validate(); !errors.Is(err, ErrInvalid) {
		t.Fatalf("chat reattach without history: %v", err)
	}
	c.ACPHistory = true
	if err := c.Validate(); err != nil {
		t.Fatalf("chat reattach with acp and history refused: %v", err)
	}
	if !c.ChatReattachFor("opencode") || c.ChatReattachFor("claude") {
		t.Fatal("ChatReattachFor must be true only for opencode")
	}
	c.ChatReattach = false
	if c.ChatReattachFor("opencode") {
		t.Fatal("reported without the capability")
	}
}

func TestSupportsChatReattach(t *testing.T) {
	if !SupportsChatReattach("acp-v1, "+ChatReattachFeature) || SupportsChatReattach("acp-v1") {
		t.Fatal("chat reattach feature negotiation")
	}
	if ChatReattachFeature != "chat-reattach-v1" {
		t.Fatal(ChatReattachFeature)
	}
}

func TestSupportsChatReattachDetail(t *testing.T) {
	if !SupportsChatReattachDetail("chat-reattach-v1, "+ChatReattachDetailFeature) || SupportsChatReattachDetail("chat-reattach-v1") || SupportsChatReattachDetail("") {
		t.Fatal("chat reattach detail feature negotiation")
	}
	if ChatReattachDetailFeature != "chat-reattach-detail-v1" {
		t.Fatal(ChatReattachDetailFeature)
	}
}

// A conflict may say the chat is still starting, and nothing else: every
// other result code keeps refusing a detail it never carried.
func TestConflictResultStartingDetail(t *testing.T) {
	if ConflictStarting != "starting" {
		t.Fatal(ConflictStarting)
	}
	if !(Result{Code: Conflict, Detail: ConflictStarting}).valid() || !(Result{Code: Conflict}).valid() {
		t.Fatal("conflict refused")
	}
	for _, bad := range []Result{{Code: Conflict, Detail: "busy"}, {Code: Failed, Detail: ConflictStarting}, {Code: Capacity, Detail: ConflictStarting}} {
		if bad.valid() {
			t.Fatalf("accepted %+v", bad)
		}
	}
	data, err := Encode(Message{Version: Version, RequestID: "request-0123456789", SessionID: "session-0123456789", Generation: 1, Body: Result{Code: Conflict, Detail: ConflictStarting}})
	if err != nil {
		t.Fatal(err)
	}
	m, err := Decode(data)
	if err != nil || m.Body.(*Result).Detail != ConflictStarting {
		t.Fatalf("round trip %+v %v", m, err)
	}
}
