package api

import (
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/ref"
)

// A role change or a removal names someone already on the list, and a list is never handed to a disabled account.
func TestListMemberChangesNeedAMemberAndTransferNeedsAnActiveAccount(t *testing.T) {
	t.Parallel()
	srv, st := newAccountsSrvStore(t, "bootstrap")
	owner := &http.Client{Jar: mustJar(t)}
	if code, _ := doClient(t, owner, srv, "POST", "/api/v2/auth/setup", `{"name":"Owner","email":"owner@example.com","password":"long-enough-password"}`, "X-Reet-Token", "bootstrap"); code != 200 {
		t.Fatalf("setup: %d", code)
	}
	hash, _ := auth.HashPassword("long-enough-password")
	bob, err := st.CreateUser("bob@example.com", "Bob", "member", hash)
	if err != nil {
		t.Fatal(err)
	}
	stranger, err := st.CreateUser("stranger@example.com", "Stranger", "member", hash)
	if err != nil {
		t.Fatal(err)
	}
	code, body := doClient(t, owner, srv, "POST", "/api/v2/lists", `{"name":"Launch pack","visibility":"private"}`)
	if code != 200 {
		t.Fatalf("create list: %d %s", code, body)
	}
	lists, err := st.ListListsFor(1, "owner")
	if err != nil || len(lists) != 1 {
		t.Fatalf("lists %v %v", lists, err)
	}
	base := "/api/v2/lists/" + strconv.FormatInt(lists[0].ID, 10)
	if code, body := doClient(t, owner, srv, "PATCH", base+"/members", `{"userId":`+strconv.FormatInt(stranger.ID, 10)+`,"role":"viewer"}`); code != 404 {
		t.Fatalf("role change for someone not on the list: %d %s", code, body)
	}
	if code, body := doClient(t, owner, srv, "DELETE", base+"/members?userId="+strconv.FormatInt(stranger.ID, 10), ""); code != 404 {
		t.Fatalf("removing someone not on the list: %d %s", code, body)
	}
	if _, e := st.ListAccessFor(stranger.ID, "member", lists[0].ID); e == nil {
		t.Fatal("a role change put a stranger on the list")
	}
	if code, body := doClient(t, owner, srv, "POST", base+"/members", `{"email":"bob@example.com","role":"editor"}`); code != 200 {
		t.Fatalf("add bob: %d %s", code, body)
	}
	if code, body := doClient(t, owner, srv, "PATCH", base+"/members", `{"userId":`+strconv.FormatInt(bob.ID, 10)+`,"role":"viewer"}`); code != 200 {
		t.Fatalf("role change for a member: %d %s", code, body)
	}
	if err := st.SetUserDisabled(bob.ID, true); err != nil {
		t.Fatal(err)
	}
	if code, body := doClient(t, owner, srv, "POST", base+"/transfer", `{"userId":`+strconv.FormatInt(bob.ID, 10)+`}`); code != 400 {
		t.Fatalf("transfer to a disabled account: %d %s", code, body)
	}
	if a, e := st.ListAccessFor(bob.ID, "member", lists[0].ID); e != nil || a.List.OwnerID == bob.ID {
		t.Fatalf("list changed hands: %+v %v", a, e)
	}
	if code, body := doClient(t, owner, srv, "DELETE", base+"/members?userId="+strconv.FormatInt(bob.ID, 10), ""); code != 200 {
		t.Fatalf("removing a member: %d %s", code, body)
	}
}

// Reordering, removing several and adding some follow the list's own roles, change nothing when they are refused, and
// the date a skill joined is told to people signed in only.
func TestListOrderBulkRemoveAndAddingSome(t *testing.T) {
	t.Parallel()
	srv, st := newAccountsSrvStore(t, "bootstrap")
	owner := &http.Client{Jar: mustJar(t)}
	if code, _ := doClient(t, owner, srv, "POST", "/api/v2/auth/setup", `{"name":"Owner","email":"owner@example.com","password":"long-enough-password"}`, "X-Reet-Token", "bootstrap"); code != 200 {
		t.Fatalf("setup: %d", code)
	}
	list, err := st.CreateList(1, "Picks", "", "public")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"o/r/a", "o/r/b", "o/r/c"} {
		r, err := ref.Parse(id)
		if err != nil {
			t.Fatal(err)
		}
		if err = st.EnsureSkill(r); err != nil {
			t.Fatal(err)
		}
		if err = st.AddListSkill(list.ID, id, "", 1); err != nil {
			t.Fatal(err)
		}
	}
	hash, _ := auth.HashPassword("long-enough-password")
	signIn := func(email, listRole string) *http.Client {
		u, err := st.CreateUser(email, email, "member", hash)
		if err != nil {
			t.Fatal(err)
		}
		if err = st.AddListMember(list.ID, u.ID, listRole); err != nil {
			t.Fatal(err)
		}
		c := &http.Client{Jar: mustJar(t)}
		if code, body := doClient(t, c, srv, "POST", "/api/v2/auth/sign-in", `{"email":"`+email+`","password":"long-enough-password"}`); code != 200 {
			t.Fatalf("sign in: %d %s", code, body)
		}
		return c
	}
	editor, viewer := signIn("editor@example.com", "editor"), signIn("viewer@example.com", "viewer")
	base := "/api/v2/lists/" + strconv.FormatInt(list.ID, 10)
	want := func(c *http.Client, method, path, body string, status int, contains ...string) string {
		t.Helper()
		code, got := doClient(t, c, srv, method, base+path, body)
		if code != status {
			t.Fatalf("%s %s %s: %d %s", method, path, body, code, got)
		}
		for _, s := range contains {
			if !strings.Contains(got, s) {
				t.Fatalf("%s %s %s: no %q in %s", method, path, body, s, got)
			}
		}
		return got
	}

	want(viewer, "PUT", "/order", `{"ids":["o/r/c","o/r/a","o/r/b"]}`, 403)
	got := want(editor, "PUT", "/order", `{"ids":["o/r/c","o/r/a","o/r/b"]}`, 200, `"addedAt":`)
	if c, a := strings.Index(got, "o/r/c"), strings.Index(got, "o/r/a"); c < 0 || c > a {
		t.Fatalf("order: %s", got)
	}
	want(editor, "PUT", "/order", `{"ids":["o/r/c","o/r/a"]}`, 409,
		`"code":"list_changed"`, "This list changed. Reload to see it as it is now.")
	if code, body := doClient(t, &http.Client{}, srv, "GET", "/api/v2/public/lists/"+list.Slug, ""); code != 200 || !strings.Contains(body, "o/r/a") || strings.Contains(body, "addedAt") {
		t.Fatalf("public: %d %s", code, body)
	}

	tooMany := strings.Repeat(`"o/r/a",`, 100) + `"o/r/a"`
	want(viewer, "POST", "/add-to-shelf", `{"ids":[]}`, 400)
	want(viewer, "POST", "/add-to-shelf", `{"ids":[`+tooMany+`]}`, 400)
	want(viewer, "POST", "/add-to-shelf", `{"ids":["o/r/a","o/r/x"]}`, 404)
	want(viewer, "POST", "/add-to-shelf", `{"ids":["o/r/a","o/r/b"]}`, 200, `"added":2`)
	want(viewer, "POST", "/add-to-shelf", `{"status":"active"}`, 200, `"added":1`)

	want(viewer, "DELETE", "/skills?id=o/r/a&id=o/r/b", "", 403)
	want(editor, "DELETE", "/skills?"+strings.Repeat("id=o/r/a&", 101), "", 400)
	want(editor, "DELETE", "/skills?id=o/r/a&id=o/r/x", "", 404, "that skill is not on this list")
	want(editor, "DELETE", "/skills?id=o/r/a&id=o/r/b&id=o/r/a", "", 200, `"skillCount":1`)
	want(editor, "DELETE", "/skills?id=o/r/c", "", 200, `"skillCount":0`)
	events, err := st.ListEvents(100, "")
	if err != nil {
		t.Fatal(err)
	}
	actions := map[string]int{}
	for _, e := range events {
		actions[e.Action]++
	}
	if actions["list-skill-remove"] != 3 || actions["list-update"] != 1 {
		t.Fatalf("events: %v", actions)
	}
}
