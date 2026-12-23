package api

import (
	"fmt"
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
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
	f.peers[f.agent].Close()
	refuses("an offline machine", f.agent, nil, 503,
		`{"error":"terminal machine is reconnecting; retry after it reconnects"}`)
	if sent := f.sentRequests(); len(sent) != before {
		t.Errorf("a refused start reached the machine: %+v", sent[before:])
	}
}
