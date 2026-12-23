package api

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/store"
)

func TestCommunityAndGroupAudienceAPI(t *testing.T) {
	srv, st := newAccountsSrvStore(t, "")
	creator, err := st.CreateUser("creator@example.com", "Creator", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	member, _ := st.CreateUser("member@example.com", "Member", "member", "hash")
	excluded, _ := st.CreateUser("excluded@example.com", "Excluded", "member", "hash")
	viewer, _ := st.CreateUser("viewer@example.com", "Viewer", "viewer", "hash")
	tokens := map[int64]string{}
	for _, u := range []store.User{creator, member, excluded, viewer} {
		token := fmt.Sprintf("token-%d", u.ID)
		tokens[u.ID] = token
		st.CreateAPIToken(u.ID, "test", auth.HashToken(token))
	}
	call := func(userID int64, method, path, body string) (int, string) {
		t.Helper()
		if userID == 0 {
			return doClient(t, srv.Client(), srv, method, path, body)
		}
		return doClient(t, srv.Client(), srv, method, path, body, "X-Reet-Token", tokens[userID])
	}
	code, body := call(creator.ID, "POST", "/api/v2/groups", `{"name":"Engineering","kind":"team"}`)
	if code != 200 {
		t.Fatal(body)
	}
	var groups struct{ Groups []store.Group }
	json.Unmarshal([]byte(body), &groups)
	id := groups.Groups[0].ID
	for _, email := range []string{member.Email, excluded.Email} {
		code, body = call(creator.ID, "POST", fmt.Sprintf("/api/v2/groups/%d/members", id), `{"email":"`+email+`","role":"member"}`)
		if code != 200 {
			t.Fatal(body)
		}
	}
	code, body = call(member.ID, "POST", fmt.Sprintf("/api/v2/groups/%d/members", id), `{"email":"viewer@example.com","role":"member"}`)
	if code == 200 {
		t.Fatal("ordinary group member changed membership")
	}
	code, body = call(creator.ID, "POST", "/api/v2/lists", fmt.Sprintf(`{"name":"Team private","visibility":"team","audience":{"groupId":%d,"groupRole":"editor","excluded":["excluded@example.com"]}}`, id))
	if code != 200 {
		t.Fatal(body)
	}
	var list store.ListDetail
	json.Unmarshal([]byte(body), &list)
	path := fmt.Sprintf("/api/v2/lists/%d", list.ID)
	if code, body = call(member.ID, "GET", path, ""); code != 200 {
		t.Fatal(body)
	}
	for _, method := range []string{"GET", "PATCH"} {
		if code, body = call(excluded.ID, method, path, `{"name":"No"}`); code != 404 {
			t.Fatalf("excluded %s got %d %s", method, code, body)
		}
	}
	if code, body = call(0, "GET", "/api/community", ""); code != 200 || strings.Contains(body, "Team private") {
		t.Fatalf("anonymous community leaked private list: %s", body)
	}
	if code, _ = call(viewer.ID, "POST", "/api/v2/groups", `{"name":"No","kind":"team"}`); code != 403 {
		t.Fatal("read-only account created group")
	}
	// The default audience is personal; publication is a separate explicit choice.
	code, body = call(creator.ID, "POST", "/api/v2/lists", `{"name":"Personal by default"}`)
	if code != 200 {
		t.Fatal(body)
	}
	var personal store.ListDetail
	json.Unmarshal([]byte(body), &personal)
	if personal.Visibility != "personal" {
		t.Fatal("new list default is too broad")
	}
	if code, _ = call(member.ID, "GET", fmt.Sprintf("/api/v2/lists/%d", personal.ID), ""); code != 404 {
		t.Fatal("personal list is readable by another account")
	}
	if code, body = call(creator.ID, "PATCH", path, `{"visibility":"public","audience":{"people":[],"excluded":[]}}`); code != 200 {
		t.Fatal(body)
	}
	if code, body = call(0, "GET", "/api/community", ""); code != 200 || !strings.Contains(body, "Team private") || strings.Contains(body, "creator@example.com") || strings.Contains(body, "excluded@example.com") {
		t.Fatalf("public discovery %d %s", code, body)
	}
	if code, body = call(0, "GET", "/api/v2/public/lists/"+list.Slug, ""); code != 200 || strings.Contains(body, "creator@example.com") || strings.Contains(body, "audience") {
		t.Fatalf("anonymous list %d %s", code, body)
	}
	if code, _ = call(0, "GET", "/api/v2/groups", ""); code != 401 {
		t.Fatal("anonymous group directory exposed")
	}
	if code, body = call(creator.ID, "PATCH", path, `{"visibility":"personal","audience":{"people":[],"excluded":[]}}`); code != 200 {
		t.Fatal(body)
	}
	if code, _ = call(0, "GET", "/api/v2/public/lists/"+list.Slug, ""); code != 404 {
		t.Fatal("unpublished link still public")
	}
}

// The page sends a new visibility without the audience when nobody was added or taken off in the form, so the server must
// keep the people and exclusions the list has now, as far as the new visibility allows them.
func TestANewVisibilityAloneKeepsWhoIsOnTheListAsFarAsItAllows(t *testing.T) {
	srv, st := newAccountsSrvStore(t, "")
	st.SetSetting("link_lists_enabled", "1")
	owner, err := st.CreateUser("owner@example.com", "Owner", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	st.CreateAPIToken(owner.ID, "test", auth.HashToken("token"))
	for _, name := range []string{"kept", "excluded"} {
		if _, err := st.CreateUser(name+"@example.com", name, "member", "hash"); err != nil {
			t.Fatal(err)
		}
	}
	group, err := st.CreateGroup(owner.ID, "member", "Engineering", "team", 0)
	if err != nil {
		t.Fatal(err)
	}
	people, excluded := []store.AudiencePerson{{Email: "kept@example.com", Role: "editor"}}, []string{"excluded@example.com"}
	before := map[string]store.Audience{
		"team":    {GroupID: group.ID, GroupRole: "editor", People: people, Excluded: excluded},
		"private": {People: people, Excluded: excluded},
		"public":  {People: people},
		"link":    {People: people},
		"members": {People: people},
	}
	for from, audience := range before {
		// To a team is left out: that needs a group, so the audience goes with it.
		for _, to := range []string{"private", "public", "link", "personal"} {
			want := store.Audience{People: people, Excluded: []string{}}
			if to == "private" && len(audience.Excluded) > 0 {
				want.Excluded = excluded
			}
			if to == "personal" {
				want.People = []store.AudiencePerson{}
			}
			list, err := st.SaveAudienceList(owner.ID, "member", 0, "Toolkit", "", from, audience)
			if err != nil {
				t.Fatal(from, err)
			}
			code, body := doClient(t, srv.Client(), srv, "PATCH", fmt.Sprintf("/api/v2/lists/%d", list.ID), `{"visibility":"`+to+`"}`, "X-Reet-Token", "token")
			got, err := st.AudienceFor(list.ID)
			if code != 200 || err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("%s to %s: %d %s %v\n got %+v\nwant %+v", from, to, code, body, err, got, want)
			}
		}
	}
}
