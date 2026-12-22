package agentaccounts

import "testing"

func TestOpenCodeKeyIsTheAPIKeyItUses(t *testing.T) {
	key := func(home string, name string, env ...string) string {
		for _, p := range OpenCodeProviders {
			if p.Key == name {
				return New(Options{Home: home, Env: env}).OpenCodeKey(p)
			}
		}
		t.Fatalf("no provider reads %s", name)
		return ""
	}
	f := newFixture(t)
	f.write(".local/share/opencode/auth.json", `{"ollama-cloud":{"type":"api","key":"file-key"},"xai":{"type":"oauth","access":"a-login"},
		"opencode":{"type":"api","key":"own","metadata":{"server":"https://console.example.com"}}}`)
	for _, tc := range []struct{ name, env, want string }{
		{"OLLAMA_API_KEY", "OLLAMA_API_KEY=env-key", "file-key"}, // its own sign-in comes before the environment
		{"GROQ_API_KEY", "GROQ_API_KEY=env-key", "env-key"},
		{"GROQ_API_KEY", "", ""},
		{"GOOGLE_GENERATIVE_AI_API_KEY", "GEMINI_API_KEY=env-key", "env-key"}, // another name it reads the same key from
		{"XAI_API_KEY", "", ""},                                               // a browser sign-in is no key
		{"OPENCODE_API_KEY", "", ""},                                          // nor is one for a server of the person's own
	} {
		if got := key(f.home, tc.name, tc.env); got != tc.want {
			t.Errorf("%s with %q: %q, want %q", tc.name, tc.env, got, tc.want)
		}
	}
}
