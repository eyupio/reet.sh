package api

import (
	"strings"
	"testing"
)

// Tags go only on skills in the caller's library: an unknown id is a 404 with nothing written, and a bulk tag counts
// only the skills it really tagged.
func TestTagsLandOnlyOnSkillsInTheLibrary(t *testing.T) {
	srv := newSrv(t, deadFetcher(t), "")
	do(t, srv, "POST", "/api/skills", `{"input":"a/b/mine"}`)
	if code, b := do(t, srv, "POST", "/api/skill/tags", `{"id":"nope/x/y","add":["stray"],"remove":[]}`); code != 404 {
		t.Fatalf("unknown skill: %d %s", code, b)
	}
	if code, b := do(t, srv, "POST", "/api/skills/tags", `{"ids":["a/b/mine","nope/x/y"],"add":["bulk"],"remove":[]}`); code != 200 || !strings.Contains(b, `"tagged":1`) {
		t.Fatalf("bulk tag: %d %s", code, b)
	}
	code, b := do(t, srv, "GET", "/api/tags", "")
	if code != 200 || !strings.Contains(b, `"name":"bulk","count":1`) {
		t.Fatalf("tags: %d %s", code, b)
	}
	if strings.Contains(b, `"name":"stray","count":1`) {
		t.Fatalf("a tag was written for a skill outside the library: %s", b)
	}
}
