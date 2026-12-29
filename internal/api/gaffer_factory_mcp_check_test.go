package api

import (
	"context"
	"strings"
	"testing"

	"github.com/eyupio/reet.sh/internal/store"
)

// A launch reet cannot confirm is checked over MCP as on the page, never
// tried again blind: a read says so, a retry is refused until the check, and
// the check settles it from what the machine reported, here a launch it
// never received.
func TestFactoryMCPChecksALaunchItIsNotSureStartedBeforeTryingAgain(t *testing.T) {
	t.Parallel()
	s, user, write := factoryMCPFixture(t)
	ctx := context.Background()
	request := strings.Repeat("9", 32)
	o := factoryRecord(t, s, user.ID, "e", "failed", func(p *store.GafferOutcomeSession) {
		p.UnsureRequest, p.Note = request, "reet could not tell whether the session started."
	})
	args := map[string]any{"outcome_id": o.ID, "pipeline": "a"}

	read, err := s.executeMCPFactory(ctx, write, "reet_get_factory_outcome", map[string]any{"outcome_id": o.ID})
	if err != nil {
		t.Fatal(err)
	}
	if needs, _ := pipelinesOf(t, read["outcome"])[0]["needs"].(string); !strings.Contains(needs, "not sure it started") || !strings.Contains(needs, "reet_check_pipeline_launch") {
		t.Fatalf("needs of an uncertain pipeline: %q", needs)
	}

	if _, err := s.executeMCPFactory(ctx, write, "reet_retry_pipeline", args); err == nil || !strings.Contains(err.Error(), "reet_check_pipeline_launch") {
		t.Fatalf("retry before the check: %v", err)
	}
	if now, err := s.st.GafferOutcomeFor(user.ID, o.ID); err != nil || now.Revision != o.Revision {
		t.Fatalf("a refused retry changed the outcome: %+v %v", now.Sessions[0], err)
	}

	// A key the outcome does not have is named, not taken for a launch already checked.
	for _, name := range []string{"reet_check_pipeline_launch", "reet_retry_pipeline"} {
		if _, err := s.executeMCPFactory(ctx, write, name, map[string]any{"outcome_id": o.ID, "pipeline": "z"}); err == nil || !strings.Contains(err.Error(), `has no pipeline "z"`) {
			t.Fatalf("%s of an unknown pipeline: %v", name, err)
		}
	}

	out, err := s.executeMCPFactory(ctx, write, "reet_check_pipeline_launch", args)
	if err != nil || out["applied"] != true || !strings.Contains(out["note"].(string), "Not started") {
		t.Fatalf("check: %v %v", out, err)
	}
	now, err := s.st.GafferOutcomeFor(user.ID, o.ID)
	if err != nil || now.Sessions[0].UnsureRequest != "" || now.Sessions[0].State != "failed" {
		t.Fatalf("after the check: %+v %v", now.Sessions[0], err)
	}

	// Settled, it is an ordinary failure: the check has nothing more to find, and a retry goes ahead.
	if _, err := s.executeMCPFactory(ctx, write, "reet_check_pipeline_launch", args); err == nil || !strings.Contains(err.Error(), "already knows") {
		t.Fatalf("a second check: %v", err)
	}
	if out, err := s.executeMCPFactory(ctx, write, "reet_retry_pipeline", args); err != nil || out["applied"] != true {
		t.Fatalf("retry after the check: %v %v", out, err)
	}
}

// Checked after the person stopped its outcome, a launch that started nothing leaves the pipeline stopped, and the
// answer does not say that it started.
func TestFactoryMCPCheckOfAStoppedPipelineDoesNotSayItStarted(t *testing.T) {
	t.Parallel()
	s, user, write := factoryMCPFixture(t)
	o := factoryRecord(t, s, user.ID, "e", "unfollowed", func(p *store.GafferOutcomeSession) { p.Stage, p.UnsureRequest = 1, strings.Repeat("9", 32) })
	if _, err := s.st.UpdateGafferOutcomeFor(user.ID, o.ID, o.Revision, func(o *store.GafferOutcome) bool { o.State = "stopped"; return true }); err != nil {
		t.Fatal(err)
	}
	out, err := s.executeMCPFactory(context.Background(), write, "reet_check_pipeline_launch", map[string]any{"outcome_id": o.ID, "pipeline": "a"})
	if err != nil {
		t.Fatal(err)
	}
	if note, _ := out["note"].(string); !strings.HasPrefix(note, "Not started: the machine started no session") || strings.Contains(note, "did start") {
		t.Fatalf("the check's answer: %q", note)
	}
	if now, err := s.st.GafferOutcomeFor(user.ID, o.ID); err != nil || now.Sessions[0].State != "cancelled" || now.Sessions[0].UnsureRequest != "" {
		t.Fatalf("after the check: %+v %v", now.Sessions[0], err)
	}
}
