package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/meta"
	"github.com/eyupio/reet.sh/internal/ref"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/store/storetest"
)

// metaFixture is a server whose skills.sh page stand-in records every path it is asked for and answers 404.
func metaFixture(t *testing.T) (*server, *store.Store, func() []string) {
	t.Helper()
	var mu sync.Mutex
	var asked []string
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.URL.Path)
		mu.Unlock()
		http.NotFound(w, r)
	}))
	t.Cleanup(page.Close)
	st, err := storetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	s := newServer(st, meta.Fetcher{Client: page.Client(), PageBase: page.URL + "/"}, "")
	t.Cleanup(func() { (&Server{s: s}).Close(); st.Close() })
	return s, st, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), asked...)
	}
}

func mustListEntry(t *testing.T, raw string) ref.Ref {
	t.Helper()
	r, err := ref.ParseListEntry(raw)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// skills.sh has no page for a skill hosted on another reet, so asking it can only fail, and failures make the
// refresh wait. Such a skill is left out of the metadata refresh, as a hosted one on this instance is.
func TestMetadataRefreshNeverAsksSkillsShAboutASkillHostedOnAnotherReet(t *testing.T) {
	s, st, asked := metaFixture(t)
	other := mustListEntry(t, "https://skills.example.org/mia/checkout-flow")
	if got := s.fetchInto(other); got {
		t.Error("a skill hosted on another reet reported fresh metadata")
	}
	if got := asked(); len(got) != 0 {
		t.Fatalf("skills.sh was asked about it: %v", got)
	}
	if v, _ := st.GetSetting("meta_last_error"); v != "" {
		t.Errorf("meta_last_error = %q; the skill is not a failed fetch", v)
	}

	// The skills.sh pages of a well-known site skill are still asked for, and its failure still shows.
	site, err := ref.Parse("open.feishu.cn/lark-doc")
	if err != nil {
		t.Fatal(err)
	}
	s.fetchInto(site)
	if got := asked(); len(got) != 1 || !strings.HasSuffix(got[0], "/site/open.feishu.cn/lark-doc") {
		t.Fatalf("site skill asked %v", got)
	}
	if v, _ := st.GetSetting("meta_last_error"); v != "metadata unavailable" {
		t.Errorf("meta_last_error = %q after a site skill failed", v)
	}
}

// Three failures in a row make a refresh batch wait an hour, so skills hosted on another reet must not be in one.
func TestRefreshBatchSkipsSkillsHostedOnAnotherReet(t *testing.T) {
	s, st, asked := metaFixture(t)
	for _, slug := range []string{"one", "two", "three", "four"} {
		if _, err := st.Upsert(mustListEntry(t, "https://skills.example.org/mia/"+slug), store.Patch{}); err != nil {
			t.Fatal(err)
		}
	}
	done := make(chan struct{})
	go func() { defer close(done); s.refreshBatch() }()
	select {
	case <-done:
	case <-time.After(time.Second):
		(&Server{s: s}).Close() // ends the wait, so the batch can be seen to be stuck
		t.Fatalf("the batch is waiting after asking skills.sh about %v", asked())
	}
	if got := asked(); len(got) != 0 {
		t.Fatalf("skills.sh was asked about %v", got)
	}
	if v, _ := st.GetSetting("meta_last_error"); v != "" {
		t.Errorf("meta_last_error = %q", v)
	}
}

// Adding such a skill queues a metadata fetch, and the refresh button asks for one; neither may reach skills.sh.
func TestAddingAndRefreshingASkillHostedOnAnotherReetAsksSkillsShNothing(t *testing.T) {
	var mu sync.Mutex
	var asked []string
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.URL.Path)
		mu.Unlock()
		http.NotFound(w, r)
	}))
	defer page.Close()
	srv := newSrv(t, meta.Fetcher{Client: page.Client(), PageBase: page.URL + "/"}, "")
	id := "skills.example.org/mia/checkout-flow/checkout-flow"
	if code, body := do(t, srv, "POST", "/api/skills", `{"input":"`+id+`"}`); code != 200 || !strings.Contains(body, `"created":true`) {
		t.Fatalf("add: %d %s", code, body)
	}
	if code, body := do(t, srv, "POST", "/api/skill/refresh", `{"id":"`+id+`"}`); code != 200 || !strings.Contains(body, `"refreshed":false`) {
		t.Fatalf("refresh: %d %s", code, body)
	}
	time.Sleep(200 * time.Millisecond) // the queued fetch runs in the background
	mu.Lock()
	defer mu.Unlock()
	if len(asked) != 0 {
		t.Fatalf("skills.sh was asked about %v", asked)
	}
}
