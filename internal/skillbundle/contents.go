package skillbundle

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sort"
	"strings"
)

// ContentFile is an explicit upload, not a filesystem instruction. Data is never
// executed or expanded. Executable uses the same bit-presence semantics as Scan.
type ContentFile struct {
	Path       string `json:"path"`
	Data       []byte `json:"data"`
	Executable bool   `json:"executable"`
}

// PathError is a file whose path no bundle may hold, and what is wrong with it.
type PathError struct{ Path, Problem string }

func (e *PathError) Error() string { return "invalid skill file path " + e.Path + ": " + e.Problem }

// FromContents computes the same canonical identity as Scan, without filesystem
// access. It rejects ambiguous file/directory names and never normalizes bytes.
func FromContents(files []ContentFile) (Manifest, error) {
	return fromFiles(files, true)
}

// FromFiles retains the same bounded path, byte and executable-mode identity for
// typed library content that is not an Agent Skills bundle. Its caller validates
// the actual item format; a synthetic SKILL.md must never be required.
func FromFiles(files []ContentFile) (Manifest, error) {
	return fromFiles(files, false)
}

func fromFiles(files []ContentFile, requireSkill bool) (Manifest, error) {
	m := Manifest{SchemaVersion: SchemaVersion, Algorithm: Algorithm, ModeSemantics: ModeSemantics, Files: []File{}}
	invalid := errors.New("invalid skill bundle contents")
	if len(files) == 0 || len(files) > MaxFiles {
		return m, invalid
	}
	nodes := map[string]bool{}
	found := false
	for _, file := range files {
		if problem := pathProblem(file.Path, MaxPathBytes); problem != "" {
			return m, &PathError{file.Path, problem}
		}
		if strings.Count(file.Path, "/") > MaxDepth {
			return m, &PathError{file.Path, "it is inside too many folders"}
		}
		parts := strings.Split(file.Path, "/")
		for i := range parts {
			name := strings.Join(parts[:i+1], "/")
			directory := i < len(parts)-1
			if wasDirectory, ok := nodes[name]; ok {
				if !directory || !wasDirectory {
					return m, &PathError{file.Path, "it clashes with " + name}
				}
				continue
			}
			for seen := range nodes {
				if strings.EqualFold(seen, name) {
					return m, &PathError{file.Path, "it clashes with " + seen + ", as some machines take the two names for one"}
				}
			}
			nodes[name] = directory
			if len(nodes) > MaxEntries {
				return m, invalid
			}
		}
		m.TotalBytes += int64(len(file.Data))
		if m.TotalBytes > MaxBytes {
			return m, invalid
		}
		sum := sha256.Sum256(file.Data)
		m.Files = append(m.Files, File{Path: file.Path, Bytes: int64(len(file.Data)), Digest: hex.EncodeToString(sum[:]), Executable: file.Executable})
		found = found || file.Path == "SKILL.md"
	}
	if requireSkill && !found {
		return m, invalid
	}
	sort.Slice(m.Files, func(i, j int) bool { return m.Files[i].Path < m.Files[j].Path })
	m.Complete = true
	m.Digest = manifestDigest(m)
	return m, nil
}
