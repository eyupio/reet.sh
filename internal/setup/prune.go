package setup

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const setupPruneSchemaVersion = 1

type SetupPruneProtected struct {
	ID     string `json:"id"`
	Reason string `json:"reason"`
}

type SetupPruneResult struct {
	SchemaVersion int                   `json:"schema_version"`
	Dir           string                `json:"dir"`
	Keep          int                   `json:"keep"`
	Applied       bool                  `json:"applied"`
	Total         int                   `json:"total"`
	Kept          int                   `json:"kept"`
	Protected     []SetupPruneProtected `json:"protected,omitempty"`
	WouldRemove   []string              `json:"would_remove,omitempty"`
	Removed       []string              `json:"removed,omitempty"`
	Journals      []string              `json:"journals,omitempty"`
	Limitations   []string              `json:"limitations"`
}

// PruneSetupSnapshots plans or removes local snapshots beyond keep. Snapshots
// referenced by any profile revision or restore journal are never removed.
func PruneSetupSnapshots(dir string, keep int, apply bool) (SetupPruneResult, error) {
	if keep < 1 {
		return SetupPruneResult{}, errors.New("--keep must be at least 1")
	}
	list, err := ListSetupSnapshots(dir)
	if err != nil {
		return SetupPruneResult{}, err
	}
	result := SetupPruneResult{
		SchemaVersion: setupPruneSchemaVersion, Dir: list.Dir, Keep: keep, Applied: apply,
		Total: len(list.Snapshots), Protected: []SetupPruneProtected{},
		WouldRemove: []string{}, Removed: []string{},
		Limitations: []string{
			"Only local .reetsetup files are pruned; journals, profiles, rollback copies and remote objects are left in place.",
			"Snapshots referenced by any profile revision or restore journal are protected.",
		},
	}
	protected := profileSnapshotReferences(dir)
	journals, err := ListRestoreJournals(dir)
	if err != nil {
		return SetupPruneResult{}, err
	}
	for _, journal := range journals.Journals {
		protected[journal.SnapshotID] = "restore journal " + journal.State
	}
	for i, snapshot := range list.Snapshots {
		if i < keep {
			result.Kept++
			continue
		}
		if reason, ok := protected[snapshot.ID]; ok {
			result.Protected = append(result.Protected, SetupPruneProtected{ID: snapshot.ID, Reason: reason})
			continue
		}
		if !apply {
			result.WouldRemove = append(result.WouldRemove, snapshot.Path)
			continue
		}
		if err := os.Remove(snapshot.Path); err != nil {
			return SetupPruneResult{}, fmt.Errorf("remove %q: %w", snapshot.Path, err)
		}
		result.Removed = append(result.Removed, snapshot.Path)
	}
	return result, nil
}

func renderSetupPrune(out io.Writer, result SetupPruneResult) error {
	mode := "Would remove"
	if result.Applied {
		mode = "Removed"
	}
	if result.Keep > 0 {
		if _, err := fmt.Fprintf(out, "Setup snapshot prune (%s)\n  %d total, keeping %d new\n", result.Dir, result.Total, result.Keep); err != nil {
			return err
		}
	} else if _, err := fmt.Fprintln(out, "Setup journal prune"); err != nil {
		return err
	}
	for _, path := range result.WouldRemove {
		if _, err := fmt.Fprintf(out, "  %s %q\n", mode, path); err != nil {
			return err
		}
	}
	for _, path := range result.Removed {
		if _, err := fmt.Fprintf(out, "  removed %q\n", path); err != nil {
			return err
		}
	}
	for _, protected := range result.Protected {
		if _, err := fmt.Fprintf(out, "  protected %s: %s\n", protected.ID, protected.Reason); err != nil {
			return err
		}
	}
	for _, path := range result.Journals {
		verb := "would remove journal"
		if result.Applied {
			verb = "removed journal"
		}
		if _, err := fmt.Fprintf(out, "  %s %q\n", verb, path); err != nil {
			return err
		}
	}
	if len(result.WouldRemove) == 0 && len(result.Removed) == 0 && len(result.Journals) == 0 {
		if _, err := fmt.Fprintln(out, "Nothing to prune."); err != nil {
			return err
		}
	}
	for _, note := range result.Limitations {
		if _, err := fmt.Fprintf(out, "\n%s\n", note); err != nil {
			return err
		}
	}
	return nil
}

// PruneRestoreJournals plans or removes restore journals, each with its rollback copies, that are no longer needed:
// undone ones, and completed or failed ones that finished more than olderThan ago. A journal of an undo that failed
// part way is kept, as it is the only way to finish it, and so is a failed apply's journal that could not put a file
// back. labelPrefix, when set, limits the work to journals whose snapshot id starts with it, so a machine's own
// housekeeping after a fleet copy ("fleet-") leaves the journals of reet setup restore alone.
func PruneRestoreJournals(dir string, olderThan time.Duration, apply bool, labelPrefix string) ([]string, error) {
	list, err := ListRestoreJournals(dir)
	if err != nil {
		return nil, err
	}
	removed := []string{}
	now := time.Now().UTC()
	for _, journal := range list.Journals {
		if !strings.HasPrefix(journal.SnapshotID, labelPrefix) {
			continue
		}
		finished := journal.StartedAt
		if journal.FinishedAt != nil {
			finished = *journal.FinishedAt
		}
		switch journal.State {
		case "rolled_back":
		case "completed", "failed":
			if now.Sub(finished) <= olderThan {
				continue
			}
		default:
			continue
		}
		if journal.State == "failed" {
			// The summary does not say how each action ended.
			full, _, err := loadRestoreJournal(journal.Path)
			if err != nil {
				continue
			}
			stuck := false
			for _, action := range full.Actions {
				stuck = stuck || action.State == "rollback_failed"
			}
			if stuck {
				continue
			}
		}
		if apply {
			if err := removeRestoreJournal(journal.Path); err != nil {
				return removed, err
			}
		}
		removed = append(removed, journal.Path)
	}
	return removed, nil
}

func removeRestoreJournal(path string) error {
	copies, err := filepath.Glob(filepath.Join(filepath.Dir(path), strings.TrimSuffix(filepath.Base(path), ".json")+"-*.bak"))
	if err != nil {
		return err
	}
	for _, copyPath := range copies {
		if err := os.Remove(copyPath); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove %q: %w", copyPath, err)
		}
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove %q: %w", path, err)
	}
	return nil
}
