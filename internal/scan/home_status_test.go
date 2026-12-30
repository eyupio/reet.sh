package scan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/filelock"
)

func TestHomeStatusSaysWhatIsSoAndWhatComesNext(t *testing.T) {
	says := func(config string, wantGood bool, text, next string) {
		t.Helper()
		if good, said, then := HomeStatus(config); good != wantGood || !strings.Contains(said, text) || !strings.Contains(then, next) || next == "" && then != "" {
			t.Fatalf("good=%v %q next=%q, want %v %q %q", good, said, then, wantGood, text, next)
		}
	}
	missing := filepath.Join(t.TempDir(), "agent.json")
	says(missing, false, "not connected", "Connect machine")
	if left, _ := os.ReadDir(filepath.Dir(missing)); len(left) != 0 {
		t.Fatal("asking wrote something", left)
	}
	if _, err := loadAgentConfig(missing); err == nil || !strings.Contains(err.Error(), "reet agent enroll") || strings.Contains(err.Error(), "lstat") {
		t.Fatal(err)
	}

	config, h := vmMachine(t)
	if Enrolled(missing) || !Enrolled(config) {
		t.Fatal("Enrolled is wrong")
	}
	says(config, false, "agent is stopped", "Start the agent")
	set := func(change func(*agentConfig)) {
		t.Helper()
		if err := editAgentConfig(config, func(c *agentConfig) error { change(c); return nil }); err != nil {
			t.Fatal(err)
		}
	}
	set(func(c *agentConfig) { c.Locked = true })
	says(config, false, "is locked", "Machine lock")
	set(func(c *agentConfig) { c.Locked, c.VMs = false, nil })

	running, err := filelock.Acquire(config + ".lock")
	if err != nil {
		t.Fatal(err)
	}
	defer running.Close()
	says(config, true, "agent running", "")
	set(func(c *agentConfig) { c.VMs = &vmSettings{On: true} })
	if err := os.Remove(h.Template()); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	says(config, false, "no template", "Prepare the template")
	if err := os.MkdirAll(filepath.Dir(h.Template()), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(h.Template(), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	says(config, true, "VMs on", "")
}
