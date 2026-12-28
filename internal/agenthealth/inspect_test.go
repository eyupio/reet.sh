package agenthealth

import (
	"github.com/eyupio/reet.sh/internal/terminalproto"
	"testing"
)

func TestSessionInspectionOnlyAdvertisedAfterNegotiationAndConsent(t *testing.T) {
	cfg := AgentConfig{TerminalSession: testTerminalFactory}
	negotiateFeatures(&cfg, "")
	if capabilitiesFor(cfg, true, terminalproto.Ready).Inspect || terminalproto.SupportsInspect(terminalFeatures(cfg)) {
		t.Fatal("inspection leaked to old controller")
	}
	negotiateFeatures(&cfg, terminalproto.InspectFeature)
	caps := capabilitiesFor(cfg, true, terminalproto.Ready)
	if !caps.Inspect || !terminalproto.SupportsInspect(terminalFeatures(cfg)) || caps.Validate() != nil {
		t.Fatal("inspection was not negotiated", caps)
	}
	if capabilitiesFor(cfg, false, terminalproto.DisabledLocally).Inspect {
		t.Fatal("inspection exposed without local consent")
	}
}

// Naming required checks is claimed only where the controller offered it and
// inspection itself was agreed, so an older controller never sees the field.
func TestRequiredChecksAreClaimedOnlyWithInspection(t *testing.T) {
	both := terminalproto.InspectFeature + "," + terminalproto.InspectRequiredFeature
	for _, tc := range []struct {
		advertised string
		want       bool
	}{{"", false}, {terminalproto.InspectFeature, false}, {terminalproto.InspectRequiredFeature, false}, {both, true}} {
		cfg := AgentConfig{TerminalSession: testTerminalFactory}
		negotiateFeatures(&cfg, tc.advertised)
		caps := capabilitiesFor(cfg, true, terminalproto.Ready)
		if caps.InspectRequired != tc.want || terminalproto.SupportsInspectRequired(terminalFeatures(cfg)) != tc.want {
			t.Fatalf("%q: claimed %v, served %q", tc.advertised, caps.InspectRequired, terminalFeatures(cfg))
		}
		if err := caps.ValidateFor(terminalFeatures(cfg)); err != nil {
			t.Fatal(tc.advertised, err)
		}
		if capabilitiesFor(cfg, false, terminalproto.DisabledLocally).InspectRequired {
			t.Fatal("claimed without local consent")
		}
	}
}

// As with required checks: following a session is claimed only where it was offered with inspection.
func TestFollowingASessionIsClaimedOnlyWithInspection(t *testing.T) {
	both := terminalproto.InspectFeature + "," + terminalproto.InspectFollowFeature
	for advertised, want := range map[string]bool{"": false, terminalproto.InspectFeature: false, terminalproto.InspectFollowFeature: false, both: true} {
		cfg := AgentConfig{TerminalSession: testTerminalFactory}
		negotiateFeatures(&cfg, advertised)
		caps := capabilitiesFor(cfg, true, terminalproto.Ready)
		if caps.InspectFollow != want || terminalproto.SupportsInspectFollow(terminalFeatures(cfg)) != want {
			t.Fatalf("%q: claimed %v, served %q", advertised, caps.InspectFollow, terminalFeatures(cfg))
		}
		if err := caps.ValidateFor(terminalFeatures(cfg)); err != nil {
			t.Fatal(advertised, err)
		}
	}
}
