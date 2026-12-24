package api

import (
	"errors"
	"strings"

	"github.com/eyupio/reet.sh/internal/gaffer"
	"github.com/eyupio/reet.sh/internal/skillbuddy"
	"github.com/eyupio/reet.sh/internal/store"
	"github.com/eyupio/reet.sh/internal/terminalproto"
)

// stageSkill loads a skill for a Factory stage. It is buddyLoad, except that a
// library skill whose guidance cannot be pasted into a stage's opening prompt
// (it has files beside its SKILL.md, or its guidance is over what a stage
// holds, or its SKILL.md is over what buddyLoad pastes at all) is held by
// reference: Mode is installed and it carries no Instructions, and the worker
// is told to use the copy installed on its machine. Whether that agent on
// that machine can read it is stageSkillReach's question.
func (s *server) stageSkill(uid int64, id string) (skillbuddy.Skill, error) {
	sk, err := s.buddyLoad(uid, id)
	if err != nil {
		if sk.Mode == skillbuddy.ModeInstalled {
			// Too large for buddyLoad to paste: the refusal is for a session.
			return sk, nil
		}
		return sk, err
	}
	if strings.HasPrefix(id, "library:") && (sk.Files > 1 || len(skillbuddy.Prompt(sk)) > gaffer.MaxStageGuidanceBytes) {
		sk.Mode, sk.Instructions = skillbuddy.ModeInstalled, ""
	}
	return sk, nil
}

// workerSkillRoot is the inventory agent name (internal/scan) of the skills
// folder an agent reads its installed skills from, or "" for an agent reet
// does not yet know the folder of. It must agree with the Reads column of the
// table of folders each agent reads; once store.SkillFoldersReadBy exists, the
// root is derived from it and this list goes.
func workerSkillRoot(tool string) string {
	switch tool {
	case "claude":
		return "claude"
	case "codex", "cline":
		return "agents"
	case "opencode":
		return "opencode"
	}
	return ""
}

// errNotAMachine is stageSkillReach's own answer for a machine that is not the account's.
var errNotAMachine = errors.New("not one of the account's machines")

// stageSkillReach says whether the agent tool, started on the machine
// agentID, reads an installed skill called name: "" when it does, otherwise
// the sentence to show the person. Only the machine's own (not a project's)
// installed skills count, and a skill Archived in the library does not. A VM's
// are read from its skills report, as it sends no inventory.
func (s *server) stageSkillReach(uid int64, agentID, tool, name string) string {
	if workerSkillRoot(tool) == "" {
		return s.stageSkillReachOn(uid, "", tool, name)
	}
	host, err := s.agentMachine(uid, agentID)
	if errors.Is(err, errNotAMachine) {
		return name + " needs its installed copy, and this outcome's machine is not one of your machines."
	}
	if err != nil {
		return name + " needs its installed copy, and what that machine has installed could not be read. Try again."
	}
	return s.stageSkillReachOn(uid, host, tool, name)
}

// stageSkillReachOn is stageSkillReach for a machine already known by its
// (alias-resolved) host.
func (s *server) stageSkillReachOn(uid int64, host, tool, name string) string {
	root := workerSkillRoot(tool)
	if root == "" {
		agent := terminalproto.ToolName(tool)
		if tool == "antigravity" {
			agent = "Google Antigravity"
		}
		return name + " is too large to paste into a prompt, and reet does not yet check where " + agent + " reads installed skills. Choose a stage run by Claude Code, Codex, Cline or OpenCode, or a shorter skill."
	}
	if host == "" {
		return name + " needs its installed copy, and this outcome's machine is not one of your machines."
	}
	// The first folder an agent reads is its own; an OpenCode chat reads no other.
	vm, there, err := s.st.VMSkillFor(uid, host, store.SkillFoldersReadBy(tool)[0], name)
	if err != nil {
		return name + " needs its installed copy, and what that machine has installed could not be read. Try again."
	}
	if there {
		return ""
	}
	if vm {
		// Skills shows no VM. One that goes on lacking the skill is likely from a template with no folder for its agent.
		_, machine, _ := strings.Cut(host, ".")
		return name + " is not installed for " + terminalproto.ToolName(tool) + " on " + host + " yet. Try again in a moment. If it is still not there, run reet agent vm prepare on " + machine + " and start a new outcome."
	}
	installed, err := s.st.InstalledSkillsFor(uid, host)
	if err != nil {
		return name + " needs its installed copy, and what that machine has installed could not be read. Try again."
	}
	for _, sk := range activeOnly(installed) {
		if !strings.EqualFold(sk.Name, name) {
			continue
		}
		for _, e := range sk.Environments {
			if strings.EqualFold(e.Host, host) && e.Agent == root && e.Project == "" {
				return ""
			}
		}
	}
	return name + " is not installed for " + terminalproto.ToolName(tool) + " on " + host + " yet. Open Skills to see that machine's progress, then try again."
}

// agentMachine is the alias-resolved name of the account's machine agentID,
// as sessionMachine finds a session's.
func (s *server) agentMachine(uid int64, agentID string) (string, error) {
	agents, err := s.st.SyncAgentsWithVMsFor(uid)
	if err != nil {
		return "", err
	}
	host := ""
	for _, a := range agents {
		if a.ID == agentID {
			host = a.Host
			break
		}
	}
	if host == "" || agentID == "" {
		return "", errNotAMachine
	}
	return s.st.ResolveMachineHostFor(uid, host)
}
