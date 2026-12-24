package api

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// The two refusals of a save that would replace text its page has not read, by the names the page goes by.
func TestASaveSaysWhatItIsBasedOn(t *testing.T) {
	e := newReconcileEnv(t)
	send := func(method, path, body string, want int, code string) (at struct{ UpdatedAt, Before int64 }) {
		t.Helper()
		got, raw := e.owner(t, method, path, body)
		if got != want || (code != "" && !strings.Contains(raw, `"code":"`+code+`"`)) {
			t.Fatalf("%s %s: %d %s", method, path, got, raw)
		}
		_ = json.Unmarshal([]byte(raw), &at)
		return at
	}
	text := func(body, more string) string {
		return `{"content":"---\nname: reet-one\ndescription: A skill.\n---\n\n` + body + `\n","files":{}` + more + `}`
	}
	const one = "/api/v2/hosting/skills/reet-one"
	first := send("PUT", one, text("One", `,"new":true,"status":"archived"`), 200, "")
	send("PUT", one, text("Mine", `,"new":true`), 409, "hosted_name_taken")
	base := func(at int64) string { return fmt.Sprintf(`,"updatedAt":%d`, at) }
	second := send("PUT", one, text("Two", base(first.UpdatedAt)), 200, "")
	send("PUT", one, text("Mine", base(first.UpdatedAt)), 409, "hosted_skill_changed")
	send("POST", one+"/rename", `{"name":"reet-two"`+base(first.UpdatedAt)+`}`, 409, "hosted_skill_changed")
	// Unpublish says which version it was, so a page that had read that one can go on.
	send("POST", "/api/v2/hosting/username", `{"username":"writer"}`, 200, "")
	var hosting struct{ Skills []struct{ ItemID string } }
	_, raw := e.owner(t, "GET", "/api/v2/hosting", "")
	if err := json.Unmarshal([]byte(raw), &hosting); err != nil || len(hosting.Skills) != 1 {
		t.Fatal(raw, err)
	}
	public := send("POST", "/api/v2/skills/"+hosting.Skills[0].ItemID+"/publish", `{"public":true}`, 200, "")
	if public.Before != second.UpdatedAt || public.UpdatedAt <= public.Before {
		t.Fatalf("published: %+v after %+v", public, second)
	}
	// Shown off the machines and switched on since is another version as well.
	send("POST", "/api/v2/skills/status", `{"ids":["`+hosting.Skills[0].ItemID+`"],"status":"active"}`, 200, "")
	send("PUT", one, text("Mine", base(public.UpdatedAt)+`,"published":true,"status":"archived"`), 409, "hosted_skill_changed")
	renamed := send("POST", one+"/rename", `{"name":"reet-two"`+base(public.UpdatedAt)+`}`, 200, "")
	// Its old name is no skill's now, and an old page brings none back, whether or not the name would do for a new one.
	send("PUT", one, text("Mine", base(renamed.UpdatedAt)+`,"published":true`), 409, "hosted_skill_changed")
	send("PUT", "/api/v2/hosting/skills/one", strings.Replace(text("Mine", base(renamed.UpdatedAt)), "reet-one", "one", 1), 409, "hosted_skill_changed")
	if _, raw := e.owner(t, "GET", "/api/v2/hosting", ""); strings.Count(raw, `"slug"`) != 1 {
		t.Fatal(raw)
	}
	// Deleted on the Skills page it is not purged yet, and is no skill to rename.
	send("POST", "/api/v2/skills/delete", `{"ids":["`+hosting.Skills[0].ItemID+`"],"writtenConfirmed":true}`, 200, "")
	send("POST", "/api/v2/hosting/skills/reet-two/rename", `{"name":"reet-three"`+base(renamed.UpdatedAt)+`}`, 404, "")
}

// A page left open from before versions sends none with a rename, and the one it had read with the words after it.
func TestAPageFromBeforeVersionsRenamesAndSaves(t *testing.T) {
	e := newReconcileEnv(t)
	const save = "/api/v2/hosting/skills/"
	text := func(name, body string, at int64) string {
		return fmt.Sprintf(`{"slug":%q,"content":"---\nname: %s\ndescription: A skill.\n---\n\n%s\n","files":{},"published":false,"createdAt":1,"updatedAt":%d}`, name, name, body, at)
	}
	var read struct{ UpdatedAt int64 }
	code, raw := e.owner(t, "PUT", save+"reet-one", text("reet-one", "One", 0))
	if err := json.Unmarshal([]byte(raw), &read); code != 200 || err != nil {
		t.Fatal(code, raw, err)
	}
	if code, raw = e.owner(t, "POST", save+"reet-one/rename", `{"name":"reet-two"}`); code != 200 {
		t.Fatal(code, raw)
	}
	if code, raw = e.owner(t, "PUT", save+"reet-two", text("reet-two", "Two", read.UpdatedAt)); code != 200 || !strings.Contains(raw, "Two") {
		t.Fatalf("the words typed with the new name: %d %s", code, raw)
	}
	if code, raw = e.owner(t, "PUT", save+"reet-one", text("reet-one", "Mine", read.UpdatedAt)); code != 409 || !strings.Contains(raw, `"hosted_skill_changed"`) {
		t.Fatalf("a tab with the old name: %d %s", code, raw)
	}
}
