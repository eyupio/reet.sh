package objectstore

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestClientRoundTrip(t *testing.T) {
	var mu sync.Mutex
	objects := map[string][]byte{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			http.Error(w, "unsigned", http.StatusForbidden)
			return
		}
		key := strings.TrimPrefix(r.URL.Path, "/bucket/")
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case http.MethodPut:
			body, _ := io.ReadAll(r.Body)
			objects[key] = body
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			body, ok := objects[key]
			if !ok {
				http.NotFound(w, r)
				return
			}
			_, _ = w.Write(body)
		case http.MethodDelete:
			delete(objects, key)
			w.WriteHeader(http.StatusNoContent)
		default:
			http.Error(w, "unsupported", http.StatusMethodNotAllowed)
		}
	}))
	defer server.Close()
	client, err := New(Config{Endpoint: server.URL, Bucket: "bucket", AccessKey: "key", SecretKey: "secret", PathStyle: boolPtr(true)})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := client.Put(ctx, "prefix/object", []byte("payload")); err != nil {
		t.Fatal(err)
	}
	got, err := client.Get(ctx, "prefix/object")
	if err != nil || !bytes.Equal(got, []byte("payload")) {
		t.Fatalf("get: %q %v", got, err)
	}
	if err := client.Delete(ctx, "prefix/object"); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Get(ctx, "prefix/object"); err == nil {
		t.Fatal("deleted object was readable")
	}
}

func TestNewRejectsIncompleteConfig(t *testing.T) {
	for _, config := range []Config{
		{},
		{Endpoint: "ftp://example.test", Bucket: "bucket", AccessKey: "key", SecretKey: "secret"},
		{Endpoint: "https://example.test", AccessKey: "key", SecretKey: "secret"},
		{Endpoint: "https://example.test", Bucket: "bucket", SecretKey: "secret"},
	} {
		if _, err := New(config); err == nil {
			t.Fatalf("incomplete config accepted: %+v", config)
		}
	}
}

func boolPtr(value bool) *bool { return &value }

// A store that names no length for an object too large to read is refused, not cut short.
func TestGetRefusesAnObjectItCannotReadWhole(t *testing.T) {
	size := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.(http.Flusher).Flush() // so that the answer names no length
		_, _ = w.Write(bytes.Repeat([]byte("x"), size))
	}))
	defer server.Close()
	client, err := New(Config{Endpoint: server.URL, Bucket: "bucket", AccessKey: "key", SecretKey: "secret"})
	if err != nil {
		t.Fatal(err)
	}
	client.maxObject = 64
	size = 64
	if body, err := client.Get(context.Background(), "just-fits"); err != nil || len(body) != size {
		t.Fatalf("an object of the largest size: %d bytes, %v", len(body), err)
	}
	size = 65
	if body, err := client.Get(context.Background(), "too-large"); err == nil || !strings.Contains(err.Error(), "larger than this build can read") {
		t.Fatalf("one byte more: %d bytes, %v", len(body), err)
	}
}
