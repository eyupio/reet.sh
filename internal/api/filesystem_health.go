package api

import (
	"fmt"
	"log"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/eyupio/reet.sh/internal/agenthealth"
	"github.com/eyupio/reet.sh/internal/notify"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func (s *server) filesystemTargets(uid int64, id, host string) []terminalproto.FilesystemTarget {
	targets, _ := s.st.FilesystemTargetsFor(uid, id, host)
	return targets
}

type filesystemStatus struct {
	terminalproto.FilesystemReading
	Pressure    string   `json:"pressure"`
	GrowthBytes *float64 `json:"growthBytes,omitempty"`
	GrowthSince int64    `json:"growthSince,omitempty"`
}
type storageKey struct {
	owner            int64
	agent, scope, id string
}
type storageState struct {
	peak                         int
	level                        int
	last, baselineAt, previousAt time.Time
	total, baseline, previous    float64
}
type controllerStorage struct {
	At          int64              `json:"at"`
	Scope       string             `json:"scope"`
	Filesystems []filesystemStatus `json:"filesystems"`
}
type storageMonitor struct {
	mu         sync.Mutex
	disks      map[storageKey]storageState
	controller *controllerStorage
	swept      time.Time
	load       func(int64, string, string, string) int
}

func (m *storageMonitor) controllerSnapshot() *controllerStorage {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.controller // immutable after publication
}

const (
	gib          = float64(1 << 30)
	mib          = float64(1 << 20)
	growthWindow = 15 * time.Minute
)

func capacityLevel(c terminalproto.CapacityReading, floorWarn, floorCritical, minTotal float64, held int) int {
	if c.Total.Value == nil || c.Available.Value == nil || *c.Total.Value <= 0 {
		return -1
	}
	total, free := *c.Total.Value, *c.Available.Value
	ratio := free / total
	critical, warning := .02, .10
	if held == 2 {
		critical = .03
		floorCritical *= 1.25
	}
	if held >= 1 {
		warning = .12
		floorWarn *= 1.25
	}
	switch {
	case ratio <= critical || total >= minTotal && free <= floorCritical:
		return 2
	case ratio <= warning || total >= minTotal && free <= floorWarn:
		return 1
	default:
		return 0
	}
}
func pressure(fs terminalproto.FilesystemReading, held int) int {
	level := capacityLevel(fs.Bytes, 2*gib, 512*mib, 4*gib, held)
	if fs.Inodes != nil {
		level = max(level, capacityLevel(*fs.Inodes, 0, 0, 1, held))
	}
	return level
}
func statusRow(fs terminalproto.FilesystemReading, state storageState) filesystemStatus {
	row := filesystemStatus{FilesystemReading: fs, Pressure: "unknown"}
	if level := pressure(fs, state.level); level >= 0 {
		row.Pressure = [...]string{"normal", "low", "critical"}[level]
	}
	if fs.Bytes.Available.Value != nil && fs.Bytes.Total.Value != nil && *fs.Bytes.Total.Value == state.total && !state.previousAt.IsZero() {
		change := state.previous - *fs.Bytes.Available.Value
		row.GrowthBytes = &change
		row.GrowthSince = state.previousAt.UnixMilli()
	}
	return row
}

type storageChange struct {
	row   filesystemStatus
	level int
}

func (m *storageMonitor) observe(uid int64, agent, scope string, rows []terminalproto.FilesystemReading, at time.Time) []storageChange {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.disks == nil {
		m.disks = make(map[storageKey]storageState)
	}
	if at.Sub(m.swept) >= time.Hour {
		for key, state := range m.disks {
			if at.Sub(state.last) > 24*time.Hour {
				delete(m.disks, key)
			}
		}
		m.swept = at
	}
	var out []storageChange
	for _, fs := range rows {
		key := storageKey{uid, agent, scope, fs.ID}
		state, known := m.disks[key]
		if !known && m.load != nil {
			state.level = m.load(uid, agent, scope, fs.ID)
			state.peak = state.level
		}
		if !at.After(state.last) {
			continue
		}
		next := pressure(fs, state.level)
		if next < 0 {
			continue
		} // missing data is not a recovery
		old := state.peak
		if fs.Bytes.Available.Value != nil && fs.Bytes.Total.Value != nil {
			free, total := *fs.Bytes.Available.Value, *fs.Bytes.Total.Value
			switch {
			case state.total != total || state.last.IsZero() || at.Sub(state.last) > 2*time.Minute:
				state.total, state.baseline, state.baselineAt = total, free, at
				state.previousAt = time.Time{}
			case at.Sub(state.baselineAt) >= growthWindow:
				state.previous, state.previousAt = state.baseline, state.baselineAt
				state.baseline, state.baselineAt = free, at
			}
		}
		state.last, state.level = at, next
		if next > old || next == 0 && old > 0 {
			state.peak = next
			out = append(out, storageChange{statusRow(fs, state), next})
		}
		m.disks[key] = state
	}
	return out
}

func (m *storageMonitor) snapshot(uid int64, agent, scope string, reports []terminalproto.FilesystemReading) []filesystemStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	var rows []filesystemStatus
	for _, fs := range reports {
		rows = append(rows, statusRow(fs, m.disks[storageKey{uid, agent, scope, fs.ID}]))
	}
	return rows
}

func (s *server) observeFilesystems(uid int64, agent, host, scope string, rows []terminalproto.FilesystemReading, now time.Time) {
	// The private connection stays open when the owner pauses or resumes
	// this machine. The handshake's copy of the pause state is not current.
	if !s.st.MachineReportsDiskPressure(uid, agent) {
		return
	}
	changes := s.storage.observe(uid, agent, scope, rows, now)
	s.keepStorageEdges(uid, agent, scope, changes, now)
	if len(changes) == 0 || s.notify == nil {
		return
	}
	u, ok, err := s.st.UserByID(uid)
	if err != nil || !ok || u.DisabledAt != 0 {
		return
	}
	s.tellStorage(changes, agent, host, scope, now, []notify.Recipient{{UserID: u.ID, Role: u.Role}})
}

func (s *server) tellStorage(changes []storageChange, agent, host, scope string, now time.Time, to []notify.Recipient) {
	if len(to) == 0 {
		return
	}
	for _, c := range changes {
		var roles []string
		if c.row.Home {
			roles = append(roles, "Home")
		}
		if c.row.Data {
			roles = append(roles, "Reet data")
		}
		if c.row.Projects {
			roles = append(roles, "Projects")
		}
		if c.row.Worktrees {
			roles = append(roles, "Worktrees")
		}
		title, tone := "Disk space low", "warning"
		switch c.level {
		case 2:
			title = "Disk space critical"
		case 0:
			title, tone = "Disk space recovered", ""
		}
		// Only safe, fixed vocabulary enters the notice; the Machines view shows
		// the owner the path and which capacity caused the warning.
		body := strings.Join(roles, " · ")
		if scope == "container" {
			body += " · Container view"
		}
		if a := c.row.Bytes.Available.Value; a != nil {
			body += fmt.Sprintf(" · %.1f GiB free", *a/gib)
		}
		if i := c.row.Inodes; i != nil && i.Total.Value != nil && i.Available.Value != nil && *i.Total.Value > 0 && *i.Available.Value / *i.Total.Value <= .12 {
			body += fmt.Sprintf(" · %.0f inodes free", *i.Available.Value)
		}
		link := "/machines"
		if agent != "controller" {
			link += "?machine=" + url.QueryEscape(host)
		}
		s.emit(notify.Event{Type: "machine_disk_pressure", Key: fmt.Sprintf("disk:%s:%s:%s:%d:%d", agent, scope, c.row.ID, c.level, now.UnixMilli()), Title: title + ": " + host, Body: body, Link: link, Tone: tone, To: to})
	}
}

func (s *server) monitorControllerStorage() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	path, err := filepath.Abs(s.st.Path())
	if err != nil {
		return
	}
	for {
		if s.ctx.Err() != nil {
			return
		}
		// One bounded worker: a stalled stat call can never spin or hold up
		// the HTTP health route or the private machine link.
		result := make(chan []terminalproto.FilesystemReading, 1)
		go func() { result <- agenthealth.LocalFilesystems(s.ctx, "", path, nil) }()
		var rows []terminalproto.FilesystemReading
		select {
		case <-s.ctx.Done():
			return
		case rows = <-result:
		}
		now, scope := time.Now(), agenthealth.LocalFilesystemScope()
		if len(rows) != 0 {
			changes := s.storage.observe(0, "controller", scope, rows, now)
			s.keepStorageEdges(0, "controller", scope, changes, now)
			snapshot := &controllerStorage{At: now.UnixMilli(), Scope: scope, Filesystems: s.storage.snapshot(0, "controller", scope, rows)}
			s.storage.mu.Lock()
			s.storage.controller = snapshot
			s.storage.mu.Unlock()
			if len(changes) > 0 && s.notify != nil {
				users, _ := s.st.ListUsers()
				var to []notify.Recipient
				for _, u := range users {
					if u.DisabledAt == 0 && (u.Role == "owner" || u.Role == "admin") {
						to = append(to, notify.Recipient{UserID: u.ID, Role: u.Role})
					}
				}
				s.tellStorage(changes, "controller", "Reet controller", scope, now, to)
			}
		}
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *server) keepStorageEdges(uid int64, agent, scope string, changes []storageChange, now time.Time) {
	for _, change := range changes {
		if err := s.st.ObserveFilesystemPressure(uid, agent, scope, change.row.ID, change.level, now); err != nil {
			log.Printf("disk pressure: could not save transition: %v", err)
		}
	}
}
