package terminalproto

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func launchCreate() Create {
	return Create{Title: "Agent", Cols: 80, Rows: 24, Tool: "claude", Model: "claude-opus-4.1", Dir: "/home/tester/project", Prompt: "fix the bug\nthen test"}
}

func TestLaunchFeatureToken(t *testing.T) {
	for _, value := range []string{"", "other", "launch-v10", "prefix-launch-v1"} {
		if SupportsLaunch(value) {
			t.Fatal("unadvertised extension enabled", value)
		}
	}
	if !SupportsLaunch("command-history-v1, launch-v1") || LaunchFeature != "launch-v1" {
		t.Fatal("feature not recognized")
	}
}

func TestResumeFeatureToken(t *testing.T) {
	for _, value := range []string{"", "other", "resume-v10", "prefix-resume-v1"} {
		if SupportsResume(value) {
			t.Fatal("unadvertised extension enabled", value)
		}
	}
	if !SupportsResume("launch-v1, resume-v1") || ResumeFeature != "resume-v1" {
		t.Fatal("feature not recognized")
	}
}

func TestResumeNeedsAToolAndRoundTrips(t *testing.T) {
	in := launchCreate()
	in.Resume = true
	decoded, err := Decode(mustEncode(t, testMessage(in)))
	if err != nil || !decoded.Body.(*Create).Resume {
		t.Fatal("resume did not round-trip", decoded, err)
	}
	if (Create{Title: "Shell", Cols: 80, Rows: 24, Resume: true}).Validate() == nil {
		t.Fatal("a resume was accepted for a plain shell")
	}
}

func TestResumeCapabilityNeedsLaunch(t *testing.T) {
	caps := Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "test", HealthEnabled: true, TerminalEnabled: true, TerminalControl: true, Readiness: Ready, Launch: true, Resume: true}
	if err := caps.Validate(); err != nil {
		t.Fatal("resume capability refused", err)
	}
	caps.Launch = false
	if caps.Validate() == nil {
		t.Fatal("resume without launch accepted")
	}
}

func mustEncode(t *testing.T, m Message) []byte {
	t.Helper()
	data, err := Encode(m)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestLaunchCreateRoundTripsStrictly(t *testing.T) {
	m := testMessage(launchCreate())
	encoded, err := Encode(m)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := Decode(encoded)
	if err != nil || decoded.Body.(*Create) == nil || *decoded.Body.(*Create) != launchCreate() {
		t.Fatal(decoded, err)
	}
	unknown := bytes.Replace(encoded, []byte(`"tool":`), []byte(`"shell":"sh","tool":`), 1)
	if _, err = Decode(unknown); err == nil {
		t.Fatal("unknown field accepted")
	}
}

func TestPlainCreateOmitsLaunchKeys(t *testing.T) {
	data, _ := json.Marshal(Create{Title: "Shell", Cols: 80, Rows: 24})
	for _, key := range []string{"tool", "model", "dir", "prompt", "resume"} {
		if bytes.Contains(data, []byte(`"`+key+`"`)) {
			t.Fatal("plain create carries", key, string(data))
		}
	}
	if (Create{Title: "Shell", Cols: 80, Rows: 24}).Validate() != nil {
		t.Fatal("plain create invalid")
	}
}

func TestCreateStaysComparable(t *testing.T) {
	a, b := launchCreate(), launchCreate()
	if a != b {
		t.Fatal("identical creates differ")
	}
	b.Prompt += "!"
	if a == b {
		t.Fatal("prompt difference not seen")
	}
}

func TestLaunchLimits(t *testing.T) {
	cases := map[string]func(*Create){
		"model leading dot":     func(c *Create) { c.Model = ".x" },
		"model space":           func(c *Create) { c.Model = "a b" },
		"model semicolon":       func(c *Create) { c.Model = "a;b" },
		"model 101 bytes":       func(c *Create) { c.Model = strings.Repeat("a", 101) },
		"dir relative":          func(c *Create) { c.Dir = "project" },
		"dir 4097 bytes":        func(c *Create) { c.Dir = "/" + strings.Repeat("a", 4096) },
		"dir bad utf8":          func(c *Create) { c.Dir = "/home/a\xffb" },
		"dir C1 control":        func(c *Create) { c.Dir = "/home/a\u0085b" },
		"dir NUL":               func(c *Create) { c.Dir = "/home/a\x00b" },
		"dir newline":           func(c *Create) { c.Dir = "/home/a\nb" },
		"prompt over the limit": func(c *Create) { c.Prompt = strings.Repeat("a", MaxPromptBytes+1) },
		"prompt bad utf8":       func(c *Create) { c.Prompt = "a\xffb" },
		"prompt tab":            func(c *Create) { c.Prompt = "a\tb" },
		"prompt leading dash":   func(c *Create) { c.Prompt = "-rf" },
		"prompt escape":         func(c *Create) { c.Prompt = "a\x1bb" },
		"unknown tool":          func(c *Create) { c.Tool = "bash" },
		"model without tool":    func(c *Create) { *c = Create{Title: "A", Cols: 80, Rows: 24, Model: "m"} },
		"prompt without tool":   func(c *Create) { *c = Create{Title: "A", Cols: 80, Rows: 24, Prompt: "hi"} },
	}
	for name, mutate := range cases {
		c := launchCreate()
		mutate(&c)
		if c.Validate() == nil {
			t.Error("accepted:", name)
		}
	}
	plainDir := Create{Title: "A", Cols: 80, Rows: 24, Dir: "/home/a"}
	if plainDir.Validate() != nil {
		t.Fatal("plain shell refused a folder")
	}
	good := launchCreate()
	good.Model = strings.Repeat("a", 100)
	good.Dir = "/" + strings.Repeat("a", 4095)
	good.Prompt = strings.Repeat("é", 1000)
	if err := good.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"claude", "codex", "opencode"} {
		if !ValidTool(tool) {
			t.Fatal(tool)
		}
		c := Create{Title: "A", Cols: 80, Rows: 24, Tool: tool}
		if c.Validate() != nil {
			t.Fatal("tool alone invalid", tool)
		}
	}
	if ValidTool("") || ValidTool("Claude") {
		t.Fatal("bad tool accepted")
	}
}

func TestLaunchCapabilities(t *testing.T) {
	c := testCapabilities()
	legacy, _ := json.Marshal(c)
	if bytes.Contains(legacy, []byte("launch")) || bytes.Contains(legacy, []byte("tools")) {
		t.Fatal("new fields sent to old server", string(legacy))
	}
	c.Launch = true
	if c.Validate() == nil {
		t.Fatal("launch without terminalControl accepted")
	}
	c.TerminalControl = true
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	c.Tools = []string{"claude", "codex"}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, tools := range map[string][]string{
		"duplicate": {"claude", "claude"},
		"unknown":   {"claude", "vim"},
		"unsorted":  {"codex", "claude"},
	} {
		bad := c
		bad.Tools = tools
		if bad.Validate() == nil {
			t.Error("accepted tools:", name)
		}
	}
	noLaunch := c
	noLaunch.Launch = false
	if noLaunch.Validate() == nil {
		t.Fatal("tools without launch accepted")
	}
}

func TestLaunchFailedResultCode(t *testing.T) {
	if LaunchFailed != "launch_failed" || !LaunchFailed.Valid() || ResultCode("launch_fail").Valid() {
		t.Fatal("launch_failed code")
	}
}

func TestPromptNeedsWordsForPositionalPrompts(t *testing.T) {
	for _, tool := range []string{"claude", "codex"} {
		for _, prompt := range []string{"purge", "update", "hello", "fix-it"} {
			if !PromptNeedsWords(tool, prompt) {
				t.Error("single word accepted", tool, prompt)
			}
		}
		for _, prompt := range []string{"", "fix it", "fix\nit", "purge everything"} {
			if PromptNeedsWords(tool, prompt) {
				t.Error("prompt refused", tool, prompt)
			}
		}
	}
	for _, tool := range []string{"opencode", "", "vim"} {
		if PromptNeedsWords(tool, "hello") {
			t.Error("flag-form or unknown tool refused a single word", tool)
		}
	}
}

func TestExportedValidatorsMatchTheCreateRules(t *testing.T) {
	for _, c := range []struct {
		model, dir, prompt string
		ok                 bool
	}{
		{"claude-opus-4.1", "/home/a/b", "fix it", true},
		{"-bad", "relative", "-flag", false},
		{"", "", "", false},
		{"m\x00", "/a\n", "a\x01b", false},
	} {
		if ValidModel(c.model) != c.ok || ValidDir(c.dir) != c.ok || ValidPrompt(c.prompt) != c.ok {
			t.Fatalf("%+v", c)
		}
	}
	if ValidPrompt(strings.Repeat("a", MaxPromptBytes+1)) || !ValidPrompt(strings.Repeat("a", MaxPromptBytes)) || ValidDir("/"+strings.Repeat("a", MaxDirBytes)) {
		t.Fatal("byte limits")
	}
	if !ValidPrompt("line one\nline two") || ValidPrompt("tab\there") {
		t.Fatal("prompt control characters")
	}
}

func TestCreateLaunchSessionRules(t *testing.T) {
	base := Create{Title: "a", Cols: 80, Rows: 24, Tool: "opencode", LaunchSession: "ses_abc123XYZ"}
	if err := base.Validate(); err != nil {
		t.Fatal(err)
	}
	for name, mut := range map[string]func(*Create){
		"bad id":     func(c *Create) { c.LaunchSession = "abc" },
		"wrong tool": func(c *Create) { c.Tool = "claude" },
		"no tool":    func(c *Create) { c.Tool = "" },
		"resume":     func(c *Create) { c.Resume = true },
		"structured": func(c *Create) { c.Structured = true },
	} {
		c := base
		mut(&c)
		if err := c.Validate(); err == nil {
			t.Fatal(name, "accepted")
		}
	}
	b, err := json.Marshal(base)
	if err != nil || strings.Contains(string(b), "ses_") {
		t.Fatalf("LaunchSession leaked onto the wire: %s %v", b, err)
	}
}

// LaunchSession is an in-process launch option (json:"-"). A controller
// cannot smuggle it in over the wire: the strict decoder refuses the field
// under either spelling.
func TestCreateStrictDecodeRefusesLaunchSession(t *testing.T) {
	valid, err := Encode(testMessage(Create{Title: "Shell", Cols: 80, Rows: 24, Tool: "opencode"}))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Decode(valid); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"LaunchSession":"ses_abc123XYZ"`, `"launchSession":"ses_abc123XYZ"`} {
		data := bytes.Replace(valid, []byte(`"cols":80`), []byte(`"cols":80,`+field), 1)
		if bytes.Equal(data, valid) {
			t.Fatal("test did not inject the field")
		}
		if _, err := Decode(data); err != ErrInvalid {
			t.Fatalf("%s accepted: %v", field, err)
		}
	}
}

// The largest prompt must encode inside one control frame even when every byte
// is a character encoding/json escapes to six bytes (`<`, `>`, `&`).
func TestLargestPromptFitsTheControlFrame(t *testing.T) {
	c := launchCreate()
	c.Prompt = strings.Repeat("<", MaxPromptBytes)
	c.Model = strings.Repeat("m", MaxModelBytes)
	c.Dir = "/" + strings.Repeat("d", MaxDirBytes-1)
	if _, err := Encode(testMessage(c)); err != nil {
		t.Fatalf("the largest valid create does not fit the control frame: %v", err)
	}
}

func TestCreateProviderIsAClineOnly(t *testing.T) {
	create := func(tool string, structured bool, provider string) Create {
		return Create{Title: "Review", Cols: 100, Rows: 30, Tool: tool, Structured: structured, Provider: provider}
	}
	if err := create("cline", true, "cline-pass").Validate(); err != nil {
		t.Fatalf("a Cline chat with a source was refused: %v", err)
	}
	// The Cline TUI takes the same provider id as -P/--provider.
	if err := create("cline", false, "cline-pass").Validate(); err != nil {
		t.Fatalf("a Cline terminal session with a source was refused: %v", err)
	}
	for _, tool := range []string{"cline", "codex", "claude"} {
		if err := create(tool, true, "").Validate(); err != nil && tool == "cline" {
			t.Fatalf("an empty provider was refused: %v", err)
		}
	}
	for _, structured := range []bool{true, false} {
		if create("codex", structured, "cline-pass").Validate() == nil {
			t.Fatalf("a provider was accepted for another agent (structured %v)", structured)
		}
	}
	if create("cline", true, "bad value").Validate() == nil || create("cline", false, "bad value").Validate() == nil {
		t.Fatal("a provider that fails the model-name rule was accepted")
	}
	if create("cline", false, "-P").Validate() == nil {
		t.Fatal("a provider that reads as a flag was accepted")
	}
	if (Create{Title: "Review", Cols: 100, Rows: 30, Provider: "cline"}).Validate() == nil {
		t.Fatal("a provider was accepted without a tool")
	}
	if !ValidProvider("") || !ValidProvider("cline-pass") || ValidProvider("bad value") {
		t.Fatal("ValidProvider rule")
	}
	if !ToolTakesProvider("cline") || ToolTakesProvider("codex") || ToolTakesProvider("") {
		t.Fatal("ToolTakesProvider rule")
	}
	if !ToolTakesTerminalProvider("cline") || ToolTakesTerminalProvider("codex") || ToolTakesTerminalProvider("") {
		t.Fatal("ToolTakesTerminalProvider rule")
	}
}

func TestTerminalProviderCapabilityNeedsItsFeatureAndLaunch(t *testing.T) {
	c := Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "dev", TerminalEnabled: true, TerminalControl: true, Launch: true, AgentsV2: true, TerminalProvider: true, Readiness: Ready}
	if c.ValidateFor(LaunchFeature+","+AgentsFeature) == nil {
		t.Fatal("a terminal provider was advertised on a connection that did not negotiate it")
	}
	if err := c.ValidateFor(LaunchFeature + "," + AgentsFeature + "," + TerminalProviderFeature); err != nil {
		t.Fatal(err)
	}
	if !SupportsTerminalProvider("a,"+TerminalProviderFeature) || SupportsTerminalProvider("a,"+ACPProviderFeature) {
		t.Fatal("feature token not recognised")
	}
	c.Launch = false
	if c.Validate() == nil {
		t.Fatal("a terminal provider was accepted without launch")
	}
}

// An older connector may still report a tool reet has retired. Its capability
// record must keep validating; the tool is simply never offered or launched.
func TestRetiredToolsAreToleratedInAToolsList(t *testing.T) {
	if !RetiredTool("gemini") {
		t.Fatal("gemini is not retired")
	}
	for _, id := range []string{"claude", "antigravity", "copilot", "", "vim"} {
		if RetiredTool(id) {
			t.Fatalf("%q reported as retired", id)
		}
	}
	if got := RetiredTools(); !reflect.DeepEqual(got, []string{"gemini"}) {
		t.Fatalf("retired tools: %v", got)
	}
	c := Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "dev", TerminalEnabled: true, TerminalControl: true, Launch: true, Tools: []string{"claude", "gemini"}, Readiness: Ready}
	for _, features := range []string{LaunchFeature, LaunchFeature + "," + AgentsFeature} {
		if err := c.ValidateFor(features); err != nil {
			t.Fatalf("features %q: %v", features, err)
		}
	}
}

// A retired tool is not a launchable agent in any generation of the protocol.
func TestRetiredToolCannotBeLaunched(t *testing.T) {
	if ValidTool("gemini") || ValidToolV2("gemini") || ToolTakesModel("gemini") {
		t.Fatal("gemini is still a launchable agent")
	}
	for _, structured := range []bool{false, true} {
		if (Create{Title: "A", Cols: 80, Rows: 24, Tool: "gemini", Structured: structured}).Validate() == nil {
			t.Fatalf("a create naming gemini was accepted (structured=%v)", structured)
		}
	}
}
