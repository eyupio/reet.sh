package api

import (
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/store/storetest"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func size(total, free float64) terminalproto.CapacityReading {
	return terminalproto.CapacityReading{
		Total:     terminalproto.Reading{Value: &total},
		Available: terminalproto.Reading{Value: &free},
	}
}

func TestFilesystemPressureEpisodes(t *testing.T) {
	var monitor storageMonitor
	start := time.Unix(100000, 0)
	filesystem := terminalproto.FilesystemReading{ID: "abcdef0123456789", Projects: true, Bytes: size(100*gib, 9*gib)}
	send := func(after time.Duration, uid int64, fs terminalproto.FilesystemReading) []storageChange {
		return monitor.observe(uid, "machine", "host", []terminalproto.FilesystemReading{fs}, start.Add(after))
	}
	if got := send(0, 1, filesystem); len(got) != 1 || got[0].level != 1 {
		t.Fatalf("low: %+v", got)
	}
	if got := send(time.Minute, 1, filesystem); len(got) != 0 {
		t.Fatalf("repeat: %+v", got)
	}
	filesystem.Bytes = size(100*gib, 11*gib)
	if got := send(2*time.Minute, 1, filesystem); len(got) != 0 {
		t.Fatalf("should stay low: %+v", got)
	}
	filesystem.Bytes = size(100*gib, 30*gib)
	inodes := size(1000, 18)
	filesystem.Inodes = &inodes
	if got := send(3*time.Minute, 1, filesystem); len(got) != 1 || got[0].level != 2 {
		t.Fatalf("inode pressure: %+v", got)
	}
	if got := monitor.observe(1, "machine", "host", nil, start.Add(4*time.Minute)); len(got) != 0 {
		t.Fatalf("missing is not recovery: %+v", got)
	}
	if got := send(4*time.Minute, 2, filesystem); len(got) != 1 {
		t.Fatalf("second owner: %+v", got)
	}
	if got := send(2*time.Minute, 1, filesystem); len(got) != 0 {
		t.Fatalf("out of order: %+v", got)
	}
	inodes = size(1000, 200)
	if got := send(5*time.Minute, 1, filesystem); len(got) != 1 || got[0].level != 0 {
		t.Fatalf("recover: %+v", got)
	}
	if got := send(6*time.Minute, 1, filesystem); len(got) != 0 {
		t.Fatalf("repeat recovery: %+v", got)
	}
}

func TestFilesystemGrowthResetsAfterGap(t *testing.T) {
	var monitor storageMonitor
	start := time.Unix(100000, 0)
	fs := terminalproto.FilesystemReading{ID: "abcdef0123456789", Home: true, Bytes: size(100*gib, 50*gib)}
	for i := 0; i <= 15; i++ {
		fs.Bytes = size(100*gib, (50-float64(i))*gib)
		monitor.observe(1, "agent", "host", []terminalproto.FilesystemReading{fs}, start.Add(time.Duration(i)*time.Minute))
	}
	row := monitor.snapshot(1, "agent", "host", []terminalproto.FilesystemReading{fs})[0]
	if row.GrowthBytes == nil || *row.GrowthBytes != 15*gib || row.GrowthSince != start.UnixMilli() {
		t.Fatalf("growth: %+v", row)
	}
	monitor.observe(1, "agent", "host", []terminalproto.FilesystemReading{fs}, start.Add(25*time.Minute))
	row = monitor.snapshot(1, "agent", "host", []terminalproto.FilesystemReading{fs})[0]
	if row.GrowthBytes != nil {
		t.Fatalf("growth after gap: %+v", row)
	}
}

func TestFilesystemPressureAfterRestartDoesNotRepeat(t *testing.T) {
	now := time.Now()
	fs := terminalproto.FilesystemReading{ID: "abcdef0123456789", Home: true, Bytes: size(100*gib, 1*gib)}
	var m storageMonitor
	m.load = func(uid int64, agent, scope, disk string) int { return 2 }
	if got := m.observe(1, "agent", "host", []terminalproto.FilesystemReading{fs}, now); len(got) != 0 {
		t.Fatalf("repeat: %+v", got)
	}
	fs.Bytes = size(100*gib, 8*gib)
	m.observe(1, "agent", "host", []terminalproto.FilesystemReading{fs}, now.Add(time.Minute))
	if got := m.observe(1, "agent", "host", []terminalproto.FilesystemReading{{ID: fs.ID, Home: true, Bytes: size(100*gib, 1*gib)}}, now.Add(2*time.Minute)); len(got) != 0 {
		t.Fatalf("oscillation: %+v", got)
	}
	fs.Bytes = size(100*gib, 30*gib)
	if got := m.observe(1, "agent", "host", []terminalproto.FilesystemReading{fs}, now.Add(3*time.Minute)); len(got) != 1 || got[0].level != 0 {
		t.Fatalf("recovery: %+v", got)
	}
}

func TestFilesystemPressureFollowsCurrentMachinePause(t *testing.T) {
	st, err := storetest.Open(t)
	if err != nil {
		t.Fatal(err)
	}
	uid, err := st.DefaultOwner()
	if err != nil {
		t.Fatal(err)
	}
	agent, _, err := st.EnrollSyncAgent(uid, "laptop", "test")
	if err != nil {
		t.Fatal(err)
	}
	s := &server{st: st}
	now := time.Now()
	fs := terminalproto.FilesystemReading{ID: "abcdef0123456789", Home: true, Bytes: size(100*gib, 9*gib)}
	report := func() int {
		now = now.Add(time.Minute)
		s.observeFilesystems(uid, agent.ID, agent.Host, "host", []terminalproto.FilesystemReading{fs}, now)
		return st.LastFilesystemPressure(uid, agent.ID, "host", fs.ID)
	}
	control := func(action string) {
		t.Helper()
		if err := st.ControlSyncAgent(uid, agent.ID, action); err != nil {
			t.Fatal(err)
		}
	}
	control("pause")
	if got := report(); got != 0 {
		t.Fatalf("paused machine recorded a warning: %d", got)
	}
	control("resume")
	if got := report(); got != 1 {
		t.Fatalf("resumed machine did not record a warning: %d", got)
	}
	control("pause")
	fs.Bytes = size(100*gib, gib)
	if got := report(); got != 1 {
		t.Fatalf("paused machine escalated the warning: %d", got)
	}
	control("resume")
	if got := report(); got != 2 {
		t.Fatalf("resumed machine did not escalate the warning: %d", got)
	}
}
