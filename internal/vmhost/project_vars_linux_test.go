package vmhost

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/filelock"
)

const varsProjectA, varsProjectB = "project-00000000a", "project-00000000b"

func withVars(h *Host, project, names string) StartOptions {
	return StartOptions{Project: project, VarNames: names, VarsTemplate: h.TemplateID()}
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
	if p, n, _, err := h.VarsOf("a"); err != nil || p != project || n != names {
		t.Errorf("%s: recorded %q %q, %v; want %q %q", what, p, n, err, project, names)
	}
}

func TestAVMKeepsTheProjectOfItsVars(t *testing.T) {
	h, bin := standIns(t)
	wantVarsOf(t, h, "no VM", "", "")
	if _, err := h.StartWith("a", withVars(h, varsProjectA, "TOKEN")); err != nil {
		t.Fatal(err)
	}
	wantVarsOf(t, h, "made", varsProjectA, "TOKEN")
	before := args(t, bin, "qemu")
	if err := again(t, h, withVars(h, varsProjectB, "TOKEN")); !errors.Is(err, ErrOtherProject) {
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
	if err := again(t, h, withVars(h, varsProjectB, "TOKEN")); !errors.Is(err, ErrOtherProject) {
		t.Fatalf("started for another project: %v", err)
	}
	if err := again(t, h, withVars(h, varsProjectA, "OTHER,TOKEN")); err != nil {
		t.Fatal(err)
	}
	wantVarsOf(t, h, "again", varsProjectA, "OTHER,TOKEN")
	if strings.Contains(args(t, bin, "qemu")+args(t, bin, "qemu-img")+args(t, bin, "passt"), "TOKEN") {
		t.Error("a program was given a variable's name")
	}
	if err := os.WriteFile(filepath.Join(h.Dir, "a", "vm.json"), []byte(`{"name":`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := h.VarsOf("a"); err == nil {
		t.Error("a record that does not read is no VM without variables")
	}
}

// A project's first variable can come after its VM was made.
func TestAVMMadeBeforeItsProjectHadVarsTakesThem(t *testing.T) {
	h, _ := standIns(t)
	if _, err := h.StartWith("a", StartOptions{VarsTemplate: h.TemplateID()}); err != nil {
		t.Fatal(err)
	}
	if err := again(t, h, withVars(h, varsProjectA, "TOKEN")); err != nil {
		t.Fatal(err)
	}
	wantVarsOf(t, h, "started again", varsProjectA, "TOKEN")
}

func TestADiskWhoseReetKnowsNoVarsIsRefusedThem(t *testing.T) {
	h, bin := standIns(t)
	old := withVars(h, varsProjectA, "TOKEN")
	old.VarsTemplate = ""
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
	if err := again(t, h, withVars(h, varsProjectA, "TOKEN")); !errors.Is(err, ErrNoVars) || !strings.Contains(err.Error(), "reet agent vm prepare") {
		t.Fatalf("a kept VM: %v", err)
	}
	if _, err := h.StartWith("a", StartOptions{VarsTemplate: h.TemplateID()}); err != nil {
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
	if _, err := h.StartWith("a", withVars(h, varsProjectA, "TOKEN")); err != nil {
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
	if err := again(t, h, withVars(h, varsProjectA, "TOKEN")); !errors.Is(err, ErrNoVars) {
		t.Fatal(err)
	}
}

// The mark is of one template. Another put in its place by hand may hold a reet that hides nothing.
func TestATemplatePutThereSinceIsNotTheOneThatTakesVars(t *testing.T) {
	for what, replace := range map[string]func(h *Host, template string) error{
		"in its own place": func(h *Host, template string) error {
			return errors.Join(os.Remove(h.Template()), os.WriteFile(h.Template(), []byte("template"), 0o400))
		},
		"written into it": func(h *Host, template string) error {
			return errors.Join(os.Chmod(template, 0o600), os.WriteFile(template, []byte("another"), 0o600))
		},
	} {
		t.Run(what, func(t *testing.T) {
			h, _ := standIns(t)
			disk := filepath.Join(h.Dir, "made.qcow2")
			if err := os.WriteFile(disk, []byte("prepared"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := h.setTemplate(disk); err != nil {
				t.Fatal(err)
			}
			o := withVars(h, varsProjectA, "TOKEN")
			if err := replace(h, h.base()); err != nil {
				t.Fatal(err)
			}
			if _, err := h.StartWith("a", o); !errors.Is(err, ErrTemplateNoVars) {
				t.Fatal(err)
			}
			// Nor is a VM made from it now one that takes them later.
			if _, err := h.StartWith("a", StartOptions{VarsTemplate: o.VarsTemplate}); err != nil {
				t.Fatal(err)
			}
			if err := again(t, h, o); !errors.Is(err, ErrNoVars) {
				t.Fatal(err)
			}
		})
	}
	h, _ := standIns(t)
	if err := os.Remove(h.Template()); err != nil {
		t.Fatal(err)
	}
	if id := h.TemplateID(); id != "" {
		t.Errorf("no template is %q", id)
	}
}

// The guest is told before it asks for anything that variables are coming: by a port, with no name and no value.
func TestAGuestIsToldThatVarsAreComing(t *testing.T) {
	h, bin := standIns(t)
	if _, err := h.StartWith("a", StartOptions{VarsTemplate: h.TemplateID()}); err != nil {
		t.Fatal(err)
	}
	if got := args(t, bin, "qemu"); strings.Contains(got, "reet.2") {
		t.Fatalf("a VM with none: %s", got)
	}
	if err := again(t, h, withVars(h, varsProjectA, "TOKEN")); err != nil {
		t.Fatal(err)
	}
	if got := args(t, bin, "qemu"); !strings.Contains(got, "name=reet.2") || strings.Contains(got, "TOKEN") || strings.Contains(got, varsProjectA) {
		t.Fatalf("a VM with some: %s", got)
	}
}

// Started with variables is not given them: the guest has to say that it has them.
func TestAVMIsGivenItsVarsOnceItsGuestHasThem(t *testing.T) {
	h, _ := standIns(t)
	start := func(want bool, serve func() error) {
		t.Helper()
		if _, err := h.StartWith("a", withVars(h, varsProjectA, "TOKEN")); err != nil {
			t.Fatal(err)
		}
		if _, _, handed, err := h.VarsOf("a"); err != nil || handed {
			t.Errorf("before the hand-over: %v, %v", handed, err)
		}
		if err := serve(); (err == nil) != want {
			t.Errorf("the hand-over: %v", err)
		}
		if _, names, handed, err := h.VarsOf("a"); err != nil || handed != want || names != "TOKEN" {
			t.Errorf("after it: %q %v, %v; want %v", names, handed, err, want)
		}
		if err := h.Stop("a", 0); err != nil {
			t.Fatal(err)
		}
	}
	values := map[string]string{"TOKEN": "x", ProjectVarsName: "TOKEN"}
	guest := func(take func(net.Conn)) func() error {
		return func() error {
			l, err := net.Listen("unix", filepath.Join(h.Dir, "a", "chan.sock"))
			if err != nil {
				return err
			}
			defer l.Close()
			go func() {
				if conn, err := l.Accept(); err == nil {
					defer conn.Close()
					take(conn)
				}
			}()
			return h.GiveSignIns(t.Context(), "a", values)
		}
	}
	start(false, guest(func(net.Conn) {}))
	start(true, guest(func(conn net.Conn) { _, _ = takeSignIns(context.Background(), conn) }))
	// Given at the last start is not given at this one.
	start(false, guest(func(net.Conn) {}))
}

// Ending another VM can hold the machine's VMs for longer than a start waits for its turn. A guest that has its variables is
// not shut down for that: the wait ends with what asked for it.
func TestAHandOverWaitsForTheVMsLockUntilItsCallerGivesUp(t *testing.T) {
	h, _ := standIns(t)
	if _, err := h.StartWith("a", withVars(h, varsProjectA, "TOKEN")); err != nil {
		t.Fatal(err)
	}
	run, err := h.read("a")
	if err != nil {
		t.Fatal(err)
	}
	ordinary := lockWait
	t.Cleanup(func() { lockWait = ordinary })
	lockWait = 0 // any other caller is refused at once
	held, err := filelock.Acquire(filepath.Join(h.Dir, ".lock"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.lock(); err == nil {
		t.Fatal("the lock was not held")
	}
	time.AfterFunc(300*time.Millisecond, func() { held.Close() })
	if _, err := h.find(t.Context(), "a"); err != nil { // as a hand-over begins
		t.Error(err)
	}
	if held, err = filelock.Acquire(filepath.Join(h.Dir, ".lock")); err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(300*time.Millisecond, func() { held.Close() })
	if err := h.noteVarsHanded(t.Context(), run); err != nil {
		t.Error(err)
	}
	if _, _, handed, err := h.VarsOf("a"); err != nil || !handed {
		t.Errorf("not on record as handed: %v", err)
	}
	if held, err = filelock.Acquire(filepath.Join(h.Dir, ".lock")); err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := h.noteVarsHanded(ctx, run); err == nil {
		t.Error("it did not end with its caller")
	}
}
