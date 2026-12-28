package store

import "testing"

func TestRepoFolderFindsTheRepositoryASessionWasStartedIn(t *testing.T) {
	for _, c := range []struct{ dir, repo, want string }{
		{"/home/dev/Site", "site", "/home/dev/Site"},
		{"/home/dev/site/web/src", "site", "/home/dev/site"},
		{"/home/site/other/", "site", "/home/site"},
		{"/home/dev/other", "site", ""},
		{"/home/dev/.reet/worktrees/site/site/run", "site", ""},
		{"site", "site", ""},
		{"", "repo", ""},
		{"/", "repo", ""},
	} {
		if got := repoFolder(c.dir, c.repo); got != c.want {
			t.Errorf("repoFolder(%q, %q) = %q, want %q", c.dir, c.repo, got, c.want)
		}
	}
}
