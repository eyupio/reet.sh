package store

import (
	"sync"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func allowYolo(t *testing.T, s *Store, uid int64, id string, allow bool) FolderProject {
	t.Helper()
	p, err := s.FolderProjectFor(uid, id)
	if err != nil {
		t.Fatal(err)
	}
	p.NoYolo = !allow
	if p, err = s.UpdateFolderProjectFor(uid, p, 0); err != nil {
		t.Fatal(err)
	}
	return p
}

// wantNoYolo asks the rule and expects the project of that name, "" for none.
func wantNoYolo(t *testing.T, s *Store, uid int64, what, agent, projectID, dir, want string) {
	t.Helper()
	p, err := s.NoYoloProjectFor(uid, agent, projectID, dir)
	expectRule(t, what, p, err, want)
}

func expectRule(t *testing.T, what string, p *FolderProject, err error, want string) {
	t.Helper()
	got := ""
	if p != nil {
		got = p.Name
	}
	if err != nil || got != want {
		t.Errorf("%s: %q, want %q (%v)", what, got, want, err)
	}
}

// madeFrom records what a VM was made from, as its enrolment does.
func madeFrom(t *testing.T, s *Store, vm, project, repo string) {
	t.Helper()
	if _, err := s.db.Exec(`UPDATE sync_agents SET source_project_id=?,source_repo=? WHERE id=?`, project, repo, vm); err != nil {
		t.Fatal(err)
	}
}

func TestNoYoloIsOffInAnOlderDatabase(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	uid := projectUser(t, s, "a")
	host, copied := vmUnder(t, s, uid)
	cloned, _ := vmNamed(t, s, uid, host, "vm-2")
	learned, _ := vmNamed(t, s, uid, host, "vm-3")
	site := mustFP(t, s, uid, FolderProject{Host: host.ID, Dir: "/site", Name: "Site", IsRepo: true, DefaultYolo: true, Remote: "acme/site"})
	// Cloned beside the copy: it is not what the VM was made from.
	mustFP(t, s, uid, FolderProject{Host: copied.ID, Dir: "/home/ubuntu/late", Name: "Late", IsRepo: true, Origin: "acme/late"})
	mustFP(t, s, uid, FolderProject{Host: copied.ID, Dir: "/home/ubuntu/site", Name: "Copy", IsRepo: true, CopiedFrom: site.ID})
	mustFP(t, s, uid, FolderProject{Host: cloned.ID, Dir: "/home/ubuntu/api", Name: "Clone", IsRepo: true, Origin: "acme/api", Cloned: true})
	docs := mustFP(t, s, uid, FolderProject{Host: learned.ID, Dir: "/home/ubuntu/docs", Name: "Docs", IsRepo: true})
	if err := s.SetFolderProjectRemoteFor(uid, docs.ID, docs.Host, docs.Dir, "acme/docs", 1); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`ALTER TABLE folder_projects DROP COLUMN no_yolo`, `ALTER TABLE terminal_sessions DROP COLUMN yolo_recheck`,
		`ALTER TABLE sync_agents DROP COLUMN source_project_id`, `ALTER TABLE sync_agents DROP COLUMN source_repo`,
		`ALTER TABLE vm_making DROP COLUMN project_id`, `ALTER TABLE vm_making DROP COLUMN repo`,
	} {
		if _, err := s.db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	s.Close()
	source := func(id string) (project, repo string) {
		t.Helper()
		if err := s.db.QueryRow(`SELECT source_project_id,source_repo FROM sync_agents WHERE id=?`, id).Scan(&project, &repo); err != nil {
			t.Fatal(err)
		}
		return project, repo
	}
	for i := range 2 {
		if s, err = Open(dir); err != nil {
			t.Fatal("reopen", i, err)
		}
		if got, err := s.FolderProjectFor(uid, site.ID); err != nil || got.NoYolo || !got.DefaultYolo {
			t.Fatalf("open %d: %+v %v", i, got, err)
		}
		if p, r := source(copied.ID); p != site.ID || r != "" {
			t.Errorf("open %d: the copy's source: %q %q", i, p, r)
		}
		if p, r := source(cloned.ID); p != "" || r != "acme/api" {
			t.Errorf("open %d: the clone's source: %q %q", i, p, r)
		}
		if p, r := source(learned.ID); p != "" || r != "acme/docs" {
			t.Errorf("open %d: the source of a clone whose repository was learned: %q %q", i, p, r)
		}
		if err := s.VMMaking(uid, host.ID, "vm-9", site.ID, "acme/site"); err != nil {
			t.Errorf("open %d: %v", i, err)
		}
		if p, r := source(host.ID); p != "" || r != "" {
			t.Errorf("open %d: a machine has a source: %q %q", i, p, r)
		}
		s.Close()
	}
}

func TestNoYoloIsKeptByOtherEditsAndClearsTheDefault(t *testing.T) {
	s := newStore(t)
	uid := projectUser(t, s, "a")
	if p := mustFP(t, s, uid, FolderProject{Host: "h", Dir: "/new", NoYolo: true, DefaultYolo: true}); !p.NoYolo || p.DefaultYolo {
		t.Fatalf("created: %+v", p)
	}
	stale := mustFP(t, s, uid, FolderProject{Host: "h", Dir: "/a", DefaultYolo: true})
	if p := allowYolo(t, s, uid, stale.ID, false); !p.NoYolo || p.DefaultYolo {
		t.Fatalf("turned on: %+v", p)
	}
	// Neither an edit that leaves it out, one that asks for YOLO by default as read before, nor a move takes it off.
	stale.Dir = "/b"
	saved, before, err := s.PatchFolderProjectFor(uid, stale, 0, false, false, false)
	if err != nil || !saved.NoYolo || saved.DefaultYolo || !before.NoYolo {
		t.Fatalf("a stale edit: %+v, before %+v, %v", saved, before, err)
	}
	if p, err := s.FolderProjectFor(uid, stale.ID); err != nil || !p.NoYolo || p.DefaultYolo || p.Dir != "/b" {
		t.Fatalf("stored: %+v %v", p, err)
	}
	if p := allowYolo(t, s, uid, stale.ID, true); p.NoYolo {
		t.Fatal("it was not turned off")
	}
}

func TestTwoEditsAtOnceCannotLeaveYoloTheDefaultWhereItIsRefused(t *testing.T) {
	s := newStore(t)
	uid := projectUser(t, s, "a")
	read := mustFP(t, s, uid, fp("h", "/a"))
	refuse, byDefault := read, read
	refuse.NoYolo, byDefault.DefaultYolo = true, true
	var wg sync.WaitGroup
	for _, edit := range []struct {
		p    FolderProject
		sets bool
	}{{refuse, true}, {byDefault, false}} {
		wg.Go(func() {
			if _, _, err := s.PatchFolderProjectFor(uid, edit.p, 0, false, false, edit.sets); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if p, err := s.FolderProjectFor(uid, read.ID); err != nil || !p.NoYolo || p.DefaultYolo {
		t.Fatalf("%+v %v", p, err)
	}
}

func TestTheNoYoloRuleOnAMachine(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	other, _ := terminalAgent(t, s, uid, "server")
	site := mustFP(t, s, uid, FolderProject{Host: a.ID, Dir: "/work/site", Name: "Site", IsRepo: true})
	free := mustFP(t, s, uid, FolderProject{Host: a.ID, Dir: "/work", Name: "Work"})
	home := mustFP(t, s, uid, FolderProject{Host: other.ID, Dir: "/home/tester", Name: "Home"})
	made := func(dir, project, token, repo string) string {
		t.Helper()
		session, _, err := s.ReserveTerminalCreateFor(uid, a.ID, syncID(), c.Generation, terminalproto.Create{Title: "T", Cols: 80, Rows: 24, Dir: dir, ProjectID: project, Worktree: token, Project: "p", Tool: "claude"})
		if err != nil {
			t.Fatal(err)
		}
		at := "/home/tester/.reet/worktrees/p/" + repo + "/" + token
		if err := s.RecordTerminalWorktreeFor(uid, a.ID, session.ID, at, repo); err != nil {
			t.Fatal(err)
		}
		return at
	}
	tree := made(site.Dir, site.ID, "0123456789abcdef", "site")
	linked := made(site.Dir, "", "0123456789abcdee", "elsewhere") // the folder is a link, so the worktree has another name
	const unknown = "/home/tester/.reet/worktrees/p/site/0123456789abcded"

	wantNoYolo(t, s, uid, "nobody turned it on", a.ID, site.ID, site.Dir, "")
	allowYolo(t, s, uid, site.ID, false)
	allowYolo(t, s, uid, home.ID, false)
	for _, c := range []struct{ what, agent, project, dir, want string }{
		{"its folder", a.ID, "", "/work/site", "Site"},
		{"its folder, written otherwise", a.ID, "", "/work/site/../site/", "Site"},
		{"inside it", a.ID, free.ID, "/work/site/web", "Site"},
		{"the folder above, another project", a.ID, free.ID, "/work", ""},
		{"a folder with a longer name", a.ID, "", "/work/site2", ""},
		{"its worktree", a.ID, "", tree, "Site"},
		{"in its worktree", a.ID, "", tree + "/web", "Site"},
		{"a worktree of a link", a.ID, "", linked, "Site"},
		{"a worktree reet has no record of", a.ID, "", unknown, "Site"},
		{"another repository's worktree", a.ID, "", "/home/tester/.reet/worktrees/p/docs/0123456789abcdec", ""},
		{"the same folder on another machine", other.ID, "", "/work/site", ""},
		{"no folder, where home is a project", other.ID, "", "", "Home"},
		{"no folder", a.ID, "", "", ""},
		{"named, from a folder it has left", a.ID, site.ID, "/old/site", "Site"},
		{"a machine reet does not have", "nope", "", "/work/site", ""},
	} {
		wantNoYolo(t, s, uid, c.what, c.agent, c.project, c.dir, c.want)
	}
	// The project moves: the worktrees of its sessions are still its own.
	site, _ = s.FolderProjectFor(uid, site.ID)
	site.Dir = "/moved/project"
	if _, err := s.UpdateFolderProjectFor(uid, site, 0); err != nil {
		t.Fatal(err)
	}
	wantNoYolo(t, s, uid, "an old worktree of a moved project", a.ID, "", tree, "Site")
	wantNoYolo(t, s, uid, "in an old worktree of a moved project", a.ID, "", tree+"/web", "Site")
	wantNoYolo(t, s, uid, "beside an old worktree of a moved project", a.ID, "", tree+"0", "")
	wantNoYolo(t, s, uid, "the folder it left", a.ID, "", "/work/site", "")
	wantNoYolo(t, s, projectUser(t, s, "other"), "another account", a.ID, site.ID, "/moved/project", "")

	if _, err := s.db.Exec(`ALTER TABLE folder_projects RENAME TO hidden`); err != nil {
		t.Fatal(err)
	}
	if p, err := s.NoYoloProjectFor(uid, a.ID, "", "/work"); err == nil {
		t.Error("a rule that cannot be read says it allows YOLO:", p)
	}
	if p, err := s.NoYoloVMSourceFor(uid, a.ID, "", "acme/site"); err == nil {
		t.Error("a rule that cannot be read allows YOLO in a VM:", p)
	}
}

// A VM keeps the rule of the project it was made from whatever becomes of its own project, and both answers are live.
func TestAVMKeepsTheNoYoloRuleOfItsSource(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	host, copied := vmUnder(t, s, uid)
	cloned, _ := vmNamed(t, s, uid, host, "vm-2")
	unrelated, _ := vmNamed(t, s, uid, host, "vm-3")
	site := mustFP(t, s, uid, FolderProject{Host: host.ID, Dir: "/site", Name: "Site", IsRepo: true, Origin: "acme/site"})
	copyProject := mustFP(t, s, uid, FolderProject{Host: copied.ID, Dir: "/home/ubuntu/site", Name: "Copy", IsRepo: true, CopiedFrom: site.ID})
	cloneProject := mustFP(t, s, uid, FolderProject{Host: cloned.ID, Dir: "/home/ubuntu/site", Name: "Clone", IsRepo: true, Origin: "acme/site", Cloned: true})
	for _, vm := range []SyncAgent{copied, cloned} {
		madeFrom(t, s, vm.ID, site.ID, "acme/site")
	}
	madeFrom(t, s, unrelated.ID, "", "acme/docs")
	both := func(what, want string) {
		t.Helper()
		wantNoYolo(t, s, uid, what+": the copy", copied.ID, "", "/home/ubuntu", want)
		wantNoYolo(t, s, uid, what+": the clone", cloned.ID, "", "/home/ubuntu/site", want)
		wantNoYolo(t, s, uid, what+": an unrelated VM", unrelated.ID, "", "/home/ubuntu/site", "")
	}
	both("off", "")
	allowYolo(t, s, uid, site.ID, false)
	both("turned on later", "Site")
	copyProject.Dir, cloneProject.Dir = "/home/ubuntu/a", "/home/ubuntu/b"
	for _, p := range []FolderProject{copyProject, cloneProject} {
		if _, err := s.UpdateFolderProjectFor(uid, p, 0); err != nil {
			t.Fatal(err)
		}
	}
	both("the VM's project moved", "Site")
	for _, p := range []FolderProject{copyProject, cloneProject} {
		if err := s.DeleteFolderProjectFor(uid, p.ID, 0); err != nil {
			t.Fatal(err)
		}
	}
	both("the VM's project removed", "Site")
	// The original loses its GitHub name with its folder, and its machine gets another name.
	site, _ = s.FolderProjectFor(uid, site.ID)
	site.Dir = "/elsewhere"
	if site, err := s.UpdateFolderProjectFor(uid, site, 0); err != nil || site.Repo() != "" {
		t.Fatal(site.Repo(), err)
	}
	if err := s.MergeMachinesFor(uid, "studio", "workshop"); err != nil {
		t.Fatal(err)
	}
	both("the original moved", "Site")
	allowYolo(t, s, uid, site.ID, true)
	both("turned off", "")
}

// A VM has its source from the moment it enrols, as the server may never hear that it was made.
func TestAVMEnrolsWithTheSourceItsStartRecorded(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	host, byHand := vmUnder(t, s, uid)
	site := mustFP(t, s, uid, FolderProject{Host: host.ID, Dir: "/site", Name: "Site", IsRepo: true, NoYolo: true})
	mustFP(t, s, uid, FolderProject{Host: host.ID, Dir: "/api", Name: "API", IsRepo: true, Origin: "acme/api", NoYolo: true})
	for _, m := range []struct{ name, project, repo string }{{"vm-2", site.ID, ""}, {"vm-3", "", "acme/api"}, {"vm-4", "", ""}} {
		if err := s.VMMaking(uid, host.ID, m.name, m.project, m.repo); err != nil {
			t.Fatal(err)
		}
	}
	for name, want := range map[string]string{"vm-2": "Site", "vm-3": "API", "vm-4": "", "vm-5": ""} {
		vm, _ := vmNamed(t, s, uid, host, name)
		if err := s.VMMade(uid, host.ID, name); err != nil {
			t.Fatal(err)
		}
		wantNoYolo(t, s, uid, name, vm.ID, "", "/home/ubuntu", want)
	}
	wantNoYolo(t, s, uid, "made by hand", byHand.ID, "", "/home/ubuntu", "")
}

// A second repository in a VM keeps its own project's rule beside that of what the VM was made from.
func TestARepositoryClonedIntoAVMLaterKeepsItsRule(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	host, vm := vmUnder(t, s, uid)
	free := mustFP(t, s, uid, FolderProject{Host: host.ID, Dir: "/free", Name: "Free", IsRepo: true})
	mustFP(t, s, uid, FolderProject{Host: host.ID, Dir: "/twin", Name: "Twin", IsRepo: true, Origin: "acme/free", NoYolo: true})
	mustFP(t, s, uid, FolderProject{Host: host.ID, Dir: "/held", Name: "Held", IsRepo: true, Origin: "acme/held", NoYolo: true})
	madeFrom(t, s, vm.ID, free.ID, "")
	// The folder that was copied has its repository learned since, there and in the VM, and is still not its twin.
	own := mustFP(t, s, uid, FolderProject{Host: vm.ID, Dir: "/home/ubuntu/free", Name: "Copy", IsRepo: true, CopiedFrom: free.ID})
	for _, p := range []FolderProject{free, own} {
		if err := s.SetFolderProjectRemoteFor(uid, p.ID, p.Host, p.Dir, "acme/free", 1); err != nil {
			t.Fatal(err)
		}
	}
	wantNoYolo(t, s, uid, "its own code", vm.ID, own.ID, own.Dir, "")
	if _, err := s.db.Exec(`UPDATE folder_projects SET copied_from='' WHERE id=?`, own.ID); err != nil {
		t.Fatal(err)
	}
	wantNoYolo(t, s, uid, "its own code, moved in the VM", vm.ID, own.ID, own.Dir, "")
	late := mustFP(t, s, uid, FolderProject{Host: vm.ID, Dir: "/home/ubuntu/held", Name: "Clone", IsRepo: true, Origin: "Acme/Held", Cloned: true})
	wantNoYolo(t, s, uid, "a second repository", vm.ID, late.ID, late.Dir, "Held")
}

// A rule that cannot be read allows nothing, whichever part of it that is.
func TestANoYoloRuleReadInPartAllowsNothing(t *testing.T) {
	for column, onVM := range map[string]bool{"sync_agents RENAME COLUMN source_repo": true, "terminal_sessions RENAME COLUMN worktree_path": false} {
		s := newStore(t)
		uid, _ := s.DefaultOwner()
		host, vm := vmUnder(t, s, uid)
		mustFP(t, s, uid, FolderProject{Host: host.ID, Dir: "/site", Name: "Site", NoYolo: true})
		agent := host.ID
		if onVM {
			agent = vm.ID
		}
		wantNoYolo(t, s, uid, column, agent, "", "/elsewhere", "")
		if _, err := s.db.Exec(`ALTER TABLE ` + column + ` TO hidden`); err != nil {
			t.Fatal(err)
		}
		if p, err := s.NoYoloProjectFor(uid, agent, "", "/elsewhere"); err == nil {
			t.Errorf("%s: allowed (%v)", column, p)
		}
	}
}

// Two projects of one repository are told apart by a VM that was made from one of them, and not by one that was made
// from the repository's name.
func TestAVMOfARepositoryWithTwoProjects(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	host, fromFree := vmUnder(t, s, uid)
	typed, _ := vmNamed(t, s, uid, host, "vm-2")
	older, _ := vmNamed(t, s, uid, host, "vm-3")
	mustFP(t, s, uid, FolderProject{Host: host.ID, Dir: "/held", Name: "Held", IsRepo: true, Origin: "Acme/Site", NoYolo: true})
	free := mustFP(t, s, uid, FolderProject{Host: host.ID, Dir: "/free", Name: "Free", IsRepo: true, Origin: "acme/site"})
	for _, vm := range []SyncAgent{fromFree, older} { // Nothing is recorded for a VM older than this.
		mustFP(t, s, uid, FolderProject{Host: vm.ID, Dir: "/home/ubuntu/site", Name: vm.Host, IsRepo: true, Origin: "acme/site"})
	}
	madeFrom(t, s, fromFree.ID, free.ID, "acme/site")
	madeFrom(t, s, typed.ID, "", "acme/site")
	wantNoYolo(t, s, uid, "a VM made from the free one", fromFree.ID, "", "/home/ubuntu/site", "")
	wantNoYolo(t, s, uid, "a VM made from the repository's name", typed.ID, "", "/home/ubuntu/site", "Held")
	wantNoYolo(t, s, uid, "a VM with nothing recorded", older.ID, "", "/home/ubuntu/site", "Held")
	// The same answers before a VM is made.
	for _, c := range []struct{ what, host, project, repo, want string }{
		{"for the free one", host.ID, free.ID, "acme/site", ""},
		{"for the repository", host.ID, "", "acme/site", "Held"},
		{"for the repository on another machine", "elsewhere", "", "acme/site", ""},
		{"for another repository", host.ID, "", "acme/docs", ""},
		{"for an empty VM", host.ID, "", "", ""},
	} {
		p, err := s.NoYoloVMSourceFor(uid, c.host, c.project, c.repo)
		expectRule(t, "a VM to be made "+c.what, p, err, c.want)
	}
}

// A project saved inside the folder a VM was made from is in that VM too.
func TestAVMOfALargerProjectKeepsTheRuleOfOneInsideIt(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	host, vm := vmUnder(t, s, uid)
	all := mustFP(t, s, uid, FolderProject{Host: host.ID, Dir: "/repo", Name: "All", IsRepo: true})
	mustFP(t, s, uid, FolderProject{Host: host.ID, Dir: "/repo/secret", Name: "Secret", NoYolo: true})
	beside := mustFP(t, s, uid, FolderProject{Host: host.ID, Dir: "/repo-2", Name: "Beside", IsRepo: true})
	madeFrom(t, s, vm.ID, all.ID, "")
	// The same path on another machine is another folder.
	mustFP(t, s, uid, FolderProject{Host: "elsewhere", Dir: "/repo-2/secret", Name: "Far", NoYolo: true})
	wantNoYolo(t, s, uid, "the larger folder on the machine", host.ID, all.ID, "/repo", "")
	wantNoYolo(t, s, uid, "its copy in a VM", vm.ID, "", "/home/ubuntu/repo/secret", "Secret")
	p, err := s.NoYoloVMSourceFor(uid, host.ID, all.ID, "")
	expectRule(t, "a VM to be made for it", p, err, "Secret")
	p, err = s.NoYoloVMSourceFor(uid, host.ID, beside.ID, "")
	expectRule(t, "a VM to be made for one beside it", p, err, "")
	// And one inside a project that does not allow it is that project's.
	inner := mustFP(t, s, uid, FolderProject{Host: host.ID, Dir: "/repo/secret/web", Name: "Inner"})
	p, err = s.NoYoloVMSourceFor(uid, host.ID, inner.ID, "")
	expectRule(t, "a VM to be made for one inside it", p, err, "Secret")
	madeFrom(t, s, vm.ID, inner.ID, "")
	wantNoYolo(t, s, uid, "a VM of one inside it", vm.ID, "", "/home/ubuntu/web", "Secret")
}

// Another reet process on a machine marks its sessions that are on YOLO; a connection that only dropped marks none.
func TestARestartedMachineMarksItsYoloSessions(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	b, cb := terminalAgent(t, s, uid, "server")
	chat := func(a SyncAgent, c RemoteAgentCapabilities, yolo bool) string {
		t.Helper()
		got, _, err := s.ReserveTerminalCreateFor(uid, a.ID, syncID(), c.Generation, terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode", Structured: true, Trust: true, Yolo: yolo, Dir: "/tmp"})
		if err != nil {
			t.Fatal(err)
		}
		return got.ID
	}
	first, second, asks, elsewhere := chat(a, c, true), chat(a, c, true), chat(a, c, false), chat(b, cb, true)
	marked := func(what string, want ...bool) {
		t.Helper()
		for i, id := range []string{first, second, asks, elsewhere} {
			if got, err := s.TerminalSessionFor(uid, id); err != nil || got.YoloRecheck != want[i] {
				t.Errorf("%s: session %d is marked %v (%v)", what, i, got.YoloRecheck, err)
			}
		}
	}
	connect := func(instance string) {
		t.Helper()
		if _, err := s.BeginRemoteConnectionFor(uid, a.ID, instance, c.Capabilities); err != nil {
			t.Fatal(err)
		}
	}
	connect(c.InstanceID)
	marked("the same process", false, false, false, false)
	connect(syncID())
	marked("another process", true, true, false, false)
	if err := s.ClearYoloRecheckFor(uid, first, false); err != nil {
		t.Fatal(err)
	}
	marked("settled as it no longer is", true, true, false, false)
	if err := s.ClearYoloRecheckFor(uid, first, true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetTerminalYoloFor(uid, second, false); err != nil {
		t.Fatal(err)
	}
	marked("settled", false, false, false, false)
	if got, err := s.TerminalSessionFor(uid, first); err != nil || !got.Yolo {
		t.Error("clearing the mark took the chat off YOLO", err)
	}
}

// A restarted machine that brings chats back with its own YOLO switch off brings them back asking, so they stop saying
// YOLO at once and for good. An agent in its own terminal was not restarted, and a machine that is locked, or that
// starts nothing, has said nothing of its switch.
func TestAMachineBackWithYoloOffTakesItsChatsOffIt(t *testing.T) {
	s, uid, a, _ := terminalFixture(t)
	b, cb := terminalAgent(t, s, uid, "server")
	on := terminalproto.Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "tester", TerminalEnabled: true, TerminalControl: true, HealthEnabled: true, Launch: true, AgentsV2: true, Yolo: true, Tools: []string{"opencode"}, Readiness: terminalproto.Ready}
	connect := func(change func(*terminalproto.Capabilities)) RemoteAgentCapabilities {
		t.Helper()
		caps := on
		change(&caps)
		c, err := s.BeginRemoteConnectionFor(uid, a.ID, syncID(), caps)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	same := func(*terminalproto.Capabilities) {}
	start := func(a SyncAgent, c RemoteAgentCapabilities, chat bool) string {
		t.Helper()
		got, _, err := s.ReserveTerminalCreateFor(uid, a.ID, syncID(), c.Generation, terminalproto.Create{Title: "Chat", Cols: 100, Rows: 30, Tool: "opencode", Structured: chat, Trust: chat, Yolo: true, Dir: "/tmp"})
		if err != nil {
			t.Fatal(err)
		}
		return got.ID
	}
	c := connect(same)
	chat, terminal, ended, elsewhere := start(a, c, true), start(a, c, false), start(a, c, true), start(b, cb, true)
	if _, err := s.db.Exec(`UPDATE terminal_sessions SET state='ended' WHERE id=?`, ended); err != nil {
		t.Fatal(err)
	}
	says := func(what string, chatOn bool) {
		t.Helper()
		for id, want := range map[string]bool{chat: chatOn, terminal: true, ended: true, elsewhere: true} {
			if got, err := s.TerminalSessionFor(uid, id); err != nil || got.Yolo != want || got.YoloRecheck != (id != elsewhere) {
				t.Errorf("%s: chat %v terminal %v: YOLO %v, marked %v (%v)", what, id == chat, id == terminal, got.Yolo, got.YoloRecheck, err)
			}
		}
	}
	connect(same)
	says("switch on", true)
	connect(func(c *terminalproto.Capabilities) { c.Yolo, c.Launch, c.Tools = false, false, nil })
	says("starts nothing", true)
	connect(func(c *terminalproto.Capabilities) {
		c.Yolo, c.TerminalEnabled, c.Readiness = false, false, terminalproto.DisabledLocally
	})
	says("terminals off", true)
	connect(func(c *terminalproto.Capabilities) { c.Yolo = false })
	says("switch off", false)
	connect(same)
	says("switch on again", false)
}
