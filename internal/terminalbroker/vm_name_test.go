package terminalbroker

import (
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/store/storetest"
)

// A notice about a session in a VM names the VM, as one about a machine names the machine.
func TestASessionsMachineNameIsItsVMs(t *testing.T) {
	st, err := storetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	uid, _ := st.DefaultOwner()
	host, _, err := st.EnrollSyncAgentVia(uid, "studio", "test", "", store.EnrolledByCode)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = st.CreateVMEnrolCode(uid, host.ID, "vm-1", "vm-code", time.Now().Add(time.Minute).UnixMilli(), 8); err != nil {
		t.Fatal(err)
	}
	_, vm, _, _, err := st.EnrolWithCode("vm-code", "guest", "test", "", "")
	if err != nil {
		t.Fatal(err)
	}
	b := New(st)
	t.Cleanup(b.Close)
	if got := b.machineName(uid, vm.ID); got != "vm-1.studio" {
		t.Errorf("the VM's session is said to run on %q", got)
	}
	if got := b.machineName(uid, host.ID); got != "studio" {
		t.Errorf("the host's session is said to run on %q", got)
	}
}
