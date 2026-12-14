package api

import (
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// What a machine reports about hosting VMs is stored with its capabilities
// and served with them, with no route of its own.
func TestAMachinesVMReportIsServedWithItsCapabilities(t *testing.T) {
	f := launchAPIFixture(t, chatCaps())
	rec, _ := f.st.RemoteCapabilitiesRawFor(f.uid, f.agent.ID)
	caps := rec.Capabilities
	caps.VMHost = &terminalproto.VMHost{Missing: []string{"passt is not installed."}, TemplateAt: 1795000000, MaxVMs: 2, CPUs: 2, MemoryMiB: 4096, DiskGiB: 20, SignIns: []string{"GH_TOKEN"}}
	if err := f.st.UpdateRemoteCapabilitiesFor(f.uid, f.agent.ID, rec.InstanceID, rec.Generation, caps); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/v2/machines/health", "/api/v2/terminal/machines"} {
		_, _, raw := f.do(t, f.cookie, "GET", path, nil)
		for _, want := range []string{`"vmHost":{`, `"missing":["passt is not installed."]`, `"templateAt":1795000000`, `"signIns":["GH_TOKEN"]`} {
			if !strings.Contains(raw, want) {
				t.Fatalf("%s has no %s: %s", path, want, raw)
			}
		}
	}
	if !terminalproto.SupportsVMHost(privateControlFeatures) {
		t.Fatalf("the controller does not advertise %s: %s", terminalproto.VMHostFeature, privateControlFeatures)
	}
}
