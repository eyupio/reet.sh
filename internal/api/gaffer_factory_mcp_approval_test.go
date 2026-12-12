package api

import (
	"context"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
)

// The controlling agent asks for YOLO, the person says yes, and the agent keeps
// control and keeps steering on YOLO; a no clears the ask and leaves YOLO off.
func TestControllerAsksForYoloAndKeepsControl(t *testing.T) {
	t.Parallel()
	s, uid, write, o := controlledRecord(t)
	ctx := context.Background()
	if _, err := s.st.UpdateGafferOutcomeFor(uid, o.ID, o.Revision, func(o *store.GafferOutcome) bool {
		o.Tool = "claude"
		for i := range o.Sessions {
			for j := range o.Sessions[i].Stages {
				o.Sessions[i].Stages[j].Tool = "claude"
			}
		}
		return true
	}); err != nil {
		t.Fatal(err)
	}
	ask := map[string]any{"outcome_id": o.ID, "kind": "yolo", "reason": "A command waits on me and I cannot answer it."}

	if _, err := s.executeMCPFactory(ctx, write, "reet_request_approval", ask); err == nil || !strings.Contains(err.Error(), "Nothing was asked") {
		t.Fatalf("asked while the account does not allow YOLO: %v", err)
	}
	if err := s.st.SetSetting(yoloSettingKey, "1"); err != nil {
		t.Fatal(err)
	}

	other := write
	other.Connection = store.MCPConnection{ID: write.Connection.ID + 100, Name: "other", Scope: "write"}
	if _, err := s.executeMCPFactory(ctx, other, "reet_request_approval", ask); err == nil || !strings.Contains(err.Error(), "Only the agent controlling") {
		t.Fatalf("another connection asked: %v", err)
	}
	if out, err := s.executeMCPFactory(ctx, write, "reet_request_approval", ask); err != nil || out["applied"] != true {
		t.Fatalf("ask: %v %v", out, err)
	}
	asked, _ := s.st.GafferOutcomeFor(uid, o.ID)
	if _, err := s.executeMCPFactory(ctx, write, "reet_request_approval", ask); err != nil {
		t.Fatal(err)
	}
	if again, _ := s.st.GafferOutcomeFor(uid, o.ID); again.Revision != asked.Revision {
		t.Fatalf("the same ask again moved the revision: %d -> %d", asked.Revision, again.Revision)
	}
	got, _ := s.executeMCPFactory(ctx, write, "reet_get_factory_outcome", map[string]any{"outcome_id": o.ID})
	if r, _ := got["outcome"].(map[string]any)["approval_request"].(map[string]any); r["kind"] != "yolo" || r["reason"] != ask["reason"] {
		t.Fatalf("read: %v", got)
	}

	cur, _ := s.st.GafferOutcomeFor(uid, o.ID)
	if _, _, err := s.gafferProviders.AnswerOutcomeApproval(ctx, uid, o.ID, cur.Revision, false); err != nil {
		t.Fatal(err)
	}
	if cur, _ = s.st.GafferOutcomeFor(uid, o.ID); cur.ApprovalAsk != nil || cur.Yolo {
		t.Fatalf("declined: %+v", cur)
	}
	if _, _, err := s.gafferProviders.AnswerOutcomeApproval(ctx, uid, o.ID, cur.Revision, true); err == nil {
		t.Fatal("approved with nothing asked")
	}

	if _, err := s.executeMCPFactory(ctx, write, "reet_request_approval", ask); err != nil {
		t.Fatal(err)
	}
	cur, _ = s.st.GafferOutcomeFor(uid, o.ID)
	if _, _, err := s.gafferProviders.AnswerOutcomeApproval(ctx, uid, o.ID, cur.Revision, true); err != nil {
		t.Fatal(err)
	}
	cur, _ = s.st.GafferOutcomeFor(uid, o.ID)
	if !cur.Yolo || cur.ControllerID != write.Connection.ID || cur.Automation || cur.ApprovalAsk != nil {
		t.Fatalf("approved: %+v", cur)
	}
	// Another connection stays refused on a YOLO outcome; only the controller steers.
	steer := map[string]any{"outcome_id": o.ID, "pipeline": "c", "text": "go on", "request_id": strings.Repeat("b", 32), "confirm": true}
	if _, err := s.executeMCPFactory(ctx, other, "reet_tell_pipeline_agent", steer); err == nil || !strings.Contains(err.Error(), "runs on YOLO") {
		t.Fatalf("another connection steered a YOLO outcome: %v", err)
	}
	// Steering is no longer refused for the controller.
	_, err := s.executeMCPFactory(ctx, write, "reet_tell_pipeline_agent", map[string]any{"outcome_id": o.ID, "pipeline": "c", "text": "go on", "request_id": strings.Repeat("a", 32), "confirm": true})
	if err != nil && strings.Contains(err.Error(), "runs on YOLO") {
		t.Fatalf("steering refused on YOLO: %v", err)
	}
}
