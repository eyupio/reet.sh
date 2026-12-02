package agentaccounts

import (
	"net/http"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func ollamaReader(t *testing.T, home string, app, cloud *provider, env ...string) *Reader {
	return New(Options{Home: home, Env: env, GOOS: "linux", OllamaLocalURL: app.server.URL, OllamaCloudURL: cloud.server.URL,
		Run: func([]string, time.Duration) (string, bool) { return "", false }, Now: func() time.Time { return testNow }})
}

func ollamaOf(t *testing.T, r *Reader, limits bool) terminalproto.AgentAccount {
	t.Helper()
	for _, a := range r.Read(t.Context(), limits, false) {
		if a.Tool == terminalproto.OllamaAccountTool {
			return a
		}
	}
	t.Fatal("no Ollama Cloud entry")
	return terminalproto.AgentAccount{}
}

// The Ollama app answers for the machine's own sign-in: reet sends it no
// credential, asks nothing until limits are wanted, and turns the balance
// into shares of the allowance. Purchased credits are money, and left out.
func TestOllamaAsksTheLocalAppWithoutACredential(t *testing.T) {
	f := newFixture(t)
	f.write(".ollama/id_ed25519", "not read")
	app, cloud := newProvider(t), newProvider(t)
	app.route = func(r *http.Request) (int, string) {
		if r.URL.Path == "/api/me" {
			return 200, `{"email":"person@example.com","name":"person","plan":"Pro"}`
		}
		return 200, `{"included":{"balance_usd":5,"allowance_usd":20,"period":{"from":"2026-11-01T00:00:00Z","until":"2026-12-01T00:00:00Z"}},"purchased":{"balance_usd":12.5}}`
	}
	r := ollamaReader(t, f.home, app, cloud)
	if got := ollamaOf(t, r, false); got.State != terminalproto.AccountSignedIn || app.count() != 0 {
		t.Fatalf("discovery asked the app or missed it: %+v", got)
	}
	got := ollamaOf(t, r, true)
	if got.LimitsState != terminalproto.AccountLimitsRead || len(got.Limits) != 1 || got.Limits[0].UsedPercent != 75 || got.Limits[0].Kind != terminalproto.AccountLimitMonth || got.Limits[0].ResetsAt == 0 {
		t.Fatalf("included credits: %+v", got)
	}
	if got.Account != "person@example.com" || got.Plan != "pro" {
		t.Fatalf("whose account: %+v", got)
	}
	for _, call := range app.calls {
		if call.Header.Get("Authorization") != "" {
			t.Fatal("a credential was sent to the local app")
		}
	}
	if cloud.count() != 0 {
		t.Fatal("the cloud was asked although the app answered")
	}
}

// With no app, a key in the connector's environment is used against Ollama
// Cloud itself; an app that is not signed in falls back to it too.
func TestOllamaFallsBackToTheMachinesKey(t *testing.T) {
	f := newFixture(t)
	app, cloud := newProvider(t), newProvider(t)
	cloud.answer(200, `{"included":{"session":{"remaining_percent":60,"resets_at":"2026-11-14T13:00:00Z"},"weekly":{"remaining_percent":10,"resets_at":"2026-11-20T00:00:00Z"}},"purchased":{"balance_usd":0}}`)
	r := ollamaReader(t, f.home, app, cloud, "OLLAMA_API_KEY=machine-key")
	got := ollamaOf(t, r, true)
	if app.count() != 0 || cloud.last().Header.Get("Authorization") != "Bearer machine-key" {
		t.Fatal("the key did not go to Ollama Cloud alone")
	}
	if len(got.Limits) != 2 || got.Limits[0].UsedPercent != 40 || got.Limits[1].UsedPercent != 90 {
		t.Fatalf("windows: %+v", got)
	}

	f.write(".ollama/id_ed25519", "not read")
	app.answer(401, `{"error":"unauthorized"}`)
	r = ollamaReader(t, f.home, app, cloud, "OLLAMA_API_KEY=machine-key")
	if got := ollamaOf(t, r, true); got.LimitsState != terminalproto.AccountLimitsRead || app.count() != 1 {
		t.Fatalf("a signed-out app did not fall back to the key: %+v", got)
	}
}

func TestOllamaWithNeitherIsNoSignIn(t *testing.T) {
	f := newFixture(t)
	app, cloud := newProvider(t), newProvider(t)
	if got := ollamaOf(t, ollamaReader(t, f.home, app, cloud), true); got.State != terminalproto.AccountNone || app.count()+cloud.count() != 0 {
		t.Fatalf("%+v", got)
	}
}

// Only an app on this machine is asked: another machine's sign-in is its own.
func TestOllamaHostMustBeThisMachine(t *testing.T) {
	for host, want := range map[string]string{"": ollamaLocalURL, "127.0.0.1:9000": "http://127.0.0.1:9000", "http://localhost": "http://localhost:11434", "10.0.0.5:11434": "", "https://ollama.com": ""} {
		r := New(Options{Home: t.TempDir(), Env: []string{"OLLAMA_HOST=" + host}})
		if got := r.ollamaLocal(); got != want {
			t.Errorf("OLLAMA_HOST=%q: %q, want %q", host, got, want)
		}
	}
}
