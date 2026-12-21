package scan

import (
	"strings"
	"testing"
)

// atTerminal makes the sign-in commands run as if typed at a terminal, with gh signed in with token ("" for not).
func atTerminal(t *testing.T, token string) {
	t.Helper()
	oldTerminal, oldToken := vmAtTerminal, vmGHToken
	vmAtTerminal = func() bool { return true }
	vmGHToken = func() string { return token }
	t.Cleanup(func() { vmAtTerminal, vmGHToken = oldTerminal, oldToken })
}

func TestSettingGHTokenAtATerminalOffersTheMachinesGHSignIn(t *testing.T) {
	config, _ := vmMachine(t)
	atTerminal(t, "gho_machinesOwnSignInToken0123456789")
	typed(t, "yes\n")
	out := vmOK(t, config, "signin", "set", "GH_TOKEN")
	if !strings.Contains(out, "This machine's gh is signed in to GitHub. Hand each VM its token?") ||
		!strings.Contains(out, "Each VM started from now on is handed GH_TOKEN.") {
		t.Fatalf("said %q", out)
	}
	if strings.Contains(out, "gho_machinesOwnSignInToken") {
		t.Fatal("the token was shown")
	}
	if got := vmSettingsOf(t, config).SignIns["GH_TOKEN"]; got != "gho_machinesOwnSignInToken0123456789" {
		t.Fatalf("kept %q", got)
	}
}

func TestAPipedGHTokenIsTakenAsItIs(t *testing.T) {
	config, _ := vmMachine(t)
	old := vmGHToken
	vmGHToken = func() string { t.Fatal("gh was asked for a piped value"); return "" }
	t.Cleanup(func() { vmGHToken = old })
	typed(t, "ghp_pipedInValue0123456789abcdef\n")
	if out := vmOK(t, config, "signin", "set", "GH_TOKEN"); strings.Contains(out, "gh is signed in") {
		t.Fatalf("said %q", out)
	}
	if got := vmSettingsOf(t, config).SignIns["GH_TOKEN"]; got != "ghp_pipedInValue0123456789abcdef" {
		t.Fatalf("kept %q", got)
	}
}
