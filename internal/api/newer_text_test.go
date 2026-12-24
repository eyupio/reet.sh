package api

import (
	"strings"
	"testing"
)

// Text saved in Write a skill that reet has no copy of yet (its storage was full) stops every other change of the skill's
// text. Opening the skill again cannot help, so each refusal says where the newer text is and what to do.
func TestARefusalForNewerTextSaysWhereItIs(t *testing.T) {
	e, item, revs := historyEnv(t)
	e.editedOn(t, "notes", "~/.agents/.reet-backups/2026-11-18/agents-notes")
	if _, err := e.db(t).Exec(`UPDATE hosted_skills SET content=content||'Newer.' WHERE slug='notes'`); err != nil {
		t.Fatal(err)
	}
	const edit = `{"revision":"`
	files := `","files":[{"path":"SKILL.md","data":"LS0tCm5hbWU6IG5vdGVzCmRlc2NyaXB0aW9uOiB4Ci0tLQpib2R5Cg==","executable":false}]}`
	for name, c := range map[string]struct{ method, path, body string }{
		"the library editor": {"PUT", "/api/v2/skills/" + item + "/content", edit + revs[1] + files},
		"put back":           {"POST", "/api/v2/library-history/" + item + "/restore", edit + revs[0] + `","head":"` + revs[1] + `"}`},
		"use this version":   {"POST", "/api/v2/skills/" + item + "/use-version", `{"agentId":"` + e.agent.ID + `"}`},
	} {
		code, raw := e.owner(t, c.method, c.path, c.body)
		if code != 409 || !strings.Contains(raw, "Write a skill holds newer text for this skill") || strings.Contains(raw, "pen it again") {
			t.Errorf("%s: %d %s", name, code, raw)
		}
	}
	// A skill that really changed still says so.
	if code, raw := e.owner(t, "PUT", "/api/v2/skills/"+item+"/content", edit+revs[0]+files); code != 409 || !strings.Contains(raw, "changed since you opened it") {
		t.Errorf("an older revision: %d %s", code, raw)
	}
}

// Retry on a written skill copies its text at once, so the page read after it shows how that went.
func TestRetryCopiesAWrittenSkill(t *testing.T) {
	e := newReconcileEnv(t)
	item := e.writtenSkill(t, "notes")
	if _, err := e.db(t).Exec(`UPDATE hosted_skills SET content=content||'Newer.' WHERE slug='notes'; UPDATE library_items SET problem='no room' WHERE name='notes'`); err != nil {
		t.Fatal(err)
	}
	if h := e.page(t, "active").row(t, "notes").Health; h.State != "fetch-failed" || h.Reason != "no room" || h.NoRetry {
		t.Fatalf("before: %+v", h)
	}
	if code, raw := e.owner(t, "POST", "/api/v2/skills/retry", `{"items":["`+item+`"]}`); code != 200 || !strings.Contains(raw, `"retried":1`) {
		t.Fatalf("retry: %d %s", code, raw)
	}
	if h := e.page(t, "active").row(t, "notes").Health; h.State == "fetch-failed" {
		t.Errorf("after: %+v", h)
	}
}
