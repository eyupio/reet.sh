package api

import (
	"archive/tar"
	"compress/gzip"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/skillbundle"
	"github.com/eyupio/reet.sh/internal/skillimport"
	"github.com/eyupio/reet.sh/internal/store"
)

// A library archive is a gzip tar: backup.json (the JSON export, without the
// event log) and, for each library skill reet holds files of, its current
// files under skills/<name>/, and skills/<name>.reet.json beside that folder
// saying its status, how it arrived and which backup row it is. The note sits
// outside the folder so that it can never be one of the skill's own files.
const (
	libraryArchivePath   = "/api/v2/skills/import"
	libraryArchiveBackup = "backup.json"
	libraryArchiveSkills = "skills/"
	libraryArchiveMeta   = ".reet.json"
)

// The limits an import holds an archive to. Tests lower them.
var (
	libraryArchiveMaxBody     int64 = 256 << 20
	libraryArchiveMaxUnpacked int64 = 512 << 20
	libraryArchiveMaxEntries        = 1 << 16
	// backup.json lists every skill with its notes and tags; a skill's file is
	// bounded by what a skill may hold.
	libraryArchiveMaxBackup int64 = 64 << 20
	// What may follow the end of the tar inside the gzip stream: the padding
	// tar tools add, and no more.
	libraryArchiveMaxTrailing int64 = 1 << 20
)

type libraryArchiveMetaFile struct {
	Status    string `json:"status"`
	Origin    string `json:"origin,omitempty"`
	OriginRef string `json:"originRef,omitempty"`
	Skill     string `json:"skill,omitempty"` // the backup row this skill is, when it has one
}

// libraryImportUpload is the import's upload: a gzip body, not JSON, so it is
// exempt from the JSON check on this path and with the marker header a form
// from another website cannot add.
func libraryImportUpload(r *http.Request) bool {
	t := strings.ToLower(r.Header.Get("Content-Type"))
	gz := strings.HasPrefix(t, "application/gzip") || strings.HasPrefix(t, "application/x-gzip")
	return r.Method == http.MethodPost && r.URL.Path == libraryArchivePath && gz && r.Header.Get(importHeader) != ""
}

func (s *server) libraryExport(w http.ResponseWriter, r *http.Request) {
	uid := s.uid(r)
	snap, err := s.st.ExportFor(uid, false)
	if err != nil {
		writeFault(w, "library export", err)
		return
	}
	items, err := s.st.LibraryViewFor(uid)
	if err != nil {
		writeFault(w, "library export", err)
		return
	}
	out := &archiveResponse{w: w}
	gz := gzip.NewWriter(out)
	tw := tar.NewWriter(gz)
	at := time.Now()
	add := func(name string, mode int64, data []byte) error {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: mode, Size: int64(len(data)), ModTime: at, Typeflag: tar.TypeReg, Format: tar.FormatPAX}); err != nil {
			return err
		}
		_, err := tw.Write(data)
		return err
	}
	backup, err := json.MarshalIndent(snap, "", "  ")
	if err == nil {
		err = add(libraryArchiveBackup, 0o644, backup)
	}
	for _, it := range items {
		if err != nil {
			break
		}
		if it.ItemType != store.LibrarySkill || it.BundleID == "" || it.RevisionID == "" {
			continue
		}
		var rev store.PrivateSkillRevision
		if rev, err = s.st.PrivateSkillRevisionFor(uid, it.BundleID, it.RevisionID); err != nil {
			break
		}
		meta := libraryArchiveMetaFile{Status: it.Status}
		if meta.Origin, meta.OriginRef, err = s.st.SkillOriginFor(uid, it.ID); err != nil {
			break
		}
		for _, a := range it.Aliases {
			if a.Kind == "shelf" {
				meta.Skill = a.Reference
				break
			}
		}
		dir := libraryArchiveSkills + it.Name + "/"
		for _, f := range rev.Files {
			mode := int64(0o644)
			if f.Executable {
				mode = 0o755
			}
			if err = add(dir+f.Path, mode, f.Data); err != nil {
				break
			}
		}
		if err == nil {
			data, _ := json.Marshal(meta)
			err = add(libraryArchiveSkills+it.Name+libraryArchiveMeta, 0o644, data)
		}
	}
	if err == nil {
		err = tw.Close()
	}
	if err == nil {
		err = gz.Close()
	}
	if err != nil && !out.started {
		writeFault(w, "library export", err)
		return
	}
	if err != nil {
		// Part of the archive is already sent: break the download off, so
		// what arrived cannot pass for a whole archive.
		log.Printf("library export: %v", err)
		panic(http.ErrAbortHandler)
	}
}

// archiveResponse sends the archive's headers with its first bytes, so a
// failure before then is still a plain error.
type archiveResponse struct {
	w       http.ResponseWriter
	started bool
}

func (a *archiveResponse) Write(p []byte) (int, error) {
	if !a.started {
		a.started = true
		a.w.Header().Set("Content-Type", "application/gzip")
		a.w.Header().Set("Content-Disposition", `attachment; filename="reet-library.tar.gz"`)
		a.w.WriteHeader(http.StatusOK)
	}
	return a.w.Write(p)
}

// archiveSkill is one skills/<name>/ folder of an archive.
type archiveSkill struct {
	name     string
	meta     libraryArchiveMetaFile
	metaBad  bool
	files    []skillbundle.ContentFile
	seen     map[string]bool
	refusal  string
	snapshot bool // its backup row is in the archive's backup.json
}

// archiveRefusal is an archive the import takes nothing from, and why.
type archiveRefusal struct {
	code int
	msg  string
}

func (e *archiveRefusal) Error() string { return e.msg }

func archiveRefused(format string, args ...any) error {
	return &archiveRefusal{code: http.StatusBadRequest, msg: fmt.Sprintf(format, args...)}
}

func sizeWords(n int64) string {
	if n >= 1<<20 {
		return fmt.Sprintf("%d MiB", n>>20)
	}
	return fmt.Sprintf("%d bytes", n)
}

// unsafeArchivePath is a name that would point outside the archive's own
// folders if anything wrote it out: from the root, up a level, or with a
// Windows separator.
func unsafeArchivePath(name string) bool {
	if name == "" || strings.HasPrefix(name, "/") || strings.ContainsAny(name, "\\\x00") || (len(name) > 1 && name[1] == ':') {
		return true
	}
	for _, part := range strings.Split(name, "/") {
		if part == ".." {
			return true
		}
	}
	return false
}

// readLibraryArchive unpacks an archive into memory, holding it to the
// limits, and writes nothing anywhere.
func readLibraryArchive(body io.Reader) (backup []byte, skills []*archiveSkill, err error) {
	damaged := func(e error) error {
		var tooBig *http.MaxBytesError
		if errors.As(e, &tooBig) {
			return &archiveRefusal{code: http.StatusRequestEntityTooLarge, msg: fmt.Sprintf("The archive is larger than %s, the most one import takes.", sizeWords(tooBig.Limit))}
		}
		return archiveRefused("The archive is damaged or cut short. Download it again and choose the new file.")
	}
	gz, err := gzip.NewReader(body)
	if err != nil {
		if errors.Is(err, gzip.ErrHeader) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, nil, archiveRefused("That file is not a reet archive. Choose the .tar.gz that Archive with files downloads.")
		}
		return nil, nil, damaged(err)
	}
	tr := tar.NewReader(gz)
	byName := map[string]*archiveSkill{}
	var entries int
	var unpacked int64
	for {
		h, e := tr.Next()
		if errors.Is(e, io.EOF) {
			break
		}
		if e != nil {
			return nil, nil, damaged(e)
		}
		entries++
		if entries > libraryArchiveMaxEntries {
			return nil, nil, archiveRefused("The archive holds more than %d entries, the most one import takes.", libraryArchiveMaxEntries)
		}
		if unsafeArchivePath(h.Name) {
			return nil, nil, archiveRefused("The archive names a file outside its own folders (%s), so reet takes nothing from it.", h.Name)
		}
		// Every entry counts, kept or passed over: the import reads past it either way.
		if h.Size > 0 {
			unpacked += h.Size
		}
		if unpacked > libraryArchiveMaxUnpacked {
			return nil, nil, archiveRefused("The archive unpacks to more than %s, the most one import takes.", sizeWords(libraryArchiveMaxUnpacked))
		}
		// Folders, links (hard ones too) and devices carry no file of a skill: they are passed over.
		if h.Typeflag != tar.TypeReg {
			continue
		}
		var group *archiveSkill
		var file string // "" for the skill's notes
		var meta bool
		limit := skillbundle.MaxBytes
		switch {
		case h.Name == libraryArchiveBackup:
			if backup != nil {
				return nil, nil, archiveRefused("The archive holds %s twice.", libraryArchiveBackup)
			}
			limit = libraryArchiveMaxBackup
		case strings.HasPrefix(h.Name, libraryArchiveSkills):
			rest := strings.TrimPrefix(h.Name, libraryArchiveSkills)
			var name string
			if i := strings.Index(rest, "/"); i < 0 {
				// skills/<name>.reet.json, beside its folder: never one of the skill's files.
				n, ok := strings.CutSuffix(rest, libraryArchiveMeta)
				if !ok || n == "" {
					continue
				}
				name, meta = n, true
			} else if i == 0 || i == len(rest)-1 {
				continue
			} else {
				name, file = rest[:i], rest[i+1:]
			}
			if group = byName[name]; group == nil {
				group = &archiveSkill{name: name, seen: map[string]bool{}}
				byName[name] = group
				skills = append(skills, group)
			}
			if group.seen[file] {
				return nil, nil, archiveRefused("The archive holds %s twice.", h.Name)
			}
			group.seen[file] = true
		default:
			continue // not reet's: passed over unread
		}
		if h.Size > limit {
			return nil, nil, archiveRefused("The archive holds a file larger than %s: %s. A skill's file can be %s at most.", sizeWords(limit), h.Name, sizeWords(limit))
		}
		data, e := io.ReadAll(io.LimitReader(tr, h.Size))
		if e != nil || int64(len(data)) != h.Size {
			if e == nil {
				e = io.ErrUnexpectedEOF
			}
			return nil, nil, damaged(e)
		}
		switch {
		case group == nil:
			backup = data
		case meta:
			group.metaBad = json.Unmarshal(data, &group.meta) != nil
		default:
			group.files = append(group.files, skillbundle.ContentFile{Path: file, Data: data, Executable: h.Mode&0o111 != 0})
		}
	}
	// The gzip stream must end where the archive does, with no more than a
	// tar tool's padding after it; a cut there is damage too.
	rest, e := io.Copy(io.Discard, io.LimitReader(gz, libraryArchiveMaxTrailing+1))
	if e != nil {
		return nil, nil, damaged(e)
	}
	if rest > libraryArchiveMaxTrailing {
		return nil, nil, archiveRefused("The archive goes on past its end, so it is not one reet made. Choose the .tar.gz that Archive with files downloads.")
	}
	if backup == nil {
		return nil, nil, archiveRefused("The archive has no %s, so it is not one reet made. Choose the .tar.gz that Archive with files downloads.", libraryArchiveBackup)
	}
	return backup, skills, nil
}

// archiveSkillRefusal says, in words for the notice, why a skill's files
// cannot be held. The sentence is the notice's, not the store's: there is
// nothing to save again.
func archiveSkillRefusal(err error) string {
	var blocked *skillimport.BlockedError
	switch {
	case errors.As(err, &blocked):
		return "reet will not hold its file " + blocked.Path + " (" + skillimport.BlockDescription(blocked.Reason) + ")"
	case errors.Is(err, store.ErrPrivateSkillCapacity):
		return "your library is at its storage limit"
	}
	return "its files are not a skill reet can hold"
}

type archiveRefusedSkill struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// libraryImport brings an archive into the caller's library. Each skill lands
// whole or not at all: its files are checked before anything of it is
// restored, and saved through the library's own save, which checks them
// again. Files are saved only into an item the import made or one that has
// no files yet: a skill the library already holds with files is left exactly
// as it is and named as skipped, and so is a name the library already has.
func (s *server) libraryImport(w http.ResponseWriter, r *http.Request) {
	uid := s.uid(r)
	r.Body = http.MaxBytesReader(w, r.Body, libraryArchiveMaxBody)
	raw, groups, err := readLibraryArchive(r.Body)
	if err != nil {
		var refusal *archiveRefusal
		if errors.As(err, &refusal) {
			writeErr(w, refusal.code, refusal.msg)
			return
		}
		writeFault(w, "library import", err)
		return
	}
	var snap store.Snapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		writeErr(w, 400, "The archive's backup.json is not a reet backup.")
		return
	}
	refused := []archiveRefusedSkill{}
	rows := map[string]store.Skill{}
	for _, k := range snap.Skills {
		rows[k.ID] = k
	}
	// A backup row is one skill: one folder at most may say it is that row.
	claims := map[string]int{}
	for _, g := range groups {
		if _, ok := rows[g.meta.Skill]; ok && g.meta.Skill != "" {
			claims[g.meta.Skill]++
		}
	}
	// Every check first: a skill that fails one leaves its backup row out too.
	leftOut := map[string]bool{}
	for _, g := range groups {
		switch {
		case !store.ValidLibrarySkillName(g.name):
			g.refusal = "its name is not one reet can hold"
		case g.metaBad:
			g.refusal = "its " + g.name + libraryArchiveMeta + " is not one reet wrote"
		case len(g.files) == 0:
			g.refusal = "it has no files"
		default:
			if err := store.CheckRestoredSkillFiles(g.name, g.files); err != nil {
				g.refusal = archiveSkillRefusal(err)
			}
		}
		row, ok := rows[g.meta.Skill]
		g.snapshot = ok && g.meta.Skill != ""
		if g.refusal == "" && g.snapshot {
			// The folder must be the row's own: its files are checked under the
			// folder's name and saved into the item the row restores.
			if claims[g.meta.Skill] > 1 {
				g.refusal = "another folder in the archive says it is the same skill"
			} else if name, err := store.RestoredSkillName(row); err == nil && !store.SameSkillName(name, g.name) {
				g.refusal = "its backup row is the skill " + name + ", not " + g.name
			}
		}
		if g.refusal != "" {
			refused = append(refused, archiveRefusedSkill{g.name, g.refusal})
			if g.snapshot {
				leftOut[g.meta.Skill] = true
			}
		}
	}
	// A skill the library already holds with its files is left as it is:
	// neither its row nor its files are taken from the archive.
	items, err := s.st.LibraryFor(uid)
	if err != nil {
		writeFault(w, "library import", err)
		return
	}
	held, heldShelf := map[string]bool{}, map[string]bool{}
	for _, it := range items {
		if it.RevisionID == "" {
			continue
		}
		held[it.ID] = true
		for _, a := range it.Aliases {
			if a.Kind == "shelf" {
				heldShelf[a.Reference] = true
			}
		}
	}
	var alreadyHeld []string
	kept := snap.Skills[:0:0]
	for _, k := range snap.Skills {
		switch {
		case leftOut[k.ID]:
		case heldShelf[k.ID]:
			alreadyHeld = append(alreadyHeld, k.ID)
		default:
			kept = append(kept, k)
		}
	}
	snap.Skills = kept
	skipped, err := s.st.RestoreSnapshotFor(uid, snap)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	restored := len(snap.Skills) - len(skipped)
	skipped = append(alreadyHeld, skipped...)
	if skipped == nil {
		skipped = []string{}
	}
	wasSkipped := map[string]bool{}
	for _, id := range skipped {
		wasSkipped[id] = true
	}
	items, err = s.st.LibraryFor(uid)
	if err != nil {
		writeFault(w, "library import", err)
		return
	}
	byShelf := map[string]store.LibraryItem{}
	for _, it := range items {
		for _, a := range it.Aliases {
			if a.Kind == "shelf" {
				byShelf[a.Reference] = it
			}
		}
	}
	withFiles := 0
	for _, g := range groups {
		if g.refusal != "" {
			continue
		}
		var item string
		if g.snapshot {
			if wasSkipped[g.meta.Skill] {
				continue // already named as left out
			}
			it, ok := byShelf[g.meta.Skill]
			if !ok {
				refused = append(refused, archiveRefusedSkill{g.name, "its backup row did not come back"})
				continue
			}
			if held[it.ID] {
				// The row joined a skill the library already held with files: those stay.
				skipped = append(skipped, g.meta.Skill)
				restored--
				continue
			}
			item = it.ID
			if _, err := s.st.SetSkillContentFor(uid, item, g.files, store.PrivateSkillOrigin{Kind: "restore"}); err != nil {
				// The row came back without its files: the copy worker fetches them from its link.
				refused = append(refused, archiveSkillRefused(g.name, err))
				continue
			}
		} else {
			res, err := s.st.SaveLibraryContentFor(uid, "", store.PrivateSkillWrite{RequestID: archiveRequestID(), ExpectedBase: new(string), Name: g.name, Origin: store.PrivateSkillOrigin{Kind: "restore"}, Files: g.files})
			if errors.Is(err, store.ErrSkillNameTaken) {
				skipped = append(skipped, g.name)
				continue
			}
			if err != nil {
				refused = append(refused, archiveSkillRefused(g.name, err))
				continue
			}
			if item, err = s.libraryItemOfBundle(uid, res.Bundle.ID); err != nil {
				writeFault(w, "library import", err)
				return
			}
			restored++
		}
		withFiles++
		if err := s.st.FillSkillOriginFor(uid, item, g.meta.Origin, g.meta.OriginRef); err != nil {
			writeFault(w, "library import", err)
			return
		}
		if g.meta.Status == store.SkillActive || g.meta.Status == store.SkillArchived {
			// No grace: the archive's status is the skill's status now, as a restore's is.
			if err := s.st.SetSkillStatusFor(uid, []string{item}, g.meta.Status, time.Now().Add(-store.SkillGrace)); err != nil {
				writeFault(w, "library import", err)
				return
			}
		}
	}
	// Only what is still without files waits for the worker.
	s.kickSkillCopies(uid)
	s.eventRequest(r, "restore", "", map[string]any{"restored": restored, "withFiles": withFiles, "skipped": len(skipped), "refused": len(refused), "archive": true})
	writeJSON(w, 200, map[string]any{"restored": restored, "withFiles": withFiles, "skipped": skipped, "refused": refused})
}

func archiveSkillRefused(name string, err error) archiveRefusedSkill {
	return archiveRefusedSkill{Name: name, Reason: archiveSkillRefusal(err)}
}

func archiveRequestID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return "archive_" + hex.EncodeToString(b[:])
}

// libraryItemOfBundle is the live library item a just-saved bundle landed in.
func (s *server) libraryItemOfBundle(uid int64, bundle string) (string, error) {
	items, err := s.st.LibraryFor(uid)
	if err != nil {
		return "", err
	}
	for _, it := range items {
		if it.BundleID == bundle {
			return it.ID, nil
		}
	}
	return "", fmt.Errorf("no library item holds bundle %s", bundle)
}
