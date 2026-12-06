package scan

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/contentobs"
	"github.com/eyupio/reet.sh/internal/skillbundle"
)

func TestObservationNegotiatesBeforeReading(t *testing.T) {
	for _, status := range []int{404, 405, 200, 403} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("X-Reet-Agent") != "agent" || r.Header.Get("X-Reet-Agent-Key") != "secret" {
					t.Error("missing enrollment")
				}
				if status != 200 {
					w.WriteHeader(status)
					return
				}
				json.NewEncoder(w).Encode(contentobs.Grant{SchemaVersion: 99, ScanID: strings.Repeat("a", 48), ExpiresAt: time.Now().Add(time.Minute).UnixMilli()})
			}))
			defer srv.Close()
			calls := 0
			err := reportContentObservationsWith(context.Background(), agentConfig{Server: srv.URL, ID: "agent", Secret: "secret"}, "test", func(context.Context, agentConfig, contentobs.Grant) contentobs.Report {
				calls++
				return contentobs.Report{}
			})
			if calls != 0 {
				t.Fatal("read before capability negotiated")
			}
			if status == 403 && err == nil {
				t.Fatal("authorization failure hidden")
			}
			if status != 403 && err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestObservationExactBytesMetadataOnlyAndUnsafeFiles(t *testing.T) {
	home := t.TempDir()
	root := filepath.Join(home, ".agents", "skills", "demo")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	original := []byte("---\r\nname: demo\r\n---\r\nPRIVATE_INSTRUCTIONS\r\n")
	if err := os.WriteFile(filepath.Join(root, "SKILL.md"), original, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "data.bin"), []byte{0, 255, 1}, 0700); err != nil {
		t.Fatal(err)
	}
	c := agentConfig{Home: home, Host: "laptop"}
	g := contentobs.Grant{SchemaVersion: 1, ScanID: strings.Repeat("a", 48), ExpiresAt: time.Now().Add(time.Minute).UnixMilli()}
	report := collectContentObservations(context.Background(), c, g)
	if err := report.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(report.Scopes) != 1 || len(report.Scopes[0].Skills) != 1 {
		t.Fatal(report)
	}
	m, err := skillbundle.Scan(root, skillbundle.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if report.Scopes[0].Skills[0].Digest != m.Digest {
		t.Fatal("digest lost byte/mode parity")
	}
	raw, _ := json.Marshal(report)
	for _, secret := range []string{"PRIVATE_INSTRUCTIONS", "SKILL.md", "data.bin", root} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("report includes private data %s", secret)
		}
	}
	if err = os.Symlink(filepath.Join(root, "data.bin"), filepath.Join(root, "linked")); err != nil {
		t.Fatal(err)
	}
	report = collectContentObservations(context.Background(), c, g)
	if err = report.Validate(); err != nil {
		t.Fatal(err)
	}
	v := report.Scopes[0].Skills[0]
	if v.Complete || v.Digest != "" || report.Scopes[0].Complete || len(v.Issues) == 0 {
		t.Fatal("unsafe scan became comparable", report)
	}
	after, err := os.ReadFile(filepath.Join(root, "SKILL.md"))
	if err != nil || string(after) != string(original) {
		t.Fatal("scan modified contents", err)
	}
}
func TestObservationNegotiatedReportAndRedirectDoesNotLeak(t *testing.T) {
	calls := 0
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls++; t.Error("followed redirect with credentials") }))
	defer target.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, 307) }))
	defer source.Close()
	if err := reportContentObservations(context.Background(), agentConfig{Server: source.URL, Secret: "secret"}, "test"); err == nil || calls != 0 {
		t.Fatal(err, calls)
	}
	var received contentobs.Report
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/prepare") {
			json.NewEncoder(w).Encode(contentobs.Grant{SchemaVersion: 1, ScanID: strings.Repeat("a", 48), ExpiresAt: time.Now().Add(time.Minute).UnixMilli()})
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&received); err != nil {
			t.Error(err)
		}
		w.WriteHeader(200)
	}))
	defer srv.Close()
	if err := reportContentObservations(context.Background(), agentConfig{Server: srv.URL, Home: t.TempDir()}, "test"); err != nil {
		t.Fatal(err)
	}
	if received.SchemaVersion != 1 || received.Scopes == nil {
		t.Fatal(received)
	}
}

func TestObservationBudgetMarksRemainingSkillsIncomplete(t *testing.T) {
	home := t.TempDir()
	// Large regular files exhaust the shared budget. A later skill remains an
	// explicit incomplete record instead of a comparable empty/missing skill.
	payload := bytes.Repeat([]byte("x"), int(skillbundle.MaxBytes))
	for i := 0; i < 9; i++ {
		root := filepath.Join(home, ".agents", "skills", fmt.Sprintf("skill-%02d", i))
		if err := os.MkdirAll(root, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "SKILL.md"), payload, 0600); err != nil {
			t.Fatal(err)
		}
	}
	r := collectContentObservations(context.Background(), agentConfig{Home: home}, contentobs.Grant{ScanID: strings.Repeat("a", 48)})
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(r.Scopes) != 1 || r.Scopes[0].Complete || len(r.Scopes[0].Skills) != 9 {
		t.Fatal(r)
	}
	var completeBytes int64
	incomplete := 0
	for _, v := range r.Scopes[0].Skills {
		if v.Complete {
			completeBytes += v.Bytes
		} else {
			incomplete++
			if v.Digest != "" {
				t.Fatal("partial digest")
			}
		}
	}
	if completeBytes > contentobs.MaxScanBytes || incomplete < 2 {
		t.Fatal("budget not enforced", completeBytes, incomplete)
	}
}
func TestObservationCancellationDoesNotDispatch(t *testing.T) {
	posts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posts++
		json.NewEncoder(w).Encode(contentobs.Grant{SchemaVersion: 1, ScanID: strings.Repeat("a", 48), ExpiresAt: time.Now().Add(time.Minute).UnixMilli()})
	}))
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	err := reportContentObservationsWith(ctx, agentConfig{Server: srv.URL}, "test", func(context.Context, agentConfig, contentobs.Grant) contentobs.Report {
		cancel()
		return contentobs.Report{}
	})
	if !errors.Is(err, context.Canceled) || posts != 1 {
		t.Fatal(err, posts)
	}
}

func observedSkill(t *testing.T, r contentobs.Report, agent, name string) contentobs.Skill {
	t.Helper()
	for _, s := range r.Scopes {
		if s.Agent == agent && s.Project == "" {
			for _, v := range s.Skills {
				if v.Name == name {
					return v
				}
			}
		}
	}
	t.Fatalf("no %s skill %s in %+v", agent, name, r)
	return contentobs.Skill{}
}

func TestObservationFollowsReetsOwnLinksAndChargesNothingForAnUnopenedRoot(t *testing.T) {
	home := t.TempDir()
	writeSkill(t, filepath.Join(home, ".agents", "skills", "alpha"))
	mkdirs(t, home, ".claude/skills")
	symlink(t, filepath.Join("..", "..", ".agents", "skills", "alpha"), filepath.Join(home, ".claude", "skills", "alpha"))
	// Nine skills outside the skills folders, each linked from ~/.claude/skills.
	// Left unread, none may use up the scan budget, so the real skill still opens.
	for i := 0; i < 9; i++ {
		name := fmt.Sprintf("s-%d", i)
		root := filepath.Join(home, "elsewhere", name)
		writeSkill(t, root)
		symlink(t, root, filepath.Join(home, ".claude", "skills", name))
	}
	writeSkill(t, filepath.Join(home, ".claude", "skills", "zeta"))
	r := collectContentObservations(context.Background(), agentConfig{Home: home}, contentobs.Grant{ScanID: strings.Repeat("a", 48)})
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	agents := observedSkill(t, r, "agents", "alpha")
	alpha := observedSkill(t, r, "claude", "alpha")
	if !alpha.Complete || alpha.Digest == "" || alpha.Digest != agents.Digest || len(alpha.Issues) != 0 {
		t.Fatalf("a link to reet's copy should read as that copy: %+v vs %+v", alpha, agents)
	}
	for i := 0; i < 9; i++ {
		v := observedSkill(t, r, "claude", fmt.Sprintf("s-%d", i))
		if v.Complete || v.Digest != "" || v.Files != 0 || strings.Join(v.Issues, ",") != "root_not_regular_directory" {
			t.Fatalf("a link out of the skills folders must stay unread: %+v", v)
		}
	}
	if zeta := observedSkill(t, r, "claude", "zeta"); !zeta.Complete || zeta.Digest == "" || len(zeta.Issues) != 0 {
		t.Fatalf("unopened roots must not use up the budget: %+v", zeta)
	}
}

func TestObservationNeverReadsALinkOutOfTheSkillsFolders(t *testing.T) {
	home := t.TempDir()
	outside := filepath.Join(home, "private", "secret")
	writeSkill(t, outside)
	mkdirs(t, home, ".claude/skills")
	symlink(t, outside, filepath.Join(home, ".claude", "skills", "direct"))
	// A chain that starts inside the skills folders and ends outside them.
	symlink(t, outside, filepath.Join(home, ".agents", "skills", "hop"))
	symlink(t, filepath.Join("..", "..", ".agents", "skills", "hop"), filepath.Join(home, ".claude", "skills", "chain"))
	r := collectContentObservations(context.Background(), agentConfig{Home: home}, contentobs.Grant{ScanID: strings.Repeat("a", 48)})
	for _, name := range []string{"direct", "chain"} {
		v := observedSkill(t, r, "claude", name)
		if v.Complete || v.Digest != "" || v.Files != 0 || strings.Join(v.Issues, ",") != "root_not_regular_directory" {
			t.Fatalf("%s led outside and must stay unread: %+v", name, v)
		}
	}
}

func TestObservationBrokenAndLoopingLinksDoNotFailTheCollection(t *testing.T) {
	home := t.TempDir()
	mkdirs(t, home, ".claude/skills", ".agents/skills")
	symlink(t, filepath.Join("..", "..", ".agents", "skills", "gone"), filepath.Join(home, ".claude", "skills", "broken"))
	symlink(t, "loop-b", filepath.Join(home, ".claude", "skills", "loop-a"))
	symlink(t, "loop-a", filepath.Join(home, ".claude", "skills", "loop-b"))
	writeSkill(t, filepath.Join(home, ".claude", "skills", "zeta"))
	r := collectContentObservations(context.Background(), agentConfig{Home: home}, contentobs.Grant{ScanID: strings.Repeat("a", 48)})
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	// The folder listing may or may not name a link that leads nowhere; if it
	// does, it must be reported as unread.
	for _, sc := range r.Scopes {
		for _, v := range sc.Skills {
			if (v.Name == "broken" || strings.HasPrefix(v.Name, "loop-")) && (v.Complete || v.Digest != "" || len(v.Issues) == 0) {
				t.Fatalf("%+v", v)
			}
		}
	}
	if zeta := observedSkill(t, r, "claude", "zeta"); !zeta.Complete || zeta.Digest == "" {
		t.Fatalf("%+v", zeta)
	}
}

func TestObservationFollowsALinkWhenTheHomeItselfIsBehindALink(t *testing.T) {
	real := t.TempDir()
	home := filepath.Join(t.TempDir(), "home")
	symlink(t, real, home)
	writeSkill(t, filepath.Join(real, ".agents", "skills", "alpha"))
	mkdirs(t, real, ".claude/skills")
	symlink(t, filepath.Join("..", "..", ".agents", "skills", "alpha"), filepath.Join(real, ".claude", "skills", "alpha"))
	r := collectContentObservations(context.Background(), agentConfig{Home: home}, contentobs.Grant{ScanID: strings.Repeat("a", 48)})
	if a, b := observedSkill(t, r, "claude", "alpha"), observedSkill(t, r, "agents", "alpha"); !a.Complete || a.Digest == "" || a.Digest != b.Digest {
		t.Fatalf("%+v vs %+v", a, b)
	}
}
