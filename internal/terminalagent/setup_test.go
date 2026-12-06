//go:build linux || darwin

package terminalagent

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const allSetupFeatures = terminalproto.SetupReadFeature + "," + terminalproto.SetupApplyFeature + "," + terminalproto.SetupRollbackFeature

// setupConnector is a connector with a home holding one Claude instruction
// file, the journals in a temporary folder and allow-apply as given.
func setupConnector(t *testing.T, features string, allowApply bool) (func(m terminalproto.Message) terminalproto.SetupFleetResult, func(m terminalproto.Message) error, string) {
	t.Helper()
	for _, name := range []string{"CLAUDE_CONFIG_DIR", "CODEX_HOME", "XDG_CONFIG_HOME", "OPENCODE_CONFIG_DIR", "OPENCODE_CONFIG", "PI_CODING_AGENT_DIR"} {
		t.Setenv(name, "")
	}
	journals := t.TempDir()
	original := setupJournalDir
	setupJournalDir = func() (string, error) { return journals, nil }
	t.Cleanup(func() { setupJournalDir = original })
	var home string
	handle, got := modelsConnector(t, features, func(o *terminalhost.ManagerOptions) {
		home = o.Home
		o.ApplyConsent = func() error {
			if !allowApply {
				return errors.New("off")
			}
			return nil
		}
	})
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".claude", "CLAUDE.md"), []byte("Be brief.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	call := func(m terminalproto.Message) terminalproto.SetupFleetResult {
		t.Helper()
		if err := handle(t.Context(), m); err != nil {
			t.Fatal(err)
		}
		select {
		case reply := <-got:
			result, ok := reply.Body.(terminalproto.SetupFleetResult)
			if !ok {
				t.Fatalf("reply %T", reply.Body)
			}
			return result
		case <-time.After(5 * time.Second):
			t.Fatal("no reply")
		}
		return terminalproto.SetupFleetResult{}
	}
	return call, func(m terminalproto.Message) error {
		err := handle(t.Context(), m)
		nothingSent(t, got)
		return err
	}, home
}

// Each operation is served only on a generation that negotiated its own
// feature; an older controller never sends one, and a stray one is a
// protocol error with no answer.
func TestSetupFleetNeedsEachOperationsFeature(t *testing.T) {
	_, refused, _ := setupConnector(t, terminalproto.SetupReadFeature, true)
	item := terminalproto.SetupItem{Agent: "claude", Scope: "global", Kind: "instructions", Name: "CLAUDE.md", Format: "text", Content: "x"}
	item.SHA256 = terminalproto.SetupItemSHA256(item.Content)
	plan := &terminalproto.SetupFleet{Op: terminalproto.SetupOpPlan, Items: []terminalproto.SetupItem{item}}
	if err := refused(message("setup-fleet-000001", plan)); !errors.Is(err, terminalproto.ErrInvalid) {
		t.Fatalf("plan without setup-apply-v1: %v", err)
	}
	rollback := &terminalproto.SetupFleet{Op: terminalproto.SetupOpRollback, Journal: "restore-fleet-x"}
	if err := refused(message("setup-fleet-000002", rollback)); !errors.Is(err, terminalproto.ErrInvalid) {
		t.Fatalf("rollback without setup-rollback-v1: %v", err)
	}
	_, refused, _ = setupConnector(t, "", true)
	if err := refused(message("setup-fleet-000003", &terminalproto.SetupFleet{Op: terminalproto.SetupOpRead})); !errors.Is(err, terminalproto.ErrInvalid) {
		t.Fatalf("read without setup-read-v1: %v", err)
	}
}

func TestSetupFleetReadsPlansAppliesAndUndoesWithAllowApply(t *testing.T) {
	call, _, home := setupConnector(t, allSetupFeatures, true)
	read := call(message("setup-fleet-000010", &terminalproto.SetupFleet{Op: terminalproto.SetupOpRead}))
	if read.State != terminalproto.SetupOK || len(read.Items) != 1 || read.Items[0].Content != "Be brief.\n" {
		t.Fatalf("read: %+v", read)
	}
	items := read.Items
	items[0].Content = "Be brief and plain.\n"
	items[0].SHA256 = terminalproto.SetupItemSHA256(items[0].Content)
	plan := call(message("setup-fleet-000011", &terminalproto.SetupFleet{Op: terminalproto.SetupOpPlan, Items: items}))
	if plan.State != terminalproto.SetupOK || len(plan.Files) != 1 || plan.Files[0].State != "merge" || plan.Fingerprint == "" {
		t.Fatalf("plan: %+v", plan)
	}
	path := filepath.Join(home, ".claude", "CLAUDE.md")
	if data, _ := os.ReadFile(path); string(data) != "Be brief.\n" {
		t.Fatal("a plan wrote the file")
	}
	stale := call(message("setup-fleet-000012", &terminalproto.SetupFleet{Op: terminalproto.SetupOpApply, Items: items, Fingerprint: "0000000000000000000000000000000000000000000000000000000000000000", Label: "fleet-b1"}))
	if stale.State != terminalproto.SetupRefused || stale.Reason != terminalproto.SetupReasonChanged {
		t.Fatalf("stale fingerprint: %+v", stale)
	}
	applied := call(message("setup-fleet-000013", &terminalproto.SetupFleet{Op: terminalproto.SetupOpApply, Items: items, Fingerprint: plan.Fingerprint, Label: "fleet-b1"}))
	if applied.State != terminalproto.SetupOK || !terminalproto.ValidSetupJournal(applied.Journal) {
		t.Fatalf("apply: %+v", applied)
	}
	if data, _ := os.ReadFile(path); string(data) != "Be brief and plain.\n" {
		t.Fatalf("applied: %q", data)
	}
	undo := call(message("setup-fleet-000014", &terminalproto.SetupFleet{Op: terminalproto.SetupOpRollback, Journal: applied.Journal}))
	if undo.State != terminalproto.SetupOK {
		t.Fatalf("undo: %+v", undo)
	}
	if data, _ := os.ReadFile(path); string(data) != "Be brief.\n" {
		t.Fatalf("undone: %q", data)
	}
}

// Writing needs the machine's allow-apply opt-in as well as terminal access;
// reading needs terminal access only.
func TestSetupFleetRefusesWritesWithoutAllowApply(t *testing.T) {
	call, _, _ := setupConnector(t, allSetupFeatures, false)
	read := call(message("setup-fleet-000020", &terminalproto.SetupFleet{Op: terminalproto.SetupOpRead}))
	if read.State != terminalproto.SetupOK {
		t.Fatalf("read: %+v", read)
	}
	plan := call(message("setup-fleet-000021", &terminalproto.SetupFleet{Op: terminalproto.SetupOpPlan, Items: read.Items}))
	if plan.State != terminalproto.SetupRefused || plan.Reason != terminalproto.SetupReasonNotAllowed {
		t.Fatalf("plan: %+v", plan)
	}
	undo := call(message("setup-fleet-000022", &terminalproto.SetupFleet{Op: terminalproto.SetupOpRollback, Journal: "restore-fleet-x"}))
	if undo.Reason != terminalproto.SetupReasonNotAllowed {
		t.Fatalf("undo: %+v", undo)
	}
}

// An apply or undo cannot be stopped once it writes, so one that outlasts its
// answer keeps the setup slot until it really ends: no retry, read or other
// write runs beside it.
func TestSetupFleetApplyAndUndoKeepTheSlotUntilTheyEnd(t *testing.T) {
	item := terminalproto.SetupItem{Agent: "claude", Scope: "global", Kind: "instructions", Name: "CLAUDE.md", Format: "text", Content: "x\n"}
	item.SHA256 = terminalproto.SetupItemSHA256(item.Content)
	for _, op := range []*terminalproto.SetupFleet{
		{Op: terminalproto.SetupOpApply, Items: []terminalproto.SetupItem{item}, Fingerprint: strings.Repeat("0", 64), Label: "fleet-b1"},
		{Op: terminalproto.SetupOpRollback, Journal: "restore-fleet-x"},
	} {
		call, _, _ := setupConnector(t, allSetupFeatures, true)
		originalAfter := setupAnswerAfter
		t.Cleanup(func() { setupAnswerAfter = originalAfter })
		journals := t.TempDir()
		release := make(chan struct{})
		var once sync.Once
		// The operation's first step blocks, as a slow disk would.
		setupJournalDir = func() (string, error) {
			first := false
			once.Do(func() { first = true })
			if first {
				<-release
			}
			return journals, nil
		}
		// Only the blocked operation is meant to outlast its answer. The bound is
		// read when a request arrives, so the reads that follow get the real one:
		// held to 50 ms, a read on a loaded runner could answer timed out itself.
		setupAnswerAfter = 50 * time.Millisecond
		late := call(message("setup-fleet-000030", op))
		setupAnswerAfter = originalAfter
		if late.State != terminalproto.SetupFailed || late.Reason != terminalproto.SetupReasonTimedOut {
			t.Fatalf("%s that outlasted its answer: %+v", op.Op, late)
		}
		if again := call(message("setup-fleet-000031", op)); again.Reason != terminalproto.SetupReasonBusy {
			t.Fatalf("%s retried beside the running one: %+v", op.Op, again)
		}
		if read := call(message("setup-fleet-000032", &terminalproto.SetupFleet{Op: terminalproto.SetupOpRead})); read.Reason != terminalproto.SetupReasonBusy {
			t.Fatalf("a read beside a running %s: %+v", op.Op, read)
		}
		close(release)
		deadline := time.Now().Add(5 * time.Second)
		for id := 33; ; id++ {
			read := call(message("setup-fleet-0000"+strconv.Itoa(id), &terminalproto.SetupFleet{Op: terminalproto.SetupOpRead}))
			if read.State == terminalproto.SetupOK {
				break
			}
			if read.Reason != terminalproto.SetupReasonBusy || time.Now().After(deadline) {
				t.Fatalf("the slot was never freed after %s: %+v", op.Op, read)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
}

// A file too large for one frame is named, not sent, and does not block the
// small files beside it.
func TestSetupFleetReadNamesALargeFileItLeavesOut(t *testing.T) {
	call, _, home := setupConnector(t, allSetupFeatures, true)
	if err := os.WriteFile(filepath.Join(home, ".claude", "CLAUDE.md"), []byte(strings.Repeat("a line of text\n", 70*1024/15)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".codex"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".codex", "AGENTS.md"), []byte("Run the tests.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	read := call(message("setup-fleet-000030", &terminalproto.SetupFleet{Op: terminalproto.SetupOpRead}))
	if read.State != terminalproto.SetupOK || len(read.Items) != 1 || read.Items[0].Name != "AGENTS.md" {
		t.Fatalf("read: %+v", read.State)
	}
	if len(read.Files) != 1 || read.Files[0].Name != "CLAUDE.md" || read.Files[0].Agent != "claude" || read.Files[0].State != "blocked" || read.Files[0].Reason != terminalproto.SetupReasonTooLarge {
		t.Fatalf("files: %+v", read.Files)
	}
}

// A read with nothing but files too large to send is refused as too large, so
// the person is told to shorten them.
func TestSetupFleetReadWithOnlyALargeFileRefusesAsTooLarge(t *testing.T) {
	call, _, home := setupConnector(t, allSetupFeatures, true)
	if err := os.WriteFile(filepath.Join(home, ".claude", "CLAUDE.md"), []byte(strings.Repeat("a line of text\n", 70*1024/15)), 0o600); err != nil {
		t.Fatal(err)
	}
	read := call(message("setup-fleet-000031", &terminalproto.SetupFleet{Op: terminalproto.SetupOpRead}))
	if read.State != terminalproto.SetupRefused || read.Reason != terminalproto.SetupReasonTooLarge || len(read.Items) != 0 || len(read.Files) != 0 {
		t.Fatalf("read: %+v", read)
	}
}

// A file reet could not read beside one too large to send: the refusal names
// a file, since shortening the large one alone would not be the whole answer.
func TestSetupFleetReadWithALargeFileAndALinkRefusesNamingAFile(t *testing.T) {
	call, _, home := setupConnector(t, allSetupFeatures, true)
	if err := os.WriteFile(filepath.Join(home, ".claude", "CLAUDE.md"), []byte(strings.Repeat("a line of text\n", 70*1024/15)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".codex"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "elsewhere.md"), []byte("Run the tests.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(home, "elsewhere.md"), filepath.Join(home, ".codex", "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	read := call(message("setup-fleet-000032", &terminalproto.SetupFleet{Op: terminalproto.SetupOpRead}))
	if read.State != terminalproto.SetupRefused || read.Reason != terminalproto.SetupReasonNothing || read.Name == "" || len(read.Items) != 0 {
		t.Fatalf("read: %+v", read)
	}
}

// The housekeeping after a copy clears this machine's old fleet copy journals
// only: a journal of the person's own reet setup restore stays whatever its
// age, and so does a failed copy's journal that could not put a file back.
func TestSetupFleetApplyClearsOnlyOldFleetJournals(t *testing.T) {
	call, _, _ := setupConnector(t, allSetupFeatures, true)
	journals, err := setupJournalDir()
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().UTC().Add(-100 * 24 * time.Hour).Format(time.RFC3339)
	write := func(label, state, actionState string) string {
		path := filepath.Join(journals, "restore-"+label+"-20260101T000000Z-00000000.json")
		body := `{"schema_version":2,"snapshot_id":"` + label + `","plan_fingerprint":"test","state":"` + state + `","started_at":"` + old + `","finished_at":"` + old + `","actions":[{"destination":"/nowhere/` + label + `","state":"` + actionState + `"}]}`
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	own := write("setup-mine", "completed", "created")
	stuck := write("fleet-stuck", "failed", "rollback_failed")
	oldFleet := write("fleet-old", "completed", "created")
	read := call(message("setup-fleet-000040", &terminalproto.SetupFleet{Op: terminalproto.SetupOpRead}))
	items := read.Items
	items[0].Content = "Be brief and plain.\n"
	items[0].SHA256 = terminalproto.SetupItemSHA256(items[0].Content)
	plan := call(message("setup-fleet-000041", &terminalproto.SetupFleet{Op: terminalproto.SetupOpPlan, Items: items}))
	applied := call(message("setup-fleet-000042", &terminalproto.SetupFleet{Op: terminalproto.SetupOpApply, Items: items, Fingerprint: plan.Fingerprint, Label: "fleet-b9"}))
	if applied.State != terminalproto.SetupOK {
		t.Fatalf("apply: %+v", applied)
	}
	if _, err := os.Stat(oldFleet); !os.IsNotExist(err) {
		t.Fatalf("the old fleet copy journal should be gone: %v", err)
	}
	for _, path := range []string{own, stuck, filepath.Join(journals, applied.Journal+".json")} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("%s should remain: %v", path, err)
		}
	}
}
