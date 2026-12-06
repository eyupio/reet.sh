package store

import (
	"errors"
	"testing"
)

// Two installed agents cannot be merged: the refusal is one callers can
// recognise, and nothing moves.
func TestMergingTwoEnrolledMachinesIsRefused(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	for _, host := range []string{"laptop", "desktop"} {
		if _, _, err := s.EnrollSyncAgent(uid, host, "test"); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.MergeMachinesFor(uid, "laptop", "desktop"); !errors.Is(err, ErrMergeTwoAgents) {
		t.Fatalf("merge of two enrolments: %v", err)
	}
	if agents, _ := s.SyncAgentsFor(uid); len(agents) != 2 || agents[0].Host != "desktop" || agents[1].Host != "laptop" {
		t.Fatalf("a refused merge renamed a machine: %+v", agents)
	}
}

// A rename changes the machine's host and nothing a job holds (jobs hold the
// agent id), so it neither waits for a running update nor cancels a queued one.
func TestRenamingAMachineLeavesItsUpdateJobsAlone(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	a, _, err := s.EnrollSyncAgent(uid, "laptop", "v1.2.0")
	if err != nil {
		t.Fatal(err)
	}
	other, _, err := s.EnrollSyncAgent(uid, "desktop", "v1.2.0")
	if err != nil {
		t.Fatal(err)
	}
	running, err := s.QueueAgentUpdate(uid, a.ID, "latest")
	if err != nil {
		t.Fatal(err)
	}
	if claimed, err := s.ClaimSyncJob(uid, a); err != nil || claimed == nil || claimed.ID != running.ID {
		t.Fatalf("claim: %+v %v", claimed, err)
	}
	queued, err := s.QueueAgentUpdate(uid, other.ID, "latest")
	if err != nil {
		t.Fatal(err)
	}
	if err = s.MergeMachinesFor(uid, "laptop", "work-laptop"); err != nil {
		t.Fatalf("rename while an update runs: %v", err)
	}
	if err = s.MergeMachinesFor(uid, "desktop", "work-desktop"); err != nil {
		t.Fatalf("rename while an update is queued: %v", err)
	}
	status := map[string]string{}
	jobs, _ := s.SyncJobsFor(uid)
	for _, j := range jobs {
		status[j.ID] = j.Status
	}
	if status[running.ID] != "running" || status[queued.ID] != "queued" {
		t.Fatalf("a rename changed the jobs: %v", status)
	}
	if err = s.FinishSyncJob(uid, a.ID, running.ID, "succeeded", "Updated."); err != nil {
		t.Fatalf("the renamed machine could not report its update: %v", err)
	}
}

// A reconcile reaches its machine through an alias. When another machine shares
// the hostname, the alias belongs to the first one and must not rename it.
func TestReconcileThroughAnAliasCannotRenameAnEnrolledMachine(t *testing.T) {
	s := newStore(t)
	uid, _ := s.DefaultOwner()
	_, _, _ = s.EnrollSyncAgent(uid, "A", "test")
	_ = s.MergeMachinesFor(uid, "ubuntu", "A")    // machine A: reet scan --env A --reconcile, OS hostname ubuntu
	err := s.MergeMachinesFor(uid, "ubuntu", "B") // machine B has the same OS hostname
	agents, _ := s.SyncAgentsFor(uid)
	var refused MergeRefused
	if !errors.As(err, &refused) || agents[0].Host != "A" || string(refused) != "ubuntu is another name for A, an enrolled machine, so nothing was renamed. To report this machine as B, run the scan without --reconcile. To rename A, use Machines." {
		t.Fatalf("second machine's reconcile: err=%v, enrolment is now %q", err, agents[0].Host)
	}
	if err := s.MergeMachinesFor(uid, "ubuntu", "A"); err != nil {
		t.Fatalf("the machine's own reconcile, run again: %v", err)
	}
	if err := s.MergeMachinesFor(uid, "A", "Studio"); err != nil {
		t.Fatalf("a rename by its own name: %v", err)
	}
}
