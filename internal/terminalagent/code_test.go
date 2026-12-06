//go:build linux || darwin

package terminalagent

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func TestLaunchUnavailableIsLaunchFailed(t *testing.T) {
	if code(fmt.Errorf("folder: %w", terminalhost.ErrLaunchUnavailable)) != terminalproto.LaunchFailed {
		t.Fatal("a refused launch must be launch_failed")
	}
	if code(terminalhost.ErrSessionCapacity) != terminalproto.Capacity || code(terminalhost.ErrNotRunning) != terminalproto.Unavailable {
		t.Fatal("other mappings changed")
	}
}

func TestLaunchFieldsRequireNegotiatedFeature(t *testing.T) {
	// The manager cannot start here, so anything that passes the launch guard
	// is answered Unavailable; the guard itself answers launch_failed.
	for _, tc := range []struct {
		features string
		in       terminalproto.Create
		want     terminalproto.ResultCode
	}{
		{"", terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "claude"}, terminalproto.LaunchFailed},
		{terminalproto.CommandHistoryFeature, terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "claude"}, terminalproto.LaunchFailed},
		{terminalproto.LaunchFeature, terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "claude"}, terminalproto.Unavailable},
		{terminalproto.LaunchFeature + "," + terminalproto.AgentsFeature, terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "antigravity"}, terminalproto.LaunchOptionUnsupported},
		{terminalproto.LaunchFeature + "," + terminalproto.AgentsFeature + "," + terminalproto.AntigravityFeature + "," + terminalproto.ACPFeature, terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "antigravity", Structured: true, Trust: true}, terminalproto.LaunchOptionUnsupported},
		{terminalproto.LaunchFeature + "," + terminalproto.AgentsFeature + "," + terminalproto.AntigravityFeature, terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "antigravity"}, terminalproto.Unavailable},
		{terminalproto.LaunchFeature + "," + terminalproto.AgentsFeature, terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "copilot"}, terminalproto.LaunchOptionUnsupported},
		{terminalproto.LaunchFeature + "," + terminalproto.AgentsFeature + "," + terminalproto.AntigravityFeature, terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "copilot"}, terminalproto.LaunchOptionUnsupported},
		{terminalproto.LaunchFeature + "," + terminalproto.AgentsFeature + "," + terminalproto.CopilotFeature, terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "copilot"}, terminalproto.Unavailable},
		{terminalproto.LaunchFeature + "," + terminalproto.AgentsFeature, terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "claude", Effort: "max"}, terminalproto.LaunchOptionUnsupported},
		{terminalproto.LaunchFeature + "," + terminalproto.AgentsFeature + "," + terminalproto.EffortLevelsFeature, terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "claude", Effort: "max"}, terminalproto.Unavailable},
		{terminalproto.LaunchFeature + "," + terminalproto.AgentsFeature, terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "claude", Effort: "high"}, terminalproto.Unavailable},
		// A terminal launch takes a source only under terminal-provider-v1; a chat's acp-provider-v1 does not count for it.
		{terminalproto.LaunchFeature + "," + terminalproto.AgentsFeature, terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "cline", Provider: "cline-pass"}, terminalproto.LaunchOptionUnsupported},
		{terminalproto.LaunchFeature + "," + terminalproto.AgentsFeature + "," + terminalproto.ACPProviderFeature, terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "cline", Provider: "cline-pass"}, terminalproto.LaunchOptionUnsupported},
		{terminalproto.LaunchFeature + "," + terminalproto.AgentsFeature + "," + terminalproto.TerminalProviderFeature, terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "cline", Provider: "cline-pass"}, terminalproto.Unavailable},
		{terminalproto.LaunchFeature + "," + terminalproto.AgentsFeature + "," + terminalproto.TerminalProviderFeature, terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "cline", Structured: true, Trust: true, Provider: "cline-pass"}, terminalproto.LaunchOptionUnsupported},
		{"", terminalproto.Create{Title: "a", Cols: 80, Rows: 24}, terminalproto.Unavailable},
	} {
		var got terminalproto.Message
		send := func(_ context.Context, m terminalproto.Message) error { got = m; return nil }
		headers := http.Header{}
		if tc.features != "" {
			headers.Set(terminalproto.FeatureHeader, tc.features)
		}
		handle, cleanup := Factory(terminalhost.ManagerOptions{})(t.Context(), http.DefaultClient, headers, 1, send)
		in := tc.in
		if err := handle(t.Context(), terminalproto.Message{Version: 1, Generation: 1, RequestID: "r", SessionID: "s", Body: &in}); err != nil {
			t.Fatal(err)
		}
		cleanup()
		if r, ok := got.Body.(terminalproto.Result); !ok || r.Code != tc.want {
			t.Fatal(tc.features, tc.in.Tool, got.Body)
		}
	}
}

func TestWorktreeRefusalKeepsItsReason(t *testing.T) {
	err := fmt.Errorf("create: %w", &terminalhost.WorktreeError{Reason: terminalproto.WorktreeRepoBusy, Detail: "MERGE_HEAD is present"})
	if code(err) != terminalproto.WorktreeRefused {
		t.Fatal("a refused worktree must be worktree_refused", code(err))
	}
	if r := result(err); r != (terminalproto.Result{Code: terminalproto.WorktreeRefused, Reason: terminalproto.WorktreeRepoBusy, Detail: "MERGE_HEAD is present"}) {
		t.Fatal(r)
	}
	if r := result(terminalhost.ErrSessionCapacity); r != (terminalproto.Result{Code: terminalproto.Capacity}) {
		t.Fatal("other results gained fields", r)
	}
	if r := result(fmt.Errorf("x: %w", terminalhost.ErrLaunchUnavailable)); r != (terminalproto.Result{Code: terminalproto.LaunchFailed}) {
		t.Fatal(r)
	}
}

func TestWorktreeRequiresNegotiatedFeature(t *testing.T) {
	in := terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "claude", Worktree: "0123456789abcdef", Project: "p"}
	for _, tc := range []struct {
		features string
		want     terminalproto.ResultCode
	}{
		{"", terminalproto.LaunchFailed},
		{terminalproto.LaunchFeature, terminalproto.LaunchFailed},
		{terminalproto.WorktreeFeature, terminalproto.LaunchFailed},
		{terminalproto.LaunchFeature + "," + terminalproto.WorktreeFeature, terminalproto.Unavailable},
	} {
		var got terminalproto.Message
		send := func(_ context.Context, m terminalproto.Message) error { got = m; return nil }
		headers := http.Header{}
		if tc.features != "" {
			headers.Set(terminalproto.FeatureHeader, tc.features)
		}
		handle, cleanup := Factory(terminalhost.ManagerOptions{})(t.Context(), http.DefaultClient, headers, 1, send)
		body := in
		if err := handle(t.Context(), terminalproto.Message{Version: 1, Generation: 1, RequestID: "r", SessionID: "s", Body: &body}); err != nil {
			t.Fatal(err)
		}
		cleanup()
		if r, ok := got.Body.(terminalproto.Result); !ok || r.Code != tc.want {
			t.Fatal(tc.features, got.Body)
		}
	}
}

// A create that names a provider is served only on a generation that negotiated
// acp-provider-v1; an older controller never sends the field.
func TestCreateWithProviderNeedsTheNegotiatedFeature(t *testing.T) {
	base := terminalproto.LaunchFeature + "," + terminalproto.AgentsFeature + "," + terminalproto.ACPFeature + "," + terminalproto.ACPLiveControlsFeature
	for _, tc := range []struct {
		features string
		refused  bool
	}{
		{base, true},
		{base + "," + terminalproto.ACPProviderFeature, false},
	} {
		var mu sync.Mutex
		var got terminalproto.Message
		send := func(_ context.Context, m terminalproto.Message) error {
			mu.Lock()
			defer mu.Unlock()
			got = m
			return nil
		}
		headers := http.Header{}
		headers.Set(terminalproto.FeatureHeader, tc.features)
		handle, cleanup := Factory(terminalhost.ManagerOptions{})(t.Context(), http.DefaultClient, headers, 1, send)
		in := terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "cline", Structured: true, Provider: "cline-pass"}
		if err := handle(t.Context(), terminalproto.Message{Version: 1, Generation: 1, RequestID: "r", SessionID: "s", Body: &in}); err != nil {
			t.Fatal(err)
		}
		cleanup()
		mu.Lock()
		body := got.Body
		mu.Unlock()
		r, ok := body.(terminalproto.Result)
		if refused := ok && r.Code == terminalproto.LaunchOptionUnsupported; refused != tc.refused {
			t.Fatalf("features %q: refused=%v body=%+v", tc.features, refused, body)
		}
	}
}

// A create that carries reet's own MCP server is served only on a generation
// that negotiated session-mcp; an older controller never sends the field.
func TestCreateWithReetsMCPServerNeedsTheNegotiatedFeature(t *testing.T) {
	base := terminalproto.LaunchFeature + "," + terminalproto.AgentsFeature + "," + terminalproto.ACPFeature
	for _, tc := range []struct {
		features string
		refused  bool
	}{
		{base, true},
		{base + "," + terminalproto.SessionMCPFeature, false},
	} {
		var mu sync.Mutex
		var got terminalproto.Message
		send := func(_ context.Context, m terminalproto.Message) error {
			mu.Lock()
			defer mu.Unlock()
			got = m
			return nil
		}
		headers := http.Header{}
		headers.Set(terminalproto.FeatureHeader, tc.features)
		handle, cleanup := Factory(terminalhost.ManagerOptions{})(t.Context(), http.DefaultClient, headers, 1, send)
		in := terminalproto.Create{Title: "a", Cols: 80, Rows: 24, Tool: "opencode", Structured: true, MCP: &terminalproto.SessionMCP{URL: "https://reet.example/mcp", Token: "reet_mcp_" + strings.Repeat("a", 43)}}
		if err := handle(t.Context(), terminalproto.Message{Version: 1, Generation: 1, RequestID: "r", SessionID: "s", Body: &in}); err != nil {
			t.Fatal(err)
		}
		cleanup()
		mu.Lock()
		body := got.Body
		mu.Unlock()
		r, ok := body.(terminalproto.Result)
		if refused := ok && r.Code == terminalproto.LaunchOptionUnsupported; refused != tc.refused {
			t.Fatalf("features %q: refused=%v body=%+v", tc.features, refused, body)
		}
	}
}

// A chat sub-feature without acp-v1 is an inconsistent header; the handler must
// not assume a live chat the peer never negotiated.
func TestChatSubFeaturesRequireACP(t *testing.T) {
	for _, tc := range []struct {
		name     string
		features string
		body     terminalproto.Body
	}{
		{"model", terminalproto.ACPModelFeature, &terminalproto.ACPModel{Model: "anthropic/claude-sonnet-4-5"}},
		{"control", terminalproto.ACPLiveControlsFeature, &terminalproto.ACPControl{}},
		{"preview", terminalproto.ACPPreviewsFeature, &terminalproto.ACPPreview{}},
		{"approval", terminalproto.ACPApprovalFeature, &terminalproto.ACPMode{}},
		{"reattach", terminalproto.ChatReattachFeature, &terminalproto.ChatReattach{Tool: "opencode", Dir: "/tmp", ACPSessionID: "ses_0123456789abcdef0123456789abcdef", Title: "Chat"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			headers := http.Header{}
			headers.Set(terminalproto.FeatureHeader, tc.features)
			handle, cleanup := Factory(terminalhost.ManagerOptions{})(t.Context(), http.DefaultClient, headers, 1, func(context.Context, terminalproto.Message) error { return nil })
			defer cleanup()
			msg := terminalproto.Message{Version: terminalproto.Version, Generation: 1, RequestID: "request-0123456789", SessionID: "session-0123456789", Body: tc.body}
			if err := handle(t.Context(), msg); !errors.Is(err, terminalproto.ErrInvalid) {
				t.Fatalf("features %q: error = %v", tc.features, err)
			}
		})
	}
}

// Command history is a negotiated message: without command-history-v1 it is a
// protocol error, not a switched-off terminal.
func TestCommandHistoryNeedsItsFeature(t *testing.T) {
	handle, cleanup := Factory(terminalhost.ManagerOptions{})(t.Context(), http.DefaultClient, http.Header{}, 1, func(context.Context, terminalproto.Message) error { return nil })
	defer cleanup()
	msg := terminalproto.Message{Version: terminalproto.Version, Generation: 1, RequestID: "request-0123456789", SessionID: "session-0123456789",
		Body: &terminalproto.CommandHistory{StreamToken: "stream-0123456789"}}
	if err := handle(t.Context(), msg); !errors.Is(err, terminalproto.ErrInvalid) {
		t.Fatalf("error = %v", err)
	}
}
