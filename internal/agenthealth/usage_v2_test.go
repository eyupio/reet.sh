package agenthealth

import (
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// acp-usage-v2 reaches the chat dispatcher only when the controller advertised it, as every negotiated feature does.
func TestUsageV2FollowsTheControllerAdvertisement(t *testing.T) {
	for advertised, want := range map[string]bool{
		terminalproto.ACPUsageFeature + "," + terminalproto.ACPUsageV2Feature: true,
		terminalproto.ACPUsageFeature:                                         false,
		"":                                                                    false,
	} {
		cfg := AgentConfig{}
		negotiateFeatures(&cfg, advertised)
		if got := terminalproto.ParseFeatures(terminalFeatures(cfg)).Has(terminalproto.ACPUsageV2Feature); got != want {
			t.Errorf("advertised %q: passed on = %v, want %v", advertised, got, want)
		}
	}
}

// A machine claims that it reports usage only on a connection that negotiated acp-usage-v1 and v2 with chats, and the claim
// passes the same check the controller makes of it.
func TestMachineClaimsUsageOnlyWhenTheControllerTakesIt(t *testing.T) {
	cfg := AgentConfig{TerminalSession: testTerminalFactory, LaunchTools: func() []string { return []string{"opencode"} }}
	base := terminalproto.LaunchFeature + "," + terminalproto.ACPFeature + "," + terminalproto.ACPUsageFeature
	negotiateFeatures(&cfg, base)
	if capabilitiesFor(cfg, true, terminalproto.Ready).ACPUsage {
		t.Fatal("usage claimed to an older controller")
	}
	// Without acp-usage-v1 the dispatcher reports no usage, so v2 alone is no reason to claim it.
	negotiateFeatures(&cfg, terminalproto.LaunchFeature+","+terminalproto.ACPFeature+","+terminalproto.ACPUsageV2Feature)
	if capabilitiesFor(cfg, true, terminalproto.Ready).ACPUsage {
		t.Fatal("usage claimed without acp-usage-v1")
	}
	negotiateFeatures(&cfg, base+","+terminalproto.ACPUsageV2Feature)
	c := capabilitiesFor(cfg, true, terminalproto.Ready)
	if !c.ACPUsage || c.ValidateFor(terminalFeatures(cfg)) != nil {
		t.Fatal("negotiated usage missing", c)
	}
	if capabilitiesFor(cfg, false, terminalproto.Ready).ACPUsage {
		t.Fatal("usage claimed without chats")
	}
	negotiateFeatures(&cfg, base)
	if capabilitiesFor(cfg, true, terminalproto.Ready).ACPUsage {
		t.Fatal("usage claim survived reconnect to an older controller")
	}
}
