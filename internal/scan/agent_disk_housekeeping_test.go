package scan

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func housekeepingFixture(t *testing.T) (path, dir string, c agentConfig, now time.Time) {
	t.Helper()
	if !diskHousekeepingSupported() {
		t.Skip("requires Linux x64")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	hostname, _ := os.Hostname()
	path = filepath.Join(home, "agent.json")
	c = agentConfig{Server: "https://example.test", Host: "workshop", Hostname: hostname, Home: home, ID: "agent-owned-0123456789", Secret: "test-secret"}
	if err := writePrivate(path, c); err != nil {
		t.Fatal(err)
	}
	dir = filepath.Join(home, ".reet", "software", "opencode", "tmp")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	now = time.Now()
	return
}
func housekeepingPartial(t *testing.T, dir, name string, at time.Time) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(p, at, at); err != nil {
		t.Fatal(err)
	}
	return p
}
func TestDiskHousekeepingDefaultReportThenApply(t *testing.T) {
	config, dir, agent, now := housekeepingFixture(t)
	old := housekeepingPartial(t, dir, ".opencode-0123456789abcdef.part", now.Add(-10*24*time.Hour))
	recent := housekeepingPartial(t, dir, ".opencode-1123456789abcdef.part", now.Add(-2*24*time.Hour))
	cache := housekeepingPartial(t, agent.Home, "go-cache", now.Add(-20*24*time.Hour))
	run := func() {
		t.Helper()
		if err := runDiskHousekeepingCycle(t.Context(), config, agent, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	check := func(p string) {
		t.Helper()
		if _, err := os.Stat(p); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	cmd := func(args ...string) error { return runAgentDiskHousekeeping(append(args, "--config", config), &out) }
	run()
	check(old)
	if _, err := os.Lstat(diskHousekeepingJournal(config)); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("default wrote a journal", err)
	}
	if err := cmd("apply", "--confirm"); err == nil {
		t.Fatal("enabled without a report")
	}
	if err := cmd("report", "--keep-days", "7"); err != nil {
		t.Fatal(err)
	}
	if err := cmd("apply", "--confirm"); err == nil {
		t.Fatal("enabled without a run")
	}
	run()
	check(old)
	check(recent)
	rows, err := readHousekeepingJournal(config)
	if err != nil || len(rows) != 1 || rows[0].State != "preview" || len(rows[0].Reviewed) != 1 || len(rows[0].Removed) != 0 {
		t.Fatalf("%+v %v", rows, err)
	}
	if err := cmd("apply"); err == nil {
		t.Fatal("enabled without confirmation")
	}
	if err := cmd("apply", "--confirm"); err != nil {
		t.Fatal(err)
	}
	run()
	if _, err := os.Stat(old); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("eligible fragment still present", err)
	}
	check(recent)
	check(cache)
	run() // process replacement/restart: same durable policy run is not repeated
	rows, err = readHousekeepingJournal(config)
	if err != nil || len(rows) != 2 || rows[1].State != "applied" || len(rows[1].Removed) != 1 {
		t.Fatalf("%+v %v", rows, err)
	}
	if err := cmd("status"); err != nil || !strings.Contains(out.String(), "1 confirmed removed") {
		t.Fatalf("%s %v", out.String(), err)
	}
	if err := cmd("off"); err != nil {
		t.Fatal(err)
	}
}

func TestDiskHousekeepingRefusesUncertainAndUnsafeAudit(t *testing.T) {
	config, dir, agent, now := housekeepingFixture(t)
	old := housekeepingPartial(t, dir, ".opencode-0123456789abcdef.part", now.Add(-10*24*time.Hour))
	p := diskHousekeepingPolicy{Mode: "apply", KeepDays: 7, Revision: now.UnixNano(), ApprovedReport: now.Add(-time.Minute).UnixNano()}
	agent.DiskHousekeeping = &p
	if err := writePrivate(config, agent); err != nil {
		t.Fatal(err)
	}
	if err := saveHousekeepingJournal(config, []diskHousekeepingEntry{{Policy: p, At: now.Add(-48 * time.Hour), State: "pending"}}); err != nil {
		t.Fatal(err)
	}
	if err := runDiskHousekeepingCycle(t.Context(), config, agent, now); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); err != nil {
		t.Fatal("interrupted apply was replayed", err)
	}
	if err := os.Remove(diskHousekeepingJournal(config)); err != nil {
		t.Fatal(err)
	}
	if err := runDiskHousekeepingCycle(t.Context(), config, agent, now); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); err != nil {
		t.Fatal("missing journal enabled removal", err)
	}
	if err := os.Symlink(config, diskHousekeepingJournal(config)); err != nil {
		t.Fatal(err)
	}
	if err := runDiskHousekeepingCycle(t.Context(), config, agent, now); err == nil {
		t.Fatal("accepted symlink audit")
	}
	if _, err := os.Stat(old); err != nil {
		t.Fatal("unsafe audit allowed removal", err)
	}
}

func TestDiskHousekeepingHonoursMachineLock(t *testing.T) {
	config, dir, agent, now := housekeepingFixture(t)
	file := housekeepingPartial(t, dir, ".opencode-0123456789abcdef.part", now.Add(-10*24*time.Hour))
	agent.DiskHousekeeping = &diskHousekeepingPolicy{Mode: "apply", KeepDays: 1, Revision: now.UnixNano(), ApprovedReport: now.Add(-time.Minute).UnixNano()}
	agent.Locked = true
	if err := writePrivate(config, agent); err != nil {
		t.Fatal(err)
	}
	if err := runDiskHousekeepingCycle(t.Context(), config, agent, now); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); err != nil {
		t.Fatal(err)
	}
}
