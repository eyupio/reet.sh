package api

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/projectrun"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const siteTakesNoYolo = "Site does not allow YOLO. Start on Ask me instead."

// setNoYolo has a project refuse YOLO, or allow it again.
func setNoYolo(t *testing.T, st *store.Store, uid int64, id string, on bool) {
	t.Helper()
	p, err := st.FolderProjectFor(uid, id)
	if err != nil {
		t.Fatal(err)
	}
	p.NoYolo = on
	if _, err := st.UpdateFolderProjectFor(uid, p, p.Version); err != nil {
		t.Fatal(err)
	}
}

// refusedYolo checks an answer that refuses YOLO for the project.
func refusedYolo(t *testing.T, what string, code int, raw, sentence string) {
	t.Helper()
	var out struct{ Code, Field, Error string }
	if err := json.Unmarshal([]byte(raw), &out); code != http.StatusConflict || err != nil || out.Code != "project_no_yolo" || out.Field != "yolo" || out.Error != sentence {
		t.Errorf("%s: %d %s", what, code, raw)
	}
}

// noYoloFixture is a machine that takes YOLO in an account that allows it, with the project Site, which does not, at
// /home/tester/site, and Docs, which does, at /home/tester/docs.
func noYoloFixture(t *testing.T, change func(*terminalproto.Capabilities)) (f *launchAPI, site, docs store.FolderProject) {
	t.Helper()
	caps := reattachCaps()
	caps.AgentsV2, caps.Yolo, caps.With, caps.SessionMode, caps.NativeView = true, true, true, true, true
	if change != nil {
		change(&caps)
	}
	f = launchAPIFixture(t, caps)
	f.allowYOLO(t)
	save := func(p store.FolderProject) store.FolderProject {
		p.Host = f.agent.ID
		saved, err := f.st.CreateFolderProjectFor(f.uid, p)
		if err != nil {
			t.Fatal(err)
		}
		return saved
	}
	return f, save(store.FolderProject{Dir: "/home/tester/site", Name: "Site", NoYolo: true}), save(store.FolderProject{Dir: "/home/tester/docs", Name: "Docs"})
}

func TestAProjectWithoutYoloRefusesAStartOnIt(t *testing.T) {
	f, site, docs := noYoloFixture(t, nil)
	launch := func(dir string, yolo bool, extra map[string]any) map[string]any {
		body := map[string]any{"tool": "opencode", "dir": dir, "prompt": launchTestPrompt, "yolo": yolo}
		for k, v := range extra {
			body[k] = v
		}
		return launchBody(f.agent.ID, terminalbroker.ID(), body)
	}
	beside := map[string]any{"with": []map[string]any{{"projectId": site.ID, "label": "reference"}}}
	for name, c := range map[string]struct {
		dir   string
		extra map[string]any
		says  string
	}{
		"a terminal session": {site.Dir, nil, siteTakesNoYolo},
		"by its id":          {site.Dir, map[string]any{"projectId": site.ID}, siteTakesNoYolo},
		"a chat":             {site.Dir + "/web", map[string]any{"structured": true, "trust": true}, siteTakesNoYolo},
		"continued":          {site.Dir, map[string]any{"prompt": "", "resume": true}, siteTakesNoYolo},
		"beside another":     {docs.Dir, beside, "Site does not allow YOLO. Start on Ask me, or leave it out of this session."},
	} {
		code, _, raw := f.create(t, launch(c.dir, true, c.extra))
		refusedYolo(t, name, code, raw, c.says)
		held := launch(c.dir, true, c.extra)
		held["where"], held["requestId"] = "machine", cloneID()
		code, _, raw = f.do(t, f.cookie, "POST", startsPath, held)
		refusedYolo(t, name+", held", code, raw, c.says)
	}
	if sessions, _ := f.st.TerminalSessionsFor(f.uid); len(f.sent()) != 0 || len(sessions) != 0 || len(f.listed(t)) != 0 {
		t.Fatalf("a refusal left %d sessions, and the machine was asked %+v", len(sessions), f.sent())
	}
	for name, body := range map[string]map[string]any{
		"Ask me in it":     launch(site.Dir, false, nil),
		"beside it, asked": launch(docs.Dir, false, beside),
		"YOLO elsewhere":   launch(docs.Dir, true, nil),
	} {
		if code, _, raw := f.create(t, body); code != http.StatusOK {
			t.Errorf("%s: %d %s", name, code, raw)
		}
	}
}

// A start whose reply was lost is answered with the session it made, though its project has turned YOLO off since.
func TestAYoloStartMadeBeforeItsProjectRefusedItIsStillAnswered(t *testing.T) {
	f, _, docs := noYoloFixture(t, nil)
	body := launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"tool": "opencode", "dir": docs.Dir, "prompt": launchTestPrompt, "yolo": true})
	code, first, raw := f.create(t, body)
	if code != http.StatusOK {
		t.Fatal(code, raw)
	}
	setNoYolo(t, f.st, f.uid, docs.ID, true)
	if code, again, raw := f.create(t, body); code != http.StatusOK || again["id"] != first["id"] || len(f.sent()) != 1 {
		t.Fatal(code, raw, len(f.sent()))
	}
}

func TestABacklogItemOnYoloStaysEditableWhereItsProjectRefusesIt(t *testing.T) {
	f, site, _ := noYoloFixture(t, nil)
	input := map[string]any{"title": "Risky", "prompt": "Make the filters clearer", "agentId": f.agent.ID, "dir": site.Dir, "tool": "opencode", "yolo": true, "version": 0}
	code, out, raw := f.do(t, f.cookie, "POST", "/api/v2/session-backlog", input)
	if code != http.StatusCreated {
		t.Fatal(code, raw)
	}
	id := out["id"].(string)
	code, _, raw = f.do(t, f.cookie, "POST", "/api/v2/session-backlog/"+id+"/start", map[string]any{"version": 1, "prompt": "Make the filters clearer"})
	refusedYolo(t, "the item", code, raw, siteTakesNoYolo)
	if d, err := f.st.SessionDraftFor(f.uid, id); err != nil || d.PreparedPrompt != "" || !d.Yolo || len(f.sent()) != 0 {
		t.Fatalf("the item: %+v %v", d, err)
	}
}

// An agent's own mode is not reet's YOLO, and is not covered.
func TestAnAgentsOwnModeStillWorksInAProjectWithoutYolo(t *testing.T) {
	f, site, _ := noYoloFixture(t, func(caps *terminalproto.Capabilities) {
		caps.ACPAgentMode = true
		caps.ACPAgents = &[]terminalproto.ACPAgent{{Tool: "opencode", Adapter: "opencode", State: "available", MinimumVersion: "1.19.5", History: true, Approval: true, Modes: []string{"read-only", "agent"}}}
	})
	session := modeChat(t, f, map[string]any{"dir": site.Dir})
	if code, _, raw := f.do(t, f.cookie, "POST", "/api/v2/terminal/sessions/"+session+"/chat/agent-mode", map[string]string{"mode": "agent"}); code != http.StatusOK {
		t.Fatal(code, raw)
	}
}

func TestAChatsRoutesRefuseYoloForItsProject(t *testing.T) {
	yoloIn := func(p store.FolderProject) map[string]any { return map[string]any{"dir": p.Dir, "yolo": true} }
	t.Run("turned on", func(t *testing.T) {
		f, site, _ := noYoloFixture(t, nil)
		path := "/api/v2/terminal/sessions/" + modeChat(t, f, map[string]any{"dir": site.Dir}) + "/chat/approval-mode"
		code, _, raw := f.do(t, f.cookie, "POST", path, map[string]string{"mode": "yolo"})
		refusedYolo(t, "the switch", code, raw, "Site does not allow YOLO. This chat stays on Ask me.")
		if code, _, raw := f.do(t, f.cookie, "POST", path, map[string]string{"mode": "ask"}); code != http.StatusOK {
			t.Fatal(code, raw)
		}
	})
	t.Run("reconnected", func(t *testing.T) {
		f, _, docs := noYoloFixture(t, nil)
		session := lostChat(t, f, yoloIn(docs))
		setNoYolo(t, f.st, f.uid, docs.ID, true)
		code, _, raw := f.do(t, f.cookie, "POST", reattachPath(session), nil)
		refusedYolo(t, "the chat", code, raw, "Docs does not allow YOLO, and this chat was on it. Continue it on Ask me as a new session.")
		f.mu.Lock()
		defer f.mu.Unlock()
		if len(f.reattaches) != 0 {
			t.Fatalf("the machine was asked %+v", f.reattaches)
		}
	})
	t.Run("moved to the terminal", func(t *testing.T) {
		f, _, docs := noYoloFixture(t, nil)
		session := modeChat(t, f, yoloIn(docs))
		setNoYolo(t, f.st, f.uid, docs.ID, true)
		code, _, raw := f.do(t, f.cookie, "POST", modePath(session), map[string]any{"mode": "terminal"})
		refusedYolo(t, "the chat", code, raw, "Docs does not allow YOLO. Choose Ask me for this chat, then switch.")
		f.mu.Lock()
		defer f.mu.Unlock()
		if len(f.modes) != 0 {
			t.Fatalf("the machine was asked %+v", f.modes)
		}
	})
	// A message and the terminal view each say why, not that the machine is away.
	t.Run("brought back by a restart", func(t *testing.T) {
		f, site, docs := noYoloFixture(t, nil)
		session := modeChat(t, f, yoloIn(docs))
		db, err := sql.Open("sqlite", "file:"+filepath.Join(f.st.Path(), "reet.db")+"?_pragma=busy_timeout(5000)")
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		for _, change := range []string{`UPDATE terminal_sessions SET yolo_recheck=1`, `UPDATE folder_projects SET position='unread' WHERE id='` + site.ID + `'`} {
			if _, err := db.Exec(change); err != nil {
				t.Fatal(err)
			}
		}
		path := "/api/v2/terminal/sessions/" + session
		for undone, ask := range map[string]struct {
			path string
			body map[string]any
		}{
			"your message was not sent":        {path + "/chat/prompt", map[string]any{"text": "carry on"}},
			"the terminal view was not opened": {path + "/attachments", map[string]any{"cols": 80, "rows": 24, "nativeView": true}},
		} {
			code, out, raw := f.do(t, f.cookie, "POST", ask.path, ask.body)
			if code != http.StatusConflict || out["code"] != "project_no_yolo_unread" || out["error"] != "reet could not read whether this project allows YOLO, so "+undone+". Try again." {
				t.Errorf("%s: %d %s", ask.path, code, raw)
			}
		}
	})
}

func TestTheRefusalOfYoloIsTheSameFromEveryRoute(t *testing.T) {
	s := &server{}
	for code, refused := range map[string]*terminalbroker.ProjectNoYoloError{
		"project_no_yolo":        {Sentence: siteTakesNoYolo},
		"project_no_yolo_unread": {Sentence: "reet could not read it.", Unread: true},
	} {
		for name, answer := range map[string]func(http.ResponseWriter){
			"create":   func(w http.ResponseWriter) { s.terminalCreateError(w, refused, 1, "", "opencode") },
			"ticket":   func(w http.ResponseWriter) { terminalError(w, refused) },
			"chat":     func(w http.ResponseWriter) { s.terminalChatError(w, refused) },
			"mode":     func(w http.ResponseWriter) { s.terminalSessionModeError(w, refused) },
			"reattach": func(w http.ResponseWriter) { s.terminalReattachError(w, refused) },
		} {
			w := httptest.NewRecorder()
			answer(w)
			var out struct{ Code, Field, Error string }
			if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != http.StatusConflict || out.Code != code || out.Field != "yolo" || out.Error != refused.Sentence {
				t.Errorf("%s: %d %s", name, w.Code, w.Body)
			}
		}
	}
}

// yoloInVM asks for YOLO in a new VM, for the saved project like or, with "", for acme/site by its name.
func yoloInVM(like string) map[string]any {
	ask := inVM()
	ask["yolo"] = true
	if like != "" {
		ask["projectId"] = like
		delete(ask, "repo")
	}
	return ask
}

func TestAYoloStartInANewVMIsRefusedBeforeTheVMIsMade(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: copying, guest: takesYOLO})
	b := f.browser()
	b.allowYOLO(t)
	like := f.savedLike(t, "acme/site")
	setNoYolo(t, f.st, f.uid, like.ID, true)
	copied := yoloInVM(like.ID)
	copied["from"] = "folder"
	for name, ask := range map[string]map[string]any{"its project": yoloInVM(like.ID), "a copy of its folder": copied, "its repository by name": yoloInVM("")} {
		code, _, raw := b.do(t, b.cookie, "POST", startsPath, launchBody(f.agent, cloneID(), ask))
		refusedYolo(t, name, code, raw, "site does not allow YOLO. Start on Ask me instead.")
	}
	if sent := f.sentRequests(); len(sent) != 0 || len(b.listed(t)) != 0 {
		t.Fatalf("the machines were asked %+v", sent)
	}
	// Another project of the same repository, which allows YOLO, is not held to this one's rule: neither before its VM is
	// made nor in it.
	other, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent, Dir: browseTestHome + "/fork", Name: "fork", IsRepo: true, Origin: "acme/site"})
	if err != nil {
		t.Fatal(err)
	}
	if got := b.startEnds(t, b.startBegins(t, f.agent, yoloInVM(other.ID))); got.State != "started" || !got.Launch.Yolo {
		t.Fatalf("the other project's start: %+v", got)
	}
}

// While a setting cannot be read no VM is made on a guess.
func TestAYoloStartInANewVMIsRefusedWhileTheSettingIsUnread(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady})
	b := f.browser()
	b.allowYOLO(t)
	held, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent, Dir: browseTestHome + "/held", Name: "held", NoYolo: true})
	if err != nil {
		t.Fatal(err)
	}
	like := f.savedLike(t, "acme/site")
	f.likeRow(t, held.ID, "position='unread'")
	code, out, raw := b.do(t, b.cookie, "POST", startsPath, launchBody(f.agent, cloneID(), yoloInVM(like.ID)))
	if code != http.StatusConflict || out["code"] != "project_no_yolo_unread" || len(f.sentRequests()) != 0 {
		t.Fatal(code, raw)
	}
}

// The setting turned on while the VM is made: its person is asked, as when the account's setting changes then.
func TestAStartWhoseProjectRefusesYoloMeanwhileAsks(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady, refuse: func(string) terminalproto.Body { return nil }})
	b := f.browser()
	b.allowYOLO(t)
	like := f.savedLike(t, "acme/site")
	id := b.startBegins(t, f.agent, yoloInVM(like.ID))
	f.waitHeld(t, 1)
	setNoYolo(t, f.st, f.uid, like.ID, true)
	vm, guest := f.addVM(t, f.agent, f.vmAsked(t)), repoCloneCaps()
	takesYOLO(&guest)
	f.connect(t, vm.ID, guest)
	f.release(t, terminalproto.VMMakeResult{})
	b.pausesOn(t, id, "yolo", "site does not allow YOLO. Start on Ask me instead.", "machine done, code done, skills done, agent paused")
	if status, _, raw := b.replies(t, id, "yolo"); status != http.StatusOK {
		t.Fatal(status, raw)
	}
	got, creates := b.startEnds(t, id), f.createsSent()
	if got.State != "started" || len(creates) != 1 || creates[0].Yolo {
		t.Fatalf("once answered: %+v, asked for %+v", got, creates)
	}
}

// One that cannot be read meanwhile fails the start: nothing says that YOLO is what stands in its way.
func TestAStartWhoseProjectsSettingIsUnreadMeanwhileFails(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady, refuse: func(string) terminalproto.Body { return nil }})
	b := f.browser()
	b.allowYOLO(t)
	like := f.savedLike(t, "acme/site")
	held, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent, Dir: browseTestHome + "/held", Name: "held"})
	if err != nil {
		t.Fatal(err)
	}
	id := b.startBegins(t, f.agent, yoloInVM(like.ID))
	f.waitHeld(t, 1)
	vm, guest := f.addVM(t, f.agent, f.vmAsked(t)), repoCloneCaps()
	takesYOLO(&guest)
	f.connect(t, vm.ID, guest)
	f.creating(nil)
	f.likeRow(t, held.ID, "no_yolo=1, position='unread'")
	f.release(t, terminalproto.VMMakeResult{})
	if got := b.startEnds(t, id); got.State != "failed" || got.Code != "project_no_yolo_unread" || len(f.createsSent()) != 0 {
		t.Fatalf("%+v", got)
	}
}

// A VM that is asleep is woken, and then its person is asked.
func TestAYoloStartInASleepingVMAsksForItsProject(t *testing.T) {
	quickLooks(t)
	f, vm, _ := keptVM(t, vmAgainCaps())
	b := f.browser()
	b.allowYOLO(t)
	if _, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent, Dir: browseTestHome + "/held", Name: "Held", IsRepo: true, Origin: "acme/site", NoYolo: true}); err != nil {
		t.Fatal(err)
	}
	f.answering(func(terminalproto.Body) terminalproto.Body {
		guest := cloneRemoveCaps()
		takesYOLO(&guest)
		f.connect(t, vm.ID, guest)
		return terminalproto.VMMakeResult{}
	})
	id := b.startBegins(t, vm.ID, map[string]any{"where": "machine", "tool": "claude", "dir": "/home/tester/app", "yolo": true})
	b.pausesOn(t, id, "yolo", "Held does not allow YOLO. Start on Ask me instead.", "machine done, code done, agent paused")
	if makes := f.vmMakesSent(); len(makes) != 1 || !makes[0].Again {
		t.Fatalf("the host was asked %+v", makes)
	}
}

// The host makes the VM and its answer is lost: what the VM was made from is on record all the same.
func TestAVMWhoseMakingWasNeverAnsweredKeepsItsSourcesRule(t *testing.T) {
	var f *browseAPI
	f = vmCloneFixture(t, vmCloneHost{caps: copying, refuse: func(name string) terminalproto.Body {
		guest := repoCloneCaps()
		takesYOLO(&guest)
		f.connect(t, f.addVM(t, f.agent, name).ID, guest)
		return nil
	}})
	b := f.browser()
	b.allowYOLO(t)
	like := f.savedLike(t, "")
	setNoYolo(t, f.st, f.uid, like.ID, true)
	code, out := f.postLike(t, map[string]any{"like": like.ID, "vm": true, "from": "folder"})
	if code != http.StatusAccepted {
		t.Fatal(code, out)
	}
	f.waitHeld(t, 1)
	f.peers[f.agent].Close()
	if done := f.waitClone(t, out["cloneId"].(string)); done["code"] != "vm_unknown" {
		t.Fatal(done)
	}
	code, _, raw := b.create(t, launchBody(f.onlyVM(t).ID, terminalbroker.ID(), map[string]any{"tool": "claude", "dir": "/home/ubuntu/site", "prompt": launchTestPrompt, "yolo": true}))
	refusedYolo(t, "in the VM", code, raw, "site does not allow YOLO. Start on Ask me instead.")
}

// Without a record of what a VM is made from, none is made.
func TestNoVMIsMadeWhenItsSourceCannotBeRecorded(t *testing.T) {
	f := vmCloneFixture(t, vmCloneHost{})
	db, err := sql.Open("sqlite", "file:"+filepath.Join(f.st.Path(), "reet.db")+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`CREATE TRIGGER no_record BEFORE INSERT ON vm_making BEGIN SELECT RAISE(ABORT,'disk fault'); END`); err != nil {
		t.Fatal(err)
	}
	if out := f.vmClone(t); out["state"] != "failed" || out["sentence"] != "reet could not record the new VM just now, so none was made. Try again." || len(f.sentRequests()) != 0 {
		t.Fatal(out)
	}
}

// Trying again makes a new VM for the same project, whose rule may have come since.
func TestTryAgainInANewVMKeepsItsProjectsRule(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady, guest: takesYOLO})
	b := f.browser()
	b.allowYOLO(t)
	like := f.savedLike(t, "acme/site")
	f.creating(refusesTheLaunch)
	id := b.startBegins(t, f.agent, yoloInVM(like.ID))
	b.fails(t, id, "folder_unavailable")
	if code, out := f.destroy(t, f.onlyVM(t).ID); code != http.StatusOK {
		t.Fatal(code, out)
	}
	f.likeRow(t, like.ID, "no_yolo=1, default_yolo=0")
	status, _, raw := b.again(t, id, cloneID(), "")
	refusedYolo(t, "the next try", status, raw, "site does not allow YOLO. Start on Ask me instead.")
	if made := len(f.vmMakesSent()); made != 1 {
		t.Fatalf("%d VMs were asked for", made)
	}
}

// The code stays in the VM when the VM's own project is moved or removed, and so does the rule of where it came from.
func TestAVMKeepsItsSourcesRuleWithoutItsOwnProject(t *testing.T) {
	for name, ask := range map[string]map[string]any{"a clone": {}, "a copy": {"from": "folder"}, "by its repository's name": {"repo": "acme/site"}} {
		t.Run(name, func(t *testing.T) {
			f := vmCloneFixture(t, vmCloneHost{caps: copying, guest: takesYOLO})
			b := f.browser()
			b.allowYOLO(t)
			like := f.savedLike(t, "acme/site")
			ask["vm"] = true
			if ask["repo"] == nil {
				ask["like"] = like.ID
			} else {
				ask["host"] = f.agent
			}
			code, out := f.postLike(t, ask)
			if code != http.StatusAccepted {
				t.Fatal(code, out)
			}
			if out = f.waitClone(t, out["cloneId"].(string)); out["state"] != "done" {
				t.Fatal(out)
			}
			vm := f.onlyVM(t)
			setNoYolo(t, f.st, f.uid, like.ID, true)
			if ask["repo"] == nil {
				// The original's repository is forgotten too, as when it moves: only its id is left to go by.
				f.likeRow(t, like.ID, "remote=''")
			}
			start := func(what string) {
				t.Helper()
				code, _, raw := b.create(t, launchBody(vm.ID, terminalbroker.ID(), map[string]any{"tool": "claude", "dir": "/home/ubuntu/elsewhere", "prompt": launchTestPrompt, "yolo": true}))
				refusedYolo(t, what, code, raw, "site does not allow YOLO. Start on Ask me instead.")
			}
			start("with its project")
			own := out["project"].(map[string]any)["id"].(string)
			if err := f.st.DeleteFolderProjectFor(f.uid, own, 0); err != nil {
				t.Fatal(err)
			}
			start("without it")
			setNoYolo(t, f.st, f.uid, like.ID, false)
			if code, _, raw := b.create(t, launchBody(vm.ID, terminalbroker.ID(), map[string]any{"tool": "claude", "dir": "/home/ubuntu/elsewhere", "prompt": launchTestPrompt, "yolo": true})); code != http.StatusOK {
				t.Fatalf("once it allows YOLO again: %d %s", code, raw)
			}
		})
	}
}

func TestAYoloStartInSeveralProjectsKeepsEachProjectsRule(t *testing.T) {
	const runs = "/api/v2/folder-projects/runs"
	f := runMachineFixture(t)
	f.allowYOLO(t)
	ids := f.folders(t, "/home/tester/site", "/home/tester/api")
	yolo := func() map[string]any {
		body := selectionBody(terminalbroker.ID(), ids)
		body["yolo"] = true
		return body
	}
	setNoYolo(t, f.st, f.uid, ids[1], true)
	refused := yolo()
	code, _, raw := f.do(t, f.cookie, "POST", runs, refused)
	refusedYolo(t, "the start", code, raw, "api does not allow YOLO, so nothing was started. Choose Ask me, or leave it out.")
	if saved, err := f.st.SelectionRunForRequest(f.uid, refused["requestId"].(string)); err != nil || saved || len(f.creates()) != 0 {
		t.Fatal(saved, err, len(f.creates()))
	}
	setNoYolo(t, f.st, f.uid, ids[1], false)

	f.decide = func(in terminalproto.Create) terminalproto.Body {
		if strings.HasSuffix(in.Dir, "/api") {
			return terminalproto.Result{Code: terminalproto.Capacity}
		}
		return nil
	}
	taken := yolo()
	code, out, raw := f.do(t, f.cookie, "POST", runs, taken)
	if code != http.StatusCreated {
		t.Fatal(code, raw)
	}
	runID := out["id"].(string)
	f.settled(t, runID, notRunning)
	setNoYolo(t, f.st, f.uid, ids[1], true)
	if code, again, raw := f.do(t, f.cookie, "POST", runs, taken); code != http.StatusOK || again["id"] != runID {
		t.Fatalf("the same request again: %d %s", code, raw)
	}
	f.mu.Lock()
	f.decide = nil
	f.mu.Unlock()
	sent := len(f.creates())
	retry := func(want string) {
		t.Helper()
		if code, _, raw := f.do(t, f.cookie, "POST", runs+"/"+runID+"/members/1/retry", map[string]any{}); code >= 300 {
			t.Fatal(code, raw)
		}
		if run := f.settled(t, runID, notRunning); run.Members[1].Code != want || len(f.creates()) != sent {
			t.Fatalf("%+v", run.Members)
		}
	}
	retry(projectrun.CodeProjectNoYolo)
	if says := runMemberSentence(store.RunMemberFailed, projectrun.CodeProjectNoYolo); says != "This project does not allow YOLO. Start a new session in it on Ask me." {
		t.Fatal(says)
	}

	// Unread: a member and a new start are refused, and neither claims that a project has the setting.
	b := &browseAPI{st: f.st, uid: f.uid}
	held, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent.ID, Dir: "/home/tester/held", Name: "held", NoYolo: true})
	if err != nil {
		t.Fatal(err)
	}
	b.likeRow(t, held.ID, "position='unread'")
	retry(projectrun.CodeProjectNoYoloUnread)
	if says := runMemberSentence(store.RunMemberFailed, projectrun.CodeProjectNoYoloUnread); !strings.HasPrefix(says, "reet could not read whether this project allows YOLO") {
		t.Fatal(says)
	}
	unread := func(what string, body map[string]any) {
		t.Helper()
		if code, out, raw := f.do(t, f.cookie, "POST", runs, body); code != http.StatusConflict || out["code"] != "project_no_yolo_unread" || len(f.creates()) != sent {
			t.Fatalf("%s: %d %s", what, code, raw)
		}
	}
	unread("the setting", yolo())
	// One of the chosen projects cannot be read itself. It is not left to the start to find out.
	b.likeRow(t, held.ID, "position=9, no_yolo=0")
	setNoYolo(t, f.st, f.uid, ids[1], false)
	b.likeRow(t, ids[0], "position='unread'")
	unread("a chosen project", yolo())
	// A project that is not there is the start's own refusal.
	gone := yolo()
	gone["projectIds"] = []string{ids[1], strings.Repeat("0", 32)}
	if code, out, raw := f.do(t, f.cookie, "POST", runs, gone); code != http.StatusNotFound || out["code"] != "project_not_found" {
		t.Fatal(code, raw)
	}
}

func TestNoYoloIsAProjectSetting(t *testing.T) {
	f, _, docs := noYoloFixture(t, nil)
	audited := func(action string) map[string]any {
		t.Helper()
		events, err := f.st.ListEventsFor(f.uid, 100, "")
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range events { // the newest is first
			if e.Action == action {
				detail := map[string]any{}
				if err := json.Unmarshal([]byte(e.Detail), &detail); err != nil {
					t.Fatal(err)
				}
				return detail
			}
		}
		t.Fatalf("no %s was audited", action)
		return nil
	}
	conflict := func(what string, code int, out map[string]any, raw string) {
		t.Helper()
		if code != 422 || out["code"] != "yolo_conflict" || out["field"] != "defaultYolo" || out["error"] != "This project does not allow YOLO, so its sessions cannot open with it. Choose Ask me under Approvals." {
			t.Errorf("%s: %d %s", what, code, raw)
		}
	}
	add := func(dir string, extra map[string]any) (int, map[string]any, string) {
		body := map[string]any{"host": f.agent.ID, "dir": dir}
		for k, v := range extra {
			body[k] = v
		}
		return f.do(t, f.cookie, "POST", "/api/v2/folder-projects", body)
	}
	code, out, raw := add("/home/tester/both", map[string]any{"noYolo": true, "defaultYolo": true})
	conflict("added with both", code, out, raw)
	if code, out, raw := add("/home/tester/one", map[string]any{"noYolo": true}); code != http.StatusCreated || out["noYolo"] != true || audited("project-add")["noYolo"] != true {
		t.Fatal(code, raw)
	}
	if code, out, raw := add("/home/tester/two", nil); code != http.StatusCreated || out["noYolo"] != nil || audited("project-add")["noYolo"] != nil {
		t.Fatal(code, raw)
	}

	patch := func(body map[string]any) (int, map[string]any, string) {
		t.Helper()
		return f.do(t, f.cookie, "PATCH", "/api/v2/folder-projects/"+docs.ID, body)
	}
	if code, out, raw := patch(map[string]any{"defaultYolo": true}); code != http.StatusOK || out["defaultYolo"] != true {
		t.Fatal(code, raw)
	}
	code, out, raw = patch(map[string]any{"noYolo": true, "defaultYolo": true})
	conflict("both", code, out, raw)
	if code, out, raw := patch(map[string]any{"noYolo": true}); code != http.StatusOK || out["noYolo"] != true || out["defaultYolo"] != false || audited("project-update")["noYolo"] != true {
		t.Fatal(code, raw)
	}
	code, out, raw = patch(map[string]any{"defaultYolo": true})
	conflict("the default later", code, out, raw)
	if code, out, raw := patch(map[string]any{"name": "Guides"}); code != http.StatusOK || out["noYolo"] != true || audited("project-update")["noYolo"] != nil {
		t.Fatal(code, raw)
	}
	if code, out, raw := f.do(t, f.cookie, "GET", "/api/v2/folder-projects/"+docs.ID, nil); code != http.StatusOK || out["noYolo"] != true {
		t.Fatal(code, raw)
	}
	if code, out, raw := patch(map[string]any{"noYolo": false, "defaultYolo": true}); code != http.StatusOK || out["noYolo"] != nil || out["defaultYolo"] != true || audited("project-update")["noYolo"] != false {
		t.Fatal(code, raw)
	}
}

// Factory's own launch gives the project's sentence, and starts there on Ask me.
func TestFactorysLaunchKeepsTheProjectsYoloRule(t *testing.T) {
	f, site, _ := noYoloFixture(t, nil)
	start := func(yolo bool) error {
		_, _, err := (outcomeStarter{f.srv.s}).StartOutcomeSession(t.Context(), f.uid, gaffer.OutcomeLaunch{
			AgentID: f.agent.ID, RequestID: terminalbroker.ID(), Title: "Export API", Tool: "opencode", Dir: site.Dir, Trust: true, Yolo: yolo, Prompt: "Add the CSV export endpoint."})
		return err
	}
	if err := start(true); err == nil || err.Error() != siteTakesNoYolo || len(f.sent()) != 0 {
		t.Fatal(err)
	}
	if err := start(false); err != nil {
		t.Fatal(err)
	}
}

// What an MCP client or Gaffer starts is never on YOLO, so the setting does not stop it.
func TestStartsByMCPAndGafferStillWorkWithoutYolo(t *testing.T) {
	f := serverStarts(t, vmCloneHost{caps: vmReady})
	like := f.savedLike(t, "acme/site")
	setNoYolo(t, f.st, f.uid, like.ID, true)
	for i, by := range []string{"mcp", "gaffer"} {
		got := f.startAndWait(t, sessionStartInput{RequestID: strings.Repeat(string(rune('1'+i)), 32), Machine: "STUDIO", ProjectID: like.ID, Tool: "opencode", Prompt: "Tidy the README", By: by})
		if got.State != "started" {
			t.Errorf("%s: %+v", by, got)
		}
	}
	for _, c := range f.createsSent() {
		if c.Yolo {
			t.Errorf("asked for %+v", c)
		}
	}
}
