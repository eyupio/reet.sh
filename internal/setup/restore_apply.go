package setup

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/sealed"
	"github.com/pelletier/go-toml/v2"
)

const (
	restoreApplySchemaVersion   = 1
	restoreJournalSchemaVersion = 2
)

type RestoreApplyOptions struct {
	JournalDir    string
	Now           func() time.Time
	Conflict      string            // "", "merge", "skip" or "replace"
	Conflicts     map[string]string // destination path -> merge, skip or replace
	ResumeJournal string
	beforeWrite   func(string) error
}

type RestoreApplyResult struct {
	SchemaVersion   int       `json:"schema_version"`
	SnapshotID      string    `json:"snapshot_id"`
	PlanFingerprint string    `json:"plan_fingerprint"`
	Created         []string  `json:"created"`
	Replaced        []string  `json:"replaced"`
	Skipped         []string  `json:"skipped"`
	Backups         []string  `json:"backups"`
	JournalPath     string    `json:"journal_path"`
	Resumed         bool      `json:"resumed,omitempty"`
	Notes           []string  `json:"notes,omitempty"`
	CompletedAt     time.Time `json:"completed_at"`
}

type restoreJournal struct {
	SchemaVersion   int                    `json:"schema_version"`
	SnapshotID      string                 `json:"snapshot_id"`
	PlanFingerprint string                 `json:"plan_fingerprint"`
	State           string                 `json:"state"`
	StartedAt       time.Time              `json:"started_at"`
	FinishedAt      *time.Time             `json:"finished_at,omitempty"`
	Actions         []restoreJournalAction `json:"actions"`
}

type restoreJournalAction struct {
	Destination   string `json:"destination"`
	State         string `json:"state"`
	Backup        string `json:"backup,omitempty"`
	BackupMode    uint32 `json:"backup_mode,omitempty"`
	AppliedSHA256 string `json:"applied_sha256,omitempty"`
	BackupSHA256  string `json:"backup_sha256,omitempty"`
	// Merged says the file was merged into, so what was written is the
	// destination's content with the snapshot's laid over it.
	Merged bool   `json:"merged,omitempty"`
	Error  string `json:"error,omitempty"`
}

// ApplyRestorePlan creates new files or replaces conflicts according to the
// chosen conflict policy. It refuses blocked actions and changed destinations.
// A failure removes files created by this run and restores replaced files from
// their rollback copies.
func ApplyRestorePlan(plan RestorePlan, opts RestoreApplyOptions) (RestoreApplyResult, error) {
	if len(plan.Actions) == 0 {
		if len(plan.Notes) > 0 {
			return RestoreApplyResult{}, errors.New("the restore plan has no supported files to create. " + strings.Join(plan.Notes, " "))
		}
		return RestoreApplyResult{}, errors.New("the restore plan has no supported files to create")
	}
	if plan.files == nil {
		return RestoreApplyResult{}, errors.New("the restore plan has no selected content; rebuild it from the snapshot")
	}
	opts.Conflict = strings.ToLower(strings.TrimSpace(opts.Conflict))
	valid := opts.Conflict == "" || opts.Conflict == "merge" || opts.Conflict == "skip" || opts.Conflict == "replace"
	if !valid {
		return RestoreApplyResult{}, fmt.Errorf("unknown conflict policy %q; use merge, skip or replace", opts.Conflict)
	}
	actionsByDestination := map[string]RestoreAction{}
	for _, action := range plan.Actions {
		actionsByDestination[filepath.Clean(action.Destination)] = action
	}
	choices := map[string]string{}
	for path, policy := range opts.Conflicts {
		path = filepath.Clean(path)
		policy = strings.ToLower(strings.TrimSpace(policy))
		if policy != "merge" && policy != "skip" && policy != "replace" {
			return RestoreApplyResult{}, fmt.Errorf("unknown conflict policy %q for %q; use merge, skip or replace", policy, path)
		}
		action, ok := actionsByDestination[path]
		if !ok {
			return RestoreApplyResult{}, fmt.Errorf("conflict choice for %q does not match any planned destination", path)
		}
		if action.State != "conflict" {
			return RestoreApplyResult{}, fmt.Errorf("conflict choice for %q does not match a conflict", path)
		}
		choices[path] = policy
	}
	resuming := opts.ResumeJournal != ""
	var journal restoreJournal
	var journalPath string
	journalIndex := map[string]int{}
	if resuming {
		loaded, _, err := loadRestoreJournal(opts.ResumeJournal)
		if err != nil {
			return RestoreApplyResult{}, err
		}
		if loaded.State != "running" {
			return RestoreApplyResult{}, fmt.Errorf("restore journal is %s, not running", loaded.State)
		}
		if loaded.SnapshotID != plan.SnapshotID {
			return RestoreApplyResult{}, errors.New("the restore journal belongs to a different snapshot")
		}
		journal, journalPath = loaded, opts.ResumeJournal
		for i, entry := range journal.Actions {
			dest := filepath.Clean(entry.Destination)
			if _, exists := journalIndex[dest]; exists {
				return RestoreApplyResult{}, errors.New("the restore journal has duplicate destinations")
			}
			journalIndex[dest] = i
		}
		for _, action := range plan.Actions {
			if _, ok := journalIndex[filepath.Clean(action.Destination)]; !ok {
				return RestoreApplyResult{}, fmt.Errorf("the restore journal has no entry for %q", action.Destination)
			}
		}
	}
	// A conflict chosen as merge becomes a merge action on a copy of the plan,
	// so the caller's plan is never changed.
	actions := append([]RestoreAction(nil), plan.Actions...)
	files := make(map[string]restoreFile, len(plan.files))
	for path, file := range plan.files {
		files[path] = file
	}
	var mergeNotes []string
	for i, action := range actions {
		dest := filepath.Clean(action.Destination)
		policy := opts.Conflict
		if choice, ok := choices[dest]; ok {
			policy = choice
		}
		if action.State != "conflict" || policy != "merge" {
			continue
		}
		if resuming && journal.Actions[journalIndex[dest]].State == "skipped" {
			continue
		}
		file, ok := files[action.Destination]
		if !ok {
			return RestoreApplyResult{}, fmt.Errorf("the plan has no selected content for %q", action.Destination)
		}
		switch file.format {
		case "text", "sqlite", "skill":
			choices[dest] = "skip"
			mergeNotes = append(mergeNotes, "Skipped "+action.Destination+": instruction and memory files cannot be merged; use --conflict "+action.Destination+"=replace to replace it.")
			continue
		}
		merged, err := mergeConflict(file, action.Destination)
		if err != nil {
			return RestoreApplyResult{}, err
		}
		files[action.Destination] = merged
		actions[i].State = "merge"
	}
	plan.Actions, plan.files = actions, files
	for _, action := range plan.Actions {
		dest := filepath.Clean(action.Destination)
		if resuming {
			entry := journal.Actions[journalIndex[dest]]
			switch entry.State {
			case "created", "replaced":
				if err := verifyAppliedAction(plan, dest, entry); err != nil {
					return RestoreApplyResult{}, err
				}
				continue
			case "skipped":
				continue
			case "pending":
			default:
				return RestoreApplyResult{}, fmt.Errorf("restore journal action %q is %s and cannot be resumed", action.Destination, entry.State)
			}
		}
		policy := opts.Conflict
		if choice, ok := choices[dest]; ok {
			policy = choice
		}
		switch action.State {
		case "blocked":
			return RestoreApplyResult{}, fmt.Errorf("the restore plan has a blocked action for %q; resolve it before applying", action.Destination)
		case "conflict":
			if policy == "" {
				return RestoreApplyResult{}, fmt.Errorf("the restore plan has a conflict for %q; give --on-conflict merge, skip or replace, or --conflict %s=merge|skip|replace", action.Destination, action.Destination)
			}
			if policy == "replace" {
				info, err := os.Lstat(action.Destination)
				invalid := err != nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular()
				if invalid {
					return RestoreApplyResult{}, fmt.Errorf("conflicting destination %q must be a regular file before it can be replaced", action.Destination)
				}
			} else if policy == "skip" {
				if _, err := os.Lstat(action.Destination); err != nil {
					return RestoreApplyResult{}, fmt.Errorf("conflicting destination %q changed after the plan; preview again", action.Destination)
				}
			}
		case "merge":
			info, err := os.Lstat(action.Destination)
			invalid := err != nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular()
			if invalid {
				return RestoreApplyResult{}, fmt.Errorf("merge destination %q must be a regular file", action.Destination)
			}
			file, ok := plan.files[action.Destination]
			if !ok {
				return RestoreApplyResult{}, fmt.Errorf("the plan has no merged content for %q", action.Destination)
			}
			if file.baseDigest != "" {
				current, issue := readConfig(action.Destination, info)
				if issue != "" || sha256Bytes(current) != file.baseDigest {
					return RestoreApplyResult{}, fmt.Errorf("merge destination %q changed after the plan; preview again", action.Destination)
				}
			}
		case "create":
			_, err := os.Lstat(action.Destination)
			if err == nil {
				return RestoreApplyResult{}, fmt.Errorf("destination %q changed after the plan; preview again", action.Destination)
			}
			if !os.IsNotExist(err) {
				return RestoreApplyResult{}, fmt.Errorf("inspect destination %q: %w", action.Destination, err)
			}
		default:
			return RestoreApplyResult{}, fmt.Errorf("the restore plan has an unknown %s action for %q", action.State, action.Destination)
		}
	}
	if resuming {
		for dest, index := range journalIndex {
			entry := journal.Actions[index]
			if _, planned := actionsByDestination[dest]; planned {
				continue
			}
			switch entry.State {
			case "created", "replaced":
				if err := verifyAppliedAction(plan, dest, entry); err != nil {
					return RestoreApplyResult{}, err
				}
			case "skipped":
			case "pending":
				return RestoreApplyResult{}, fmt.Errorf("the restore journal has a pending action for %q that is not in the plan", dest)
			default:
				return RestoreApplyResult{}, fmt.Errorf("restore journal action %q is %s and cannot be resumed", dest, entry.State)
			}
		}
	} else {
		now := time.Now().UTC()
		if opts.Now != nil {
			now = opts.Now().UTC()
		}
		journalDir := opts.JournalDir
		if journalDir == "" {
			var err error
			journalDir, err = SnapshotDir()
			if err != nil {
				return RestoreApplyResult{}, err
			}
		}
		if err := prepareSnapshotDir(journalDir); err != nil {
			return RestoreApplyResult{}, err
		}
		var err error
		journalPath, err = newRestoreJournalPath(journalDir, plan.SnapshotID, now)
		if err != nil {
			return RestoreApplyResult{}, err
		}
		journal = restoreJournal{
			SchemaVersion: restoreJournalSchemaVersion, SnapshotID: plan.SnapshotID,
			PlanFingerprint: plan.Fingerprint, State: "running", StartedAt: now,
			Actions: make([]restoreJournalAction, len(plan.Actions)),
		}
		for i, action := range plan.Actions {
			journal.Actions[i] = restoreJournalAction{Destination: action.Destination, State: "pending"}
		}
		if err := writeRestoreJournal(journalPath, journal); err != nil {
			return RestoreApplyResult{}, err
		}
	}
	created := []string{}
	replaced := []string{}
	skipped := []string{}
	backups := []string{}
	fail := func(index int, cause error) (RestoreApplyResult, error) {
		if index >= 0 {
			if journal.Actions[index].State == "pending" {
				journal.Actions[index].State = "failed"
			}
			journal.Actions[index].Error = cause.Error()
		}
		var rollbackErr error
		for i := len(journal.Actions) - 1; i >= 0; i-- {
			switch journal.Actions[i].State {
			case "created":
				if err := os.Remove(journal.Actions[i].Destination); err != nil && !os.IsNotExist(err) {
					rollbackErr = fmt.Errorf("remove %q: %w", journal.Actions[i].Destination, err)
				}
				journal.Actions[i].State = "rolled_back"
			case "replaced":
				backup := journal.Actions[i].Backup
				if backup == "" {
					rollbackErr = fmt.Errorf("no rollback copy for %q", journal.Actions[i].Destination)
					journal.Actions[i].State = "rollback_failed"
					continue
				}
				data, err := os.ReadFile(backup)
				if err == nil {
					mode := os.FileMode(journal.Actions[i].BackupMode)
					if mode == 0 {
						mode = 0o600
					}
					err = writeRestoreFile(journal.Actions[i].Destination, data, true, mode)
				}
				if err != nil {
					rollbackErr = fmt.Errorf("restore %q from its rollback copy: %w", journal.Actions[i].Destination, err)
					journal.Actions[i].State = "rollback_failed"
				} else {
					journal.Actions[i].State = "rolled_back"
				}
			}
		}
		finished := time.Now().UTC()
		journal.State, journal.FinishedAt = "failed", &finished
		journalErr := writeRestoreJournal(journalPath, journal)
		if journalErr != nil {
			return RestoreApplyResult{}, fmt.Errorf("%w; writing the restore journal also failed: %v", cause, journalErr)
		}
		if rollbackErr != nil {
			return RestoreApplyResult{}, fmt.Errorf("%w; rollback also failed: %v", cause, rollbackErr)
		}
		return RestoreApplyResult{}, cause
	}
	for i, action := range plan.Actions {
		dest := filepath.Clean(action.Destination)
		journalIndexForAction := i
		if resuming {
			journalIndexForAction = journalIndex[dest]
			switch journal.Actions[journalIndexForAction].State {
			case "created":
				created = append(created, action.Destination)
				continue
			case "replaced":
				replaced = append(replaced, action.Destination)
				backups = append(backups, journal.Actions[journalIndexForAction].Backup)
				continue
			case "skipped":
				skipped = append(skipped, action.Destination)
				continue
			}
		}
		policy := opts.Conflict
		if choice, ok := choices[dest]; ok {
			policy = choice
		}
		if action.State == "conflict" && policy == "skip" {
			journal.Actions[journalIndexForAction].State = "skipped"
			skipped = append(skipped, action.Destination)
			if err := writeRestoreJournal(journalPath, journal); err != nil {
				return fail(journalIndexForAction, fmt.Errorf("update the restore journal: %w", err))
			}
			continue
		}
		file, ok := plan.files[action.Destination]
		if !ok {
			return fail(journalIndexForAction, fmt.Errorf("the plan has no selected content for %q", action.Destination))
		}
		data, err := restoreContent(file)
		if err != nil {
			return fail(journalIndexForAction, err)
		}
		merge := action.State == "merge"
		replaceConflict := action.State == "conflict" && policy == "replace"
		if merge || replaceConflict {
			backup := restoreBackupPath(journalPath, journalIndexForAction)
			if err := copyRestoreBackup(action.Destination, backup); err != nil {
				return fail(journalIndexForAction, err)
			}
			journal.Actions[journalIndexForAction].Backup = backup
			if info, err := os.Lstat(action.Destination); err == nil {
				journal.Actions[journalIndexForAction].BackupMode = uint32(info.Mode().Perm())
			}
			journal.Actions[journalIndexForAction].BackupSHA256 = fileSHA256(backup)
			if journal.Actions[journalIndexForAction].BackupSHA256 == "" {
				return fail(journalIndexForAction, fmt.Errorf("read the rollback copy for %q", action.Destination))
			}
			if err := writeRestoreJournal(journalPath, journal); err != nil {
				return fail(journalIndexForAction, fmt.Errorf("record the rollback copy: %w", err))
			}
		}
		if opts.beforeWrite != nil {
			if err := opts.beforeWrite(action.Destination); err != nil {
				return fail(journalIndexForAction, err)
			}
		}
		mode := os.FileMode(0o600)
		if file.format == "skill" && file.mode != 0 {
			mode = file.mode
		}
		if file.format == "sqlite" {
			if state, reason := memoryRestoreState(action.Destination); state == "blocked" {
				return fail(journalIndexForAction, fmt.Errorf("memory destination changed: %s; stop the agent and preview again", reason))
			}
		}
		if err := writeRestoreFile(action.Destination, data, action.State == "merge" || action.State == "conflict" && policy == "replace", mode); err != nil {
			return fail(journalIndexForAction, err)
		}
		journal.Actions[journalIndexForAction].AppliedSHA256 = sha256Bytes(data)
		journal.Actions[journalIndexForAction].Merged = merge
		switch action.State {
		case "create":
			created = append(created, action.Destination)
			journal.Actions[journalIndexForAction].State = "created"
		case "merge", "conflict":
			replaced = append(replaced, action.Destination)
			backups = append(backups, journal.Actions[journalIndexForAction].Backup)
			journal.Actions[journalIndexForAction].State = "replaced"
		}
		// Mark the write before verification so failure rolls back this action too.
		if err := verifyRestoreFile(action.Destination, file); err != nil {
			return fail(journalIndexForAction, err)
		}
		if err := writeRestoreJournal(journalPath, journal); err != nil {
			return fail(journalIndexForAction, fmt.Errorf("update the restore journal: %w", err))
		}
	}
	finished := time.Now().UTC()
	journal.State, journal.FinishedAt = "completed", &finished
	if err := writeRestoreJournal(journalPath, journal); err != nil {
		return fail(-1, fmt.Errorf("finish the restore journal: %w", err))
	}
	fingerprint := plan.Fingerprint
	if resuming {
		fingerprint = journal.PlanFingerprint
	}
	return RestoreApplyResult{
		SchemaVersion: restoreApplySchemaVersion, SnapshotID: plan.SnapshotID,
		PlanFingerprint: fingerprint, Created: created, Replaced: replaced,
		Skipped: skipped, Backups: backups, JournalPath: journalPath, Resumed: resuming, CompletedAt: finished,
		Notes: append(append([]string(nil), plan.Notes...), mergeNotes...),
	}, nil
}

// mergeConflict turns the content of a file that already exists at its
// destination into a field-level merge: the destination's own settings stay,
// the saved ones overwrite, and the destination's servers are kept beside the
// saved ones; a server on both sides keeps its own fields under the saved
// ones. It refuses a destination it cannot parse, so a damaged file is
// never rewritten from a guess.
func mergeConflict(file restoreFile, destination string) (restoreFile, error) {
	info, err := os.Lstat(destination)
	if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return file, fmt.Errorf("conflicting destination %q must be a regular file before it can be merged into", destination)
	}
	current, issue := readConfig(destination, info)
	if issue != "" {
		return file, fmt.Errorf("cannot merge into %q: it cannot be read (%s); fix the file, or choose skip or replace", destination, issue)
	}
	base, err := parseSource(current, file.format)
	if err != nil {
		return file, fmt.Errorf("cannot merge into %q: it is not valid %s; fix the file, or choose skip or replace", destination, file.format)
	}
	file.base, file.baseDigest, file.baseText = base, sha256Bytes(current), current
	if len(file.mcp) > 0 {
		servers := map[string]any{}
		if existing, ok := base[file.container].(map[string]any); ok {
			for name, declaration := range existing {
				servers[name] = declaration
			}
		}
		for name, declaration := range file.mcp {
			// A server on both sides keeps its own fields the saved one
			// does not carry, such as its env or its address.
			own, isObject := servers[name].(map[string]any)
			saved, savedIsObject := declaration.(map[string]any)
			if !isObject || !savedIsObject {
				servers[name] = declaration
				continue
			}
			overlaid := make(map[string]any, len(own)+len(saved))
			for key, value := range own {
				overlaid[key] = value
			}
			for key, value := range saved {
				overlaid[key] = value
			}
			servers[name] = overlaid
		}
		file.mcp = servers
	}
	return file, nil
}

func restoreBackupPath(journalPath string, index int) string {
	return filepath.Join(filepath.Dir(journalPath), strings.TrimSuffix(filepath.Base(journalPath), ".json")+"-"+fmt.Sprint(index)+".bak")
}

func copyRestoreBackup(source, destination string) error {
	info, err := os.Lstat(source)
	if err != nil {
		return fmt.Errorf("inspect conflicting destination: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return fmt.Errorf("conflicting destination %q must be a regular file", source)
	}
	src, err := os.Open(source)
	if err != nil {
		return fmt.Errorf("open conflicting destination: %w", err)
	}
	defer src.Close()
	opened, err := src.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return fmt.Errorf("conflicting destination changed during backup")
	}
	f, err := os.CreateTemp(filepath.Dir(destination), ".reet-restore-backup-*")
	if err != nil {
		return fmt.Errorf("create rollback copy: %w", err)
	}
	name := f.Name()
	defer os.Remove(name)
	written, copyErr := io.Copy(f, io.LimitReader(src, sealed.MaxObjectBytes+1))
	if copyErr == nil && written > sealed.MaxObjectBytes {
		copyErr = errors.New("the conflicting file is larger than this build can back up")
	}
	if copyErr == nil {
		copyErr = f.Chmod(0o600)
	}
	if copyErr == nil {
		copyErr = f.Sync()
	}
	closeErr := f.Close()
	if copyErr != nil {
		return fmt.Errorf("write rollback copy: %w", copyErr)
	}
	if closeErr != nil {
		return fmt.Errorf("write rollback copy: %w", closeErr)
	}
	if err := os.Rename(name, destination); err != nil {
		return fmt.Errorf("finish rollback copy: %w", err)
	}
	return nil
}

func restoreContent(file restoreFile) ([]byte, error) {
	if file.format == "text" {
		return []byte(file.text), nil
	}
	if file.format == "skill" || file.format == "sqlite" {
		return file.data, nil
	}
	content := map[string]any{}
	for key, value := range file.base {
		content[key] = value
	}
	for key, value := range file.settings {
		content[key] = value
	}
	if len(file.mcp) > 0 {
		content[file.container] = file.mcp
	}
	if len(content) == 0 {
		return nil, errors.New("a restore action has no selected content")
	}
	switch file.format {
	case "toml":
		data, err := toml.Marshal(content)
		if err != nil {
			return nil, fmt.Errorf("encode TOML restore content: %w", err)
		}
		return append(data, '\n'), nil
	case "json", "jsonc":
		if len(file.baseText) > 0 {
			return orderedJSON(file.baseText, file.format, content)
		}
		data, err := json.MarshalIndent(content, "", "  ")
		if err != nil {
			return nil, fmt.Errorf("encode JSON restore content: %w", err)
		}
		return append(data, '\n'), nil
	default:
		return nil, fmt.Errorf("restore writing for %q is not implemented", file.format)
	}
}

func writeRestoreFile(path string, data []byte, overwrite bool, mode os.FileMode) error {
	dir := filepath.Dir(path)
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("create restore directory: %w", err)
		}
	} else {
		if err != nil {
			return fmt.Errorf("inspect restore directory: %w", err)
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("the restore directory %q must be a real directory, not a symlink or file", dir)
		}
	}
	f, err := os.CreateTemp(dir, ".reet-restore-*")
	if err != nil {
		return fmt.Errorf("create restored file: %w", err)
	}
	name := f.Name()
	defer os.Remove(name)
	if mode == 0 {
		mode = 0o600
	}
	if _, err = f.Write(data); err == nil {
		err = f.Chmod(mode)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return fmt.Errorf("write restored file: %w", err)
	}
	if closeErr != nil {
		return fmt.Errorf("write restored file: %w", closeErr)
	}
	if !overwrite {
		_, err := os.Lstat(path)
		if err == nil {
			return fmt.Errorf("destination %q changed after the plan; preview again", path)
		}
		if !os.IsNotExist(err) {
			return fmt.Errorf("inspect destination %q: %w", path, err)
		}
	}
	if err := os.Rename(name, path); err != nil {
		return fmt.Errorf("finish restored file: %w", err)
	}
	return nil
}

func verifyRestoreFile(path string, file restoreFile) error {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("verify restored file %q: not a regular file", path)
	}
	limit := int64(maxConfigBytes)
	switch file.format {
	case "skill":
		limit = maxSkillBytes
	case "sqlite":
		limit = maxMemoryBytes
	}
	data, issue := readRegularFile(path, info, limit)
	if issue != "" {
		return fmt.Errorf("verify restored file %q: %s", path, issue)
	}
	if file.format == "text" {
		if string(data) != file.text {
			return fmt.Errorf("verify restored file %q: text does not match", path)
		}
		return nil
	}
	if file.format == "skill" || file.format == "sqlite" {
		if !reflect.DeepEqual(data, file.data) {
			return fmt.Errorf("verify restored file %q: content does not match", path)
		}
		return nil
	}
	object, err := parseSource(data, file.format)
	if err != nil {
		return fmt.Errorf("verify restored file %q: invalid %s", path, file.format)
	}
	for key, value := range file.settings {
		if !reflect.DeepEqual(object[key], value) {
			return fmt.Errorf("verify restored file %q: setting %q does not match", path, key)
		}
	}
	if len(file.mcp) > 0 {
		container, ok := object[file.container].(map[string]any)
		if !ok {
			return fmt.Errorf("verify restored file %q: MCP container missing", path)
		}
		for name, declaration := range file.mcp {
			if !reflect.DeepEqual(container[name], declaration) {
				return fmt.Errorf("verify restored file %q: MCP declaration %q does not match", path, name)
			}
		}
	}
	return nil
}

func verifyAppliedAction(plan RestorePlan, destination string, entry restoreJournalAction) error {
	file, ok := plan.files[destination]
	if !ok {
		return fmt.Errorf("the plan has no content for applied destination %q", destination)
	}
	expected, err := restoreContent(file)
	if err != nil {
		return err
	}
	expectedHash := sha256Bytes(expected)
	if entry.AppliedSHA256 == "" || entry.AppliedSHA256 != expectedHash {
		return fmt.Errorf("restore journal for %q does not match the snapshot content", destination)
	}
	info, err := os.Lstat(destination)
	invalid := err != nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular()
	if invalid {
		return fmt.Errorf("applied destination %q is not a regular file", destination)
	}
	if fileSHA256(destination) != expectedHash {
		return fmt.Errorf("applied destination %q changed after the partial restore", destination)
	}
	return nil
}

func newRestoreJournalPath(dir, snapshotID string, now time.Time) (string, error) {
	safe := strings.Map(func(r rune) rune {
		valid := r == '-' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
		if valid {
			return r
		}
		return '-'
	}, snapshotID)
	if safe == "" {
		safe = "snapshot"
	}
	nonce := make([]byte, 4)
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("generate restore journal name: %w", err)
	}
	return filepath.Join(dir, "restore-"+safe+"-"+now.Format("20060102T150405Z")+"-"+hex.EncodeToString(nonce)+".json"), nil
}

func writeRestoreJournal(path string, journal restoreJournal) error {
	data, err := json.MarshalIndent(journal, "", "  ")
	if err != nil {
		return fmt.Errorf("encode restore journal: %w", err)
	}
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".reet-restore-journal-*")
	if err != nil {
		return fmt.Errorf("create restore journal: %w", err)
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err = f.Write(data); err == nil {
		err = f.Chmod(0o600)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return fmt.Errorf("write restore journal: %w", err)
	}
	if closeErr != nil {
		return fmt.Errorf("write restore journal: %w", closeErr)
	}
	if err := os.Rename(name, path); err != nil {
		return fmt.Errorf("finish restore journal: %w", err)
	}
	return nil
}

func renderRestoreApply(out io.Writer, result RestoreApplyResult) error {
	if _, err := fmt.Fprintf(out, "Restored %d files from setup snapshot %s.\n", len(result.Created), result.SnapshotID); err != nil {
		return err
	}
	if result.Resumed {
		if _, err := fmt.Fprintln(out, "Resumed a partially applied restore journal."); err != nil {
			return err
		}
	}
	for _, path := range result.Created {
		if _, err := fmt.Fprintf(out, "  %q\n", path); err != nil {
			return err
		}
	}
	for _, note := range result.Notes {
		if _, err := fmt.Fprintln(out, note); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintf(out, "Journal: %q\nNo runtime verification has been run.\n", result.JournalPath); err != nil {
		return err
	}
	return nil
}

func sha256Bytes(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func fileSHA256(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return sha256Bytes(data)
}
