package api

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/agentsoftware"
	"github.com/eyupio/reet.sh/internal/softwaremirror"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalbroker"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func mirrorTestArtifact(t *testing.T) (agentsoftware.Artifact, []byte) {
	t.Helper()
	binary := []byte("reviewed binary")
	var buffer bytes.Buffer
	gzipWriter := gzip.NewWriter(&buffer)
	writer := tar.NewWriter(gzipWriter)
	if err := writer.WriteHeader(&tar.Header{Name: "package/bin/opencode", Mode: 0o755, Size: int64(len(binary)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write(binary); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gzipWriter.Close(); err != nil {
		t.Fatal(err)
	}
	archive := buffer.Bytes()
	sum := sha512.Sum512(archive)
	archiveSum := sha256.Sum256(archive)
	binarySum := sha256.Sum256(binary)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(archive)
	}))
	t.Cleanup(server.Close)
	return agentsoftware.Artifact{
		URL:           server.URL + "/opencode.tgz",
		ArchiveSHA256: hex.EncodeToString(archiveSum[:]),
		ArchiveSize:   int64(len(archive)),
		SHA512:        base64.StdEncoding.EncodeToString(sum[:]),
		BinarySHA256:  hex.EncodeToString(binarySum[:]),
		BinarySize:    int64(len(binary)),
		Member:        "package/bin/opencode",
	}, archive
}

func TestSoftwareMirrorSettingsAndCache(t *testing.T) {
	srv, st, _, _, _ := privateFixture(t, AuthAccounts, "")
	uid, _ := st.DefaultOwner()
	cookie := terminalLogin(t, st, uid)
	artifact, archive := mirrorTestArtifact(t)
	srv.s.mirror = softwaremirror.New(t.TempDir(), artifact)

	request := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, bytes.NewReader([]byte(body)))
		if method != http.MethodGet {
			r.Header.Set("Content-Type", "application/json")
		}
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, r)
		return w
	}

	w := request(http.MethodGet, "/api/v2/settings/software-mirror", "")
	if w.Code != http.StatusOK {
		t.Fatalf("get: %d %s", w.Code, w.Body.String())
	}
	var view softwareMirrorView
	if err := json.Unmarshal(w.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if view.Enabled || view.Cached || view.Version != agentsoftware.OpenCodeReviewedVersion {
		t.Fatalf("fresh mirror setting: %+v", view)
	}

	put := request(http.MethodPut, "/api/v2/settings/software-mirror", `{"enabled":true}`)
	if put.Code != http.StatusOK {
		t.Fatalf("put: %d %s", put.Code, put.Body.String())
	}
	if err := json.Unmarshal(put.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if !view.Enabled || view.ChangedBy == "" || view.ChangedAt == 0 {
		t.Fatalf("enabled setting: %+v body=%s", view, put.Body.String())
	}

	cache := request(http.MethodPost, "/api/v2/settings/software-mirror/cache", "")
	if cache.Code != http.StatusOK {
		t.Fatalf("cache: %d %s", cache.Code, cache.Body.String())
	}
	if err := json.Unmarshal(cache.Body.Bytes(), &view); err != nil {
		t.Fatal(err)
	}
	if !view.Cached || view.Size != int64(len(archive)) || view.Digest != artifact.ArchiveSHA256 {
		t.Fatalf("cached setting: %+v", view)
	}

	events, err := st.ListEventsFor(uid, 50, "")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, event := range events {
		seen[event.Action] = true
	}
	if !seen["software-mirror-on"] || !seen["software-mirror-cache"] {
		t.Fatalf("audit: %v", seen)
	}
}

func TestPrivateSoftwareArtifactServesOnlyThePinnedDigest(t *testing.T) {
	srv, st, agent, secret, _ := privateFixture(t, AuthAccounts, "")
	artifact, archive := mirrorTestArtifact(t)
	srv.s.mirror = softwaremirror.New(t.TempDir(), artifact)
	if err := st.SetSetting(softwareMirrorKey, "1"); err != nil {
		t.Fatal(err)
	}
	handler := srv.s.privateHandler()
	path := "/private/v1/software/artifact/" + artifact.ArchiveSHA256

	rec := privateRequest(t, handler, http.MethodGet, path, "", agent.ID, secret, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("artifact: %d %s", rec.Code, rec.Body.String())
	}
	if !bytes.Equal(rec.Body.Bytes(), archive) {
		t.Fatalf("served %d bytes, want the archive", rec.Body.Len())
	}
	if rec.Header().Get("Content-Length") != "" && rec.Header().Get("Content-Length") != strconv.Itoa(len(archive)) {
		t.Fatalf("content length = %s", rec.Header().Get("Content-Length"))
	}

	if rec := privateRequest(t, handler, http.MethodGet, "/private/v1/software/artifact/not-the-digest", "", agent.ID, secret, true); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown digest: %d", rec.Code)
	}
	if rec := privateRequest(t, handler, http.MethodGet, path, "", agent.ID, "wrong-secret", true); rec.Code != http.StatusForbidden {
		t.Fatalf("wrong credential: %d", rec.Code)
	}
	if err := st.SetSetting(softwareMirrorKey, "0"); err != nil {
		t.Fatal(err)
	}
	if rec := privateRequest(t, handler, http.MethodGet, path, "", agent.ID, secret, true); rec.Code != http.StatusNotFound {
		t.Fatalf("disabled mirror: %d", rec.Code)
	}
}

// Downloading from the controller first is an owner or admin choice, off by
// default, audited like the mirror itself, and never on while the mirror is off.
func TestSoftwareMirrorFirstSetting(t *testing.T) {
	srv, st, _, _, _ := privateFixture(t, AuthAccounts, "")
	uid, _ := st.DefaultOwner()
	owner := terminalLogin(t, st, uid)
	memberUser, err := st.CreateUser("mirror-member@example.test", "Member", "member", "hash")
	if err != nil {
		t.Fatal(err)
	}
	member := terminalLogin(t, st, memberUser.ID)
	put := func(cookie, body string) (int, softwareMirrorView) {
		r := httptest.NewRequest(http.MethodPut, "/api/v2/settings/software-mirror", bytes.NewReader([]byte(body)))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "https://reet.example")
		r.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, r)
		var view softwareMirrorView
		_ = json.Unmarshal(w.Body.Bytes(), &view)
		return w.Code, view
	}

	view, err := srv.s.softwareMirrorViewNow()
	if err != nil || view.Preferred {
		t.Fatalf("fresh setting must be registry first: %+v %v", view, err)
	}
	if code, _ := put(owner, `{"preferred":true}`); code != http.StatusConflict {
		t.Fatalf("preferring a mirror that is off: %d", code)
	}
	if srv.s.softwareMirrorPreferred() {
		t.Fatal("preferred while the mirror is off")
	}
	if code, _ := put(owner, `{"enabled":true}`); code != http.StatusOK {
		t.Fatalf("enable: %d", code)
	}
	if code, _ := put(member, `{"preferred":true}`); code != http.StatusForbidden {
		t.Fatalf("a member changed the preference: %d", code)
	}
	if srv.s.softwareMirrorPreferred() {
		t.Fatal("a member's request took effect")
	}
	code, view := put(owner, `{"preferred":true}`)
	if code != http.StatusOK || !view.Enabled || !view.Preferred || view.ChangedBy == "" || view.ChangedAt == 0 {
		t.Fatalf("prefer: %d %+v", code, view)
	}
	if !srv.s.softwareMirrorPreferred() {
		t.Fatal("the preference did not take effect")
	}
	// Turning the mirror off turns the preference off with it.
	if code, view := put(owner, `{"enabled":false}`); code != http.StatusOK || view.Preferred {
		t.Fatalf("disable: %d %+v", code, view)
	}
	if srv.s.softwareMirrorPreferred() {
		t.Fatal("preferred after the mirror was turned off")
	}
	if code, view := put(owner, `{"enabled":true}`); code != http.StatusOK || view.Preferred {
		t.Fatalf("turning the mirror back on brought the preference back: %d %+v", code, view)
	}
	if code, _ := put(owner, `{}`); code != http.StatusBadRequest {
		t.Fatalf("empty change: %d", code)
	}

	events, err := st.ListEventsFor(uid, 50, "")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, event := range events {
		seen[event.Action] = true
	}
	if !seen["software-mirror-first-on"] {
		t.Fatalf("the preference was not audited: %v", seen)
	}
}

// A machine enrolled with a personal token has the archive only while its connection is open, which revoking the
// token closes for good. It sends no token with this request, so its secret alone must not be enough.
func TestATokenEnrolledMachineDownloadsOnlyWhileItIsConnected(t *testing.T) {
	srv, st, _, _, _ := privateFixture(t, AuthAccounts, "")
	uid, _ := st.DefaultOwner()
	agent, secret, err := st.EnrollSyncAgentVia(uid, "token-box", "test", "", store.EnrolledByToken)
	if err != nil {
		t.Fatal(err)
	}
	artifact, _ := mirrorTestArtifact(t)
	srv.s.mirror = softwaremirror.New(t.TempDir(), artifact)
	if err := st.SetSetting(softwareMirrorKey, "1"); err != nil {
		t.Fatal(err)
	}
	download := func() (int, string) {
		rec := privateRequest(t, srv.s.privateHandler(), http.MethodGet, "/private/v1/software/artifact/"+artifact.ArchiveSHA256, "", agent.ID, secret, true)
		return rec.Code, rec.Body.String()
	}
	if code, body := download(); code != http.StatusForbidden || !strings.Contains(body, "enrolled with a personal token") {
		t.Fatalf("with its secret alone: %d %s", code, body)
	}
	record, err := st.BeginRemoteConnectionFor(uid, agent.ID, terminalbroker.ID(), worktreeCaps("opencode"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := srv.s.terminals.Connect(uid, agent.ID, record.Generation, true, func(context.Context, terminalproto.Message) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if code, body := download(); code != http.StatusOK {
		t.Fatalf("while connected: %d %s", code, body)
	}
	tokens, _ := st.ListAPITokens(uid)
	r := httptest.NewRequest(http.MethodDelete, "/api/v2/tokens?id="+strconv.FormatInt(tokens[0].ID, 10), nil)
	r.Header.Set("Origin", "https://reet.example")
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: terminalLogin(t, st, uid)})
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, r)
	if w.Code != http.StatusNoContent {
		t.Fatalf("revoke: %d %s", w.Code, w.Body.String())
	}
	if code, body := download(); code != http.StatusForbidden {
		t.Fatalf("after its token was revoked: %d %s", code, body)
	}
}
