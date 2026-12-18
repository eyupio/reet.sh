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

func TestAFakeInAQueryValueIsSwapped(t *testing.T) {
	k := swapKeys()
	r := newReq("https://api.github.com/user?a=1&token=" + k[0].Fake)
	if _, refusal := Swap(r, "api.github.com", k); refusal != "" {
		t.Fatal(refusal)
	}
	if got := r.URL.Query().Get("token"); got != k[0].Real || r.URL.Query().Get("a") != "1" {
		t.Fatalf("query %q", r.URL.RawQuery)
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

func TestConnectionAndUpgradeHeadersAreLeftAlone(t *testing.T) {
	k := swapKeys()
	r := newReq("https://api.anthropic.com/")
	r.Header.Set("Connection", k[0].Fake)
	r.Header.Set("Upgrade", k[0].Fake)
	swapped, refusal := Swap(r, "api.anthropic.com", k)
	if refusal != "" || swapped != nil || r.Header.Get("Connection") != k[0].Fake {
		t.Fatalf("refusal %q", refusal)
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
