package api

import (
	"fmt"
	"time"

	"github.com/eyupio/reet.sh/internal/mail"
	"github.com/eyupio/reet.sh/internal/notify"
)

// machineOfflineAfter is how long a machine stays disconnected before its owner is told.
const machineOfflineAfter = 10 * time.Minute

type machineOffline struct{ at, told time.Time }

// machineDisconnected notes that a machine's connection to this controller
// ended at `at`, and looks again after machineOfflineAfter. Only a disconnection this
// controller saw starts the wait, so a machine that was already offline when
// the controller started is not reported until it has connected again.
func (s *server) machineDisconnected(uid int64, agentID string, at time.Time) {
	s.offlineMu.Lock()
	if s.offline == nil {
		s.offline = map[string]machineOffline{}
	}
	key := fmt.Sprintf("%d/%s", uid, agentID)
	state := s.offline[key]
	state.at = at
	s.offline[key] = state
	s.offlineMu.Unlock()
	time.AfterFunc(machineOfflineAfter, func() { s.machineStillOffline(uid, agentID, at, time.Now()) })
}

// machineStillOffline tells a machine's owner that it dropped at `at` and has
// not come back, and reports whether it did. Nobody is told about a machine
// that is connected again, was removed or paused, or had terminal access off;
// about a disconnection a later one has replaced; or twice within an hour.
func (s *server) machineStillOffline(uid int64, agentID string, at, now time.Time) bool {
	select {
	case <-s.stop:
		return false
	default:
	}
	if status, ok := s.healthHub.Status(uid, agentID); ok && status.Connected {
		return false
	}
	agents, err := s.st.SyncAgentsFor(uid)
	if err != nil {
		return false
	}
	host := ""
	for _, a := range agents {
		if a.ID == agentID && !a.Paused {
			host = a.Host
		}
	}
	caps, err := s.st.RemoteCapabilitiesFor(uid, agentID)
	u, ok, uerr := s.st.UserByID(uid)
	if host == "" || err != nil || !caps.Capabilities.TerminalEnabled || uerr != nil || !ok || u.DisabledAt != 0 {
		return false
	}
	key := fmt.Sprintf("%d/%s", uid, agentID)
	s.offlineMu.Lock()
	state := s.offline[key]
	tell := state.at.Equal(at) && (state.told.IsZero() || now.Sub(state.told) >= time.Hour)
	if tell {
		state.told = now
		s.offline[key] = state
	}
	s.offlineMu.Unlock()
	if !tell {
		return false
	}
	s.emit(notify.Event{
		Type: "machine_offline", Key: fmt.Sprintf("machine-offline:%s:%d", agentID, at.UnixMilli()),
		Title: "Machine offline: " + host, Body: host + " has been disconnected for more than ten minutes.",
		Link: "/machines", Tone: "warning", Data: mail.Data{Machine: host, When: at, Minutes: int(machineOfflineAfter / time.Minute)},
		To: []notify.Recipient{{UserID: u.ID, Email: u.Email, Name: u.Name, Role: u.Role}},
	})
	return true
}
