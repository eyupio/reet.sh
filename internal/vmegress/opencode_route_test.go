package vmegress

import (
	"net/http"
	"testing"
)

// OpenCode sends its own key as Google's models take one, in X-Goog-Api-Key, when the model is one of Google's.
func TestOpenCodesOwnKeyGoesInEachHeaderItSendsItIn(t *testing.T) {
	key := Key{Name: "OPENCODE_API_KEY", Real: "real", Fake: "stand-in"}
	for _, r := range DefaultRoutes[key.Name] {
		route, err := ParseRoute(r)
		if err != nil {
			t.Fatal(err)
		}
		key.Routes = append(key.Routes, route)
	}
	for _, header := range []string{"Authorization", "X-Api-Key", "X-Goog-Api-Key"} {
		req, err := http.NewRequest(http.MethodPost, "https://opencode.ai/zen/v1/models/m", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set(header, key.Fake)
		if _, refusal := Swap(req, req.URL.Host, []Key{key}); refusal != "" || req.Header.Get(header) != key.Real {
			t.Errorf("%s: sent %q, %s", header, req.Header.Get(header), refusal)
		}
	}
}
