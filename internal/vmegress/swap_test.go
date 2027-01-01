package vmegress

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

func swapKeys() []Key {
	return []Key{{
		Name: "GH_TOKEN", Real: "gho_REALREALREALREALREALREALREAL1234", Fake: "gho_FAKEFAKEFAKEFAKEFAKEFAKEFAKE5678",
		Routes: []Route{{Host: "api.github.com"}, {Host: "github.com"}},
	}}
}

func newReq(target string) *http.Request {
	return httptest.NewRequest("GET", target, nil)
}

func TestAFakeInAHeaderIsSwappedOnItsRoute(t *testing.T) {
	k := swapKeys()
	r := newReq("https://api.github.com/user")
	r.Header.Set("Authorization", "Bearer "+k[0].Fake)
	got, refusal := Swap(r, "API.GitHub.COM.:443", k)
	if refusal != "" || len(got) != 1 || r.Header.Get("Authorization") != "Bearer "+k[0].Real {
		t.Fatalf("refusal %q swapped %d header %q", refusal, len(got), r.Header.Get("Authorization"))
	}
}

func TestGitsBasicLoginIsSwappedThroughBase64(t *testing.T) {
	k := swapKeys()
	// "??>>" encodes with "_" and "-" in the URL alphabet, so keeping the encoding is visible.
	k[0].Fake, k[0].Real = "gho_??>>??>>??>>??>>FAKE", "gho_>>??>>??>>??>>??REAL"
	for name, enc := range map[string]*base64.Encoding{"std": base64.StdEncoding, "url": base64.RawURLEncoding} {
		t.Run(name, func(t *testing.T) {
			r := newReq("https://github.com/x.git")
			r.Header.Set("Authorization", "Basic "+enc.EncodeToString([]byte("x-access-token:"+k[0].Fake)))
			if _, refusal := Swap(r, "github.com", k); refusal != "" {
				t.Fatal(refusal)
			}
			want := "Basic " + enc.EncodeToString([]byte("x-access-token:"+k[0].Real))
			if name == "url" && !strings.ContainsAny(want, "-_") || strings.HasSuffix(want, "=") && name == "url" {
				t.Fatalf("test payload does not exercise the URL alphabet: %q", want)
			}
			if got := r.Header.Get("Authorization"); got != want {
				t.Fatalf("got %q want %q", got, want)
			}
		})
	}
}

func TestAFakeInAQueryValueIsSwappedOnlyWhereItsRouteNamesIt(t *testing.T) {
	k := swapKeys()
	r := newReq("https://api.github.com/user?a=1&token=" + k[0].Fake)
	if swapped, refusal := Swap(r, "api.github.com", k); refusal != "reet: the key GH_TOKEN may only be sent to api.github.com where a sign-in goes." || swapped != nil {
		t.Fatalf("unnamed: refusal %q", refusal)
	}
	k[0].Routes[0].Query = []string{"token"}
	if _, refusal := Swap(r, "api.github.com", k); refusal != "" {
		t.Fatal(refusal)
	}
	if got := r.URL.Query().Get("token"); got != k[0].Real || r.URL.Query().Get("a") != "1" {
		t.Fatalf("query %q", r.URL.RawQuery)
	}
}

func TestAFakeInXAPIKeyIsSwapped(t *testing.T) {
	k := swapKeys()
	r := newReq("https://api.github.com/user")
	r.Header.Set("x-api-key", k[0].Fake)
	if _, refusal := Swap(r, "api.github.com", k); refusal != "" || r.Header.Get("X-Api-Key") != k[0].Real {
		t.Fatalf("refusal %q header %q", refusal, r.Header.Get("X-Api-Key"))
	}
}

func TestARouteCanNameAHeaderForItsKey(t *testing.T) {
	k := swapKeys()
	r := newReq("https://api.github.com/user")
	r.Header.Set("X-Token", k[0].Fake)
	if _, refusal := Swap(r, "api.github.com", k); refusal == "" {
		t.Fatal("a header the route does not name was swapped")
	}
	k[0].Routes[0].Headers = []string{"X-Token"}
	if _, refusal := Swap(r, "api.github.com", k); refusal != "" || r.Header.Get("X-Token") != k[0].Real {
		t.Fatalf("refusal %q header %q", refusal, r.Header.Get("X-Token"))
	}
}

// A release asset's name, label and type are kept by GitHub and shown back, so a real value there would reach the guest.
func TestAFakeWhereAnUpstreamWouldKeepItIsRefused(t *testing.T) {
	k := swapKeys()
	k[0].Routes = []Route{{Host: "uploads.github.com"}}
	r := httptest.NewRequest("POST", "https://uploads.github.com/repos/o/r/releases/1/assets?name="+k[0].Fake+".txt&label="+k[0].Fake, nil)
	r.Header.Set("Authorization", "Bearer "+k[0].Fake)
	r.Header.Set("Content-Type", "text/"+k[0].Fake)
	before := r.URL.RawQuery
	swapped, refusal := Swap(r, "uploads.github.com", k)
	if refusal != "reet: the key GH_TOKEN may only be sent to uploads.github.com where a sign-in goes." || swapped != nil {
		t.Fatalf("refusal %q", refusal)
	}
	if r.URL.RawQuery != before || r.Header.Get("Authorization") != "Bearer "+k[0].Fake || r.Header.Get("Content-Type") != "text/"+k[0].Fake {
		t.Fatal("the request was changed")
	}
}

func TestAFakeOnAHostItIsNotRoutedToIsRefused(t *testing.T) {
	k := swapKeys()
	r := newReq("https://api.anthropic.com/v1")
	r.Header.Set("X-Other", "1")
	r.Header.Set("Authorization", "Bearer "+k[0].Fake)
	r.URL.RawQuery = "t=" + k[0].Fake
	swapped, refusal := Swap(r, "api.anthropic.com", k)
	if refusal != "reet: the key GH_TOKEN is not routed to api.anthropic.com." || swapped != nil {
		t.Fatalf("refusal %q", refusal)
	}
	if r.Header.Get("Authorization") != "Bearer "+k[0].Fake || r.URL.RawQuery != "t="+k[0].Fake {
		t.Fatal("request changed")
	}
}

func TestAFakeInAQueryNameIsRefused(t *testing.T) {
	k := swapKeys()
	r := newReq("https://api.github.com/user?" + k[0].Fake + "=1")
	if _, refusal := Swap(r, "api.github.com", k); refusal == "" || strings.Contains(refusal, k[0].Real) {
		t.Fatalf("refusal %q", refusal)
	}
}

func TestAFakeOutsideTheSignInHeadersIsRefused(t *testing.T) {
	k := swapKeys()
	for name, set := range map[string]func(*http.Request){
		"Connection": func(r *http.Request) { r.Header.Set("Connection", k[0].Fake) },
		"Upgrade":    func(r *http.Request) { r.Header.Set("Upgrade", k[0].Fake) },
		"Cookie":     func(r *http.Request) { r.Header.Set("Cookie", "a="+k[0].Fake) },
		"base64": func(r *http.Request) {
			r.Header.Set("X-Other", base64.StdEncoding.EncodeToString([]byte("u:"+k[0].Fake)))
		},
		"path":       func(r *http.Request) { r.URL.Path = "/user/" + k[0].Fake },
		"query name": func(r *http.Request) { r.URL.RawQuery = k[0].Fake + "=1" },
		"bad escape": func(r *http.Request) { r.URL.RawQuery = "t=%zz" + k[0].Fake },
	} {
		r := newReq("https://api.github.com/user")
		r.Header.Set("Authorization", "Bearer "+k[0].Fake)
		set(r)
		if swapped, refusal := Swap(r, "api.github.com", k); refusal != "reet: the key GH_TOKEN may only be sent to api.github.com where a sign-in goes." ||
			swapped != nil || r.Header.Get("Authorization") != "Bearer "+k[0].Fake {
			t.Errorf("%s: refusal %q", name, refusal)
		}
	}
}

func TestAPathPrefixLimitsARoute(t *testing.T) {
	k := swapKeys()
	k[0].Routes = []Route{{Host: "api.github.com", Path: "/repos/"}}
	r := newReq("https://api.github.com/repos/x")
	r.Header.Set("Authorization", k[0].Fake)
	if _, refusal := Swap(r, "api.github.com", k); refusal != "" {
		t.Fatal(refusal)
	}
	r = newReq("https://api.github.com/user")
	r.Header.Set("Authorization", k[0].Fake)
	if _, refusal := Swap(r, "api.github.com", k); refusal == "" {
		t.Fatal("expected a refusal")
	}
}

func TestTheRealValueInAResponseHeaderIsPutBackToTheFake(t *testing.T) {
	k := swapKeys()
	h := http.Header{"Set-Cookie": {"a=" + k[0].Real}, "X-Plain": {"hello"}}
	Unswap(h, k)
	if h.Get("Set-Cookie") != "a="+k[0].Fake || h.Get("X-Plain") != "hello" {
		t.Fatalf("%v", h)
	}
}

// A site shows a sign-in back as it had it, or escaped or encoded by whatever wrote its answer.
func TestTheRealValueInAnyUsualFormIsPutBackToTheFake(t *testing.T) {
	lower := func(s string) string {
		return regexp.MustCompile("%[0-9A-F]{2}").ReplaceAllStringFunc(s, strings.ToLower)
	}
	twice := func(s string) string { return url.QueryEscape(url.QueryEscape(s)) }
	forms := map[string]struct{ write, read func(string) string }{
		"plain":                {func(s string) string { return s }, nil},
		"query":                {url.QueryEscape, unescape(1)},
		"query, lower-case":    {func(s string) string { return lower(url.QueryEscape(s)) }, unescape(1)},
		"path":                 {url.PathEscape, unescape(1)},
		"path, lower-case":     {func(s string) string { return lower(url.PathEscape(s)) }, unescape(1)},
		"an address in one":    {twice, unescape(2)},
		"the same, lower-case": {func(s string) string { return lower(twice(s)) }, unescape(2)},
	}
	for i, enc := range base64Encodings {
		for _, user := range []string{"", "u", "me", "x-access-token", "\xfb\xff\xfe"} {
			write := func(s string) string { return enc.EncodeToString([]byte(user + ":" + s)) }
			read := func(s string) string { b, _ := enc.DecodeString(s); return strings.TrimPrefix(string(b), user+":") }
			forms[fmt.Sprintf("base64 %d of %q", i, user)] = struct{ write, read func(string) string }{write, read}
			forms[fmt.Sprintf("escaped base64 %d of %q", i, user)] = struct{ write, read func(string) string }{
				func(s string) string { return url.QueryEscape(write(s)) }, func(s string) string { return read(unescape(1)(s)) }}
		}
	}
	for _, real := range []string{"tok_aB3+dE6/gH9=jK2lM5", "tok_plainplainplain1", "p%41ss%w#rd&and\"more%2", "0123456789abcdef0123456789abcdef0"} {
		fake := "tok_f4KeFAKEfakeFAKEfake"
		if url.QueryEscape(real) != real { // a stand-in is of the same kind
			fake = "tok_f4K+/=eFAKEfakeFAKE"
		}
		fake += strings.Repeat("F", max(0, len(real)-len(fake)))
		fake = fake[:len(real)]
		k := []Key{{Name: "TOKEN", Real: real, Fake: fake}}
		for what, form := range forms {
			for around, cut := range map[string][2]string{"": {}, "cookie": {"auth=", "; Path=/"}, "address": {"https://a.example/x/?a=%2B&key=", "&b=1"}, "scheme": {"Basic ", ""}} {
				h := http.Header{"X": {cut[0] + form.write(real) + cut[1] + " " + form.write(real)}}
				Unswap(h, k)
				got, ok := strings.CutPrefix(h.Get("X"), cut[0])
				got, again, both := strings.Cut(got, cut[1]+" ")
				if form.read != nil {
					got, again = form.read(got), form.read(again)
				}
				if !ok || !both || got != fake || again != fake {
					t.Errorf("%s, in %q, of %q: %q", what, around, real, h.Get("X"))
				}
			}
		}
	}
	// A stand-in that was kept while the value changed may be of another length.
	h := http.Header{"X": {"Basic " + base64.StdEncoding.EncodeToString([]byte("me:0123456789abcdef012345678"))}}
	if Unswap(h, []Key{{Real: "0123456789abcdef012345678", Fake: "fedcba98765432100"}}); h.Get("X") != "Basic "+base64.StdEncoding.EncodeToString([]byte("me:fedcba98765432100")) {
		t.Errorf("another length: %q", h.Get("X"))
	}
	// The alphabet is the whole token's: what stands beside the value may be all that tells it.
	const real, fake = "tok_plainplainplain1", "tok_f4KeFAKEfakeFAKE"
	for what, c := range map[string]struct {
		enc           *base64.Encoding
		before, after string
	}{
		"url-safe after":           {base64.RawURLEncoding, "me:", "\xff\xfe\xfd"},
		"url-safe after, padded":   {base64.URLEncoding, "me:", "\xff\xfe\xfd\xff"},
		"url-safe before":          {base64.RawURLEncoding, "\xff\xfe\xfd:", "."},
		"url-safe before and more": {base64.RawURLEncoding, "\xfb\xef\xbe\xfb\xef\xbeab", "\xfb\xef\xbe"},
		"standard after":           {base64.RawStdEncoding, "me:", "\xff\xfe\xfd"},
	} {
		h := http.Header{"X": {"sig=" + c.enc.EncodeToString([]byte(c.before+real+c.after)) + "; x"}}
		if Unswap(h, []Key{{Real: real, Fake: fake}}); h.Get("X") != "sig="+c.enc.EncodeToString([]byte(c.before+fake+c.after))+"; x" {
			t.Errorf("%s: %q", what, h.Get("X"))
		}
	}
	// What only looks like an escape or a token stays as it is.
	for _, v := range []string{"100%", "%zz%4", "a%20b", "dXNlcjpub3RoaW5nLW9mLWl0cy1vd24=", "%25%32%35"} {
		h := http.Header{"X": {v}}
		if Unswap(h, []Key{{Real: "tok_aB3+dE6/gH9=jK2lM5", Fake: "tok_f4KeFAKEfakeFAKEfake"}}); h.Get("X") != v {
			t.Errorf("%q became %q", v, h.Get("X"))
		}
	}
}

func unescape(times int) func(string) string {
	return func(s string) string {
		for range times {
			s, _ = url.QueryUnescape(s)
		}
		return s
	}
}

func TestDotSegmentsCannotEscapeAPathRoute(t *testing.T) {
	k := swapKeys()
	k[0].Routes = []Route{{Host: "api.github.com", Path: "/repos/"}}
	for _, p := range []string{"/repos/../user", "/repos/%2e%2e/user", "/repos/%2E%2E/user", "/repos/./a", "/repos%2fx", "/repos/a%2Fb", "/repos/a%5Cb", "/repos//../user", "/repos//x"} {
		r := newReq("https://api.github.com" + p)
		r.Header.Set("Authorization", k[0].Fake)
		if swapped, refusal := Swap(r, "api.github.com", k); refusal == "" || swapped != nil || r.Header.Get("Authorization") != k[0].Fake {
			t.Errorf("%s: refusal %q header %q", p, refusal, r.Header.Get("Authorization"))
		}
	}
	r := newReq("https://api.github.com/repos/a/b")
	r.Header.Set("Authorization", k[0].Fake)
	if _, refusal := Swap(r, "api.github.com", k); refusal != "" || r.Header.Get("Authorization") != k[0].Real {
		t.Fatalf("refusal %q", refusal)
	}
}

func TestAnUnparseableHostOrPortIsRefused(t *testing.T) {
	k := swapKeys()
	k[0].Routes = []Route{{Host: "*.github.com"}}
	for host, want := range map[string]string{
		"evil.com/.github.com":     "reet: the key GH_TOKEN is not routed to evil.com/.github.com.",
		"api.github.com:abc":       "reet: the key GH_TOKEN is not routed to api.github.com.",
		"api.github.com:99999":     "reet: the key GH_TOKEN is not routed to api.github.com.",
		"evil.com\x00/.github.com": "reet: the key GH_TOKEN is not routed to evil.com/.github.com.",
	} {
		r := newReq("https://api.github.com/user")
		r.Header.Set("Authorization", k[0].Fake)
		if swapped, refusal := Swap(r, host, k); refusal != want || swapped != nil || r.Header.Get("Authorization") != k[0].Fake {
			t.Errorf("%q: refusal %q", host, refusal)
		}
	}
}

// A guest may ask a site for as much as this: it must not hold the proxy up.
func TestAHeaderFullOfEscapesTakesLittleMemory(t *testing.T) {
	v := strings.Repeat("%41", 1<<20/3)
	var text string
	if n := testing.AllocsPerRun(1, func() { text, _, _ = unescapeAll(v) }); n > 10 || text != strings.Repeat("A", 1<<20/3) {
		t.Errorf("%v allocations", n)
	}
}

// One token that has the value again and again and is in neither alphabet is read once, not once for each.
func TestALongTokenInMixedAlphabetsIsReadOnce(t *testing.T) {
	const real, fake = "tok_plainplainplain1", "tok_f4KeFAKEfakeFAKE"
	one := base64.RawStdEncoding.EncodeToString([]byte("me:" + real + "."))
	n := func(times int) float64 {
		v := strings.Repeat(one, times) + "-_+/"
		return testing.AllocsPerRun(1, func() {
			h := http.Header{"X": {v}}
			Unswap(h, []Key{{Real: real, Fake: fake}})
			for lead := range 4 {
				token := h.Get("X")[lead:]
				raw, _ := base64.RawStdEncoding.DecodeString(token[:len(token)/4*4-8])
				if strings.Contains(string(raw), real) || strings.Contains(token, one[8:24]) {
					t.Fatal("the value came through")
				}
			}
		})
	}
	if few, many := n(16), n(4096); many > few+100 {
		t.Errorf("%v allocations for 16 of them and %v for 4096", few, many)
	}
}

// One that decodes and has nearly the value, again and again, is not read for each. The value is still found after that,
// also in the same token where it stands at another place in a group of four.
func TestALongTokenWithoutTheValueIsReadOnce(t *testing.T) {
	const real, fake = "tok_plainplainplain1", "tok_f4KeFAKEfakeFAKE"
	enc := base64.RawStdEncoding.EncodeToString
	near, value, hidden := enc([]byte("me:tok_plainplainplain2.")), enc([]byte("me:"+real+".")), enc([]byte("me:"+fake+"."))
	for what, between := range map[string]string{"in another token": "; ", "in the same one": "A"} {
		n := func(times int) float64 {
			v := strings.Repeat(near, times) + between + value
			return testing.AllocsPerRun(1, func() {
				h := http.Header{"X": {v}}
				if Unswap(h, []Key{{Real: real, Fake: fake}}); !strings.HasSuffix(h.Get("X"), between+hidden) {
					t.Fatalf("%s: %q", what, h.Get("X")[max(0, len(h.Get("X"))-80):])
				}
			})
		}
		if few, many := n(16), n(4096); many > few+100 {
			t.Errorf("%s: %v allocations for 16 of them and %v for 4096", what, few, many)
		}
	}
}
