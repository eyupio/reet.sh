package scan

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/eyupio/reet.sh/internal/filelock"
	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const diskHousekeepingUsage = "reet agent disk-housekeeping status|report|apply|off [--config PATH]; report [--keep-days 7]; apply requires --confirm"
const diskHousekeepingKeepEntries = 32
const diskHousekeepingInterval = 24 * time.Hour

type diskHousekeepingPolicy struct {
	Mode           string `json:"mode"`
	KeepDays       int    `json:"keepDays"`
	Revision       int64  `json:"revision"`
	ApprovedReport int64  `json:"approvedReport,omitempty"`
}

func (p *diskHousekeepingPolicy) valid() bool {
	return p != nil && (p.Mode == "report" || p.Mode == "apply") &&
		p.KeepDays >= 1 && p.KeepDays <= 365 && p.Revision > 0 &&
		(p.Mode == "report" && p.ApprovedReport == 0 || p.Mode == "apply" && p.ApprovedReport > 0 && p.ApprovedReport < p.Revision)
}

type diskHousekeepingEntry struct {
	Policy   diskHousekeepingPolicy           `json:"policy"`
	At       time.Time                        `json:"at"`
	State    string                           `json:"state"`
	Reviewed []terminalproto.CleanupCandidate `json:"reviewed,omitempty"`
	Removed  []terminalproto.CleanupCandidate `json:"removed,omitempty"`
	More     bool                             `json:"more,omitempty"`
}

func diskHousekeepingSupported() bool              { return runtime.GOOS == "linux" && runtime.GOARCH == "amd64" }
func diskHousekeepingJournal(config string) string { return config + ".disk-housekeeping.json" }

func readHousekeepingJournal(config string) ([]diskHousekeepingEntry, error) {
	parent, err := os.Lstat(filepath.Dir(config))
	if err != nil || !parent.IsDir() || parent.Mode().Perm()&0022 != 0 {
		return nil, errors.New("disk housekeeping requires a private enrolment directory")
	}
	path := diskHousekeepingJournal(config)
	if err := terminalhost.CheckEnrollmentConfig(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	before, err := os.Lstat(path)
	if err != nil || !before.Mode().IsRegular() {
		return nil, errors.New("local disk housekeeping journal changed")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !os.SameFile(before, info) || info.Size() > 512<<10 {
		return nil, errors.New("local disk housekeeping journal is too large")
	}
	var entries []diskHousekeepingEntry
	d := json.NewDecoder(io.LimitReader(f, (512<<10)+1))
	d.DisallowUnknownFields()
	if d.Decode(&entries) != nil || d.Decode(new(any)) != io.EOF || entries == nil || len(entries) > diskHousekeepingKeepEntries {
		return nil, errors.New("local disk housekeeping journal is unreadable")
	}
	for _, entry := range entries {
		if !entry.Policy.valid() || entry.At.IsZero() || len(entry.Reviewed) > terminalproto.MaxCleanupCandidates || len(entry.Removed) > len(entry.Reviewed) {
			return nil, errors.New("local disk housekeeping journal is invalid")
		}
		switch entry.State {
		case "preview", "pending", "applied", "partial", "expired", "changed", "denied", "unavailable", "busy", "unsupported":
		default:
			return nil, errors.New("local disk housekeeping journal has an unknown state")
		}
		for _, list := range [][]terminalproto.CleanupCandidate{entry.Reviewed, entry.Removed} {
			for _, file := range list {
				if !terminalproto.IsCleanupPartial(file.Name) || !terminalproto.ValidCounter(file.Bytes) {
					return nil, errors.New("local disk housekeeping journal has an invalid file")
				}
			}
		}
	}
	return entries, nil
}

func saveHousekeepingJournal(config string, entries []diskHousekeepingEntry) error {
	if err := writePrivate(diskHousekeepingJournal(config), entries); err != nil {
		return err
	}
	// Persist the directory entry as well as the file before any unlink.
	dir, err := os.Open(filepath.Dir(config))
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

func appendHousekeepingEntry(entries []diskHousekeepingEntry, entry diskHousekeepingEntry) []diskHousekeepingEntry {
	if len(entries) >= diskHousekeepingKeepEntries {
		entries = entries[len(entries)-diskHousekeepingKeepEntries+1:]
	}
	return append(entries, entry)
}

func runAgentDiskHousekeeping(args []string, out io.Writer) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		fmt.Fprintln(out, diskHousekeepingUsage)
		fmt.Fprintln(out, "Local policy for expired Reet OpenCode downloads only. Go caches, worktrees and backups stay untouched.")
		return nil
	}
	mode := args[0]
	switch mode {
	case "status", "report", "apply", "off":
	default:
		return errors.New("usage: " + diskHousekeepingUsage)
	}
	f := flag.NewFlagSet("agent disk-housekeeping "+mode, flag.ContinueOnError)
	f.SetOutput(out)
	config := f.String("config", agentConfigPath(), "private machine enrolment file")
	days := f.Int("keep-days", 7, "minimum age of an expired download, in days (1–365)")
	confirm := f.Bool("confirm", false, "enable local removal after reviewing a report")
	history := f.Bool("history", false, "show the last 32 entries instead of the latest")
	if err := f.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if f.NArg() != 0 || (*confirm && mode != "apply") || (*history && mode != "status") {
		return errors.New("usage: " + diskHousekeepingUsage)
	}
	var ageGiven bool
	f.Visit(func(v *flag.Flag) { ageGiven = ageGiven || v.Name == "keep-days" })
	if ageGiven && mode != "report" {
		return errors.New("--keep-days is set in report-only mode")
	}
	if *days < 1 || *days > 365 {
		return errors.New("--keep-days must be between 1 and 365")
	}
	if !diskHousekeepingSupported() {
		return errors.New("disk housekeeping is available on Linux x64")
	}
	path, err := filepath.Abs(*config)
	if err != nil {
		return err
	}
	if mode == "status" {
		c, err := loadAgentConfig(path)
		if err != nil {
			return err
		}
		return printDiskHousekeeping(path, c, *history, out)
	}
	if mode == "apply" && !*confirm {
		return errors.New("read disk-housekeeping status, then use apply --confirm to opt in")
	}
	err = editAgentConfig(path, func(c *agentConfig) error {
		switch mode {
		case "off":
			c.DiskHousekeeping = nil
		case "report":
			c.DiskHousekeeping = &diskHousekeepingPolicy{Mode: "report", KeepDays: *days, Revision: time.Now().UnixNano()}
		case "apply":
			p := c.DiskHousekeeping
			if !p.valid() || p.Mode != "report" {
				return errors.New("start in report-only mode before enabling removal")
			}
			if c.Locked {
				return errors.New("this machine is locked; removal stays off")
			}
			entries, err := readHousekeepingJournal(path)
			if err != nil {
				return err
			}
			if !hasHousekeepingReport(entries, *p, time.Now()) {
				return errors.New("wait for a successful report for this policy, then review disk-housekeeping status")
			}
			c.DiskHousekeeping = &diskHousekeepingPolicy{Mode: "apply", KeepDays: p.KeepDays, Revision: time.Now().UnixNano(), ApprovedReport: p.Revision}
		}
		return nil
	})
	if err != nil {
		return err
	}
	switch mode {
	case "off":
		fmt.Fprintln(out, "Disk housekeeping is off. No further scheduled removal will start.")
	case "report":
		fmt.Fprintf(out, "Report-only enabled for downloads older than %d days. A running agent checks within a minute; review disk-housekeeping status before enabling removal.\n", *days)
	case "apply":
		fmt.Fprintln(out, "Automatic removal enabled on this machine for expired Reet downloads only. Use disk-housekeeping off to stop it.")
	}
	return nil
}

func hasHousekeepingReport(entries []diskHousekeepingEntry, p diskHousekeepingPolicy, now time.Time) bool {
	for _, e := range entries {
		if e.Policy == p && e.State == "preview" && !e.At.After(now) && now.Sub(e.At) <= 48*time.Hour {
			return true
		}
	}
	return false
}

func printDiskHousekeeping(config string, c agentConfig, history bool, out io.Writer) error {
	p := c.DiskHousekeeping
	if !p.valid() {
		fmt.Fprintln(out, "Disk housekeeping: Off")
	} else {
		fmt.Fprintf(out, "Disk housekeeping on %s: %s, keep downloads for at least %d days.\n", c.Host, p.Mode, p.KeepDays)
	}
	if c.Locked {
		fmt.Fprintln(out, "Machine locked: scheduled checks and removal are paused.")
	}
	entries, err := readHousekeepingJournal(config)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		if p.valid() && p.Mode == "apply" {
			fmt.Fprintln(out, "No approval report in the journal. Switch back to report-only before removing downloads.")
		}
		fmt.Fprintln(out, "No recorded runs yet.")
		return nil
	}
	if !history {
		entries = entries[len(entries)-1:]
	}
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		label := e.State
		if label == "pending" {
			label = "result unknown; switch to report-only to check again"
		}
		fmt.Fprintf(out, "%s · %s · %s · %d candidates · %d confirmed removed\n", e.At.Local().Format("2006-01-02 15:04"), e.Policy.Mode, label, len(e.Reviewed), len(e.Removed))
		files := e.Reviewed
		if e.State == "applied" || e.State == "partial" {
			files = e.Removed
		}
		for _, file := range files {
			fmt.Fprintf(out, "  %s · %d bytes\n", file.Name, file.Bytes)
		}
		if e.More {
			fmt.Fprintln(out, "  More candidates were available; only this batch was reviewed.")
		}
	}
	return nil
}

func watchDiskHousekeeping(ctx context.Context, config string, started agentConfig) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	lastProblem := ""
	for {
		if ctx.Err() != nil {
			return
		}
		if err := runDiskHousekeepingCycle(ctx, config, started, time.Now()); err != nil && ctx.Err() == nil {
			if lastProblem != err.Error() {
				log.Printf("disk housekeeping: %v", err)
			}
			lastProblem = err.Error()
		} else {
			lastProblem = ""
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func runDiskHousekeepingCycle(ctx context.Context, config string, started agentConfig, now time.Time) error {
	current, err := loadAgentConfig(config)
	if err != nil || !current.DiskHousekeeping.valid() || current.Locked {
		return nil
	}
	policy := *current.DiskHousekeeping
	// An enrollment change cannot inherit an old running worker's consent.
	same := func(c agentConfig) bool {
		return c.ID == started.ID && c.Home == started.Home && c.Server == started.Server && c.Secret == started.Secret
	}
	if ctx.Err() != nil || !same(current) {
		return nil
	}
	lock, err := filelock.Acquire(config + ".disk-housekeeping.lock")
	if errors.Is(err, filelock.ErrLocked) {
		return nil
	}
	if err != nil {
		return err
	}
	defer lock.Close()
	entries, err := readHousekeepingJournal(config)
	if err != nil {
		return err
	}
	seenPolicy := false
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		if e.Policy != policy {
			continue
		}
		seenPolicy = true
		if e.State == "pending" {
			return nil
		} // no automatic replay after an interrupted write
		interval := diskHousekeepingInterval
		if e.State == "busy" || e.State == "unavailable" || e.State == "changed" {
			interval = time.Hour
		}
		if now.Sub(e.At) < interval {
			return nil
		}
		break
	}
	if policy.Mode == "apply" && !seenPolicy && !hasHousekeepingReport(entries, diskHousekeepingPolicy{
		Mode: "report", KeepDays: policy.KeepDays, Revision: policy.ApprovedReport,
	}, now) {
		return nil
	} // lost audit cannot grant a fresh apply
	work, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	permitted := func() bool {
		latest, e := loadAgentConfig(config)
		return work.Err() == nil && e == nil && same(latest) && !latest.Locked &&
			latest.DiskHousekeeping.valid() && *latest.DiskHousekeeping == policy
	}
	retention := time.Duration(policy.KeepDays) * 24 * time.Hour
	plan := terminalhost.ReviewDiskCleanupWithRetention(work, current.Home, "", now, retention, permitted, nil)
	if ctx.Err() != nil {
		return nil
	}
	entry := diskHousekeepingEntry{Policy: policy, At: now, State: plan.State, Reviewed: plan.Candidates, More: plan.More}
	if policy.Mode != "apply" || plan.State != "preview" || plan.Token == "" {
		return saveHousekeepingJournal(config, appendHousekeepingEntry(entries, entry))
	}
	// The write must be durable before permission to unlink. If the agent is
	// interrupted after this, the remaining state is unknown, never success.
	entry.State = "pending"
	entries = appendHousekeepingEntry(entries, entry)
	if err := saveHousekeepingJournal(config, entries); err != nil {
		return err
	}
	result := terminalhost.ReviewDiskCleanupWithRetention(work, current.Home, plan.Token, time.Now(), retention, permitted, func(file terminalproto.CleanupCandidate) { entry.Removed = append(entry.Removed, file) })
	entry.State = result.State
	entries[len(entries)-1] = entry
	return saveHousekeepingJournal(config, entries)
}
