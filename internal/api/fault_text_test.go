package api

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/meta"
	"github.com/eyupio/reet.sh/internal/store/storetest"
)

// A fault in the database is the operator's to read in the log. Someone who is
// not signed in, looking at the sign-in page, the community or a public list,
// gets a sentence, not "database is locked" or SQL that names tables.
func TestAnonymousRoutesDoNotShowDatabaseErrors(t *testing.T) {
	t.Parallel()
	st, err := storetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	h := New(st, meta.Fetcher{}, "", WithAuthMode(AuthAccounts))
	ts := httptest.NewServer(h)
	t.Cleanup(func() { ts.Close(); h.Close() })
	st.Close() // every query from here on fails
	for _, c := range []struct{ method, path, body string }{
		{"GET", "/api/community", ""},
		{"GET", "/api/v2/public/lists/some-list", ""},
		{"GET", "/l/some-list/.well-known/agent-skills/index.json", ""},
		{"GET", "/l/some-list/.well-known/agent-skills/reet-x/SKILL.md", ""},
		{"POST", "/api/v2/auth/sign-in", `{"email":"sam@example.com","password":"a long enough password"}`},
	} {
		code, body := do(t, ts, c.method, c.path, c.body)
		if code != 500 {
			t.Errorf("%s %s answered %d, want 500: %s", c.method, c.path, code, body)
		}
		if lower := strings.ToLower(body); strings.Contains(lower, "sql") || strings.Contains(lower, "database") || strings.Contains(lower, "closed") {
			t.Errorf("%s %s shows a database error to anyone: %s", c.method, c.path, body)
		}
	}
}
