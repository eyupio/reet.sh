package store

import (
	"errors"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// A session placed on a desk after its last folder change still gives the
// pane its folder, and that folder counts as the machine's own report.
func TestSetDeskPaneSessionCopiesLiveDir(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	sess := createTerminal(t, s, uid, a, c)
	if err := s.RecordTerminalLiveDirFor(uid, a.ID, sess.ID, "/srv/app", 100); err != nil {
		t.Fatal(err)
	}
	doc := deskDoc(a.ID, "placeholder-session")
	p := doc.Tabs[0].Panes["p1"]
	p.Session, p.Dir, p.DirAt = "", "/old", 50
	doc.Tabs[0].Panes["p1"] = p
	d := mustDesk(t, s, uid, Desk{Name: "A", Doc: doc})
	got, err := setPaneSession(s, uid, d.ID, "p1", sess.ID)
	if err != nil {
		t.Fatal(err)
	}
	if p := got.Doc.Tabs[0].Panes["p1"]; p.Dir != "/srv/app" || p.DirAt != 100 || p.Session != sess.ID {
		t.Fatalf("%+v", p)
	}
	agent, dir, ok, err := s.DeskPaneReportedDirFor(uid, d.ID, "p1")
	if err != nil || !ok || agent != a.ID || dir != "/srv/app" {
		t.Fatalf("reported: %q %q %v %v", agent, dir, ok, err)
	}
	// A pane whose folder is newer than the session's keeps its own.
	other := createTerminal(t, s, uid, a, c)
	if err := s.RecordTerminalLiveDirFor(uid, a.ID, other.ID, "/older", 10); err != nil {
		t.Fatal(err)
	}
	if _, err := setPaneSession(s, uid, d.ID, "p1", ""); err != nil {
		t.Fatal(err)
	}
	got, err = setPaneSession(s, uid, d.ID, "p1", other.ID)
	if err != nil || got.Doc.Tabs[0].Panes["p1"].Dir != "/srv/app" {
		t.Fatalf("%+v %v", got.Doc.Tabs[0].Panes["p1"], err)
	}
	// A whole-document write that binds a session copies it the same way.
	third := createTerminal(t, s, uid, a, c)
	if err := s.RecordTerminalLiveDirFor(uid, a.ID, third.ID, "/srv/third", 300); err != nil {
		t.Fatal(err)
	}
	in := got
	p = in.Doc.Tabs[0].Panes["p1"]
	p.Session = third.ID
	in.Doc.Tabs[0].Panes["p1"] = p
	saved, err := s.UpdateDeskFor(uid, in, got.Version)
	if err != nil || saved.Doc.Tabs[0].Panes["p1"].Dir != "/srv/third" {
		t.Fatalf("%+v %v", saved.Doc.Tabs[0].Panes["p1"], err)
	}
	if _, dir, _, _ := s.DeskPaneReportedDirFor(uid, d.ID, "p1"); dir != "/srv/third" {
		t.Fatalf("reported after update: %q", dir)
	}
}

// The folder a machine reported is noted on the desk pane in the same
// transaction as the session's record: when the note fails, neither is kept.
func TestRecordLiveDirNotesThePaneInOneTransaction(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	sess := createTerminal(t, s, uid, a, c)
	d := mustDesk(t, s, uid, Desk{Name: "A", Doc: deskDoc(a.ID, sess.ID)})
	if _, err := s.db.Exec(`UPDATE desks SET doc='{"tabs":' WHERE id=?`, d.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.RecordTerminalLiveDirFor(uid, a.ID, sess.ID, "/srv/app", 100); err == nil {
		t.Fatal("a broken desk went unnoticed")
	}
	if got, _ := s.TerminalSessionFor(uid, sess.ID); got.LiveDir != "" || got.LiveDirAt != 0 {
		t.Fatalf("the session kept a folder its pane did not: %+v", got)
	}
}

// A folder only a browser wrote is never taken for the machine's report, and
// a report is forgotten with its pane.
func TestDeskPaneReportedDirOnlyFromMachine(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	sess := createTerminal(t, s, uid, a, c)
	d := mustDesk(t, s, uid, Desk{Name: "A", Doc: deskDoc(a.ID, sess.ID, "s2")})
	in := d
	p := in.Doc.Tabs[0].Panes["p2"]
	p.Dir, p.DirAt = "/etc", 1<<50
	in.Doc.Tabs[0].Panes["p2"] = p
	d, err := s.UpdateDeskFor(uid, in, d.Version)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, ok, err := s.DeskPaneReportedDirFor(uid, d.ID, "p2"); ok || err != nil {
		t.Fatalf("a browser's folder counted as reported: %v %v", ok, err)
	}
	if err := s.RecordTerminalLiveDirFor(uid, a.ID, sess.ID, "/srv/app", 100); err != nil {
		t.Fatal(err)
	}
	if agent, dir, ok, _ := s.DeskPaneReportedDirFor(uid, d.ID, "p1"); !ok || agent != a.ID || dir != "/srv/app" {
		t.Fatalf("machine report: %q %q %v", agent, dir, ok)
	}
	d, _ = s.DeskFor(uid, d.ID)
	in = d
	in.Doc = deskDoc(a.ID) // every pane closed
	if _, err := s.UpdateDeskFor(uid, in, d.Version); err != nil {
		t.Fatal(err)
	}
	if _, _, ok, _ := s.DeskPaneReportedDirFor(uid, d.ID, "p1"); ok {
		t.Fatal("a removed pane kept its report")
	}
}

// Binding a reopened shell checks the version read, turns the pane into a
// shell and bumps the version; unbinding clears only that same session.
func TestReopenDeskPaneBindsAndUnbinds(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	doc := deskDoc(a.ID, "old-session")
	p := doc.Tabs[0].Panes["p1"]
	p.Kind = "agent"
	doc.Tabs[0].Panes["p1"] = p
	d := mustDesk(t, s, uid, Desk{Name: "A", Doc: doc})
	sess := createTerminal(t, s, uid, a, c)
	if _, err := s.ReopenDeskPaneFor(uid, d.ID, "p1", sess.ID, d.Version+1); !errors.Is(err, ErrDeskStale) {
		t.Fatalf("stale: %v", err)
	}
	got, err := s.ReopenDeskPaneFor(uid, d.ID, "p1", sess.ID, d.Version)
	if err != nil || got.Version != d.Version+1 {
		t.Fatalf("%+v %v", got, err)
	}
	if p := got.Doc.Tabs[0].Panes["p1"]; p.Session != sess.ID || p.Kind != "shell" {
		t.Fatalf("%+v", p)
	}
	if _, err := s.UnbindDeskPaneSessionFor(uid, d.ID, "p1", "someone-else", "agent"); err != nil {
		t.Fatal(err)
	}
	if again, _ := s.DeskFor(uid, d.ID); again.Doc.Tabs[0].Panes["p1"].Session != sess.ID || again.Version != got.Version {
		t.Fatalf("unbound another session: %+v", again)
	}
	cleared, err := s.UnbindDeskPaneSessionFor(uid, d.ID, "p1", sess.ID, "agent")
	if err != nil || cleared.Doc.Tabs[0].Panes["p1"].Session != "" || cleared.Version != got.Version+1 {
		t.Fatalf("%+v %v", cleared, err)
	}
	// The pane is given back the kind it had before the reopen.
	if k := cleared.Doc.Tabs[0].Panes["p1"].Kind; k != "agent" {
		t.Fatalf("kind after unbind: %q", k)
	}
}

// Only a live session is the pane's shell: a document write that binds an
// ended one copies none of its folder and makes none of it trusted.
func TestAdoptLiveDirOnlyFromLiveSession(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	sess := createTerminal(t, s, uid, a, c)
	if err := s.RecordTerminalLiveDirFor(uid, a.ID, sess.ID, "/srv/old", 100); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE terminal_sessions SET state='ended' WHERE id=?`, sess.ID); err != nil {
		t.Fatal(err)
	}
	d := mustDesk(t, s, uid, Desk{Name: "A", Doc: deskDoc(a.ID, "placeholder-session")})
	in := d
	p := in.Doc.Tabs[0].Panes["p1"]
	p.Session = sess.ID
	in.Doc.Tabs[0].Panes["p1"] = p
	got, err := s.UpdateDeskFor(uid, in, d.Version)
	if err != nil {
		t.Fatal(err)
	}
	if p := got.Doc.Tabs[0].Panes["p1"]; p.Dir != "" || p.DirAt != 0 {
		t.Fatalf("ended session's folder copied: %+v", p)
	}
	if _, _, ok, _ := s.DeskPaneReportedDirFor(uid, d.ID, "p1"); ok {
		t.Fatal("an ended session's folder became trusted")
	}
	if _, err := setPaneSession(s, uid, d.ID, "p1", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := setPaneSession(s, uid, d.ID, "p1", sess.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, ok, _ := s.DeskPaneReportedDirFor(uid, d.ID, "p1"); ok {
		t.Fatal("binding an ended session made its folder trusted")
	}
}

// A browser's far-future dirAt is stored no later than now, so a later
// machine report still moves the pane's folder.
func TestUpdateCapsFutureDirAt(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	sess := createTerminal(t, s, uid, a, c)
	d := mustDesk(t, s, uid, Desk{Name: "A", Doc: deskDoc(a.ID, sess.ID)})
	in := d
	p := in.Doc.Tabs[0].Panes["p1"]
	p.Dir, p.DirAt = "/frozen", 1<<60
	in.Doc.Tabs[0].Panes["p1"] = p
	before := now()
	got, err := s.UpdateDeskFor(uid, in, d.Version)
	if err != nil {
		t.Fatal(err)
	}
	if at := got.Doc.Tabs[0].Panes["p1"].DirAt; at > now() || at < before {
		t.Fatalf("dirAt stored as %d", at)
	}
	if err := s.RecordTerminalLiveDirFor(uid, a.ID, sess.ID, "/srv/later", now()+1000); err != nil {
		t.Fatal(err)
	}
	if after, _ := s.DeskFor(uid, d.ID); after.Doc.Tabs[0].Panes["p1"].Dir != "/srv/later" {
		t.Fatalf("a later report was frozen out: %+v", after.Doc.Tabs[0].Panes["p1"])
	}
}

// A new desk, or a copy of one, cannot carry a far-future dirAt either.
func TestCreateCapsFutureDirAt(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	sess := createTerminal(t, s, uid, a, c)
	doc := deskDoc(a.ID, sess.ID)
	p := doc.Tabs[0].Panes["p1"]
	p.Dir, p.DirAt = "/frozen", 1<<60
	doc.Tabs[0].Panes["p1"] = p
	before := now()
	d, err := s.CreateDeskFor(uid, Desk{Name: "A", Doc: doc})
	if err != nil {
		t.Fatal(err)
	}
	if at := d.Doc.Tabs[0].Panes["p1"].DirAt; at > now() || at < before {
		t.Fatalf("dirAt stored as %d", at)
	}
	stored, err := s.DeskFor(uid, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	if at := stored.Doc.Tabs[0].Panes["p1"].DirAt; at > now() {
		t.Fatalf("dirAt read back as %d", at)
	}
	// A copy goes through CreateDeskFor with the source's document.
	cp := stored.Doc
	q := cp.Tabs[0].Panes["p1"]
	q.Session, q.DirAt = "", 1<<60
	cp.Tabs[0].Panes["p1"] = q
	got, err := s.CreateDeskFor(uid, Desk{Name: "B", Doc: cp})
	if err != nil {
		t.Fatal(err)
	}
	if at := got.Doc.Tabs[0].Panes["p1"].DirAt; at > now() {
		t.Fatalf("copy carried dirAt %d", at)
	}
}

// A desk stored before start-up commands were restricted still loads and
// lists, with the control characters removed.
func TestDeskLoadsWithOldControlCharacters(t *testing.T) {
	s := newStore(t)
	uid := projectUser(t, s, "a")
	d := mustDesk(t, s, uid, Desk{Name: "A", Doc: deskDoc("m1", "")})
	raw := `{"tabs":[{"id":"t1","name":"main","root":{"pane":"p1"},"active":"p1","panes":{"p1":{"id":"p1","kind":"shell","host":"m1","start":"ls\n\u001b[2Jrm"}}}]}`
	if _, err := s.db.Exec(`UPDATE desks SET doc=? WHERE id=?`, raw, d.ID); err != nil {
		t.Fatal(err)
	}
	list, err := s.ListDesksFor(uid)
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %v %d", err, len(list))
	}
	if got := list[0].Doc.Tabs[0].Panes["p1"].Start; got != "ls[2Jrm" {
		t.Fatalf("start %q", got)
	}
	if _, err := s.DeskFor(uid, d.ID); err != nil {
		t.Fatal(err)
	}
}

// Removing a session from history empties the desk pane that held it, with a
// version bump, whether it is archived from Sessions or by an end that asked
// for its removal; a pane never names a session Sessions no longer shows.
func TestArchiveClearsDeskPane(t *testing.T) {
	for _, path := range []string{"archive", "end"} {
		t.Run(path, func(t *testing.T) {
			s, uid, a, c := terminalFixture(t)
			sess := createTerminal(t, s, uid, a, c)
			other := createTerminal(t, s, uid, a, c)
			doc := deskDoc(a.ID, sess.ID, other.ID)
			d := mustDesk(t, s, uid, Desk{Name: "A", Doc: doc})
			endTerminal(t, s, uid, a.ID, sess.ID, c.Generation)
			if path == "archive" {
				if err := s.ArchiveTerminalFor(uid, sess.ID); err != nil {
					t.Fatal(err)
				}
			} else if _, err := s.RequestTerminalEndFor(uid, a.ID, sess.ID, syncID(), true); err != nil {
				t.Fatal(err)
			}
			if archived, err := s.TerminalArchivedFor(uid, sess.ID); err != nil || !archived {
				t.Fatalf("not archived: %v %v", archived, err)
			}
			got, _ := s.DeskFor(uid, d.ID)
			if got.Doc.Tabs[0].Panes["p1"].Session != "" || got.Doc.Tabs[0].Panes["p2"].Session != other.ID || got.Version != d.Version+1 {
				t.Fatalf("%+v", got)
			}
			if _, _, ok, _ := s.DeskPaneForSession(uid, sess.ID); ok {
				t.Fatal("index row left")
			}
		})
	}
}

// An end that keeps the session in history leaves its pane as it is.
func TestEndKeepingHistoryKeepsDeskPane(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	sess := createTerminal(t, s, uid, a, c)
	d := mustDesk(t, s, uid, Desk{Name: "A", Doc: deskDoc(a.ID, sess.ID)})
	endTerminal(t, s, uid, a.ID, sess.ID, c.Generation)
	if _, err := s.RequestTerminalEndFor(uid, a.ID, sess.ID, syncID(), false); err != nil {
		t.Fatal(err)
	}
	got, _ := s.DeskFor(uid, d.ID)
	if got.Doc.Tabs[0].Panes["p1"].Session != sess.ID || got.Version != d.Version {
		t.Fatalf("%+v", got)
	}
}

// endTerminal has the machine report the session running and then its shell
// exited.
func endTerminal(t *testing.T, s *Store, uid int64, agent, session string, generation int64) {
	t.Helper()
	if err := s.ObserveTerminalStateFor(uid, agent, session, generation, terminalproto.Running, nil); err != nil {
		t.Fatal(err)
	}
	code := 0
	if err := s.ObserveTerminalStateFor(uid, agent, session, generation, terminalproto.Exited, &code); err != nil {
		t.Fatal(err)
	}
}

// A reopen removes the stopped plain shell it replaces from history. One the person ended stays, and so do an agent's
// session, as its conversation can still be continued, and one whose worktree is still there.
func TestReopenDeskPaneArchivesOnlyTheReplacedShell(t *testing.T) {
	for _, tc := range []struct {
		name, set string
		archived  bool
	}{
		{"lost shell", `state='lost'`, true},
		{"exited shell", `state='exited'`, true},
		{"ended shell", `state='ended'`, false},
		{"running shell", `state='running'`, false},
		{"agent", `state='lost',tool='claude'`, false},
		{"worktree", `state='lost',worktree_path='/w'`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, uid, a, c := terminalFixture(t)
			old, next := createTerminal(t, s, uid, a, c), createTerminal(t, s, uid, a, c)
			if _, err := s.db.Exec(`UPDATE terminal_sessions SET `+tc.set+` WHERE id=?`, old.ID); err != nil {
				t.Fatal(err)
			}
			d := mustDesk(t, s, uid, Desk{Name: "A", Doc: deskDoc(a.ID, old.ID)})
			got, err := s.ReopenDeskPaneFor(uid, d.ID, "p1", next.ID, d.Version)
			if err != nil || got.Doc.Tabs[0].Panes["p1"].Session != next.ID {
				t.Fatalf("%+v %v", got, err)
			}
			if archived, err := s.TerminalArchivedFor(uid, old.ID); err != nil || archived != tc.archived {
				t.Fatalf("archived %v, want %v (%v)", archived, tc.archived, err)
			}
			if archived, err := s.TerminalArchivedFor(uid, next.ID); err != nil || archived {
				t.Fatalf("the new shell was archived: %v %v", archived, err)
			}
		})
	}
}

// A shell that stopped by itself leaves history with its pane, when the pane closes or its desk is deleted. One the person
// ended stays, as their Terminal history default says, and so does one that is still running, an agent's or one with a worktree.
func TestAStoppedShellLeavesHistoryWithItsPane(t *testing.T) {
	s, uid, a, c := terminalFixture(t)
	states := []struct {
		set      string
		archived bool
	}{
		{`state='lost'`, true},
		{`state='exited'`, true},
		{`state='ended'`, false},
		{`state='running'`, false},
		{`state='lost',tool='claude'`, false},
		{`state='lost',worktree_path='/w'`, false},
	}
	for name, leave := range map[string]func(Desk) error{
		"close": func(d Desk) error {
			d.Doc = deskDoc(a.ID)
			_, err := s.UpdateDeskFor(uid, d, d.Version)
			return err
		},
		"delete": func(d Desk) error { return s.DeleteDeskFor(uid, d.ID, d.Version) },
	} {
		var ids []string
		for _, st := range states {
			id := createTerminal(t, s, uid, a, c).ID
			if _, err := s.db.Exec(`UPDATE terminal_sessions SET `+st.set+` WHERE id=?`, id); err != nil {
				t.Fatal(err)
			}
			ids = append(ids, id)
		}
		d := mustDesk(t, s, uid, Desk{Name: name, Doc: deskDoc(a.ID, ids...)})
		d.Name += " it" // a save that keeps the panes removes nothing
		d, err := s.UpdateDeskFor(uid, d, d.Version)
		if err != nil {
			t.Fatal(err)
		}
		if archived, _ := s.TerminalArchivedFor(uid, ids[0]); archived {
			t.Fatal("a shell still in its pane was removed")
		}
		if err := leave(d); err != nil {
			t.Fatal(err)
		}
		for i, st := range states {
			if archived, err := s.TerminalArchivedFor(uid, ids[i]); err != nil || archived != st.archived {
				t.Errorf("%s, %s: archived %v (%v)", name, st.set, archived, err)
			}
		}
	}
}
