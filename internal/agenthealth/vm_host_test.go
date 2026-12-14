package agenthealth

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func vmReport(missing ...string) *terminalproto.VMHost {
	return &terminalproto.VMHost{Missing: missing, MaxVMs: 2, CPUs: 2, MemoryMiB: 4096, DiskGiB: 20}
}

func TestAVMReportIsSentOnlyWhenNegotiated(t *testing.T) {
	report := vmReport("passt is not installed.")
	cfg := AgentConfig{InstanceID: testInstance(), VMHost: func() *terminalproto.VMHost { return report }}
	cfg.vmHostNow = readVMHost(cfg)
	if caps := capabilitiesFor(cfg, false, terminalproto.DisabledLocally); caps.VMHost != nil {
		t.Fatalf("sent to a controller that did not ask: %+v", caps.VMHost)
	}
	negotiateFeatures(&cfg, "launch-v1,"+terminalproto.VMHostFeature)
	caps := capabilitiesFor(cfg, false, terminalproto.DisabledLocally)
	if caps.VMHost == nil || caps.VMHost.Missing[0] != "passt is not installed." {
		t.Fatalf("not sent: %+v", caps.VMHost)
	}
	if err := caps.ValidateFor(terminalFeatures(cfg)); err != nil {
		t.Fatalf("the machine's own capabilities: %v", err)
	}
	// A report the protocol would refuse is left out; the rest is still sent.
	report.CPUs = 0
	if caps := capabilitiesFor(cfg, false, terminalproto.DisabledLocally); caps.VMHost != nil || caps.ValidateFor(terminalFeatures(cfg)) != nil {
		t.Fatalf("a report that is not valid: %+v", caps.VMHost)
	}
	cfg.VMHost = nil
	if readVMHost(cfg) != nil {
		t.Fatal("a machine with no reader has a report")
	}
}

func TestAChangedVMReportIsSentAgain(t *testing.T) {
	var now atomic.Pointer[terminalproto.VMHost]
	var reads atomic.Int64
	cfg := AgentConfig{
		InstanceID: testInstance(), ConsentInterval: 10 * time.Millisecond, vmHost: true,
		VMHost:  func() *terminalproto.VMHost { reads.Add(1); return now.Load() },
		Consent: func() (bool, terminalproto.Readiness, error) { return false, terminalproto.DisabledLocally, nil },
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sent := make(chan terminalproto.Message, 8)
	errs := make(chan error, 2)
	go consentControl(ctx, cfg, 3, false, terminalproto.DisabledLocally, func(_ context.Context, m terminalproto.Message) error { sent <- m; return nil }, errs)
	next := func() *terminalproto.VMHost {
		t.Helper()
		select {
		case m := <-sent:
			return m.Body.(terminalproto.Hello).Capabilities.VMHost
		case err := <-errs:
			t.Fatal(err)
		case <-time.After(2 * time.Second):
			t.Fatal("no hello")
		}
		return nil
	}
	now.Store(vmReport("passt is not installed."))
	if got := next(); got == nil || len(got.Missing) != 1 {
		t.Fatalf("VMs turned on: %+v", got)
	}
	// The same report read again, as another value, is not news.
	now.Store(vmReport("passt is not installed."))
	seen := reads.Load()
	for reads.Load() < seen+5 {
		time.Sleep(5 * time.Millisecond)
	}
	if len(sent) != 0 {
		t.Fatal("an unchanged report was sent again")
	}
	now.Store(vmReport())
	if got := next(); got == nil || len(got.Missing) != 0 {
		t.Fatalf("what was missing is there now: %+v", got)
	}
	now.Store(nil)
	if got := next(); got != nil {
		t.Fatalf("VMs turned off: %+v", got)
	}
}

// A report that would not be sent (the controller did not ask, or the
// protocol would refuse it) is not news, however often it changes.
func TestAVMReportThatIsNotSentIsNotNews(t *testing.T) {
	for name, negotiated := range map[string]bool{"a controller that did not ask": false, "a report the protocol refuses": true} {
		t.Run(name, func(t *testing.T) {
			var now atomic.Pointer[terminalproto.VMHost]
			var reads atomic.Int64
			cfg := AgentConfig{
				InstanceID: testInstance(), ConsentInterval: 10 * time.Millisecond, vmHost: negotiated,
				VMHost:  func() *terminalproto.VMHost { reads.Add(1); return now.Load() },
				Consent: func() (bool, terminalproto.Readiness, error) { return false, terminalproto.DisabledLocally, nil },
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			sent := make(chan terminalproto.Message, 8)
			go consentControl(ctx, cfg, 3, false, terminalproto.DisabledLocally, func(_ context.Context, m terminalproto.Message) error { sent <- m; return nil }, make(chan error, 2))
			for _, reason := range []string{"passt is not installed.", "qemu-img is not installed."} {
				report := vmReport(reason)
				if negotiated {
					report.MaxVMs = 0 // out of the protocol's bounds
				}
				now.Store(report)
				seen := reads.Load()
				for reads.Load() < seen+5 {
					time.Sleep(5 * time.Millisecond)
				}
			}
			if len(sent) != 0 {
				t.Fatalf("%d hellos were sent for a report that is not sent", len(sent))
			}
		})
	}
}
