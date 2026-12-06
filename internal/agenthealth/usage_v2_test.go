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
