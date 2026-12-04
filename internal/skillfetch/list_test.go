package skillfetch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"unicode/utf8"

	"github.com/eyupio/reet.sh/internal/ref"
)

const (
	testListSlug = "design-ui-picks-4f2a9c1e"
	testListPath = "/api/v2/public/lists/" + testListSlug
)

func TestParseListAddress(t *testing.T) {
	slug64 := strings.Repeat("a", 64)
	for raw, want := range map[string]ListAddress{
		"https://Host.Example/l/design-ui-picks-4f2a9c1e/":                      {"host.example", testListSlug},
		"https://host.example/l/design-ui-picks-4f2a9c1e":                       {"host.example", testListSlug},
		"https://host.example/api/v2/public/lists/design-ui-picks-4f2a9c1e":     {"host.example", testListSlug},
		"https://Host.Example/api/v2/public/lists/design-ui-picks-4f2a9c1e/":    {"host.example", testListSlug},
		"  \thttps://host.example/l/design-ui-picks-4f2a9c1e \n":                {"host.example", testListSlug},
		"HTTPS://host.example/l/design-ui-picks-4f2a9c1e":                       {"host.example", testListSlug},
		"https://host.example:8443/l/design-ui-picks-4f2a9c1e":                  {"host.example:8443", testListSlug},
		"https://Host.Example:443/l/design-ui-picks-4f2a9c1e":                   {"host.example", testListSlug},
		"https://host.example:443/api/v2/public/lists/design-ui-picks-4f2a9c1e": {"host.example", testListSlug},
		"https://93.184.216.34/l/design-ui-picks-4f2a9c1e":                      {"93.184.216.34", testListSlug}, // the dial guard, not this, refuses a private address
		"https://host.example/l/" + slug64:                                      {"host.example", slug64},
		"https://host.example/l/a":                                              {"host.example", "a"},
	} {
		if got, err := ParseListAddress(raw); err != nil || got != want {
			t.Errorf("ParseListAddress(%q) = %+v, %v; want %+v", raw, got, err, want)
		}
	}
	for _, raw := range []string{
		"", "   ",
		"http://host.example/l/abc", "ftp://host.example/l/abc", "host.example/l/abc", "//host.example/l/abc", "https:host.example/l/abc",
		"https://user@host.example/l/abc", "https://user:pw@host.example/l/abc", "https://@host.example/l/abc",
		"https://host.example/l/abc?x=1", "https://host.example/l/abc?", "https://host.example/l/abc#top", "https://host.example/l/abc#",
		"https://host.example", "https://host.example/", "https://host.example/l", "https://host.example/l/", "https://host.example/shared",
		"https://host.example/l/abc/extra", "https://host.example/x/l/abc", "https://host.example/l/abc//", "https://host.example/l/../l/abc",
		"https://host.example/api/v2/public/lists/", "https://host.example/api/v2/lists/abc", "https://host.example/api/v2/public/lists/abc/extra",
		"https://host.example/l/Upper", "https://host.example/l/a_b", "https://host.example/l/-a", "https://host.example/l/a-", "https://host.example/l/a--b",
		"https://host.example/l/a%20b", "https://host.example/l/a%2Fb", "https://host.example/l/a.b", "https://host.example/l/%C3%A9",
		"https://host.example/l/" + slug64 + "a",
		"https:///l/abc", "https://:8443/l/abc", "https://host.example:/l/abc", "https://host.example:abc/l/abc", "https://host.example:123456/l/abc",
		"https://localhost/l/abc", "https://[::1]/l/abc", "https://host.example./l/abc", "https://ho st.example/l/abc", "https://bücher.example/l/abc",
		"https://host.example/l/abc\x00", "https://host.example/l/abc\nhttps://other.example/l/abc",
	} {
		if got, err := ParseListAddress(raw); err == nil {
			t.Errorf("ParseListAddress(%q) = %+v; want an error", raw, got)
		} else if !strings.Contains(err.Error(), "address of a list") {
			t.Errorf("ParseListAddress(%q) says %q, which is not a sentence a person can act on", raw, err)
		}
	}
}

// listServer answers the public list at testListPath with body and counts every request.
func listServer(t *testing.T, body []byte) (Fetcher, ListAddress, *atomic.Int64) {
	t.Helper()
	var hits atomic.Int64
	f, r := wellKnownServer(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		hits.Add(1)
		if req.URL.Path != testListPath {
			http.NotFound(w, req)
			return
		}
		w.Write(body)
	}))
	return f, ListAddress{Host: r.Source, Slug: testListSlug}, &hits
}

func listJSON(t *testing.T, name, description string, skills ...map[string]any) []byte {
	t.Helper()
	b, err := json.Marshal(map[string]any{"name": name, "description": description, "skills": skills})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// What another server says about a skill, apart from its address, is not to be believed.
func TestReadListRebuildsRefsFromURLs(t *testing.T) {
	f, a, _ := listServer(t, listJSON(t, "Design UI picks", "What I reach for.",
		map[string]any{"id": "anthropics/skills/x", "source": "anthropics/skills", "slug": "x", "sourceType": "github", "name": "x", "url": "https://skills.example.org/mia/checkout-flow"},
		map[string]any{"id": "hosted/other.example/eve/y", "source": "other.example/eve", "slug": "y", "sourceType": "hosted", "name": "y", "url": "https://www.skills.sh/vercel-labs/skills/find-skills"},
		map[string]any{"id": "o/r/z", "sourceType": "github", "name": "z", "url": "https://www.skills.sh/site/docs.example/z"},
	))
	got, err := f.ReadList(context.Background(), a)
	if err != nil {
		t.Fatal(err)
	}
	want := []ref.Ref{
		{ID: "skills.example.org/mia/checkout-flow/checkout-flow", Source: "skills.example.org/mia/checkout-flow", Slug: "checkout-flow", SourceType: "well-known", URL: "https://skills.example.org/mia/checkout-flow"},
		{ID: "vercel-labs/skills/find-skills", Source: "vercel-labs/skills", Slug: "find-skills", SourceType: "github", URL: "https://www.skills.sh/vercel-labs/skills/find-skills"},
		{ID: "docs.example/z", Source: "docs.example", Slug: "z", SourceType: "well-known", URL: "https://www.skills.sh/site/docs.example/z"},
	}
	if !reflect.DeepEqual(got.Skills, want) {
		t.Fatalf("skills = %+v\nwant     %+v", got.Skills, want)
	}
	for _, r := range got.Skills {
		for _, lie := range []string{"anthropics/skills/x", "hosted/other.example/eve/y", "o/r/z"} {
			if r.ID == lie {
				t.Errorf("a ref carries the id %q the server claimed", lie)
			}
		}
	}
	if got.Name != "Design UI picks" || got.Description != "What I reach for." || got.Origin != a.Host || len(got.Rejected) != 0 {
		t.Fatalf("list = %+v", got)
	}
}

func TestReadListReportsWhatDoesNotParse(t *testing.T) {
	good := func(slug string) map[string]any {
		return map[string]any{"id": "ignored", "name": slug, "url": "https://www.skills.sh/o/r/" + slug}
	}
	bad := func(name, address string) map[string]any {
		return map[string]any{"id": "o/r/ok", "sourceType": "github", "name": name, "url": address}
	}
	f, a, _ := listServer(t, listJSON(t, "Mixed", "",
		good("first"),
		bad("not-an-address", "not a url"),
		bad("plain-http", "http://www.skills.sh/o/r/http"),
		bad("bare-id", "o/r/bare"),
		bad("a-command", "npx skills add https://www.skills.sh/o/r/cmd"),
		bad("other-site", "https://example.org/o/r/s/extra"),
		bad("with-query", "https://skills.example.org/mia/checkout-flow?x=1"),
		bad("", "ftp://example.org"),
		bad("", ""),
		good("last"),
	))
	got, err := f.ReadList(context.Background(), a)
	if err != nil {
		t.Fatalf("one bad skill is not fatal: %v", err)
	}
	if len(got.Skills) != 2 || got.Skills[0].Slug != "first" || got.Skills[1].Slug != "last" {
		t.Fatalf("skills = %+v", got.Skills)
	}
	want := []string{"not-an-address", "plain-http", "bare-id", "a-command", "other-site", "with-query", "(no name)", "(no name)"}
	if !reflect.DeepEqual(got.Rejected, want) {
		t.Fatalf("rejected = %q\nwant       %q", got.Rejected, want)
	}
}

func TestReadListTooManySkills(t *testing.T) {
	entries := func(n int, address func(i int) string) []map[string]any {
		out := make([]map[string]any, n)
		for i := range out {
			out[i] = map[string]any{"name": fmt.Sprintf("s%d", i), "url": address(i)}
		}
		return out
	}
	parses := func(i int) string { return fmt.Sprintf("https://www.skills.sh/o/r/s%d", i) }
	fails := func(i int) string { return "nothing" }
	for name, tc := range map[string]struct {
		skills []map[string]any
		over   bool
	}{
		"200 that parse":         {entries(200, parses), false},
		"200 that do not":        {entries(200, fails), false},
		"201 that parse":         {entries(201, parses), true},
		"201 that do not":        {entries(201, fails), true},
		"101 and 100 that don't": {append(entries(101, parses), entries(100, fails)...), true},
	} {
		f, a, _ := listServer(t, listJSON(t, "Big", "", tc.skills...))
		got, err := f.ReadList(context.Background(), a)
		if tc.over {
			if !errors.Is(err, ErrListTooLarge) {
				t.Errorf("%s: err = %v", name, err)
			}
			if !reflect.DeepEqual(got, List{}) {
				t.Errorf("%s: a list over the cap came back in part: %d skills, %d rejected", name, len(got.Skills), len(got.Rejected))
			}
			continue
		}
		if err != nil || len(got.Skills)+len(got.Rejected) != 200 {
			t.Errorf("%s: %d skills, %d rejected, err = %v", name, len(got.Skills), len(got.Rejected), err)
		}
	}
	if MaxListSkills != 200 || !strings.Contains(ErrListTooLarge.Error(), "200") {
		t.Fatalf("MaxListSkills = %d, %q", MaxListSkills, ErrListTooLarge)
	}
}

func TestReadListOverTheCap(t *testing.T) {
	// A list of exactly 1 MiB is read; one byte more is too large, even though both are valid JSON.
	padded := func(n int) []byte {
		const frame = `{"name":"","description":""}`
		return []byte(`{"name":"x","description":"` + strings.Repeat("d", n-len(frame)-1) + `"}`)
	}
	f, a, _ := listServer(t, padded(1<<20))
	if got, err := f.ReadList(context.Background(), a); err != nil || got.Name != "x" {
		t.Fatalf("a list of 1 MiB: %+v, %v", got, err)
	}
	f, a, _ = listServer(t, padded(1<<20+1))
	if _, err := f.ReadList(context.Background(), a); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("a list over 1 MiB: err = %v", err)
	}
}

func TestReadListNotJSON(t *testing.T) {
	for name, body := range map[string]string{
		"html":          "<html><body>Welcome</body></html>",
		"empty":         "",
		"an array":      `[{"name":"x"}]`,
		"skills a text": `{"name":"x","skills":"many"}`,
		"cut off":       `{"name":"x","skills":[{"name":"a","url":`,
	} {
		f, a, _ := listServer(t, []byte(body))
		got, err := f.ReadList(context.Background(), a)
		if err == nil {
			t.Errorf("%s: read %+v", name, got)
			continue
		}
		if errors.Is(err, ErrTooLarge) || errors.Is(err, ErrNotFound) || IsRefusedAddress(err) {
			t.Errorf("%s: err = %v, which says something else went wrong", name, err)
		}
	}
	// A server with no such list says so as the fetcher already does.
	f, a, _ := listServer(t, nil)
	a.Slug = "no-such-list"
	if _, err := f.ReadList(context.Background(), a); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a missing list: err = %v", err)
	}
}

// ReadList builds a request from the fields of an address, so it checks them as ParseListAddress does.
func TestReadListRefusesAnAddressItCannotRead(t *testing.T) {
	f, a, hits := listServer(t, listJSON(t, "x", ""))
	for _, bad := range []ListAddress{
		{},
		{Host: a.Host},
		{Slug: a.Slug},
		{Host: a.Host + "/evil?", Slug: a.Slug},
		{Host: "user@" + a.Host, Slug: a.Slug},
		{Host: "Host.Example", Slug: a.Slug},
		{Host: a.Host, Slug: a.Slug + "/../x"},
		{Host: a.Host, Slug: "x?y=1"},
		{Host: a.Host, Slug: "Upper"},
		{Host: a.Host, Slug: strings.Repeat("a", 65)},
	} {
		if _, err := f.ReadList(context.Background(), bad); err == nil || errors.Is(err, ErrNotFound) || IsRefusedAddress(err) {
			t.Errorf("ReadList(%+v): err = %v", bad, err)
		}
	}
	if hits.Load() != 0 {
		t.Fatalf("a bad address reached the server %d times", hits.Load())
	}
}

func TestReadListRefusedAddress(t *testing.T) {
	noProxy := func(*http.Request) (*url.URL, error) { return nil, nil }
	// A loopback address, dialled directly: the dial guard refuses it.
	_, a, hits := listServer(t, listJSON(t, "x", ""))
	_, err := Fetcher{proxy: noProxy}.ReadList(context.Background(), a)
	if !IsRefusedAddress(err) || hits.Load() != 0 {
		t.Fatalf("loopback: err = %v, requests = %d", err, hits.Load())
	}
	// Addresses and names that are private, through a proxy: refused before the proxy is contacted.
	for _, host := range []string{"127.0.0.1:8443", "10.0.0.5", "internal.test"} {
		proxied, proxy := proxyFixture(t, func(http.ResponseWriter, *http.Request) {})
		f := Fetcher{proxy: proxy, lookup: fakeLookup(map[string]string{"internal.test": "10.1.2.3"})}
		_, err := f.ReadList(context.Background(), ListAddress{Host: host, Slug: testListSlug})
		if !IsRefusedAddress(err) || proxied.Load() != 0 {
			t.Errorf("%s: err = %v, proxy hits = %d", host, err, proxied.Load())
		}
	}
	for _, err := range []error{nil, ErrUnreachable, ErrNotFound, ErrTooLarge, ErrListTooLarge, errRedirectHost, errors.New("x")} {
		if IsRefusedAddress(err) {
			t.Errorf("IsRefusedAddress(%v)", err)
		}
	}
	if !IsRefusedAddress(fmt.Errorf("read list: %w", errAddress)) {
		t.Fatal("a wrapped refusal")
	}
}

// What is returned is shown to a person and hashed, so it is plain text of a bounded length.
func TestReadListCleansWhatItShows(t *testing.T) {
	long := func(s string, n int) string { return strings.Repeat(s, n) }
	f, a, _ := listServer(t, listJSON(t, "  Design\x00‮ UI\npicks\t", "line one\nline two three\x1b[31m red​",
		map[string]any{"name": "ok", "url": "https://www.skills.sh/o/r/ok"},
		map[string]any{"name": "bad\x00‮\nname ", "url": "x"},
		map[string]any{"name": long("\U0001F600", 100), "url": "x"},
		map[string]any{"name": long("a", 79) + " bbb", "url": "x"},
	))
	got, err := f.ReadList(context.Background(), a)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Design UI picks" || got.Description != "line one line two three[31m red" {
		t.Fatalf("name %q, description %q", got.Name, got.Description)
	}
	want := []string{"bad name", long("\U0001F600", 80), long("a", 79)}
	if !reflect.DeepEqual(got.Rejected, want) {
		t.Fatalf("rejected = %q\nwant       %q", got.Rejected, want)
	}

	// Counted in characters, never cut inside one: the cut of 240 "é" (two bytes each) is 240 whole characters.
	f, a, _ = listServer(t, listJSON(t, long("\U0001F600", 100), long("é", 300)))
	got, err = f.ReadList(context.Background(), a)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != long("\U0001F600", 80) || got.Description != long("é", 240) || !utf8.ValidString(got.Name+got.Description) {
		t.Fatalf("name %d characters, description %d characters", utf8.RuneCountInString(got.Name), utf8.RuneCountInString(got.Description))
	}
	// Short text is kept whole.
	f, a, _ = listServer(t, listJSON(t, long("n", 80), long("d", 240)))
	if got, err = f.ReadList(context.Background(), a); err != nil || len(got.Name) != 80 || len(got.Description) != 240 {
		t.Fatalf("the limits themselves are allowed: %d, %d, %v", len(got.Name), len(got.Description), err)
	}
}
