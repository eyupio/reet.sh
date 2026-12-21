package scan

import "testing"

func TestARunningVMsProxyReadsTheKeyTheMachineHasNow(t *testing.T) {
	config, _ := vmMachine(t)
	old := vmGHToken
	vmGHToken = func() string { return "gho_secondSignIn0123456789abcdefghi" }
	t.Cleanup(func() { vmGHToken = old })
	vmOK(t, config, "fence", "on")
	typed(t, "ghp_typed-0123456789abcdef\n")
	vmOK(t, config, "signin", "set", "GH_TOKEN")
	fresh := vmFreshKey()
	if got := fresh(config, "GH_TOKEN", ""); got != "ghp_typed-0123456789abcdef" {
		t.Fatalf("got %q", got)
	}
	// Refused, gh is asked again only where the token is this machine's gh sign-in.
	if got := fresh(config, "GH_TOKEN", "ghp_typed-0123456789abcdef"); got != "ghp_typed-0123456789abcdef" {
		t.Fatalf("a typed token was replaced by gh's: %q", got)
	}
	if err := editAgentConfig(config, func(c *agentConfig) error { c.VMs.GHLogin = true; return nil }); err != nil {
		t.Fatal(err)
	}
	fresh = vmFreshKey()
	if got := fresh(config, "GH_TOKEN", "ghp_typed-0123456789abcdef"); got != "gho_secondSignIn0123456789abcdefghi" {
		t.Fatalf("gh signed in again, and the VM still has %q", got)
	}
	if got := fresh(config, "NONE", ""); got != "" {
		t.Fatalf("a key that is not there is %q", got)
	}
	if err := editAgentConfig(config, func(c *agentConfig) error { c.VMs.Plain = map[string]bool{"GH_TOKEN": true}; return nil }); err != nil {
		t.Fatal(err)
	}
	if got := fresh(config, "GH_TOKEN", ""); got != "" {
		t.Fatalf("a value set to be handed plain was swapped in: %q", got)
	}
}
