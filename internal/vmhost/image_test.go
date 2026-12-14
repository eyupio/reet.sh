package vmhost

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestFetchImageKeepsOnlyWhatMatches(t *testing.T) {
	body := strings.Repeat("image", 1000)
	sum := sha256.Sum256([]byte(body))
	requests, serve := 0, body
	status := http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(status)
		w.Write([]byte(serve))
	}))
	defer server.Close()
	image := Image{URL: server.URL + "/stock.img", SHA256: hex.EncodeToString(sum[:]), Size: int64(len(body))}
	left := func(dir string) []string { return entries(t, dir) }

	for name, c := range map[string]struct {
		serve  string
		status int
		want   string
	}{
		"another file":  {strings.Repeat("other", 1000), http.StatusOK, "the stock image did not match its recorded checksum"},
		"a longer file": {body + "more", http.StatusOK, "the stock image did not match its recorded checksum"},
		"a short file":  {body[:100], http.StatusOK, "the stock image did not match its recorded checksum"},
		"not there":     {"gone", http.StatusNotFound, "the stock image could not be downloaded: the server answered 404 Not Found"},
	} {
		dir := t.TempDir()
		serve, status = c.serve, c.status
		if _, err := FetchImage(context.Background(), dir, image); err == nil || err.Error() != c.want {
			t.Errorf("%s: %v", name, err)
		}
		if got := left(dir); len(got) != 0 {
			t.Errorf("%s: left %v behind", name, got)
		}
	}

	dir := t.TempDir()
	serve, status, requests = body, http.StatusOK, 0
	path, err := FetchImage(context.Background(), dir, image)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != body || len(left(dir)) != 1 {
		t.Fatalf("kept %d bytes at %s, beside %v", len(b), path, left(dir))
	}
	if again, err := FetchImage(context.Background(), dir, image); err != nil || again != path || requests != 1 {
		t.Fatalf("a second fetch: %s, %v, after %d requests", again, err, requests)
	}
	// A kept file that has been changed is not trusted: it is fetched again.
	if err := os.WriteFile(path, []byte("tampered"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := FetchImage(context.Background(), dir, image); err != nil || requests != 2 {
		t.Fatalf("a fetch over a changed file: %v, after %d requests", err, requests)
	}
	if b, _ := os.ReadFile(path); string(b) != body {
		t.Fatal("the changed file was kept")
	}
}

// entries is used by the Linux tests too, and lives here so that this file builds everywhere.
func entries(t *testing.T, dir string) []string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range es {
		names = append(names, e.Name())
	}
	return names
}
