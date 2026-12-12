//go:build linux || darwin

package scan

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/skillbackup"
	"github.com/eyupio/reet.sh/internal/skillbundle"
	"github.com/eyupio/reet.sh/internal/skillimport"
)

func TestRecoverSkillAcrossHomes(t *testing.T) {
	a, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	b, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []struct {
		name string
		data string
		mode os.FileMode
	}{
		{"SKILL.md", "---\nname: audit\ndescription: Test fixture\n---\n", 0o600},
		{"check.sh", "#!/bin/sh\nexit 7\n", 0o700},
		{".env", "FAKE_TOKEN=not-for-recovery\n", 0o600},
	} {
		if err := os.WriteFile(filepath.Join(a, f.name), []byte(f.data), f.mode); err != nil {
			t.Fatal(err)
		}
	}
	observed, err := skillbundle.Scan(a, skillbundle.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	_, files, err := skillbundle.ReadContents(a, observed.Digest)
	if err != nil {
		t.Fatal(err)
	}
	excluded := []string{".env"}
	before, files, err := skillimport.Select(files, excluded)
	if err != nil {
		t.Fatal(err)
	}
	c := skillbackup.Copy{Version: 1, Name: "audit", Revision: "fixture", SavedAt: 1, Machine: "Studio", Digest: before.Digest, Excluded: excluded, Files: files}
	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(b, "copy.json")
	if err := os.WriteFile(file, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(a); err != nil {
		t.Fatal(err)
	}

	copy, err := OpenSkillRecovery(file)
	if err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(b, "audit")
	var preview bytes.Buffer
	if err := RecoverSkill(copy, to, "", &preview); err != nil {
		t.Fatal(err)
	}
	_, code, ok := strings.Cut(strings.TrimSpace(preview.String()), "--confirm ")
	if !ok || len(code) != 64 || !strings.Contains(preview.String(), "Excluded at capture:") {
		t.Fatalf("preview missing code or exclusions: %s", &preview)
	}
	if _, err := os.Lstat(to); !os.IsNotExist(err) {
		t.Fatalf("preview changed destination: %v", err)
	}
	other := filepath.Join(b, "other")
	if err := RecoverSkill(copy, other, code, &preview); err == nil {
		t.Fatal("used a preview for a different target")
	}
	if err := os.Symlink(other, to); err != nil {
		t.Fatal(err)
	}
	if err := RecoverSkill(copy, to, code, &preview); err == nil {
		t.Fatal("replaced a symlink")
	}
	if err := os.Remove(to); err != nil {
		t.Fatal(err)
	}
	copy.Files[0].Data = append(copy.Files[0].Data, 'x')
	if err := RecoverSkill(copy, to, code, &preview); err == nil {
		t.Fatal("recovered a tampered bundle")
	}
	copy, err = OpenSkillRecovery(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := RecoverSkill(copy, to, code, &preview); err != nil {
		t.Fatal(err)
	}
	after, err := skillbundle.Scan(to, skillbundle.Limits{})
	if err != nil || after.Digest != before.Digest {
		t.Fatalf("copy did not preserve the approved bytes and modes: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(to, ".env")); !os.IsNotExist(err) {
		t.Fatalf("excluded credential file was restored: %v", err)
	}
	if err := RecoverSkill(copy, to, code, &preview); err == nil {
		t.Fatal("replaced a recovered skill")
	}
}

func TestRecoverNeverReplacesALateDestination(t *testing.T) {
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(parent, "audit")
	files := []skillbundle.ContentFile{{Path: "SKILL.md", Data: []byte("---\nname: audit\ndescription: Local test.\n---\n")}}
	m, _, err := skillimport.Select(files, nil)
	if err != nil {
		t.Fatal(err)
	}
	c := skillbackup.Copy{Version: 1, Name: "audit", Revision: "saved", SavedAt: 1, Digest: m.Digest, Files: files}
	err = recoverSkill(c, to, "", io.Discard, func() error {
		return os.WriteFile(to, []byte("local contents"), 0o600)
	})
	if !errors.Is(err, errRecoveryOccupied) {
		t.Fatalf("expected occupied destination, got %v", err)
	}
	raw, err := os.ReadFile(to)
	if err != nil || string(raw) != "local contents" {
		t.Fatalf("changed the existing file: %q / %v", raw, err)
	}
	rows, err := os.ReadDir(parent)
	if err != nil || len(rows) != 1 {
		t.Fatalf("left staging files behind: %v / %v", rows, err)
	}
}
