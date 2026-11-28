package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/store/storetest"
	"github.com/eyupio/reet.sh/web"
)

// aliasServer is the controller as cmd/reet composes it: the API with hosted
// skill pages beside the web app. app is the web app alone, as every path
// under /skills reached it before the alias.
func aliasServer(t *testing.T) (srv, app *httptest.Server) {
	t.Helper()
	st, err := storetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	spa := web.Handler("")
	srv = httptest.NewServer(WithHostedPages(New(st, deadFetcher(t), "", WithAuthMode(AuthAccounts)), spa))
	app = httptest.NewServer(spa)
	t.Cleanup(func() { srv.Close(); app.Close(); st.Close() })
	return srv, app
}

func aliasGet(t *testing.T, srv *httptest.Server, path string) (int, string, string) {
	t.Helper()
	resp, err := http.Get(srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header.Get("Content-Type"), string(b)
}

// /skills/integrated-outcome is a second address of the factory-contract
// skill: every route answers what /eyupio/factory-contract answers, and the
// page's own links, prompt and install command name the address it was read at.
func TestSkillAliasServesTheFactoryContract(t *testing.T) {
	srv, _ := aliasServer(t)
	const alias, home = "/skills/integrated-outcome", "/eyupio/factory-contract"
	paths := []string{"", "/", "/SKILL.md", "/.well-known/agent-skills/index.json"}
	for _, name := range append([]string{"SKILL.md"}, contractTopics...) {
		paths = append(paths, "/.well-known/agent-skills/factory-contract/"+name)
	}
	for _, p := range paths {
		code, kind, body := aliasGet(t, srv, alias+p)
		wantCode, wantKind, want := aliasGet(t, srv, home+p)
		if p == "" || p == "/" {
			// The prompt, the install command and the links move to the alias; the canonical address does not.
			want = strings.ReplaceAll(want, `&#34;`+srv.URL+home+`&#34;`, `&#34;`+srv.URL+alias+`&#34;`)
			want = strings.ReplaceAll(want, "add "+srv.URL+home+"<", "add "+srv.URL+alias+"<")
			want = strings.ReplaceAll(want, `href="`+home+`/`, `href="`+alias+`/`)
		}
		if code != 200 || code != wantCode || kind != wantKind || body != want {
			t.Errorf("%s: %d %s, want %d %s; same body %v", alias+p, code, kind, wantCode, wantKind, body == want)
		}
	}
	_, _, page := aliasGet(t, srv, alias)
	for _, want := range []string{`use &#34;` + srv.URL + alias + `&#34;`, "add " + srv.URL + alias + "<", `href="` + alias + `/SKILL.md"`, `href="` + alias + `/.well-known/agent-skills/factory-contract/work-order.md"`} {
		if !strings.Contains(page, want) {
			t.Errorf("the alias page lacks %q", want)
		}
	}
	if strings.Contains(page, "use &#34;"+srv.URL+home) || strings.Contains(page, "add "+srv.URL+home) {
		t.Error("the alias page's prompt or install command gives the other address")
	}
	// One address is indexed: both pages name the skill's own as canonical.
	for _, at := range []string{alias, home} {
		_, _, page := aliasGet(t, srv, at)
		for _, want := range []string{`<link rel="canonical" href="` + srv.URL + home + `" />`, `<meta property="og:url" content="` + srv.URL + home + `">`, `"url":"` + srv.URL + home + `"`} {
			if !strings.Contains(page, want) {
				t.Errorf("%s lacks %q", at, want)
			}
		}
		if strings.Contains(page, `"`+srv.URL+alias+`"`) || strings.Contains(page, `content="`+srv.URL+alias) {
			t.Errorf("%s names the alias as its address", at)
		}
	}
}

// The alias is one fixed address: the app's own /skills pages, and every other
// name under /skills/, reach the web app exactly as before, and no other
// built-in skill is served under it.
func TestSkillAliasLeavesTheAppsSkillsPages(t *testing.T) {
	srv, app := aliasServer(t)
	for _, p := range []string{"/skills", "/skills/", "/skills/abc", "/skills/factory-contract", "/skills/reet-babysit", "/skills/reet-babysit/SKILL.md", "/skills/integrated", "/skills/integrated-outcomes"} {
		code, kind, body := aliasGet(t, srv, p)
		wantCode, wantKind, want := aliasGet(t, app, p)
		// The app writes its own origin into the page.
		if want = strings.ReplaceAll(want, app.URL, srv.URL); code != wantCode || kind != wantKind || body != want {
			t.Errorf("%s: %d %s, the app alone gives %d %s", p, code, kind, wantCode, wantKind)
		}
	}
	for _, p := range []string{"/skills/integrated-outcome/.well-known/agent-skills/reet-babysit/SKILL.md", "/skills/integrated-outcome/.well-known/agent-skills/index.json/x"} {
		if code, _, body := aliasGet(t, srv, p); code != 404 || strings.Contains(body, "name:") {
			t.Errorf("%s: %d %.80s", p, code, body)
		}
	}
}
