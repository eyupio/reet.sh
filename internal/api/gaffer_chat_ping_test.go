package api

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/meta"
	"github.com/eyupio/reet.sh/internal/sealed"
	"github.com/eyupio/reet.sh/internal/store/storetest"
)

// A page cannot see a comment line, so a reply stream with nothing new sends a named ping. Not parallel: it sets a
// package variable.
func TestGafferReplyStreamSendsAPingThePageCanHear(t *testing.T) {
	every := gafferHeartbeatEvery
	gafferHeartbeatEvery = 20 * time.Millisecond
	t.Cleanup(func() { gafferHeartbeatEvery = every })
	st, err := storetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	seal, _ := sealed.NewSealer(strings.Repeat("gaffer-test-", 8), "test")
	h := New(st, meta.Fetcher{}, "bootstrap", WithAuthMode(AuthAccounts), WithPublicURL("http://localhost:8080"), WithGafferProviders(seal))
	server := httptest.NewServer(h)
	t.Cleanup(func() { server.Close(); h.Close(); st.Close() })
	client := &http.Client{Jar: mustJar(t)}
	if code, _ := gafferClient(t, client, server, "POST", "/api/v2/auth/setup", `{"name":"Owner","email":"owner@example.test","password":"long-enough-password"}`, "X-Reet-Token", "bootstrap"); code != 200 {
		t.Fatal(code)
	}
	// The model says one thing and then nothing, so the turn stays running and unchanged.
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Thinking.\"}}]}\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	t.Cleanup(func() { h.s.gafferProviders.Close(); fake.Close() })
	if code, body := gafferClient(t, client, server, "POST", "/api/v2/gaffer/providers", fmt.Sprintf(`{"name":"Fake","kind":"openai_compatible","baseUrl":%q,"model":"fake-model","enabled":true,"localOnly":true,"makeDefault":true}`, fake.URL)); code != 200 {
		t.Fatalf("provider %d %s", code, body)
	}
	code, body := gafferClient(t, client, server, "POST", "/api/v2/gaffer/conversations", `{}`)
	if code != 200 {
		t.Fatalf("create %d %s", code, body)
	}
	var view gaffer.ConversationView
	if err = json.Unmarshal([]byte(body), &view); err != nil {
		t.Fatal(err)
	}
	path := "/api/v2/gaffer/conversations/" + view.Conversation.ID + "/turns"
	turn := strings.Repeat("a", 32)
	if code, body = gafferClient(t, client, server, "POST", path, `{"id":"`+turn+`","revision":1,"text":"hello"}`); code != 202 {
		t.Fatalf("admit %d %s", code, body)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", server.URL+path+"/"+turn+"/events", nil)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	reader := bufio.NewReader(resp.Body)
	var text strings.Builder
	for !strings.Contains(text.String(), "event: ping\ndata: {}\n\nevent: ping\ndata: {}\n\n") {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("no two pings before the stream ended (%v):\n%s", err, text.String())
		}
		text.WriteString(line)
	}
	if !strings.HasPrefix(text.String(), "event: turn\n") {
		t.Fatalf("the stream starts with the turn:\n%s", text.String())
	}
}
