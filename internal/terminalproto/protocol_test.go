package terminalproto

import (
	"bytes"
	"encoding/json"
	"math"
	"strings"
	"testing"
)

const testID = "0123456789abcdef0123456789abcdef"

func testCapabilities() Capabilities {
	return Capabilities{ProtocolVersion: Version, OS: "linux", OSUser: "tester", TerminalEnabled: true, HealthEnabled: true, Readiness: Ready}
}
func testHealth() HealthReport {
	missing := Reading{Reason: CollectionFailed}
	return HealthReport{Version, 1, testID, 1, "host", Reading{Reason: InitialSample}, CapacityReading{missing, missing}, CapacityReading{missing, missing}, nil, missing}
}
func testMessage(body Body) Message {
	m := Message{Version: Version, RequestID: testID, Generation: 1, Body: body}
	switch body.kind() {
	case "create", "end", "session_changed":
		m.SessionID = testID
	case "attach", "resize", "renew_attachment", "detach", "history", "upload":
		m.SessionID = testID
		m.AttachmentID = testID
		m.AttachmentGeneration = 1
	}
	return m
}
func TestRoundTripEveryOperation(t *testing.T) {
	for _, body := range []Body{
		Hello{testID, testCapabilities()}, Reconcile{Complete: true, Sessions: []SessionSnapshot{{ID: testID, Title: "Shell", State: Running}}},
		Create{Title: "Shell", Cols: 80, Rows: 24}, Attach{Cols: 80, Rows: 24, LeaseSeconds: 60}, Resize{100, 30}, RenewAttachment{60}, Detach{}, End{}, History{Lines: 2000},
		Probe{Sequence: 1, Nonce: testID}, ProbeResult{Sequence: 1, Nonce: testID}, testHealth(), Result{Code: OK}, SessionChanged{State: Running},
		Upload{StreamToken: testID, Size: MaxUploadBytes, SHA256: strings.Repeat("a", 64), MIME: "image/png"},
	} {
		t.Run(body.kind(), func(t *testing.T) {
			m := testMessage(body)
			data, err := Encode(m)
			if err != nil {
				t.Fatal(err)
			}
			got, err := Decode(data)
			if err != nil {
				t.Fatal(err)
			}
			again, err := Encode(got)
			if err != nil || !bytes.Equal(data, again) {
				t.Fatalf("round trip changed: %s / %s (%v)", data, again, err)
			}
		})
	}
}
func TestPreStreamUploadResultCodes(t *testing.T) {
	for _, c := range []ResultCode{UploadsOff, UploadBusy} {
		if !c.Valid() || (Result{Code: c}).valid() == false {
			t.Fatalf("%q is not a valid result code", c)
		}
	}
	for _, c := range []ResultCode{OK, Unavailable, Denied, Capacity, NotFound, Failed, Conflict, LaunchFailed, LaunchOptionUnsupported, YoloRefused, WorktreeChanged, WorktreeRefused} {
		if !c.Valid() {
			t.Fatalf("existing code %q stopped being valid", c)
		}
	}
	for _, c := range []ResultCode{"", "uploads_on", "upload_off", "upload_busy "} {
		if c.Valid() {
			t.Fatalf("unknown code %q is valid", c)
		}
	}
}

func TestRejectMalformedAndAmbiguousControl(t *testing.T) {
	valid, _ := Encode(testMessage(Create{Title: "Shell", Cols: 80, Rows: 24}))
	cases := map[string][]byte{
		"version":          bytes.Replace(valid, []byte(`"version":1`), []byte(`"version":2`), 1),
		"operation":        bytes.Replace(valid, []byte(`"type":"create"`), []byte(`"type":"exec"`), 1),
		"unknown envelope": bytes.Replace(valid, []byte(`"version":1`), []byte(`"version":1,"token":"secret"`), 1),
		"unknown body":     bytes.Replace(valid, []byte(`"cols":80`), []byte(`"cols":80,"command":"secret"`), 1),
		"duplicate":        bytes.Replace(valid, []byte(`"version":1`), []byte(`"version":1,"version":1`), 1),
		"case alias":       bytes.Replace(valid, []byte(`"cols":80`), []byte(`"cols":80,"COLS":80`), 1),
		"null body":        bytes.Replace(valid, []byte(`{"title":"Shell","cols":80,"rows":24}`), []byte(`null`), 1),
		"bad id":           bytes.Replace(valid, []byte(testID), []byte(`../../etc/passwd`), 1),
		"trailing":         append(append([]byte{}, valid...), []byte(` {}`)...),
		"oversized":        bytes.Repeat([]byte(" "), MaxControlBytes+1),
		"utf8":             append(append([]byte{}, valid...), 0xff),
		"null":             []byte(`null`), "array": []byte(`[]`), "empty": nil,
		"deep": []byte(strings.Repeat("[", 34) + strings.Repeat("]", 34)),
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Decode(data); err != ErrInvalid {
				t.Fatalf("wanted sanitized error, got %v", err)
			}
		})
	}
	// Padding exactly to the frame limit is accepted; one extra byte is not.
	boundary := append(append([]byte{}, valid...), bytes.Repeat([]byte(" "), MaxControlBytes-len(valid))...)
	if _, err := Decode(boundary); err != nil {
		t.Fatal(err)
	}
	if _, err := Decode(append(boundary, ' ')); err == nil {
		t.Fatal("oversized accepted")
	}
}
func TestValidationBoundariesAndBinding(t *testing.T) {
	if !ValidTitle(strings.Repeat("界", 80)) || ValidTitle(strings.Repeat("界", 81)) {
		t.Fatal("titles must count characters")
	}
	for _, title := range []string{"", "  ", "new\nline", "escape\x1b[0m", "hidden\u202e", string([]byte{255})} {
		if ValidTitle(title) {
			t.Fatalf("accepted title %q", title)
		}
	}
	for _, size := range [][2]int{{2, 1}, {500, 300}} {
		if !ValidDimensions(size[0], size[1]) {
			t.Fatal(size)
		}
	}
	for _, size := range [][2]int{{1, 1}, {501, 1}, {80, 0}, {80, 301}} {
		if ValidDimensions(size[0], size[1]) {
			t.Fatal(size)
		}
	}
	for _, n := range []int{1, MaxBinaryBytes} {
		if ValidateBinary(make([]byte, n)) != nil {
			t.Fatal(n)
		}
	}
	for _, n := range []int{0, MaxBinaryBytes + 1} {
		if ValidateBinary(make([]byte, n)) == nil {
			t.Fatal(n)
		}
	}
	for _, mutate := range []func(*Message){
		func(m *Message) { m.Generation = 0 }, func(m *Message) { m.Generation = MaxCounter + 1 },
		func(m *Message) { m.SessionID = "" }, func(m *Message) { m.AttachmentID = "" }, func(m *Message) { m.AttachmentGeneration = 0 },
		func(m *Message) { m.Body = Attach{Cols: 80, Rows: 24, LeaseSeconds: 61} }, func(m *Message) { m.Body = (*Attach)(nil) },
	} {
		m := testMessage(Attach{Cols: 80, Rows: 24, LeaseSeconds: 60})
		mutate(&m)
		if _, err := Encode(m); err == nil {
			t.Fatal("invalid binding accepted")
		}
	}
	m := testMessage(Probe{Sequence: 1, Nonce: testID})
	m.SessionID = testID
	if m.Validate() == nil {
		t.Fatal("probe accepted session binding")
	}
	r := Reconcile{Complete: true, Sessions: []SessionSnapshot{{ID: testID, Title: "Shell", State: Running}, {ID: testID, Title: "Other", State: Running}}}
	if r.valid() {
		t.Fatal("duplicate reconciliation session")
	}
	c := testCapabilities()
	c.TerminalEnabled = false
	if c.Validate() == nil {
		t.Fatal("ready without consent")
	}
	c.Readiness = DisabledLocally
	if c.Validate() != nil {
		t.Fatal("monitoring without terminals should be valid")
	}
}
func TestSessionStateTransitions(t *testing.T) {
	want := map[SessionState][]SessionState{
		Creating: {Creating, Running, EndRequested, Exited, Lost}, Running: {Running, EndRequested, Exited, Lost},
		EndRequested: {EndRequested, Ended, Exited, Lost}, Ended: {Ended}, Exited: {Exited}, Lost: {Lost},
	}
	for from, allowed := range want {
		for to := range want {
			expected := false
			for _, a := range allowed {
				if a == to {
					expected = true
				}
			}
			if CanTransition(from, to) != expected {
				t.Fatalf("%s -> %s", from, to)
			}
		}
	}
	if CanTransition("garbage", Running) || CanTransition(Running, "garbage") {
		t.Fatal("unknown state")
	}
}
func TestHealthNullSemanticsAndBounds(t *testing.T) {
	h := testHealth()
	if h.Validate() != nil {
		t.Fatal("missing readings must be representable")
	}
	for _, mutate := range []func(*HealthReport){
		func(h *HealthReport) { h.CPUPercent = Reading{} },
		func(h *HealthReport) { v := math.NaN(); h.CPUPercent = Reading{Value: &v} },
		func(h *HealthReport) { v := 101.0; h.CPUPercent = Reading{Value: &v} },
		func(h *HealthReport) { v := 0.0; h.CPUPercent = Reading{Value: &v, Reason: InitialSample} },
		func(h *HealthReport) {
			total, avail := 1.0, 2.0
			h.Memory = CapacityReading{Reading{Value: &total}, Reading{Value: &avail}}
		},
		func(h *HealthReport) { h.Sequence = 0 }, func(h *HealthReport) { h.AgentInstanceID = "" }, func(h *HealthReport) { h.Scope = "system?" },
	} {
		bad := h
		mutate(&bad)
		if bad.Validate() == nil {
			t.Fatal("invalid resource accepted")
		}
	}
	summary := HealthSummary{SchemaVersion: Version, Scope: "host", CPUPercent: Aggregate{Valid: 2, Missing: 1, Min: 10, Max: 30, Sum: 40}, RTTMillis: []float64{10, 20}}
	if summary.Validate() != nil {
		t.Fatal("valid aggregate")
	}
	for _, mutate := range []func(*HealthSummary){
		func(s *HealthSummary) { s.CPUPercent.Sum = 61 }, func(s *HealthSummary) { s.CPUPercent.Valid = 0 },
		func(s *HealthSummary) { s.CPUPercent.Valid = math.MaxInt; s.CPUPercent.Missing = math.MaxInt },
		func(s *HealthSummary) { s.RTTMillis = []float64{math.Inf(1)} }, func(s *HealthSummary) { s.RTTMillis = make([]float64, 65) },
		func(s *HealthSummary) { s.InputBytes = -1 }, func(s *HealthSummary) { s.MissedProbes = 121 },
	} {
		bad := summary
		mutate(&bad)
		if bad.Validate() == nil {
			t.Fatal("invalid summary accepted")
		}
	}
	data, _ := json.Marshal(h)
	if !bytes.Contains(data, []byte(`"value":null`)) {
		t.Fatal("missing measurement silently omitted")
	}
}
func FuzzDecode(f *testing.F) {
	valid, _ := Encode(testMessage(Create{Title: "Shell", Cols: 80, Rows: 24}))
	f.Add(valid)
	f.Add([]byte(`{"body":null}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		m, err := Decode(data)
		if err != nil {
			if err != ErrInvalid {
				t.Fatal("unsanitized error")
			}
			return
		}
		out, err := Encode(m)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Decode(out); err != nil {
			t.Fatal(err)
		}
	})
}

func TestCapabilitiesSessionModeNeedsACPHistoryAndLaunch(t *testing.T) {
	c := testCapabilities()
	c.SessionMode = true
	if c.Validate() == nil {
		t.Fatal("session mode without acp accepted")
	}
	c.TerminalControl, c.ACP = true, true
	if c.Validate() == nil {
		t.Fatal("session mode without history accepted")
	}
	c.ACPHistory = true
	if c.Validate() == nil {
		t.Fatal("session mode without launch-v1 accepted")
	}
	c.Launch, c.Tools = true, []string{"opencode"}
	if err := c.Validate(); err != nil {
		t.Fatalf("session mode with acp, history, launch refused: %v", err)
	}
	c.TerminalControl = false
	if c.Validate() == nil {
		t.Fatal("session mode without terminal control accepted")
	}
}

// SessionModeFor is the rule a controller applies: session-mode-v1 and the
// tool among the machine's launch tools. Launch tools without the tool are
// still valid capabilities (an older connector reports session mode with
// chats from another adapter) but cannot switch that tool.
func TestCapabilitiesSessionModeForNeedsTheLaunchTool(t *testing.T) {
	c := testCapabilities()
	c.TerminalControl, c.ACP, c.ACPHistory, c.Launch, c.Tools = true, true, true, true, []string{"opencode"}
	if c.SessionModeFor("opencode") {
		t.Fatal("session mode reported without session-mode-v1")
	}
	c.SessionMode = true
	if !c.SessionModeFor("opencode") {
		t.Fatal("opencode cannot switch on a machine that launches it")
	}
	if c.SessionModeFor("claude") {
		t.Fatal("claude can switch although it is not a launch tool")
	}
	c.Tools = []string{"claude"}
	if err := c.Validate(); err != nil {
		t.Fatalf("older connector's capabilities refused: %v", err)
	}
	if c.SessionModeFor("opencode") {
		t.Fatal("opencode can switch although it is not a launch tool")
	}
}

// A machine reports what a worktree started from only on a connection that
// negotiated base-fresh-v1; every other connection's session_changed encodes
// exactly as before, so an older controller's strict decoder never sees the
// field.
func TestSessionChangedBaseIsOmittedWithoutTheFeature(t *testing.T) {
	const commit = "0123456789abcdef0123456789abcdef01234567"
	state := BaseState{Base: "main", Relation: BaseBehind, Local: commit, Remote: commit, Start: commit}
	changed := SessionChanged{State: Running, WorktreePath: "/home/t/.reet/worktrees/p/r/" + testID, WorktreeRepo: "r", Base: &state}
	if !changed.valid() {
		t.Fatalf("a worktree create's base is not valid: %+v", changed)
	}
	data, err := Encode(testMessage(changed))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"base"`) {
		t.Fatalf("the base was not encoded: %s", data)
	}
	if kept := changed.ForFeatures(WorktreeFeature + "," + BaseFreshFeature); kept.Base == nil {
		t.Fatal("the base was dropped on a connection that negotiated base-fresh-v1")
	}
	stripped := changed.ForFeatures(WorktreeFeature + "," + BranchSyncFeature)
	if stripped.Base != nil {
		t.Fatalf("the base survived a connection without base-fresh-v1: %+v", stripped)
	}
	if data, err = Encode(testMessage(stripped)); err != nil || strings.Contains(string(data), `"base"`) {
		t.Fatalf("session_changed carried a base without the feature: %s (%v)", data, err)
	}
	invalid := changed
	invalid.Base = &BaseState{Relation: BaseSame}
	if invalid.valid() {
		t.Fatal("a base with no starting commit was accepted")
	}
	// A base is an answer to a worktree create and never stands alone.
	if (SessionChanged{State: Running, Base: &state}).valid() {
		t.Fatal("a base without a worktree was accepted")
	}
}
