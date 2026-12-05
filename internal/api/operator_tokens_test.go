package api

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/auth"
	"github.com/eyupio/reet.sh/internal/backup"
	"github.com/eyupio/reet.sh/internal/meta"
	"github.com/eyupio/reet.sh/internal/oidc"
	"github.com/eyupio/reet.sh/internal/oidc/oidctest"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/store/storetest"
)

const refusedBrowser = "do this from a signed-in browser"

// operatorEnv is a controller with accounts, instance copies and single
// sign-on, the three things the operator routes work on, and one account of
// each role with its own browser session.
type operatorEnv struct {
	t        *testing.T
	ts       *httptest.Server
	st       *store.Store
	owner    store.User
	admin    store.User
	member   store.User
	ownerSes []string
	adminSes []string
	memSes   []string
	personal string // the owner's personal API token
	logs     *bytes.Buffer
}

func newOperatorEnv(t *testing.T) *operatorEnv {
	t.Helper()
	st, err := storetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	e := &operatorEnv{t: t, st: st, logs: &bytes.Buffer{}}
	hash, _ := auth.HashPassword("owner password 123")
	if e.owner, _, err = st.CreateFirstOwner("owner@example.com", "Owner", "owner", hash); err != nil {
		t.Fatal(err)
	}
	if e.admin, err = st.CreateUser("admin@example.com", "Admin", "admin", "hash"); err != nil {
		t.Fatal(err)
	}
	if e.member, err = st.CreateUser("member@example.com", "Member", "member", "hash"); err != nil {
		t.Fatal(err)
	}
	e.ownerSes, e.adminSes, e.memSes = e.session(e.owner), e.session(e.admin), e.session(e.member)
	e.personal = "reet_" + e.token()
	if _, err := st.CreateAPIToken(e.owner.ID, "personal", auth.HashToken(e.personal)); err != nil {
		t.Fatal(err)
	}
	idp := oidctest.New(t)
	vars := map[string]string{
		"REET_OIDC_ISSUER": idp.Issuer, "REET_OIDC_CLIENT_ID": oidctest.ClientID, "REET_OIDC_CLIENT_SECRET": "s3cret",
		"REET_OIDC_REDIRECT_URL": "http://localhost/api/v2/auth/oidc/callback",
	}
	provider, err := oidc.FromEnv(func(k string) string { return vars[k] })
	if err != nil || provider == nil {
		t.Fatalf("provider: %v %v", provider, err)
	}
	sealer, _ := backup.NewSealer(importKey, "test")
	svc := backup.New(st, backup.Config{Dir: filepath.Join(t.TempDir(), "backups"), Sealer: sealer, Usable: true, KeySource: "test", Key: importKey})
	e.ts = httptest.NewServer(New(st, meta.Fetcher{}, "", WithAuthMode(AuthAccounts), WithOIDC(provider), WithBackups(svc)))
	t.Cleanup(func() { e.ts.Close(); st.Close() })
	log.SetOutput(e.logs)
	t.Cleanup(func() { log.SetOutput(testLogOutput) })
	return e
}

// testLogOutput is where the log went before a test captured it.
var testLogOutput = log.Writer()

func (e *operatorEnv) token() string {
	raw, err := auth.NewToken()
	if err != nil {
		e.t.Fatal(err)
	}
	return raw
}

func (e *operatorEnv) session(u store.User) []string {
	raw := e.token()
	if err := e.st.CreateSession(auth.HashToken(raw), u.ID, time.Now().Add(time.Hour).UnixMilli(), "test"); err != nil {
		e.t.Fatal(err)
	}
	return []string{"Cookie", sessionCookie + "=" + raw}
}

// make has the owner's browser make a token and returns its secret and id.
func (e *operatorEnv) make(name string, days int) (string, int64) {
	e.t.Helper()
	code, body := do(e.t, e.ts, "POST", operatorTokensPath, `{"name":"`+name+`","expiresInDays":`+strconv.Itoa(days)+`}`, e.ownerSes...)
	if code != http.StatusCreated {
		e.t.Fatalf("make a token: %d %s", code, body)
	}
	var out struct {
		ID    int64  `json:"id"`
		Token string `json:"token"`
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil || !strings.HasPrefix(out.Token, "reet_op_") {
		e.t.Fatalf("token reply: %s %v", body, err)
	}
	return out.Token, out.ID
}

func bearer(token string) []string { return []string{"Authorization", "Bearer " + token} }

func (e *operatorEnv) events(action string) []store.Event {
	e.t.Helper()
	all, err := e.st.ListAllEvents(500, "")
	if err != nil {
		e.t.Fatal(err)
	}
	var out []store.Event
	for _, ev := range all {
		if ev.Action == action {
			out = append(out, ev)
		}
	}
	return out
}

// The six routes an operator token may call, each with a request that does
// its work against the fixture.
func (e *operatorEnv) listedRoutes(copyID string) []adminRoute {
	sso := `{"label":"","passwordLogin":true,"autoCreate":false,"linkByEmail":false,"defaultRole":"viewer","nameClaim":"","emailClaim":"","groupsClaim":"","scopes":["openid","profile","email"],"adminGroups":[],"memberGroups":[],"viewerGroups":[]}`
	return []adminRoute{
		{"POST", "/api/v2/admin/backups/run", `{}`},
		{"GET", "/api/v2/admin/backups/items/" + copyID + "/download", ""},
		{"PATCH", "/api/v2/admin/backups", `{"keep":7}`},
		{"PATCH", "/api/v2/admin/users", `{"id":` + strconv.FormatInt(e.member.ID, 10) + `,"role":"viewer"}`},
		{"POST", "/api/v2/admin/users/revoke", `{"id":` + strconv.FormatInt(e.member.ID, 10) + `}`},
		{"PATCH", "/api/v2/admin/sso", sso},
	}
}

// runCopy has the owner's browser take an instance copy, so a download has
// something to fetch, and returns its id.
func (e *operatorEnv) runCopy() string {
	e.t.Helper()
	code, body := do(e.t, e.ts, "POST", "/api/v2/admin/backups/run", `{}`, e.ownerSes...)
	var item struct {
		ID string `json:"id"`
	}
	if code != 200 || json.Unmarshal([]byte(body), &item) != nil || item.ID == "" {
		e.t.Fatalf("run a copy: %d %s", code, body)
	}
	return item.ID
}

func TestOnlyTheOwnersSignedInBrowserMakesAnOperatorToken(t *testing.T) {
	e := newOperatorEnv(t)
	opToken, _ := e.make("first", 0)
	body := `{"name":"second"}`
	for name, c := range map[string]struct {
		hdr  []string
		want int
		msg  string
	}{
		"personal token":        {[]string{"X-Reet-Token", e.personal}, 403, "manage operator tokens from a signed-in browser"},
		"personal bearer":       {bearer(e.personal), 403, "manage operator tokens from a signed-in browser"},
		"an operator token":     {bearer(opToken), 403, refusedBrowser},
		"operator beside owner": {append(bearer(opToken), e.ownerSes...), 403, refusedBrowser},
		"no session":            {nil, 401, ""},
		"an admin's browser":    {e.adminSes, 403, "the owner only"},
		"a member's browser":    {e.memSes, 403, "the owner only"},
		"cross-site":            {append([]string{"Sec-Fetch-Site", "cross-site"}, e.ownerSes...), 403, "cross-site"},
	} {
		code, text := do(t, e.ts, "POST", operatorTokensPath, body, c.hdr...)
		if code != c.want || !strings.Contains(text, c.msg) {
			t.Errorf("%s: %d %s", name, code, text)
		}
	}
	list, _ := e.st.ListOperatorTokens(e.owner.ID)
	if len(list) != 1 {
		t.Fatalf("a refused request made a token: %+v", list)
	}
	for _, bad := range []string{`{"name":""}`, `{"name":"   "}`, `{"name":"` + strings.Repeat("x", 81) + `"}`,
		`{"name":"a","expiresInDays":-1}`, `{"name":"a","expiresInDays":4000}`, `{"name":"a","surprise":1}`} {
		if code, text := do(t, e.ts, "POST", operatorTokensPath, bad, e.ownerSes...); code != 400 {
			t.Errorf("%s: %d %s", bad, code, text)
		}
	}
}

func TestAnOperatorTokenIsShownOnceAndListedWithoutItsValue(t *testing.T) {
	e := newOperatorEnv(t)
	code, made := do(t, e.ts, "POST", operatorTokensPath, `{"name":"nightly copy","expiresInDays":30}`, e.ownerSes...)
	if code != http.StatusCreated {
		t.Fatalf("%d %s", code, made)
	}
	var out struct {
		Token     string `json:"token"`
		ExpiresAt int64  `json:"expiresAt"`
	}
	_ = json.Unmarshal([]byte(made), &out)
	if left := time.Until(time.UnixMilli(out.ExpiresAt)); left < 29*24*time.Hour || left > 30*24*time.Hour {
		t.Fatalf("expires in %s", left)
	}
	code, listed := do(t, e.ts, "GET", operatorTokensPath, "", e.ownerSes...)
	if code != 200 || !strings.Contains(listed, `"nightly copy"`) || strings.Contains(listed, out.Token) || strings.Contains(listed, "hash") {
		t.Fatalf("list: %d %s", code, listed)
	}
	if strings.Contains(listed, `"lastUsedAt"`) {
		t.Fatalf("a token never used says when: %s", listed)
	}
	// Looking a token up is a use, so this comes after the list is read.
	now := time.Now().UnixMilli()
	if _, ok, _ := e.st.OperatorTokenFor(auth.HashToken(out.Token), now); !ok {
		t.Fatal("the token is not stored under its hash")
	}
	if _, ok, _ := e.st.OperatorTokenFor(out.Token, now); ok {
		t.Fatal("the token is stored as it was shown")
	}
	e.runCopyWith(out.Token)
	_, listed = do(t, e.ts, "GET", operatorTokensPath, "", e.ownerSes...)
	if !strings.Contains(listed, `"lastUsedAt"`) {
		t.Fatalf("a used token does not say when: %s", listed)
	}
}

// runCopyWith is the operator's own copy run.
func (e *operatorEnv) runCopyWith(token string) {
	e.t.Helper()
	if code, text := do(e.t, e.ts, "POST", "/api/v2/admin/backups/run", `{}`, bearer(token)...); code != 200 {
		e.t.Fatalf("run with the token: %d %s", code, text)
	}
}

func TestOnlyTheOwnersBrowserListsAndRevokesOperatorTokens(t *testing.T) {
	e := newOperatorEnv(t)
	opToken, id := e.make("a", 0)
	path := operatorTokensPath + "?id=" + strconv.FormatInt(id, 10)
	for name, hdr := range map[string][]string{
		"personal token": {"X-Reet-Token", e.personal}, "an operator token": bearer(opToken),
		"an admin's browser": e.adminSes, "a member's browser": e.memSes,
	} {
		if code, text := do(t, e.ts, "GET", operatorTokensPath, "", hdr...); code != 403 {
			t.Errorf("%s listing: %d %s", name, code, text)
		}
		if code, text := do(t, e.ts, "DELETE", path, "", hdr...); code != 403 {
			t.Errorf("%s revoking: %d %s", name, code, text)
		}
	}
	if code, text := do(t, e.ts, "GET", operatorTokensPath, "", nil...); code != 401 {
		t.Errorf("anonymous listing: %d %s", code, text)
	}
	if code, _ := do(t, e.ts, "DELETE", operatorTokensPath, "", e.ownerSes...); code != 400 {
		t.Errorf("revoking with no id: %d", code)
	}
	if code, _ := do(t, e.ts, "DELETE", operatorTokensPath+"?id=999", "", e.ownerSes...); code != 404 {
		t.Errorf("revoking an unknown id: %d", code)
	}
	if code, text := do(t, e.ts, "DELETE", path, "", e.ownerSes...); code != 204 {
		t.Fatalf("revoking: %d %s", code, text)
	}
	if code, text := do(t, e.ts, "GET", operatorTokensPath, "", e.ownerSes...); code != 200 || strings.Contains(text, `"id":`+strconv.FormatInt(id, 10)) {
		t.Fatalf("a revoked token is still listed: %d %s", code, text)
	}
}

func TestAnOperatorTokenCannotMakeOrRevokeOrListAnyToken(t *testing.T) {
	e := newOperatorEnv(t)
	opToken, id := e.make("a", 0)
	for _, rt := range []adminRoute{
		{"POST", operatorTokensPath, `{"name":"more"}`},
		{"GET", operatorTokensPath, ""},
		{"DELETE", operatorTokensPath + "?id=" + strconv.FormatInt(id, 10), ""},
		{"POST", "/api/v2/tokens", `{"name":"mine"}`},
		{"GET", "/api/v2/tokens", ""},
		{"DELETE", "/api/v2/tokens?id=1", ""},
		{"POST", "/api/v2/mcp/connections", `{}`},
		{"POST", "/api/v2/sync/enrol-codes", `{}`},
	} {
		for who, hdr := range map[string][]string{"alone": bearer(opToken), "with the owner's session": append(bearer(opToken), e.ownerSes...), "in X-Reet-Token": {"X-Reet-Token", opToken}} {
			if code, text := do(t, e.ts, rt.method, rt.path, rt.body, hdr...); code != 403 || !strings.Contains(text, refusedBrowser) {
				t.Errorf("%s %s %s: %d %s", rt.method, rt.path, who, code, text)
			}
		}
	}
	if list, _ := e.st.ListOperatorTokens(e.owner.ID); len(list) != 1 {
		t.Fatalf("the token list changed: %+v", list)
	}
	if list, _ := e.st.ListAPITokens(e.owner.ID); len(list) != 1 {
		t.Fatalf("a personal token was made: %+v", list)
	}
}

// What a personal token could not do before it still cannot, listed routes included.
func TestAPersonalTokenIsStillRefusedOnEachRouteAnOperatorTokenMayCall(t *testing.T) {
	e := newOperatorEnv(t)
	copyID := e.runCopy()
	for _, rt := range e.listedRoutes(copyID) {
		for _, hdr := range [][]string{{"X-Reet-Token", e.personal}, bearer(e.personal)} {
			if code, text := do(t, e.ts, rt.method, rt.path, rt.body, hdr...); code != 403 || !strings.Contains(text, refusedBrowser) {
				t.Errorf("%s %s: %d %s", rt.method, rt.path, code, text)
			}
		}
	}
}

func TestAnOperatorTokenWorksOnEachListedRoute(t *testing.T) {
	e := newOperatorEnv(t)
	opToken, _ := e.make("nightly", 0)
	copyID := e.runCopy()

	code, text := do(t, e.ts, "POST", "/api/v2/admin/backups/run", `{"password":"a password the team chose"}`, bearer(opToken)...)
	if code != 200 || !strings.Contains(text, `"id"`) {
		t.Fatalf("run a copy: %d %s", code, text)
	}
	var item struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal([]byte(text), &item)
	code, payload := do(t, e.ts, "GET", "/api/v2/admin/backups/items/"+item.ID+"/download", "", bearer(opToken)...)
	if code != 200 || len(payload) == 0 {
		t.Fatalf("download: %d (%d bytes)", code, len(payload))
	}
	code, text = do(t, e.ts, "PATCH", "/api/v2/admin/backups", `{"keep":9}`, bearer(opToken)...)
	if code != 200 || !strings.Contains(text, `"keep":9`) {
		t.Fatalf("copy settings: %d %s", code, text)
	}
	memberID := strconv.FormatInt(e.member.ID, 10)
	code, text = do(t, e.ts, "PATCH", "/api/v2/admin/users", `{"id":`+memberID+`,"disabled":true}`, bearer(opToken)...)
	if code != 200 {
		t.Fatalf("disable a person: %d %s", code, text)
	}
	if u, _, _ := e.st.UserByID(e.member.ID); u.DisabledAt == 0 {
		t.Fatal("the person was not disabled")
	}
	code, text = do(t, e.ts, "POST", "/api/v2/admin/users/revoke", `{"id":`+strconv.FormatInt(e.admin.ID, 10)+`}`, bearer(opToken)...)
	if code != 403 || !strings.Contains(text, "only the owner can change an admin") {
		t.Fatalf("revoking an admin's access: %d %s", code, text)
	}
	other, _ := e.st.CreateUser("leaver@example.com", "Leaver", "member", "hash")
	if _, err := e.st.CreateAPIToken(other.ID, "theirs", auth.HashToken("leaver-token")); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := e.st.APITokenUser(auth.HashToken("leaver-token"), time.Now().UnixMilli()); !ok {
		t.Fatal("fixture: the person's token does not work")
	}
	if code, text = do(t, e.ts, "POST", "/api/v2/admin/users/revoke", `{"id":`+strconv.FormatInt(other.ID, 10)+`}`, bearer(opToken)...); code != 204 {
		t.Fatalf("revoke a person's access: %d %s", code, text)
	}
	if _, ok, _ := e.st.APITokenUser(auth.HashToken("leaver-token"), time.Now().UnixMilli()); ok {
		t.Fatal("the person's token still works")
	}
	code, text = do(t, e.ts, "PATCH", "/api/v2/admin/sso", e.listedRoutes(copyID)[5].body, bearer(opToken)...)
	if code != 200 {
		t.Fatalf("sign-in settings: %d %s", code, text)
	}
	// The same request in a header the other routes read.
	if code, text = do(t, e.ts, "PATCH", "/api/v2/admin/backups", `{"keep":8}`, "X-Reet-Token", opToken); code != 200 {
		t.Fatalf("X-Reet-Token: %d %s", code, text)
	}
}

// It runs with the role a route needs and no more: it is not the owner.
func TestAnOperatorTokenNeverMakesAnOwnerOrAnAdminOrTouchesOne(t *testing.T) {
	e := newOperatorEnv(t)
	opToken, _ := e.make("nightly", 0)
	for name, c := range map[string]struct {
		body string
		want int
		msg  string
	}{
		"an owner":       {`{"id":` + strconv.FormatInt(e.member.ID, 10) + `,"role":"owner"}`, 400, "use transfer ownership"},
		"an admin":       {`{"id":` + strconv.FormatInt(e.member.ID, 10) + `,"role":"admin"}`, 403, "only the owner can make an admin"},
		"the owner":      {`{"id":` + strconv.FormatInt(e.owner.ID, 10) + `,"role":"viewer"}`, 403, "the owner account cannot be changed here"},
		"the owner off":  {`{"id":` + strconv.FormatInt(e.owner.ID, 10) + `,"disabled":true}`, 403, "the owner account cannot be changed here"},
		"another admin":  {`{"id":` + strconv.FormatInt(e.admin.ID, 10) + `,"role":"viewer"}`, 403, "only the owner can change an admin"},
		"an unknown one": {`{"id":9999,"role":"viewer"}`, 404, "user not found"},
	} {
		if code, text := do(t, e.ts, "PATCH", "/api/v2/admin/users", c.body, bearer(opToken)...); code != c.want || !strings.Contains(text, c.msg) {
			t.Errorf("%s: %d %s", name, code, text)
		}
	}
	if u, _, _ := e.st.UserByID(e.owner.ID); u.Role != "owner" || u.DisabledAt != 0 {
		t.Fatalf("the owner changed: %+v", u)
	}
	if code, text := do(t, e.ts, "POST", "/api/v2/admin/users/revoke", `{"id":`+strconv.FormatInt(e.owner.ID, 10)+`}`, bearer(opToken)...); code != 403 {
		t.Fatalf("revoking the owner: %d %s", code, text)
	}
	if _, ok, _ := e.st.APITokenUser(auth.HashToken(e.personal), time.Now().UnixMilli()); !ok {
		t.Fatal("the owner's personal token was revoked")
	}
}

func TestAnOperatorTokenWorksOnNoRouteOutsideTheList(t *testing.T) {
	e := newOperatorEnv(t)
	opToken, _ := e.make("nightly", 0)
	listed := map[string]bool{}
	for _, rt := range e.listedRoutes("x") {
		path := rt.path
		if strings.Contains(path, "/items/") {
			path = "/api/v2/admin/backups/items/x/download"
		}
		listed[rt.method+" "+path] = true
	}
	outside := browserOnlyAdminRoutes(e.member.ID)
	outside = append(outside,
		adminRoute{"GET", "/api/v2/admin/users", ""},
		adminRoute{"GET", "/api/admin/status", ""},
		adminRoute{"GET", "/api/v2/admin/backups", ""},
		adminRoute{"GET", "/api/v2/admin/sso", ""},
		adminRoute{"GET", fencePath, ""},
		adminRoute{"POST", "/api/v2/admin/backups/items/x/verify", `{}`},
		adminRoute{"GET", "/api/v2/auth/me", ""},
		adminRoute{"GET", "/api/v2/profile", ""},
		adminRoute{"POST", "/api/v2/profile/password", `{}`},
		adminRoute{"GET", "/api/v2/lists", ""},
		adminRoute{"POST", "/api/v2/lists", `{"name":"x"}`},
		adminRoute{"GET", "/api/skills", ""},
		adminRoute{"GET", "/api/export", ""},
		adminRoute{"POST", "/api/restore", `{}`},
		adminRoute{"GET", "/api/v2/skills/export", ""},
		adminRoute{"POST", "/api/v2/skills/import", `{}`},
		adminRoute{"POST", "/api/v2/sync/agents", `{"host":"h","version":"t"}`},
		adminRoute{"GET", "/api/not-a-route", ""},
	)
	checked := 0
	for _, rt := range outside {
		if listed[rt.method+" "+strings.SplitN(rt.path, "?", 2)[0]] {
			continue
		}
		checked++
		for _, hdr := range [][]string{bearer(opToken), {"X-Reet-Token", opToken}} {
			if code, text := do(t, e.ts, rt.method, rt.path, rt.body, hdr...); code != 403 || !strings.Contains(text, refusedBrowser) {
				t.Errorf("%s %s: %d %s", rt.method, rt.path, code, text)
			}
		}
	}
	if checked < 40 {
		t.Fatalf("only %d routes were tried", checked)
	}
	// The MCP endpoint is not under /api; its own credential check does not know the token.
	if code, _ := do(t, e.ts, "POST", "/mcp", `{}`, bearer(opToken)...); code != 401 && code != 403 {
		t.Errorf("the MCP endpoint: %d", code)
	}
	// Anything else it may send to a listed path is the route's own business, but never a different route.
	if code, text := do(t, e.ts, "DELETE", "/api/v2/admin/users?id=1", "", bearer(opToken)...); code != 403 || !strings.Contains(text, refusedBrowser) {
		t.Errorf("another method on a listed path: %d %s", code, text)
	}
	if code, text := do(t, e.ts, "POST", "/api/v2/admin/backups/items/x/download", `{}`, bearer(opToken)...); code != 403 && code != 405 {
		t.Errorf("another method on the download path: %d %s", code, text)
	}
}

func TestRevokingAnOperatorTokenEndsItAtOnce(t *testing.T) {
	e := newOperatorEnv(t)
	opToken, id := e.make("nightly", 0)
	if code, text := do(t, e.ts, "PATCH", "/api/v2/admin/backups", `{"keep":5}`, bearer(opToken)...); code != 200 {
		t.Fatalf("before: %d %s", code, text)
	}
	if code, _ := do(t, e.ts, "DELETE", operatorTokensPath+"?id="+strconv.FormatInt(id, 10), "", e.ownerSes...); code != 204 {
		t.Fatal("revoke")
	}
	if code, text := do(t, e.ts, "PATCH", "/api/v2/admin/backups", `{"keep":6}`, bearer(opToken)...); code != 401 || !strings.Contains(text, "operator token is revoked, expired or invalid") {
		t.Fatalf("after: %d %s", code, text)
	}
}

func TestAnExpiredOperatorTokenIsRefused(t *testing.T) {
	e := newOperatorEnv(t)
	raw := "reet_op_" + e.token()
	if _, err := e.st.CreateOperatorToken(e.owner.ID, "old", auth.HashToken(raw), time.Now().Add(-time.Minute).UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if code, text := do(t, e.ts, "PATCH", "/api/v2/admin/backups", `{"keep":5}`, bearer(raw)...); code != 401 || !strings.Contains(text, "operator token is revoked, expired or invalid") {
		t.Fatalf("%d %s", code, text)
	}
	// A route outside the list says the same about a dead token, not what it could have done.
	if code, _ := do(t, e.ts, "GET", "/api/v2/lists", "", bearer(raw)...); code != 401 {
		t.Fatalf("outside the list: %d", code)
	}
	if code, _ := do(t, e.ts, "PATCH", "/api/v2/admin/backups", `{"keep":5}`, bearer("reet_op_not-a-token")...); code != 401 {
		t.Fatalf("a made-up token: %d", code)
	}
}

func TestHandingOverOwnershipEndsTheOperatorTokens(t *testing.T) {
	e := newOperatorEnv(t)
	opToken, _ := e.make("nightly", 0)
	if err := e.st.TransferOwner(e.owner.ID, e.admin.ID); err != nil {
		t.Fatal(err)
	}
	if code, text := do(t, e.ts, "PATCH", "/api/v2/admin/backups", `{"keep":5}`, bearer(opToken)...); code != 401 {
		t.Fatalf("%d %s", code, text)
	}
}

func TestEveryOperatorCallIsInTheActivityLogUnderTheTokenNameAndNeverItsValue(t *testing.T) {
	e := newOperatorEnv(t)
	opToken, _ := e.make("nightly copy", 0)
	memberID := strconv.FormatInt(e.member.ID, 10)
	do(t, e.ts, "POST", "/api/v2/admin/backups/run", `{"password":"a password the team chose"}`, bearer(opToken)...)
	do(t, e.ts, "PATCH", "/api/v2/admin/users", `{"id":`+memberID+`,"role":"viewer"}`, bearer(opToken)...)
	do(t, e.ts, "PATCH", "/api/v2/admin/users", `{"id":`+memberID+`,"role":"admin"}`, bearer(opToken)...)
	do(t, e.ts, "GET", "/api/v2/lists", "", bearer(opToken)...)
	do(t, e.ts, "PATCH", "/api/v2/admin/backups", `{"keep":5}`, "X-Reet-Token", opToken)

	calls := e.events("operator-call")
	if len(calls) != 5 {
		t.Fatalf("%d calls recorded: %+v", len(calls), calls)
	}
	seen := map[string]bool{}
	for _, ev := range calls {
		if ev.Source != "operator" || !strings.Contains(ev.Detail, `"token":"nightly copy"`) {
			t.Errorf("a call is not under the token's name: %+v", ev)
		}
		seen[ev.Detail] = true
	}
	var refused, changed bool
	for d := range seen {
		refused = refused || (strings.Contains(d, `"path":"/api/v2/lists"`) && strings.Contains(d, `"status":403`))
		changed = changed || (strings.Contains(d, `"method":"PATCH"`) && strings.Contains(d, `"path":"/api/v2/admin/users"`) && strings.Contains(d, `"status":200`))
	}
	if !refused || !changed {
		t.Fatalf("calls: %v", seen)
	}
	// The handler's own entry is the one a browser's change makes, from the operator.
	roles := e.events("user-role")
	if len(roles) != 1 || roles[0].Source != "operator" {
		t.Fatalf("the role change: %+v", roles)
	}
	all, _ := e.st.ListAllEvents(500, "")
	for _, ev := range all {
		if strings.Contains(ev.Detail, opToken) || strings.Contains(ev.Actor, opToken) || strings.Contains(ev.Detail, "a password the team chose") {
			t.Errorf("an entry holds a secret: %+v", ev)
		}
	}
	if strings.Contains(e.logs.String(), opToken) || strings.Contains(e.logs.String(), strings.TrimPrefix(opToken, "reet_op_")) {
		t.Errorf("the log holds the token:\n%s", e.logs.String())
	}
	// Making and revoking one is the owner's own entry.
	if made := e.events("operator-token-create"); len(made) != 1 || strings.Contains(made[0].Detail, opToken) || !strings.Contains(made[0].Detail, "nightly copy") {
		t.Fatalf("making: %+v", made)
	}
}

func TestTheOperatorTokenIsNeverInAnErrorOrAnAnswerAfterItsOneShowing(t *testing.T) {
	e := newOperatorEnv(t)
	opToken, id := e.make("nightly", 0)
	every := []adminRoute{
		{"GET", operatorTokensPath, ""},
		{"POST", "/api/v2/admin/backups/run", `{"password":"short"}`},
		{"PATCH", "/api/v2/admin/backups", `{"keep":"not a number"}`},
		{"PATCH", "/api/v2/admin/users", `{"id":"x"}`},
		{"PATCH", "/api/v2/admin/sso", `{"secret":"` + opToken + `"}`},
		{"GET", "/api/v2/lists", ""},
		{"DELETE", operatorTokensPath + "?id=" + strconv.FormatInt(id, 10), ""},
	}
	for _, rt := range every {
		for _, hdr := range [][]string{bearer(opToken), e.ownerSes} {
			if _, text := do(t, e.ts, rt.method, rt.path, rt.body, hdr...); strings.Contains(text, opToken) {
				t.Errorf("%s %s answers with the token: %s", rt.method, rt.path, text)
			}
		}
	}
}

// The list the gate checks and the routes that honour a token are written in
// two places; this keeps them one. ServeMux cannot list its routes, so it
// reads the route table from the package's source, as the owner and admin
// write check does.
func TestTheRoutesThatTakeAnOperatorTokenAreExactlyTheOperatorList(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatal("no source", err)
	}
	route := regexp.MustCompile(`mux\.HandleFunc\("(GET|HEAD|POST|PUT|PATCH|DELETE) ([^"]*)", (.*)\)\s*$`)
	var wrapped []string
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		data, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(data), "\n") {
			if m := route.FindStringSubmatch(line); m != nil && strings.Contains(m[3], "adminOrOperator(") {
				wrapped = append(wrapped, m[1]+" "+m[2])
			}
		}
	}
	var listed []string
	for pattern := range operatorRoutes {
		listed = append(listed, pattern)
	}
	sort.Strings(wrapped)
	sort.Strings(listed)
	if strings.Join(wrapped, "\n") != strings.Join(listed, "\n") {
		t.Fatalf("routes with the wrapper:\n%s\nthe operator list:\n%s", strings.Join(wrapped, "\n"), strings.Join(listed, "\n"))
	}
	// The role a route runs with is the one it asks for, never more.
	for _, name := range files {
		data, _ := os.ReadFile(name)
		for _, line := range strings.Split(string(data), "\n") {
			m := route.FindStringSubmatch(line)
			if m == nil || !strings.Contains(m[3], "adminOrOperator(") {
				continue
			}
			want := "owner"
			if strings.Contains(m[3], "requireAdmin(") {
				want = "admin"
			}
			if got := operatorRoutes[m[1]+" "+m[2]]; got != want || !strings.Contains(m[3], "require"+strings.ToUpper(want[:1])+want[1:]+"(") {
				t.Errorf("%s %s runs as %q, but the route asks for %q", m[1], m[2], got, want)
			}
		}
	}
}

// Who is made what by single sign-on is the owner's to decide: through the
// group mappings, the claims it reads and the switches that create or link an
// account, an operator could become an admin, or demote one, by signing in at
// the provider. So its sign-in changes stop short of those, and anything else
// in the set it may still change.
func TestAnOperatorTokenCannotChangeWhoSingleSignOnMakesWhat(t *testing.T) {
	e := newOperatorEnv(t)
	opToken, _ := e.make("nightly", 0)
	baseline := map[string]any{
		"autoCreate": true, "linkByEmail": true, "groupsClaim": "roles", "emailClaim": "mail",
		"adminGroups": []string{"it-admins"}, "memberGroups": []string{"staff"}, "viewerGroups": []string{"guests"},
	}
	if code, text := do(t, e.ts, "PATCH", "/api/v2/admin/sso", settingsBody(t, baseline), e.ownerSes...); code != 200 {
		t.Fatalf("the owner's baseline: %d %s", code, text)
	}
	stored := func() string {
		t.Helper()
		_, text := do(t, e.ts, "GET", "/api/v2/admin/sso", "", e.ownerSes...)
		return text
	}
	with := func(change map[string]any) string {
		set := map[string]any{}
		for k, v := range baseline {
			set[k] = v
		}
		for k, v := range change {
			set[k] = v
		}
		return settingsBody(t, set)
	}
	before := stored()

	// What it may change, with the rest of the set sent back as it is.
	code, text := do(t, e.ts, "PATCH", "/api/v2/admin/sso", with(map[string]any{
		"label": "Sign in with the office account", "passwordLogin": false, "nameClaim": "display_name",
		"defaultRole": "member", "scopes": []string{"openid", "email", "groups"},
	}), bearer(opToken)...)
	if code != 200 || !strings.Contains(text, "Sign in with the office account") || !strings.Contains(text, `"passwordLogin":false`) {
		t.Fatalf("its own settings: %d %s", code, text)
	}
	if after := stored(); !strings.Contains(after, `"adminGroups":["it-admins"]`) || !strings.Contains(after, `"linkByEmail":true`) {
		t.Fatalf("a change to its own settings moved the rest: %s", after)
	}

	// What it may not, one at a time: refused, named, and nothing stored.
	settled := stored()
	for field, change := range map[string]any{
		"adminGroups": []string{"it-admins", "operators"}, "memberGroups": []string{}, "viewerGroups": []string{"guests", "all"},
		"groupsClaim": "groups", "emailClaim": "email", "linkByEmail": false, "autoCreate": false,
	} {
		code, text := do(t, e.ts, "PATCH", "/api/v2/admin/sso", with(map[string]any{field: change}), bearer(opToken)...)
		if code != 403 || !strings.Contains(text, field) || !strings.Contains(text, refusedBrowser) {
			t.Errorf("%s: %d %s", field, code, text)
		}
		if stored() != settled {
			t.Fatalf("%s: a refused change was stored", field)
		}
	}
	// Several at once name each.
	code, text = do(t, e.ts, "PATCH", "/api/v2/admin/sso", with(map[string]any{"adminGroups": []string{"ops"}, "linkByEmail": false}), bearer(opToken)...)
	if code != 403 || !strings.Contains(text, "adminGroups") || !strings.Contains(text, "linkByEmail") {
		t.Errorf("two at once: %d %s", code, text)
	}
	if before == settled {
		t.Fatal("fixture: the operator's own change did not change anything")
	}
	// The owner's browser is not held to it.
	if code, text := do(t, e.ts, "PATCH", "/api/v2/admin/sso", with(map[string]any{"adminGroups": []string{"ops"}, "linkByEmail": false}), e.ownerSes...); code != 200 {
		t.Fatalf("the owner's change: %d %s", code, text)
	}
}
