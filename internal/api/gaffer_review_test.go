package api

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/skillbuddy"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

func TestBrowserManagerReview(t *testing.T) {
	s, u, _, project, _ := factoryMCPPathways(t)
	c, err := s.st.CreateMCPConnection(u.ID, "Review manager", "write", strings.Repeat("d", 64), time.Now().Add(time.Hour).UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	if err = s.st.SetMCPEnabled(u.ID, true); err != nil {
		t.Fatal(err)
	}
	in := outcomeRequest{Manager: &managerReview{Connection: c.ID, Nonce: strings.Repeat("a", 32)}}
	in.ProjectID = project
	in.Sessions = []gaffer.OutcomeSession{{Stages: []gaffer.OutcomeStageInput{{
		Kind: "code", Name: "Build", Prompt: "Implement export",
		Skills: []skillbuddy.Skill{{ID: "csv", Instructions: "Check headers"}},
	}}}}
	if s.checkManagerReview(u.ID, &in, false) == nil {
		t.Fatal("control off")
	}
	if err = s.st.SetMCPFactoryAccess(u.ID, store.FactoryAccess{ControlFactory: true}); err != nil {
		t.Fatal(err)
	}
	if err = s.checkManagerReview(u.ID, &in, false); err != nil {
		t.Fatal(err)
	}
	in.RequestID = in.Manager.Revision[:32]
	if err = s.checkManagerReview(u.ID, &in, true); err != nil || in.ControllerID != c.ID {
		t.Fatal(err)
	}
	stage := &in.Sessions[0].Stages[0]
	for field, value := range map[string]*string{
		"name": &stage.Name, "prompt": &stage.Prompt, "skill instructions": &stage.Skills[0].Instructions,
	} {
		original := *value
		*value = "changed"
		if s.checkManagerReview(u.ID, &in, true) == nil {
			t.Fatalf("accepted stale approval after changing %s", field)
		}
		*value = original
	}
	in.Objective = "changed"
	if s.checkManagerReview(u.ID, &in, true) == nil {
		t.Fatal("accepted stale approval")
	}
	in.Objective = ""
	in.Yolo = true
	if s.checkManagerReview(u.ID, &in, false) == nil {
		t.Fatal("accepted YOLO")
	}
	in.Yolo = false
	if s.checkManagerReview(u.ID+1, &in, false) == nil {
		t.Fatal("wrong account")
	}
	if err = s.st.SetMCPFactoryAccess(u.ID, store.FactoryAccess{}); err != nil {
		t.Fatal(err)
	}
	if s.checkManagerReview(u.ID, &in, true) == nil {
		t.Fatal("revoked authority")
	}
}

func TestBrowserManagerReviewRoundTrip(t *testing.T) {
	s, srv, owner, user := factoryMCPServer(t)
	uid := user.ID
	if _, err := s.gafferProviders.Save(gaffer.Principal{UserID: uid, CanUseLocal: true}, gaffer.Input{Name: "Review", Kind: "openai_compatible", BaseURL: srv.URL, LocalOnly: true, Enabled: true, MakeDefault: true, Model: "fake-model"}); err != nil {
		t.Fatal(err)
	}
	agent, _, err := s.st.EnrollSyncAgent(uid, "machine", "test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.st.BeginRemoteConnectionFor(uid, agent.ID, strings.Repeat("1", 32), terminalproto.Capabilities{ProtocolVersion: 1, OS: "linux", OSUser: "test", TerminalEnabled: true, TerminalControl: true, Readiness: terminalproto.Ready, ACP: true}); err != nil {
		t.Fatal(err)
	}
	project, err := s.st.CreateFolderProjectFor(uid, store.FolderProject{Host: agent.ID, Dir: "/work/billing", Name: "billing", IsRepo: true})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := s.st.CreateMCPConnection(uid, "Reviewer", "write", strings.Repeat("b", 64), time.Now().Add(time.Hour).UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	if err = s.st.SetMCPEnabled(uid, true); err != nil {
		t.Fatal(err)
	}
	if err = s.st.SetMCPFactoryAccess(uid, store.FactoryAccess{ControlFactory: true}); err != nil {
		t.Fatal(err)
	}
	input := outcomeRequest{Manager: &managerReview{Connection: conn.ID, Nonce: startRequest()}}
	input.OutcomeInput = gaffer.OutcomeInput{Objective: "Ship export", Tool: "opencode", ProjectID: project.ID, MaxReviews: 8, Hours: 24, Confirmed: true, Sessions: []gaffer.OutcomeSession{{Title: "Export", Prompt: "Add CSV export and test it."}}}
	post := func(path string, want int) string {
		t.Helper()
		b, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		status, result := gafferClient(t, owner, srv, "POST", "/api/v2/gaffer/outcomes"+path, string(b))
		if status != want {
			t.Fatalf("got %d, want %d: %s", status, want, result)
		}
		return result
	}
	var checked struct {
		Revision string `json:"reviewRevision"`
	}
	if err = json.Unmarshal([]byte(post("/check", 200)), &checked); err != nil || len(checked.Revision) != 64 {
		t.Fatalf("review %v %v", checked, err)
	}
	input.Manager.Revision = checked.Revision
	input.RequestID = checked.Revision[:32]
	input.Sessions[0].Title = "Changed"
	post("", 409)
	input.Sessions[0].Title = "Export"
	for range 2 {
		var created struct {
			ID           string `json:"id"`
			ControllerID int64  `json:"controllerId"`
		}
		if err = json.Unmarshal([]byte(post("", 201)), &created); err != nil || created.ID != input.RequestID || created.ControllerID != conn.ID {
			t.Fatalf("launch %v %v", created, err)
		}
	}
}
