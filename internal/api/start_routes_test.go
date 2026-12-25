package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const startsPath = "/api/v2/terminal/starts"

// browser is the signed-in browser of the fixture's account.
func (f *browseAPI) browser() *launchAPI {
	return &launchAPI{srv: f.srv, st: f.st, uid: f.uid, cookie: f.cookie}
}

// quickLooks has the controller look at its clones, VMs and launches quickly.
func quickLooks(t *testing.T) {
	t.Helper()
	old := vmLookEvery
	vmLookEvery = 5 * time.Millisecond
	t.Cleanup(func() { vmLookEvery = old })
}

func takesYOLO(caps *terminalproto.Capabilities) { caps.AgentsV2, caps.Yolo = true, true }

func (f *launchAPI) allowYOLO(t *testing.T) {
	t.Helper()
	if err := f.st.SetSetting("terminal_allow_yolo", "1"); err != nil {
		t.Fatal(err)
	}
}

// startBegins posts a start that must be taken, and returns its request id.
func (f *launchAPI) startBegins(t *testing.T, agent string, extra map[string]any) string {
	t.Helper()
	id := cloneID()
	if code, out, raw := f.do(t, f.cookie, "POST", startsPath, launchBody(agent, id, extra)); code != http.StatusAccepted || out["requestId"] != id || out["state"] != "starting" {
		t.Fatalf("the start: %d %s", code, raw)
	}
	return id
}

// startEnds reads a start until it is no longer starting.
func (f *launchAPI) startEnds(t *testing.T, id string) startView {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		code, _, raw := f.do(t, f.cookie, "GET", startsPath+"/"+id, "")
		var view startView
		if err := json.Unmarshal([]byte(raw), &view); code != 200 || err != nil {
			t.Fatalf("the start: %d %s %v", code, raw, err)
		}
		if view.State != "starting" {
			return view
		}
		if time.Now().After(deadline) {
			t.Fatalf("the start never ended: %s", raw)
		}
	}
}

// listed is the account's starts as the session listing has them.
func (f *launchAPI) listed(t *testing.T) []startView {
	t.Helper()
	var all struct{ Starts []startView }
	if code, _, raw := f.do(t, f.cookie, "GET", "/api/v2/terminal/sessions", ""); code != 200 || json.Unmarshal([]byte(raw), &all) != nil {
		t.Fatalf("the listing: %d %s", code, raw)
	}
	return all.Starts
}

// Home and the bell show a start that failed until its person has seen that on its page, also when the page was open before.
func TestAFailedStartIsSeenOnceItsPageIsRead(t *testing.T) {
	f := serverStarts(t, vmCloneHost{})
	goOn := f.createsWait(t, refusesTheLaunch)
	b := f.browser()
	id := b.startBegins(t, f.agent, onStudio())
	f.waitCreates(t, 1)
	b.do(t, b.cookie, "GET", startsPath+"/"+id, "")
	goOn()
	f.srv.s.sessionStarts.active.Wait()
	for _, seen := range []bool{false, true} {
		if all := b.listed(t); len(all) != 1 || all[0].State != "failed" || all[0].Seen != seen {
			t.Errorf("listed as seen, want %v: %+v", seen, all)
		}
		b.do(t, b.cookie, "GET", startsPath+"/"+id, "")
	}
}

// stepsOf is each step and its state, with "timed" for a step whose beginning and end are known.
func stepsOf(view startView) string {
	var out []string
	for _, step := range view.Steps {
		said := step.Name + " " + step.State
		if step.Began != 0 && step.Ended != 0 {
			said += " timed"
		}
		out = append(out, said)
	}
	return strings.Join(out, ", ")
}

// A browser that leaves as soon as it is answered does not stop its start.
func TestABrowserStartOutlivesItsRequest(t *testing.T) {
	// studio holds its answer to the VM make until the test gives it.
	f := serverStarts(t, vmCloneHost{caps: vmReady, refuse: func(string) terminalproto.Body { return nil }})
	like, id := f.savedLike(t, "acme/site"), cloneID()
	ctx, leave := context.WithCancel(t.Context())
	code, out, raw := f.browser().doCtx(t, ctx, f.cookie, "POST", startsPath, launchBody("", id, map[string]any{
		"where": "vm", "projectId": like.ID, "tool": "opencode", "structured": true, "prompt": launchTestPrompt}))
	leave()
	if code != http.StatusAccepted || out["state"] != "starting" || out["launch"] != nil {
		t.Fatal(code, raw)
	}
	f.waitHeld(t, 1)
	guest := repoCloneCaps()
	chatting(&guest)
	vm := f.addVM(t, f.agent, f.vmAsked(t))
	f.connect(t, vm.ID, guest)
	f.release(t, terminalproto.VMMakeResult{})
	got := f.browser().startEnds(t, id)
	creates := f.createsSent()
	if got.State != "started" || len(creates) != 1 || creates[0].Prompt != launchTestPrompt {
		t.Fatalf("the start %+v, the creates %+v", got, creates)
	}
	if len(got.Steps) != 4 || strings.Count(stepsOf(got), " done") != 4 {
		t.Fatalf("its steps: %s", stepsOf(got))
	}
	made, err := f.st.FolderProjectFor(f.uid, got.ProjectID)
	if err != nil || made.Host != vm.ID || got.VM == nil || *got.VM != (startMachine{vm.ID, vm.Host}) || got.Machine != (startMachine{f.agent, "studio"}) {
		t.Fatalf("where it is: %+v, its project %+v %v", got, made, err)
	}
	if got.Session == nil || got.Session.AgentID != vm.ID || got.Session.Title != "Agent" || got.Title != "Agent" ||
		got.By != "browser" || got.Where != "vm" || got.From != "github" || got.Repo != "acme/site" || !got.Structured {
		t.Fatalf("the view: %+v", got)
	}
	if got.Launch == nil || got.Launch.Prompt != launchTestPrompt || got.Launch.ProjectID != like.ID {
		t.Fatalf("what it was asked with: %+v", got.Launch)
	}
}

func TestTheSameStartTwiceAtOnceMakesOneVM(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady})
	like, id := f.savedLike(t, "acme/site"), cloneID()
	body := launchBody(f.agent, id, map[string]any{"where": "vm", "projectId": like.ID, "tool": "opencode", "structured": true, "prompt": "Hi there"})
	var codes [2]int
	var views [2]map[string]any
	var both sync.WaitGroup
	for i := range codes {
		both.Go(func() { codes[i], views[i], _ = f.browser().do(t, f.cookie, "POST", startsPath, body) })
	}
	both.Wait()
	slices.Sort(codes[:])
	if codes != [2]int{200, 202} || views[0]["requestId"] != id || views[1]["requestId"] != id || views[0]["createdAt"] == nil || views[0]["createdAt"] != views[1]["createdAt"] {
		t.Fatalf("%v\n%v\n%v", codes, views[0], views[1])
	}
	if got := f.browser().startEnds(t, id); got.State != "started" {
		t.Fatalf("the start: %+v", got)
	}
	if makes, creates := f.vmMakesSent(), f.createsSent(); len(makes) != 1 || len(creates) != 1 {
		t.Fatalf("studio was asked for %d VMs and %d sessions", len(makes), len(creates))
	}
}

func TestABrowserStartCarriesWhatItsFormSent(t *testing.T) {
	started := func(t *testing.T, view startView) {
		t.Helper()
		if view.State != "started" || view.Session == nil {
			t.Fatalf("the start: %+v", view)
		}
	}
	t.Run("an agent in its terminal with YOLO in a VM", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: vmReady, guest: takesYOLO})
		b := f.browser()
		b.allowYOLO(t)
		// A folder and a worktree of the machine's mean nothing in the VM.
		id := b.startBegins(t, "", map[string]any{"where": "vm", "projectId": f.savedLike(t, "acme/site").ID, "dir": "/home/tester/site",
			"worktree": worktreeTestRun, "project": worktreeTestProject, "tool": "claude", "model": "sonnet", "base": "main", "yolo": true, "prompt": launchTestPrompt})
		view := b.startEnds(t, id)
		started(t, view)
		want := terminalproto.Create{Title: "Agent", TitleOrigin: terminalproto.TitleManual, Cols: 80, Rows: 24, Tool: "claude", Model: "sonnet", Yolo: true, Prompt: launchTestPrompt,
			Dir: browseTestHome + "/reet/repos/acme/site", Worktree: worktreeRunToken(id), Project: "site-2", Base: "main"} // the saved project is called site
		if creates := f.createsSent(); len(creates) != 1 || creates[0] != want {
			t.Fatalf("sent %+v\nwant %+v", creates, want)
		}
	})
	t.Run("chats on the machine", func(t *testing.T) {
		quickLooks(t)
		caps := clineProviderCaps(true)
		caps.Tools = append(caps.Tools, "opencode")
		*caps.ACPAgents = append(*caps.ACPAgents, terminalproto.ACPAgent{Tool: "opencode", Adapter: "opencode", State: "available", MinimumVersion: "1.19.5"})
		f := launchAPIFixture(t, caps)
		// No chat takes both a provider and an effort.
		for _, extra := range []map[string]any{
			{"tool": "cline", "provider": "cline-pass"},
			{"tool": "opencode", "effort": "medium", "trust": true},
		} {
			extra["where"], extra["structured"], extra["dir"], extra["prompt"] = "machine", true, "/tmp", "hello there"
			started(t, f.startEnds(t, f.startBegins(t, f.agent.ID, extra)))
		}
		want := terminalproto.Create{Title: "Agent", Cols: 80, Rows: 24, Structured: true, Dir: "/tmp", Prompt: "hello there"}
		cline, opencode := want, want
		cline.Tool, cline.Provider = "cline", "cline-pass"
		opencode.Tool, opencode.Effort, opencode.Trust = "opencode", "medium", true
		if sent := f.sent(); !reflect.DeepEqual(sent, []terminalproto.Create{cline, opencode}) {
			t.Fatalf("sent %+v", sent)
		}
	})
	t.Run("linked projects", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: func(caps *terminalproto.Capabilities) { caps.With = true }})
		lib, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent, Dir: "/home/tester/lib"})
		if err != nil {
			t.Fatal(err)
		}
		b := f.browser()
		started(t, b.startEnds(t, b.startBegins(t, f.agent, map[string]any{"where": "machine", "tool": "claude", "dir": "/home/tester/app",
			"with": []map[string]string{{"projectId": lib.ID, "label": "reference"}}})))
		if creates := f.createsSent(); len(creates) != 1 || creates[0].With != terminalproto.EncodeWith([]terminalproto.WithDir{{Dir: lib.Dir, Label: "reference"}}) {
			t.Fatalf("sent %+v", creates)
		}
	})
	t.Run("a plain shell in an empty VM", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: vmReady, guest: func(caps *terminalproto.Capabilities) { caps.ShellDir = true }})
		b := f.browser()
		view := b.startEnds(t, b.startBegins(t, f.agent, map[string]any{"where": "vm", "empty": true}))
		started(t, view)
		if creates := f.createsSent(); len(creates) != 1 || creates[0].Tool != "" || creates[0].Dir != terminalproto.VMGuestHome || creates[0].Worktree != "" {
			t.Fatalf("sent %+v", creates)
		}
		if got := stepsOf(view); !strings.HasPrefix(got, "machine done timed, shell done") || view.From != "" || view.Repo != "" {
			t.Fatalf("its steps: %s, the view %+v", got, view)
		}
	})
	t.Run("one of the person's own VMs", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{})
		vm := f.addVM(t, f.agent, "vm-1")
		f.connect(t, vm.ID, repoCloneCaps())
		b := f.browser()
		view := b.startEnds(t, b.startBegins(t, vm.ID, map[string]any{"where": "machine", "tool": "claude", "dir": "/home/tester/site"}))
		started(t, view)
		if creates := f.createsSent(); len(creates) != 1 || view.Session.AgentID != vm.ID || view.Machine != (startMachine{vm.ID, vm.Host}) || view.VM != nil || len(f.vmMakesSent()) != 0 {
			t.Fatalf("the start %+v, sent %+v", view, f.sentRequests())
		}
	})
	t.Run("a repository on the machine itself", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: func(caps *terminalproto.Capabilities) { caps.RepoClone = true }})
		b := f.browser()
		view := b.startEnds(t, b.startBegins(t, f.agent, map[string]any{"where": "machine", "repo": "https://github.com/acme/site", "tool": "claude"}))
		started(t, view)
		p, err := f.st.FolderProjectFor(f.uid, view.ProjectID)
		if err != nil || !p.Temporary || p.Host != f.agent || view.VM != nil || view.Repo != "acme/site" {
			t.Fatalf("the project %+v %v, the start %+v", p, err, view)
		}
		if got := stepsOf(view); got != "machine done, code done timed, agent done timed" {
			t.Fatalf("its steps: %s", got)
		}
	})
}

// invalidStart is the answer to a start that is not well formed.
const invalidStart = `{"code":"invalid_launch","error":"reet couldn't send that start request. Check the Project's settings and try again.","message":"reet couldn't send that start request. Check the Project's settings and try again."}`

// What the create and clone routes refuse with a code, a start refuses with the same status and the same bytes, and it
// holds nothing.
func TestABrowserStartIsRefusedAsTheRoutesRefuse(t *testing.T) {
	f, vm, _, _ := destroyedVM(t)
	b := f.browser()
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
	refused := func(name string, start map[string]any, status int, answer string) {
		t.Helper()
		code, _, raw := b.do(t, b.cookie, "POST", startsPath, start)
		if code != status || raw != answer {
			t.Errorf("%s: %d %s\nwant %d %s", name, code, raw, status, answer)
		}
		id, _ := start["requestId"].(string)
		if reserved, err := f.st.SessionStartReservedFor(f.uid, id); reserved || err != nil || f.srv.s.startKnown(f.uid, id) {
			t.Errorf("%s: the refused start is held (%v)", name, err)
		}
	}
	asCreate := func(name, agent string, extra map[string]any) {
		t.Helper()
		ask := map[string]any{"tool": "claude", "dir": "/home/tester/site", "prompt": launchTestPrompt}
		for k, v := range extra {
			ask[k] = v
		}
		code, _, raw := b.create(t, launchBody(agent, cloneID(), ask))
		if code < 400 {
			t.Fatalf("%s: the create route took it: %s", name, raw)
		}
		ask["where"] = "machine"
		refused(name, launchBody(agent, cloneID(), ask), code, raw)
	}
	asCreate("an invalid desk pane", f.agent, map[string]any{"deskPane": "no pane"})
	asCreate("an unknown project", f.agent, map[string]any{"projectId": "nope"})
	asCreate("a linked project on another machine", f.agent, map[string]any{"with": []map[string]string{project("server", "/srv/other")}})
	asCreate("five linked projects", f.agent, map[string]any{"with": five})
	asCreate("a destroyed VM", vm.ID, nil)
	asCreate("YOLO switched off", f.agent, map[string]any{"yolo": true})
	asCreate("an agent not installed", f.agent, map[string]any{"tool": "codex"})
	// What the create route says with a status alone has a code here, and a sentence for a person: the form takes a 5xx
	// without a code for an answer that was lost.
	inPlace := func(agent string, extra map[string]any) map[string]any {
		ask := map[string]any{"where": "machine", "tool": "claude", "dir": "/home/tester/site", "prompt": launchTestPrompt}
		for k, v := range extra {
			ask[k] = v
		}
		return launchBody(agent, cloneID(), ask)
	}
	refused("no title", inPlace(f.agent, map[string]any{"title": strings.Repeat("x", 500)}), 400, invalidStart)
	const offline = `{"code":"machine_unavailable","error":"That machine is reconnecting. Try again in a moment.","message":"That machine is reconnecting. Try again in a moment."}`
	refused("a machine of nobody's", inPlace("nope", nil), 503, offline)

	asClone := func(name string, clone, start map[string]any) {
		t.Helper()
		f.freshWrites()
		raw, _ := json.Marshal(clone)
		code, _, answer := b.do(t, b.cookie, "POST", fromGitHubPath, string(raw))
		if code < 400 {
			t.Fatalf("%s: the clone route took it: %s", name, answer)
		}
		start["tool"] = "claude"
		agent, _ := clone["host"].(string)
		refused(name, launchBody(agent, cloneID(), start), code, answer)
	}
	site := f.savedLike(t, "")
	asClone("VMs off", map[string]any{"host": f.agent, "repo": "acme/site", "vm": true}, map[string]any{"where": "vm", "repo": "acme/site"})
	asClone("an unknown repository form", map[string]any{"host": f.agent, "repo": "not a repository", "vm": true}, map[string]any{"where": "vm", "repo": "not a repository"})
	asClone("nothing to clone", map[string]any{"host": f.agent, "vm": true}, map[string]any{"where": "vm"})
	asClone("an unknown source", map[string]any{"host": f.agent, "vm": true, "from": "elsewhere"}, map[string]any{"where": "vm", "from": "elsewhere"})
	asClone("a project with no repository", map[string]any{"vm": true, "like": site.ID}, map[string]any{"where": "vm", "projectId": site.ID})
	asClone("an unknown project in a VM", map[string]any{"vm": true, "like": "nope"}, map[string]any{"where": "vm", "projectId": "nope"})
	asClone("an empty machine", map[string]any{"host": f.agent, "empty": true}, map[string]any{"where": "machine", "empty": true})
	asClone("a repository on a machine that cannot clone", map[string]any{"host": f.agent, "repo": "acme/site"}, map[string]any{"where": "machine", "repo": "acme/site"})

	// Its own refusals, which the routes have no words for.
	in := func(extra map[string]any) map[string]any { return launchBody(f.agent, cloneID(), extra) }
	refused("no place", in(nil), 422, `{"code":"where_unknown","error":"Where is \"vm\" or \"machine\".","field":"where","message":"Where is \"vm\" or \"machine\"."}`)
	refused("images", in(map[string]any{"where": "machine", "images": 1}), 400, invalidStart)
	refused("a request id of another form", launchBody(f.agent, strings.Repeat("Z", 32), map[string]any{"where": "machine"}), 400, invalidStart)
	for _, extra := range []map[string]any{{"resume": true}, {"resumeAcp": "ses_1"}, {"with": five[:1]}} {
		extra["where"], extra["repo"], extra["tool"] = "vm", "acme/site", "claude"
		code, out, raw := b.do(t, b.cookie, "POST", startsPath, in(extra))
		if code != 422 || out["code"] != "not_in_a_new_place" {
			t.Errorf("%v: %d %s", extra, code, raw)
		}
	}

	f.peers[f.agent].Close()
	refused("an offline machine", inPlace(f.agent, nil), 503, offline)
	asClone("an offline machine for a VM", map[string]any{"host": f.agent, "repo": "acme/site", "vm": true}, map[string]any{"where": "vm", "repo": "acme/site"})
	if sent := f.sentRequests(); len(sent) != before {
		t.Errorf("a refused start reached the machine: %+v", sent[before:])
	}
}

// What needs no machine is refused before a VM is made, in the create route's words; a locked host as the clone route's.
func TestABrowserStartIsRefusedBeforeItsVMIsMade(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: copying})
	b, like := f.browser(), f.savedLike(t, "acme/site")
	refused := func(name string, extra map[string]any, status int, want string) {
		t.Helper()
		body := map[string]any{"where": "vm", "projectId": like.ID, "tool": "claude", "prompt": launchTestPrompt}
		for k, v := range extra {
			body[k] = v
		}
		if code, out, raw := b.do(t, b.cookie, "POST", startsPath, launchBody(f.agent, cloneID(), body)); code != status || out["error"] != want {
			t.Errorf("%s: %d %s", name, code, raw)
		}
	}
	refused("YOLO switched off", map[string]any{"yolo": true}, 403, "An owner or admin can allow YOLO for this account in Settings.")
	refused("an unknown agent", map[string]any{"tool": "pi"}, 422, "reet doesn't start this agent yet.")
	refused("one word to an agent that could take it for a command", map[string]any{"prompt": "update"}, 422, "Write the opening prompt as at least two words.")
	refused("a prompt with no agent", map[string]any{"tool": ""}, 400, "reet couldn't send that start request. Check the Project's settings and try again.")
	refused("a bad desk pane", map[string]any{"deskPane": "no pane"}, 400, "That desk pane can't be used.")
	refused("a base for a copy, which has no worktree", map[string]any{"from": "folder", "base": "main"}, 400, "reet couldn't send that start request. Check the Project's settings and try again.")
	refused("a chat the account has turned off", map[string]any{"structured": true}, 409, chatOffMessage)
	// It would start without the skills that only a VM with code in it is waited for.
	empty := map[string]any{"where": "vm", "empty": true, "tool": "claude", "prompt": launchTestPrompt}
	if code, out, raw := b.do(t, b.cookie, "POST", startsPath, launchBody(f.agent, cloneID(), empty)); code != 422 || out["code"] != "empty_for_terminal" || out["field"] != "empty" ||
		out["error"] != "An empty microVM is for a plain terminal. Choose a repository for the agent to work in." {
		t.Errorf("an agent in an empty VM: %d %s", code, raw)
	}
	if held := f.srv.s.sessionStarts.listed(f.uid, ""); len(held) != 0 {
		t.Errorf("a refused start is held: %+v", held)
	}

	rec, _ := f.st.RemoteCapabilitiesRawFor(f.uid, f.agent)
	caps := browseCaps()
	caps.TerminalEnabled, caps.Readiness, caps.Locked = false, terminalproto.DisabledLocally, true
	if err := f.st.UpdateRemoteCapabilitiesFor(f.uid, f.agent, rec.InstanceID, rec.Generation, caps); err != nil {
		t.Fatal(err)
	}
	f.peers[f.agent].Capabilities(false)
	refused("a locked host", nil, 409, "studio is locked. Unlock it on the machine first.")
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Fatalf("a refused start reached the machine: %+v", sent)
	}
}

func TestOnlyTheBrowserCarriesYOLOOrTrust(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: takesYOLO})
	f.browser().allowYOLO(t)
	like, vm := f.savedLike(t, "acme/site"), f.addVM(t, f.agent, "vm-1")
	guest := repoCloneCaps()
	chatting(&guest)
	f.connect(t, vm.ID, guest)
	for _, by := range []string{"mcp", "gaffer", "machine"} {
		in := sessionStartInput{RequestID: cloneID(), Machine: f.agent, ProjectID: like.ID, Where: "machine", Tool: "opencode", Prompt: "Hi", By: by,
			Launch: terminalLaunch{AgentID: vm.ID, Tool: "claude", Prompt: "Do more", Yolo: true, Trust: true}}
		if got := f.startAndWait(t, in); got.State != "started" {
			t.Fatalf("%s: %+v", by, got)
		}
		in.RequestID, in.Machine, in.ProjectID, in.Folder = cloneID(), vm.ID, "", "/home/ubuntu/site"
		_, err := f.srv.s.startAgentSession(f.uid, in)
		refusedWith(t, err, vm.Host+" is a reet microVM. Start on studio instead.")
	}
	creates := f.createsSent()
	if len(creates) != 3 {
		t.Fatalf("the creates: %+v", creates)
	}
	for _, c := range creates {
		if c.Yolo || c.Trust || !c.Structured || c.Tool != "opencode" || c.Prompt != "Hi" {
			t.Errorf("sent %+v", c)
		}
	}
}

func TestTheSessionListingCarriesStartsWithoutTheirPrompts(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady, refuse: func(string) terminalproto.Body { return nil }})
	b := f.browser()
	id := b.startBegins(t, "", map[string]any{"where": "vm", "projectId": f.savedLike(t, "acme/site").ID, "tool": "opencode", "structured": true, "prompt": launchTestPrompt})
	f.waitHeld(t, 1)
	listed := func(cookie string) (starts []any, raw string) {
		t.Helper()
		code, out, raw := b.do(t, cookie, "GET", "/api/v2/terminal/sessions", "")
		starts, ok := out["starts"].([]any)
		if _, sessions := out["sessions"]; code != 200 || !ok || !sessions {
			t.Fatal(code, raw)
		}
		return starts, raw
	}
	starts, raw := listed(b.cookie)
	if len(starts) != 1 || starts[0].(map[string]any)["requestId"] != id || starts[0].(map[string]any)["launch"] != nil || strings.Contains(raw, launchTestPrompt) {
		t.Fatalf("the listing: %s", raw)
	}
	// One that nobody named is called after its prompt, as its session will be, and the rest of the prompt is not told.
	unnamed := heldStart{phase: startStarting, plan: sessionPlan{launch: terminalLaunch{Tool: "claude", Prompt: "Sort the invoices by the day they are due. " + launchTestPrompt}}}
	key := startKey(f.uid, cloneID())
	if _, _, err := f.srv.s.sessionStarts.add(key, unnamed); err != nil {
		t.Fatal(err)
	}
	starts, raw = listed(b.cookie)
	f.srv.s.sessionStarts.drop(key)
	if len(starts) != 2 || starts[1].(map[string]any)["title"] != "Sort the invoices by the day they are due" || strings.Contains(raw, launchTestPrompt) {
		t.Fatalf("the listing: %s", raw)
	}
	other, err := f.st.CreateUser("starts-other@example.test", "Other", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	stranger := terminalLogin(t, f.st, other.ID)
	if starts, raw := listed(stranger); len(starts) != 0 {
		t.Fatalf("another account's listing: %s", raw)
	}
	if code, out, raw := b.do(t, stranger, "GET", startsPath+"/"+id, ""); code != 404 || out["code"] != "start_not_held" {
		t.Fatal(code, raw)
	}
	// Later parts of the start's life are listed until there is a session, or a person stopped it.
	f.srv.s.sessionStarts.mu.Lock()
	held := f.srv.s.sessionStarts.starts[startKey(f.uid, id)]
	f.srv.s.sessionStarts.mu.Unlock()
	for phase, want := range map[string]int{startPaused: 1, startStopping: 1, startStarting: 1, startStopped: 0} {
		f.srv.s.sessionStarts.mu.Lock()
		held.phase = phase
		f.srv.s.sessionStarts.mu.Unlock()
		if starts, raw := listed(b.cookie); len(starts) != want {
			t.Errorf("%s: %s", phase, raw)
		}
	}
	f.srv.s.sessionStarts.mu.Lock()
	held.phase = startStarting
	f.srv.s.sessionStarts.mu.Unlock()
	f.release(t, terminalproto.VMMakeResult{Reason: terminalproto.VMMakeFailed, Detail: "No space left."})
	failed := b.startEnds(t, id)
	if failed.State != "failed" || failed.Code != "vm_failed" || failed.Sentence != "studio could not start a VM. No space left." || !strings.HasPrefix(stepsOf(failed), "machine failed timed, code waiting") {
		t.Fatalf("the failed start: %+v", failed)
	}
	if starts, raw := listed(b.cookie); len(starts) != 1 || starts[0].(map[string]any)["state"] != "failed" || strings.Contains(raw, launchTestPrompt) {
		t.Fatalf("the listing: %s", raw)
	}
	// One that has its session is listed as that session, and no longer as a start.
	b.startEnds(t, b.startBegins(t, f.agent, map[string]any{"where": "machine", "tool": "claude", "dir": "/home/tester/app"}))
	if starts, raw := listed(b.cookie); len(starts) != 1 {
		t.Fatalf("a started start is listed: %s", raw)
	}
}

// So that a page can say again how its start went.
func TestTheListingNamesTheStartOfTheSessionAskedAbout(t *testing.T) {
	quickLooks(t)
	f := serverStarts(t, vmCloneHost{caps: func(caps *terminalproto.Capabilities) { caps.RepoClone = true }})
	b := f.browser()
	id := b.startBegins(t, f.agent, aChat())
	session := b.starts(t, id, f.agent).Session.ID
	listed := func(cookie, query string) []startView {
		t.Helper()
		var all struct{ Starts []startView }
		if code, _, raw := b.do(t, cookie, "GET", "/api/v2/terminal/sessions"+query, ""); code != 200 || json.Unmarshal([]byte(raw), &all) != nil {
			t.Fatalf("the listing: %d %s", code, raw)
		}
		return all.Starts
	}
	if got := listed(b.cookie, ""); len(got) != 0 {
		t.Fatalf("asked about none: %+v", got)
	}
	if got := listed(b.cookie, "?session="+session); len(got) != 1 || got[0].RequestID != id || got[0].State != "started" || got[0].Session == nil || got[0].Session.ID != session {
		t.Fatalf("asked about its session: %+v", got)
	}
	other, err := f.st.CreateUser("starts-asked@example.test", "Other", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if got := listed(terminalLogin(t, f.st, other.ID), "?session="+session); len(got) != 0 {
		t.Fatalf("another account's: %+v", got)
	}
	b.dismissed(t, id)
	if got := listed(b.cookie, "?session="+session); len(got) != 0 {
		t.Fatalf("after dismissal: %+v", got)
	}
	// One that another caller started is kept when dismissed, and one whose session has no id is nobody's.
	for _, h := range []heldStart{{phase: startStarted, session: map[string]any{"id": session}, dismissed: true, ended: time.Now()},
		{phase: startStarted, session: map[string]any{"id": ""}, ended: time.Now()}} {
		if _, _, err := f.srv.s.sessionStarts.add(startKey(f.uid, cloneID()), h); err != nil {
			t.Fatal(err)
		}
		f.srv.s.sessionStarts.active.Done()
	}
	for _, query := range []string{"?session=" + session, "?session="} {
		if got := f.srv.s.sessionStarts.listed(f.uid, strings.TrimPrefix(query, "?session=")); len(got) != 0 {
			t.Errorf("%q: %+v", query, got)
		}
	}
}

func TestAStartThatIsNotHeldSaysSo(t *testing.T) {
	f := serverStarts(t, vmCloneHost{})
	b := f.browser()
	const gone = "reet no longer holds this start. If its session began, it is under Sessions."
	id := b.startBegins(t, f.agent, map[string]any{"where": "machine", "tool": "claude", "dir": "/home/tester/app"})
	b.startEnds(t, id)
	f.forgetStarts()
	if code, out, raw := b.do(t, b.cookie, "GET", startsPath+"/"+id, ""); code != 404 || out["code"] != "start_not_held" || out["error"] != gone {
		t.Fatal(code, raw)
	}
	before := len(f.sentRequests())
	code, out, raw := b.do(t, b.cookie, "POST", startsPath, launchBody(f.agent, id, map[string]any{"where": "machine", "tool": "claude", "dir": "/home/tester/app"}))
	if code != 409 || out["code"] != "start_restarted" || out["error"] != gone {
		t.Fatal(code, raw)
	}
	if sent := f.sentRequests(); len(sent) != before {
		t.Fatalf("asked again: %+v", sent[before:])
	}
}

func TestHowLongAStartThatEndedIsHeld(t *testing.T) {
	r := &sessionStarts{}
	end := func(id, by, phase string) time.Time {
		t.Helper()
		key := startKey(1, id)
		if _, fresh, err := r.add(key, heldStart{in: sessionStartInput{By: by}, phase: startStarting}); !fresh || err != nil {
			t.Fatal(fresh, err)
		}
		r.active.Done()
		r.update(key, func(h *heldStart) { h.phase = phase })
		return time.Now()
	}
	held := func(when string, want ...string) {
		t.Helper()
		var got []string
		for _, id := range []string{"failed", "started", "stopped", "dismissed", "failed for mcp", "started for mcp", "paused"} {
			if _, ok := r.get(startKey(1, id)); ok {
				got = append(got, id)
			}
		}
		if !slices.Equal(got, want) {
			t.Fatalf("%s these are held: %q, not %q", when, got, want)
		}
	}
	now := end("failed", "browser", startFailed)
	end("started", "browser", startStarted)
	end("stopped", "browser", startStopped)
	end("dismissed", "mcp", startFailed)
	r.starts[startKey(1, "dismissed")].dismissed = true
	end("failed for mcp", "mcp", startFailed)
	end("started for mcp", "mcp", startStarted)
	end("paused", "browser", startPaused)
	r.sweep(now.Add(9 * time.Minute))
	held("after nine minutes", "failed", "started", "stopped", "dismissed", "failed for mcp", "started for mcp", "paused")
	// A browser reads its start only while its page is looked at, which may be hours later.
	r.sweep(now.Add(11 * time.Minute))
	held("after eleven minutes", "failed", "started", "failed for mcp", "paused")
	r.sweep(now.Add(23 * time.Hour))
	held("after 23 hours", "failed", "started", "failed for mcp", "paused")
	r.sweep(now.Add(25 * time.Hour))
	held("after a day", "paused")
}

// What is held only for a page that may be looked at again later makes room first, so that all others are held as long as
// they are without it. The starts of other callers, which are only read, do not push out what a person may still try again.
func TestWhichOfTooManyStartsAreLetGoOfFirst(t *testing.T) {
	var r *sessionStarts
	at := time.Now()
	end := func(id, by, phase string, ago time.Duration) {
		t.Helper()
		key := startKey(1, id)
		if _, fresh, err := r.add(key, heldStart{in: sessionStartInput{By: by}, phase: startStarting}); !fresh || err != nil {
			t.Fatal(fresh, err)
		}
		r.active.Done()
		at = at.Add(time.Millisecond) // so that each ended after the one before
		r.update(key, func(h *heldStart) { h.phase, h.ended = phase, at.Add(-ago) })
	}
	held := func(id string) bool { _, ok := r.get(startKey(1, id)); return ok }
	for _, by := range []string{"mcp", "gaffer", "machine", "browser"} {
		r = &sessionStarts{}
		end("failed this morning", "browser", startFailed, 5*time.Hour)
		end("refused this morning", "browser", startStarted, 5*time.Hour)
		r.starts[startKey(1, "refused this morning")].messages = []startMessage{{Failed: true}}
		for i := range maxStartsEnded + 5 {
			end("worked "+strconv.Itoa(i), "browser", startStarted, time.Hour)
		}
		end("now", by, startStarted, 0)
		if !held("now") || !held("failed this morning") || !held("refused this morning") {
			t.Errorf("a start of %s that ends now, and those that wait for their person, are held before what worked an hour ago", by)
		}
		if held("worked 7") || !held("worked 8") {
			t.Errorf("of those that worked an hour ago the oldest go, down to %d in all", maxStartsEnded)
		}
	}

	r = &sessionStarts{}
	if _, _, err := r.add(startKey(1, "running"), heldStart{phase: startStarting}); err != nil {
		t.Fatal(err)
	}
	r.active.Done()
	end("mine", "browser", startFailed, 0)
	end("mine too", "browser", startStarted, 0)
	for i := range maxStartsEnded {
		end(strconv.Itoa(i), []string{"mcp", "gaffer", "machine"}[i%3], startFailed, 0)
	}
	if !held("mine") || !held("mine too") || held("0") || held("1") || !held("2") {
		t.Fatal("the two oldest that no browser started go first")
	}
	for i := range maxStartsEnded - 2 {
		end("browser "+strconv.Itoa(i), "browser", []string{startStarted, startFailed}[i%2], 0)
	}
	if !held("mine") || held(strconv.Itoa(maxStartsEnded-1)) {
		t.Fatal("every other goes before the browser's do")
	}
	end("one more", "browser", startStarted, 0)
	if held("mine") || !held("mine too") || !held("one more") || !held("running") {
		t.Fatal("of the browser's own the oldest goes first, whatever became of it, and none that still runs")
	}
}

// Paused and stopping starts count towards the 32 an account may have at once; a start past them is a 429 here.
func TestABrowserStartPastTheLimitIsRefused(t *testing.T) {
	f := serverStarts(t, vmCloneHost{})
	for i := range maxStartsRunning {
		key := startKey(f.uid, strconv.Itoa(i))
		if _, fresh, err := f.srv.s.sessionStarts.add(key, heldStart{phase: []string{startStarting, startPaused, startStopping}[i%3]}); !fresh || err != nil {
			t.Fatal(fresh, err)
		}
		t.Cleanup(func() { f.srv.s.sessionStarts.drop(key) })
	}
	code, out, raw := f.browser().do(t, f.cookie, "POST", startsPath, launchBody(f.agent, cloneID(), map[string]any{"where": "machine", "tool": "claude", "dir": "/home/tester/app"}))
	if code != http.StatusTooManyRequests || out["code"] != "start_limit" || out["error"] != "32 sessions of yours are starting already. Ask again once one has started." {
		t.Fatal(code, raw)
	}
	if sent := f.sentRequests(); len(sent) != 0 {
		t.Fatalf("sent %+v", sent)
	}
}

// On a machine that is there the steps are what its own stages say. Where it says none, a refused or lost create is
// the last step's failure, and a session that started has steps without times.
func TestTheStepsOfABrowserStartOnAMachineThatIsThere(t *testing.T) {
	quickLooks(t)
	f := launchAPIFixture(t, chatCaps())
	const id = "0123456789abcdef0123456789abcdef"
	const lostAgent = "That machine didn't start the agent. Check its terminal settings on that machine and try again."
	const lostShell = "That machine didn't open the terminal. Check its terminal settings on that machine and try again."
	agent := map[string]any{"tool": "opencode", "dir": "/tmp", "prompt": "hello there"}
	running, lost := terminalproto.SessionChanged{State: terminalproto.Running}, terminalproto.SessionChanged{State: terminalproto.Lost}
	for i, c := range []struct {
		name           string
		ask            map[string]any
		stages         []terminalproto.LaunchStage
		answer         terminalproto.Body
		steps, timed   string // each step's state, and the step that must say when it began and ended ("" when none may)
		code, sentence string
	}{
		{"started, no stages", agent, nil, running, "machine done, code done, agent done", "", "", ""},
		{"started, with stages", agent, []terminalproto.LaunchStage{terminalproto.StageResolving, terminalproto.StageStarting}, running, "machine done, code done, agent done", "agent", "", ""},
		{"refused, no stages", agent, nil, terminalproto.Result{Code: terminalproto.LaunchFailed}, "machine done, code done, agent failed", "agent", "folder_unavailable", "That folder isn't available on that machine."},
		{"refused while it found the folder", agent, []terminalproto.LaunchStage{terminalproto.StageResolving}, terminalproto.Result{Code: terminalproto.LaunchFailed}, "machine done, code failed, agent waiting", "code", "folder_unavailable", "That folder isn't available on that machine."},
		{"at its limit", agent, nil, terminalproto.Result{Code: terminalproto.Capacity}, "machine done, code done, agent failed", "agent", "session_limit", "That machine is at its limit of live terminals and chats. End one and try again."},
		{"lost", agent, nil, lost, "machine done, code done, agent failed", "agent", "", lostAgent},
		{"a lost shell", map[string]any{}, nil, lost, "machine done, shell failed", "shell", "", lostShell},
	} {
		t.Run(c.name, func(t *testing.T) {
			request := strconv.Itoa(i) + id[1:]
			f.mu.Lock()
			f.reply = func(terminalproto.Create) terminalproto.Body {
				for _, stage := range c.stages {
					note := terminalproto.Message{Version: terminalproto.Version, Generation: f.peer.Generation, RequestID: request, Body: &terminalproto.LaunchProgress{Stage: stage}}
					if err := f.peer.Receive(note); err != nil {
						t.Error(err)
					}
				}
				time.Sleep(5 * time.Millisecond) // so that a step's end is not its beginning
				return c.answer
			}
			f.mu.Unlock()
			body := launchBody(f.agent.ID, request, c.ask)
			body["where"] = "machine"
			if code, _, raw := f.do(t, f.cookie, "POST", startsPath, body); code != http.StatusAccepted {
				t.Fatal(code, raw)
			}
			got := f.startEnds(t, request)
			want := "started"
			if c.sentence != "" {
				want = "failed"
			}
			if got.State != want || got.Code != c.code || got.Sentence != c.sentence || (got.Session != nil) != (want == "started" || c.answer == lost) {
				t.Errorf("the start: %+v", got)
			}
			steps := stepsOf(got)
			if strings.ReplaceAll(steps, " timed", "") != c.steps || c.timed == "" && strings.Contains(steps, "timed") || c.timed != "" && !regexp.MustCompile(c.timed+` \w+ timed`).MatchString(steps) {
				t.Errorf("its steps: %s\nwant %s, timed %q", steps, c.steps, c.timed)
			}
		})
	}
}

// A chat's machine says nothing of how far it is, but the server knows that all before the chat is there once it asks
// for it. From then on it is the agent that is waited for, and that has a time.
func TestTheStepsOfAChatInAFolderThatIsThere(t *testing.T) {
	quickLooks(t)
	type start func(t *testing.T) (f *browseAPI, agent string)
	caps := cloneRemoveCaps()
	chatting(&caps)
	studio := func(t *testing.T) (*browseAPI, string) {
		f := serverStarts(t, vmCloneHost{caps: func(caps *terminalproto.Capabilities) { caps.RepoClone = true }})
		return f, f.agent
	}
	worktree := map[string]any{"worktree": worktreeTestRun, "project": worktreeTestProject}
	for name, c := range map[string]struct {
		in     start
		extra  map[string]any
		asks   bool   // about its skills, before the chat is asked for
		before string // the steps before the agent's
	}{
		"on the machine itself":             {studio, nil, false, "machine done, code done"},
		"on the machine itself, a worktree": {studio, worktree, false, "machine done, code done"},
		"in a VM its person named": {func(t *testing.T) (*browseAPI, string) {
			f := serverStarts(t, vmCloneHost{caps: vmReady})
			vm := f.addVM(t, f.agent, "vm-1")
			f.connect(t, vm.ID, caps)
			return f, vm.ID
		}, nil, false, "machine done, code done"},
		"in a VM that is woken first": {func(t *testing.T) (*browseAPI, string) {
			f, vm, _ := keptVM(t, vmAgainCaps())
			f.answering(func(terminalproto.Body) terminalproto.Body {
				time.Sleep(5 * time.Millisecond) // so that the Machine step's end is not its beginning
				f.connect(t, vm.ID, caps)
				return terminalproto.VMMakeResult{}
			})
			return f, vm.ID
		}, nil, false, "machine done timed, code done"},
		"in a VM whose skills are asked about": {func(t *testing.T) (*browseAPI, string) {
			f, vm := followsLibraryVM(t)
			f.peers[vm.ID].Close()
			f.connect(t, vm.ID, caps)
			return f, vm.ID
		}, nil, true, "machine done, code done, skills skipped timed"},
	} {
		t.Run(name, func(t *testing.T) {
			f, agent := c.in(t)
			b, ask := f.browser(), aChat()
			maps.Copy(ask, c.extra)
			// asked is the start id while its chat is asked for, the nth time that a machine is.
			asked := func(id string, n int) {
				t.Helper()
				if c.asks {
					b.pausesOn(t, id, "skills", "Its skills had not arrived.", "machine done, code done, skills paused, agent waiting")
					time.Sleep(5 * time.Millisecond) // so that the step's end is not its beginning
					if status, _, raw := b.replies(t, id, "skills"); status != http.StatusOK {
						t.Fatal(status, raw)
					}
				}
				f.waitCreates(t, n)
				got := b.listed(t)[0]
				if steps := stepsOf(got); steps != c.before+", agent running" || got.Steps[len(got.Steps)-1].Began == 0 {
					t.Errorf("while its chat is asked for: %s, %+v", steps, got.Steps)
				}
				time.Sleep(5 * time.Millisecond)
			}
			goOn := f.createsWait(t, refusesTheLaunch)
			id := b.startBegins(t, agent, ask)
			asked(id, 1)
			goOn()
			if steps := stepsOf(b.fails(t, id, "folder_unavailable")); steps != c.before+", agent failed timed" {
				t.Errorf("once it was refused: %s", steps)
			}
			// It is as far when it is tried again. A VM that was woken is awake by now.
			c.before = strings.Replace(c.before, "machine done timed", "machine done", 1)
			goOn = f.createsWait(t, func(create terminalproto.Create) terminalproto.Body {
				running := terminalproto.SessionChanged{State: terminalproto.Running}
				if create.Worktree != "" {
					running.WorktreePath, running.WorktreeRepo = worktreeTestPath, "site"
				}
				return running
			})
			id = b.triedAgain(t, id, "")
			asked(id, 2)
			goOn()
			if steps := stepsOf(b.starts(t, id, agent)); steps != c.before+", agent done timed" {
				t.Errorf("once it runs: %s", steps)
			}
		})
	}
}

// The Machine step of a kept VM is the wait for it to be back.
func TestABrowserStartInAKeptVMWakesItFirst(t *testing.T) {
	quickLooks(t)
	f, vm, _ := keptVM(t, vmAgainCaps())
	b, asked := f.browser(), len(f.sentRequests())
	refuse := true
	f.answering(func(body terminalproto.Body) terminalproto.Body {
		time.Sleep(5 * time.Millisecond) // so that the Machine step's end is not its beginning
		if _, ok := body.(terminalproto.VMMake); ok && refuse {
			return terminalproto.VMMakeResult{Reason: terminalproto.VMMakeFailed, Detail: "No space left."}
		}
		f.connect(t, vm.ID, cloneRemoveCaps())
		return terminalproto.VMMakeResult{}
	})
	// Refused without booting it, as anything that needs no machine is.
	if code, _, raw := b.do(t, b.cookie, "POST", startsPath, launchBody(vm.ID, cloneID(), map[string]any{"where": "machine", "tool": "claude", "yolo": true})); code != 403 || len(f.sentRequests()) != asked {
		t.Fatal(code, raw, f.sentRequests()[asked:])
	}
	ask := map[string]any{"where": "machine", "tool": "claude", "dir": "/home/tester/app"}
	got := b.startEnds(t, b.startBegins(t, vm.ID, ask))
	if got.State != "failed" || got.Code != "vm_not_started" || got.Field != "agentId" || got.Sentence == "" || stepsOf(got) != "machine failed timed, code waiting, agent waiting" {
		t.Fatalf("a VM that could not start: %+v", got)
	}
	refuse = false
	got = b.startEnds(t, b.startBegins(t, vm.ID, ask))
	if got.State != "started" || !strings.HasPrefix(stepsOf(got), "machine done timed, code done") || f.vmRecord(t, vm.ID).KeptAt != 0 {
		t.Fatalf("the start: %+v", got)
	}
	if makes := f.vmMakesSent(); len(makes) != 2 || !makes[1].Again {
		t.Fatalf("the host was asked %+v", makes)
	}
}

// An agent goes on without skills that did not come once its person says so, and its steps say so. A plain shell uses
// none and waits for none.
func TestOnlyAnAgentWaitsForTheVMsSkills(t *testing.T) {
	f := skillsVMFixture(t)
	b := f.browser()
	shell := b.startEnds(t, b.startBegins(t, f.agent, map[string]any{"where": "vm", "repo": "acme/site"}))
	if shell.State != "failed" || shell.Code != "shell_dir_unsupported" || !strings.HasPrefix(stepsOf(shell), "machine done timed, code done") || !strings.Contains(stepsOf(shell), "shell failed") {
		t.Fatalf("the shell: %+v", shell)
	}
	old := vmSkillsWait
	vmSkillsWait = 50 * time.Millisecond
	t.Cleanup(func() { vmSkillsWait = old })
	id := b.startBegins(t, f.agent, map[string]any{"where": "vm", "repo": "acme/site", "tool": "claude", "prompt": launchTestPrompt})
	b.startEnds(t, id) // It asks first.
	if status, _, raw := b.replies(t, id, "skills"); status != http.StatusOK {
		t.Fatal(status, raw)
	}
	agent := b.startEnds(t, id)
	if agent.State != "started" || !strings.Contains(stepsOf(agent), "skills skipped timed, agent done") {
		t.Fatalf("the agent: %+v", agent)
	}
}

// A server that closes while the code arrives asks the machine for no session.
func TestAStartWhoseServerClosesAsksForNoSession(t *testing.T) {
	f := serverStarts(t, vmCloneHost{})
	s := f.srv.s
	job := cloneJob{uid: f.uid, agent: f.agent, host: f.agent, owner: "acme", repo: "site"}
	clone, _, _, err := s.clones.start(job)
	if err != nil {
		t.Fatal(err)
	}
	s.clones.finish(clone, f.savedLike(t, "acme/site"), "", "")
	s.clones.active.Done()
	key := startKey(f.uid, cloneID())
	h, _, err := s.sessionStarts.add(key, heldStart{in: sessionStartInput{By: "browser"}, phase: startStarting,
		plan: sessionPlan{job: &job, launch: terminalLaunch{RequestID: cloneID(), Title: "Agent", Cols: 80, Rows: 24, Tool: "claude"}}})
	if err != nil {
		t.Fatal(err)
	}
	s.cancel()
	s.runSessionStart(f.uid, key, clone, h)
	sessions, err := f.st.TerminalSessionsFor(f.uid)
	if got, _ := s.sessionStarts.get(key); got.phase != startFailed || len(f.createsSent()) != 0 || len(sessions) != 0 || err != nil {
		t.Fatalf("the start %+v, the creates %+v, the sessions %+v %v", got, f.createsSent(), sessions, err)
	}
}

// A start still waiting for its clone when the server closes says so in words.
func TestAStartWaitingForItsCloneWhenTheServerClosesSaysSo(t *testing.T) {
	f := serverStarts(t, vmCloneHost{})
	s := f.srv.s
	job := cloneJob{uid: f.uid, agent: f.agent, host: f.agent, owner: "acme", repo: "site"}
	clone, _, _, err := s.clones.start(job) // and never run, so it cannot end first
	if err != nil {
		t.Fatal(err)
	}
	defer s.clones.active.Done()
	key := startKey(f.uid, cloneID())
	h, _, err := s.sessionStarts.add(key, heldStart{in: sessionStartInput{By: "browser"}, phase: startStarting, plan: sessionPlan{job: &job}})
	if err != nil {
		t.Fatal(err)
	}
	s.cancel()
	s.runSessionStart(f.uid, key, clone, h)
	if got, _ := s.sessionStarts.get(key); got.phase != startFailed || got.failure.Sentence != "reet is shutting down." {
		t.Fatalf("the start: %+v", got.failure)
	}
}

func TestAStartWhoseIDCannotBeSavedKeepsWhy(t *testing.T) {
	f := serverStarts(t, vmCloneHost{})
	f.st.Close()
	_, _, err := f.srv.s.holdStart(f.uid, sessionStartInput{RequestID: cloneID()}, sessionPlan{})
	if !errors.Is(err, errStartUnsaved) || !strings.Contains(err.Error(), "closed") {
		t.Fatalf("the error: %v", err)
	}
	if held := f.srv.s.sessionStarts.listed(f.uid, ""); len(held) != 0 {
		t.Fatalf("held all the same: %+v", held)
	}
}

// Until its code has landed in a VM, a start has no project of its own. The one that was asked for is there to name it by.
func TestTheListingNamesTheProjectAStartWasAskedFor(t *testing.T) {
	for name, c := range map[string]struct {
		by  string
		ask func(like store.FolderProject) map[string]any // a browser's
		in  func(like store.FolderProject) sessionStartInput
	}{
		"a browser's copy": {by: "browser", ask: func(like store.FolderProject) map[string]any {
			return map[string]any{"from": "folder", "projectId": like.ID}
		}},
		"a browser's clone": {by: "browser", ask: func(like store.FolderProject) map[string]any { return map[string]any{"projectId": like.ID} }},
		"MCP's copy, by its folder": {by: "mcp", in: func(like store.FolderProject) sessionStartInput {
			return sessionStartInput{Folder: like.Dir, From: "folder"}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			f := serverStarts(t, vmCloneHost{caps: copying, refuse: func(string) terminalproto.Body { return nil }})
			b, like, id := f.browser(), f.savedLike(t, "acme/site"), cloneID()
			if c.by == "browser" {
				ask := c.ask(like)
				ask["where"], ask["tool"], ask["prompt"] = "vm", "claude", launchTestPrompt
				id = b.startBegins(t, "", ask)
			} else {
				in := c.in(like)
				in.RequestID, in.Machine, in.Tool, in.Prompt, in.By = id, f.agent, "opencode", "Hi", c.by
				if _, err := f.srv.s.startAgentSession(f.uid, in); err != nil {
					t.Fatal(err)
				}
			}
			f.waitHeld(t, 1)
			if got := b.listed(t); len(got) != 1 || got[0].AskedProjectID != like.ID || got[0].ProjectID != "" {
				t.Fatalf("before its code is there: %+v", got)
			}
			guest := repoCloneCaps()
			chatting(&guest)
			f.connect(t, f.addVM(t, f.agent, f.vmAsked(t)).ID, guest)
			goOn := f.createsWait(t, nil)
			f.release(t, terminalproto.VMMakeResult{})
			f.waitCreates(t, 1)
			if got := b.listed(t); len(got) != 1 || got[0].AskedProjectID != "" || got[0].ProjectID == "" || got[0].ProjectID == like.ID {
				t.Errorf("once it is there: %+v", got)
			}
			goOn()
			b.startEnds(t, id)
		})
	}
	t.Run("one that names no saved project", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{caps: vmReady, refuse: func(string) terminalproto.Body { return nil }})
		b := f.browser()
		b.startBegins(t, f.agent, inVM())
		f.waitHeld(t, 1)
		_, _, raw := b.do(t, b.cookie, "GET", "/api/v2/terminal/sessions", "")
		if strings.Contains(raw, "askedProjectId") || !strings.Contains(raw, `"repo":"acme/site"`) {
			t.Errorf("the listing: %s", raw)
		}
	})
	t.Run("one in the project itself", func(t *testing.T) {
		f := serverStarts(t, vmCloneHost{})
		b, like := f.browser(), f.savedLike(t, "acme/site")
		f.creating(refusesTheLaunch)
		b.fails(t, b.startBegins(t, f.agent, map[string]any{"where": "machine", "tool": "claude", "dir": like.Dir, "projectId": like.ID}), "folder_unavailable")
		if got := b.listed(t); len(got) != 1 || got[0].ProjectID != like.ID || got[0].AskedProjectID != "" {
			t.Errorf("the listing: %+v", got)
		}
	})
}
