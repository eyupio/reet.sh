package scan

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/vmhost"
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

// handedGH replaces the hand-over and gives the GH_TOKEN each start was asked to hand.
func handedGH(t *testing.T) *[]string {
	t.Helper()
	old := vmServe
	t.Cleanup(func() { vmServe = old })
	var asked []string
	vmServe = func(_ context.Context, _ *vmhost.Host, _ string, values map[string]string, _ func() (vmhost.Enrolment, error)) (vmhost.Served, error) {
		asked = append(asked, values["GH_TOKEN"])
		return vmhost.Served{}, nil
	}
	return &asked
}

// A gh sign-in handed to VMs is read again at each start: one copied once goes stale when gh signs in again.
func TestAStartHandsTheGHSignInTheMachineHasNow(t *testing.T) {
	onLinux(t)
	config, _ := vmMachine(t)
	vmOK(t, config, "on")
	atTerminal(t, "gho_firstSignIn0123456789abcdefghij")
	typed(t, "yes\n")
	vmOK(t, config, "signin", "set", "GH_TOKEN")
	asked := handedGH(t)
	vmGHToken = func() string { return "gho_secondSignIn0123456789abcdefghi" }
	vmOK(t, config, "start", "a")
	vmGHToken = func() string { return "" } // gh signed out: the one kept is handed still
	vmOK(t, config, "start", "b")
	if want := []string{"gho_secondSignIn0123456789abcdefghi", "gho_secondSignIn0123456789abcdefghi"}; !slices.Equal(*asked, want) {
		t.Fatalf("handed %q, want %q", *asked, want)
	}
	if s := vmSettingsOf(t, config); !s.GHLogin || s.SignIns["GH_TOKEN"] != "gho_secondSignIn0123456789abcdefghi" {
		t.Fatalf("kept %v, from gh %v", s.SignIns["GH_TOKEN"] != "", s.GHLogin)
	}
	// Removed, it is no longer gh's to renew.
	vmOK(t, config, "signin", "remove", "GH_TOKEN")
	if vmSettingsOf(t, config).GHLogin {
		t.Fatal("still read from gh after it was removed")
	}
}

// A token given by hand, such as a fine-grained one for a single repository, is the owner's choice: gh's is not swapped in.
func TestAGivenGHTokenIsNeverReplacedByTheGHSignIn(t *testing.T) {
	onLinux(t)
	config, _ := vmMachine(t)
	vmOK(t, config, "on")
	typed(t, "ghp_givenFineGrained0123456789abcdef\n")
	vmOK(t, config, "signin", "set", "GH_TOKEN")
	asked := handedGH(t)
	old := vmGHToken
	vmGHToken = func() string { return "gho_machinesOwnSignInToken0123456789" } // gh signed in since
	t.Cleanup(func() { vmGHToken = old })
	vmOK(t, config, "start", "a")
	if len(*asked) != 1 || (*asked)[0] != "ghp_givenFineGrained0123456789abcdef" || vmSettingsOf(t, config).GHLogin {
		t.Fatalf("handed %q", *asked)
	}
}
