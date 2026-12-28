package vmhost

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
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
		if _, err := FetchImage(context.Background(), dir, image, io.Discard); err == nil || err.Error() != c.want {
			t.Errorf("%s: %v", name, err)
		}
		if got := left(dir); len(got) != 0 {
			t.Errorf("%s: left %v behind", name, got)
		}
	}

	dir := t.TempDir()
	serve, status, requests = body, http.StatusOK, 0
	var arrived bytes.Buffer
	path, err := FetchImage(context.Background(), dir, image, &arrived)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(path); string(b) != body || len(left(dir)) != 1 || arrived.String() != body {
		t.Fatalf("kept %d bytes at %s, beside %v", len(b), path, left(dir))
	}
	if again, err := FetchImage(context.Background(), dir, image, &arrived); err != nil || again != path || requests != 1 || arrived.Len() != len(body) {
		t.Fatalf("a second fetch: %s, %v, after %d requests", again, err, requests)
	}
	// A kept file that has been changed is not trusted: it is fetched again.
	if err := os.WriteFile(path, []byte("tampered"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := FetchImage(context.Background(), dir, image, io.Discard); err != nil || requests != 2 {
		t.Fatalf("a fetch over a changed file: %v, after %d requests", err, requests)
	}
	if b, _ := os.ReadFile(path); string(b) != body {
		t.Fatal("the changed file was kept")
	}
}

// A server that goes silent is given up on, an image nothing uses any more goes, and so does an old cut-off download.
func TestFetchImageGivesUpOnASilentServerAndClearsOldImages(t *testing.T) {
	was := imageSilence
	imageSilence = 200 * time.Millisecond
	defer func() { imageSilence = was }()
	var silent atomic.Bool
	silent.Store(true)
	body := "the image"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(body[:3]))
		w.(http.Flusher).Flush()
		if silent.Load() {
			<-r.Context().Done()
			return
		}
		w.Write([]byte(body[3:]))
	}))
	defer server.Close()
	sum := sha256.Sum256([]byte(body))
	image := Image{URL: server.URL, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(body))}
	dir := t.TempDir()
	if _, err := FetchImage(context.Background(), dir, image, io.Discard); err == nil || !strings.HasSuffix(err.Error(), "the server stopped answering") {
		t.Fatalf("a silent server: %v", err)
	}
	old, cut, now := filepath.Join(dir, "image-0123456789ab.img"), filepath.Join(dir, "image-1.part"), filepath.Join(dir, "image-2.part")
	for _, file := range []string{old, cut, now} {
		if err := os.WriteFile(file, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	then := time.Now().Add(-25 * time.Hour)
	if err := os.Chtimes(cut, then, then); err != nil {
		t.Fatal(err)
	}
	silent.Store(false)
	path, err := FetchImage(context.Background(), dir, image, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if left := entries(t, dir); len(left) != 2 || left[0] != filepath.Base(now) || left[1] != filepath.Base(path) {
		t.Fatalf("left: %v", left)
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
