package vmegress

import (
	"strings"
	"testing"
)

func TestHostSpellingsMatchTheirPlainForm(t *testing.T) {
	r := Rules{Allow: []string{"api.github.com", "bücher.example"}}
	for _, h := range []string{"API.GitHub.COM.", "api.github.com:443", "xn--bcher-kva.example"} {
		if v, line := r.Decide(h, 443); v != Splice {
			t.Errorf("%s: got %v %q, want Splice", h, v, line)
		}
	}
	if v, _ := r.Decide("BÜCHER.example", 443); v != Splice {
		t.Error("an IDN host should match its ASCII form")
	}
}

func TestAProjectMayNotAddABroadWildcard(t *testing.T) {
	for _, s := range []string{"*.com", "*"} {
		if _, err := ParseHost(s, true); err == nil {
			t.Errorf("%s should be refused for a project", s)
		}
	}
	if got, err := ParseHost("*.Example.com", true); err != nil || got != "*.example.com" {
		t.Errorf("got %q, %v", got, err)
	}
	if got, err := ParseHost("*", false); err != nil || got != "*" {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestAHostWithAKeyRoutedIsOpenedAndOthersSpliced(t *testing.T) {
	r := Rules{
		Allow: []string{"api.github.com", "pypi.org"},
		Keys:  []Key{{Name: "GH_TOKEN", Routes: []Route{{Host: "api.github.com"}}}},
	}
	if v, _ := r.Decide("api.github.com", 443); v != Open {
		t.Errorf("got %v, want Open", v)
	}
	if v, _ := r.Decide("pypi.org", 443); v != Splice {
		t.Errorf("got %v, want Splice", v)
	}
}

func TestAnUnlistedHostIsRefusedWithTheSpecsLine(t *testing.T) {
	r := Rules{Allow: []string{"pypi.org"}}
	v, line := r.Decide("pypi.example.org", 443)
	if v != Refuse || line != "reet: pypi.example.org is not allowed for this VM. It is waiting for you in reet." {
		t.Errorf("got %v %q", v, line)
	}
}

func TestTheControllerIsSplicedWithoutTheAllowList(t *testing.T) {
	r := Rules{Splice: []string{"reet.example:443"}}
	if v, _ := r.Decide("reet.example", 443); v != Splice {
		t.Errorf("443: got %v", v)
	}
	if v, _ := r.Decide("reet.example", 8443); v != Refuse {
		t.Errorf("8443: got %v", v)
	}
}

func TestAnIPLiteralIsRefusedUnlessListed(t *testing.T) {
	if v, _ := (Rules{Allow: []string{"pypi.org"}}).Decide("203.0.113.5", 443); v != Refuse {
		t.Error("an unlisted IP should be refused")
	}
	if v, _ := (Rules{Allow: []string{"203.0.113.5"}}).Decide("203.0.113.5", 443); v != Splice {
		t.Error("a listed IP should be spliced")
	}
}

func TestAWildcardMatchesSubdomainsOnly(t *testing.T) {
	r := Rules{Allow: []string{"*.example.com"}}
	if v, _ := r.Decide("a.b.example.com", 443); v != Splice {
		t.Error("subdomain should match")
	}
	if v, _ := r.Decide("example.com", 443); v != Refuse {
		t.Error("apex should not match")
	}
	if v, _ := (Rules{Allow: []string{"*"}}).Decide("anything.test", 443); v != Splice {
		t.Error("* allows everything")
	}
}

func TestRoutesParsePortAndPath(t *testing.T) {
	got, err := ParseRoute("api.github.com/repos/")
	if want := (Route{Host: "api.github.com", Port: 443, Path: "/repos/"}); err != nil || got.Host != want.Host || got.Port != want.Port || got.Path != want.Path {
		t.Errorf("got %+v, %v", got, err)
	}
	if got, err := ParseRoute("Example.com:8443"); err != nil || got.Port != 8443 || got.Host != "example.com" {
		t.Errorf("got %+v, %v", got, err)
	}
}

func TestAHostAKeyIsRoutedToIsAllowed(t *testing.T) {
	r := Rules{Keys: []Key{{Routes: []Route{{Host: "service.example"}}}}}
	if v, line := r.Decide("service.example", 443); v != Open {
		t.Errorf("got %v %q, want Open", v, line)
	}
	if v, _ := r.Decide("service.example:443", 0); v != Open {
		t.Errorf("host:port: got %v, want Open", v)
	}
	if v, _ := r.Decide("service.example", 8443); v != Refuse {
		t.Errorf("port 8443: got %v, want Refuse", v)
	}
}

func TestAProjectMayNotAllowAnAddress(t *testing.T) {
	for _, s := range []string{"127.0.0.1", "[::1]", "::1", "10.0.0.1"} {
		if _, err := ParseHost(s, true); err == nil {
			t.Errorf("%s should be refused for a project", s)
		}
		if _, err := ParseHost(s, false); err != nil {
			t.Errorf("%s should be allowed for the machine: %v", s, err)
		}
	}
}

func TestAKeyRouteMayNotBeTooBroad(t *testing.T) {
	for _, s := range []string{"*", "*.com", "*.com/x", "*.com.", " *", "*.COM."} {
		if _, err := ParseRoute(s); err == nil || !strings.Contains(err.Error(), "too broad for a key's route") {
			t.Errorf("%s: got %v, want too broad", s, err)
		}
	}
	if _, err := ParseRoute("*.github.com"); err != nil {
		t.Errorf("*.github.com: %v", err)
	}
}

func TestARouteMayNameMoreHeadersAndQueryParameters(t *testing.T) {
	got, err := ParseRoute("api.example.com/v1/?header=x-token&query=key&header=X-Other")
	if err != nil || got.Host != "api.example.com" || got.Path != "/v1/" ||
		strings.Join(got.Headers, ",") != "X-Token,X-Other" || strings.Join(got.Query, ",") != "key" {
		t.Fatalf("got %+v, %v", got, err)
	}
	if got, err := ParseRoute("api.example.com?query=k"); err != nil || got.Path != "" || strings.Join(got.Query, ",") != "k" {
		t.Fatalf("no path: got %+v, %v", got, err)
	}
	for _, s := range []string{"a.example?header=a b", "a.example?header=", "a.example?query=", "a.example?cookie=x",
		"a.example?header", "a.example?query=a&b", "a.example?query=a=b"} {
		if _, err := ParseRoute(s); err == nil {
			t.Errorf("%q was taken", s)
		}
	}
}

// The base list is there so the usual installs work: apt from Ubuntu's archive and its country mirrors, and cargo,
// whose index and downloads are on their own hosts, as GitHub's releases and git LFS files are.
func TestTheBaseListLetsAptCargoAndGitHubDownloadsWork(t *testing.T) {
	r := Rules{Allow: BaseList}
	for _, h := range []string{"archive.ubuntu.com", "gb.archive.ubuntu.com", "security.ubuntu.com", "index.crates.io", "static.crates.io",
		"release-assets.githubusercontent.com", "github-cloud.githubusercontent.com", "github-cloud.s3.amazonaws.com"} {
		if v, line := r.Decide(h, 443); v != Splice {
			t.Errorf("%s: got %v %q, want Splice", h, v, line)
		}
	}
	if v, _ := r.Decide("ubuntu.com", 443); v != Refuse {
		t.Errorf("ubuntu.com: got %v, want Refuse", v)
	}
	for _, h := range BaseList {
		if p, err := ParseHost(h, true); err != nil || p != h {
			t.Errorf("%s does not parse as a project's host: %q, %v", h, p, err)
		}
	}
}
