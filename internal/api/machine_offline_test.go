package api

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/notify"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// tellsOwnStore gives a server its notifier as it is built: its storage monitor may read it from then on.
func tellsOwnStore(s *server) { s.notify = &notify.Service{Store: s.st} }

// operatorMachine enrols a machine that has reported terminal access on.
func operatorMachine(t *testing.T, s *server, uid int64, host string) (store.SyncAgent, store.RemoteAgentCapabilities) {
	t.Helper()
	agent, _, err := s.st.EnrollSyncAgent(uid, host, "1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	caps, err := s.st.BeginRemoteConnectionFor(uid, agent.ID, terminalbroker.ID(), terminalproto.Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "test", TerminalEnabled: true, TerminalControl: true, HealthEnabled: true, Readiness: terminalproto.Ready})
	if err != nil {
		t.Fatal(err)
	}
	return agent, caps
}

// A machine that had terminal access on and stays disconnected is reported to
// its owner once: not while it is back, paused or removed, not for a
// disconnection a later one replaced, and not twice within an hour.
func TestAMachineLeftOfflineIsReportedToItsOwnerOnce(t *testing.T) {
	t.Parallel()
	s, user, _ := factoryMCPFixture(t, tellsOwnStore)
	agent, caps := operatorMachine(t, s, user.ID, "build-box")
	told := func() int {
		t.Helper()
		rows, err := s.st.NotificationsFor(user.ID, false, 50)
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, row := range rows {
			if row.Kind == "machine_offline" && strings.Contains(row.Title, "build-box") {
				n++
			}
		}
		return n
	}
	at := time.Now()
	drop := func(at time.Time) { s.machineDisconnected(user.ID, agent.ID, at) }
	// Offline since before this controller started: no disconnection was seen.
	if s.machineStillOffline(user.ID, agent.ID, at, at.Add(machineOfflineAfter)) || told() != 0 {
		t.Fatal("a machine this controller never saw drop was reported")
	}
	drop(at)
	conn, err := s.healthHub.Connect(user.ID, agent.ID, caps.Generation, caps.InstanceID, caps.Capabilities, func(context.Context, terminalproto.Message) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	if s.machineStillOffline(user.ID, agent.ID, at, at.Add(machineOfflineAfter)) {
		t.Fatal("a machine that came back was reported")
	}
	conn.Close()
	if err := s.st.ControlSyncAgent(user.ID, agent.ID, "pause"); err != nil {
		t.Fatal(err)
	}
	if s.machineStillOffline(user.ID, agent.ID, at, at.Add(machineOfflineAfter)) {
		t.Fatal("a paused machine was reported")
	}
	if err := s.st.ControlSyncAgent(user.ID, agent.ID, "resume"); err != nil {
		t.Fatal(err)
	}
	if !s.machineStillOffline(user.ID, agent.ID, at, at.Add(machineOfflineAfter)) || told() != 1 {
		t.Fatalf("a machine left offline was not reported once: %d", told())
	}
	// It drops again twenty minutes later: the first wait is replaced, and the hour has not passed.
	again := at.Add(20 * time.Minute)
	drop(again)
	if s.machineStillOffline(user.ID, agent.ID, at, again.Add(machineOfflineAfter)) || s.machineStillOffline(user.ID, agent.ID, again, again.Add(machineOfflineAfter)) || told() != 1 {
		t.Fatalf("a machine that keeps dropping was reported again within the hour: %d", told())
	}
	later := at.Add(2 * time.Hour)
	drop(later)
	if !s.machineStillOffline(user.ID, agent.ID, later, later.Add(machineOfflineAfter)) || told() != 2 {
		t.Fatalf("a new disconnection after an hour was not reported: %d", told())
	}
	if err := s.st.ControlSyncAgent(user.ID, agent.ID, "revoke"); err != nil {
		t.Fatal(err)
	}
	gone := later.Add(2 * time.Hour)
	drop(gone)
	if s.machineStillOffline(user.ID, agent.ID, gone, gone.Add(machineOfflineAfter)) {
		t.Fatal("a removed machine was reported")
	}
}
