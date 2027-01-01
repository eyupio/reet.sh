package store

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func saveVariable(t *testing.T, s *Store, uid int64, p FolderProject, name string) {
	t.Helper()
	if err := s.SaveProjectVariableFor(uid, ProjectVariable{ProjectID: p.ID, Host: p.Host, Name: name, Routes: []string{"example.com"}, SetAt: 1}); err != nil {
		t.Fatal(err)
	}
}

// madeWorktree is a worktree that a session started in dir was given, for a project or for none.
func madeWorktree(t *testing.T, s *Store, uid int64, a SyncAgent, c RemoteAgentCapabilities, dir, project, token, repo string) string {
	t.Helper()
	return worktreeOf(t, s, uid, a, c, repo, terminalproto.Create{Dir: dir, ProjectID: project, Worktree: token, Project: "p"})
}

func worktreeOf(t *testing.T, s *Store, uid int64, a SyncAgent, c RemoteAgentCapabilities, repo string, in terminalproto.Create) string {
	t.Helper()
	in.Title, in.Cols, in.Rows, in.Tool = "T", 80, 24, "claude"
	session, _, err := s.ReserveTerminalCreateFor(uid, a.ID, syncID(), c.Generation, in)
	if err != nil {
		t.Fatal(err)
	}
	at := "/home/tester/.reet/worktrees/" + in.Project + "/" + repo + "/" + in.Worktree
	if err := s.RecordTerminalWorktreeFor(uid, a.ID, session.ID, at, repo); err != nil {
		t.Fatal(err)
	}
	return at
}

func variableNames(t *testing.T, vs []ProjectVariable, err error) []string {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, v := range vs {
		names = append(names, v.Name)
	}
	return names
}

func TestProjectVariablesAreSavedMarkedAndForgotten(t *testing.T) {
	s := newStore(t)
	uid, other := projectUser(t, s, "a"), projectUser(t, s, "b")
	p1, p2 := mustFP(t, s, uid, fp("h1", "/one")).ID, mustFP(t, s, uid, fp("h2", "/two")).ID
	routed := ProjectVariable{ProjectID: p1, Host: "h1", Name: "TOKEN", Routes: []string{"a.example.com", "b.example.com"}, SetAt: 5}
	real := ProjectVariable{ProjectID: p1, Host: "h1", Name: "DATABASE_URL", Real: true, SetAt: 6}
	elsewhere := ProjectVariable{ProjectID: p2, Host: "h2", Name: "TOKEN", Real: true, SetAt: 7}
	for _, v := range []ProjectVariable{routed, real, elsewhere} {
		if err := s.SaveProjectVariableFor(uid, v); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.ProjectVariablesFor(uid, p1)
	if err != nil || !reflect.DeepEqual(got, []ProjectVariable{real, routed}) {
		t.Fatalf("stored: %+v %v", got, err)
	}
	if got, err := s.ProjectVariablesFor(other, p1); err != nil || len(got) != 0 {
		t.Fatalf("another account reads %+v %v", got, err)
	}

	// Only what is marked can be forgotten, and only by its own account.
	if err := s.ForgetProjectVariableFor(uid, p1, "h1", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.RemovingProjectVariablesFor(other, p1, "", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.RemovingProjectVariablesFor(uid, p1, "h1", "TOKEN"); err != nil {
		t.Fatal(err)
	}
	routed.Removing = true
	if got, err := s.ProjectVariablesFor(uid, p1); err != nil || !reflect.DeepEqual(got, []ProjectVariable{real, routed}) {
		t.Fatalf("one marked: %+v %v", got, err)
	}
	if got, err := s.PendingVariableRemovalsFor(uid, "h1"); err != nil || !reflect.DeepEqual(got, []ProjectVariable{routed}) {
		t.Fatalf("pending: %+v %v", got, err)
	}

	// Saved again before the machine's answer to the removal is dealt with: the new one stays.
	routed.Removing, routed.Routes, routed.Real, routed.SetAt = false, nil, true, 9
	if err := s.SaveProjectVariableFor(uid, routed); err != nil {
		t.Fatal(err)
	}
	if err := s.ForgetProjectVariableFor(uid, p1, "h1", "TOKEN"); err != nil {
		t.Fatal(err)
	}
	if got, err := s.ProjectVariablesFor(uid, p1); err != nil || !reflect.DeepEqual(got, []ProjectVariable{real, routed}) {
		t.Fatalf("saved again: %+v %v", got, err)
	}

	if err := s.RemovingProjectVariablesFor(uid, p1, "h1", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.ForgetProjectVariableFor(other, p1, "h1", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.ForgetProjectVariableFor(uid, p1, "h1", "TOKEN"); err != nil {
		t.Fatal(err)
	}
	left, err := s.PendingVariableRemovalsFor(uid, "h1")
	if names := variableNames(t, left, err); !reflect.DeepEqual(names, []string{"DATABASE_URL"}) {
		t.Fatalf("one forgotten: %v", names)
	}
	if err := s.ForgetProjectVariableFor(uid, p1, "h1", ""); err != nil {
		t.Fatal(err)
	}
	if got, err := s.ProjectVariablesFor(uid, p1); err != nil || len(got) != 0 {
		t.Fatalf("all forgotten: %+v %v", got, err)
	}
	if got, err := s.ProjectVariablesFor(uid, p2); err != nil || !reflect.DeepEqual(got, []ProjectVariable{elsewhere}) {
		t.Fatalf("another project: %+v %v", got, err)
	}
}

// The old machine still holds its value until it says otherwise, whatever is saved on the new one.
func TestAProjectVariableOwedByTheOldMachineOutlivesAMove(t *testing.T) {
	s := newStore(t)
	uid := projectUser(t, s, "a")
	p := mustFP(t, s, uid, FolderProject{Host: "a", Dir: "/site", Name: "Site", Origin: "acme/site"})
	saveVariable(t, s, uid, p, "TOKEN")
	saveVariable(t, s, uid, p, "OTHER")
	p.Host = "b"
	p, err := s.UpdateFolderProjectFor(uid, p, 0)
	if err != nil {
		t.Fatal(err)
	}
	lookup := func(what, want string) {
		t.Helper()
		if got, _, err := s.VariablesProjectFor(uid, "b", p.ID, p.Dir); err != nil || got != want {
			t.Errorf("%s: a session gets %q, want %q (%v)", what, got, want, err)
		}
		if got, _, err := s.VMVariablesProjectFor(uid, "b", p.ID, ""); err != nil || got != want {
			t.Errorf("%s: a VM gets %q, want %q (%v)", what, got, want, err)
		}
	}
	rows := func(what string, want ...string) {
		t.Helper()
		all, err := s.ProjectVariablesFor(uid, p.ID)
		if err != nil {
			t.Fatal(err)
		}
		got := []string{}
		for _, v := range all {
			row := v.Name + " on " + v.Host
			if v.Removing {
				row += ", removing"
			}
			got = append(got, row)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: %q, want %q", what, got, want)
		}
	}
	lookup("live on the old machine only", "")
	if err := s.RemovingProjectVariablesFor(uid, p.ID, "a", ""); err != nil {
		t.Fatal(err)
	}
	lookup("owed by the old machine only", "")
	saveVariable(t, s, uid, p, "TOKEN")
	rows("saved on the new machine", "OTHER on a, removing", "TOKEN on a, removing", "TOKEN on b")
	lookup("saved on the new machine", p.ID)
	owed, err := s.PendingVariableRemovalsFor(uid, "a")
	if names := variableNames(t, owed, err); !reflect.DeepEqual(names, []string{"OTHER", "TOKEN"}) {
		t.Fatalf("owed by the old machine: %v", names)
	}
	if err := s.ForgetProjectVariableFor(uid, p.ID, "", ""); err == nil {
		t.Fatal("forgetting on no machine was accepted")
	}
	if err := s.RemovingProjectVariablesFor(uid, p.ID, "", "TOKEN"); err != nil {
		t.Fatal(err)
	}
	rows("removed everywhere", "OTHER on a, removing", "TOKEN on a, removing", "TOKEN on b, removing")
	if err := s.ForgetProjectVariableFor(uid, p.ID, "b", ""); err != nil {
		t.Fatal(err)
	}
	rows("the new machine answered", "OTHER on a, removing", "TOKEN on a, removing")
	saveVariable(t, s, uid, p, "TOKEN")
	if err := s.ForgetProjectVariableFor(uid, p.ID, "a", ""); err != nil {
		t.Fatal(err)
	}
	rows("the old machine answered", "TOKEN on b")
}

func TestAProjectVariableRemovalOutlivesItsProjectAndGoesWithItsAccount(t *testing.T) {
	s := newStore(t)
	uid := projectUser(t, s, "a")
	p := mustFP(t, s, uid, fp("h", "/work/site"))
	saveVariable(t, s, uid, p, "TOKEN")
	if err := s.DeleteFolderProjectFor(uid, p.ID, 0); err != nil {
		t.Fatal(err)
	}
	left, err := s.PendingVariableRemovalsFor(uid, "h")
	if names := variableNames(t, left, err); !reflect.DeepEqual(names, []string{"TOKEN"}) {
		t.Fatalf("after the project went: %v", names)
	}
	if err := s.DeleteUser(uid); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM project_variables`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("after the account went: %d %v", n, err)
	}
}

// The machine saved it, but its project went or moved before that was recorded: the machine has it to delete.
func TestAProjectVariableSavedTooLateIsMarkedForRemoval(t *testing.T) {
	s := newStore(t)
	uid := projectUser(t, s, "a")
	gone, moved := mustFP(t, s, uid, fp("h", "/gone")), mustFP(t, s, uid, fp("h", "/moved"))
	if err := s.DeleteFolderProjectFor(uid, gone.ID, 0); err != nil {
		t.Fatal(err)
	}
	there := moved
	there.Host = "h2"
	if _, err := s.UpdateFolderProjectFor(uid, there, 0); err != nil {
		t.Fatal(err)
	}
	saveVariable(t, s, uid, gone, "GONE")
	saveVariable(t, s, uid, moved, "MOVED")
	saveVariable(t, s, uid, there, "HERE")
	left, err := s.PendingVariableRemovalsFor(uid, "h")
	if names := variableNames(t, left, err); len(names) != 2 {
		t.Errorf("on the machine they left: %v", names)
	}
	left, err = s.PendingVariableRemovalsFor(uid, "h2")
	if names := variableNames(t, left, err); len(names) != 0 {
		t.Errorf("where the project is now: %v", names)
	}
}

// Its enrolment is the only way to reach a machine, so what it was still to delete is not kept as waiting.
func TestAMachinesProjectVariablesGoWithItsEnrolment(t *testing.T) {
	s, uid, a, _ := terminalFixture(t)
	b, _ := terminalAgent(t, s, uid, "server")
	here, there := mustFP(t, s, uid, fp(a.ID, "/one")), mustFP(t, s, uid, fp(b.ID, "/two"))
	saveVariable(t, s, uid, here, "TOKEN")
	saveVariable(t, s, uid, there, "TOKEN")
	if _, err := s.RevokeSyncAgent(uid, a.ID); err != nil {
		t.Fatal(err)
	}
	for project, want := range map[string]int{here.ID: 0, there.ID: 1} {
		if got, err := s.ProjectVariablesFor(uid, project); err != nil || len(got) != want {
			t.Errorf("%+v %v, want %d", got, err, want)
		}
	}
}

func TestProjectVariablesArriveInAnOlderDatabase(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	uid := projectUser(t, s, "a")
	if _, err := s.db.Exec(`DROP TABLE project_variables`); err != nil {
		t.Fatal(err)
	}
	s.Close()
	id := ""
	for i := range 2 { // The second open finds the table and what is in it.
		if s, err = Open(dir); err != nil {
			t.Fatal("reopen", i, err)
		}
		if i == 0 {
			id = mustFP(t, s, uid, fp("h", "/work/site")).ID
			saveVariable(t, s, uid, FolderProject{ID: id, Host: "h"}, "TOKEN")
		}
		got, err := s.ProjectVariablesFor(uid, id)
		if names := variableNames(t, got, err); !reflect.DeepEqual(names, []string{"TOKEN"}) {
			t.Fatalf("open %d: %v", i, names)
		}
		s.Close()
	}
}

func TestVariablesProjectForGivesNoneUnlessItIsCertain(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	server, _ := terminalAgent(t, s, uid, "server")
	stranger := projectUser(t, s, "other")
	project := func(uid int64, host, dir, name string) FolderProject {
		t.Helper()
		p := mustFP(t, s, uid, FolderProject{Host: host, Dir: dir, Name: name, IsRepo: true})
		saveVariable(t, s, uid, p, "TOKEN")
		return p
	}
	site := project(uid, a.ID, "/work/site", "Site")
	web := project(uid, a.ID, "/work/site/web", "Web")
	bare := mustFP(t, s, uid, FolderProject{Host: a.ID, Dir: "/work/site/bare", Name: "Bare"})
	leaving := project(uid, a.ID, "/work/leaving", "Leaving")
	if err := s.RemovingProjectVariablesFor(uid, leaving.ID, "", ""); err != nil {
		t.Fatal(err)
	}
	root := project(uid, a.ID, "/root", "Root")
	home := project(uid, a.ID, "/home/tester", "Home") // every worktree of the machine is inside it
	theirs := project(stranger, a.ID, "/theirs", "Theirs")
	moved := project(uid, a.ID, "/work/moved", "Moved")
	moved.Host = server.ID
	if _, err := s.UpdateFolderProjectFor(uid, moved, 0); err != nil {
		t.Fatal(err)
	}

	tree := madeWorktree(t, s, uid, a, c, site.Dir, "", "0123456789abcdef", "site")
	webTree := madeWorktree(t, s, uid, a, c, web.Dir, web.ID, "0123456789abcdee", "site") // web is a folder in site's repository
	linked := madeWorktree(t, s, uid, a, c, site.Dir, "", "0123456789abcdea", "elsewhere")
	const unknown = "/home/tester/.reet/worktrees/p/site/0123456789abcded"
	saved := madeWorktree(t, s, uid, a, c, site.Dir, "", "0123456789abcdeb", "site")
	inTree := project(uid, a.ID, saved+"/docs", "In a worktree")

	names := map[string]string{"": ""}
	for _, p := range []FolderProject{site, web, bare, leaving, root, home, theirs, moved, inTree} {
		names[p.ID] = p.Name
	}
	for _, tc := range []struct{ what, agent, project, dir, want string }{
		{"its folder", a.ID, "", "/work/site", "Site"},
		{"its folder, written otherwise", a.ID, "", "/work/x/../site/", "Site"},
		{"inside it", a.ID, "", "/work/site/docs", "Site"},
		{"out of it again", a.ID, "", "/work/site/../other", ""},
		{"a folder with a longer name", a.ID, "", "/work/site2", ""},
		{"the folder above", a.ID, "", "/work", ""},
		{"nested, the deepest", a.ID, "", "/work/site/web/src", "Web"},
		{"nested, the deepest has none", a.ID, "", "/work/site/bare", ""},
		{"named, in its folder", a.ID, site.ID, "/work/site", "Site"},
		{"named, in a project inside it", a.ID, site.ID, "/work/site/web", "Site"},
		{"named, the folder is above", a.ID, web.ID, "/work/site", ""},
		{"named, a folder elsewhere", a.ID, site.ID, "/root", ""},
		{"named, no folder", a.ID, site.ID, "", ""},
		{"named, not a project", a.ID, "nope", "/work/site", ""},
		{"its worktree", a.ID, "", tree, "Site"},
		{"in its worktree", a.ID, "", tree + "/docs", "Site"},
		{"in its worktree, the folder of a nested project", a.ID, "", tree + "/web/src", "Web"},
		{"named, its worktree", a.ID, site.ID, tree, "Site"},
		{"named, another project's worktree", a.ID, root.ID, tree, ""},
		{"named, the home that holds the worktree", a.ID, home.ID, tree, ""},
		{"named, a worktree of the repository it is a folder in", a.ID, web.ID, webTree, "Web"},
		{"a worktree recorded for a project within the repository", a.ID, "", webTree, "Web"},
		{"named, the repository's project, for that worktree", a.ID, site.ID, webTree, ""},
		{"named, that repository's other worktree", a.ID, web.ID, tree, ""},
		{"beside a worktree", a.ID, "", tree + "0", ""},
		{"a worktree with no recorded source", a.ID, "", unknown, ""},
		{"named, a worktree with no recorded source", a.ID, site.ID, unknown, ""},
		{"a worktree that has another name than the folder", a.ID, "", linked, ""},
		{"where worktrees are kept", a.ID, "", "/home/tester/.reet/worktrees/p", ""},
		{"a project saved in a worktree", a.ID, "", inTree.Dir + "/src", "In a worktree"},
		{"beside a project saved in a worktree", a.ID, "", saved, "Site"},
		{"a worktree on another machine", server.ID, "", tree, ""},
		{"no folder", a.ID, "", "", ""},
		{"a home-shaped folder", a.ID, "", "/root", "Root"},
		{"another home-shaped folder", a.ID, "", "/home/tester/notes", "Home"},
		{"a folder that is not absolute", a.ID, "", "work/site", ""},
		{"another account's folder", a.ID, "", "/theirs", ""},
		{"another account's project", a.ID, theirs.ID, "/theirs", ""},
		{"nothing but removals", a.ID, "", "/work/leaving", ""},
		{"named, nothing but removals", a.ID, leaving.ID, "/work/leaving", ""},
		{"the same folder on another machine", server.ID, "", "/work/site", ""},
		{"named, on another machine", server.ID, site.ID, "/work/site", ""},
		{"a project that moved here without its variables", server.ID, moved.ID, "/work/moved", ""},
		{"a project that moved away", a.ID, moved.ID, "/work/moved", ""},
	} {
		got, _, err := s.VariablesProjectFor(uid, tc.agent, tc.project, tc.dir)
		if err != nil || names[got] != tc.want || got != "" && names[got] == "" {
			t.Errorf("%s: %q, want %q (%v)", tc.what, names[got], tc.want, err)
		}
	}

	// It stays its project's when the project moves on the machine.
	web.Dir = "/moved/web"
	if _, err := s.UpdateFolderProjectFor(uid, web, 0); err != nil {
		t.Fatal(err)
	}
	if got, _, err := s.VariablesProjectFor(uid, a.ID, web.ID, webTree+"/src"); err != nil || got != web.ID {
		t.Errorf("a moved project's worktree: %q %v", names[got], err)
	}
}

// The project a worktree was recorded for decides, whatever is saved now at the folder it was made from.
func TestVariablesProjectForAWorktreeRecordedForAProject(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	server, _ := terminalAgent(t, s, uid, "server")
	project := func(dir, name string) FolderProject {
		t.Helper()
		p := mustFP(t, s, uid, FolderProject{Host: a.ID, Dir: dir, Name: name})
		saveVariable(t, s, uid, p, "TOKEN")
		return p
	}
	first := project("/work/site", "First")
	nested := project("/work/site/web", "Nested")
	tree := madeWorktree(t, s, uid, a, c, first.Dir, first.ID, "0123456789abcdef", "site")
	check := func(what, projectID, dir, want string) {
		t.Helper()
		if got, _, err := s.VariablesProjectFor(uid, a.ID, projectID, dir); err != nil || got != want {
			t.Errorf("%s: %q, want %q (%v)", what, got, want, err)
		}
	}
	check("a nested project's folder in it", "", tree+"/web", first.ID)
	check("the nested project named", nested.ID, tree+"/web", "")
	inside := project(tree+"/docs", "Inside")
	check("a project saved in it", "", inside.Dir, inside.ID)
	check("a project saved in it, named", inside.ID, inside.Dir, inside.ID)

	first.Dir = "/work/old"
	first, err := s.UpdateFolderProjectFor(uid, first, 0)
	if err != nil {
		t.Fatal(err)
	}
	second := project("/work/site", "Second")
	check("another project at its old folder", "", tree, first.ID)
	check("the other project named", second.ID, tree, "")
	check("its own project named", first.ID, tree, first.ID)

	// Two projects recorded for it: only a name says which.
	other := madeWorktree(t, s, uid, a, c, second.Dir, second.ID, "0123456789abcdee", "site")
	if _, err := s.db.Exec(`UPDATE terminal_sessions SET worktree_path=? WHERE worktree_path=?`, tree, other); err != nil {
		t.Fatal(err)
	}
	check("two recorded", "", tree, "")
	check("two recorded, the first named", first.ID, tree, first.ID)
	check("two recorded, the second named", second.ID, tree, second.ID)
	if _, err := s.db.Exec(`UPDATE terminal_sessions SET worktree_path=? WHERE project_id=?`, other, second.ID); err != nil {
		t.Fatal(err)
	}

	first.Host = server.ID
	if _, err := s.UpdateFolderProjectFor(uid, first, 0); err != nil {
		t.Fatal(err)
	}
	check("recorded for a project on another machine now", "", tree, "")
}

// With no project recorded for a worktree, the one at its folder now counts only where it was there when the worktree was
// made: another may have moved away since, and its variables' place taken.
func TestVariablesProjectForAWorktreeWhoseProjectMoved(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	project := func(dir string) FolderProject {
		t.Helper()
		p := mustFP(t, s, uid, fp(a.ID, dir))
		saveVariable(t, s, uid, p, "TOKEN")
		return p
	}
	move := func(p FolderProject, dir string) {
		t.Helper()
		time.Sleep(2 * time.Millisecond) // later than what came before, on a clock of milliseconds
		p.Dir = dir
		if _, err := s.UpdateFolderProjectFor(uid, p, 0); err != nil {
			t.Fatal(err)
		}
	}
	check := func(what, projectID, dir, want string) {
		t.Helper()
		if got, _, err := s.VariablesProjectFor(uid, a.ID, projectID, dir); err != nil || got != want {
			t.Errorf("%s: %q, want %q (%v)", what, got, want, err)
		}
	}
	above := project("/work")
	first, second := project("/work/site"), project("/other")
	silent := madeWorktree(t, s, uid, a, c, "/work/site", "", "0123456789abcdef", "site")
	given := worktreeOf(t, s, uid, a, c, "site", terminalproto.Create{Dir: "/work/site", Worktree: "0123456789abcdee", Project: "p", Vars: first.ID, VarNames: "TOKEN"})
	within := madeWorktree(t, s, uid, a, c, "/work/site/docs", "", "0123456789abcded", "site")
	extra := worktreeOf(t, s, uid, a, c, "main", terminalproto.Create{Dir: "/x/main", Worktree: "0123456789abcdec", Project: "p",
		With: terminalproto.EncodeWith([]terminalproto.WithDir{{Dir: "/work/site", Label: terminalproto.WithChange, Worktree: true}})})
	extra = strings.Replace(extra, "/main/", "/site/", 1)
	check("before the move", "", silent, first.ID)
	check("before the move, one that got its variables", "", given, first.ID)
	check("before the move, an extra folder's", "", extra, first.ID)
	check("before the move, started below the project", "", within, "")

	move(first, "/work/old")
	check("moved, inside a project that was there", "", silent, "")
	check("moved, that project named", above.ID, silent, "")
	check("moved, one that got its variables", "", given, first.ID)
	move(second, "/work/site")
	for _, tree := range []string{silent, silent + "/docs", extra} {
		check("another project there", "", tree, "")
		check("another project there, named", second.ID, tree, "")
	}
	check("another project there, one that got the first's variables", "", given, first.ID)
	check("the other project named", second.ID, given, "")
	third := madeWorktree(t, s, uid, a, c, "/work/site", "", "0123456789abcdeb", "site")
	check("a worktree made since", "", third, second.ID)
}

// The run token and the repository's name are not enough to tell two worktrees apart.
func TestVariablesProjectForTwoWorktreesOfOneToken(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	const token = "0123456789abcdef"
	ids := map[string]string{}
	for _, dir := range []string{"/one/app", "/two/app", "/extra/lib"} {
		p := mustFP(t, s, uid, fp(a.ID, dir))
		saveVariable(t, s, uid, p, "TOKEN")
		ids[dir] = p.ID
	}
	one := worktreeOf(t, s, uid, a, c, "app", terminalproto.Create{Dir: "/one/app", Worktree: token, Project: "one"})
	two := worktreeOf(t, s, uid, a, c, "app", terminalproto.Create{Dir: "/two/app", Worktree: token, Project: "two",
		With: terminalproto.EncodeWith([]terminalproto.WithDir{{Dir: "/extra/lib", Label: terminalproto.WithChange, Worktree: true}})})
	const under = "/home/tester/.reet/worktrees/"
	for dir, want := range map[string]string{
		one: ids["/one/app"], two: ids["/two/app"], under + "three/app/" + token: "", "/home/else/.reet/worktrees/one/app/" + token: "",
		under + "two/lib/" + token: ids["/extra/lib"], under + "one/lib/" + token: "",
	} {
		if got, _, err := s.VariablesProjectFor(uid, a.ID, "", dir); err != nil || got != want {
			t.Errorf("%s: %q, want %q (%v)", dir, got, want, err)
		}
	}
}

func TestAProjectVariableIsSavedOnlyWithItsMachineProjectAndName(t *testing.T) {
	s := newStore(t)
	uid := projectUser(t, s, "a")
	for _, v := range []ProjectVariable{{Host: "h", Name: "TOKEN"}, {ProjectID: "p", Name: "TOKEN"}, {ProjectID: "p", Host: "h"}} {
		if err := s.SaveProjectVariableFor(uid, v); err == nil {
			t.Errorf("saved %+v", v)
		}
	}
}

// A project run records the folder it was given, which may be one inside the repository its worktree is of.
func TestVariablesProjectForAWorktreeOfAProjectRun(t *testing.T) {
	s, uid, a, _ := terminalFixture(t)
	for _, dir := range []string{"/work/site", "/work/other"} {
		saveVariable(t, s, uid, mustFP(t, s, uid, fp(a.ID, dir)), "TOKEN")
	}
	run, err := s.CreateRunFor(uid, mustProject(t, s, uid, Project{Name: "P", DefaultTool: "claude", SharedPrompt: "update the docs", UseWorktrees: true, Members: []ProjectMember{{Host: a.ID, Dir: "/work/site/web"}}}).ID)
	if err != nil {
		t.Fatal(err)
	}
	const token = "0123456789abcdef"
	if _, err := s.db.Exec(`UPDATE project_run_members SET worktree_token=?,worktree_path=? WHERE run_id=?`, token, "/home/tester/.reet/worktrees/p/site/"+token, run.ID); err != nil {
		t.Fatal(err)
	}
	site, _, err := s.VariablesProjectFor(uid, a.ID, "", "/work/site")
	if err != nil || site == "" {
		t.Fatal(site, err)
	}
	// Site's project is above the folder the run was given, where one of its own may have been since.
	web := mustFP(t, s, uid, fp(a.ID, "/work/site/web"))
	saveVariable(t, s, uid, web, "TOKEN")
	if _, err := s.db.Exec(`UPDATE folder_projects SET updated_at=0`); err != nil {
		t.Fatal(err)
	}
	for tree, want := range map[string]string{"p/site/" + token: "", "p/site/" + token + "/web": web.ID, "p/other/" + token: "", "q/site/" + token: ""} {
		if got, _, err := s.VariablesProjectFor(uid, a.ID, "", "/home/tester/.reet/worktrees/"+tree); err != nil || got != want {
			t.Errorf("%s: %q, want %q (%v)", tree, got, want, err)
		}
	}
}

func TestVMVariablesProjectFor(t *testing.T) {
	s := newStore(t)
	uid, other := projectUser(t, s, "a"), projectUser(t, s, "b")
	project := func(uid int64, host, dir, repo string, variables bool) FolderProject {
		t.Helper()
		p := mustFP(t, s, uid, FolderProject{Host: host, Dir: dir, IsRepo: true, Origin: repo})
		if variables {
			saveVariable(t, s, uid, p, "TOKEN")
		}
		return p
	}
	one := project(uid, "h", "/one", "acme/one", true)
	twin := project(uid, "h", "/twin", "acme/twin", true)
	project(uid, "h", "/twin2", "acme/twin", false)
	away := project(uid, "h2", "/away", "acme/away", true)
	plain := project(uid, "h", "/plain", "", true)
	leaving := project(uid, "h", "/leaving", "acme/leaving", true)
	theirs := project(other, "h", "/theirs", "acme/theirs", true)
	if err := s.RemovingProjectVariablesFor(uid, leaving.ID, "", ""); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ what, project, repo, want string }{
		{"by id", one.ID, "", one.ID},
		{"by id, of two with its repository", twin.ID, "acme/twin", twin.ID},
		{"by id, with no repository", plain.ID, "", plain.ID},
		{"by repository", "", "Acme/One", one.ID},
		{"by repository, two of it", "", "acme/twin", ""},
		{"by repository, on another machine", "", "acme/away", ""},
		{"by id, on another machine", away.ID, "acme/away", ""},
		{"by an id that is gone, with a repository", "nope", "acme/one", ""},
		{"a repository of no project", "", "acme/none", ""},
		{"neither", "", "", ""},
		{"by id, nothing but removals", leaving.ID, "", ""},
		{"by repository, nothing but removals", "", "acme/leaving", ""},
		{"another account's, by id", theirs.ID, "", ""},
		{"another account's, by repository", "", "acme/theirs", ""},
	} {
		if got, _, err := s.VMVariablesProjectFor(uid, "h", tc.project, tc.repo); err != nil || got != tc.want {
			t.Errorf("%s: %q, want %q (%v)", tc.what, got, tc.want, err)
		}
	}
}

// A lookup that cannot be read is an error, whichever part of it that is: a start must stop, not go on without.
func TestAVariablesProjectThatCannotBeReadIsAnError(t *testing.T) {
	for _, broken := range []string{
		`folder_projects RENAME TO hidden`, `project_variables RENAME TO hidden`, `terminal_operations RENAME TO hidden`,
	} {
		s, uid, a, c := terminalFixture(t)
		p := mustFP(t, s, uid, FolderProject{Host: a.ID, Dir: "/site", Name: "Site", Origin: "acme/site"})
		saveVariable(t, s, uid, p, "TOKEN")
		tree := madeWorktree(t, s, uid, a, c, p.Dir, "", "0123456789abcdef", "site")
		if _, err := s.db.Exec(`ALTER TABLE ` + broken); err != nil {
			t.Fatal(err)
		}
		if got, _, err := s.VariablesProjectFor(uid, a.ID, "", tree); err == nil {
			t.Errorf("%s: %q and no error", broken, got)
		}
		if broken[0] == 't' {
			continue // A VM's lookup reads no sessions.
		}
		if got, _, err := s.VMVariablesProjectFor(uid, a.ID, p.ID, ""); err == nil {
			t.Errorf("%s, a VM: %q and no error", broken, got)
		}
	}
}

// A controller from before variables removes and moves a project without marking them.
func TestAnUpgradeMarksVariablesOfProjectsThatWentWithoutThem(t *testing.T) {
	s := newStore(t)
	uid, other := projectUser(t, s, "a"), projectUser(t, s, "b")
	mustFP(t, s, other, fp("h", "/gone-too"))
	gone, moved, kept := mustFP(t, s, uid, fp("h", "/gone")), mustFP(t, s, uid, fp("h", "/moved")), mustFP(t, s, uid, fp("h", "/kept"))
	for name, p := range map[string]FolderProject{"GONE": gone, "MOVED": moved, "KEPT": kept} {
		saveVariable(t, s, uid, p, name)
	}
	for _, q := range []string{`DELETE FROM folder_projects WHERE dir='/gone'`, `UPDATE folder_projects SET host='h2' WHERE dir='/moved'`} {
		if _, err := s.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	// Another account's project is no reason to keep one of this account's.
	if _, err := s.db.Exec(`UPDATE folder_projects SET id=? WHERE user_id=?`, gone.ID, other); err != nil {
		t.Fatal(err)
	}
	if err := s.migrateProjectVariables(); err != nil {
		t.Fatal(err)
	}
	left, err := s.PendingVariableRemovalsFor(uid, "h")
	names := variableNames(t, left, err)
	slices.Sort(names)
	if !slices.Equal(names, []string{"GONE", "MOVED"}) {
		t.Errorf("to delete: %v", names)
	}
}

func TestSessionsHoldingOldVariables(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	p := mustFP(t, s, uid, fp(a.ID, "/work/site"))
	set := func(name string, at int64) {
		t.Helper()
		if err := s.SaveProjectVariableFor(uid, ProjectVariable{ProjectID: p.ID, Host: a.ID, Name: name, Real: true, SetAt: at}); err != nil {
			t.Fatal(err)
		}
	}
	remove := func(name string) {
		t.Helper()
		if err := s.RemovingProjectVariablesFor(uid, p.ID, a.ID, name); err != nil {
			t.Fatal(err)
		}
	}
	start := func(title, names string) string {
		t.Helper()
		in := terminalproto.Create{Title: title, Cols: 80, Rows: 24, Dir: "/work/site", VarNames: names}
		if names != "" {
			in.Vars = p.ID
		}
		made, _, err := s.ReserveTerminalCreateFor(uid, a.ID, syncID(), c.Generation, in)
		if err != nil {
			t.Fatal(err)
		}
		return made.ID
	}
	check := func(what string, want ...string) {
		t.Helper()
		held, err := s.SessionsHoldingOldVariablesFor(uid, p.ID)
		if err != nil {
			t.Fatal(err)
		}
		got := []string{}
		for _, h := range held {
			got = append(got, h.Title)
		}
		if slices.Sort(got); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", what, got, want)
		}
	}
	set("KEY", 1)
	set("TOKEN", 1)
	first := start("first", "KEY,TOKEN")
	start("without", "")
	check("nothing changed")
	set("NEW", 2)
	check("one added")
	set("TOKEN", 3)
	check("one replaced", "first")
	start("second", "KEY,NEW,TOKEN")
	check("a session started since", "first")
	remove("KEY")
	check("one being removed", "first", "second")
	if err := s.ForgetProjectVariableFor(uid, p.ID, a.ID, "KEY"); err != nil {
		t.Fatal(err)
	}
	check("one removed", "first", "second")
	if err := s.ObserveTerminalStateFor(uid, a.ID, first, c.Generation, terminalproto.Exited, nil); err != nil {
		t.Fatal(err)
	}
	check("a session that ended", "second")
	// Marked between the start's look at the names and its reservation: the machine may still have given it.
	remove("NEW")
	start("late", "NEW,TOKEN")
	set("LATER", 4)
	start("not named", "TOKEN")
	set("LATER", 5)
	check("one removed as a session starts, and one it was not given", "late", "second")
	if held, err := s.SessionsHoldingOldVariablesFor(uid+1, p.ID); err != nil || len(held) != 0 {
		t.Errorf("another account sees %+v, %v", held, err)
	}
}

func TestSessionVariablesRequireConfirmedCreate(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	for _, success := range []bool{false, true} {
		request := syncID()
		session, _, err := s.ReserveTerminalCreateFor(uid, a.ID, request, c.Generation, terminalproto.Create{Title: "Shell", Cols: 80, Rows: 24})
		if err != nil {
			t.Fatal(err)
		}
		want := &StartVariables{Names: []string{"TOKEN"}}
		if err := s.SaySessionVariablesFor(uid, session.ID, want); err != nil {
			t.Fatal(err)
		}
		check := func(expected *StartVariables) {
			t.Helper()
			if got, err := s.SessionVariablesSaidFor(uid, session.ID); err != nil || !reflect.DeepEqual(got, expected) {
				t.Errorf("got %v, %v, want %v", got, err, expected)
			}
		}
		check(nil)
		if !success {
			if err := s.FailTerminalCreateFor(uid, a.ID, request, c.Generation, terminalproto.Unavailable); err != nil {
				t.Fatal(err)
			}
			check(nil)
			continue
		}
		for _, state := range []terminalproto.SessionState{terminalproto.Running, terminalproto.Lost} {
			if err := s.ObserveTerminalStateFor(uid, a.ID, session.ID, c.Generation, state, nil); err != nil {
				t.Fatal(err)
			}
			check(want)
		}
	}
}
