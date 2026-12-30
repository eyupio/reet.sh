package api

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/eyupio/reet.sh/internal/backup"
	"github.com/eyupio/reet.sh/internal/store"
)

func (s *server) registerBackupRoutes(mux *http.ServeMux) {
	// The instance's copies and destinations: the owner configures, admins read.
	mux.HandleFunc("GET /api/v2/admin/backups", s.requireAdmin(s.adminBackups))
	mux.HandleFunc("PATCH /api/v2/admin/backups", s.adminOrOperator(s.requireOwner(s.adminBackupSettings)))
	mux.HandleFunc("POST /api/v2/admin/backups/run", s.adminOrOperator(s.requireOwner(s.adminBackupRun)))
	mux.HandleFunc("GET /api/v2/admin/backups/remotes", s.requireAdmin(s.adminBackupRemotes))
	mux.HandleFunc("POST /api/v2/admin/backups/remotes", s.adminBrowser(s.requireOwner(s.adminBackupRemoteCreate)))
	mux.HandleFunc("POST /api/v2/admin/backups/remotes/test", s.adminBrowser(s.requireOwner(s.adminBackupRemoteTestDraft)))
	mux.HandleFunc("PATCH /api/v2/admin/backups/remotes/{name}", s.adminBrowser(s.requireOwner(s.adminBackupRemoteUpdate)))
	mux.HandleFunc("DELETE /api/v2/admin/backups/remotes/{name}", s.adminBrowser(s.requireOwner(s.adminBackupRemoteDelete)))
	mux.HandleFunc("POST /api/v2/admin/backups/remotes/{name}/test", s.adminBrowser(s.requireOwner(s.adminBackupRemoteTest)))
	mux.HandleFunc("GET /api/v2/admin/backups/remotes/{name}/copies", s.requireAdmin(s.adminBackupRemoteCopies))
	mux.HandleFunc("DELETE /api/v2/admin/backups/remotes/{name}/copies/{id}", s.adminBrowser(s.requireOwner(s.adminBackupRemoteCopyDelete)))
	mux.HandleFunc("POST /api/v2/admin/backups/offsite", s.adminBrowser(s.requireOwner(s.adminBackupOffsite)))
	mux.HandleFunc("POST /api/v2/admin/backups/prune", s.adminBrowser(s.requireOwner(s.adminBackupPrune)))
	mux.HandleFunc("GET /api/v2/admin/backups/items/{id}/download", s.adminOrOperator(s.requireOwner(s.adminBackupDownload)))
	mux.HandleFunc("POST /api/v2/admin/backups/items/{id}/verify", s.requireAdmin(s.adminBackupVerify))
	mux.HandleFunc("DELETE /api/v2/admin/backups/items/{id}", s.adminBrowser(s.requireOwner(s.adminBackupDelete)))
	// A staged import replaces the database at the next start; its report names
	// owners, the safety copy's path and the secrets it cleared.
	mux.HandleFunc("GET /api/v2/admin/backups/import", s.adminBrowser(s.requireOwner(s.adminImportPending)))
	mux.HandleFunc("POST /api/v2/admin/backups/import", s.adminBrowser(s.requireOwner(s.adminImportStage)))
	mux.HandleFunc("DELETE /api/v2/admin/backups/import", s.adminBrowser(s.requireOwner(s.adminImportCancel)))

	// A person's own copies. A viewer may read; only a writer may change anything.
	mux.HandleFunc("GET /api/v2/backups", s.userBackups)
	mux.HandleFunc("PATCH /api/v2/backups", s.requireWriter(s.userBackupSettings))
	mux.HandleFunc("POST /api/v2/backups/run", s.requireWriter(s.userBackupRun))
	mux.HandleFunc("GET /api/v2/backups/remotes", s.userBackupRemotes)
	mux.HandleFunc("POST /api/v2/backups/remotes", s.requireWriter(s.userBackupRemoteCreate))
	mux.HandleFunc("POST /api/v2/backups/remotes/test", s.requireWriter(s.userBackupRemoteTestDraft))
	mux.HandleFunc("PATCH /api/v2/backups/remotes/{name}", s.requireWriter(s.userBackupRemoteUpdate))
	mux.HandleFunc("DELETE /api/v2/backups/remotes/{name}", s.requireWriter(s.userBackupRemoteDelete))
	mux.HandleFunc("POST /api/v2/backups/remotes/{name}/test", s.requireWriter(s.userBackupRemoteTest))
	mux.HandleFunc("GET /api/v2/backups/remotes/{name}/copies", s.userBackupRemoteCopies)
	mux.HandleFunc("DELETE /api/v2/backups/remotes/{name}/copies/{id}", s.requireWriter(s.userBackupRemoteCopyDelete))
	mux.HandleFunc("POST /api/v2/backups/offsite", s.requireWriter(s.userBackupOffsite))
	mux.HandleFunc("POST /api/v2/backups/prune", s.requireWriter(s.userBackupPrune))
	mux.HandleFunc("GET /api/v2/backups/items/{id}/download", s.userBackupDownload)
	mux.HandleFunc("POST /api/v2/backups/items/{id}/verify", s.userBackupVerify)
	mux.HandleFunc("POST /api/v2/backups/items/{id}/restore", s.requireWriter(s.userBackupRestore))
	mux.HandleFunc("DELETE /api/v2/backups/items/{id}", s.requireWriter(s.userBackupDelete))
}

func (s *server) backupsOr(w http.ResponseWriter) *backup.Service {
	if s.backups == nil {
		writeErr(w, http.StatusServiceUnavailable, "backups are not configured on this instance")
		return nil
	}
	return s.backups
}

func adminOwner() int64 { return 0 }

func (s *server) adminBackups(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	view, err := svc.Status(r.Context(), adminOwner())
	if err != nil {
		writeFault(w, "could not read the backups", err)
		return
	}
	writeJSON(w, 200, view)
}

func (s *server) adminBackupSettings(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	s.saveBackupSettings(w, r, svc, adminOwner())
}

func (s *server) adminBackupRun(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	// The body is optional. A password in it seals this copy alone, so a person
	// who holds the controller's owner credential can take a portable copy for
	// someone else without setting, and then clearing, the stored copy password.
	var in struct {
		Password *string `json:"password"`
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 4<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil && !errors.Is(err, io.EOF) {
		writeErr(w, http.StatusBadRequest, `the body is optional; when sent it is {"password": "..."}`)
		return
	}
	var item backup.Item
	var err error
	if in.Password != nil {
		// Refused here, before anything is taken, with the wording the setting uses.
		if err = backup.ValidateCopyPassword(*in.Password); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		item, err = svc.RunInstanceWithPassword(r.Context(), "manual", *in.Password)
	} else {
		item, err = svc.RunInstance(r.Context(), "manual")
	}
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	detail := map[string]any{"scope": "instance", "id": item.ID, "bytes": item.Bytes}
	if in.Password != nil {
		// That a password was given, never what it was. Who and when are the
		// entry's own user and time.
		detail["passwordOnRequest"] = true
		detail["protection"] = backup.ProtectionPassword
	}
	s.event(s.uid(r), "backup", "backup-run", "", detail)
	writeJSON(w, 200, item)
}

func (s *server) adminBackupRemotes(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	view, err := svc.Status(r.Context(), adminOwner())
	if err != nil {
		writeFault(w, "could not read the backups", err)
		return
	}
	writeJSON(w, 200, map[string]any{"remotes": view.Remotes})
}

func (s *server) adminBackupRemoteCreate(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	s.createBackupRemote(w, r, svc, adminOwner())
}

func (s *server) adminBackupRemoteUpdate(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	s.updateBackupRemote(w, r, svc, adminOwner())
}

func (s *server) adminBackupRemoteDelete(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	s.deleteBackupRemote(w, r, svc, adminOwner())
}

func (s *server) adminBackupRemoteTestDraft(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	s.testBackupRemoteDraft(w, r, svc, adminOwner())
}

func (s *server) adminBackupRemoteTest(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	s.testBackupRemote(w, r, svc, adminOwner())
}

func (s *server) adminBackupRemoteCopies(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	s.backupRemoteCopies(w, r, svc, adminOwner())
}

func (s *server) adminBackupRemoteCopyDelete(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	s.deleteRemoteCopy(w, r, svc, adminOwner())
}

func (s *server) adminBackupOffsite(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	s.shipBackups(w, r, svc, adminOwner())
}

func (s *server) adminBackupPrune(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	s.pruneBackups(w, r, svc, adminOwner())
}

func (s *server) adminBackupDownload(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	s.downloadBackup(w, r, svc, adminOwner())
}

func (s *server) adminBackupVerify(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	s.verifyBackup(w, r, svc, adminOwner())
}

func (s *server) adminBackupDelete(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	s.deleteBackup(w, r, svc, adminOwner())
}

func (s *server) userBackups(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	view, err := svc.Status(r.Context(), s.uid(r))
	if err != nil {
		writeFault(w, "could not read the backups", err)
		return
	}
	writeJSON(w, 200, view)
}

func (s *server) userBackupSettings(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	s.saveBackupSettings(w, r, svc, s.uid(r))
}

func (s *server) userBackupRun(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	item, err := svc.RunUser(r.Context(), s.uid(r), "manual")
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.event(s.uid(r), "backup", "backup-run", "", map[string]any{"scope": "user", "id": item.ID, "bytes": item.Bytes})
	writeJSON(w, 200, item)
}

func (s *server) userBackupRemotes(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	view, err := svc.Status(r.Context(), s.uid(r))
	if err != nil {
		writeFault(w, "could not read the backups", err)
		return
	}
	writeJSON(w, 200, map[string]any{"remotes": view.Remotes})
}

func (s *server) userBackupRemoteCreate(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	s.createBackupRemote(w, r, svc, s.uid(r))
}

func (s *server) userBackupRemoteUpdate(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	s.updateBackupRemote(w, r, svc, s.uid(r))
}

func (s *server) userBackupRemoteDelete(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	s.deleteBackupRemote(w, r, svc, s.uid(r))
}

func (s *server) userBackupRemoteTestDraft(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	s.testBackupRemoteDraft(w, r, svc, s.uid(r))
}

func (s *server) userBackupRemoteTest(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	s.testBackupRemote(w, r, svc, s.uid(r))
}

func (s *server) userBackupRemoteCopies(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	s.backupRemoteCopies(w, r, svc, s.uid(r))
}

func (s *server) userBackupRemoteCopyDelete(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	s.deleteRemoteCopy(w, r, svc, s.uid(r))
}

func (s *server) userBackupOffsite(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	s.shipBackups(w, r, svc, s.uid(r))
}

func (s *server) userBackupPrune(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	s.pruneBackups(w, r, svc, s.uid(r))
}

func (s *server) userBackupDownload(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	s.downloadBackup(w, r, svc, s.uid(r))
}

func (s *server) userBackupVerify(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	s.verifyBackup(w, r, svc, s.uid(r))
}

func (s *server) userBackupRestore(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	id := r.PathValue("id")
	n, err := svc.RestoreUserWithPassword(r.Context(), s.uid(r), id, backupPassword(r))
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	s.kickSkillCopies(s.uid(r))
	s.event(s.uid(r), "backup", "backup-restore", "", map[string]any{"id": id, "restored": n})
	writeJSON(w, 200, map[string]any{"restored": n})
}

func (s *server) userBackupDelete(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	s.deleteBackup(w, r, svc, s.uid(r))
}

// --- shared handlers -------------------------------------------------------

func (s *server) saveBackupSettings(w http.ResponseWriter, r *http.Request, svc *backup.Service, ownerID int64) {
	var in struct {
		EverySeconds *int64  `json:"everySeconds"`
		Keep         *int    `json:"keep"`
		Destination  *string `json:"destination"`
		Compression  *string `json:"compression"`
		Password     *string `json:"password"`
	}
	if !decodeLenientJSON(w, r, &in) {
		return
	}
	current, err := svc.Settings(r.Context(), ownerID)
	if err != nil {
		writeFault(w, "could not read the backup settings", err)
		return
	}
	every, keep := current.EverySeconds, current.Keep
	destination, compression := current.Destination, current.Compression
	if in.EverySeconds != nil {
		every = *in.EverySeconds
	}
	if in.Keep != nil {
		keep = *in.Keep
	}
	if in.Destination != nil {
		destination = *in.Destination
	}
	if in.Compression != nil {
		compression = *in.Compression
	}
	saved, err := svc.SaveSettings(ownerID, backup.SettingsInput{
		EverySeconds: every, Keep: keep, Destination: destination, Compression: compression, Password: in.Password,
	})
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	scope := "user"
	if strings.HasPrefix(r.URL.Path, "/api/v2/admin/") {
		scope = "instance"
	}
	s.event(s.uid(r), "backup", "backup-settings", "", map[string]any{"scope": scope, "everySeconds": saved.EverySeconds, "keep": saved.Keep,
		"destination": saved.Destination, "compression": saved.Compression, "password": saved.HasPassword})
	writeJSON(w, 200, saved)
}

func (s *server) createBackupRemote(w http.ResponseWriter, r *http.Request, svc *backup.Service, ownerID int64) {
	var in backup.RemoteInput
	if !decodeLenientJSON(w, r, &in) {
		return
	}
	view, err := svc.CreateRemote(ownerID, in)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	s.event(s.uid(r), "backup", "backup-remote-add", "", map[string]any{"name": view.Name, "where": view.Where})
	writeJSON(w, 200, view)
}

func (s *server) updateBackupRemote(w http.ResponseWriter, r *http.Request, svc *backup.Service, ownerID int64) {
	var in backup.RemoteInput
	if !decodeLenientJSON(w, r, &in) {
		return
	}
	view, err := svc.UpdateRemote(ownerID, r.PathValue("name"), in)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, 404, "destination not found")
		return
	}
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	s.event(s.uid(r), "backup", "backup-remote-change", "", map[string]any{"name": view.Name, "where": view.Where})
	writeJSON(w, 200, view)
}

func (s *server) deleteBackupRemote(w http.ResponseWriter, r *http.Request, svc *backup.Service, ownerID int64) {
	name := r.PathValue("name")
	err := svc.DeleteRemote(ownerID, name)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, 404, "destination not found")
		return
	}
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	s.event(s.uid(r), "backup", "backup-remote-remove", "", map[string]any{"name": name})
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) testBackupRemoteDraft(w http.ResponseWriter, r *http.Request, svc *backup.Service, ownerID int64) {
	var in backup.RemoteInput
	if !decodeLenientJSON(w, r, &in) {
		return
	}
	steps, err := svc.TestRemoteDraft(r.Context(), ownerID, in)
	out := map[string]any{"name": valueOr(in.Name, ""), "ok": err == nil, "steps": steps}
	if err != nil {
		out["error"] = err.Error()
	}
	writeJSON(w, 200, out)
}

func valueOr(v *string, fallback string) string {
	if v == nil {
		return fallback
	}
	return *v
}

func (s *server) testBackupRemote(w http.ResponseWriter, r *http.Request, svc *backup.Service, ownerID int64) {
	name := r.PathValue("name")
	steps, err := svc.TestRemote(r.Context(), ownerID, name)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, 404, "destination not found")
		return
	}
	out := map[string]any{"name": name, "ok": err == nil, "steps": steps}
	if err != nil {
		out["error"] = err.Error()
	}
	writeJSON(w, 200, out)
}

func (s *server) backupRemoteCopies(w http.ResponseWriter, r *http.Request, svc *backup.Service, ownerID int64) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	items, err := svc.RemoteCopies(ctx, ownerID, r.PathValue("name"))
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, 404, "destination not found")
		return
	}
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *server) deleteRemoteCopy(w http.ResponseWriter, r *http.Request, svc *backup.Service, ownerID int64) {
	name, id := r.PathValue("name"), r.PathValue("id")
	err := svc.DeleteRemoteCopy(r.Context(), ownerID, name, id)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, 404, "destination not found")
		return
	}
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	s.event(s.uid(r), "backup", "backup-remote-copy-delete", "", map[string]any{"name": name, "id": id})
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) shipBackups(w http.ResponseWriter, r *http.Request, svc *backup.Service, ownerID int64) {
	out, err := svc.ShipMissing(r.Context(), ownerID)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.event(s.uid(r), "backup", "backup-offsite", "", map[string]any{"sent": len(out.Sent), "errors": len(out.Errors)})
	writeJSON(w, 200, out)
}

func (s *server) pruneBackups(w http.ResponseWriter, r *http.Request, svc *backup.Service, ownerID int64) {
	out, err := svc.PruneNow(r.Context(), ownerID)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	s.event(s.uid(r), "backup", "backup-prune", "", map[string]any{"local": len(out.Removed), "remotes": len(out.Remotes)})
	writeJSON(w, 200, out)
}

func (s *server) downloadBackup(w http.ResponseWriter, r *http.Request, svc *backup.Service, ownerID int64) {
	id := r.PathValue("id")
	payload, err := svc.Archive(r.Context(), ownerID, id)
	if err != nil {
		writeErr(w, 404, err.Error())
		return
	}
	if r.URL.Query().Get("format") == "zip" {
		packed, err := zipBackup(id, payload)
		if err != nil {
			writeFault(w, "could not pack that backup", err)
			return
		}
		name := id + ".zip"
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", `attachment; filename="`+strings.ReplaceAll(name, `"`, "")+`"`)
		w.Header().Set("Content-Length", strconv.Itoa(len(packed)))
		w.WriteHeader(200)
		_, _ = w.Write(packed)
		return
	}
	name := id + ".reetbackup"
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+strings.ReplaceAll(name, `"`, "")+`"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
	w.WriteHeader(200)
	_, _ = w.Write(payload)
}

// zipBackup hands a person the local form of a copy: the sealed payload and
// the clear manifest, never an uncompressed tar.
func zipBackup(id string, payload []byte) ([]byte, error) {
	m, err := backup.ManifestOf(payload)
	if err != nil {
		return nil, err
	}
	manifest, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range map[string][]byte{id + ".sealed": payload, id + ".json": manifest} {
		w, err := zw.Create(name)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(body); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (s *server) verifyBackup(w http.ResponseWriter, r *http.Request, svc *backup.Service, ownerID int64) {
	// Each verify may fetch and open a whole off-site copy, and one with a
	// password is a guess at it, so an account has a small budget.
	key := "backup-verify:" + strconv.FormatInt(s.uid(r), 10)
	if !s.verifyLimiter.Take(key) {
		w.Header().Set("Retry-After", strconv.Itoa(int(s.verifyLimiter.Wait(key).Seconds())+1))
		writeErr(w, http.StatusTooManyRequests, "too many copies verified in the last hour; try again later")
		return
	}
	result := svc.VerifyWithPassword(r.Context(), ownerID, r.PathValue("id"), backupPassword(r))
	writeJSON(w, 200, result)
}

// backupPassword reads the optional password a verify or restore sends. A
// request with no body, or a body that is not one, means no password: the
// stored one is then used, or the copy says it needs one.
func backupPassword(r *http.Request) string {
	if r.Body == nil {
		return ""
	}
	var in struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&in); err != nil {
		return ""
	}
	return in.Password
}

func (s *server) deleteBackup(w http.ResponseWriter, r *http.Request, svc *backup.Service, ownerID int64) {
	if err := svc.DeleteLocal(ownerID, r.PathValue("id")); err != nil {
		writeErr(w, 404, err.Error())
		return
	}
	s.event(s.uid(r), "backup", "backup-delete", "", map[string]any{"id": r.PathValue("id")})
	w.WriteHeader(http.StatusNoContent)
}

// --- import into this controller ------------------------------------------

func (s *server) adminImportPending(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	rep, err := backup.PendingImport(s.st.Dir())
	if err != nil {
		writeFault(w, "could not read the backups", err)
		return
	}
	out := map[string]any{"pending": rep}
	if rep != nil {
		// With a staged copy goes the list of what no copy carries, so the
		// page that shows the report can say what is still to set by hand.
		out["notInCopy"] = backup.Checklist()
	}
	writeJSON(w, 200, out)
}

// importBodyLimit bounds an upload: the largest copy this build opens, plus
// room for the form fields around it.
var importBodyLimit int64 = backup.MaxImportBytes + 1<<20

// adminImportStage takes a sealed instance copy as a multipart form. The
// running server cannot swap the database it serves, so the copy is opened,
// checked and adapted now and put in place at the next start.
//
// The copy and its password both travel in the body, never in the URL or a
// header. The options (password, dropSessions, dropTokens, ownerEmail,
// replace) come first and the copy last, so it is streamed to disk as it
// arrives and a refusal never waits for the whole upload.
func (s *server) adminImportStage(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, importBodyLimit)
	mr, err := r.MultipartReader()
	if err != nil {
		writeErr(w, http.StatusUnsupportedMediaType, "send the copy as multipart/form-data: the options first, then the file")
		return
	}
	opts := backup.RestoreOptions{Source: "api"}
	var password, upload string
	defer func() {
		if upload != "" {
			os.Remove(upload)
		}
	}()
	field := func(p *multipart.Part) (string, error) {
		b, err := io.ReadAll(io.LimitReader(p, 4<<10))
		return string(b), err
	}
	for upload == "" {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			s.importReadFailed(w, err)
			return
		}
		name := part.FormName()
		if name == "file" {
			f, err := os.CreateTemp(s.st.Dir(), ".reet-upload-*")
			if err != nil {
				writeFault(w, "could not take the upload", err)
				return
			}
			upload = f.Name()
			_, err = io.Copy(f, part)
			if cerr := f.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				s.importReadFailed(w, err)
				return
			}
			continue
		}
		v, err := field(part)
		if err != nil {
			s.importReadFailed(w, err)
			return
		}
		switch name {
		case "password":
			password = v
		case "ownerEmail":
			opts.OwnerEmail = v
		case "dropSessions":
			opts.DropSessions = v == "1" || v == "true"
		case "dropTokens":
			opts.DropTokens = v == "1" || v == "true"
		case "replace":
			opts.Replace = v == "1" || v == "true"
		case "publicUrl":
			opts.PublicURL = strings.TrimSpace(v)
		case "allowLiveSource":
			opts.AllowLiveSource = v == "1" || v == "true"
		}
	}
	if upload == "" {
		writeErr(w, 400, "the form has no copy: add it as the field \"file\", after the options")
		return
	}
	rep, err := svc.StageImportFile(r.Context(), s.st.Dir(), upload, password, opts)
	if err != nil {
		// The two refusals an owner can answer by saying so carry a code, so
		// a page can offer the matching choice without reading the sentence.
		switch {
		case errors.Is(err, backup.ErrLiveSource):
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error(), "code": "copy_source_live"})
		case errors.Is(err, backup.ErrNotEmpty):
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error(), "code": "controller_not_empty"})
		default:
			writeErr(w, 400, err.Error())
		}
		return
	}
	s.event(s.uid(r), "backup", "backup-import-staged", "", map[string]any{
		"id": rep.ID, "dropSessions": opts.DropSessions, "dropTokens": opts.DropTokens,
		"ownerChecked": strings.TrimSpace(opts.OwnerEmail) != "", "replace": opts.Replace,
		"allowLiveSource": opts.AllowLiveSource, "publicUrl": opts.PublicURL,
		"safetyCopy": rep.SafetyCopy, "secretsCleared": len(rep.Unreadable),
	})
	writeJSON(w, 200, map[string]any{"staged": true, "restartRequired": true, "report": rep, "notInCopy": backup.Checklist()})
}

func (s *server) importReadFailed(w http.ResponseWriter, err error) {
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		writeErr(w, http.StatusRequestEntityTooLarge, "that copy is larger than this build opens")
		return
	}
	writeErr(w, 400, "the upload could not be read: "+err.Error())
}

func (s *server) adminImportCancel(w http.ResponseWriter, r *http.Request) {
	svc := s.backupsOr(w)
	if svc == nil {
		return
	}
	if err := backup.CancelImport(s.st.Dir()); err != nil {
		writeFault(w, "could not cancel the restore", err)
		return
	}
	s.event(s.uid(r), "backup", "backup-import-cancelled", "", nil)
	writeJSON(w, 200, map[string]any{"pending": nil})
}
