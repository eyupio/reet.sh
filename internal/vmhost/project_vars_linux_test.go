package vmhost

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const varsProjectA, varsProjectB = "project-00000000a", "project-00000000b"

func withVars(project, names string) StartOptions {
	return StartOptions{Project: project, VarNames: names, TakesVars: true}
}

// again stops the VM a and starts it with o.
func again(t *testing.T, h *Host, o StartOptions) error {
	t.Helper()
	if err := h.Stop("a", 0); err != nil {
		t.Fatal(err)
	}
	_, err := h.StartWith("a", o)
	return err
}

func wantVarsOf(t *testing.T, h *Host, what, project, names string) {
	t.Helper()
	if p, n, err := h.VarsOf("a"); err != nil || p != project || n != names {
		t.Errorf("%s: recorded %q %q, %v; want %q %q", what, p, n, err, project, names)
	}
}

func TestAVMKeepsTheProjectOfItsVars(t *testing.T) {
	h, bin := standIns(t)
	wantVarsOf(t, h, "no VM", "", "")
	if _, err := h.StartWith("a", withVars(varsProjectA, "TOKEN")); err != nil {
		t.Fatal(err)
	}
	wantVarsOf(t, h, "made", varsProjectA, "TOKEN")
	before := args(t, bin, "qemu")
	if err := again(t, h, withVars(varsProjectB, "TOKEN")); !errors.Is(err, ErrOtherProject) {
		t.Fatalf("started for another project: %v", err)
	}
	if args(t, bin, "qemu") != before {
		t.Fatal("something was started for a refused VM")
	}
	wantVarsOf(t, h, "refused", varsProjectA, "TOKEN")
	// The project has none now: the VM is handed none, and is still that project's.
	if err := again(t, h, StartOptions{}); err != nil {
		t.Fatal(err)
	}
	wantVarsOf(t, h, "with none", varsProjectA, "")
	if err := again(t, h, withVars(varsProjectB, "TOKEN")); !errors.Is(err, ErrOtherProject) {
		t.Fatalf("started for another project: %v", err)
	}
	if err := again(t, h, withVars(varsProjectA, "OTHER,TOKEN")); err != nil {
		t.Fatal(err)
	}
	wantVarsOf(t, h, "again", varsProjectA, "OTHER,TOKEN")
	if strings.Contains(args(t, bin, "qemu")+args(t, bin, "qemu-img")+args(t, bin, "passt"), "TOKEN") {
		t.Error("a program was given a variable's name")
	}
	if err := os.WriteFile(filepath.Join(h.Dir, "a", "vm.json"), []byte(`{"name":`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := h.VarsOf("a"); err == nil {
		t.Error("a record that does not read is no VM without variables")
	}
}

// A project's first variable can come after its VM was made.
func TestAVMMadeBeforeItsProjectHadVarsTakesThem(t *testing.T) {
	h, _ := standIns(t)
	if _, err := h.StartWith("a", StartOptions{TakesVars: true}); err != nil {
		t.Fatal(err)
	}
	if err := again(t, h, withVars(varsProjectA, "TOKEN")); err != nil {
		t.Fatal(err)
	}
	wantVarsOf(t, h, "started again", varsProjectA, "TOKEN")
}

func TestADiskWhoseReetKnowsNoVarsIsRefusedThem(t *testing.T) {
	h, bin := standIns(t)
	old := withVars(varsProjectA, "TOKEN")
	old.TakesVars = false
	if _, err := h.StartWith("a", old); !errors.Is(err, ErrTemplateNoVars) || !strings.Contains(err.Error(), "reet agent vm prepare") {
		t.Fatalf("a new VM: %v", err)
	}
	if args(t, bin, "qemu-img") != "" || args(t, bin, "qemu") != "" {
		t.Fatal("something was made for a refused VM")
	}
	if _, err := h.StartWith("a", StartOptions{}); err != nil {
		t.Fatal(err)
	}
	// Only the disk's own mark counts, not that of the template since.
	if err := again(t, h, withVars(varsProjectA, "TOKEN")); !errors.Is(err, ErrNoVars) || !strings.Contains(err.Error(), "reet agent vm prepare") {
		t.Fatalf("a kept VM: %v", err)
	}
	if _, err := h.StartWith("a", StartOptions{TakesVars: true}); err != nil {
		t.Fatalf("with no variables: %v", err)
	}
}

// olderRecord is vm.json as a reet from before variables reads and writes it.
type olderRecord struct {
	Name        string            `json:"name"`
	Base        string            `json:"base"`
	QEMUPid     int               `json:"qemuPid"`
	QEMUStart   uint64            `json:"qemuStart"`
	PasstPid    int               `json:"passtPid"`
	PasstStart  uint64            `json:"passtStart"`
	StartedAt   time.Time         `json:"startedAt"`
	Fenced      bool              `json:"fenced,omitempty"`
	Fenceable   bool              `json:"fenceable,omitempty"`
	EgressPid   int               `json:"egressPid,omitempty"`
	EgressStart uint64            `json:"egressStart,omitempty"`
	Fakes       map[string]string `json:"fakes,omitempty"`
}

func TestAnOlderReetReadsTheRecordOfAVMWithVars(t *testing.T) {
	h, _ := standIns(t)
	if _, err := h.StartWith("a", withVars(varsProjectA, "TOKEN")); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(h.Dir, "a", "vm.json")
	b, err := os.ReadFile(path)
	var older olderRecord
	if err != nil || json.Unmarshal(b, &older) != nil || older.Name != "a" || older.QEMUPid == 0 {
		t.Fatalf("an older reet reads %+v, %v", older, err)
	}
	// One that started it since has left the marks out, and this reet does not guess them.
	if b, err = json.Marshal(older); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := again(t, h, withVars(varsProjectA, "TOKEN")); !errors.Is(err, ErrNoVars) {
		t.Fatal(err)
	}
}
