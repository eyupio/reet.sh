package terminalproto

import "testing"

func TestWithValidation(t *testing.T) {
	base := Create{Title: "t", Cols: 80, Rows: 24, Tool: "claude", Dir: "/home/u/site", Worktree: "0123456789abcdef", Project: "site"}
	dir := func(d string, worktree bool) WithDir { return WithDir{Dir: d, Label: WithChange, Worktree: worktree} }
	with := func(c Create, dirs ...WithDir) Create { c.With = EncodeWith(dirs); return c }
	five := []WithDir{dir("/a/1", false), dir("/a/2", false), dir("/a/3", false), dir("/a/4", false), dir("/a/5", false)}
	plain := base
	plain.Worktree, plain.Project = "", ""
	chat := base
	chat.Structured = true
	resume := base
	resume.Resume = true
	for name, tc := range map[string]struct {
		c  Create
		ok bool
	}{
		"none":                  {base, true},
		"one with a worktree":   {with(base, dir("/home/u/lib", true)), true},
		"one without":           {with(base, dir("/home/u/lib", false)), true},
		"worktree needs one":    {with(plain, dir("/home/u/lib", true)), false},
		"plain session extras":  {with(plain, dir("/home/u/lib", false)), true},
		"same folder":           {with(base, dir("/home/u/site", false)), false},
		"same worktree name":    {with(base, dir("/other/site", true)), false},
		"same name, no tree":    {with(base, dir("/other/site", false)), true},
		"too many":              {with(base, five...), false},
		"relative":              {with(base, dir("lib", false)), false},
		"bad label":             {with(base, WithDir{Dir: "/a/b", Label: "edit"}), false},
		"base without worktree": {with(base, WithDir{Dir: "/a/b", Label: WithChange, Base: "main"}), false},
		"chat":                  {with(chat, dir("/a/b", false)), false},
		"resume":                {with(resume, dir("/a/b", false)), false},
		"not json":              {Create{Title: "t", Cols: 80, Rows: 24, Tool: "claude", Dir: "/a", With: "x"}, false},
	} {
		if got := tc.c.Validate() == nil; got != tc.ok {
			t.Errorf("%s: valid=%v, want %v", name, got, tc.ok)
		}
	}
}

func TestWithCapability(t *testing.T) {
	feats := LaunchFeature + "," + WithFeature
	ok := Capabilities{ProtocolVersion: Version, OS: "linux", OSUser: "u", TerminalEnabled: true, Readiness: Ready, TerminalControl: true, Launch: true, With: true}
	if err := ok.ValidateFor(feats); err != nil {
		t.Fatal(err)
	}
	if err := ok.ValidateFor(LaunchFeature); err == nil {
		t.Fatal("with accepted without the negotiated feature")
	}
}

func TestWithTreesAreTheSessionsRunInEachRepository(t *testing.T) {
	c := Create{Worktree: "0123456789abcdef", Project: "site", With: EncodeWith([]WithDir{
		{Dir: "/home/u/code/My Lib", Label: WithChange, Worktree: true},
		{Dir: "/home/u/docs", Label: WithReference},
	})}
	got := c.WithTrees("/home/u/.reet/worktrees/site/site/0123456789abcdef")
	want := Slug("My Lib", "repo")
	if len(got) != 1 || got[0].Repo != want || got[0].Path != "/home/u/.reet/worktrees/site/"+want+"/0123456789abcdef" {
		t.Fatal(got)
	}
	if len((Create{}).WithTrees("/x/.reet/worktrees/p/r/0123456789abcdef")) != 0 {
		t.Fatal("a create without extras has none")
	}
}
