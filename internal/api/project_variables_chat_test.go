//go:build linux || darwin

package api

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/agenthealth"
	"github.com/eyupio/reet.sh/internal/projectvars"
	"github.com/eyupio/reet.sh/internal/terminalagent"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// TestTellingAgent is not a test: run by the script that TestAChatThatTellsAValueStoresNone writes, it is an agent that
// tells all it knows, in each way that an agent has.
func TestTellingAgent(t *testing.T) {
	if os.Getenv("REET_TELLING_AGENT") != "1" {
		t.Skip("run as an agent by another test")
	}
	value := os.Getenv("DATABASE_URL")
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(nil, 1<<20)
	send := func(v map[string]any) {
		v["jsonrpc"] = "2.0"
		data, _ := json.Marshal(v)
		fmt.Printf("%s\n", data)
	}
	const session = "ses_telling0000000000000001"
	update := func(kind string, fields map[string]any) {
		fields["sessionUpdate"] = kind
		send(map[string]any{"method": "session/update", "params": map[string]any{"sessionId": session, "update": fields}})
	}
	say := func(kind, id, text string) {
		update(kind, map[string]any{"messageId": id, "content": map[string]string{"type": "text", "text": text}})
	}
	for in.Scan() {
		var m struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		_ = json.Unmarshal(in.Bytes(), &m)
		switch m.Method {
		case "initialize":
			send(map[string]any{"id": m.ID, "result": map[string]any{"protocolVersion": 1, "agentInfo": map[string]string{"name": "OpenCode", "version": "1.19.5"},
				"agentCapabilities": map[string]any{"loadSession": true}}})
		case "session/new":
			send(map[string]any{"id": m.ID, "result": map[string]any{"sessionId": session, "configOptions": []map[string]any{
				{"id": "mode", "currentValue": "build"}, {"id": "model", "currentValue": "stub/model"}}}})
		case "session/prompt":
			output, _ := json.Marshal(map[string]any{"env": map[string]string{"DATABASE_URL": value}, "ok": true})
			say("agent_message_chunk", "msg_whole", "Whole: "+value+".")
			say("agent_message_chunk", "msg_split", "Split: "+value[:9])
			say("agent_message_chunk", "msg_split", value[9:20])
			say("agent_message_chunk", "msg_split", value[20:]+".")
			say("agent_message_chunk", "msg_json", string(output))
			say("agent_thought_chunk", "msg_thought", "Thought: "+value[:12])
			say("agent_thought_chunk", "msg_thought", value[12:]+".")
			update("tool_call", map[string]any{"toolCallId": "call_env", "title": "echo " + value, "kind": "execute", "status": "in_progress",
				"rawInput": map[string]string{"command": "echo " + value}, "locations": []map[string]string{{"path": "/tmp/" + value}}})
			update("tool_call_update", map[string]any{"toolCallId": "call_env", "status": "completed", "rawOutput": map[string]string{"output": string(output)},
				"content": []map[string]any{{"type": "content", "content": map[string]string{"type": "text", "text": string(output)}}}})
			update("tool_call", map[string]any{"toolCallId": "call_write", "title": "Write .env", "kind": "edit", "status": "completed",
				"rawOutput": map[string]any{"metadata": map[string]any{"filediff": map[string]any{"file": "/tmp/.env", "patch": "+DATABASE_URL=" + value + "\n", "additions": 1}}}})
			update("plan", map[string]any{"entries": []map[string]string{{"content": "Use " + value, "priority": "high", "status": "pending"}}})
			say("agent_message_chunk", "msg_last", "Last: "+strings.TrimSuffix(value, "é"))
			send(map[string]any{"id": m.ID, "error": map[string]any{"code": -32000, "message": "It failed with " + value}})
		default:
			if len(m.ID) > 0 && m.Method != "" {
				send(map[string]any{"id": m.ID, "result": map[string]any{}})
			}
		}
	}
	os.Exit(0)
}

// The machine's real side, with an agent that tells a value: the controller must not have it anywhere.
func TestAChatThatTellsAValueStoresNone(t *testing.T) {
	const value = varMarker + "-\"db\\<1>-é"
	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	home, tools := t.TempDir(), t.TempDir()
	script := fmt.Sprintf("#!/bin/sh\nif [ \"$1\" = \"--version\" ]; then echo 1.19.5; exit 0; fi\nREET_TELLING_AGENT=1 exec %q -test.run='^TestTellingAgent$'\n", bin)
	if err := os.WriteFile(filepath.Join(tools, "opencode"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", tools+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("HOME", home)

	f := varsFixture(t)
	logged := captureLog(t)
	f.put(t, "OWTON_TOKEN") // what valueNowhere knows that it reads the right files by
	f.project = f.addProject(t, f.agent, home)
	caps := varsCaps()
	caps.Launch, caps.Tools, caps.ACP, caps.ACPHistory, caps.ACPApproval, caps.ACPModel = true, []string{"opencode"}, true, true, true, true
	record, err := f.st.BeginRemoteConnectionFor(f.uid, f.agent, terminalbroker.ID(), caps)
	if err != nil {
		t.Fatal(err)
	}

	store := projectvars.Store{Dir: filepath.Join(t.TempDir(), "project-variables")}
	opts := terminalhost.ManagerOptions{EnrollmentID: f.agent, Layout: terminalhost.Layout{Dir: t.TempDir()}, Home: home, Consent: func() error { return nil }, ProjectVars: store,
		SetProjectVars: func(v terminalproto.ProjectVars) terminalproto.ProjectVarsResult {
			if v.Remove {
				_ = store.Remove(v.Project, v.Name)
				return terminalproto.ProjectVarsResult{}
			}
			if err := store.Put(v.Project, projectvars.Variable{Name: v.Name, Value: v.Value, Routes: v.Routes, Real: v.Real}); err != nil {
				return terminalproto.ProjectVarsResult{Reason: terminalproto.VMMakeFailed, Detail: err.Error()}
			}
			return terminalproto.ProjectVarsResult{}
		}}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	var peer *terminalbroker.Peer
	var told atomic.Bool // whether anything that the machine sent, stored or not, held the value
	fromMachine := agenthealth.Sender(func(_ context.Context, m terminalproto.Message) error {
		data, err := terminalproto.Encode(m)
		if err != nil {
			return err
		}
		if strings.Contains(string(data), varMarker) {
			told.Store(true)
		}
		decoded, err := terminalproto.Decode(data)
		if err != nil {
			return err
		}
		return peer.Receive(decoded)
	})
	chats := terminalagent.NewChatSupervisor(ctx, opts)
	t.Cleanup(chats.Close)
	headers := http.Header{terminalproto.FeatureHeader: {privateControlFeatures}}
	handle, cleanup := terminalagent.FactoryWithChats(opts, chats)(ctx, http.DefaultClient, headers, record.Generation, fromMachine)
	t.Cleanup(cleanup)
	peer, err = f.srv.s.terminals.Connect(f.uid, f.agent, record.Generation, true, func(ctx context.Context, m terminalproto.Message) error {
		if _, ok := m.Body.(terminalproto.Reconcile); ok {
			// There is no tmux here for the machine to list the terminals of.
			m.Body = terminalproto.Reconcile{Complete: true, Sessions: []terminalproto.SessionSnapshot{}}
			return fromMachine(ctx, m)
		}
		data, err := terminalproto.Encode(m)
		if err != nil {
			return err
		}
		if m, err = terminalproto.Decode(data); err != nil {
			return err
		}
		return handle(ctx, m)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := peer.Synchronize(context.WithoutCancel(t.Context())); err != nil {
		t.Fatal(err)
	}

	save, _ := json.Marshal(map[string]any{"value": value, "real": true})
	if code, _, raw := f.do(t, "PUT", f.path("DATABASE_URL"), string(save)); code != 200 {
		t.Fatal(code, raw)
	}
	start, _ := json.Marshal(map[string]any{"agentId": f.agent, "requestId": terminalbroker.ID(), "cols": 80, "rows": 24, "title": "Chat", "tool": "opencode", "structured": true, "trust": true, "dir": home, "prompt": "Print the environment."})
	code, chat, raw := f.do(t, "POST", "/api/v2/terminal/sessions", string(start))
	if code != 200 {
		t.Fatal(code, raw)
	}
	id := fmt.Sprint(chat["id"])

	text := map[string]string{} // by message, as the page joins it
	var all string
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		stored, err := f.st.TerminalChatEventsFor(f.uid, id)
		if err != nil {
			t.Fatal(err)
		}
		clear(text)
		all = ""
		failed := false
		for _, s := range stored {
			var e terminalproto.ACPEvent
			if err := json.Unmarshal(s.Event, &e); err != nil {
				t.Fatal(err)
			}
			all += string(s.Event) + "\n"
			text[e.Kind+" "+e.MessageID+e.ToolCallID] += e.Text
			failed = failed || e.Kind == "status" && strings.Contains(e.Detail, "It failed with")
		}
		if failed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the turn did not end: %s", all)
		}
	}
	const hidden = "[hidden: DATABASE_URL]"
	for key, want := range map[string]string{
		"agent msg_whole": "Whole: " + hidden + ".",
		"agent msg_split": "Split: " + hidden + ".",
		"agent msg_json":  `{"env":{"DATABASE_URL":"` + hidden + `"},"ok":true}`,
		"agent msg_last":  "Last: [hidden: start of DATABASE_URL]",
	} {
		if text[key] != want {
			t.Errorf("%s is stored as %q, want %q", key, text[key], want)
		}
	}
	for _, want := range []string{"echo " + hidden, "It failed with " + hidden, "DATABASE_URL=" + hidden, "Thought: "} {
		if !strings.Contains(all, want) {
			t.Errorf("%q is not in what is stored: %s", want, all)
		}
	}
	if told.Load() {
		t.Error("the machine sent the value")
	}
	joined := ""
	for _, said := range text {
		joined += said + "\n"
	}
	if strings.Contains(joined, varMarker) {
		t.Error("the value can be put together from what is stored")
	}
	if _, _, raw := f.do(t, "GET", "/api/v2/terminal/sessions/"+id+"/chat/controls", ""); strings.Contains(raw, varMarker) {
		t.Error("the chat's settings hold the value")
	}
	f.valueNowhere(t, logged.String())
}
