package api

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/skillbundle"
	"github.com/eyupio/reet.sh/internal/store"
)

func TestCoreSkillsAPIRequiresAccountScopedWriterAndExactVersion(t *testing.T) {
	srv, st, agent, secret, token := privateFixture(t, AuthAccounts, "")
	uid, _ := st.DefaultOwner()
	base := ""
	saved, err := st.SaveLibraryContentFor(uid, "", store.PrivateSkillWrite{
		RequestID: "core_api_selection_001", ExpectedBase: &base, Name: "sample",
		Files: []skillbundle.ContentFile{{Path: "SKILL.md", Data: []byte("---\nname: sample\ndescription: Sample skill\n---\nUse it.\n")}},
	})
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/v2/sync/skills/core"
	read := privateSkillHTTP(t, srv, "GET", path, "", "", "", token)
	var v store.CoreSkillSet
	if read.Code != 200 || json.Unmarshal(read.Body.Bytes(), &v) != nil || len(v.Options) != 1 || read.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(read.Code, read.Body.String())
	}
	write := func(key, body string, want int) {
		t.Helper()
		w := privateSkillHTTP(t, srv, "PUT", path, body, "", "", key)
		if w.Code != want {
			t.Fatalf("%d, want %d: %s", w.Code, want, w.Body.String())
		}
	}
	selection, _ := json.Marshal(map[string]any{"expected": 0, "members": []store.CoreSkillMember{{Item: v.Options[0].Item, Revision: saved.Revision.ID}}})
	for _, role := range []string{"viewer", "member"} {
		u, err := st.CreateUser(role+"@core.example.test", role, role, "")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = st.CreateAPIToken(u.ID, role, auth.HashToken(role+"-core")); err != nil {
			t.Fatal(err)
		}
		want := 422
		if role == "viewer" {
			want = 403
		}
		write(role+"-core", string(selection), want)
	}
	write(token, `{"members":[]}`, 400)
	write(token, `{"expected":0}`, 400)
	for _, method := range []string{"GET", "PUT"} {
		r := httptest.NewRequest(method, "https://reet.example"+path, strings.NewReader(string(selection)))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Reet-Agent", agent.ID)
		r.Header.Set("X-Reet-Agent-Key", secret)
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, r)
		if w.Code < 400 {
			t.Fatalf("enrolment credentials accepted for %s: %d", method, w.Code)
		}
	}
	write(token, string(selection), 204)
	write(token, `{"expected":0,"members":[]}`, 409)
	write(token, `{"expected":1,"members":[]}`, 204)
}
