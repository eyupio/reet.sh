package api

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// The token and revocation endpoints cost real work on every call and should
// not hand an unlimited quota to one address. Grants and refresh tokens are
// 256 bits each, so brute forcing them is not practical, but the cap also
// bounds the database and crypto an attacker can cost.
func TestMCPOAuthTokenAndRevokeRefuseOnceTheAddressCapIsFull(t *testing.T) {
	s, _, srv, _ := auditServer(t, "", WithAuthMode(AuthAccounts))
	post := func(path string, form url.Values) int {
		t.Helper()
		req, _ := http.NewRequest("POST", srv.URL+path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	tokenForm := url.Values{"grant_type": {"refresh_token"}, "client_id": {"reet_client_x"}, "refresh_token": {"nope"}}
	for s.oauthLimiter.Take("oauth-token:127.0.0.1") {
	}
	if code := post("/oauth/token", tokenForm); code != http.StatusTooManyRequests {
		t.Fatalf("token past the address cap: %d", code)
	}
	for s.oauthLimiter.Take("oauth-revoke:127.0.0.1") {
	}
	if code := post("/oauth/revoke", url.Values{"token": {"nope"}, "client_id": {"reet_client_x"}}); code != http.StatusTooManyRequests {
		t.Fatalf("revoke past the address cap: %d", code)
	}
}
