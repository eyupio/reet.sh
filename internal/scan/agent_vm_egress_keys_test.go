package scan

import (
	"strings"
	"sync"
	"testing"

	"github.com/eyupio/reet.sh/internal/vmegress"
)

// proxied is name's key as the proxy of a VM started now has it.
func proxied(t *testing.T, config, name string) vmegress.Key {
	t.Helper()
	c, err := loadAgentConfig(config)
	if err != nil {
		t.Fatal(err)
	}
	routes, err := c.VMs.parsedRoutes(name)
	if err != nil {
		t.Fatal(err)
	}
	return vmegress.Key{Name: name, Routes: routes}
}

// A key set again for another host is not the one a running VM's proxy may send to the old host.
func TestAKeySetAgainForAnotherHostStaysOutOfRunningVMs(t *testing.T) {
	config, _ := vmMachine(t)
	vmOK(t, config, "fence", "on")
	typed(t, "first-key-0123456789abcdef\n")
	vmOK(t, config, "signin", "set", "MY_KEY", "--to", "a.example.com")
	running := proxied(t, config, "MY_KEY")
	const said = "take the new value from their next request"
	typed(t, "second-key-0123456789abcdef\n")
	if out := vmOK(t, config, "signin", "set", "MY_KEY", "--to", "a.example.com"); !strings.Contains(out, said) {
		t.Errorf("the same host: %s", out)
	}
	if got := vmFreshKey()(config, running, ""); got != "second-key-0123456789abcdef" {
		t.Errorf("the same host: got %q", got)
	}
	typed(t, "third-key-0123456789abcdef\n")
	if out := vmOK(t, config, "signin", "set", "MY_KEY", "--to", "b.example.com"); strings.Contains(out, said) {
		t.Errorf("another host: %s", out)
	}
	if got := vmFreshKey()(config, running, ""); got != "" {
		t.Errorf("b's key was given for a: %q", got)
	}
}

// Requests refused together all get the token the first of them fetched.
func TestRequestsRefusedTogetherAllGetTheNewToken(t *testing.T) {
	config, _ := vmMachine(t)
	old := vmGHToken
	vmGHToken = func() string { return "gho_secondSignIn0123456789abcdefghi" }
	t.Cleanup(func() { vmGHToken = old })
	vmOK(t, config, "fence", "on")
	typed(t, "gho_firstSignIn0123456789abcdefghij\n")
	vmOK(t, config, "signin", "set", "GH_TOKEN")
	if err := editAgentConfig(config, func(c *agentConfig) error { c.VMs.GHLogin = true; return nil }); err != nil {
		t.Fatal(err)
	}
	k, fresh := proxied(t, config, "GH_TOKEN"), vmFreshKey()
	var all sync.WaitGroup
	for range 5 {
		all.Go(func() {
			if got := fresh(config, k, "gho_firstSignIn0123456789abcdefghij"); got != "gho_secondSignIn0123456789abcdefghi" {
				t.Errorf("got %q", got)
			}
		})
	}
	all.Wait()
}

func TestARunningVMsProxyReadsTheKeyTheMachineHasNow(t *testing.T) {
	config, _ := vmMachine(t)
	old := vmGHToken
	vmGHToken = func() string { return "gho_secondSignIn0123456789abcdefghi" }
	t.Cleanup(func() { vmGHToken = old })
	vmOK(t, config, "fence", "on")
	typed(t, "ghp_typed-0123456789abcdef\n")
	vmOK(t, config, "signin", "set", "GH_TOKEN")
	k, fresh := proxied(t, config, "GH_TOKEN"), vmFreshKey()
	if got := fresh(config, k, ""); got != "ghp_typed-0123456789abcdef" {
		t.Fatalf("got %q", got)
	}
	// Refused, gh is asked again only where the token is this machine's gh sign-in.
	if got := fresh(config, k, "ghp_typed-0123456789abcdef"); got != "ghp_typed-0123456789abcdef" {
		t.Fatalf("a typed token was replaced by gh's: %q", got)
	}
	if err := editAgentConfig(config, func(c *agentConfig) error { c.VMs.GHLogin = true; return nil }); err != nil {
		t.Fatal(err)
	}
	fresh = vmFreshKey()
	if got := fresh(config, k, "ghp_typed-0123456789abcdef"); got != "gho_secondSignIn0123456789abcdefghi" {
		t.Fatalf("gh signed in again, and the VM still has %q", got)
	}
	if got := fresh(config, proxied(t, config, "NONE"), ""); got != "" {
		t.Fatalf("a key that is not there is %q", got)
	}
	if err := editAgentConfig(config, func(c *agentConfig) error { c.VMs.Plain = map[string]bool{"GH_TOKEN": true}; return nil }); err != nil {
		t.Fatal(err)
	}
	if got := fresh(config, k, ""); got != "" {
		t.Fatalf("a value set to be handed plain was swapped in: %q", got)
	}
}
