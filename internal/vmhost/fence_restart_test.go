package vmhost

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestAFencedGuestStartedWithoutItsProxyRestartsWithIt(t *testing.T) {
	var ran [][]string
	old, oldPort, oldNames := execSelf, FencePort, PortNames
	execSelf = func(path string, args, env []string) error {
		ran = append(ran, append([]string{path}, env...))
		return nil
	}
	t.Cleanup(func() { execSelf, FencePort, PortNames = old, oldPort, oldNames })
	FencePort, PortNames = filepath.Join(t.TempDir(), "reet.1"), filepath.Join(t.TempDir(), "ports")
	for _, entry := range FenceEnv {
		name, _, _ := strings.Cut(entry, "=")
		t.Setenv(name, "")
	}
	// Not a fenced guest: nothing is set and nothing restarts.
	if err := RestartWithFenceEnv(); err != nil || len(ran) != 0 || os.Getenv("HTTPS_PROXY") != "" {
		t.Fatalf("outside a guest: %v %v", err, ran)
	}
	if err := os.WriteFile(FencePort, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := RestartWithFenceEnv(); err != nil || len(ran) != 1 {
		t.Fatalf("a guest without its proxy: %v %v", err, ran)
	}
	self, _ := os.Executable()
	if ran[0][0] != self || !slices.Contains(ran[0][1:], "HTTPS_PROXY=http://127.0.0.1:3128") {
		t.Fatalf("restarted as %v", ran[0])
	}
	// Run again with them, it carries on: a restart never loops.
	if err := RestartWithFenceEnv(); err != nil || len(ran) != 1 {
		t.Fatalf("a guest with its proxy restarted again: %v %v", err, ran)
	}
}
