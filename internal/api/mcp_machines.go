package api

import (
	"errors"
	"math"
	"time"
)

// mcpListMachines is reet_list_machines: one row per machine enrolled to the
// account, from what the Machines page reads: the enrolment, the capabilities
// the machine last reported and the health hub (GET /api/v2/machines/health).
// It asks no machine anything, and carries no path and no session text.
func (s *server) mcpListMachines(access mcpAccess, args map[string]any) (map[string]any, error) {
	uid := access.User.ID
	agents, err := s.st.SyncAgentsFor(uid)
	if err != nil {
		return nil, errors.New("could not read machines")
	}
	now := time.Now().UnixMilli()
	// Sessions not yet closed, by machine, from the read the Sessions page lists from, which gives a read-only account none.
	// shortcut: that read holds 100 sessions, open ones first; count in SQL if an account ever keeps more open.
	live := map[string]int{}
	if sessions, err := s.st.TerminalSessionsFor(uid); err == nil {
		for _, t := range sessions {
			if t.State.ReservesQuota() {
				live[t.AgentID]++
			}
		}
	}
	tenth := func(v float64) float64 { return math.Round(v*10) / 10 }
	items := []any{}
	for _, a := range agents {
		row := map[string]any{"id": a.ID, "name": a.Host, "online": false, "locked": false, "paused": a.Paused, "terminal_access": false,
			"version": a.Version, "commit": a.Commit, "last_seen": a.LastSeen, "live_sessions": live[a.ID]}
		if caps, err := s.st.RemoteCapabilitiesFor(uid, a.ID); err == nil {
			row["locked"] = caps.Capabilities.Locked
			row["terminal_access"] = s.terminalEnabled() && caps.Capabilities.TerminalEnabled
		}
		if s.healthHub != nil {
			if status, ok := s.healthHub.Status(uid, a.ID); ok {
				row["online"] = status.Connected
				if r := status.Report; r != nil {
					health := map[string]any{"fresh": status.ReportFresh, "age_ms": now - status.ReportAt, "scope": r.Scope}
					if v := r.CPUPercent.Value; v != nil {
						health["cpu_percent"] = tenth(*v)
					}
					if total, free := r.Memory.Total.Value, r.Memory.Available.Value; total != nil && free != nil && *total > 0 {
						health["memory_used_percent"] = tenth((*total - *free) / *total * 100)
					}
					if v := r.Disk.Available.Value; v != nil {
						health["disk_free_bytes"] = int64(*v)
					}
					if v := r.HostUptimeSeconds.Value; v != nil {
						health["uptime_seconds"] = int64(*v)
					}
					row["health"] = health
				}
			}
		}
		items = append(items, row)
	}
	return mcpPage(items, args, map[string]any{"read_at": now})
}
