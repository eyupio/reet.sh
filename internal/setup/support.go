package setup

import "runtime"

const setupSupportSchemaVersion = 1

// SupportRow is a conservative statement of what this build can capture and
// restore for an agent. It is not a claim that a restored setup works at runtime.
type SupportRow struct {
	AgentID      string `json:"agent_id"`
	Name         string `json:"name"`
	Settings     string `json:"settings"`
	MCP          string `json:"mcp"`
	Instructions string `json:"instructions"`
	Skills       string `json:"skills"`
	Memory       string `json:"memory"`
	History      string `json:"history"`
	Credentials  string `json:"credentials"`
	Restore      string `json:"restore"`
	FleetCopy    string `json:"fleet_copy"`
	Notes        string `json:"notes,omitempty"`
}

type SupportMatrix struct {
	SchemaVersion int          `json:"schema_version"`
	OS            string       `json:"os"`
	Architecture  string       `json:"architecture"`
	Agents        []SupportRow `json:"agents"`
	Limitations   []string     `json:"limitations"`
}

func BuildSupportMatrix() SupportMatrix {
	rows := []SupportRow{
		{AgentID: "claude", Name: "Claude Code", Settings: "supported", MCP: "supported", Instructions: "supported", Skills: "library", Memory: "unsupported", History: "unsupported", Credentials: "references_only", Restore: "files_and_fields", FleetCopy: "supported", Notes: "Project and global settings, MCP declarations, and instructions are selected; memory and sessions are not."},
		{AgentID: "codex", Name: "Codex", Settings: "supported", MCP: "supported", Instructions: "supported", Skills: "library", Memory: "supported", History: "unsupported", Credentials: "references_only", Restore: "files_and_fields", FleetCopy: "supported", Notes: "TOML settings and MCP declarations are supported; the Codex memory database is copied consistently, but session history is not."},
		{AgentID: "opencode", Name: "OpenCode", Settings: "supported", MCP: "supported", Instructions: "supported", Skills: "library", Memory: "unsupported", History: "unsupported", Credentials: "references_only", Restore: "files_and_fields", FleetCopy: "supported", Notes: "JSON/JSONC settings and MCP declarations are supported; memory and sessions are not."},
		{AgentID: "pi", Name: "Pi", Settings: "supported", MCP: "unsupported", Instructions: "supported", Skills: "library", Memory: "unsupported", History: "unsupported", Credentials: "references_only", Restore: "files_and_fields", FleetCopy: "supported", Notes: "Settings are supported; MCP declarations are not parsed for this adapter."},
		{AgentID: "cursor", Name: "Cursor Agent", Settings: "unsupported", MCP: "supported", Instructions: "supported", Skills: "library", Memory: "unsupported", History: "unsupported", Credentials: "references_only", Restore: "files_and_fields", FleetCopy: "unsupported", Notes: "The MCP file and instructions are supported; full desktop preferences are not."},
		{AgentID: "cline", Name: "Cline", Settings: "unsupported", MCP: "unsupported", Instructions: "unsupported", Skills: "library", Memory: "unsupported", History: "unsupported", Credentials: "unsupported", Restore: "unsupported", FleetCopy: "unsupported", Notes: "Not covered: reet setup does not read or write this agent's settings."},
		{AgentID: "antigravity", Name: "Antigravity", Settings: "unsupported", MCP: "unsupported", Instructions: "unsupported", Skills: "library", Memory: "unsupported", History: "unsupported", Credentials: "unsupported", Restore: "unsupported", FleetCopy: "unsupported", Notes: "Not covered: reet setup does not read or write this agent's settings."},
		{AgentID: "copilot", Name: "GitHub Copilot", Settings: "unsupported", MCP: "unsupported", Instructions: "unsupported", Skills: "library", Memory: "unsupported", History: "unsupported", Credentials: "unsupported", Restore: "unsupported", FleetCopy: "unsupported", Notes: "Not covered: reet setup does not read or write this agent's settings."},
	}
	return SupportMatrix{
		SchemaVersion: setupSupportSchemaVersion,
		OS:            runtime.GOOS, Architecture: runtime.GOARCH, Agents: rows,
		Limitations: []string{
			"Support is limited to known locations, fields and formats in this build; a successful restore is not runtime verification.",
			"Only the Codex memory database is captured; other memory stores, conversation history, hooks, caches, keychains and device-bound sessions are not.",
			"Cross-OS restore and application version substitution remain unverified; review plan warnings before applying.",
			"A fleet setup copy needs Linux or macOS on both machines.",
			"Skill folders are not captured or restored: your skills come from your reet library, which puts every Active skill on each machine that follows it.",
		},
	}
}
