package api

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

const inventoryTool = "reet_get_machine_inventory"

// Unlike a Factory crew, an inventory includes terminal-only agents. Keep
// starred names separate: a saved default can be absent on this machine.
func (s *server) machineInventory(ctx context.Context, access mcpAccess, args map[string]any) (map[string]any, error) {
	if !access.canWrite() {
		return nil, errors.New("Machine inventory requires management access.")
	}
	uid := access.User.ID
	id, _ := args["machine"].(string)
	agent, _ := args["agent"].(string)
	machines, err := s.st.SyncAgentsFor(uid)
	if err != nil {
		return nil, err
	}
	at := slices.IndexFunc(machines, func(m store.SyncAgent) bool { return m.ID == id })
	if at < 0 {
		return nil, errors.New("Use a machine id from reet_list_machines.")
	}
	report, err := s.st.RemoteCapabilitiesFor(uid, id)
	if err != nil && !errors.Is(err, store.ErrRemoteNotFound) {
		return nil, err
	}
	caps := report.Capabilities
	crew, err := s.st.GafferCrewFor(uid)
	if err != nil {
		return nil, err
	}
	below := cmp.Or(crew.BalanceBelow, gaffer.DefaultBalanceBelow)
	kept, found, err := s.st.MachineAccountsFor(uid, id)
	if err != nil {
		return nil, err
	}
	// Match Usage's cache policy. Do not force a provider refresh on each page.
	canAsk := s.terminalEnabled() && !machines[at].Paused && !caps.Locked && caps.TerminalEnabled
	state := "cached"
	if !found {
		state = "unknown"
	}
	if canAsk && (!found || time.Since(time.UnixMilli(kept.CheckedAt)) >= accountsStaleAfter || !answeredLimits(kept.Accounts, time.Now())) {
		state, err = s.accountsReadiness(uid, id)
		if err != nil {
			return nil, err
		}
		if state == "" {
			state, err = s.readMachineAccounts(ctx, uid, id, false)
			if err != nil {
				return nil, err
			}
			kept, _, err = s.st.MachineAccountsFor(uid, id)
			if err != nil {
				return nil, err
			}
		}
	}
	now := time.Now()
	out := map[string]any{"yolo_permission": cmp.Or(access.Connection.YoloPermission, "off"), "machine_yolo": caps.Yolo, "machine": id, "balance_below": below, "accounts_state": state, "accounts_checked_at": kept.CheckedAt}
	agents := []any{}
	for _, tool := range terminalproto.LaunchTools() {
		chat, chatOK := caps.ChatAgent(tool)
		installed := slices.Contains(caps.Tools, tool)
		if (!installed && !chatOK) || (agent != "" && agent != tool) {
			continue
		}
		row, ok, err := s.st.MachineModelsFor(uid, id, tool)
		if err != nil {
			return nil, err
		}
		if agent != "" && canAsk && installed {
			row, err = s.currentMachineModels(ctx, uid, id, tool, row, ok)
			if err != nil {
				return nil, err
			}
		}
		terminalLevels := []string{}
		if installed {
			for _, level := range terminalproto.ToolEfforts(tool) {
				if caps.EffortLevels || terminalproto.BasicEffort(level) {
					terminalLevels = append(terminalLevels, level)
				}
			}
		}
		info := map[string]any{
			"tool": tool, "name": terminalproto.ToolName(tool), "terminal": installed, "chat": chatOK,
			"terminal_efforts": terminalLevels, "chat_efforts": reportedChatEfforts(caps, chat),
			"models_state": cmp.Or(row.State, "unknown"), "models_count": len(row.Models),
			"models_more": row.More, "models_read_at": row.FetchedAt,
		}
		if agent != "" {
			out["agent"] = info
			items := []any{}
			for _, m := range row.Models {
				item := map[string]any{"model": m.ID, "name": m.Name, "provider": m.Provider, "balance": gaffer.RemainingBalance(kept.Accounts, tool, m.ID, below, now)}
				if m.Efforts != nil {
					item["efforts"] = m.Efforts
				}
				items = append(items, item)
			}
			return mcpPage(items, args, out)
		}
		agents = append(agents, info)
	}
	if agent != "" {
		return nil, errors.New("The machine has not reported that agent. Omit agent to list its agents.")
	}
	if canAsk {
		s.kickModels(uid, id)
	}
	prefs, err := s.crewPreferences(uid, store.FolderProject{}, crew)
	if err != nil {
		return nil, err
	}
	p, err := s.st.ProfileFor(uid)
	if err != nil {
		return nil, err
	}
	prefs["cline_source"] = p.DefaultClineSource
	prefs["worktree"] = p.WorktreesByDefault
	prefs["pull_latest"] = p.PullLatestByDefault
	prefs["factory"] = map[string]any{"auto_merge": p.GafferAutoMerge, "gaffer_decides": crew.GafferDecides, "gaffer_accepts": !crew.AcceptDeliveriesMyself, "pipelines_at_once": crew.PipelinesAtOnce}
	providers, err := s.st.GafferProvidersFor(uid)
	if err != nil {
		return nil, err
	}
	for _, g := range providers {
		if g.Default {
			prefs["gaffer"] = map[string]any{"provider": g.Name, "model": g.Model, "effort": g.ReasoningEffort, "enabled": g.Enabled}
		}
	}
	out["preferences"], out["agents"] = prefs, agents
	plans := []any{}
	for _, a := range kept.Accounts {
		windows := []any{}
		for _, w := range a.Limits {
			b := gaffer.WindowBalance(a, w, below, now)
			windows = append(windows, map[string]any{"kind": w.Kind, "label": w.Label, "remaining_percent": b.Remaining, "status": b.Status, "resets_at": w.ResetsAt})
		}
		plans = append(plans, map[string]any{"tool": a.Tool, "plan": a.Plan, "state": a.State, "limits_state": a.LimitsState, "read_at": a.LimitsAt, "windows": windows})
	}
	out["plans"] = plans
	if setting, err := s.yoloSetting(); err == nil {
		out["account_yolo"] = setting.Allowed
	}
	return out, nil
}
