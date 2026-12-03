package api

import (
	"net/http"
	"strconv"
	"testing"

	"github.com/eyupio/reet.sh/internal/auth"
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
