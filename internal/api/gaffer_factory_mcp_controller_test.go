package api

import (
	"context"
	"strings"
	"testing"
)

func startWithControl(t *testing.T, switchOn bool, extra map[string]any) (*server, int64, mcpAccess, map[string]any, error) {
	t.Helper()
	s, user, write, project, _ := factoryMCPPathways(t)
	write.Connection.ControlFactory = switchOn
	args := pathwayStartArgs(project, "", nil)
	delete(args, "pathway")
	args["control"] = true
	for k, v := range extra {
		args[k] = v
	}
	out, err := s.executeMCPFactory(context.Background(), write, "reet_start_outcome", args)
	return s, user.ID, write, out, err
}

func TestStartWithControlNeedsTheSwitch(t *testing.T) {
	t.Parallel()
	s, uid, _, _, err := startWithControl(t, false, nil)
	if err == nil || !strings.Contains(err.Error(), "May control Factory outcomes") {
		t.Fatalf("start without the switch: %v", err)
	}
	if rows, _ := s.st.GafferOutcomesFor(uid); len(rows) != 0 {
		t.Fatalf("%d outcomes started", len(rows))
	}
}

func TestStartWithControlRecordsTheController(t *testing.T) {
	t.Parallel()
	s, uid, write, out, err := startWithControl(t, true, nil)
	if err != nil || out["applied"] != true {
		t.Fatalf("start: %v %v", out, err)
	}
	rows, _ := s.st.GafferOutcomesFor(uid)
	if len(rows) != 1 || rows[0].ControllerID != 2 || rows[0].Automation {
		t.Fatalf("stored outcome: %+v", rows)
	}
	got, err := s.executeMCPFactory(context.Background(), write, "reet_get_factory_outcome", map[string]any{"outcome_id": rows[0].ID})
	if err != nil || got["outcome"].(map[string]any)["decisions_by"] != "agent" {
		t.Fatalf("read: %v %v", got, err)
	}
}

func TestStartWithControlRefusesReportsByItself(t *testing.T) {
	t.Parallel()
	s, uid, _, _, err := startWithControl(t, true, map[string]any{"reports_by_itself": true})
	if err == nil {
		t.Fatal("started with both")
	}
	if rows, _ := s.st.GafferOutcomesFor(uid); len(rows) != 0 {
		t.Fatalf("%d outcomes started", len(rows))
	}
}
