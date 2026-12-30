package api

import (
	"bytes"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/eyupio/reet.sh/internal/ownfolders"
	"github.com/eyupio/reet.sh/internal/skillbundle"
	"github.com/eyupio/reet.sh/internal/skillimport"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const (
	// ownCopyFilesBodyLimit bounds a copy upload: base64 expands 2 MiB, and
	// the rest bounds the paths and JSON around it.
	ownCopyFilesBodyLimit = 4 << 20
	// ownCopyDiffMaxBytes bounds one rendered text diff.
	ownCopyDiffMaxBytes = 64 << 10
)

type ownCopyChange struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"`
	Binary bool   `json:"binary,omitempty"`
	Diff   string `json:"diff,omitempty"`
}

type ownCopyComparisonResponse struct {
	State           string          `json:"state"`
	Error           string          `json:"error,omitempty"`
	Folder          string          `json:"folder"`
	Name            string          `json:"name"`
	CopyDigest      string          `json:"copyDigest,omitempty"`
	LibraryRevision string          `json:"libraryRevision,omitempty"`
	LibraryDigest   string          `json:"libraryDigest,omitempty"`
	Changes         []ownCopyChange `json:"changes"`
}

func ownCopyArgs(w http.ResponseWriter, agentID, folder, name string) bool {
	if !terminalproto.ValidID(agentID) {
		writeErrCode(w, 400, errInvalidArgument, "agentId", "Choose a machine.", "")
		return false
	}
	if !ownfolders.Has(folder) {
		writeErrCode(w, 400, errInvalidArgument, "folder", "That is not an agent's own skills folder.", "")
		return false
	}
	if !ownfolders.ValidName(name) {
		writeErrCode(w, 400, errInvalidArgument, "name", "That is not a plain skill name.", "")
		return false
	}
	return true
}

func writeOwnCopyError(w http.ResponseWriter, err error) {
	var refused store.ErrOwnCopyRemovalRefused
	switch {
	case errors.Is(err, store.ErrNoSuchMachine):
		writeErrCode(w, 404, errMachineNotFound, "agentId", err.Error(), "")
	case errors.As(err, &refused):
		writeErrCode(w, 409, errConflict, "", err.Error(), "")
	case err != nil:
		writeFault(w, "could not ask the machine for that change", err)
	}
}

// compareOwnCopy asks a machine for one copy's files so the person can compare
// them with the library's.
func (s *server) compareOwnCopy(w http.ResponseWriter, r *http.Request) {
	var in struct {
		AgentID string `json:"agentId"`
		Folder  string `json:"folder"`
		Name    string `json:"name"`
	}
	if !decodeLenientJSON(w, r, &in) {
		return
	}
	if !ownCopyArgs(w, in.AgentID, in.Folder, in.Name) {
		return
	}
	if err := s.st.RequestOwnCopyReadFor(s.uid(r), in.AgentID, in.Folder, in.Name, time.Now()); err != nil {
		writeOwnCopyError(w, err)
		return
	}
	s.eventRequest(r, "sync-skills-compare-copy", "", map[string]string{"agent": in.AgentID, "folder": in.Folder, "name": in.Name})
	writeJSON(w, 202, map[string]string{"folder": in.Folder, "name": in.Name})
}

// ownCopyComparison returns the latest comparison of one copy with the
// library's skill. Files are never returned as HTML, only as text diffs.
func (s *server) ownCopyComparison(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	agentID, folder, name := r.URL.Query().Get("agentId"), r.URL.Query().Get("folder"), r.URL.Query().Get("name")
	if !ownCopyArgs(w, agentID, folder, name) {
		return
	}
	uid := s.uid(r)
	desired, err := s.st.DesiredSkillsFor(uid, time.Now())
	if err != nil {
		writeFault(w, "could not read that copy", err)
		return
	}
	var skill store.DesiredSkill
	foundSkill := false
	for _, a := range desired.Active {
		if strings.EqualFold(a.Name, name) {
			skill, foundSkill = a, true
			break
		}
	}
	if !foundSkill {
		writeErr(w, 404, "This skill is no longer in your library.")
		return
	}
	var libraryFiles []skillbundle.ContentFile
	if skill.Bundle != "" && skill.Revision != "" {
		rev, err := s.st.PrivateSkillRevisionFor(uid, skill.Bundle, skill.Revision)
		if err != nil {
			if errors.Is(err, store.ErrPrivateSkillMissing) {
				writeErr(w, 404, "This skill has no saved copy in your library yet.")
			} else {
				writeFault(w, "could not read that copy", err)
			}
			return
		}
		libraryFiles = rev.Files
	}
	out := ownCopyComparisonResponse{Folder: folder, Name: name, Changes: []ownCopyChange{}, LibraryRevision: skill.Revision, LibraryDigest: skill.Digest}
	res, found, err := s.st.OwnCopyReadResultFor(uid, agentID, folder, name)
	if err != nil {
		writeFault(w, "could not read that copy", err)
		return
	}
	switch {
	case !found:
		out.State = "waiting"
	case res.Error != "":
		out.State, out.Error = "error", res.Error
	default:
		out.State = "compared"
		out.CopyDigest = res.Digest
		out.Changes = diffOwnCopyFiles(libraryFiles, res.Files)
	}
	writeJSON(w, 200, out)
}

// uploadOwnCopyFiles takes a machine's answer to a compare request. Machine
// authentication names the uploader; the folder and name are checked again.
func (s *server) uploadOwnCopyFiles(w http.ResponseWriter, r *http.Request) {
	a, ok := s.agentIdentity(w, r)
	if !ok {
		return
	}
	var in store.OwnCopyReadResult
	if !decodeAgentJSON(w, r, ownCopyFilesBodyLimit, &in, "Invalid or oversized copy files.") {
		return
	}
	if !ownfolders.Has(in.Folder) || !ownfolders.ValidName(in.Name) {
		writeErr(w, 400, "That is not a copy in an agent's own skills folder.")
		return
	}
	if in.Error == "" {
		var total int64
		for _, f := range in.Files {
			total += int64(len(f.Data))
		}
		if total > 2<<20 {
			writeErr(w, 400, "This copy is larger than 2 MB.")
			return
		}
		m, err := skillbundle.FromContents(in.Files)
		if err != nil {
			writeErr(w, 400, "Those are not valid skill files.")
			return
		}
		if in.Digest == "" {
			in.Digest = m.Digest
		} else if in.Digest != m.Digest {
			writeErr(w, 400, "The copy digest does not match its files.")
			return
		}
	} else {
		in.Digest, in.Files = "", nil
	}
	if err := s.st.RecordOwnCopyFilesFor(s.uid(r), a.ID, in, time.Now()); err != nil {
		writeOwnCopyError(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"recorded": true})
}

// useOwnCopyAsLibrary makes the compared copy the library skill's new
// revision, after the person confirms. The next desired state carries it.
func (s *server) useOwnCopyAsLibrary(w http.ResponseWriter, r *http.Request) {
	var in struct {
		AgentID  string `json:"agentId"`
		Folder   string `json:"folder"`
		Name     string `json:"name"`
		Digest   string `json:"digest"`
		Revision string `json:"revision"`
	}
	if !decodeStrictJSON(w, r, skillCopyBodyLimit, &in, "Invalid or oversized copy request.") {
		return
	}
	if !ownCopyArgs(w, in.AgentID, in.Folder, in.Name) {
		return
	}
	if in.Digest == "" {
		writeErrCode(w, 400, errInvalidArgument, "digest", "Compare this copy first.", "")
		return
	}
	uid := s.uid(r)
	desired, err := s.st.DesiredSkillsFor(uid, time.Now())
	if err != nil {
		writeFault(w, "could not read that copy", err)
		return
	}
	var skill store.DesiredSkill
	foundSkill := false
	for _, a := range desired.Active {
		if strings.EqualFold(a.Name, in.Name) {
			skill, foundSkill = a, true
			break
		}
	}
	if !foundSkill {
		writeErr(w, 404, "This skill is no longer in your library.")
		return
	}
	if in.Revision != "" && in.Revision != skill.Revision {
		writeErr(w, 409, "The library skill changed since you compared it. Compare again.")
		return
	}
	res, found, err := s.st.OwnCopyReadResultFor(uid, in.AgentID, in.Folder, in.Name)
	if err != nil {
		writeFault(w, "could not read that copy", err)
		return
	}
	if !found || res.Error != "" || res.Digest == "" || len(res.Files) == 0 {
		writeErr(w, 409, "Compare this copy again before using it.")
		return
	}
	if res.Digest != in.Digest {
		writeErr(w, 409, "The copy changed since you compared it. Compare it again.")
		return
	}
	if res.Digest == skill.Digest {
		writeJSON(w, 200, map[string]any{"updated": false, "revision": skill.Revision, "digest": skill.Digest})
		return
	}
	saved, err := s.st.SetSkillContentFromFor(uid, skill.Item, res.Files, store.PrivateSkillOrigin{Kind: "edit"}, skill.Revision)
	var blocked *skillimport.BlockedError
	switch {
	case errors.As(err, &blocked):
		writeErr(w, 400, store.RefusedFileSentence(blocked.Path, blocked.Reason))
		return
	case errors.Is(err, store.ErrWrittenTextNewer):
		writeErr(w, 409, err.Error())
		return
	case errors.Is(err, store.ErrPrivateSkillConflict):
		writeErr(w, 409, "The library skill changed since you compared it. Compare again.")
		return
	case errors.Is(err, store.ErrPrivateSkillInvalid):
		writeErr(w, 400, "This copy cannot be saved as the library's skill: it needs a SKILL.md with a name and description, and plain relative file paths.")
		return
	case err != nil:
		privateSkillError(w, err)
		return
	}
	if err := s.refreshHosted(uid, skill.Item); err != nil {
		// The library revision is saved; the public page refresh is separate.
	}
	s.eventRequest(r, "use-own-copy", skill.Item, map[string]any{"host": in.AgentID, "folder": in.Folder})
	writeJSON(w, 200, map[string]any{"updated": true, "revision": saved.Revision.ID, "digest": saved.Revision.ManifestDigest})
}

// dismissOwnCopy hides one failed own-folder copy until its digest changes.
func (s *server) dismissOwnCopy(w http.ResponseWriter, r *http.Request) {
	var in struct {
		AgentID string `json:"agentId"`
		Folder  string `json:"folder"`
		Name    string `json:"name"`
		Digest  string `json:"digest"`
	}
	if !decodeLenientJSON(w, r, &in) {
		return
	}
	if !ownCopyArgs(w, in.AgentID, in.Folder, in.Name) {
		return
	}
	if err := s.st.DismissOwnCopyFor(s.uid(r), in.AgentID, in.Folder, in.Name, in.Digest, time.Now()); err != nil {
		writeOwnCopyError(w, err)
		return
	}
	s.eventRequest(r, "sync-skills-dismiss-copy", "", map[string]string{"agent": in.AgentID, "folder": in.Folder, "name": in.Name})
	writeJSON(w, 200, map[string]bool{"dismissed": true})
}

// undoDismissOwnCopy shows a dismissed copy again.
func (s *server) undoDismissOwnCopy(w http.ResponseWriter, r *http.Request) {
	var in struct {
		AgentID string `json:"agentId"`
		Folder  string `json:"folder"`
		Name    string `json:"name"`
	}
	if !decodeLenientJSON(w, r, &in) {
		return
	}
	if !ownCopyArgs(w, in.AgentID, in.Folder, in.Name) {
		return
	}
	if err := s.st.UndoDismissOwnCopyFor(s.uid(r), in.AgentID, in.Folder, in.Name); err != nil {
		writeOwnCopyError(w, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"dismissed": false})
}

// diffOwnCopyFiles compares the library's files with the copy's files.
func diffOwnCopyFiles(library, copy []skillbundle.ContentFile) []ownCopyChange {
	lib := make(map[string]skillbundle.ContentFile, len(library))
	for _, f := range library {
		lib[f.Path] = f
	}
	cp := make(map[string]skillbundle.ContentFile, len(copy))
	for _, f := range copy {
		cp[f.Path] = f
	}
	seen := map[string]bool{}
	var paths []string
	for p := range lib {
		seen[p] = true
		paths = append(paths, p)
	}
	for p := range cp {
		if !seen[p] {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	changes := []ownCopyChange{}
	for _, p := range paths {
		lf, lok := lib[p]
		cf, cok := cp[p]
		switch {
		case lok && !cok:
			ch := ownCopyChange{Path: p, Kind: "removed"}
			if isOwnCopyText(lf.Data) {
				ch.Diff = ownCopyTextDiff(p, string(lf.Data), "")
			} else {
				ch.Binary, ch.Diff = true, "binary file differs"
			}
			changes = append(changes, ch)
		case !lok && cok:
			ch := ownCopyChange{Path: p, Kind: "added"}
			if isOwnCopyText(cf.Data) {
				ch.Diff = ownCopyTextDiff(p, "", string(cf.Data))
			} else {
				ch.Binary, ch.Diff = true, "binary file differs"
			}
			changes = append(changes, ch)
		case lok && cok:
			if bytes.Equal(lf.Data, cf.Data) && lf.Executable == cf.Executable {
				continue
			}
			ch := ownCopyChange{Path: p, Kind: "modified"}
			switch {
			case !isOwnCopyText(lf.Data) || !isOwnCopyText(cf.Data):
				ch.Binary, ch.Diff = true, "binary file differs"
			case bytes.Equal(lf.Data, cf.Data):
				ch.Diff = "file mode differs"
			default:
				ch.Diff = ownCopyTextDiff(p, string(lf.Data), string(cf.Data))
			}
			changes = append(changes, ch)
		}
	}
	return changes
}

func isOwnCopyText(b []byte) bool {
	if !utf8.Valid(b) {
		return false
	}
	for _, c := range b {
		if c == 0 || c < 0x20 && c != '\t' && c != '\n' && c != '\r' {
			return false
		}
	}
	return true
}

// ownCopyTextDiff renders a readable line diff capped at ownCopyDiffMaxBytes.
func ownCopyTextDiff(path, before, after string) string {
	split := func(s string) []string {
		if s == "" {
			return nil
		}
		s = strings.ReplaceAll(s, "\r\n", "\n")
		return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
	}
	a, b := split(before), split(after)
	var out strings.Builder
	out.WriteString("--- " + path + " (library)\n+++ " + path + " (copy)\n")
	truncated := false
	write := func(prefix, line string) {
		if out.Len() >= ownCopyDiffMaxBytes {
			truncated = true
			return
		}
		line = strings.TrimSuffix(line, "\r")
		if len(line) > ownCopyDiffMaxBytes {
			line = line[:ownCopyDiffMaxBytes]
			truncated = true
		}
		if out.Len()+len(prefix)+len(line)+1 > ownCopyDiffMaxBytes {
			truncated = true
			return
		}
		out.WriteString(prefix + line + "\n")
	}
	if len(a)*len(b) > 1_000_000 {
		for _, l := range a {
			write("-", l)
		}
		for _, l := range b {
			write("+", l)
		}
	} else {
		dp := make([][]int, len(a)+1)
		for i := range dp {
			dp[i] = make([]int, len(b)+1)
		}
		for i := len(a) - 1; i >= 0; i-- {
			for j := len(b) - 1; j >= 0; j-- {
				if a[i] == b[j] {
					dp[i][j] = dp[i+1][j+1] + 1
				} else if dp[i+1][j] >= dp[i][j+1] {
					dp[i][j] = dp[i+1][j]
				} else {
					dp[i][j] = dp[i][j+1]
				}
			}
		}
		i, j := 0, 0
		for i < len(a) || j < len(b) {
			switch {
			case i < len(a) && j < len(b) && a[i] == b[j]:
				write(" ", a[i])
				i++
				j++
			case j >= len(b) || i < len(a) && dp[i+1][j] >= dp[i][j+1]:
				write("-", a[i])
				i++
			default:
				write("+", b[j])
				j++
			}
		}
	}
	if truncated {
		out.WriteString("… (diff truncated)\n")
	}
	return out.String()
}
