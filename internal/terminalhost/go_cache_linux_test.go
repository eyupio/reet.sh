package terminalhost

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestGoCachePathsRespectConnectorAndGoEnv(t *testing.T) {
	home := t.TempDir()
	cfg := filepath.Join(home, "go-env")
	if err := os.WriteFile(cfg, []byte("GOCACHE=/config/cache\nGOPATH=/custom/go:/another/go\n"), 0600); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"GOENV": cfg, "GOCACHE": "/override/cache"}
	read := func(key string) string { return env[key] }
	build, modules := goCachePaths(home, read)
	if build != "/override/cache" || modules != "/custom/go/pkg/mod" {
		t.Fatalf("%q %q", build, modules)
	}
	delete(env, "GOCACHE")
	env["GOMODCACHE"] = "/modules"
	build, modules = goCachePaths(home, read)
	if build != "/config/cache" || modules != "/modules" {
		t.Fatalf("%q %q", build, modules)
	}
	env["GOCACHEPROG"] = "external"
	build, _ = goCachePaths(home, read)
	if build != "external" {
		t.Fatalf("%q", build)
	}
}

func TestGoCacheMeasuresSeparatelyAndBoundsTraversal(t *testing.T) {
	home := t.TempDir()
	cache := filepath.Join(home, "go-build")
	if err := os.MkdirAll(filepath.Join(cache, "ab"), 0700); err != nil {
		t.Fatal(err)
	}
	write := func(path string, total int) {
		t.Helper()
		if err := os.WriteFile(path, make([]byte, total), 0600); err != nil {
			t.Fatal(err)
		}
	}
	marker := []byte("This directory holds cached build artifacts from the Go build system.\n")
	if err := os.WriteFile(filepath.Join(cache, "README"), marker, 0600); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(cache, "ab", "artifact-d"), 180)
	outside := filepath.Join(home, "outside")
	write(outside, 2000)
	if err := os.Symlink(outside, filepath.Join(cache, "link")); err != nil {
		t.Fatal(err)
	}
	row := measureGoCache(context.Background(), home, "build", cache, 100)
	if row.State != "measured" || row.Bytes == nil || *row.Bytes != int64(180+len(marker)) {
		t.Fatalf("%+v", row)
	}
	row = measureGoCache(context.Background(), home, "build", cache, 1)
	if row.State != "partial" || row.Bytes == nil || *row.Bytes >= int64(180+len(marker)) {
		t.Fatalf("%+v", row)
	}
	mod := filepath.Join(home, "mod")
	if err := os.MkdirAll(filepath.Join(mod, "cache", "download"), 0700); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(mod, "cache", "download", "mod.zip"), 70)
	row = measureGoCache(context.Background(), home, "modules", mod, 100)
	if row.State != "measured" || row.Bytes == nil || *row.Bytes != 70 {
		t.Fatalf("%+v", row)
	}
	row = measureGoCache(context.Background(), home, "build", home, 100)
	if row.State != "unavailable" || row.Bytes != nil {
		t.Fatalf("%+v", row)
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatal(err)
	}
}
