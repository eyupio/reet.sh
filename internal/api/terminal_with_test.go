package api

import (
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func withCaps() terminalproto.Capabilities {
	caps := launchCaps("claude")
	caps.With, caps.Worktree = true, true
	return caps
}

func TestLaunchWithNamesOtherProjectsAndGivesReposWorktrees(t *testing.T) {
	f := launchAPIFixture(t, withCaps())
	mk := func(dir string, repo bool) store.FolderProject {
		p, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent.ID, Dir: dir, IsRepo: repo})
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	site, lib, docs := mk("/home/tester/site", true), mk("/home/tester/lib", true), mk("/home/tester/docs", false)
	body := launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{
		"tool": "claude", "dir": site.Dir, "projectId": site.ID, "prompt": launchTestPrompt,
		"with": []map[string]string{{"projectId": lib.ID}, {"projectId": docs.ID, "label": "reference"}},
	})
	if code, _, raw := f.create(t, body); code != 200 {
		t.Fatal(code, raw)
	}
	sent := f.sent()
	if len(sent) != 1 || sent[0].Worktree == "" {
		t.Fatal("the session itself is isolated", sent)
	}
	got, ok := terminalproto.ParseWith(sent[0].With)
	want := []terminalproto.WithDir{
		{Dir: lib.Dir, Label: "change", Worktree: true},
		{Dir: docs.Dir, Label: "reference"},
	}
	if !ok || len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("with %q, want %v", sent[0].With, want)
	}
	// A resend of the same request keeps what was recorded, whatever the
	// projects have become.
	if err := f.st.DeleteFolderProjectFor(f.uid, lib.ID, 0); err != nil {
		t.Log("project not removed:", err)
	}
	if code, _, raw := f.create(t, body); code != 200 {
		t.Fatal("resend", code, raw)
	}
}

func TestLaunchWithRefusals(t *testing.T) {
	f := launchAPIFixture(t, withCaps())
	site, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: f.agent.ID, Dir: "/home/tester/site"})
	if err != nil {
		t.Fatal(err)
	}
	away, err := f.st.CreateFolderProjectFor(f.uid, store.FolderProject{Host: "server", Dir: "/srv/other"})
	if err != nil {
		t.Fatal(err)
	}
	try := func(with ...map[string]string) (int, map[string]any) {
		code, out, _ := f.create(t, launchBody(f.agent.ID, terminalbroker.ID(), map[string]any{"tool": "claude", "dir": site.Dir, "prompt": launchTestPrompt, "with": with}))
		return code, out
	}
	for name, tc := range map[string]struct {
		with []map[string]string
		code int
		want string
	}{
		"unknown project":  {[]map[string]string{{"projectId": "nope"}}, 404, "project_not_found"},
		"another machine":  {[]map[string]string{{"projectId": away.ID}}, 422, "project_machine_mismatch"},
		"the same project": {[]map[string]string{{"projectId": site.ID}}, 422, "with_invalid"},
		"bad label":        {[]map[string]string{{"projectId": site.ID, "label": "edit"}}, 422, "with_invalid"},
	} {
		if code, out := try(tc.with...); code != tc.code || out["code"] != tc.want {
			t.Errorf("%s: %d %v", name, code, out)
		}
	}
	if sent := f.sent(); len(sent) != 0 {
		t.Fatal("a refused launch reached the machine", sent)
	}
	old := launchAPIFixture(t, launchCaps("claude"))
	p, _ := old.st.CreateFolderProjectFor(old.uid, store.FolderProject{Host: old.agent.ID, Dir: "/home/tester/lib"})
	code, out, _ := old.create(t, launchBody(old.agent.ID, terminalbroker.ID(), map[string]any{"tool": "claude", "dir": "/home/tester/site", "prompt": launchTestPrompt, "with": []map[string]string{{"projectId": p.ID}}}))
	if code != 409 || out["code"] != "with_unsupported" {
		t.Fatal("a machine without with-dirs-v1 must refuse, not drop the folders", code, out)
	}
}
