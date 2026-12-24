package api

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"strconv"
	"time"

	"github.com/eyupio/reet.sh/internal/setup"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// The setup tools answer names, states and field names: never a setup's text,
// a path on a machine, a diff line, a fingerprint or a journal. Comparing holds
// no read, so a copy cannot be started from it; starting and undoing a copy
// stay the person's own reviewed steps on the Setups page.

func mcpSetupTool(name string) bool {
	return name == "reet_list_setups" || name == "reet_compare_setup" || name == "reet_get_setup_copy"
}

func (s *server) executeMCPSetups(ctx context.Context, access mcpAccess, name string, args map[string]any) (map[string]any, error) {
	if access.User.Role == "viewer" {
		return nil, errors.New("Setups need a writer account.")
	}
	switch name {
	case "reet_list_setups":
		return s.mcpListSetups(access.User.ID)
	case "reet_compare_setup":
		return s.mcpCompareSetup(ctx, access, args)
	}
	return s.mcpGetSetupCopy(access.User.ID, args)
}

func (s *server) mcpListSetups(uid int64) (map[string]any, error) {
	list, err := s.st.SavedSetupsFor(uid)
	if err != nil {
		return nil, errors.New("could not read saved setups")
	}
	machineRows := func(rows []store.SavedSetupMachine, checked bool) []any {
		out := []any{}
		for _, m := range rows {
			row := map[string]any{"id": m.AgentID, "name": m.Host}
			if checked {
				row["state"] = m.State
				if m.CheckedAt != 0 {
					row["checked_at"] = m.CheckedAt
				}
				if m.Code != "" {
					row["code"] = m.Code
				}
			}
			out = append(out, row)
		}
		return out
	}
	saved := []any{}
	for _, v := range list {
		var items []struct {
			Agent string `json:"agent"`
			Kind  string `json:"kind"`
			Name  string `json:"name"`
			Bytes int    `json:"bytes"`
		}
		files := []any{}
		if json.Unmarshal(v.Items, &items) == nil {
			for _, item := range items {
				files = append(files, map[string]any{"agent": item.Agent, "kind": item.Kind, "name": item.Name, "bytes": item.Bytes})
			}
		}
		saved = append(saved, map[string]any{
			"id": v.ID, "name": v.Name, "source_host": v.SourceHost, "read_at": v.ReadAt, "files": files,
			"offered_to_new_machines": v.ForNewMachines,
			"machines":                machineRows(v.Machines, true),
			"new_machines":            machineRows(v.NewMachines, false),
		})
	}
	records, err := s.st.SetupProfilesFor(uid)
	if err != nil {
		return nil, errors.New("could not read setup profiles")
	}
	profiles := []any{}
	for _, p := range records {
		profiles = append(profiles, map[string]any{"name": p.Name, "revision": p.Revision, "updated_at": p.UpdatedAt})
	}
	return map[string]any{"saved": saved, "profiles": profiles}, nil
}

// mcpCompareSetup reviews one whole saved setup against machines, as the
// Setups page does, and remembers how each stood. It keeps no read.
func (s *server) mcpCompareSetup(ctx context.Context, access mcpAccess, args map[string]any) (map[string]any, error) {
	uid := access.User.ID
	id, _ := args["setup_id"].(string)
	ids, _ := args["machine_ids"].([]any)
	if len(ids) > maxBatchMachines {
		return nil, errors.New("Choose at most " + strconv.Itoa(maxBatchMachines) + " machines.")
	}
	if !s.terminalEnabled() {
		return nil, errors.New("Comparing setups needs terminal access, which this reet does not have turned on.")
	}
	began := time.Now().UnixMilli()
	saved, raw, err := s.st.SavedSetupItemsFor(uid, id)
	if errors.Is(err, store.ErrSavedSetupNotFound) {
		return nil, errors.New("That saved setup doesn't exist. Use reet_list_setups for the ids.")
	}
	if err != nil {
		return nil, errors.New("could not read the saved setup")
	}
	var items []terminalproto.SetupItem
	// An older release may have stored what today's check refuses.
	if json.Unmarshal(raw, &items) != nil || setup.CheckFleetItems(items) != nil {
		return nil, errors.New("That saved setup holds something this version of reet won't copy. Read the machine again and save it afresh.")
	}
	agents, err := s.st.SyncAgentsFor(uid)
	if err != nil {
		return nil, errors.New("could not read machines")
	}
	hosts := make(map[string]string, len(agents))
	var targets []string
	for _, a := range agents {
		hosts[a.ID] = a.Host
		if len(ids) == 0 {
			targets = append(targets, a.ID)
		}
	}
	seen := map[string]bool{}
	for _, v := range ids {
		if target, ok := v.(string); ok && !seen[target] {
			seen[target] = true
			targets = append(targets, target)
		}
	}
	// No machine is the source of a saved setup, so none is left out as it.
	reviewed := s.reviewSetup(ctx, uid, hosts, "", items, targets)
	rows := map[string]setupMachine{}
	for _, m := range reviewed {
		rows[m.AgentID] = m
	}
	// The whole saved setup was reviewed, so the answer is remembered. A caller who
	// left part way makes every machine not heard from look like it failed.
	if ctx.Err() == nil {
		if err := s.st.SetSavedSetupMachinesFor(uid, saved.ID, savedMachineRows(rows, began), false); err != nil {
			log.Printf("saved setup %s: remember machines: %v", saved.ID, err)
		}
	}
	s.event(uid, "mcp", "mcp-call", "", map[string]any{"connection": access.Connection.Name, "tool": "reet_compare_setup", "saved": saved.Name, "machines": len(reviewed)})
	machines := []any{}
	for _, m := range reviewed {
		state := "left_out"
		switch m.State {
		case "ready":
			state = "differs"
		case "unchanged":
			state = "same"
		}
		files := []any{}
		for _, f := range m.Files {
			fields := f.Fields
			if fields == nil {
				fields = []string{}
			}
			files = append(files, map[string]any{"agent": f.Agent, "kind": f.Kind, "name": f.Name, "state": f.State, "fields": fields})
		}
		row := map[string]any{"id": m.AgentID, "name": m.Host, "state": state, "files": files}
		if m.Code != "" {
			row["code"] = m.Code
		}
		if m.Reason != "" {
			row["reason"] = m.Reason
		}
		machines = append(machines, row)
	}
	return map[string]any{"setup": map[string]any{"id": saved.ID, "name": saved.Name}, "machines": machines}, nil
}

// mcpGetSetupCopy reads one copy of a setup: the newest, or one by id.
func (s *server) mcpGetSetupCopy(uid int64, args map[string]any) (map[string]any, error) {
	var batch store.SetupBatch
	if id, _ := args["copy_id"].(string); id != "" {
		var err error
		if batch, err = s.st.SetupBatchFor(uid, id); errors.Is(err, store.ErrSetupBatchNotFound) {
			return nil, errors.New("That setup copy doesn't exist.")
		} else if err != nil {
			return nil, errors.New("could not read the setup copy")
		}
	} else {
		recent, err := s.st.RecentSetupBatchesFor(uid, 1)
		if err != nil {
			return nil, errors.New("could not read setup copies")
		}
		if len(recent) == 0 {
			return map[string]any{"copy": nil}, nil
		}
		batch = recent[0]
	}
	members := []any{}
	for _, m := range batch.Members {
		row := map[string]any{"position": m.Position, "id": m.AgentID, "name": m.Host, "state": m.State, "undone": m.UndoneAt > 0}
		if m.Code != "" {
			row["code"] = m.Code
		}
		if m.Reason != "" {
			row["reason"] = m.Reason
		}
		members = append(members, row)
	}
	return map[string]any{"copy": map[string]any{
		"id": batch.ID, "source_host": batch.SourceHost, "read_at": batch.ReadAt, "state": batch.State, "widens": batch.Widens,
		"created_at": batch.CreatedAt, "updated_at": batch.UpdatedAt, "members": members,
	}}, nil
}
