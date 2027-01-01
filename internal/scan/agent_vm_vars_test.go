package scan

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/filelock"
	"github.com/eyupio/reet.sh/internal/projectvars"
	"github.com/eyupio/reet.sh/internal/terminalhost"
	"github.com/eyupio/reet.sh/internal/terminalproto"
	"github.com/eyupio/reet.sh/internal/vmhost"
)

const (
	vmProjectA = "project-00000000a"
	vmProjectB = "project-00000000b"
	vmMarker   = "reet-marker-7f3a9c21d4"
	vmTooOld   = "reet agent vm prepare"
)

// varsMachine is a machine with VMs on, one sign-in A_KEY, a template that takes variables, and TOKEN and SITE of project A.
// handed is what each VM's guest was served, and run asks for a VM as a controller does.
type varsMachine struct {
	config string
	h      *vmhost.Host
	store  projectvars.Store
	handed []map[string]string
}

// templated puts a template on the machine and says which it is.
func templated(t *testing.T, h *vmhost.Host) string {
	t.Helper()
	if err := errors.Join(os.MkdirAll(h.Dir, 0o700), os.WriteFile(h.Template(), nil, 0o600)); err != nil {
		t.Fatal(err)
	}
	return h.TemplateID()
}

// noteTaken records, as vmhost.Serve does, that the VM's guest said it has what it was handed.
func noteTaken(t *testing.T, h *vmhost.Host, name string) {
	t.Helper()
	path := filepath.Join(h.Dir, name, "vm.json")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.TrimSuffix(string(b), "}")+`,"varsHanded":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
}

func newVarsMachine(t *testing.T) *varsMachine {
	t.Helper()
	onLinux(t)
	m := &varsMachine{}
	m.config, m.h = vmMachine(t)
	m.store = projectvars.Beside(m.config)
	vmOK(t, m.config, "on")
	typed(t, "one")
	vmOK(t, m.config, "signin", "set", "A_KEY")
	if err := editAgentConfig(m.config, func(c *agentConfig) error { c.VMs.TemplateVars = templated(t, m.h); return nil }); err != nil {
		t.Fatal(err)
	}
	m.put(t, vmProjectA, "TOKEN", vmMarker+"-a")
	m.put(t, vmProjectA, "SITE", vmMarker+"-site")
	vmServe = func(_ context.Context, h *vmhost.Host, name string, values map[string]string, _ func() (vmhost.Enrolment, error)) (vmhost.Served, error) {
		m.handed = append(m.handed, maps.Clone(values))
		noteTaken(t, h, name)
		return vmhost.Served{Enrolled: true}, nil
	}
	return m
}

func (m *varsMachine) put(t *testing.T, project, name, value string) {
	t.Helper()
	if err := m.store.Put(project, projectvars.Variable{Name: name, Value: value, Real: true}); err != nil {
		t.Fatal(err)
	}
}

func (m *varsMachine) run(t *testing.T, req terminalproto.VMMake) terminalproto.VMMakeResult {
	t.Helper()
	r := vmMake(m.config, "test")(t.Context(), req)
	if _, err := terminalproto.Encode(terminalproto.Message{Version: terminalproto.Version, RequestID: "vm-request-0000001", Generation: 1, Body: r}); err != nil {
		t.Fatalf("an answer the controller would refuse: %+v", r)
	}
	if strings.Contains(r.Detail, vmMarker) {
		t.Fatalf("an answer holds a value: %+v", r)
	}
	return r
}

// gets runs req, which must succeed, and checks all that its guest was handed.
func (m *varsMachine) gets(t *testing.T, req terminalproto.VMMake, want map[string]string) {
	t.Helper()
	m.handed = nil
	if r := m.run(t, req); r != (terminalproto.VMMakeResult{Booted: true}) {
		t.Fatalf("%+v: %+v", req, r)
	}
	if len(m.handed) != 1 {
		t.Fatalf("%+v: handed %d times", req, len(m.handed))
	}
	wantHanded(t, m.handed[0], want)
}

func wantHanded(t *testing.T, got, want map[string]string) {
	t.Helper()
	got = maps.Clone(got)
	delete(got, vmGitName)
	delete(got, vmGitEmail)
	if !maps.Equal(got, want) {
		t.Fatalf("handed %v, want %v", got, want)
	}
}

// refuses runs req, which must be refused with says, and with no VM left running.
func (m *varsMachine) refuses(t *testing.T, req terminalproto.VMMake, says ...string) {
	t.Helper()
	m.handed = nil
	r := m.run(t, req)
	if r.Reason != terminalproto.VMMakeFailed || slices.ContainsFunc(says, func(s string) bool { return !strings.Contains(r.Detail, s) }) {
		t.Fatalf("%+v: %+v, want %q", req, r, says)
	}
	vms, err := m.h.List()
	if err != nil || slices.ContainsFunc(vms, func(vm vmhost.VM) bool { return vm.Running }) || len(m.handed) != 0 {
		t.Fatalf("%+v: refused, and left %+v, %v, handed %v", req, vms, err, m.handed)
	}
}

func (m *varsMachine) stop(t *testing.T, name string) {
	t.Helper()
	if err := m.h.Stop(name, 0); err != nil {
		t.Fatal(err)
	}
}

func TestAVMIsHandedItsProjectsVars(t *testing.T) {
	m := newVarsMachine(t)
	made := terminalproto.VMMake{Name: "vm-a", Project: vmProjectA, VarNames: "TOKEN"}
	first := map[string]string{"A_KEY": "one", "TOKEN": vmMarker + "-a", vmhost.ProjectVarsName: "TOKEN"}
	m.gets(t, made, first)
	if saved := loaded(t, m.config).VMs.SignIns; len(saved) != 1 {
		t.Fatalf("kept as the machine's sign-ins: %v", len(saved))
	}
	// The project's value wins a name that the machine's sign-ins have too.
	m.stop(t, "vm-a")
	m.put(t, vmProjectA, "A_KEY", vmMarker+"-key")
	wake := made
	wake.Again, wake.VarNames = true, "A_KEY,TOKEN"
	m.put(t, vmProjectA, "TOKEN", vmMarker+"-replaced")
	m.gets(t, wake, map[string]string{"A_KEY": vmMarker + "-key", "TOKEN": vmMarker + "-replaced", vmhost.ProjectVarsName: "A_KEY,TOKEN"})
	// One that is here and not listed was in none of these: SITE.

	// The project has none now.
	m.stop(t, "vm-a")
	m.gets(t, terminalproto.VMMake{Name: "vm-a", Again: true}, map[string]string{"A_KEY": "one"})
}

func TestAVMsVarsAreItsOwnProjects(t *testing.T) {
	m := newVarsMachine(t)
	m.put(t, vmProjectB, "TOKEN", vmMarker+"-b")
	b := map[string]string{"A_KEY": "one", "TOKEN": vmMarker + "-b", vmhost.ProjectVarsName: "TOKEN"}
	m.gets(t, terminalproto.VMMake{Name: "vm-b", Project: vmProjectB, VarNames: "TOKEN"}, b)
	// A VM that runs with none, or with another project's, is not said to have these.
	m.handed = nil
	if r := m.run(t, terminalproto.VMMake{Name: "vm-b", Again: true, Project: vmProjectA, VarNames: "TOKEN"}); !strings.Contains(r.Detail, "already running") || len(m.handed) != 0 {
		t.Fatalf("%+v, handed %v", r, m.handed)
	}
	if r := m.run(t, terminalproto.VMMake{Name: "vm-b", Again: true, Project: vmProjectB, VarNames: "TOKEN"}); r != (terminalproto.VMMakeResult{}) || len(m.handed) != 0 {
		t.Fatalf("its own, while it runs: %+v", r)
	}
	m.stop(t, "vm-b")
	m.refuses(t, terminalproto.VMMake{Name: "vm-b", Again: true, Project: vmProjectA, VarNames: "TOKEN"}, "another project")
	// By hand, it is still that project's, with the values as they are now.
	m.put(t, vmProjectB, "TOKEN", vmMarker+"-b2")
	m.handed = nil
	out := vmOK(t, m.config, "start", "vm-b")
	b["TOKEN"] = vmMarker + "-b2"
	wantHanded(t, m.handed[0], b)
	if strings.Contains(out, vmMarker) || !strings.Contains(out, "Handed over: A_KEY, TOKEN.\n") {
		t.Fatalf("said %q", out)
	}
	// One that the owner makes by hand is nobody's.
	m.handed = nil
	vmOK(t, m.config, "start", "mine")
	wantHanded(t, m.handed[0], map[string]string{"A_KEY": "one"})
	if r := m.run(t, terminalproto.VMMake{Name: "mine", Again: true, Project: vmProjectA, VarNames: "TOKEN"}); r.Reason != terminalproto.VMMakeFailed || !strings.Contains(r.Detail, "already running") {
		t.Fatalf("one that runs without them: %+v", r)
	}
}

func TestAVMWhoseVarsCannotBeGivenIsNotStarted(t *testing.T) {
	made := terminalproto.VMMake{Name: "vm-a", Project: vmProjectA, VarNames: "TOKEN"}
	keep := func(t *testing.T, m *varsMachine) {
		if r := m.run(t, made); r != (terminalproto.VMMakeResult{Booted: true}) {
			t.Fatal(r)
		}
		m.stop(t, "vm-a")
	}
	for what, c := range map[string]struct {
		names string
		spoil func(*testing.T, *varsMachine)
		says  []string
	}{
		"one missing": {"GONE,TOKEN", nil, []string{"no value for GONE"}},
		"none there":  {"TOKEN", func(t *testing.T, m *varsMachine) { _ = m.store.Remove(vmProjectA, "") }, []string{"no value for TOKEN"}},
		"a loose file": {"TOKEN", func(t *testing.T, m *varsMachine) {
			if err := os.Chmod(filepath.Join(m.store.Dir, vmProjectA+".json"), 0o644); err != nil {
				t.Fatal(err)
			}
		}, []string{"private to you"}},
		"a name refused since": {"CODEX_API_KEY", func(t *testing.T, m *varsMachine) {
			if err := os.WriteFile(filepath.Join(m.store.Dir, vmProjectA+".json"), []byte(`[{"name":"CODEX_API_KEY","value":"`+vmMarker+`","real":true}]`), 0o600); err != nil {
				t.Fatal(err)
			}
		}, []string{"A project cannot set CODEX_API_KEY"}},
		"more than may be handed": {"SITE,TOKEN", func(t *testing.T, m *varsMachine) {
			if err := editAgentConfig(m.config, func(c *agentConfig) error {
				for i := range vmhost.MaxSignIns - 2 {
					c.VMs.SignIns["B_KEY_"+string(rune('A'+i))] = "x"
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		}, []string{"TOKEN", "16"}},
	} {
		t.Run(what, func(t *testing.T) {
			m := newVarsMachine(t)
			keep(t, m)
			if c.spoil != nil {
				c.spoil(t, m)
			}
			m.refuses(t, terminalproto.VMMake{Name: "vm-new", Project: vmProjectA, VarNames: c.names}, c.says...)
			if _, err := os.Lstat(filepath.Join(m.h.Dir, "vm-new")); !errors.Is(err, fs.ErrNotExist) {
				t.Fatal("a refused VM was left:", err)
			}
			m.refuses(t, terminalproto.VMMake{Name: "vm-a", Again: true, Project: vmProjectA, VarNames: c.names}, c.says...)
		})
	}
	// By hand too, where what a removal leaves to do is said, and only for one.
	m := newVarsMachine(t)
	const removed = "removed on purpose"
	keep(t, m)
	file := filepath.Join(m.store.Dir, vmProjectA+".json")
	if err := os.Chmod(file, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := vm(t, m.config, "start", "vm-a"); err == nil || strings.Contains(err.Error(), removed) {
		t.Fatal(err)
	}
	m = newVarsMachine(t)
	keep(t, m)
	if err := m.store.Remove(vmProjectA, "TOKEN"); err != nil {
		t.Fatal(err)
	}
	if _, err := vm(t, m.config, "start", "vm-a"); err == nil || !strings.Contains(err.Error(), "TOKEN") || !strings.Contains(err.Error(), "on Machines") || strings.Contains(err.Error(), vmMarker) {
		t.Fatal(err)
	}
}

// As many as may be handed are, where one replaces a sign-in.
func TestAVarInPlaceOfASignInTakesNoRoom(t *testing.T) {
	m := newVarsMachine(t)
	m.put(t, vmProjectA, "A_KEY", vmMarker+"-key")
	if err := editAgentConfig(m.config, func(c *agentConfig) error {
		for i := range vmhost.MaxSignIns - 2 {
			c.VMs.SignIns["B_KEY_"+string(rune('A'+i))] = "x"
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if r := m.run(t, terminalproto.VMMake{Name: "vm-a", Project: vmProjectA, VarNames: "A_KEY,TOKEN"}); r != (terminalproto.VMMakeResult{Booted: true}) {
		t.Fatal(r)
	}
}

func TestATemplateWhoseReetKnowsNoVarsIsRefusedThem(t *testing.T) {
	m := newVarsMachine(t)
	old := func(c *agentConfig) error { c.VMs.TemplateVars = ""; return nil }
	if err := editAgentConfig(m.config, old); err != nil {
		t.Fatal(err)
	}
	made := terminalproto.VMMake{Name: "vm-a", Project: vmProjectA, VarNames: "TOKEN"}
	m.refuses(t, made, vmTooOld)
	if r := m.run(t, terminalproto.VMMake{Name: "vm-a"}); r != (terminalproto.VMMakeResult{Booted: true}) {
		t.Fatal(r)
	}
	m.stop(t, "vm-a")
	preparing(t)
	vmOK(t, m.config, "prepare")
	if loaded(t, m.config).VMs.TemplateVars != m.h.TemplateID() {
		t.Fatal("a template made by this reet does not say that it takes variables")
	}
	made.Again = true
	m.refuses(t, made, vmTooOld)
	// Its work is reached all the same, with none asked for and by hand.
	if r := m.run(t, terminalproto.VMMake{Name: "vm-a", Again: true}); r != (terminalproto.VMMakeResult{Booted: true}) {
		t.Fatal(r)
	}
	m.stop(t, "vm-a")
	m.refuses(t, made, vmTooOld)
	vmOK(t, m.config, "start", "vm-a")
}

// A VM made before its machine was fenced is handed a stand-in from then on, whoever starts it.
func TestAVMFencedLaterIsHandedAStandIn(t *testing.T) {
	m := newFencedVars(t)
	vmOK(t, m.config, "fence", "off")
	made := fencedMake("vm-a", "TOKEN")
	if r := m.run(t, made); r != (terminalproto.VMMakeResult{Booted: true}) || len(m.handed) != 1 || m.handed[0]["TOKEN"] != vmRouted {
		t.Fatalf("%+v, handed %d times", r, len(m.handed))
	}
	m.stop(t, "vm-a")
	vmOK(t, m.config, "fence", "on")
	made.Again = true
	handed, _ := m.fencedStart(t, made)
	m.stop(t, "vm-a")
	m.handed = nil
	vmOK(t, m.config, "start", "vm-a")
	if len(m.handed) != 1 || m.handed[0]["TOKEN"] != handed["TOKEN"] || strings.Contains(handed["TOKEN"], "marker") {
		t.Fatalf("handed %q, then %v", handed["TOKEN"], m.handed)
	}
}

// It would run without them and say nothing.
func TestAVMStartedByHandThatDoesNotTakeItsVarsIsShutDown(t *testing.T) {
	m := newVarsMachine(t)
	if r := m.run(t, terminalproto.VMMake{Name: "vm-a", Project: vmProjectA, VarNames: "TOKEN"}); r != (terminalproto.VMMakeResult{Booted: true}) {
		t.Fatal(r)
	}
	m.stop(t, "vm-a")
	vmServe = func(context.Context, *vmhost.Host, string, map[string]string, func() (vmhost.Enrolment, error)) (vmhost.Served, error) {
		return vmhost.Served{}, context.DeadlineExceeded
	}
	if _, err := vm(t, m.config, "start", "vm-a"); err == nil || !strings.Contains(err.Error(), "did not take") {
		t.Fatal(err)
	}
	if vms, err := m.h.List(); err != nil || len(vms) != 1 || vms[0].Running {
		t.Fatalf("%+v, %v", vms, err)
	}
}

// The value is in the machine's own store, and in nothing else that a VM's life writes: its folder, its record, its console
// and logs, the enrolment, or a program's arguments, which the stand-ins write down.
func TestAVMsVarsAreLeftNowhereOnItsHost(t *testing.T) {
	m := newVarsMachine(t)
	seen := filepath.Join(t.TempDir(), "seen")
	for _, program := range []*string{&m.h.QEMU, &m.h.Passt} {
		body, err := os.ReadFile(*program)
		if err != nil {
			t.Fatal(err)
		}
		noted := "#!/bin/sh\n{ echo \"$@\"; env; } >> '" + seen + "'\n" + strings.TrimPrefix(string(body), "#!/bin/sh\n")
		if err := os.WriteFile(*program, []byte(noted), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	made := terminalproto.VMMake{Name: "vm-a", Project: vmProjectA, VarNames: "SITE,TOKEN"}
	m.gets(t, made, map[string]string{"A_KEY": "one", "TOKEN": vmMarker + "-a", "SITE": vmMarker + "-site", vmhost.ProjectVarsName: "SITE,TOKEN"})
	m.stop(t, "vm-a")
	out := vmOK(t, m.config, "start", "vm-a") + vmOK(t, m.config, "status")
	if strings.Contains(out, vmMarker) {
		t.Fatalf("said %q", out)
	}
	if b, err := os.ReadFile(seen); err != nil || len(b) == 0 {
		t.Fatal("the programs were not run:", err)
	}
	for _, dir := range []string{m.h.Dir, filepath.Dir(m.config), filepath.Dir(seen)} {
		if err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() || filepath.Dir(path) == m.store.Dir {
				return err
			}
			if b, err := os.ReadFile(path); err != nil || bytes.Contains(b, []byte(vmMarker)) {
				t.Errorf("%s holds a value, or cannot be read: %v", path, err)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
}

// The guest keeps the names of its project's variables for its sessions, and nothing of the last boot's.
func TestTheGuestKeepsWhichOfItsValuesAreVars(t *testing.T) {
	file, said := takes(t, map[string]string{"A_KEY": "one", "TOKEN": vmMarker, vmhost.ProjectVarsName: "TOKEN", "REET_EGRESS_CA": "x"})
	b, err := os.ReadFile(file)
	if err != nil || string(b) != `{"A_KEY":"one","REET_PROJECT_VARS":"TOKEN","TOKEN":"`+vmMarker+`"}`+"\n" {
		t.Fatalf("the guest's file: %s %v", b, err)
	}
	if said != "REET-VM: sign-ins A_KEY TOKEN\n" {
		t.Fatalf("the guest said %q", said)
	}
	port := filepath.Join(t.TempDir(), "port")
	if err := os.WriteFile(port, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	terminalhost.GuestPathsForTest(file, port)
	t.Cleanup(terminalhost.LeaveGuestPathsForTest)
	if vars, err := terminalhost.HandedVars(t.Context()); err != nil || len(vars) != 1 || vars[0].Name != "TOKEN" || vars[0].Value != vmMarker {
		t.Fatalf("its sessions read %v, %v", vars, err)
	}
	if signIns := terminalhost.HandedEnv([]string{"PATH=/bin"}); !slices.Equal(signIns, []string{"A_KEY=one"}) {
		t.Fatalf("its agents are given %d sign-ins", len(signIns))
	}
	// As many as there can be, at their longest, still make a file that its reader takes (terminalhost.handedSignIns).
	full := map[string]string{}
	for i := range vmhost.MaxSignIns {
		full["KEY_"+string(rune('A'+i))] = strings.Repeat("<", 8192)
	}
	file, _ = takes(t, full)
	if info, err := os.Stat(file); err != nil || info.Size() > 512<<10 {
		t.Fatalf("the guest's file: %+v, %v", info, err)
	}
}

// A VM that runs is said to have a project's variables only where each that is asked for is on record as handed over.
func TestARunningVMIsNotSaidToHaveVarsItWasNotGiven(t *testing.T) {
	m := newVarsMachine(t)
	wake := terminalproto.VMMake{Name: "vm-a", Again: true, Project: vmProjectA, VarNames: "SITE,TOKEN"}
	refused := func(what, name string) {
		t.Helper()
		m.handed = nil
		want := vmFailed("vm-a is already running and has not been given this project's variable " + name + ". If it is still starting, try again in a minute. If not, stop it and then start it on Machines in reet, which offers that after about five minutes.")
		if r := m.run(t, wake); r != want || len(m.handed) != 0 {
			t.Errorf("%s: %+v, handed %v", what, r, m.handed)
		}
	}
	m.gets(t, terminalproto.VMMake{Name: "vm-a", Project: vmProjectA, VarNames: "TOKEN"}, map[string]string{"A_KEY": "one", "TOKEN": vmMarker + "-a", vmhost.ProjectVarsName: "TOKEN"})
	refused("with one of two", "SITE")
	m.stop(t, "vm-a")
	m.gets(t, terminalproto.VMMake{Name: "vm-a", Again: true}, map[string]string{"A_KEY": "one"})
	refused("with none, for its own project", "SITE")
	// Its host's reet ended after the start and before the hand-over.
	m.stop(t, "vm-a")
	if _, err := m.h.StartWith("vm-a", vmhost.StartOptions{Project: vmProjectA, VarNames: "SITE,TOKEN"}); err != nil {
		t.Fatal(err)
	}
	refused("whose hand-over never was", "SITE")
	// Asked for again while the first start is still handing them over.
	m.stop(t, "vm-a")
	serve, during := vmServe, false
	vmServe = func(ctx context.Context, h *vmhost.Host, name string, values map[string]string, enrol func() (vmhost.Enrolment, error)) (vmhost.Served, error) {
		during = true
		refused("during a hand-over", "SITE")
		return serve(ctx, h, name, values, enrol)
	}
	if r := m.run(t, wake); r != (terminalproto.VMMakeResult{Booted: true}) || !during {
		t.Fatalf("%+v, %v", r, during)
	}
	if r := m.run(t, wake); r != (terminalproto.VMMakeResult{}) {
		t.Errorf("one that has them: %+v", r)
	}
}

// Packing a folder takes minutes. What is handed is what the project has once that is done.
func TestAVarChangedWhileAFolderIsPackedIsNotHandedAsItWas(t *testing.T) {
	for what, change := range map[string]func(*testing.T, *varsMachine){
		"replaced": func(t *testing.T, m *varsMachine) { m.put(t, vmProjectA, "TOKEN", vmMarker+"-new") },
		"removed": func(t *testing.T, m *varsMachine) {
			if err := m.store.Remove(vmProjectA, "TOKEN"); err != nil {
				t.Error(err)
			}
		},
	} {
		packedVar(t, what, change, newVarsMachine)
		packedVar(t, what+", in a fenced VM", change, newFencedVars)
	}
}

func packedVar(t *testing.T, what string, change func(*testing.T, *varsMachine), machine func(*testing.T) *varsMachine) {
	t.Run(what, func(t *testing.T) {
		m := machine(t)
		dir := filepath.Join(loaded(t, m.config).Home, "work")
		if err := errors.Join(os.MkdirAll(dir, 0o700), os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a"), 0o600)); err != nil {
			t.Fatal(err)
		}
		// The start packs, then waits for the machine's VMs, which are held here until the change is made.
		held, err := filelock.Acquire(filepath.Join(m.h.Dir, ".lock"))
		if err != nil {
			t.Fatal(err)
		}
		changed, answered := make(chan struct{}), make(chan struct{})
		go func() {
			defer close(changed)
			defer held.Close()
			for {
				if packed, _ := filepath.Glob(filepath.Join(m.h.Dir, ".copy-*", "out.raw")); len(packed) > 0 {
					break
				}
				select {
				case <-answered: // before it packed, which the test says below
					return
				case <-time.After(10 * time.Millisecond):
				}
			}
			change(t, m)
		}()
		r := m.run(t, terminalproto.VMMake{Name: "vm-a", Project: vmProjectA, VarNames: "TOKEN", Copy: &terminalproto.VMCopy{Dir: dir, Name: "work"}})
		close(answered)
		<-changed
		if strings.HasPrefix(what, "replaced") {
			if r != (terminalproto.VMMakeResult{Booted: true}) || len(m.handed) != 1 || m.handed[0]["TOKEN"] != vmMarker+"-new" {
				t.Fatalf("%+v, handed %v", r, m.handed)
			}
			return
		}
		if !strings.Contains(r.Detail, "no value for TOKEN") || len(m.handed) != 0 {
			t.Fatalf("%+v, handed %v", r, m.handed)
		}
		if _, err := os.Lstat(filepath.Join(m.h.Dir, "vm-a")); !errors.Is(err, fs.ErrNotExist) {
			t.Fatal("a refused VM was left:", err)
		}
	})
}
