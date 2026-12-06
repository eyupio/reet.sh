package terminalproto

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestSessionMCPRidesOnlyOnAChatAndNeverPrintsItsToken(t *testing.T) {
	token := "reet_mcp_" + strings.Repeat("Q", 43)
	good := SessionMCP{URL: "https://reet.example/mcp", Token: token}
	chat := Create{Title: "a", Cols: 80, Rows: 24, Tool: "opencode", Structured: true, MCP: &good}
	if err := chat.Validate(); err != nil {
		t.Fatal(err)
	}
	terminal := chat
	terminal.Structured = false
	if terminal.Validate() == nil {
		t.Fatal("a terminal create carried an MCP server")
	}
	for _, bad := range []SessionMCP{
		{URL: "ftp://reet.example/mcp", Token: token},
		{URL: "https://user:pw@reet.example/mcp", Token: token},
		{URL: "https://reet.example/other", Token: token},
		{URL: "https://reet.example/mcp?x=1", Token: token},
		{URL: "https://reet.example/mcp", Token: "reet_api_" + strings.Repeat("Q", 43)},
		{URL: "https://reet.example/mcp", Token: "reet_mcp_short"},
		{URL: "https://reet.example/mcp", Token: "reet_mcp_" + strings.Repeat("Q", 40) + " \n"},
	} {
		c := chat
		c.MCP = &bad
		if c.Validate() == nil {
			t.Fatalf("accepted %v", bad)
		}
	}
	for _, format := range []string{"%v", "%+v", "%#v", "%s"} {
		if printed := fmt.Sprintf(format, chat); strings.Contains(printed, token) {
			t.Fatalf("%s printed the token: %s", format, printed)
		}
	}
	raw, err := json.Marshal(chat)
	if err != nil || !strings.Contains(string(raw), `"mcp":{"url":"https://reet.example/mcp","token":"`+token+`"}`) {
		t.Fatalf("wire: %s %v", raw, err)
	}
	if plain, _ := json.Marshal(Create{Title: "a", Cols: 80, Rows: 24}); strings.Contains(string(plain), "mcp") {
		t.Fatalf("an empty server is on the wire: %s", plain)
	}
}

func TestSessionMCPCapabilityNeedsItsFeatureAndChats(t *testing.T) {
	caps := Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "u", TerminalEnabled: true, TerminalControl: true, HealthEnabled: true, Readiness: Ready, ACP: true, SessionMCP: true}
	if err := caps.ValidateFor(ACPFeature + "," + SessionMCPFeature); err != nil {
		t.Fatal(err)
	}
	if caps.ValidateFor(ACPFeature) == nil {
		t.Fatal("session-mcp was claimed without being negotiated")
	}
	caps.ACP = false
	if caps.ValidateFor(SessionMCPFeature) == nil {
		t.Fatal("session-mcp was claimed without chats")
	}
	if !SupportsSessionMCP(ACPFeature+","+SessionMCPFeature) || SupportsSessionMCP(ACPFeature) {
		t.Fatal("session-mcp was not read from the feature list")
	}
}
