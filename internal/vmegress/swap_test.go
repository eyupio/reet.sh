package vmegress

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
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
