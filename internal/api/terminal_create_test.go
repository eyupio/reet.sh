package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// What the create route refuses, whole: the server's own start answers in these same words.
func TestTheCreateRouteKeepsItsRefusals(t *testing.T) {
	f, vm, _, _ := destroyedVM(t)
	browser := &launchAPI{srv: f.srv, cookie: f.cookie}
	project := func(host, dir string) map[string]string {
		p, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: host, Dir: dir})
		if err != nil {
			t.Fatal(err)
		}
		return map[string]string{"projectId": p.ID}
	}
	var five []map[string]string
	for i := range 5 {
		five = append(five, project(f.agent, fmt.Sprintf("/home/tester/lib-%d", i)))
	}
	before := len(f.sentRequests())
	refuses := func(name, agent string, extra map[string]any, status int, body string) {
		t.Helper()
		ask := map[string]any{"tool": "claude", "dir": "/home/tester/site", "prompt": launchTestPrompt}
		for k, v := range extra {
			ask[k] = v
		}
		if code, _, raw := browser.create(t, launchBody(agent, terminalbroker.ID(), ask)); code != status || raw != body {
			t.Errorf("%s: %d %s\nwant %d %s", name, code, raw, status, body)
		}
	}
	refuses("an invalid desk pane", f.agent, map[string]any{"deskPane": "no pane"}, 400,
		`{"code":"desk_invalid","error":"That desk pane can't be used.","field":"deskPane","message":"That desk pane can't be used."}`)
	refuses("an unknown project", f.agent, map[string]any{"projectId": "nope"}, 404,
		`{"code":"project_not_found","error":"That project isn't on this account.","field":"projectId","message":"That project isn't on this account."}`)
	refuses("a linked project on another machine", f.agent, map[string]any{"with": []map[string]string{project("server", "/srv/other")}}, 422,
		`{"code":"project_machine_mismatch","error":"That project is on another machine. Add only projects on the machine the session starts on.","field":"with","message":"That project is on another machine. Add only projects on the machine the session starts on."}`)
	refuses("five linked projects", f.agent, map[string]any{"with": five}, 422,
		`{"code":"with_invalid","error":"Those projects can't be started together: at most 4 more, each a different folder, labelled change or reference.","field":"with","message":"Those projects can't be started together: at most 4 more, each a different folder, labelled change or reference."}`)
	refuses("a destroyed VM", vm.ID, nil, 409,
		`{"code":"vm_destroyed","error":"vm-1.studio was destroyed, so nothing can start on it. What its sessions said is still here to read.","field":"agentId","message":"vm-1.studio was destroyed, so nothing can start on it. What its sessions said is still here to read."}`)
	refuses("YOLO switched off", f.agent, map[string]any{"yolo": true}, 403,
		`{"code":"yolo_not_allowed","error":"An owner or admin can allow YOLO for this account in Settings.","message":"An owner or admin can allow YOLO for this account in Settings."}`)
	refuses("an agent not installed", f.agent, map[string]any{"tool": "codex"}, 422,
		`{"code":"tool_not_installed","error":"That agent isn't installed on that machine.","field":"tool","message":"That agent isn't installed on that machine."}`)
	refuses("a chat with an agent not installed", f.agent, map[string]any{"tool": "opencode", "structured": true}, 422,
		`{"code":"tool_not_installed","error":"That agent isn't installed on that machine.","field":"tool","message":"That agent isn't installed on that machine."}`)
	f.peers[f.agent].Close()
	refuses("an offline machine", f.agent, nil, 503,
		`{"error":"terminal machine is reconnecting; retry after it reconnects"}`)
	if sent := f.sentRequests(); len(sent) != before {
		t.Errorf("a refused start reached the machine: %+v", sent[before:])
	}
}

// A failure read back as data is what the create route answers for it. The codes are written out, so that an error
// the route stopped naming does not pass as the general answer on both sides.
func TestAFailureReadsAsTheCreateRouteSaysIt(t *testing.T) {
	f := launchAPIFixture(t, launchCaps("claude"))
	for _, tc := range []struct {
		err  error
		tool string
		want createFailure // its sentence is the route's own, unless written here
	}{
		{&projectRefusal{409, "vm_not_started", "agentId", "studio is busy.", ""}, "claude", createFailure{"vm_not_started", "agentId", "studio is busy.", ""}},
		{terminalbroker.ErrLocked, "claude", createFailure{Code: "machine_locked"}},
		{&terminalbroker.ACPTrustError{Detail: "plugins/a.js"}, "opencode", createFailure{"acp_trust_required", "", "This folder has OpenCode plugins. Start only in a folder you trust.", "plugins/a.js"}},
		{&terminalbroker.ACPTrustError{Detail: "hooks.json"}, "antigravity", createFailure{"acp_trust_required", "", "AGY workspace hooks and customizations may run. Start only in a folder you trust.", "hooks.json"}},
		{&terminalbroker.ACPUnavailableError{Detail: "Sign in to Claude there."}, "claude", createFailure{"acp_unavailable", "", "Sign in to Claude there.", "Sign in to Claude there."}},
		{store.ErrFolderProjectNotFound, "claude", createFailure{Code: "project_not_found", Field: "projectId"}},
		{store.ErrProjectMachineMismatch, "claude", createFailure{Code: "project_machine_mismatch", Field: "projectId"}},
		{errProjectRemoving, "claude", createFailure{Code: "project_removing", Field: "projectId"}},
		{store.ErrProjectFolderMismatch, "claude", createFailure{Code: "project_folder_mismatch", Field: "dir"}},
		{terminalbroker.ErrResumeUnsupported, "claude", createFailure{Code: "resume_unsupported"}},
		{terminalbroker.ErrLaunchOptionUnsupported, "claude", createFailure{Code: "launch_option_unsupported"}},
		{terminalbroker.ErrLaunchOptionNeedsReet, "claude", createFailure{Code: "launch_option_needs_update"}},
		{terminalbroker.ErrLaunchToolTooOld, "claude", createFailure{Code: "launch_tool_too_old"}},
		{terminalbroker.ErrNoChatForTool, "copilot", createFailure{Code: "no_chat_for_tool"}},
		{terminalbroker.ErrToolUnavailable, "pi", createFailure{Code: "tool_unavailable", Field: "tool"}},
		{terminalbroker.ErrToolNotInstalled, "codex", createFailure{Code: "tool_not_installed", Field: "tool"}},
		{terminalbroker.ErrYoloNotAllowed, "claude", createFailure{Code: "yolo_not_allowed"}},
		{terminalbroker.ErrYoloRefused, "claude", createFailure{Code: "yolo_refused"}},
		{terminalbroker.ErrPromptUnsupported, "claude", createFailure{Code: "prompt_unsupported", Field: "prompt"}},
		{terminalbroker.ErrACPWorktreeUnsupported, "claude", createFailure{Code: "acp_worktree_unsupported"}},
		{terminalbroker.ErrWorktreeUnsupported, "claude", createFailure{Code: "worktree_unsupported"}},
		{terminalbroker.ErrWorktreeRefused, "claude", createFailure{Code: "worktree_refused"}},
		{&terminalbroker.WorktreeError{Reason: terminalproto.WorktreeBaseMissing}, "claude", createFailure{Code: "base_missing", Field: "base"}},
		{&terminalbroker.WorktreeError{Reason: terminalproto.WorktreeGitFailed, Detail: "fatal: no space"}, "claude", createFailure{Code: "git_failed", Detail: "fatal: no space"}},
		{terminalbroker.ErrWorktreeMismatch, "claude", createFailure{Code: "worktree_mismatch"}},
		{terminalbroker.ErrLaunchUnsupported, "claude", createFailure{Code: "launch_unsupported"}},
		{terminalbroker.ErrLaunchFailed, "codex", createFailure{Code: "tool_not_installed", Field: "tool"}},
		{terminalbroker.ErrLaunchFailed, "claude", createFailure{Code: "folder_unavailable", Field: "dir"}},
		{terminalbroker.ErrWithUnsupported, "claude", createFailure{Code: "with_unsupported"}},
		{terminalbroker.ErrShellDirUnsupported, "", createFailure{Code: "shell_dir_unsupported"}},
		{terminalbroker.ErrACPHistoryUnsupported, "claude", createFailure{Code: "acp_history_unsupported"}},
		{terminalbroker.ErrACPResumeNotFound, "claude", createFailure{Code: "acp_resume_not_found"}},
		{terminalbroker.ErrChatOff, "claude", createFailure{Code: "chat_off"}},
		{terminalbroker.ErrACPUnsupported, "claude", createFailure{Code: "acp_unavailable"}},
		{terminalbroker.ErrACPUnsupported, "opencode", createFailure{Code: "tool_not_installed", Field: "tool"}},
		{&terminalbroker.ACPVersionError{Detail: "Claude Code 2 or newer is needed."}, "claude", createFailure{Code: "acp_version", Sentence: "Claude Code 2 or newer is needed."}},
		// The terminal routes' own answers carry a sentence and no code.
		{terminalbroker.ErrOffline, "claude", createFailure{Sentence: "terminal machine is reconnecting; retry after it reconnects"}},
		{store.ErrTerminalCapacity, "claude", createFailure{Sentence: "terminal session limit reached"}},
		{terminalbroker.ErrConflict, "claude", createFailure{Sentence: "terminal operation conflicts with current state"}},
		{terminalproto.ErrInvalid, "claude", createFailure{Sentence: "invalid terminal request"}},
		{store.ErrRemoteNotFound, "claude", createFailure{Sentence: "terminal access denied"}},
	} {
		w := httptest.NewRecorder()
		f.srv.s.terminalCreateError(w, tc.err, f.uid, f.agent.ID, tc.tool)
		body := map[string]string{}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body["error"] == "" {
			t.Fatal(tc.err, w.Body.String(), err)
		}
		if tc.want.Sentence == "" {
			tc.want.Sentence = body["error"]
		}
		if route := (createFailure{body["code"], body["field"], body["error"], body["detail"]}); route != tc.want {
			t.Errorf("%v: the route says %+v, want %+v", tc.err, route, tc.want)
		}
		if got := f.srv.s.createFailureOf(tc.err, f.uid, f.agent.ID, tc.tool); got != tc.want {
			t.Errorf("%v reads as %+v, want %+v", tc.err, got, tc.want)
		}
	}
}

// A reet from before launch-v1 names none of its agents, so it is the one to update.
func TestAChatOnAnOldMachineAsksForAnUpdate(t *testing.T) {
	f := launchAPIFixture(t, launchCaps())
	if got := f.srv.s.createFailureOf(terminalbroker.ErrACPUnsupported, f.uid, f.agent.ID, "opencode"); got.Code != "acp_unavailable" {
		t.Errorf("reads as %+v", got)
	}
}

// Images join the opening prompt once the session is named, so a session is called what was typed. Resolving asks no
// machine: this one is not connected.
func TestImagesJoinTheOpeningPromptAfterTheTitle(t *testing.T) {
	f := launchAPIFixture(t, launchCaps("claude"))
	f.peer.Close()
	images := []string{"/home/tester/.reet/uploads/one.png", "/home/tester/.reet/uploads/two.png"}
	in := terminalLaunch{AgentID: f.agent.ID, RequestID: terminalbroker.ID(), Cols: 80, Rows: 24, Tool: "claude", Dir: "/home/tester/site", Prompt: launchTestPrompt}
	typed, err := f.srv.s.resolveLaunch(f.uid, in)
	if err != nil {
		t.Fatal(err)
	}
	in.images = images
	got, err := f.srv.s.resolveLaunch(f.uid, in)
	if err != nil || got.Prompt != launchTestPrompt+"\n\nImages: "+images[0]+" "+images[1] {
		t.Fatalf("%q %v", got.Prompt, err)
	}
	if got.Title == "" || got.Title != typed.Title || got.TitleOrigin != terminalproto.TitlePrompt {
		t.Fatalf("called %q (%s), want %q", got.Title, got.TitleOrigin, typed.Title)
	}

	in.Prompt = strings.Repeat("a ", terminalproto.MaxPromptBytes/2)
	_, err = f.srv.s.createFromLaunch(t.Context(), f.uid, in)
	var refused *projectRefusal
	if !errors.As(err, &refused) || *refused != (projectRefusal{422, "prompt_too_long", "prompt", "The image paths push the opening prompt past 8,000 bytes. Shorten the prompt or remove an image.", ""}) {
		t.Fatalf("a prompt the images push over the limit: %v", err)
	}
	if len(f.sent()) != 0 {
		t.Fatal("the machine was asked", f.sent())
	}
}

// A start is read without the status of the create route's answer, so what that route leaves to its status is said to a
// person here. All else is said as the route says it.
func TestWhatAStartFailsWithIsSaidToAPerson(t *testing.T) {
	f := launchAPIFixture(t, launchCaps())
	for _, tc := range []struct {
		err  error
		want createFailure
	}{
		{terminalbroker.ErrOffline, createFailure{Code: "machine_unavailable", Sentence: "That machine is reconnecting. Try again in a moment."}},
		{terminalbroker.ErrMachineTimeout, createFailure{Code: "machine_unavailable", Sentence: "That machine is reconnecting. Try again in a moment."}},
		{store.ErrTerminalCapacity, createFailure{Code: "session_limit", Sentence: "That machine is at its limit of live terminals and chats. End one and try again."}},
		{store.ErrTerminalConflict, createFailure{Code: "request_changed", Sentence: "That request changed. Start it again."}},
		{terminalbroker.ErrNoRoom, createFailure{Code: "machine_unavailable", Sentence: "That machine is reconnecting. Try again in a moment."}},
		{terminalbroker.ErrConflict, createFailure{Code: "request_changed", Sentence: "That request changed. Start it again."}},
		{store.ErrRemoteNotFound, createFailure{Code: "unknown_machine", Sentence: "That machine isn't enrolled on this account."}},
		{uploadFailure{terminalbroker.ErrDenied}, createFailure{Code: "machine_refused", Sentence: "That machine refused to start the agent. Check the machine, then try again."}},
		{terminalproto.ErrInvalid, createFailure{Code: "invalid_launch", Sentence: "reet couldn't send that start request. Check the Project's settings and try again."}},
		{terminalbroker.ErrYoloRefused, createFailure{Code: "yolo_refused", Sentence: "That machine doesn't accept YOLO sessions."}},
	} {
		if got := f.srv.s.startFailureOf(tc.err, f.uid, &terminalLaunch{AgentID: f.agent.ID, RequestID: terminalbroker.ID(), Tool: "claude"}); got != tc.want {
			t.Errorf("%v: %+v, want %+v", tc.err, got, tc.want)
		}
	}
}
